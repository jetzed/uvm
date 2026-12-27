package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadVMConfigSchemaV3(t *testing.T) {
	yamlContent := `
version: "3"
name: "test-vm"
profiles:
  - name: "base"
    default: true
    runtime:
      flavor: "cmspam/winq-emu"
      version: "alpha10"
    disks:
      - path: "disk.raw"
        size: "60G"
    args:
      - "-smp 4"
      - "-m 12G"
      - "-qmp tcp:127.0.0.1:44001,server,nowait"
  - name: "light"
    extends: "base"
    args:
      - "-smp 2"
      - "-m 4G"
`
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, "vm.yaml")
	if err := os.WriteFile(confPath, []byte(yamlContent), 0600); err != nil {
		t.Fatalf("failed to write test yaml: %v", err)
	}

	cfg, err := LoadVMConfig(confPath)
	if err != nil {
		t.Fatalf("LoadVMConfig failed: %v", err)
	}

	if cfg.Version != SchemaVersion {
		t.Errorf("expected version %q, got %q", SchemaVersion, cfg.Version)
	}
	if len(cfg.Profiles) != 2 {
		t.Fatalf("expected 2 profiles, got %d", len(cfg.Profiles))
	}

	def, _, err := SelectDefaultProfile(cfg)
	if err != nil {
		t.Fatalf("SelectDefaultProfile failed: %v", err)
	}
	if def.Name != "base" || def.Arch != "x86_64" {
		t.Errorf("unexpected default profile: %+v", def)
	}
	if len(def.Disks) != 1 || def.Disks[0].Format != "raw" {
		t.Errorf("expected auto-detected disk format 'raw', got %+v", def.Disks)
	}

	light, err := ResolveProfile(cfg, "light")
	if err != nil {
		t.Fatalf("ResolveProfile(light) failed: %v", err)
	}
	if light.Runtime == nil || light.Runtime.Flavor != "cmspam/winq-emu" {
		t.Errorf("expected light profile to inherit runtime, got %+v", light.Runtime)
	}
	wantArgs := []string{"-smp 2", "-m 4G", "-qmp tcp:127.0.0.1:44001,server,nowait"}
	if !reflect.DeepEqual(light.Args, wantArgs) {
		t.Errorf("unexpected merged args:\ngot:  %#v\nwant: %#v", light.Args, wantArgs)
	}
}

func TestValidationErrors(t *testing.T) {
	testCases := []struct {
		name string
		yaml string
	}{
		{"legacy schema v2 rejected", "version: \"2\"\nname: \"valid\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"owner/repo\"\n"},
		{"empty name", "version: \"3\"\nname: \"\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"owner/repo\"\n"},
		{"invalid chars in name", "version: \"3\"\nname: \"my vm with spaces\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"owner/repo\"\n"},
		{"path traversal in name", "version: \"3\"\nname: \"../bad\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"owner/repo\"\n"},
		{"no profiles", "version: \"3\"\nname: \"valid\"\nprofiles: []\n"},
		{"legacy flat runtime flavor rejected", "version: \"3\"\nname: \"valid\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"winq-emu\"\n"},
		{"path traversal in runtime owner", "version: \"3\"\nname: \"valid\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"../repo\"\n"},
		{"path traversal in runtime version", "version: \"3\"\nname: \"valid\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"owner/repo\"\n      version: \"../../evil\"\n"},
		{"invalid disk format", "version: \"3\"\nname: \"valid\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"owner/repo\"\n    disks:\n      - path: \"a.qcow2\"\n        format: \"iso\"\n"},
		{"invalid disk size", "version: \"3\"\nname: \"valid\"\nprofiles:\n  - name: \"base\"\n    runtime:\n      flavor: \"owner/repo\"\n    disks:\n      - path: \"a.qcow2\"\n        size: \"big\"\n"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			confPath := filepath.Join(t.TempDir(), "vm.yaml")
			if err := os.WriteFile(confPath, []byte(tc.yaml), 0600); err != nil {
				t.Fatalf("failed to write test yaml: %v", err)
			}
			if _, err := LoadVMConfig(confPath); err == nil {
				t.Errorf("expected validation error for %q, got nil", tc.name)
			}
		})
	}
}

func TestResolveProfileCycleAndMissingParent(t *testing.T) {
	cycleCfg := &VMConfig{
		Version: SchemaVersion,
		Name:    "cycle",
		Profiles: []ProfileConfig{
			{Name: "a", Extends: "b"},
			{Name: "b", Extends: "a"},
		},
	}
	if _, err := ResolveProfile(cycleCfg, "a"); err == nil {
		t.Error("expected error for cyclic inheritance")
	}

	missingCfg := &VMConfig{
		Version: SchemaVersion,
		Name:    "missing",
		Profiles: []ProfileConfig{
			{Name: "child", Extends: "ghost"},
		},
	}
	if _, err := ResolveProfile(missingCfg, "child"); err == nil {
		t.Error("expected error for missing parent profile")
	}
}

func TestExtractQMPFromArgs(t *testing.T) {
	net, addr, ok := ExtractQMPFromArgs([]string{"-m 4G", "-qmp tcp:127.0.0.1:4444,server,nowait"})
	if !ok || net != "tcp" || addr != "127.0.0.1:4444" {
		t.Fatalf("unexpected TCP QMP extraction: (%q, %q, %v)", net, addr, ok)
	}

	net, addr, ok = ExtractQMPFromArgs([]string{"-qmp", "unix:/tmp/vm.sock,server,nowait"})
	if !ok || net != "unix" || addr != "/tmp/vm.sock" {
		t.Fatalf("unexpected unix QMP extraction: (%q, %q, %v)", net, addr, ok)
	}

	if _, _, ok := ExtractQMPFromArgs([]string{"-m 4G"}); ok {
		t.Fatal("expected ok=false when -qmp is absent")
	}
}

func TestParseRepoFlavor(t *testing.T) {
	owner, repo, err := ParseRepoFlavor("https://github.com/cmspam/winq-emu.git")
	if err != nil || owner != "cmspam" || repo != "winq-emu" {
		t.Fatalf("unexpected ParseRepoFlavor result: (%q, %q, %v)", owner, repo, err)
	}
	for _, bad := range []string{"", "winq-emu", "a/b/c", "../b", "a/..", "a/b?x=1", "a/."} {
		if _, _, err := ParseRepoFlavor(bad); err == nil {
			t.Errorf("expected ParseRepoFlavor(%q) to fail", bad)
		}
	}
}

func TestGetStandardPathsForOS(t *testing.T) {
	win := getStandardPathsForOS("windows", `C:\Users\alice`, `C:\Users\alice\AppData\Local`, "", "")
	if win.Machines != filepath.Join(`C:\Users\alice`, "uvm", "machines") {
		t.Errorf("expected Windows machines under USERPROFILE\\uvm\\machines, got %q", win.Machines)
	}
	if win.Runtimes != filepath.Join(`C:\Users\alice\AppData\Local`, "uvm", "runtimes") {
		t.Errorf("expected Windows runtimes under LOCALAPPDATA\\uvm\\runtimes, got %q", win.Runtimes)
	}
	if win.Cache != filepath.Join(`C:\Users\alice\AppData\Local`, "uvm", "cache") {
		t.Errorf("expected Windows cache under LOCALAPPDATA\\uvm\\cache, got %q", win.Cache)
	}

	lin := getStandardPathsForOS("linux", "/home/alice", "", "/data", "/cache")
	if lin.Machines != filepath.Join("/data", "uvm", "machines") ||
		lin.Runtimes != filepath.Join("/data", "uvm", "runtimes") ||
		lin.Cache != filepath.Join("/cache", "uvm") {
		t.Errorf("unexpected Linux XDG paths: %+v", lin)
	}
}

func TestValidateAssetPatternAndUserConfig(t *testing.T) {
	for _, good := range []string{"", "winq-emu-alpha10-portable.zip", "winq-emu-*-portable.zip"} {
		if err := ValidateAssetPattern(good); err != nil {
			t.Errorf("expected ValidateAssetPattern(%q) to pass, got %v", good, err)
		}
	}
	for _, bad := range []string{"../evil.zip", "dir/file.zip", `dir\file.zip`, "[unclosed"} {
		if err := ValidateAssetPattern(bad); err == nil {
			t.Errorf("expected ValidateAssetPattern(%q) to fail", bad)
		}
	}

	missingPath := filepath.Join(t.TempDir(), "config.yaml")
	uc, err := LoadUserConfig(missingPath)
	if err != nil || uc != nil {
		t.Fatalf("expected (nil, nil) for missing user config, got (%+v, %v)", uc, err)
	}
	if _, statErr := os.Stat(missingPath); !os.IsNotExist(statErr) {
		t.Errorf("LoadUserConfig must never create config.yaml automatically")
	}

	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	body := "default_runtime:\n  flavor: \"omacom/try-omarchy-windows\"\n  version: \"v1.0.0\"\n  asset: \"winq-emu-*-portable.zip\"\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	uc, err = LoadUserConfig(cfgPath)
	if err != nil || uc == nil || uc.DefaultRuntime.Flavor != "omacom/try-omarchy-windows" || uc.DefaultRuntime.Asset != "winq-emu-*-portable.zip" {
		t.Fatalf("unexpected LoadUserConfig result: (%+v, %v)", uc, err)
	}
}
