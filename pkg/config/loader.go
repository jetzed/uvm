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

// LoadVMConfigRaw reads and unmarshals vm.yaml without applying defaults or validation.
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

// ApplyDefaults fills minimal safe defaults for schema v3 configs.
func ApplyDefaults(cfg *VMConfig) {
	if cfg.Version == "" {
		cfg.Version = SchemaVersion
	}
	for i := range cfg.Profiles {
		p := &cfg.Profiles[i]
		if p.Runtime != nil && p.Runtime.Executable == "" && p.Runtime.Flavor != "" && strings.TrimSpace(p.Runtime.Version) == "" {
			p.Runtime.Version = "latest"
		}
		for j := range p.Disks {
			if p.Disks[j].Format == "" {
				p.Disks[j].Format = DetectDiskFormat(p.Disks[j].Path)
			}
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

// GetStandardPaths returns OS standard directories in installed mode,
// or portable directories beside the running executable in portable mode.
func GetStandardPaths() PathsConfig {
	home, _ := os.UserHomeDir()
	return getStandardPathsForMode(
		IsInstalledMode(),
		currentExeDir(),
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
