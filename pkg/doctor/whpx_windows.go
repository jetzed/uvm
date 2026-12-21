//go:build windows

package doctor

import (
	"syscall"
	"unsafe"
)

// probeWindowsWHPX queries WinHvPlatform.dll without requiring administrator rights.
func probeWindowsWHPX() (bool, bool) {
	dll := syscall.NewLazyDLL("WinHvPlatform.dll")
	if err := dll.Load(); err != nil {
		return false, false
	}
	proc := dll.NewProc("WHvGetCapability")
	if err := proc.Find(); err != nil {
		return false, false
	}
	var present uint32
	var written uint32
	// WHvCapabilityCodeHypervisorPresent = 0x00000000
	hr, _, _ := proc.Call(
		uintptr(0),
		uintptr(unsafe.Pointer(&present)), //nolint:gosec // G103: required by Win32 WHvGetCapability syscall ABI
		uintptr(unsafe.Sizeof(present)),
		uintptr(unsafe.Pointer(&written)), //nolint:gosec // G103: required by Win32 WHvGetCapability syscall ABI
	)
	if hr != 0 {
		return false, false
	}
	return present != 0, true
}
