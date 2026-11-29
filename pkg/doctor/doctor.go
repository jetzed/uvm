package doctor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"uvm/pkg/config"
)

// CheckResult represents an individual diagnostic check.
type CheckResult struct {
	Component string
	Status    string // "OK", "WARN", "FAIL"
	Details   string
}

type doctorDeps struct {
	goos          string
	paths         config.PathsConfig
	probeWHPX     func() (bool, bool)
	queryWinFeat  func() (string, error)
	checkKVM      func() error
	queryDarwinHV func() (string, error)
	lookPath      func(string) (string, error)
}

func defaultDoctorDeps() doctorDeps {
	return doctorDeps{
		goos:      runtime.GOOS,
		paths:     config.GetStandardPaths(),
		probeWHPX: probeWindowsWHPX,
		queryWinFeat: func() (string, error) {
			out, err := exec.Command("powershell", "-NoProfile", "-Command",
				"Get-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform | Select-Object -ExpandProperty State").Output()
			return strings.TrimSpace(string(out)), err
		},
		checkKVM: func() error {
			f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
			if err != nil {
				return err
			}
			_ = f.Close()
			return nil
		},
		queryDarwinHV: func() (string, error) {
			out, err := exec.Command("sysctl", "-n", "kern.hv_support").Output()
			return strings.TrimSpace(string(out)), err
		},
		lookPath: exec.LookPath,
	}
}

// RunDiagnostics validates host hypervisor, storage paths, and emulator tools.
func RunDiagnostics() []CheckResult {
	return runDiagnosticsWithDeps(defaultDoctorDeps())
}

func runDiagnosticsWithDeps(d doctorDeps) []CheckResult {
	var results []CheckResult

	results = append(results, checkHypervisor(d))
	results = append(results,
		CheckResult{
			Component: "Machines Store",
			Status:    "OK",
			Details:   d.paths.Machines,
		},
		CheckResult{
			Component: "Runtimes Store",
			Status:    "OK",
			Details:   d.paths.Runtimes,
		},
	)
	results = append(results, checkQEMUAvailability(d)...)

	return results
}

func checkHypervisor(d doctorDeps) CheckResult {
	switch d.goos {
	case "windows":
		if present, ok := d.probeWHPX(); ok {
			if present {
				return CheckResult{
					Component: "Hypervisor (WHPX)",
					Status:    "OK",
					Details:   "Windows Hypervisor Platform is active",
				}
			}
			return CheckResult{
				Component: "Hypervisor (WHPX)",
				Status:    "WARN",
				Details:   "Windows Hypervisor Platform reports inactive (enable WHPX in Windows Features)",
			}
		}

		state, err := d.queryWinFeat()
		if err == nil && state != "" {
			status := "OK"
			if !strings.EqualFold(state, "Enabled") {
				status = "WARN"
			}
			return CheckResult{
				Component: "Hypervisor (WHPX)",
				Status:    status,
				Details:   fmt.Sprintf("Windows Hypervisor Platform is %s", state),
			}
		}
		return CheckResult{
			Component: "Hypervisor (WHPX)",
			Status:    "WARN",
			Details:   "Could not query HypervisorPlatform feature state",
		}

	case "linux":
		if err := d.checkKVM(); err == nil {
			return CheckResult{
				Component: "Hypervisor (KVM)",
				Status:    "OK",
				Details:   "/dev/kvm is accessible and writable",
			}
		}
		return CheckResult{
			Component: "Hypervisor (KVM)",
			Status:    "FAIL",
			Details:   "/dev/kvm is not accessible (ensure KVM is enabled and user is in kvm group)",
		}

	case "darwin":
		if out, err := d.queryDarwinHV(); err == nil && out == "1" {
			return CheckResult{
				Component: "Hypervisor (HVF)",
				Status:    "OK",
				Details:   "Apple Hypervisor Framework (HVF) is supported",
			}
		}
		return CheckResult{
			Component: "Hypervisor (HVF)",
			Status:    "FAIL",
			Details:   "Apple Hypervisor Framework (kern.hv_support=1) is unavailable",
		}

	default:
		return CheckResult{
			Component: "Hypervisor",
			Status:    "WARN",
			Details:   fmt.Sprintf("Unsupported or unknown host OS (%s); only TCG software emulation may work", d.goos),
		}
	}
}

func checkQEMUAvailability(d doctorDeps) []CheckResult {
	suffix := ""
	if d.goos == "windows" {
		suffix = ".exe"
	}

	var foundRuntimes []string
	var detectedQemuImg string

	if entries, err := os.ReadDir(d.paths.Runtimes); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			rtDir := filepath.Join(d.paths.Runtimes, entry.Name())
			if findBinaryInDir(rtDir, []string{"qemu-system-x86_64" + suffix, "qemu-system-aarch64" + suffix}) != "" {
				foundRuntimes = append(foundRuntimes, entry.Name())
			}
			if detectedQemuImg == "" {
				detectedQemuImg = findBinaryInDir(rtDir, []string{"qemu-img" + suffix})
			}
		}
	}

	var emuResult CheckResult
	if len(foundRuntimes) > 0 {
		emuResult = CheckResult{
			Component: "QEMU Emulator",
			Status:    "OK",
			Details:   fmt.Sprintf("Installed runtime(s): %s", strings.Join(foundRuntimes, ", ")),
		}
	} else if pathExe := lookupAny(d.lookPath, []string{"qemu-system-x86_64" + suffix, "qemu-system-aarch64" + suffix}); pathExe != "" {
		emuResult = CheckResult{
			Component: "QEMU Emulator",
			Status:    "OK",
			Details:   fmt.Sprintf("System PATH: %s", pathExe),
		}
	} else {
		emuResult = CheckResult{
			Component: "QEMU Emulator",
			Status:    "WARN",
			Details:   fmt.Sprintf("No QEMU binary found in %s or system PATH", d.paths.Runtimes),
		}
	}

	var imgResult CheckResult
	if detectedQemuImg == "" {
		detectedQemuImg = lookupAny(d.lookPath, []string{"qemu-img" + suffix})
	}
	if detectedQemuImg != "" {
		imgResult = CheckResult{
			Component: "Disk Tool (qemu-img)",
			Status:    "OK",
			Details:   detectedQemuImg,
		}
	} else {
		imgResult = CheckResult{
			Component: "Disk Tool (qemu-img)",
			Status:    "WARN",
			Details:   "qemu-img not found in runtimes store or PATH (required for lazy disk creation)",
		}
	}

	return []CheckResult{emuResult, imgResult}
}

func findBinaryInDir(baseDir string, names []string) string {
	for _, sub := range []string{"bin", ""} {
		for _, name := range names {
			cand := filepath.Join(baseDir, sub, name)
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				return cand
			}
		}
	}
	return ""
}

func lookupAny(lookPath func(string) (string, error), names []string) string {
	for _, name := range names {
		if p, err := lookPath(name); err == nil && p != "" {
			return p
		}
	}
	return ""
}
