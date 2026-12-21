package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"go.yaml.in/yaml/v3"
)

// LoadVMConfig reads and parses a vm.yaml configuration file from disk with strict validation.
func LoadVMConfig(filePath string) (*VMConfig, error) {
	cfg, err := LoadVMConfigRaw(filePath)
	if err != nil {
		return nil, err
	}
	ApplyDefaults(cfg)
	if err := ValidateVMConfig(cfg); err != nil {
		return nil, fmt.Errorf("invalid vm config in %s: %w", filePath, err)
	}
	return cfg, nil
}

// LoadVMConfigRaw reads and unmarshals vm.yaml without applying defaults or validating runtime presence.
func LoadVMConfigRaw(filePath string) (*VMConfig, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read vm config at %s: %w", filePath, err)
	}
	var cfg VMConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse YAML in %s: %w", filePath, err)
	}
	return &cfg, nil
}

// ApplyDefaults assigns neutral, OS-agnostic defaults to unpopulated fields.
// No distribution presets, runtime repositories, or guest service ports are assumed.
func ApplyDefaults(cfg *VMConfig) {
	if cfg.Version == "" {
		cfg.Version = SchemaVersion
	}
	if cfg.Machine.Arch == "" {
		cfg.Machine.Arch = "x86_64"
	}
	if cfg.Machine.Chipset == "" {
		if cfg.Machine.Arch == "aarch64" {
			cfg.Machine.Chipset = "virt"
		} else {
			cfg.Machine.Chipset = "q35"
		}
	}
	if cfg.Machine.RTCBase == "" {
		cfg.Machine.RTCBase = "utc"
	}
	if cfg.Runtime.Executable == "" && cfg.Runtime.Flavor != "" && strings.TrimSpace(cfg.Runtime.Version) == "" {
		cfg.Runtime.Version = "latest"
	}
	if cfg.Hardware.CPU.Cores <= 0 {
		cfg.Hardware.CPU.Cores = 2
	}
	if cfg.Hardware.CPU.Sockets <= 0 {
		cfg.Hardware.CPU.Sockets = 1
	}
	if cfg.Hardware.CPU.Threads <= 0 {
		cfg.Hardware.CPU.Threads = 1
	}
	if cfg.Hardware.CPU.Model == "" {
		cfg.Hardware.CPU.Model = "host"
	}
	if cfg.Hardware.Memory.Size == "" {
		cfg.Hardware.Memory.Size = "4G"
	}
	if cfg.Acceleration.Mode == "" {
		cfg.Acceleration.Mode = "tcg"
	}
	if cfg.Acceleration.Backend == "" {
		cfg.Acceleration.Backend = "auto"
	}
	if cfg.Graphics.Mode == "" {
		cfg.Graphics.Mode = "vga"
	}
	if cfg.Graphics.Display == "" {
		cfg.Graphics.Display = "sdl"
	}
	if cfg.Graphics.GL == nil {
		gl := cfg.Graphics.Mode == "venus-3d" || cfg.Graphics.Mode == "virgl-3d"
		cfg.Graphics.GL = &gl
	}
	if cfg.Graphics.Mode == "venus-3d" && cfg.Graphics.HostMemory == "" {
		cfg.Graphics.HostMemory = "4G"
	}
	if cfg.Firmware.Type == "" {
		cfg.Firmware.Type = "uefi"
	}
	if cfg.Firmware.Type == "uefi" && cfg.Firmware.Vars == "" {
		if cfg.Machine.Arch == "aarch64" {
			cfg.Firmware.Vars = "edk2-arm-vars.fd"
		} else {
			cfg.Firmware.Vars = "edk2-i386-vars.fd"
		}
	}
	if cfg.Network.Mode == "" {
		cfg.Network.Mode = "nat"
	}
	if cfg.Network.Model == "" {
		cfg.Network.Model = "virtio-net-pci"
	}
	if cfg.Peripherals.Audio == "" {
		cfg.Peripherals.Audio = "none"
	}
	if cfg.Peripherals.AudioBackend == "" {
		cfg.Peripherals.AudioBackend = "sdl"
	}
	if cfg.Peripherals.AudioRate <= 0 {
		cfg.Peripherals.AudioRate = 48000
	}
	if cfg.Peripherals.Pointer == "" {
		cfg.Peripherals.Pointer = "tablet"
	}
	if cfg.Peripherals.Keyboard == "" {
		cfg.Peripherals.Keyboard = "usb"
	}
	if cfg.Peripherals.SharedFolder.HostPath != "" && cfg.Peripherals.SharedFolder.SecurityModel == "" {
		cfg.Peripherals.SharedFolder.SecurityModel = "mapped-xattr"
	}
	if cfg.QMP.Socket == "" && cfg.QMP.Host == "" {
		cfg.QMP.Host = "127.0.0.1"
	}

	// Logging defaults: purely opt-in (default is false, zero logs written to disk).
	if cfg.Logging.Enabled {
		if cfg.Logging.QemuLog == "" {
			cfg.Logging.QemuLog = "qemu.log"
		}
		if cfg.Logging.SerialLog == "" {
			cfg.Logging.SerialLog = "serial0.log"
		}
	}

	for i := range cfg.Storage.Disks {
		if cfg.Storage.Disks[i].Format == "" {
			cfg.Storage.Disks[i].Format = DetectDiskFormat(cfg.Storage.Disks[i].Path)
		}
		if cfg.Storage.Disks[i].Interface == "" {
			cfg.Storage.Disks[i].Interface = "virtio"
		}
		if cfg.Storage.Disks[i].Cache == "" {
			cfg.Storage.Disks[i].Cache = "writeback"
		}
		if cfg.Storage.Disks[i].AIO == "" {
			cfg.Storage.Disks[i].AIO = "threads"
		}
		if cfg.Storage.Disks[i].Discard == "" {
			cfg.Storage.Disks[i].Discard = "unmap"
		}
	}
}

// DetectDiskFormat inspects file extension to determine the QEMU driver format.
func DetectDiskFormat(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".raw", ".img":
		return "raw"
	case ".qcow2":
		return "qcow2"
	case ".vhdx":
		return "vhdx"
	case ".vhd":
		return "vpc"
	case ".vmdk":
		return "vmdk"
	default:
		return "raw"
	}
}

// FindVMConfig locates vm.yaml or vm.yml within the specified directory.
func FindVMConfig(dir string) (string, error) {
	candidates := []string{"vm.yaml", "vm.yml"}
	for _, c := range candidates {
		fullPath := filepath.Join(dir, c)
		if fi, err := os.Stat(fullPath); err == nil && !fi.IsDir() {
			return fullPath, nil
		}
	}
	return "", fmt.Errorf("no vm.yaml found in %s", dir)
}

// GetStandardPaths returns default OS directory hierarchy paths.
func GetStandardPaths() PathsConfig {
	home, _ := os.UserHomeDir()
	return getStandardPathsForOS(
		runtime.GOOS,
		home,
		os.Getenv("LOCALAPPDATA"),
		os.Getenv("XDG_DATA_HOME"),
		os.Getenv("XDG_CACHE_HOME"),
	)
}

func getStandardPathsForOS(goos, home, localAppData, xdgDataHome, xdgCacheHome string) PathsConfig {
	if goos == "windows" {
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		uvmAppData := filepath.Join(localAppData, "uvm")
		return PathsConfig{
			// VMs are user-owned persistent data: keep them visible outside AppData
			// and outside OneDrive-backed Documents (ADR-0009).
			Machines: filepath.Join(home, "uvm", "machines"),
			Runtimes: filepath.Join(uvmAppData, "runtimes"),
			Cache:    filepath.Join(uvmAppData, "cache"),
		}
	}

	if xdgDataHome == "" {
		xdgDataHome = filepath.Join(home, ".local", "share")
	}
	if xdgCacheHome == "" {
		xdgCacheHome = filepath.Join(home, ".cache")
	}

	return PathsConfig{
		Machines: filepath.Join(xdgDataHome, "uvm", "machines"),
		Runtimes: filepath.Join(xdgDataHome, "uvm", "runtimes"),
		Cache:    filepath.Join(xdgCacheHome, "uvm"),
	}
}
