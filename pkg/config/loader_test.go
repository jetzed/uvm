package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestLoadVMConfigSchemaV2(t *testing.T) {
	yamlContent := `
version: "2"
name: "test-vm"
os: "windows"
runtime:
  flavor: "cmspam/winq-emu"
  version: "alpha10"
hardware:
  cpu:
    cores: 4
  memory:
    size: "12G"
graphics:
  mode: "venus-3d"
storage:
  disks:
    - path: "disk.raw"
      size: "60G"
network:
  mode: "nat-portfwd"
  ports:
    - host: 2223
      guest: 22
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
	// Neutral OS-agnostic defaults must NOT branch on cfg.OS ("windows").
	if cfg.Machine.RTCBase != "utc" {
		t.Errorf("expected neutral default rtc_base 'utc', got %q", cfg.Machine.RTCBase)
	}
	if cfg.Acceleration.Mode != "tcg" {
		t.Errorf("expected neutral default accel 'tcg', got %q", cfg.Acceleration.Mode)
	}
	if cfg.Peripherals.Audio != "none" {
		t.Errorf("expected neutral default audio 'none', got %q", cfg.Peripherals.Audio)
	}
	if len(cfg.Storage.Disks) != 1 || cfg.Storage.Disks[0].Format != "raw" {
		t.Errorf("expected disk format 'raw', got %+v", cfg.Storage.Disks)
	}
	if len(cfg.Network.Ports) != 1 || cfg.Network.Ports[0].Host != 2223 {
		t.Errorf("expected port forward 2223, got %+v", cfg.Network.Ports)
	}
}

func TestValidationErrors(t *testing.T) {
	testCases := []struct {
		name string
		yaml string
	}{
		{"legacy schema v1 rejected", "version: \"1\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\n"},
		{"empty name", "version: \"2\"\nname: \"\"\nruntime:\n  flavor: \"owner/repo\"\n"},
		{"invalid chars in name", "version: \"2\"\nname: \"my vm with spaces\"\nruntime:\n  flavor: \"owner/repo\"\n"},
		{"path traversal in name", "version: \"2\"\nname: \"../bad\"\nruntime:\n  flavor: \"owner/repo\"\n"},
		{"missing runtime flavor and executable", "version: \"2\"\nname: \"valid\"\n"},
		{"legacy flat runtime flavor rejected", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"winq-emu\"\n"},
		{"path traversal in runtime owner", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"../repo\"\n"},
		{"path traversal in runtime version", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\n  version: \"../../evil\"\n"},
		{"invalid memory size", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nhardware:\n  memory:\n    size: \"0G\"\n"},
		{"invalid accel mode", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nacceleration:\n  mode: \"non-existent\"\n"},
		{"invalid display backend", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\ngraphics:\n  display: \"x11\"\n"},
		{"invalid firmware type", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nfirmware:\n  type: \"coreboot\"\n"},
		{"invalid disk format", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nstorage:\n  disks:\n    - path: \"a.qcow2\"\n      format: \"iso\"\n"},
		{"invalid disk size", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nstorage:\n  disks:\n    - path: \"a.qcow2\"\n      size: \"big\"\n"},
		{"invalid port range", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nnetwork:\n  ports:\n    - host: 70000\n      guest: 22\n"},
		{"invalid port protocol", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nnetwork:\n  ports:\n    - host: 2222\n      guest: 22\n      protocol: \"icmp\"\n"},
		{"invalid audio mode", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nperipherals:\n  audio: \"oss\"\n"},
		{"invalid pointer mode", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nperipherals:\n  pointer: \"touchpad\"\n"},
		{"invalid keyboard mode", "version: \"2\"\nname: \"valid\"\nruntime:\n  flavor: \"owner/repo\"\nperipherals:\n  keyboard: \"bt\"\n"},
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

func TestCompactYAMLSerializationOmitsEmptyOptionalFields(t *testing.T) {
	glFalse := false
	cfg := &VMConfig{
		Version: SchemaVersion,
		Name:    "compact-vm",
		OS:      "other",
		Machine: MachineConfig{Arch: "x86_64", Chipset: "q35", RTCBase: "utc"},
		Runtime: RuntimeConfig{Flavor: "cmspam/winq-emu", Version: "latest"},
		Hardware: HardwareConfig{
			CPU:    CPUConfig{Cores: 2, Model: "host"},
			Memory: MemoryConfig{Size: "4G"},
		},
		Acceleration: AccelConfig{Mode: "tcg", Backend: "auto"},
		Graphics:     GraphicsConfig{Mode: "vga", Display: "sdl", GL: &glFalse},
		Storage: StorageConfig{
			Disks: []DiskConfig{{Path: "disk.qcow2", Size: "40G", Format: "qcow2", Interface: "virtio"}},
		},
		Firmware: FirmwareConfig{Type: "uefi", Vars: "edk2-i386-vars.fd"},
		Network:  NetworkConfig{Mode: "nat", Model: "virtio-net-pci"},
		Peripherals: PeripheralsConfig{
			Audio: "none", Pointer: "tablet", Keyboard: "usb", RNG: true,
		},
		QMP: QMPConfig{Host: "127.0.0.1", Port: 44001},
	}

	raw, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatalf("yaml.Marshal failed: %v", err)
	}
	text := string(raw)

	for _, unwanted := range []string{
		"process_name:",
		"boot_menu:",
		"executable:",
		"kernel_irqchip:",
		"cpu_flags:",
		"shared_folder:",
		"webcam:",
		"socket:",
		"extra_args:",
	} {
		if strings.Contains(text, unwanted) {
			t.Errorf("did not expect empty optional key %q in serialized YAML:\n%s", unwanted, text)
		}
	}

	for _, required := range []string{"gl: false", "isos: []", "enabled: false"} {
		if !strings.Contains(text, required) {
			t.Errorf("expected explicit field %q to remain in serialized YAML:\n%s", required, text)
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

	// Missing config.yaml returns (nil, nil) and must not create the file.
	missingPath := filepath.Join(t.TempDir(), "config.yaml")
	uc, err := LoadUserConfig(missingPath)
	if err != nil || uc != nil {
		t.Fatalf("expected (nil, nil) for missing user config, got (%+v, %v)", uc, err)
	}
	if _, statErr := os.Stat(missingPath); !os.IsNotExist(statErr) {
		t.Errorf("LoadUserConfig must never create config.yaml automatically")
	}

	// Valid lazy config.yaml loads cleanly.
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
