//go:build !windows

package supervisor

import "strings"

// ResolveGPUSelection currently applies per-launch VK_DRIVER_FILES overrides on Windows.
// On non-Windows hosts it returns a safe no-op selection.
func ResolveGPUSelection(pref string) GPUSelection {
	mode := strings.ToLower(strings.TrimSpace(pref))
	if mode == "" {
		mode = "system"
	}
	return GPUSelection{Requested: mode, Resolved: "system", PowerSource: "unknown"}
}
