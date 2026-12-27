package updater

import (
	"os/exec"
)

func execVersion(installPath string) ([]byte, error) {
	return exec.Command(installPath, "version").Output() //nolint:gosec // G204: invokes the user's own installed uvm binary directly
}
