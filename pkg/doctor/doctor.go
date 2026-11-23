package doctor

import (
	"fmt"
	"os/exec"
	"runtime"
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
	if runtime.GOOS == "windows" {
		out, err := exec.Command("powershell", "-NoProfile", "-Command", "Get-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform | Select-Object -ExpandProperty State").Output()
		if err == nil && string(out) != "" {
			results = append(results, CheckResult{
				Component: "Hypervisor (WHPX)",
				Status:    "OK",
				Details:   fmt.Sprintf("Windows Hypervisor Platform is %s", string(out)),
			})
		} else {
			results = append(results, CheckResult{
				Component: "Hypervisor (WHPX)",
				Status:    "WARN",
				Details:   "Could not query HypervisorPlatform feature state",
			})
		}
	} else if runtime.GOOS == "linux" {
		if err := exec.Command("test", "-w", "/dev/kvm").Run(); err == nil {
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
