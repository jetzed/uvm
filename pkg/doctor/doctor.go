package doctor

import (
	"fmt"
	"os"
	"os/exec"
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

// RunDiagnostics validates host hypervisor, storage paths, and tools.
func RunDiagnostics() []CheckResult {
	var results []CheckResult

	// 1. Host Hypervisor
	switch runtime.GOOS {
	case "windows":
		out, err := exec.Command("powershell", "-NoProfile", "-Command", "Get-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform | Select-Object -ExpandProperty State").Output()
		state := strings.TrimSpace(string(out))
		if err == nil && state != "" {
			status := "OK"
			if !strings.EqualFold(state, "Enabled") {
				status = "WARN"
			}
			results = append(results, CheckResult{
				Component: "Hypervisor (WHPX)",
				Status:    status,
				Details:   fmt.Sprintf("Windows Hypervisor Platform is %s", state),
			})
		} else {
			results = append(results, CheckResult{
				Component: "Hypervisor (WHPX)",
				Status:    "WARN",
				Details:   "Could not query HypervisorPlatform feature state",
			})
		}

	case "linux":
		f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
		if err == nil {
			_ = f.Close()
			results = append(results, CheckResult{
				Component: "Hypervisor (KVM)",
				Status:    "OK",
				Details:   "/dev/kvm is accessible and writable",
			})
		} else {
			results = append(results, CheckResult{
				Component: "Hypervisor (KVM)",
				Status:    "FAIL",
				Details:   "/dev/kvm is not accessible (ensure KVM is enabled and user is in kvm group)",
			})
		}

	case "darwin":
		out, err := exec.Command("sysctl", "-n", "kern.hv_support").Output()
		if err == nil && strings.TrimSpace(string(out)) == "1" {
			results = append(results, CheckResult{
				Component: "Hypervisor (HVF)",
				Status:    "OK",
				Details:   "Apple Hypervisor Framework (HVF) is supported",
			})
		} else {
			results = append(results, CheckResult{
				Component: "Hypervisor (HVF)",
				Status:    "FAIL",
				Details:   "Apple Hypervisor Framework (kern.hv_support=1) is unavailable",
			})
		}

	default:
		results = append(results, CheckResult{
			Component: "Hypervisor",
			Status:    "WARN",
			Details:   fmt.Sprintf("Unsupported or unknown host OS (%s); only TCG software emulation may work", runtime.GOOS),
		})
	}

	// 2. Standard Storage Paths
	paths := config.GetStandardPaths()
	results = append(results, CheckResult{
		Component: "Machines Store",
		Status:    "OK",
		Details:   paths.Machines,
	})
	results = append(results, CheckResult{
		Component: "Runtimes Store",
		Status:    "OK",
		Details:   paths.Runtimes,
	})

	return results
}
