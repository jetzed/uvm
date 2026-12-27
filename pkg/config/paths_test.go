package config

import (
	"path/filepath"
	"testing"
)

func TestIsInstalledExecutableAndModePaths(t *testing.T) {
	home := `C:\Users\alice`
	localAppData := `C:\Users\alice\AppData\Local`
	winInstall := filepath.Join(localAppData, "Programs", "uvm", "uvm.exe")
	winPortable := `D:\portable\uvm\uvm.exe`

	if !isInstalledExecutable(winInstall, "windows", home, localAppData, "") {
		t.Error("expected executable inside Programs\\uvm to be detected as installed on Windows")
	}
	if isInstalledExecutable(winPortable, "windows", home, localAppData, "") {
		t.Error("expected executable outside Programs\\uvm to be detected as portable on Windows")
	}

	linHome := "/home/alice"
	linInstall := "/home/alice/.local/bin/uvm"
	linPortable := "/opt/uvm-portable/uvm"
	if !isInstalledExecutable(linInstall, "linux", linHome, "", "") {
		t.Error("expected executable inside ~/.local/bin to be detected as installed on Linux")
	}
	if isInstalledExecutable(linPortable, "linux", linHome, "", "") {
		t.Error("expected executable outside ~/.local/bin to be detected as portable on Linux")
	}

	// Portable paths must stay strictly under exeDir and never touch OS folders.
	pPaths := getStandardPathsForMode(false, linPortable, "linux", linHome, "", "/data", "/cache")
	if pPaths.Machines != filepath.Join(linPortable, "machines") ||
		pPaths.Runtimes != filepath.Join(linPortable, "runtimes") ||
		pPaths.Cache != filepath.Join(linPortable, "cache") {
		t.Errorf("unexpected portable paths: %+v", pPaths)
	}
	if got := getUserConfigPathForMode(false, linPortable, "linux", linHome, "", "/cfg"); got != filepath.Join(linPortable, "config.yaml") {
		t.Errorf("unexpected portable user config path: %q", got)
	}

	// Installed paths preserve standard OS hierarchy.
	iPaths := getStandardPathsForMode(true, linInstall, "linux", linHome, "", "/data", "/cache")
	if iPaths.Machines != filepath.Join("/data", "uvm", "machines") ||
		iPaths.Cache != filepath.Join("/cache", "uvm") {
		t.Errorf("unexpected installed paths: %+v", iPaths)
	}
}
