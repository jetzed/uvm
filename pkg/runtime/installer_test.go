package runtime

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
)

func buildTestZip(t *testing.T, entries []struct {
	name string
	body string
	mode os.FileMode
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		mode := e.mode
		if mode == 0 {
			mode = 0755
		}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func testQemuName() string {
	if goruntime.GOOS == "windows" {
		return "bin/qemu-system-x86_64.exe"
	}
	return "bin/qemu-system-x86_64"
}

func TestEnsureRuntimeVerifiedViaAPIDigestAndLatestReuse(t *testing.T) {
	zipData := buildTestZip(t, []struct {
		name string
		body string
		mode os.FileMode
	}{{name: testQemuName(), body: "fake-qemu", mode: 0755}})
	digest := "sha256:" + sha256Hex(zipData)

	var downloadHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/repo/releases/latest":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v1.2.3",
				Assets: []ghAsset{{
					Name:               "emu-portable.zip",
					BrowserDownloadURL: "http://" + r.Host + "/dl/emu-portable.zip",
					Size:               int64(len(zipData)),
					Digest:             digest,
				}},
			})
		case "/dl/emu-portable.zip":
			downloadHits++
			_, _ = w.Write(zipData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runtimes := t.TempDir()
	opts := installerOptions{
		apiBase:      srv.URL,
		runtimesBase: runtimes,
		client:       srv.Client(),
		requireHTTPS: false,
	}
	cfg := &config.VMConfig{
		Machine: config.MachineConfig{Arch: "x86_64"},
		Runtime: config.RuntimeConfig{Flavor: "owner/repo", Version: "latest"},
	}

	env, err := ensureRuntimeWithOptions(cfg, opts)
	if err != nil {
		t.Fatalf("ensureRuntimeWithOptions failed: %v", err)
	}
	if !strings.Contains(env.QemuExe, filepath.Join("owner", "repo", "v1.2.3", "emu-portable")) {
		t.Errorf("expected latest to resolve to 4-level v1.2.3/emu-portable dir, got %s", env.QemuExe)
	}
	if downloadHits != 1 {
		t.Errorf("expected 1 download, got %d", downloadHits)
	}

	// Second call must reuse the cached v1.2.3 folder without downloading again.
	if _, err := ensureRuntimeWithOptions(cfg, opts); err != nil {
		t.Fatalf("second ensureRuntimeWithOptions failed: %v", err)
	}
	if downloadHits != 1 {
		t.Errorf("expected cached tag reuse with 1 total download, got %d", downloadHits)
	}
}

func TestEnsureRuntimeVerifiedViaChecksumSidecar(t *testing.T) {
	zipData := buildTestZip(t, []struct {
		name string
		body string
		mode os.FileMode
	}{{name: testQemuName(), body: "fake-qemu", mode: 0755}})
	sumLine := fmt.Sprintf("%s  emu-portable.zip\n", sha256Hex(zipData))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/repo/releases/tags/v2.0.0":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v2.0.0",
				Assets: []ghAsset{
					{
						Name:               "emu-portable.zip",
						BrowserDownloadURL: "http://" + r.Host + "/dl/emu-portable.zip",
						Size:               int64(len(zipData)),
					},
					{
						Name:               "SHA256SUMS",
						BrowserDownloadURL: "http://" + r.Host + "/dl/SHA256SUMS",
						Size:               int64(len(sumLine)),
					},
				},
			})
		case "/dl/emu-portable.zip":
			_, _ = w.Write(zipData)
		case "/dl/SHA256SUMS":
			_, _ = w.Write([]byte(sumLine))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	opts := installerOptions{
		apiBase:      srv.URL,
		runtimesBase: t.TempDir(),
		client:       srv.Client(),
		requireHTTPS: false,
	}
	cfg := &config.VMConfig{
		Machine: config.MachineConfig{Arch: "x86_64"},
		Runtime: config.RuntimeConfig{Flavor: "owner/repo", Version: "v2.0.0"},
	}

	if _, err := ensureRuntimeWithOptions(cfg, opts); err != nil {
		t.Fatalf("expected sidecar SHA-256 verification to succeed, got %v", err)
	}
}

func TestEnsureRuntimeRejectsMissingOrBadChecksum(t *testing.T) {
	zipData := buildTestZip(t, []struct {
		name string
		body string
		mode os.FileMode
	}{{name: testQemuName(), body: "fake-qemu", mode: 0755}})

	cases := []struct {
		name   string
		digest string
		want   string
	}{
		{"missing checksum", "", "no SHA-256 digest"},
		{"mismatch checksum", "sha256:" + strings.Repeat("0", 64), "checksum mismatch"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/owner/repo/releases/tags/v1.0.0":
					_ = json.NewEncoder(w).Encode(ghRelease{
						TagName: "v1.0.0",
						Assets: []ghAsset{{
							Name:               "emu-portable.zip",
							BrowserDownloadURL: "http://" + r.Host + "/dl/emu-portable.zip",
							Size:               int64(len(zipData)),
							Digest:             tc.digest,
						}},
					})
				case "/dl/emu-portable.zip":
					_, _ = w.Write(zipData)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			runtimes := t.TempDir()
			opts := installerOptions{
				apiBase:      srv.URL,
				runtimesBase: runtimes,
				client:       srv.Client(),
				requireHTTPS: false,
			}
			cfg := &config.VMConfig{
				Machine: config.MachineConfig{Arch: "x86_64"},
				Runtime: config.RuntimeConfig{Flavor: "owner/repo", Version: "v1.0.0"},
			}

			_, err := ensureRuntimeWithOptions(cfg, opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
			if _, statErr := os.Stat(filepath.Join(runtimes, "owner", "repo", "v1.0.0")); !os.IsNotExist(statErr) {
				t.Errorf("unverified archive must not create runtime directory")
			}
		})
	}
}

func TestExtractZipRejectsTraversalAndSymlink(t *testing.T) {
	t.Run("zip slip", func(t *testing.T) {
		data := buildTestZip(t, []struct {
			name string
			body string
			mode os.FileMode
		}{{name: "../../evil.txt", body: "boom", mode: 0644}})
		zipPath := filepath.Join(t.TempDir(), "slip.zip")
		if err := os.WriteFile(zipPath, data, 0644); err != nil {
			t.Fatal(err)
		}
		if err := extractZip(zipPath, t.TempDir()); err == nil || !strings.Contains(err.Error(), "escaping destination") {
			t.Errorf("expected zip-slip rejection, got %v", err)
		}
	})

	t.Run("symlink", func(t *testing.T) {
		data := buildTestZip(t, []struct {
			name string
			body string
			mode os.FileMode
		}{{name: "link", body: "/etc/passwd", mode: os.ModeSymlink | 0777}})
		zipPath := filepath.Join(t.TempDir(), "sym.zip")
		if err := os.WriteFile(zipPath, data, 0644); err != nil {
			t.Fatal(err)
		}
		if err := extractZip(zipPath, t.TempDir()); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Errorf("expected symlink rejection, got %v", err)
		}
	})
}

func TestAtomicReplaceDirReplacesAndCleansBackup(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	tmp := filepath.Join(base, "tmp")

	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "old.txt"), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tmp, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "new.txt"), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := atomicReplaceDir(tmp, target); err != nil {
		t.Fatalf("atomicReplaceDir failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "new.txt")); err != nil {
		t.Errorf("expected new.txt after swap: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "old.txt")); !os.IsNotExist(err) {
		t.Errorf("did not expect old.txt after swap")
	}
	entries, _ := os.ReadDir(base)
	if len(entries) != 1 {
		t.Errorf("expected backup cleaned up leaving 1 dir, found %d", len(entries))
	}
}

func TestPickZipAssetExcludesSourcesAndRejectsAmbiguity(t *testing.T) {
	assets := []ghAsset{
		{Name: "winq-emu-alpha10-source.zip"},
		{Name: "winq-emu-alpha10-portable.zip"},
	}
	got, err := pickZipAsset(assets, "")
	if err != nil || got.Name != "winq-emu-alpha10-portable.zip" {
		t.Fatalf("expected portable zip skipping source.zip, got (%+v, %v)", got, err)
	}

	// Single non-source zip without "portable" still works cleanly.
	single, err := pickZipAsset([]ghAsset{{Name: "emu-source.zip"}, {Name: "emu-v2.zip"}}, "")
	if err != nil || single.Name != "emu-v2.zip" {
		t.Fatalf("expected single runtime zip emu-v2.zip, got (%+v, %v)", single, err)
	}

	// Two ambiguous portable zips must fail loudly instead of guessing.
	ambig := []ghAsset{
		{Name: "emu-x64-portable.zip"},
		{Name: "emu-arm64-portable.zip"},
	}
	if _, err := pickZipAsset(ambig, ""); err == nil || !strings.Contains(err.Error(), "runtime.asset") {
		t.Fatalf("expected explicit ambiguity error mentioning runtime.asset, got %v", err)
	}

	// Explicit glob pattern resolves the ambiguity.
	picked, err := pickZipAsset(ambig, "*arm64*")
	if err != nil || picked.Name != "emu-arm64-portable.zip" {
		t.Fatalf("expected glob match emu-arm64-portable.zip, got (%+v, %v)", picked, err)
	}

	// Only source zips available must fail.
	if _, err := pickZipAsset([]ghAsset{{Name: "app-source.zip"}}, ""); err == nil {
		t.Errorf("expected error when only source.zip exists")
	}
}

func TestEnsureRuntimeDeduplicatesBySHA256AcrossReleases(t *testing.T) {
	zipData := buildTestZip(t, []struct {
		name string
		body string
		mode os.FileMode
	}{{name: testQemuName(), body: "fake-qemu", mode: 0755}})
	digest := "sha256:" + sha256Hex(zipData)

	var downloadHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/repo/releases/tags/v1.0.0":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v1.0.0",
				Assets: []ghAsset{{
					Name:               "winq-emu-alpha10-portable.zip",
					BrowserDownloadURL: "http://" + r.Host + "/dl/emu.zip",
					Size:               int64(len(zipData)),
					Digest:             digest,
				}},
			})
		case "/repos/owner/repo/releases/tags/v1.1.0":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v1.1.0",
				Assets: []ghAsset{{
					Name:               "winq-emu-alpha10-portable.zip",
					BrowserDownloadURL: "http://" + r.Host + "/dl/emu.zip",
					Size:               int64(len(zipData)),
					Digest:             digest,
				}},
			})
		case "/dl/emu.zip":
			downloadHits++
			_, _ = w.Write(zipData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runtimes := t.TempDir()
	opts := installerOptions{
		apiBase:      srv.URL,
		runtimesBase: runtimes,
		client:       srv.Client(),
		requireHTTPS: false,
	}

	cfg1 := &config.VMConfig{
		Machine: config.MachineConfig{Arch: "x86_64"},
		Runtime: config.RuntimeConfig{Flavor: "owner/repo", Version: "v1.0.0"},
	}
	if _, err := ensureRuntimeWithOptions(cfg1, opts); err != nil {
		t.Fatalf("v1.0.0 install failed: %v", err)
	}
	meta, err := ReadRuntimeMeta(filepath.Join(runtimes, "owner", "repo", "v1.0.0", "winq-emu-alpha10-portable"))
	if err != nil || meta == nil || meta.SHA256 != sha256Hex(zipData) || meta.Asset != "winq-emu-alpha10-portable.zip" {
		t.Fatalf("unexpected .uvm-meta.json: (%+v, %v)", meta, err)
	}

	// v1.1.0 carries the identical SHA-256 archive: must reuse v1.0.0 without downloading again.
	cfg2 := &config.VMConfig{
		Machine: config.MachineConfig{Arch: "x86_64"},
		Runtime: config.RuntimeConfig{Flavor: "owner/repo", Version: "v1.1.0"},
	}
	env2, err := ensureRuntimeWithOptions(cfg2, opts)
	if err != nil {
		t.Fatalf("v1.1.0 dedup failed: %v", err)
	}
	if downloadHits != 1 {
		t.Errorf("expected 1 total download due to SHA-256 dedup, got %d", downloadHits)
	}
	if !strings.Contains(env2.QemuExe, filepath.Join("owner", "repo", "v1.0.0", "winq-emu-alpha10-portable")) {
		t.Errorf("expected reused 4-level v1.0.0/winq-emu-alpha10-portable path, got %s", env2.QemuExe)
	}
}
