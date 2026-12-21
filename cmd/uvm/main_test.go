package main

import (
	"bytes"
	"github.com/jetzed/uvm/pkg/config"
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"
	"testing"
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
	winDir := resolveBinInstallDir("windows")
	wantSuffix := filepath.Join("Programs", "uvm")
	if !strings.HasSuffix(winDir, wantSuffix) {
		t.Errorf("expected windows install dir ending with %q (FOLDERID_UserProgramFiles), got %q", wantSuffix, winDir)
	}
	linuxDir := resolveBinInstallDir("linux")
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

func TestSelectRuntimeInteractiveAndUpdateYAML(t *testing.T) {
	runtimes := t.TempDir()
	suffix := ""
	if goruntime.GOOS == "windows" {
		suffix = ".exe"
	}
	rtBin := filepath.Join(runtimes, "omacom", "try-omarchy-windows", "v1.0.0", "winq-emu-alpha10-portable", "bin")
	if err := os.MkdirAll(rtBin, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtBin, "qemu-system-x86_64"+suffix), []byte("qemu"), 0600); err != nil {
		t.Fatal(err)
	}

	cfgFile := filepath.Join(t.TempDir(), "vm.yaml")
	orig := "# top comment\nversion: \"2\"\nname: \"lab\"\nruntime:\n  flavor: \"owner/repo\"\n  version: \"latest\"\n"
	if err := os.WriteFile(cfgFile, []byte(orig), 0600); err != nil {
		t.Fatal(err)
	}

	cfg := &config.VMConfig{Name: "lab", Machine: config.MachineConfig{Arch: "x86_64"}}
	var out bytes.Buffer

	// Answer option 1, decline saving ("n").
	env, rt, save, err := selectRuntimeInteractive(cfg, cfgFile, runtimes, "", strings.NewReader("1\nn\n"), &out)
	if err != nil {
		t.Fatalf("selectRuntimeInteractive failed: %v", err)
	}
	if env == nil || rt.Flavor != "omacom/try-omarchy-windows" || rt.Version != "v1.0.0" || save {
		t.Fatalf("unexpected selection result: env=%+v rt=%+v save=%v", env, rt, save)
	}

	// Answer option 1, confirm saving ("y"), and verify comments stay intact.
	out.Reset()
	_, rt2, save2, err := selectRuntimeInteractive(cfg, cfgFile, runtimes, "", strings.NewReader("1\ny\n"), &out)
	if err != nil || !save2 {
		t.Fatalf("expected save=true, got err=%v save=%v", err, save2)
	}
	if err := updateVMConfigRuntime(cfgFile, rt2); err != nil {
		t.Fatalf("updateVMConfigRuntime failed: %v", err)
	}
	updated, err := os.ReadFile(cfgFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(updated)
	if !strings.Contains(text, "# top comment") || !strings.Contains(text, "omacom/try-omarchy-windows") || !strings.Contains(text, "v1.0.0") {
		t.Errorf("unexpected updated vm.yaml:\n%s", text)
	}
}
