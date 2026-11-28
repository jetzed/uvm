package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"gopkg.in/yaml.v3"
)

// LoadVMConfig reads and parses a vm.yaml configuration file from disk.
func LoadVMConfig(filePath string) (*VMConfig, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read vm config at %s: %w", filePath, err)
	}

	var cfg VMConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse YAML in %s: %w", filePath, err)
	}

	ApplyDefaults(&cfg)
	if err := ValidateVMConfig(&cfg); err != nil {
		return nil, fmt.Errorf("invalid vm config in %s: %w", filePath, err)
	}

	return &cfg, nil
}

// ApplyDefaults assigns sensible default values to unpopulated fields.
func ApplyDefaults(cfg *VMConfig) {
	if cfg.Version == "" {
		cfg.Version = "1"
	}
	if cfg.Machine.Arch == "" {
		cfg.Machine.Arch = "x86_64"
	}
	if cfg.Machine.Chipset == "" {
		cfg.Machine.Chipset = "q35"
	}
	if cfg.Machine.RTCBase == "" {
		if cfg.OS == "windows" {
			cfg.Machine.RTCBase = "localtime"
		} else {
			cfg.Machine.RTCBase = "utc"
		}
	}
	if cfg.Runtime.Flavor == "" {
		cfg.Runtime.Flavor = "winq-emu"
	}
	if cfg.Runtime.Version == "" {
		cfg.Runtime.Version = "alpha10"
	}
	if cfg.Hardware.CPU.Cores <= 0 {
		cfg.Hardware.CPU.Cores = 4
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
		cfg.Hardware.Memory.Size = "8G"
	}
	if cfg.Acceleration.Mode == "" {
		if cfg.OS == "windows" {
			cfg.Acceleration.Mode = "hyperv-safe"
		} else {
			cfg.Acceleration.Mode = "raw-native"
		}
	}
	if cfg.Acceleration.Backend == "" {
		cfg.Acceleration.Backend = "auto"
	}
	if cfg.Graphics.Mode == "" {
		if cfg.OS == "windows" {
			cfg.Graphics.Mode = "virtio-2d"
		} else {
			cfg.Graphics.Mode = "venus-3d"
		}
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
		cfg.Firmware.Vars = "edk2-i386-vars.fd"
	}
	if cfg.Network.Mode == "" {
		cfg.Network.Mode = "nat-portfwd"
	}
	if cfg.Network.Model == "" {
		cfg.Network.Model = "virtio-net-pci"
	}
	if cfg.Peripherals.Audio == "" {
		if cfg.OS == "windows" {
			cfg.Peripherals.Audio = "intel-hda"
		} else {
			cfg.Peripherals.Audio = "virtio"
		}
	}
	if cfg.Peripherals.AudioBackend == "" {
		cfg.Peripherals.AudioBackend = "sdl"
	}
	if cfg.Peripherals.AudioRate <= 0 {
		cfg.Peripherals.AudioRate = 48000
	}
	if cfg.Peripherals.Pointer == "" {
		if cfg.OS == "windows" {
			cfg.Peripherals.Pointer = "tablet"
		} else {
			cfg.Peripherals.Pointer = "tablet-pinch"
		}
	}
	if cfg.Peripherals.Keyboard == "" {
		cfg.Peripherals.Keyboard = "virtio"
	}
	if cfg.Peripherals.SharedFolder.HostPath != "" && cfg.Peripherals.SharedFolder.SecurityModel == "" {
		cfg.Peripherals.SharedFolder.SecurityModel = "mapped-xattr"
	}
	if cfg.QMP.Socket == "" && cfg.QMP.Host == "" {
		cfg.QMP.Host = "127.0.0.1"
	}

	// Logging defaults: purely opt-in (default is false, zero logs written to disk)
	if cfg.Logging.Enabled {
		if cfg.Logging.QemuLog == "" {
			cfg.Logging.QemuLog = "qemu.log"
		}
		if cfg.Logging.SerialLog == "" && cfg.OS != "windows" {
			cfg.Logging.SerialLog = "serial0.log"
		}
	}
	// Backward compatibility with peripherals.serial_log
	if cfg.Peripherals.SerialLog != "" && cfg.Logging.SerialLog == "" {
		cfg.Logging.SerialLog = cfg.Peripherals.SerialLog
		cfg.Logging.Enabled = true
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
	ext := filepath.Ext(path)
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
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		uvmBase := filepath.Join(localAppData, "uvm")
		return PathsConfig{
			Machines: filepath.Join(uvmBase, "machines"),
			Runtimes: filepath.Join(uvmBase, "runtimes"),
			Cache:    filepath.Join(uvmBase, "cache"),
		}
	}

	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	cacheHome := os.Getenv("XDG_CACHE_HOME")
	if cacheHome == "" {
		cacheHome = filepath.Join(home, ".cache")
	}

	return PathsConfig{
		Machines: filepath.Join(dataHome, "uvm", "machines"),
		Runtimes: filepath.Join(dataHome, "uvm", "runtimes"),
		Cache:    filepath.Join(cacheHome, "uvm"),
	}
}
