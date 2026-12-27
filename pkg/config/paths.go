package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ResolveBinInstallDir returns the standard per-user executable directory for installed UVM binaries.
func ResolveBinInstallDir(goos string) string {
	home, _ := os.UserHomeDir()
	return resolveBinInstallDirForEnv(goos, home, os.Getenv("LOCALAPPDATA"), os.Getenv("XDG_BIN_HOME"))
}

func resolveBinInstallDirForEnv(goos, home, localAppData, xdgBinHome string) string {
	if goos == "windows" {
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		// Microsoft FOLDERID_UserProgramFiles convention separates executables from data.
		return filepath.Join(localAppData, "Programs", "uvm")
	}
	if xdgBinHome != "" {
		return xdgBinHome
	}
	return filepath.Join(home, ".local", "bin")
}

// ExecutionMode returns "installed" when the running binary resides in the standard
// per-user install directory, and "portable" otherwise (default for single-binary usage).
func ExecutionMode() string {
	if IsInstalledMode() {
		return "installed"
	}
	return "portable"
}

// IsInstalledMode reports whether the currently running executable lives inside
// the standard per-user install directory (deterministic check with symlink resolution).
func IsInstalledMode() bool {
	exePath, err := os.Executable()
	if err != nil {
		return false
	}
	home, _ := os.UserHomeDir()
	return isInstalledExecutable(
		exePath,
		runtime.GOOS,
		home,
		os.Getenv("LOCALAPPDATA"),
		os.Getenv("XDG_BIN_HOME"),
	)
}

func currentExeDir() string {
	exePath, err := os.Executable()
	if err != nil {
		return "."
	}
	abs, err := filepath.Abs(exePath)
	if err != nil {
		return filepath.Dir(exePath)
	}
	return filepath.Dir(abs)
}

func isInstalledExecutable(exePath, goos, home, localAppData, xdgBinHome string) bool {
	if strings.TrimSpace(exePath) == "" {
		return false
	}
	installDir := resolveBinInstallDirForEnv(goos, home, localAppData, xdgBinHome)
	exeDir := normalizePathForCompare(filepath.Dir(exePath))
	stdDir := normalizePathForCompare(installDir)
	if goos == "windows" {
		return strings.EqualFold(exeDir, stdDir)
	}
	return exeDir == stdDir
}

func normalizePathForCompare(p string) string {
	abs, err := filepath.Abs(p)
	if err == nil {
		p = abs
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return filepath.Clean(p)
}

func getStandardPathsForMode(installed bool, exeDir, goos, home, localAppData, xdgDataHome, xdgCacheHome string) PathsConfig {
	if !installed {
		base := filepath.Clean(exeDir)
		return PathsConfig{
			Machines: filepath.Join(base, "machines"),
			Runtimes: filepath.Join(base, "runtimes"),
			Cache:    filepath.Join(base, "cache"),
		}
	}
	return getStandardPathsForOS(goos, home, localAppData, xdgDataHome, xdgCacheHome)
}

func getUserConfigPathForMode(installed bool, exeDir, goos, home, localAppData, xdgConfigHome string) string {
	if !installed {
		return filepath.Join(filepath.Clean(exeDir), "config.yaml")
	}
	return getUserConfigPathForOS(goos, home, localAppData, xdgConfigHome)
}
