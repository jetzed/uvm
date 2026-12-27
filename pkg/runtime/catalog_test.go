package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"
)

func TestCatalogSaveLoadAndStaleness(t *testing.T) {
	catPath := filepath.Join(t.TempDir(), "cache", CatalogFileName)
	missing, err := LoadCatalog(catPath)
	if err != nil || missing != nil {
		t.Fatalf("expected (nil, nil) for missing catalog, got (%+v, %v)", missing, err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	cat := &Catalog{
		Schema:              CatalogSchemaVersion,
		LastCheckedAt:       now.Add(-8 * 24 * time.Hour).Format(time.RFC3339),
		RefreshIntervalDays: 7,
		Packages: []CatalogPackage{{
			Repo:              "omacom/try-omarchy-windows",
			Kind:              PackageKindRuntime,
			InstallMode:       InstallModeSideBySide,
			LatestTag:         "v1.1.0",
			InstalledVersions: []string{"v1.0.0"},
			UpdateAvailable:   true,
		}},
	}
	if err := SaveCatalog(catPath, cat); err != nil {
		t.Fatalf("SaveCatalog failed: %v", err)
	}
	loaded, err := LoadCatalog(catPath)
	if err != nil || loaded == nil || !loaded.Packages[0].UpdateAvailable {
		t.Fatalf("unexpected loaded catalog: (%+v, %v)", loaded, err)
	}
	if !IsCatalogStale(loaded, now, DefaultCatalogRefreshInterval) {
		t.Error("expected 8-day-old catalog to be stale")
	}

	loaded.LastCheckedAt = now.Add(-2 * 24 * time.Hour).Format(time.RFC3339)
	if IsCatalogStale(loaded, now, DefaultCatalogRefreshInterval) {
		t.Error("expected 2-day-old catalog to be fresh")
	}
}

func TestRefreshCatalogMergesInstalledAndRemote(t *testing.T) {
	runtimes := t.TempDir()
	suffix := ""
	if goruntime.GOOS == "windows" {
		suffix = ".exe"
	}
	pkgBin := filepath.Join(runtimes, "owner", "emu", "v1.0.0", "emu-portable", "bin")
	if err := os.MkdirAll(pkgBin, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgBin, "qemu-system-x86_64"+suffix), []byte("qemu"), 0600); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/emu/releases/latest":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v1.2.0",
				Assets: []ghAsset{
					{Name: "emu-source.zip", Size: 999},
					{Name: "emu-v1.2.0-portable.zip", Size: 1234, Digest: "sha256:" + sha256Hex([]byte("abc"))},
				},
			})
		case "/repos/other/tool/releases/latest":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v2.0.0",
				Assets:  []ghAsset{{Name: "tool-portable.zip", Size: 555}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cat, err := refreshCatalogWithOptions(CatalogRefreshInput{
		Repos:       []string{"other/tool"},
		RuntimesDir: runtimes,
		Arch:        "x86_64",
		CLIPackage: &CatalogPackage{
			Repo:              "jetzed/uvm",
			Kind:              PackageKindCLI,
			InstallMode:       InstallModeReplace,
			InstalledVersions: []string{"v0.11.0"},
			LatestTag:         "v0.12.0",
			UpdateAvailable:   true,
		},
	}, installerOptions{
		apiBase:      srv.URL,
		runtimesBase: runtimes,
		client:       srv.Client(),
		requireHTTPS: false,
	})
	if err != nil {
		t.Fatalf("refreshCatalogWithOptions failed: %v", err)
	}
	if len(cat.Packages) != 3 {
		t.Fatalf("expected 3 packages (1 cli + 2 runtimes), got %+v", cat.Packages)
	}

	byRepo := map[string]CatalogPackage{}
	for _, p := range cat.Packages {
		byRepo[p.Repo] = p
	}
	cli := byRepo["jetzed/uvm"]
	if cli.Kind != PackageKindCLI || cli.InstallMode != InstallModeReplace || !cli.UpdateAvailable {
		t.Errorf("unexpected cli package entry: %+v", cli)
	}
	emu := byRepo["owner/emu"]
	if emu.Kind != PackageKindRuntime || emu.InstallMode != InstallModeSideBySide || !emu.UpdateAvailable || emu.LatestTag != "v1.2.0" || len(emu.Assets) != 1 || emu.Assets[0].Name != "emu-v1.2.0-portable.zip" {
		t.Errorf("unexpected owner/emu entry: %+v", emu)
	}
	tool := byRepo["other/tool"]
	if tool.UpdateAvailable || len(tool.InstalledVersions) != 0 || tool.LatestTag != "v2.0.0" {
		t.Errorf("unexpected other/tool entry: %+v", tool)
	}
	if len(cat.RuntimePackages()) != 2 {
		t.Errorf("expected RuntimePackages() to filter out CLI entry, got %d", len(cat.RuntimePackages()))
	}
}
