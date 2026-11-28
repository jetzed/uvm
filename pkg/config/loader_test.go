package config

import (
	"os"
	"path/filepath"
	"testing"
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
