package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jetzed/uvm/pkg/config"
)

func TestSeparatePositionalAndFlags(t *testing.T) {
	valueFlags := map[string]bool{
		"-c":       true,
		"--config": true,
	}

	target, flags := separatePositionalAndFlags([]string{"-c", "custom.yaml", "--dry-run"}, valueFlags)
	if target != "" {
		t.Errorf("expected empty positional target with -c custom.yaml, got %q", target)
	}
	if !reflect.DeepEqual(flags, []string{"-c", "custom.yaml", "--dry-run"}) {
		t.Errorf("unexpected flags: %v", flags)
	}

	target, flags = separatePositionalAndFlags([]string{"arch", "-c", "alt.yaml", "-g"}, valueFlags)
	if target != "arch" {
		t.Errorf("expected target 'arch', got %q", target)
	}
	if !reflect.DeepEqual(flags, []string{"-c", "alt.yaml", "-g"}) {
		t.Errorf("unexpected flags: %v", flags)
	}

	target, flags = separatePositionalAndFlags([]string{"--config=inline.yaml", "win11"}, valueFlags)
	if target != "win11" || !reflect.DeepEqual(flags, []string{"--config=inline.yaml"}) {
		t.Errorf("unexpected result for --config=: target=%q flags=%v", target, flags)
	}
}

func TestResolveBinInstallDir(t *testing.T) {
	winDir := config.ResolveBinInstallDir("windows")
	wantSuffix := filepath.Join("Programs", "uvm")
	if !strings.HasSuffix(winDir, wantSuffix) {
		t.Errorf("expected windows install dir ending with %q (FOLDERID_UserProgramFiles), got %q", wantSuffix, winDir)
	}
	linuxDir := config.ResolveBinInstallDir("linux")
	if filepath.Base(linuxDir) != "bin" {
		t.Errorf("expected linux bin dir ending with bin, got %s", linuxDir)
	}
}

func TestParseCreateArgs(t *testing.T) {
	opts, err := parseCreateArgs([]string{
		"--runtime", "cmspam/winq-emu",
		"--runtime-version", "v1.0.0",
		"dev-box",
		"-f",
	})
	if err != nil {
		t.Fatalf("parseCreateArgs failed: %v", err)
	}
	if opts.Name != "dev-box" || opts.RuntimeFlavor != "cmspam/winq-emu" || opts.RuntimeVersion != "v1.0.0" || !opts.Force {
		t.Errorf("unexpected parsed options: %+v", opts)
	}

	// Missing machine name must fail (no opinionated interactive wizard).
	if _, err := parseCreateArgs(nil); err == nil {
		t.Errorf("expected error when machine name is omitted")
	}

	// Removed OS/hardware preset flags must be rejected.
	for _, removed := range [][]string{
		{"box", "--os", "windows"},
		{"box", "--ram", "8G"},
		{"box", "--cores", "4"},
		{"box", "--headless"},
	} {
		if _, err := parseCreateArgs(removed); err == nil {
			t.Errorf("expected removed CLI flag %v to be rejected", removed)
		}
	}
}

func TestListRegisteredMachinesSupportsYAMLandYML(t *testing.T) {
	root := t.TempDir()
	for name, file := range map[string]string{"vm-one": "vm.yaml", "vm-two": "vm.yml"} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte("version: \"2\"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got := listRegisteredMachines(root)
	if len(got) != 2 {
		t.Fatalf("expected 2 machines (vm.yaml and vm.yml), got %+v", got)
	}
}

func TestSameFilePath(t *testing.T) {
	if !sameFilePath(`C:\Users\A\Programs\uvm\uvm.exe`, `c:\users\a\programs\uvm\uvm.exe`, "windows") {
		t.Error("expected case-insensitive match on windows")
	}
	if sameFilePath("/tmp/UVM", "/tmp/uvm", "linux") {
		t.Error("expected case-sensitive mismatch on linux")
	}
}

func TestResolveVMDirAcceptsDirectYAMLFile(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "custom.yaml")
	if err := os.WriteFile(cfgFile, []byte("version: \"2\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gotDir, gotFile, err := resolveVMDir(cfgFile)
	if err != nil {
		t.Fatalf("resolveVMDir(%s) failed: %v", cfgFile, err)
	}
	if gotDir != dir || gotFile != cfgFile {
		t.Errorf("got (%q, %q), want (%q, %q)", gotDir, gotFile, dir, cfgFile)
	}
}
