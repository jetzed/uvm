package runtime

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"uvm/pkg/config"
)

// Environment encapsulates resolved executable paths and shared directories.
type Environment struct {
	QemuExe  string
	QemuExeW string
	QemuImg  string
	ShareDir string
	BinDir   string
}

// ResolveEnvironment locates the emulator binaries according to configuration.
func ResolveEnvironment(cfg *config.VMConfig) (*Environment, error) {
	// 1. Explicit override if provided
	if cfg.Runtime.Executable != "" {
		if _, err := os.Stat(cfg.Runtime.Executable); err == nil {
			return buildEnvFromBinary(cfg.Runtime.Executable), nil
		}
	}

	// 2. User-isolated runtime store (%LOCALAPPDATA%\uvm\runtimes\<flavor>-<version>)
	paths := config.GetStandardPaths()
	runtimeDir := filepath.Join(paths.Runtimes, fmt.Sprintf("%s-%s", cfg.Runtime.Flavor, cfg.Runtime.Version))

	candidates := []string{
		filepath.Join(runtimeDir, "bin", "qemu-system-x86_64.exe"),
		filepath.Join(runtimeDir, "qemu-system-x86_64.exe"),
		filepath.Join(runtimeDir, "bin", "qemu-system-x86_64"),
		filepath.Join(runtimeDir, "qemu-system-x86_64"),
	}

	for _, cand := range candidates {
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return buildEnvFromBinary(cand), nil
		}
	}

	// 3. Fallback to system PATH
	sysBinary := "qemu-system-x86_64"
	if runtime.GOOS == "windows" {
		sysBinary = "qemu-system-x86_64.exe"
	}

	if sysPath, err := exec.LookPath(sysBinary); err == nil {
		return buildEnvFromBinary(sysPath), nil
	}

	return nil, fmt.Errorf("emulator runtime not found for %s-%s in %s nor in system PATH",
		cfg.Runtime.Flavor, cfg.Runtime.Version, runtimeDir)
}

func buildEnvFromBinary(binPath string) *Environment {
	binDir := filepath.Dir(binPath)
	exeName := filepath.Base(binPath)

	exeW := binPath
	if runtime.GOOS == "windows" {
		if len(exeName) > 4 && exeName[len(exeName)-4:] == ".exe" {
			candW := filepath.Join(binDir, exeName[:len(exeName)-4]+"w.exe")
			if _, err := os.Stat(candW); err == nil {
				exeW = candW
			}
		}
	}

	imgName := "qemu-img"
	if runtime.GOOS == "windows" {
		imgName = "qemu-img.exe"
	}
	qemuImg := filepath.Join(binDir, imgName)
	if _, err := os.Stat(qemuImg); err != nil {
		if p, err := exec.LookPath(imgName); err == nil {
			qemuImg = p
		}
	}

	// Share directory for UEFI EDK2 firmware
	shareDir := ""
	candShares := []string{
		filepath.Join(binDir, "share"),
		filepath.Join(binDir, "share", "qemu"),
		filepath.Join(filepath.Dir(binDir), "share"),
		filepath.Join(filepath.Dir(binDir), "share", "qemu"),
	}
	for _, s := range candShares {
		if fi, err := os.Stat(s); err == nil && fi.IsDir() {
			shareDir = s
			break
		}
	}

	return &Environment{
		QemuExe:  binPath,
		QemuExeW: exeW,
		QemuImg:  qemuImg,
		ShareDir: shareDir,
		BinDir:   binDir,
	}
}

// FindFreePort discovers an available TCP loopback port for the QMP socket.
func FindFreePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}
