package supervisor

import (
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"strings"
)

// PrintHardwareBanner displays a structured hardware summary before launch.
func PrintHardwareBanner(cfg *config.VMConfig, execPath string, qmpPort string) {
	fmt.Println("==============================================================================")
	fmt.Println("                UVM HARDWARE PROFILE & RUNTIME STATUS                         ")
	fmt.Println("==============================================================================")
	fmt.Printf("  %-16s: %s\n", "Machine Name", cfg.Name)
	fmt.Printf("  %-16s: %s (%s)\n", "Target OS", cfg.OS, cfg.Runtime.Flavor)
	fmt.Printf("  %-16s: %d vCPU cores | %s RAM | CPU: %s\n", "Compute",
		cfg.Hardware.CPU.Cores, cfg.Hardware.Memory.Size, cfg.Hardware.CPU.Model)
	fmt.Printf("  %-16s: %s\n", "Virtualization", cfg.Acceleration.Mode)
	fmt.Printf("  %-16s: %s (HostMem: %s)\n", "Graphics Display", cfg.Graphics.Mode, cfg.Graphics.HostMemory)

	if len(cfg.Storage.Disks) > 0 {
		d := cfg.Storage.Disks[0]
		fmt.Printf("  %-16s: %s (%s, cache=%s)\n", "Primary Disk", d.Path, d.Format, d.Cache)
	}

	fmt.Printf("  %-16s: %s (Audio) | %s (Pointer)\n", "Devices", cfg.Peripherals.Audio, cfg.Peripherals.Pointer)

	if len(cfg.Network.Ports) > 0 {
		var portStrs []string
		for _, p := range cfg.Network.Ports {
			portStrs = append(portStrs, fmt.Sprintf("%d->%d", p.Host, p.Guest))
		}
		fmt.Printf("  %-16s: %s [%s]\n", "Network Mode", cfg.Network.Mode, strings.Join(portStrs, ", "))
	} else {
		fmt.Printf("  %-16s: %s\n", "Network Mode", cfg.Network.Mode)
	}

	if qmpPort != "" {
		fmt.Printf("  %-16s: %s (ACPI Powerdown & Status Enabled)\n", "QMP Controller", qmpPort)
	}

	fmt.Printf("  %-16s: %s\n", "Emulator Binary", execPath)
	fmt.Println("==============================================================================")
}
