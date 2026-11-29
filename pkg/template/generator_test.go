package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uvm/pkg/compiler"
	"uvm/pkg/config"
)

func TestBuildVMConfigHostGuestMatrix(t *testing.T) {
	hosts := []struct {
		os   string
		arch string
		acc  string
	}{
		{"windows", "amd64", "whpx"},
		{"linux", "amd64", "kvm"},
		{"darwin", "amd64", "hvf"},
		{"darwin", "arm64", "hvf"},
	}
	profiles := []string{"linux", "windows"}

	for _, h := range hosts {
		for _, prof := range profiles {
			virtioCases := []string{""}
			if prof == "windows" {
				virtioCases = []string{"", "virtio-win.iso"}
			}

			for _, virtio := range virtioCases {
				name := strings.Join([]string{prof, h.os, h.arch}, "-")
				if virtio != "" {
					name += "-vio"
				}
				cfg, err := BuildVMConfig(CreateOptions{
					Name:      name,
					Profile:   prof,
					HostOS:    h.os,
					HostArch:  h.arch,
					ISO:       "installer.iso",
					VirtioISO: virtio,
				})
				if err != nil {
					t.Fatalf("BuildVMConfig(%s) failed: %v", name, err)
				}

				if cfg.Acceleration.Backend != h.acc {
					t.Errorf("[%s] expected accel backend %s, got %s", name, h.acc, cfg.Acceleration.Backend)
				}

				if cfg.Hardware.CPU.Cores != 2 || cfg.Hardware.Memory.Size != "4G" {
					t.Errorf("[%s] expected sweet-spot 2 vCPU / 4G RAM, got %d / %s",
						name, cfg.Hardware.CPU.Cores, cfg.Hardware.Memory.Size)
				}
				if cfg.Logging.Enabled {
					t.Errorf("[%s] expected opt-in logging disabled by default", name)
				}

				switch prof {
				case "linux":
					if cfg.Storage.Disks[0].Size != "40G" || cfg.Storage.Disks[0].Format != "qcow2" {
						t.Errorf("[%s] unexpected linux disk defaults: %+v", name, cfg.Storage.Disks[0])
					}
				case "windows":
					if cfg.Storage.Disks[0].Size != "64G" || cfg.Storage.Disks[0].Format != "qcow2" {
						t.Errorf("[%s] unexpected windows disk defaults: %+v", name, cfg.Storage.Disks[0])
					}
					if virtio == "" {
						if cfg.Storage.Disks[0].Interface != "nvme" || cfg.Network.Model != "e1000e" {
							t.Errorf("[%s] expected inbox NVMe + e1000e, got iface=%s nic=%s",
								name, cfg.Storage.Disks[0].Interface, cfg.Network.Model)
						}
					} else {
						if cfg.Storage.Disks[0].Interface != "virtio" || cfg.Network.Model != "virtio-net-pci" || len(cfg.Storage.ISOs) != 2 {
							t.Errorf("[%s] expected VirtIO stack + 2 ISOs, got iface=%s nic=%s isos=%v",
								name, cfg.Storage.Disks[0].Interface, cfg.Network.Model, cfg.Storage.ISOs)
						}
					}
				}

				if h.os == "darwin" && h.arch == "arm64" {
					if cfg.Machine.Arch != "aarch64" || cfg.Machine.Chipset != "virt" || cfg.Firmware.Vars != "edk2-arm-vars.fd" {
						t.Errorf("[%s] expected aarch64/virt/edk2-arm-vars.fd, got arch=%s chipset=%s vars=%s",
							name, cfg.Machine.Arch, cfg.Machine.Chipset, cfg.Firmware.Vars)
					}
					if prof == "windows" && cfg.Acceleration.Mode != "raw-native" {
						t.Errorf("[%s] expected raw-native accel on Apple Silicon Windows, got %s", name, cfg.Acceleration.Mode)
					}
				}

				// Round-trip serialize -> LoadVMConfig -> Compile
				rendered, err := RenderVMConfigYAML(cfg)
				if err != nil {
					t.Fatalf("[%s] RenderVMConfigYAML failed: %v", name, err)
				}
				yamlPath := filepath.Join(t.TempDir(), "vm.yaml")
				if err := os.WriteFile(yamlPath, []byte(rendered), 0644); err != nil {
					t.Fatalf("[%s] write failed: %v", name, err)
				}
				loaded, err := config.LoadVMConfig(yamlPath)
				if err != nil {
					t.Fatalf("[%s] LoadVMConfig failed: %v\nYAML:\n%s", name, err, rendered)
				}
				if _, err := compiler.Compile(loaded, "/opt/qemu/share", "tcp:127.0.0.1:44000"); err != nil {
					t.Fatalf("[%s] Compile failed: %v", name, err)
				}
			}
		}
	}
}

func TestBuildVMConfigErrorsAndOverrides(t *testing.T) {
	for _, unsupported := range []string{"macos", "linux-server"} {
		if _, err := BuildVMConfig(CreateOptions{Name: "bad-guest", Profile: unsupported}); err == nil {
			t.Errorf("expected error for unsupported guest profile %q", unsupported)
		}
	}

	if _, err := BuildVMConfig(CreateOptions{Name: "../bad", Profile: "linux"}); err == nil {
		t.Error("expected error for invalid machine name")
	}

	cfg, err := BuildVMConfig(CreateOptions{
		Name:       "custom-box",
		Profile:    "linux",
		HostOS:     "linux",
		HostArch:   "amd64",
		Cores:      8,
		Memory:     "16G",
		DiskSize:   "120G",
		DiskFormat: "raw",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Hardware.CPU.Cores != 8 || cfg.Hardware.Memory.Size != "16G" {
		t.Errorf("expected 8 cores and 16G RAM, got %d / %s", cfg.Hardware.CPU.Cores, cfg.Hardware.Memory.Size)
	}
	if cfg.Storage.Disks[0].Format != "raw" || cfg.Storage.Disks[0].Path != "disk.raw" || cfg.Storage.Disks[0].Size != "120G" {
		t.Errorf("unexpected custom disk config: %+v", cfg.Storage.Disks[0])
	}
}

func TestDocsExamplesLoadAndCompile(t *testing.T) {
	for _, example := range []string{"linux.yaml", "windows.yaml"} {
		path := filepath.Join("..", "..", "docs", "examples", example)
		cfg, err := config.LoadVMConfig(path)
		if err != nil {
			t.Fatalf("failed to load %s: %v", path, err)
		}
		if _, err := compiler.Compile(cfg, "/opt/qemu/share", "tcp:127.0.0.1:44000"); err != nil {
			t.Fatalf("failed to compile %s: %v", path, err)
		}
	}
}
