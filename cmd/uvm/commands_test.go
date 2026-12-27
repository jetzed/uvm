package main

import (
	"bytes"
	"github.com/jetzed/uvm/pkg/config"
	"github.com/jetzed/uvm/pkg/runtime"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	fn()
	_ = w.Close()

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	return buf.String()
}

func TestResolveVMDirVariants(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "vm.yaml"), []byte("version: \"2\"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	gotDir, gotFile, err := resolveVMDir(dir)
	if err != nil {
		t.Fatalf("resolveVMDir(dir) failed: %v", err)
	}
	if gotDir != dir || filepath.Base(gotFile) != "vm.yaml" {
		t.Errorf("unexpected result for dir: (%q, %q)", gotDir, gotFile)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	cwdDir, cwdFile, err := resolveVMDir("")
	if err != nil {
		t.Fatalf("resolveVMDir(\"\") failed: %v", err)
	}
	if filepath.Base(cwdFile) != "vm.yaml" || cwdDir == "" {
		t.Errorf("unexpected cwd result: (%q, %q)", cwdDir, cwdFile)
	}

	if _, _, err := resolveVMDir("../traversal-nope"); err == nil {
		t.Error("expected error for invalid traversal machine name")
	}
	if _, _, err := resolveVMDir("nonexistent-vm-name-xyz"); err == nil {
		t.Error("expected error for missing machine name")
	}
}

func TestParseCreateArgsEdgeCases(t *testing.T) {
	opts, err := parseCreateArgs([]string{"lab", "--runtime-asset", "qemu-*-portable.tar.gz", "--force"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts.RuntimeAsset != "qemu-*-portable.tar.gz" || !opts.Force {
		t.Errorf("unexpected options: %+v", opts)
	}
	if _, err := parseCreateArgs([]string{"lab", "extra"}); err == nil {
		t.Error("expected error on extra positional argument")
	}
}

func TestListRegisteredMachinesSkipsNonBundles(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "stray-file.txt"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "empty-dir"), 0750); err != nil {
		t.Fatal(err)
	}
	validDir := filepath.Join(root, "valid-vm")
	if err := os.MkdirAll(validDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(validDir, "vm.yaml"), []byte("version: \"2\"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	got := listRegisteredMachines(root)
	if len(got) != 1 || got[0].name != "valid-vm" {
		t.Fatalf("expected only valid-vm, got %+v", got)
	}
}

func TestResolveBinInstallDirEnvOverrides(t *testing.T) {
	customWin := filepath.Join(t.TempDir(), "LocalAppData")
	t.Setenv("LOCALAPPDATA", customWin)
	if got := config.ResolveBinInstallDir("windows"); got != filepath.Join(customWin, "Programs", "uvm") {
		t.Errorf("windows install dir = %q, want %q", got, filepath.Join(customWin, "Programs", "uvm"))
	}

	customBin := filepath.Join(t.TempDir(), "xdgbin")
	t.Setenv("XDG_BIN_HOME", customBin)
	if got := config.ResolveBinInstallDir("linux"); got != customBin {
		t.Errorf("linux install dir = %q, want %q", got, customBin)
	}
}

func TestCollectKnownRuntimeRepos(t *testing.T) {
	machines := t.TempDir()
	vmDir := filepath.Join(machines, "dev")
	if err := os.MkdirAll(vmDir, 0750); err != nil {
		t.Fatal(err)
	}
	vmYAML := "version: \"3\"\nname: \"dev\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"org/vm-emu\"\n      version: \"v1.0.0\"\n"
	if err := os.WriteFile(filepath.Join(vmDir, "vm.yaml"), []byte(vmYAML), 0600); err != nil {
		t.Fatal(err)
	}

	userCfg := &config.UserConfig{
		DefaultRuntime: config.RuntimeConfig{Flavor: "org/default-emu"},
		RuntimeSources: []string{"org/source-emu"},
	}
	repos := collectKnownRuntimeRepos(config.PathsConfig{Machines: machines}, userCfg)
	joined := strings.Join(repos, ",")
	for _, want := range []string{"org/default-emu", "org/source-emu", "org/vm-emu"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected %q in collected repos %v", want, repos)
		}
	}
}

func TestHostQEMUArch(t *testing.T) {
	arch := hostQEMUArch()
	if arch != "x86_64" && arch != "aarch64" {
		t.Errorf("unexpected host QEMU arch: %q", arch)
	}
}

func TestPrintCatalogSummaryStatuses(t *testing.T) {
	emptyOut := captureStdout(t, func() {
		printCatalogSummary(&runtime.Catalog{})
	})
	if !strings.Contains(emptyOut, "No runtime repositories discovered") {
		t.Errorf("unexpected empty summary: %q", emptyOut)
	}

	cat := &runtime.Catalog{
		Schema: runtime.CatalogSchemaVersion,
		Packages: []runtime.CatalogPackage{
			{
				Repo:              "a/installed",
				Kind:              runtime.PackageKindRuntime,
				InstallMode:       runtime.InstallModeSideBySide,
				InstalledVersions: []string{"v1.0.0"},
				LatestTag:         "v1.0.0",
			},
			{
				Repo:              "b/updatable",
				Kind:              runtime.PackageKindRuntime,
				InstallMode:       runtime.InstallModeSideBySide,
				InstalledVersions: []string{"v1.0.0"},
				LatestTag:         "v1.1.0",
				UpdateAvailable:   true,
				Assets:            []runtime.CatalogAsset{{Name: "emu.tar.gz"}},
			},
			{
				Repo:        "c/available",
				Kind:        runtime.PackageKindRuntime,
				InstallMode: runtime.InstallModeSideBySide,
				LatestTag:   "v2.0.0",
			},
			{
				Repo:        "d/failed",
				Kind:        runtime.PackageKindRuntime,
				InstallMode: runtime.InstallModeSideBySide,
				Error:       "HTTP 403",
			},
		},
	}

	out := captureStdout(t, func() {
		printCatalogSummary(cat)
	})
	for _, want := range []string{
		"a/installed [installed]",
		"b/updatable [update available]",
		"emu.tar.gz",
		"c/available [available]",
		"d/failed [check failed]",
		"HTTP 403",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in summary:\n%s", want, out)
		}
	}
}

func TestPrintHelpIncludesCoreCommands(t *testing.T) {
	out := captureStdout(t, printHelp)
	for _, want := range []string{"start", "stop", "status", "logs", "create", "list", "doctor", "setup", "runtime", "schema", "version"} {
		if !strings.Contains(out, want) {
			t.Errorf("printHelp missing command %q", want)
		}
	}
}
