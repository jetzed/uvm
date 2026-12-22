package version

import "fmt"

var (
	// Version defines the current SemVer release of UVM.
	Version = "0.10.0"

	// GitCommit is injected at build time via -ldflags.
	GitCommit = "dev"

	// BuildDate is injected at build time via -ldflags.
	BuildDate = "unknown"
)

// FullString returns formatted version information including commit and build date if present.
func FullString() string {
	if GitCommit != "dev" && BuildDate != "unknown" {
		return fmt.Sprintf("uvm version %s (commit: %s, built: %s)", Version, GitCommit, BuildDate)
	}
	if GitCommit != "dev" {
		return fmt.Sprintf("uvm version %s (commit: %s)", Version, GitCommit)
	}
	return fmt.Sprintf("uvm version %s", Version)
}
