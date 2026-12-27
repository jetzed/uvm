package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
)

func TestParseAndCompareSemVer(t *testing.T) {
	a, err := ParseSemVer("v0.10.0")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseSemVer("0.11.0")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseSemVer("v0.11.0-rc.1")
	if err != nil {
		t.Fatal(err)
	}
	if a.Compare(b) >= 0 {
		t.Errorf("expected %s < %s", a.Raw, b.Raw)
	}
	if c.Compare(b) >= 0 {
		t.Errorf("expected prerelease %s < %s", c.Raw, b.Raw)
	}
	if _, err := ParseSemVer("not-a-version"); err == nil {
		t.Error("expected error for invalid SemVer")
	}
}

func buildZip(t *testing.T, name, body string, mode os.FileMode) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
	hdr.SetMode(mode)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildTarGz(t *testing.T, name, body string, tf byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	hdr := &tar.Header{Name: name, Typeflag: tf, Mode: 0755, Size: int64(len(body))}
	if tf != tar.TypeReg {
		hdr.Size = 0
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if tf == tar.TypeReg {
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func shaHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestResolveAndApplyThreeWayScenarios(t *testing.T) {
	goos := goruntime.GOOS
	goarch := goruntime.GOARCH
	binName := BinaryName(goos)

	makeArchive := func(ver, payload string) (string, []byte) {
		if goos == "windows" {
			name := fmt.Sprintf("uvm-%s-%s-%s.zip", ver, goos, goarch)
			return name, buildZip(t, fmt.Sprintf("uvm-%s-%s-%s/%s", ver, goos, goarch, binName), payload, 0755)
		}
		name := fmt.Sprintf("uvm-%s-%s-%s.tar.gz", ver, goos, goarch)
		return name, buildTarGz(t, fmt.Sprintf("uvm-%s-%s-%s/%s", ver, goos, goarch, binName), payload, tar.TypeReg)
	}

	t.Run("running equals github and newer than installed copies locally with zero downloads", func(t *testing.T) {
		var dlHits int
		assetName, archive := makeArchive("v0.11.0", "remote-bin")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/repos/jetzed/uvm/releases/latest" {
				_ = json.NewEncoder(w).Encode(ghRelease{
					TagName: "v0.11.0",
					Assets: []ghAsset{{
						Name:               assetName,
						BrowserDownloadURL: "http://" + r.Host + "/dl/" + assetName,
						Digest:             "sha256:" + shaHex(archive),
					}},
				})
				return
			}
			dlHits++
			_, _ = w.Write(archive)
		}))
		defer srv.Close()

		downloadsDir := t.TempDir()
		installDir := t.TempDir()
		currentExe := filepath.Join(downloadsDir, binName)
		if err := os.WriteFile(currentExe, []byte("local-0.11.0"), 0600); err != nil {
			t.Fatal(err)
		}

		opts := Options{
			APIBase:          srv.URL,
			GOOS:             goos,
			GOARCH:           goarch,
			CurrentExe:       currentExe,
			CurrentVersion:   "0.11.0",
			InstallDir:       installDir,
			InstalledVersion: "0.10.0",
			Client:           srv.Client(),
			RequireHTTPS:     false,
		}
		plan, err := ResolvePlan(opts)
		if err != nil {
			t.Fatalf("ResolvePlan failed: %v", err)
		}
		if plan.Action != ActionCopyLocal {
			t.Fatalf("expected ActionCopyLocal, got %s (%s)", plan.Action, plan.Reason)
		}
		if err := Apply(opts, plan); err != nil {
			t.Fatalf("Apply failed: %v", err)
		}
		if dlHits != 0 {
			t.Errorf("expected 0 downloads, got %d", dlHits)
		}
		got, err := os.ReadFile(filepath.Join(installDir, binName))
		if err != nil || string(got) != "local-0.11.0" {
			t.Errorf("expected installed binary copied from local exe, got %q (%v)", string(got), err)
		}
	})

	t.Run("github newer than running and installed downloads verifies SHA256SUMS and installs", func(t *testing.T) {
		assetName, archive := makeArchive("v0.12.0", "remote-0.12.0")
		sums := fmt.Sprintf("%s  %s\n", shaHex(archive), assetName)
		var dlHits int

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/jetzed/uvm/releases/latest":
				_ = json.NewEncoder(w).Encode(ghRelease{
					TagName: "v0.12.0",
					Assets: []ghAsset{
						{Name: assetName, BrowserDownloadURL: "http://" + r.Host + "/dl/" + assetName},
						{Name: "SHA256SUMS", BrowserDownloadURL: "http://" + r.Host + "/dl/SHA256SUMS"},
					},
				})
			case "/dl/" + assetName:
				dlHits++
				_, _ = w.Write(archive)
			case "/dl/SHA256SUMS":
				_, _ = w.Write([]byte(sums))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		installDir := t.TempDir()
		opts := Options{
			APIBase:          srv.URL,
			GOOS:             goos,
			GOARCH:           goarch,
			CurrentExe:       filepath.Join(t.TempDir(), binName),
			CurrentVersion:   "0.11.0",
			InstallDir:       installDir,
			InstalledVersion: "0.10.0",
			Client:           srv.Client(),
			RequireHTTPS:     false,
		}
		plan, err := ResolvePlan(opts)
		if err != nil {
			t.Fatalf("ResolvePlan failed: %v", err)
		}
		if plan.Action != ActionDownloadGitHub {
			t.Fatalf("expected ActionDownloadGitHub, got %s", plan.Action)
		}
		if err := Apply(opts, plan); err != nil {
			t.Fatalf("Apply failed: %v", err)
		}
		if dlHits != 1 {
			t.Errorf("expected 1 download, got %d", dlHits)
		}
		got, err := os.ReadFile(filepath.Join(installDir, binName))
		if err != nil || string(got) != "remote-0.12.0" {
			t.Errorf("expected installed binary from GitHub, got %q (%v)", string(got), err)
		}
		entries, _ := os.ReadDir(installDir)
		if len(entries) != 1 {
			t.Errorf("expected zero leftover files in installDir, got %d entries", len(entries))
		}
	})

	t.Run("installed already at latest is noop", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(ghRelease{TagName: "v0.12.0"})
		}))
		defer srv.Close()

		opts := Options{
			APIBase:          srv.URL,
			GOOS:             goos,
			GOARCH:           goarch,
			CurrentVersion:   "0.10.0",
			InstallDir:       t.TempDir(),
			InstalledVersion: "0.12.0",
			Client:           srv.Client(),
			RequireHTTPS:     false,
		}
		plan, err := ResolvePlan(opts)
		if err != nil {
			t.Fatalf("ResolvePlan failed: %v", err)
		}
		if plan.Action != ActionNoop {
			t.Fatalf("expected ActionNoop, got %s", plan.Action)
		}
	})

	t.Run("bad checksum rejected fail-closed", func(t *testing.T) {
		assetName, archive := makeArchive("v0.12.0", "tampered")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/repos/jetzed/uvm/releases/latest" {
				_ = json.NewEncoder(w).Encode(ghRelease{
					TagName: "v0.12.0",
					Assets: []ghAsset{{
						Name:               assetName,
						BrowserDownloadURL: "http://" + r.Host + "/dl/" + assetName,
						Digest:             "sha256:" + strings.Repeat("0", 64),
					}},
				})
				return
			}
			_, _ = w.Write(archive)
		}))
		defer srv.Close()

		installDir := t.TempDir()
		opts := Options{
			APIBase:        srv.URL,
			GOOS:           goos,
			GOARCH:         goarch,
			CurrentExe:     filepath.Join(t.TempDir(), binName),
			CurrentVersion: "0.10.0",
			InstallDir:     installDir,
			Client:         srv.Client(),
			RequireHTTPS:   false,
		}
		plan, err := ResolvePlan(opts)
		if err != nil {
			t.Fatalf("ResolvePlan failed: %v", err)
		}
		if err := Apply(opts, plan); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
			t.Fatalf("expected checksum mismatch error, got %v", err)
		}
		if _, err := os.Stat(filepath.Join(installDir, binName)); !os.IsNotExist(err) {
			t.Error("tampered binary must never be installed")
		}
	})
}

func TestExtractRejectsTraversalAndSymlink(t *testing.T) {
	zipData := buildZip(t, "../../uvm.exe", "bad", 0755)
	zp := filepath.Join(t.TempDir(), "slip.zip")
	if err := os.WriteFile(zp, zipData, 0600); err != nil {
		t.Fatal(err)
	}
	if err := extractBinary(zp, filepath.Join(t.TempDir(), "uvm.exe"), "uvm.exe"); err == nil || !strings.Contains(err.Error(), "traversal") {
		t.Errorf("expected zip traversal rejection, got %v", err)
	}

	tarData := buildTarGz(t, "uvm", "bad", tar.TypeSymlink)
	tp := filepath.Join(t.TempDir(), "sym.tar.gz")
	if err := os.WriteFile(tp, tarData, 0600); err != nil {
		t.Fatal(err)
	}
	if err := extractBinary(tp, filepath.Join(t.TempDir(), "uvm"), "uvm"); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("expected tar symlink rejection, got %v", err)
	}
}

func TestResolveAndApplyInPlaceTargetExe(t *testing.T) {
	goos := goruntime.GOOS
	goarch := goruntime.GOARCH
	binName := BinaryName(goos)

	var assetName string
	var archive []byte
	if goos == "windows" {
		assetName = fmt.Sprintf("uvm-v0.12.0-%s-%s.zip", goos, goarch)
		archive = buildZip(t, fmt.Sprintf("uvm-v0.12.0-%s-%s/%s", goos, goarch, binName), "upgraded-inplace", 0755)
	} else {
		assetName = fmt.Sprintf("uvm-v0.12.0-%s-%s.tar.gz", goos, goarch)
		archive = buildTarGz(t, fmt.Sprintf("uvm-v0.12.0-%s-%s/%s", goos, goarch, binName), "upgraded-inplace", tar.TypeReg)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/jetzed/uvm/releases/latest" {
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v0.12.0",
				Assets: []ghAsset{{
					Name:               assetName,
					BrowserDownloadURL: "http://" + r.Host + "/dl/" + assetName,
					Digest:             "sha256:" + shaHex(archive),
				}},
			})
			return
		}
		_, _ = w.Write(archive)
	}))
	defer srv.Close()

	portableDir := t.TempDir()
	otherInstallDir := t.TempDir()
	targetExe := filepath.Join(portableDir, binName)
	if err := os.WriteFile(targetExe, []byte("portable-old"), 0600); err != nil {
		t.Fatal(err)
	}

	opts := Options{
		APIBase:        srv.URL,
		GOOS:           goos,
		GOARCH:         goarch,
		CurrentExe:     targetExe,
		CurrentVersion: "0.11.0",
		TargetExe:      targetExe,
		InstallDir:     otherInstallDir,
		Client:         srv.Client(),
		RequireHTTPS:   false,
	}
	plan, err := ResolvePlan(opts)
	if err != nil {
		t.Fatalf("ResolvePlan failed: %v", err)
	}
	if plan.Action != ActionDownloadGitHub || plan.InstallPath != targetExe {
		t.Fatalf("unexpected plan for TargetExe: %+v", plan)
	}
	if err := Apply(opts, plan); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	got, err := os.ReadFile(targetExe)
	if err != nil || string(got) != "upgraded-inplace" {
		t.Errorf("expected TargetExe updated in place, got %q (%v)", string(got), err)
	}
	if entries, _ := os.ReadDir(otherInstallDir); len(entries) != 0 {
		t.Errorf("in-place portable upgrade must not touch otherInstallDir, found %d files", len(entries))
	}
}
