package compiler

import (
	"fmt"
	"uvm/pkg/config"
)

func compileAccel(cfg *config.VMConfig) ([]string, error) {
	cpuModel := cfg.Hardware.CPU.Model
	if cpuModel == "" {
		cpuModel = "host"
	}

	switch cfg.Acceleration.Mode {
	case "raw-native":
		// Optimal for Linux Guests: pure host passthrough, stable timer & LUKS safe
		return []string{
			"-accel", "whpx",
			"-cpu", cpuModel,
		}, nil

	case "hyperv-safe":
		// Universal stability for Windows: user-space IRQ chip, core enlightenments
		return []string{
			"-accel", "whpx,kernel-irqchip=off",
			"-cpu", fmt.Sprintf("%s,hv_relaxed,hv_spinlocks=0x1fff,hv_vapic,hv_time", cpuModel),
		}, nil

	case "hyperv-perf":
		// Maximum performance for high-load Windows VMs
		return []string{
			"-accel", "whpx",
			"-cpu", fmt.Sprintf("%s,hv_relaxed,hv_spinlocks=0x1fff,hv_vapic,hv_time,hv_synic,hv_stimer,hv_frequencies", cpuModel),
		}, nil

	case "tcg":
		// Pure software instruction translation fallback
		return []string{
			"-accel", "tcg",
			"-cpu", "qemu64",
		}, nil

	default:
		return nil, fmt.Errorf("unrecognized acceleration mode: %s", cfg.Acceleration.Mode)
	}
}
