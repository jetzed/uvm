package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"go.yaml.in/yaml/v3"
)

// GetUserConfigPath returns the optional global config.yaml path in installed mode,
// or config.yaml beside the running executable in portable mode.
// UVM never creates this file automatically.
func GetUserConfigPath() string {
	home, _ := os.UserHomeDir()
	return getUserConfigPathForMode(
		IsInstalledMode(),
		currentExeDir(),
		runtime.GOOS,
		home,
		os.Getenv("LOCALAPPDATA"),
		os.Getenv("XDG_CONFIG_HOME"),
	)
}

func getUserConfigPathForOS(goos, home, localAppData, xdgConfigHome string) string {
	if goos == "windows" {
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(localAppData, "uvm", "config.yaml")
	}
	if xdgConfigHome == "" {
		xdgConfigHome = filepath.Join(home, ".config")
	}
	return filepath.Join(xdgConfigHome, "uvm", "config.yaml")
}

// LoadUserConfig reads an optional user config.yaml if present.
// When the file does not exist, it returns (nil, nil) without creating anything.
func LoadUserConfig(path string) (*UserConfig, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read user config at %s: %w", path, err)
	}
	var uc UserConfig
	if err := yaml.Unmarshal(data, &uc); err != nil {
		return nil, fmt.Errorf("failed to parse YAML in %s: %w", path, err)
	}
	if err := validateOptionalRuntime(uc.DefaultRuntime); err != nil {
		return nil, fmt.Errorf("invalid default_runtime in %s: %w", path, err)
	}
	for _, src := range uc.RuntimeSources {
		if _, _, err := ParseRepoFlavor(src); err != nil {
			return nil, fmt.Errorf("invalid runtime_sources entry in %s: %w", path, err)
		}
	}
	if uc.CatalogURLs != nil {
		for _, u := range *uc.CatalogURLs {
			if !strings.HasPrefix(strings.TrimSpace(u), "https://") {
				return nil, fmt.Errorf("invalid catalog_urls entry %q in %s: must use https://", u, path)
			}
		}
	}
	return &uc, nil
}

func validateOptionalRuntime(rt RuntimeConfig) error {
	if rt.Executable != "" {
		return nil
	}
	if rt.Flavor == "" && rt.Version == "" && rt.Asset == "" {
		return nil
	}
	if _, _, err := ParseRepoFlavor(rt.Flavor); err != nil {
		return err
	}
	if rt.Version != "" {
		if err := ValidatePathSegment("version", rt.Version); err != nil {
			return err
		}
	}
	return ValidateAssetPattern(rt.Asset)
}
