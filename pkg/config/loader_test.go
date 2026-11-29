package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestLoadVMConfig(t *testing.T) {
	yamlContent := `
name: "test-arch"
os: "linux"
hardware:
  cpu:
    cores: 4
  memory:
    size: "12G"
graphics:
  mode: "venus-3d"
storage:
  disks:
    - path: "arch.raw"
      size: "60G"
network:
  mode: "nat-portfwd"
  ports:
    - host: 2223
      guest: 22
`
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, "vm.yaml")
	if err := os.WriteFile(confPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("failed to write test yaml: %v", err)
	}

	cfg, err := LoadVMConfig(confPath)
	if err != nil {
		t.Fatalf("LoadVMConfig failed: %v", err)
	}

	if cfg.Name != "test-arch" {
		t.Errorf("expected name 'test-arch', got '%s'", cfg.Name)
	}
	if cfg.Hardware.CPU.Cores != 4 {
		t.Errorf("expected 4 cores, got %d", cfg.Hardware.CPU.Cores)
	}
	if cfg.Hardware.Memory.Size != "12G" {
		t.Errorf("expected memory '12G', got '%s'", cfg.Hardware.Memory.Size)
	}
	if cfg.Acceleration.Mode != "raw-native" {
		t.Errorf("expected default accel 'raw-native' for Linux, got '%s'", cfg.Acceleration.Mode)
	}
	if len(cfg.Storage.Disks) != 1 || cfg.Storage.Disks[0].Format != "raw" {
		t.Errorf("expected disk format 'raw', got '%s'", cfg.Storage.Disks[0].Format)
	}
	if len(cfg.Network.Ports) != 1 || cfg.Network.Ports[0].Host != 2223 {
		t.Errorf("expected port forward 2223, got %d", cfg.Network.Ports[0].Host)
	}
}

func TestValidationErrors(t *testing.T) {
	testCases := []struct {
		name string
		yaml string
	}{
		{"empty name", `name: ""`},
		{"invalid chars in name", `name: "my vm with spaces"`},
		{"path traversal in name", `name: "../bad"`},
		{"invalid accel mode", "name: \"valid\"\nacceleration:\n  mode: \"non-existent\"\n"},
	}

	for _, tc := range testCases {
		tmpDir := t.TempDir()
		confPath := filepath.Join(tmpDir, "vm.yaml")
		if err := os.WriteFile(confPath, []byte(tc.yaml), 0644); err != nil {
			t.Fatalf("failed to write test yaml: %v", err)
		}
		_, err := LoadVMConfig(confPath)
		if err == nil {
			t.Errorf("expected validation error for case '%s', got nil", tc.name)
		}
	}
}

func TestCompactYAMLSerializationOmitsEmptyOptionalFields(t *testing.T) {
	glFalse := false
	cfg := &VMConfig{
		Version: "1",
		Name:    "compact-win",
		OS:      "windows",
		Machine: MachineConfig{Arch: "x86_64", Chipset: "q35", RTCBase: "localtime"},
		Runtime: RuntimeConfig{Flavor: "winq-emu", Version: "alpha10"},
		Hardware: HardwareConfig{
			CPU:    CPUConfig{Cores: 2, Model: "host"},
			Memory: MemoryConfig{Size: "4G", Balloon: true, FreePageReporting: true},
		},
		Acceleration: AccelConfig{Mode: "hyperv-safe", Backend: "whpx"},
		Graphics:     GraphicsConfig{Mode: "vga", Display: "sdl", GL: &glFalse},
		Storage: StorageConfig{
			Disks: []DiskConfig{{Path: "disk.qcow2", Size: "64G", Format: "qcow2", Interface: "nvme"}},
		},
		Firmware: FirmwareConfig{Type: "uefi", Vars: "edk2-i386-vars.fd"},
		Network:  NetworkConfig{Mode: "nat-portfwd", Model: "e1000e"},
		Peripherals: PeripheralsConfig{
			Audio: "intel-hda", Pointer: "tablet", Keyboard: "usb", RNG: true,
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
