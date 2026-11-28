package supervisor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLaunchOptInAndAbsoluteLogging(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go binary not found in PATH")
	}

	// 1. Disabled logging writes zero files
	dirNoLog := t.TempDir()
	err = Launch(LaunchOptions{
		VMName:     "nolog-vm",
		Executable: goBin,
		Args:       []string{"version"},
		WorkDir:    dirNoLog,
		LogFile:    "",
	})
	if err != nil {
		t.Fatalf("Launch (no log) failed: %v", err)
	}
	entries, _ := os.ReadDir(dirNoLog)
	if len(entries) != 0 {
		t.Errorf("expected zero files when logging disabled, found %d", len(entries))
	}

	// 2. Relative LogFile writes inside WorkDir
	dirRel := t.TempDir()
	err = Launch(LaunchOptions{
		VMName:     "rel-vm",
		Executable: goBin,
		Args:       []string{"version"},
		WorkDir:    dirRel,
		LogFile:    "qemu.log",
	})
	if err != nil {
		t.Fatalf("Launch (rel log) failed: %v", err)
	}
	relData, err := os.ReadFile(filepath.Join(dirRel, "qemu.log"))
	if err != nil || !strings.Contains(string(relData), "go version") {
		t.Errorf("expected qemu.log inside WorkDir with command output, err=%v", err)
	}

	// 3. Absolute LogFile respects absolute destination outside WorkDir
	dirAbsWork := t.TempDir()
	dirAbsLogs := t.TempDir()
	absLogPath := filepath.Join(dirAbsLogs, "external.log")
	err = Launch(LaunchOptions{
		VMName:     "abs-vm",
		Executable: goBin,
		Args:       []string{"version"},
		WorkDir:    dirAbsWork,
		LogFile:    absLogPath,
	})
	if err != nil {
		t.Fatalf("Launch (abs log) failed: %v", err)
	}
	if _, err := os.Stat(absLogPath); err != nil {
		t.Errorf("expected log at absolute path %s, got %v", absLogPath, err)
	}
	workEntries, _ := os.ReadDir(dirAbsWork)
	if len(workEntries) != 0 {
		t.Errorf("expected zero files in WorkDir when using absolute LogFile, got %d", len(workEntries))
	}
}
