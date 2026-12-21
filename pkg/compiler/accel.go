package compiler

import (
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"runtime"
	"strings"
)

// ResolveAccelBackend selects the QEMU -accel driver from config or host OS.
func ResolveAccelBackend(backend, hostOS string) string {
	if backend != "" && backend != "auto" {
		return backend
	}
	switch hostOS {
	case "windows":
		return "whpx"
	case "linux":
		return "kvm"
	case "darwin":
		return "hvf"
	default:
		return "tcg"
	}
}

func compileAccel(cfg *config.VMConfig) ([]string, error) {
	return compileAccelForOS(cfg, runtime.GOOS)
}

func compileAccelForOS(cfg *config.VMConfig, hostOS string) ([]string, error) {
	cpuModel := cfg.Hardware.CPU.Model
	if cpuModel == "" {
		cpuModel = "host"
	}
	backend := ResolveAccelBackend(cfg.Acceleration.Backend, hostOS)

	switch cfg.Acceleration.Mode {
	case "raw-native":
		// Pure host passthrough without synthetic timer enlightenments
		accelOpt := backend
		if cfg.Acceleration.KernelIRQChip != "" {
			accelOpt += ",kernel-irqchip=" + cfg.Acceleration.KernelIRQChip
		}
		cpuOpt := cpuModel
		if len(cfg.Acceleration.CPUFlags) > 0 {
			cpuOpt += "," + strings.Join(cfg.Acceleration.CPUFlags, ",")
		}
		return []string{
			"-accel", accelOpt,
			"-cpu", cpuOpt,
		}, nil

	case "hyperv-safe":
		// Windows guest stability profile (user-space IRQ chip when WHPX is active unless overridden)
		accelOpt := backend
		irqChip := cfg.Acceleration.KernelIRQChip
		if irqChip == "" && backend == "whpx" {
			irqChip = "off"
		}
		if irqChip != "" {
			accelOpt += ",kernel-irqchip=" + irqChip
		}
		flags := cfg.Acceleration.CPUFlags
		if len(flags) == 0 {
			flags = []string{"hv_relaxed", "hv_spinlocks=0x1fff", "hv_vapic", "hv_time"}
		}
		return []string{
			"-accel", accelOpt,
			"-cpu", fmt.Sprintf("%s,%s", cpuModel, strings.Join(flags, ",")),
		}, nil

	case "hyperv-perf":
		// High-performance Windows guest profile with synthetic timers and frequencies
		accelOpt := backend
		if cfg.Acceleration.KernelIRQChip != "" {
			accelOpt += ",kernel-irqchip=" + cfg.Acceleration.KernelIRQChip
		}
		flags := cfg.Acceleration.CPUFlags
		if len(flags) == 0 {
			flags = []string{"hv_relaxed", "hv_spinlocks=0x1fff", "hv_vapic", "hv_time", "hv_synic", "hv_stimer", "hv_frequencies"}
		}
		return []string{
			"-accel", accelOpt,
			"-cpu", fmt.Sprintf("%s,%s", cpuModel, strings.Join(flags, ",")),
		}, nil

	case "tcg":
		// Software instruction translation fallback
		tcgCPU := cpuModel
		if tcgCPU == "" || tcgCPU == "host" {
			tcgCPU = "qemu64"
		}
		return []string{
			"-accel", "tcg",
			"-cpu", tcgCPU,
		}, nil

	default:
		return nil, fmt.Errorf("unrecognized acceleration mode: %s", cfg.Acceleration.Mode)
	}
}
