package runtime

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/jetzed/uvm/pkg/config"
)

const (
	// DefaultQMPHost is the standard loopback interface for local QMP control.
	DefaultQMPHost = "127.0.0.1"
	// DefaultQMPPortStart is the inclusive start of the IANA unassigned range (44000-44799)
	// below Windows/Hyper-V dynamic ephemeral ranges to avoid reservation collisions.
	DefaultQMPPortStart = 44000
	// DefaultQMPPortEnd is the inclusive end of the QMP port allocation range.
	DefaultQMPPortEnd = 44799
)

// Environment encapsulates resolved executable paths and shared directories.
type Environment struct {
	QemuExe  string
	QemuExeW string
	QemuImg  string
	ShareDir string
	BinDir   string
}

// ParseRepoFlavor extracts and validates (owner, repo) from a GitHub runtime identifier
// such as "owner/repo", "github.com/owner/repo", or "https://github.com/owner/repo(.git)".
func ParseRepoFlavor(flavor string) (string, string, error) {
	return config.ParseRepoFlavor(flavor)
}

// isSupportedRuntimeArchive reports whether name uses a supported portable archive format.
func isSupportedRuntimeArchive(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.HasSuffix(lower, ".zip") ||
		strings.HasSuffix(lower, ".tar.gz") ||
		strings.HasSuffix(lower, ".tgz")
}

// AssetStem returns the directory-safe package stem from a release archive filename
// (for example, "winq-emu-alpha10-portable.zip" -> "winq-emu-alpha10-portable",
// "qemu-linux-x64.tar.gz" -> "qemu-linux-x64").
func AssetStem(assetName string) string {
	name := strings.TrimSpace(assetName)
	lower := strings.ToLower(name)
	for _, ext := range []string{".tar.gz", ".tgz", ".zip"} {
		if strings.HasSuffix(lower, ext) {
			return name[:len(name)-len(ext)]
		}
	}
	return name
}

// ResolveRuntimeDir returns the isolated release directory <runtimes>/<owner>/<repo>/<version>
// and verifies it stays contained within runtimesBase.
func ResolveRuntimeDir(runtimesBase, flavor, version string) (string, error) {
	owner, repo, err := config.ParseRepoFlavor(flavor)
	if err != nil {
		return "", err
	}
	ver := strings.TrimSpace(version)
	if ver == "" {
		ver = "latest"
	}
	if err := config.ValidatePathSegment("version", ver); err != nil {
		return "", err
	}

	baseAbs, err := filepath.Abs(runtimesBase)
	if err != nil {
		return "", fmt.Errorf("invalid runtimes base path %q: %w", runtimesBase, err)
	}
	targetAbs := filepath.Join(baseAbs, owner, repo, ver)
	rel, err := filepath.Rel(baseAbs, targetAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("resolved runtime path %q escapes runtimes store %q", targetAbs, baseAbs)
	}
	return filepath.Join(runtimesBase, owner, repo, ver), nil
}

// ResolveRuntimeAssetDir returns the 4-level isolated runtime package directory
// <runtimes>/<owner>/<repo>/<version>/<asset-stem> and verifies containment.
func ResolveRuntimeAssetDir(runtimesBase, flavor, version, assetName string) (string, error) {
	verDir, err := ResolveRuntimeDir(runtimesBase, flavor, version)
	if err != nil {
		return "", err
	}
	stem := AssetStem(assetName)
	if err := config.ValidatePathSegment("asset", stem); err != nil {
		return "", err
	}
	baseAbs, err := filepath.Abs(runtimesBase)
	if err != nil {
		return "", fmt.Errorf("invalid runtimes base path %q: %w", runtimesBase, err)
	}
	targetAbs := filepath.Join(verDir, stem)
	targetAbs, err = filepath.Abs(targetAbs)
	if err != nil {
		return "", fmt.Errorf("invalid runtime asset path: %w", err)
	}
	rel, err := filepath.Rel(baseAbs, targetAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("resolved runtime asset path %q escapes runtimes store %q", targetAbs, baseAbs)
	}
	return filepath.Join(verDir, stem), nil
}

// ResolveEnvironment locates emulator binaries strictly via explicit runtime.executable
// or the isolated <runtimes>/<owner>/<repo>/<version> store (no PATH or flat-folder fallback).
func ResolveEnvironment(rt config.RuntimeConfig, arch string) (*Environment, error) {
	return ResolveEnvironmentIn(rt, arch, config.GetStandardPaths().Runtimes)
}

// ResolveEnvironmentIn resolves emulator binaries using an explicit runtimesBase directory
// (used for portable --runtime-dir overrides).
func ResolveEnvironmentIn(rt config.RuntimeConfig, arch string, runtimesBase string) (*Environment, error) {
	return resolveEnvironmentIn(rt, arch, runtimesBase)
}

// ResolveEnvironmentAcross checks one or more runtime store bases in order (for example,
// VM-local <vmDir>/runtimes followed by the shared user store), returning the first match.
func ResolveEnvironmentAcross(rt config.RuntimeConfig, arch string, bases ...string) (*Environment, string, error) {
	if rt.Executable != "" {
		env, err := resolveEnvironmentIn(rt, arch, "")
		return env, "", err
	}
	var lastErr error
	for _, base := range bases {
		if strings.TrimSpace(base) == "" {
			continue
		}
		env, err := resolveEnvironmentIn(rt, arch, base)
		if err == nil {
			return env, base, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("emulator runtime not found for %s@%s", rt.Flavor, rt.Version)
	}
	return nil, "", lastErr
}

func findQemuEnvInDir(runtimeDir, arch string) *Environment {
	if arch == "" {
		arch = "x86_64"
	}
	qemuBin := "qemu-system-" + arch
	candidates := []string{
		filepath.Join(runtimeDir, "bin", qemuBin+".exe"),
		filepath.Join(runtimeDir, qemuBin+".exe"),
		filepath.Join(runtimeDir, "bin", qemuBin),
		filepath.Join(runtimeDir, qemuBin),
	}
	for _, cand := range candidates {
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return buildEnvFromBinary(cand)
		}
	}
	return nil
}

// FindSystemQEMUs inspects PATH strictly for interactive user selection on TTY.
// ResolveEnvironment and uvm doctor never call this silently.
func FindSystemQEMUs(arch string) []string {
	if arch == "" {
		arch = "x86_64"
	}
	binName := "qemu-system-" + arch
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	p, err := exec.LookPath(binName)
	if err != nil || p == "" {
		return nil
	}
	return []string{p}
}

func assetDirMatches(dirName string, meta *Meta, pattern string) bool {
	pat := strings.ToLower(strings.TrimSpace(pattern))
	if pat == "" {
		return true
	}
	patStem := strings.ToLower(AssetStem(pat))
	lowerDir := strings.ToLower(dirName)
	if lowerDir == pat || lowerDir == patStem {
		return true
	}
	if ok, err := path.Match(patStem, lowerDir); err == nil && ok {
		return true
	}
	if meta != nil && meta.Asset != "" {
		lowerAsset := strings.ToLower(meta.Asset)
		if lowerAsset == pat {
			return true
		}
		if ok, err := path.Match(pat, lowerAsset); err == nil && ok {
			return true
		}
	}
	return false
}

func resolveEnvironmentIn(rt config.RuntimeConfig, arch string, runtimesBase string) (*Environment, error) {
	// 1. Explicit executable override if provided
	if rt.Executable != "" {
		fi, err := os.Stat(rt.Executable)
		if err != nil {
			return nil, fmt.Errorf("configured runtime.executable %q not found: %w", rt.Executable, err)
		}
		if fi.IsDir() {
			return nil, fmt.Errorf("configured runtime.executable %q is a directory", rt.Executable)
		}
		return buildEnvFromBinary(rt.Executable), nil
	}

	// 2. Strict 4-level isolated store (<runtimes>/<owner>/<repo>/<version>/<asset-stem>)
	verDir, err := ResolveRuntimeDir(runtimesBase, rt.Flavor, rt.Version)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(verDir)
	if err != nil {
		return nil, fmt.Errorf("emulator runtime not found for %s@%s at %s",
			rt.Flavor, rt.Version, verDir)
	}

	type match struct {
		name string
		env  *Environment
	}
	var matches []match
	for _, entry := range entries {
		if !entry.IsDir() || strings.EqualFold(entry.Name(), "bin") {
			continue
		}
		assetDir := filepath.Join(verDir, entry.Name())
		env := findQemuEnvInDir(assetDir, arch)
		if env == nil {
			continue
		}
		meta, _ := ReadRuntimeMeta(assetDir)
		if !assetDirMatches(entry.Name(), meta, rt.Asset) {
			continue
		}
		matches = append(matches, match{name: entry.Name(), env: env})
	}

	if len(matches) == 1 {
		return matches[0].env, nil
	}
	if len(matches) > 1 {
		var names []string
		for _, m := range matches {
			names = append(names, m.name)
		}
		return nil, fmt.Errorf("multiple runtime packages found for %s@%s (%s); set runtime.asset in vm.yaml",
			rt.Flavor, rt.Version, strings.Join(names, ", "))
	}

	return nil, fmt.Errorf("emulator runtime not found for %s@%s at %s/<asset-stem>",
		rt.Flavor, rt.Version, verDir)
}

func buildEnvFromBinary(binPath string) *Environment {
	binDir := filepath.Dir(binPath)
	exeName := filepath.Base(binPath)

	exeW := binPath
	if runtime.GOOS == "windows" {
		if len(exeName) > 4 && strings.EqualFold(exeName[len(exeName)-4:], ".exe") {
			candW := filepath.Join(binDir, exeName[:len(exeName)-4]+"w.exe")
			if fi, err := os.Stat(candW); err == nil && !fi.IsDir() {
				exeW = candW
			}
		}
	}

	imgName := "qemu-img"
	if runtime.GOOS == "windows" {
		imgName = "qemu-img.exe"
	}
	qemuImg := filepath.Join(binDir, imgName)
	if fi, err := os.Stat(qemuImg); err != nil || fi.IsDir() {
		qemuImg = ""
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
	defer func() { _ = listener.Close() }()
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
	nBig, err := rand.Int(rand.Reader, big.NewInt(int64(span)))
	startOffset := 0
	if err == nil {
		startOffset = int(nBig.Int64())
	}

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
		cfg, err := config.LoadVMConfig(cfgPath)
		if err != nil {
			continue
		}
		for _, p := range cfg.Profiles {
			if netw, addr, ok := config.ExtractQMPFromArgs(p.Args); ok && netw == "tcp" {
				if _, portStr, splitErr := net.SplitHostPort(addr); splitErr == nil {
					if port, convErr := strconv.Atoi(portStr); convErr == nil && port > 0 {
						used[port] = true
					}
				}
			}
		}
	}
	return used
}

// ResolveQMPEndpoint derives the dial network, dial address, and QEMU -qmp transport specifier
// from a resolved profile's raw QEMU args.
func ResolveQMPEndpoint(profile *config.ProfileConfig) (network string, addr string, qemuTransport string, err error) {
	if profile != nil {
		if netw, a, ok := config.ExtractQMPFromArgs(profile.Args); ok {
			return netw, a, netw + ":" + a, nil
		}
	}
	return "", "", "", fmt.Errorf("no -qmp endpoint found in profile args")
}
