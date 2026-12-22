//go:build windows

package supervisor

import (
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

const displayClassRegPath = `HKLM\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`

type systemPowerStatus struct {
	acLineStatus        byte
	batteryFlag         byte
	batteryLifePercent  byte
	systemStatusFlag    byte
	batteryLifeTime     uint32
	batteryFullLifeTime uint32
}

func detectHostACPower() (onAC bool, known bool) {
	dll := syscall.NewLazyDLL("kernel32.dll")
	proc := dll.NewProc("GetSystemPowerStatus")
	var status systemPowerStatus
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&status))) //nolint:gosec // G103: required by Win32 GetSystemPowerStatus syscall ABI
	if r == 0 || status.acLineStatus == 255 {
		return true, false
	}
	return status.acLineStatus == 1, true
}

func regQueryValue(valueName string) string {
	cmd := exec.Command("reg.exe", "query", displayClassRegPath, "/s", "/v", valueName)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// ResolveGPUSelection resolves graphics.gpu_preference into a child-process VK_DRIVER_FILES
// override without modifying the Windows Registry.
func ResolveGPUSelection(pref string) GPUSelection {
	mode := strings.ToLower(strings.TrimSpace(pref))
	if mode == "" || mode == "system" {
		return GPUSelection{Requested: pref, Resolved: "system", PowerSource: "unknown"}
	}
	onAC, known := detectHostACPower()
	adapters := parseRegDisplayValues(
		regQueryValue("VulkanDriverName"),
		regQueryValue("DriverDesc"),
		regQueryValue("HardwareInformation.qwMemorySize"),
	)
	return selectGPUForPreference(adapters, mode, onAC, known)
}
