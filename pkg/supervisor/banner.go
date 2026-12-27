package supervisor

import (
	"fmt"

	"github.com/jetzed/uvm/pkg/config"
)

// PrintHardwareBanner displays a concise launch summary for the selected profile.
func PrintHardwareBanner(cfg *config.VMConfig, profile *config.ProfileConfig, execPath string, qmpAddr string) {
	fmt.Println("==============================================================================")
	fmt.Println("                     UVM PROFILE & RUNTIME STATUS                             ")
	fmt.Println("==============================================================================")
	fmt.Printf("  %-16s: %s\n", "Machine Name", cfg.Name)
	fmt.Printf("  %-16s: %s\n", "Profile", profile.Name)
	if profile.Runtime != nil {
		rt := profile.Runtime.Flavor
		if profile.Runtime.Version != "" {
			rt += "@" + profile.Runtime.Version
		}
		if profile.Runtime.Executable != "" {
			rt = profile.Runtime.Executable
		}
		fmt.Printf("  %-16s: %s\n", "Runtime", rt)
	}
	if len(profile.Disks) > 0 {
		d := profile.Disks[0]
		fmt.Printf("  %-16s: %s (%s)\n", "Primary Disk", d.Path, d.Format)
	}
	if qmpAddr != "" {
		fmt.Printf("  %-16s: %s\n", "QMP Controller", qmpAddr)
	}
	fmt.Printf("  %-16s: %s\n", "Emulator Binary", execPath)
	fmt.Println("==============================================================================")
}
