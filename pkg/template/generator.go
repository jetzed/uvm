package template

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"uvm/pkg/config"

	"gopkg.in/yaml.v3"
)

// CreateOptions captures user preferences when scaffolding a new VM configuration.
type CreateOptions struct {
	Name       string
	Profile    string // "linux" | "linux-server" | "windows"
	HostOS     string // "windows" | "linux" | "darwin" (defaults to host OS)
	HostArch   string // "amd64" | "arm64" (defaults to host CPU arch)
	Cores      int    // 0 uses safe profile minimum
	Memory     string // empty uses safe profile minimum
	DiskSize   string // empty uses safe profile minimum
	DiskFormat string // empty defaults to "qcow2"
	ISO        string // optional primary installer ISO path
	VirtioISO  string // optional VirtIO drivers ISO (unlocks VirtIO on Windows)
	QMPHost    string // empty defaults to "127.0.0.1"
	QMPPort    int    // 0 uses default 44000
	Headless   bool   // forces headless display and disabled audio
}

type guestMinimums struct {
	os       string
	cores    int
	memory   string
	diskSize string
}

var profileDefaults = map[string]guestMinimums{
	"linux": {
		os:       "linux",
		cores:    2,
		memory:   "4G",
		diskSize: "40G",
	},
	"linux-server": {
		os:       "linux",
		cores:    2,
		memory:   "2G",
		diskSize: "20G",
	},
	"windows": {
		os:       "windows",
		cores:    2,
		memory:   "4G",
		diskSize: "64G",
	},
}

// SupportedProfiles lists the built-in guest OS profiles.
func SupportedProfiles() []string {
	return []string{"linux", "linux-server", "windows"}
}

// BuildVMConfig synthesizes a tuned, fully editable VMConfig from Host capabilities and Guest profile.
func BuildVMConfig(opts CreateOptions) (*config.VMConfig, error) {
	profile := strings.ToLower(strings.TrimSpace(opts.Profile))
	if profile == "" {
		profile = "linux"
	}
	mins, ok := profileDefaults[profile]
	if !ok {
		return nil, fmt.Errorf("unsupported guest profile '%s' (supported: %s; note: macOS is supported as --host darwin)",
			opts.Profile, strings.Join(SupportedProfiles(), ", "))
	}

	if err := config.ValidateMachineName(opts.Name); err != nil {
		return nil, err
	}

	hostOS := strings.ToLower(strings.TrimSpace(opts.HostOS))
	if hostOS == "" {
		hostOS = runtime.GOOS
	}
	hostArch := strings.ToLower(strings.TrimSpace(opts.HostArch))
	if hostArch == "" {
		hostArch = runtime.GOARCH
	}

	cores := opts.Cores
	if cores <= 0 {
		cores = mins.cores
	}
	mem := strings.TrimSpace(opts.Memory)
	if mem == "" {
		mem = mins.memory
	}
	diskSize := strings.TrimSpace(opts.DiskSize)
	if diskSize == "" {
		diskSize = mins.diskSize
	}
	diskFormat := strings.ToLower(strings.TrimSpace(opts.DiskFormat))
	if diskFormat == "" {
		diskFormat = "qcow2"
	}
	diskPath := "disk." + diskFormat

	qmpHost := strings.TrimSpace(opts.QMPHost)
	if qmpHost == "" {
		qmpHost = "127.0.0.1"
	}
	qmpPort := opts.QMPPort
	if qmpPort == 0 {
		qmpPort = 44000
	}

	var isos []string
	if strings.TrimSpace(opts.ISO) != "" {
		isos = append(isos, strings.TrimSpace(opts.ISO))
	}
	if strings.TrimSpace(opts.VirtioISO) != "" {
		isos = append(isos, strings.TrimSpace(opts.VirtioISO))
	}

	glFalse := false
	glTrue := true

	cfg := &config.VMConfig{
		Version: "1",
		Name:    opts.Name,
		OS:      mins.os,
		Machine: config.MachineConfig{
			Arch:    "x86_64",
			Chipset: "q35",
		},
		Hardware: config.HardwareConfig{
			CPU: config.CPUConfig{
				Cores:   cores,
				Sockets: 1,
				Threads: 1,
				Model:   "host",
			},
			Memory: config.MemoryConfig{
				Size:              mem,
				Balloon:           true,
				FreePageReporting: true,
			},
		},
		Firmware: config.FirmwareConfig{
			Type: "uefi",
			Vars: "edk2-i386-vars.fd",
		},
		QMP: config.QMPConfig{
			Host: qmpHost,
			Port: qmpPort,
		},
	}

	applyGuestProfileDefaults(cfg, profile, diskPath, diskSize, diskFormat, isos, opts.VirtioISO != "", &glTrue, &glFalse)
	tuneForHost(cfg, profile, hostOS, hostArch, opts.VirtioISO != "", &glTrue, &glFalse)

	if opts.Headless {
		cfg.Graphics.Mode = "headless"
		cfg.Graphics.Display = "none"
		cfg.Graphics.GL = &glFalse
		cfg.Graphics.HostMemory = ""
		cfg.Peripherals.Audio = "none"
		cfg.Peripherals.Pointer = "none"
	}

	config.ApplyDefaults(cfg)
	if err := config.ValidateVMConfig(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func applyGuestProfileDefaults(cfg *config.VMConfig, profile, diskPath, diskSize, diskFormat string, isos []string, hasVirtioISO bool, glTrue, glFalse *bool) {
	switch profile {
	case "linux":
		cfg.Machine.RTCBase = "utc"
		cfg.Acceleration.Mode = "raw-native"
		cfg.Storage = config.StorageConfig{
			Disks: []config.DiskConfig{{
				Path:      diskPath,
				Size:      diskSize,
				Format:    diskFormat,
				Interface: "virtio",
				Cache:     "writeback",
				AIO:       "threads",
				Discard:   "unmap",
			}},
			ISOs: isos,
		}
		cfg.Network = config.NetworkConfig{
			Mode:  "nat-portfwd",
			Model: "virtio-net-pci",
			Ports: []config.PortConfig{{Host: 2222, Guest: 22, Protocol: "tcp"}},
		}
		cfg.Peripherals = config.PeripheralsConfig{
			Audio:    "virtio",
			Pointer:  "tablet-pinch",
			Keyboard: "virtio",
			RNG:      true,
		}

	case "linux-server":
		cfg.Machine.RTCBase = "utc"
		cfg.Acceleration.Mode = "raw-native"
		cfg.Graphics = config.GraphicsConfig{
			Mode:    "headless",
			Display: "none",
			GL:      glFalse,
		}
		cfg.Storage = config.StorageConfig{
			Disks: []config.DiskConfig{{
				Path:      diskPath,
				Size:      diskSize,
				Format:    diskFormat,
				Interface: "virtio",
				Cache:     "writeback",
				AIO:       "threads",
				Discard:   "unmap",
			}},
			ISOs: isos,
		}
		cfg.Network = config.NetworkConfig{
			Mode:  "nat-portfwd",
			Model: "virtio-net-pci",
			Ports: []config.PortConfig{{Host: 2222, Guest: 22, Protocol: "tcp"}},
		}
		cfg.Peripherals = config.PeripheralsConfig{
			Audio:    "none",
			Pointer:  "none",
			Keyboard: "ps2",
			RNG:      true,
		}
		cfg.Logging = config.LoggingConfig{
			Enabled:   true,
			QemuLog:   "qemu.log",
			SerialLog: "serial0.log",
		}

	case "windows":
		cfg.Machine.RTCBase = "localtime"
		cfg.Acceleration.Mode = "hyperv-safe"

		// Use NVMe + e1000e + standard VGA for zero-extra-ISO inbox compatibility,
		// or full VirtIO stack when the user supplies virtio-win.iso.
		diskIface := "nvme"
		nicModel := "e1000e"
		gfxMode := "vga"
		if hasVirtioISO {
			diskIface = "virtio"
			nicModel = "virtio-net-pci"
			gfxMode = "virtio-2d"
		}

		cfg.Graphics = config.GraphicsConfig{
			Mode:    gfxMode,
			Display: "sdl",
			GL:      glFalse,
		}
		cfg.Storage = config.StorageConfig{
			Disks: []config.DiskConfig{{
				Path:      diskPath,
				Size:      diskSize,
				Format:    diskFormat,
				Interface: diskIface,
				Cache:     "writeback",
				AIO:       "threads",
				Discard:   "unmap",
			}},
			ISOs: isos,
		}
		cfg.Network = config.NetworkConfig{
			Mode:  "nat-portfwd",
			Model: nicModel,
			Ports: []config.PortConfig{{Host: 3390, Guest: 3389, Protocol: "tcp"}},
		}
		cfg.Peripherals = config.PeripheralsConfig{
			Audio:    "intel-hda",
			Pointer:  "tablet",
			Keyboard: "usb",
			RNG:      true,
		}
	}
}

func tuneForHost(cfg *config.VMConfig, profile, hostOS, hostArch string, hasVirtioISO bool, glTrue, glFalse *bool) {
	switch hostOS {
	case "windows":
		cfg.Runtime = config.RuntimeConfig{Flavor: "winq-emu", Version: "alpha10"}
		cfg.Acceleration.Backend = "whpx"
		cfg.Peripherals.AudioBackend = "sdl"
		if profile == "linux" {
			cfg.Graphics = config.GraphicsConfig{
				Mode:       "venus-3d",
				HostMemory: "4G",
				Display:    "sdl",
				GL:         glTrue,
			}
		}

	case "linux":
		cfg.Runtime = config.RuntimeConfig{Flavor: "system", Version: "default"}
		cfg.Acceleration.Backend = "kvm"
		cfg.Peripherals.AudioBackend = "pa"
		if profile != "linux-server" {
			cfg.Graphics.Display = "gtk"
		}
		if profile == "linux" {
			cfg.Graphics = config.GraphicsConfig{
				Mode:    "virgl-3d",
				Display: "gtk",
				GL:      glTrue,
			}
		}

	case "darwin":
		cfg.Runtime = config.RuntimeConfig{Flavor: "system", Version: "default"}
		cfg.Acceleration.Backend = "hvf"
		cfg.Peripherals.AudioBackend = "coreaudio"

		if hostArch == "arm64" {
			cfg.Machine.Arch = "aarch64"
			cfg.Machine.Chipset = "virt"
			cfg.Firmware.Vars = "edk2-arm-vars.fd"
			if profile == "windows" {
				// Apple Silicon ARM64 HVF does not use x86 Hyper-V enlightenments
				cfg.Acceleration.Mode = "raw-native"
			}
		}

		if profile != "linux-server" {
			gfxMode := "virtio-2d"
			if profile == "windows" && !hasVirtioISO && hostArch != "arm64" {
				gfxMode = "vga"
			}
			cfg.Graphics = config.GraphicsConfig{
				Mode:    gfxMode,
				Display: "cocoa",
				GL:      glFalse,
			}
		}
	}
}

// RenderVMConfigYAML serializes a VMConfig into readable YAML with quick-edit guidance header.
func RenderVMConfigYAML(cfg *config.VMConfig) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		return "", fmt.Errorf("failed to encode vm config: %w", err)
	}
	_ = enc.Close()

	header := fmt.Sprintf(`# UVM Virtual Machine Configuration (Schema v%s)
# Quick edits before first 'uvm start %s':
#   - Increase RAM : hardware.memory.size (e.g. "8G", "16G")
#   - Adjust vCPUs : hardware.cpu.cores
#   - Resize Disk  : storage.disks[0].size (disk is auto-created on first start)
#   - Enable Logs  : logging.enabled: true (writes qemu.log & serial0.log)
#   - Boot ISO     : storage.isos

`, cfg.Version, cfg.Name)

	return header + buf.String(), nil
}
