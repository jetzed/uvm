package runtime

import (
	"fmt"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
	"uvm/pkg/config"
)

const (
	// DefaultQMPHost is the standard loopback interface for local QMP control.
	DefaultQMPHost = "127.0.0.1"
	// DefaultQMPPortStart and DefaultQMPPortEnd define the IANA unassigned range (44000-44799)
	// below Windows/Hyper-V dynamic ephemeral ranges to avoid reservation collisions.
	DefaultQMPPortStart = 44000
	DefaultQMPPortEnd   = 44799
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
	arch := cfg.Machine.Arch
	if arch == "" {
		arch = "x86_64"
	}
	qemuBin := "qemu-system-" + arch

	paths := config.GetStandardPaths()
	runtimeDir := filepath.Join(paths.Runtimes, fmt.Sprintf("%s-%s", cfg.Runtime.Flavor, cfg.Runtime.Version))

	candidates := []string{
		filepath.Join(runtimeDir, "bin", qemuBin+".exe"),
		filepath.Join(runtimeDir, qemuBin+".exe"),
		filepath.Join(runtimeDir, "bin", qemuBin),
		filepath.Join(runtimeDir, qemuBin),
	}

	for _, cand := range candidates {
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return buildEnvFromBinary(cand), nil
		}
	}

	// 3. Fallback to system PATH
	sysBinary := qemuBin
	if runtime.GOOS == "windows" {
		sysBinary = qemuBin + ".exe"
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
		} else {
			qemuImg = ""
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

// AllocateFreePortInRange selects a randomized unoccupied TCP port within [minPort, maxPort],
// skipping any port listed in exclude and verifying OS socket availability.
func AllocateFreePortInRange(host string, minPort, maxPort int, exclude map[int]bool) (int, error) {
	if host == "" {
		host = DefaultQMPHost
	}
	if minPort <= 0 || maxPort > 65535 || minPort > maxPort {
		return 0, fmt.Errorf("invalid port range %d-%d", minPort, maxPort)
	}

	span := maxPort - minPort + 1
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	startOffset := rng.Intn(span)

	for i := 0; i < span; i++ {
		port := minPort + ((startOffset + i) % span)
		if exclude != nil && exclude[port] {
			continue
		}
		addr := net.JoinHostPort(host, strconv.Itoa(port))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			continue
		}
		_ = ln.Close()
		return port, nil
	}

	return 0, fmt.Errorf("no available TCP port found in range %d-%d", minPort, maxPort)
}

// CollectUsedQMPPorts scans existing machine configs to prevent duplicate port allocation.
func CollectUsedQMPPorts(machinesDir string) map[int]bool {
	used := make(map[int]bool)
	entries, err := os.ReadDir(machinesDir)
	if err != nil {
		return used
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		cfgPath, err := config.FindVMConfig(filepath.Join(machinesDir, entry.Name()))
		if err != nil {
			continue
		}
		if cfg, err := config.LoadVMConfig(cfgPath); err == nil && cfg.QMP.Port > 0 {
			used[cfg.QMP.Port] = true
		}
	}
	return used
}

// ResolveQMPEndpoint derives the dial network, dial address, and QEMU -qmp transport specifier.
func ResolveQMPEndpoint(cfg *config.VMConfig) (network string, addr string, qemuTransport string, err error) {
	if cfg.QMP.Socket != "" {
		return "unix", cfg.QMP.Socket, "unix:" + cfg.QMP.Socket, nil
	}
	if cfg.QMP.Port > 0 {
		host := cfg.QMP.Host
		if host == "" {
			host = DefaultQMPHost
		}
		hp := net.JoinHostPort(host, strconv.Itoa(cfg.QMP.Port))
		return "tcp", hp, "tcp:" + hp, nil
	}
	return "", "", "", fmt.Errorf("no QMP endpoint configured in vm.yaml (set qmp.port or qmp.socket)")
}
