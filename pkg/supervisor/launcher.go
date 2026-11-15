package supervisor

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// LaunchOptions defines runtime execution parameters.
type LaunchOptions struct {
	Executable string
	Args       []string
	WorkDir    string
	GuiMode    bool
	DebugMode  bool
}

// Launch executes the emulator process synchronously (CLI) or detached (GUI).
func Launch(opts LaunchOptions) error {
	cmd := exec.Command(opts.Executable, opts.Args...)
	cmd.Dir = opts.WorkDir

	if opts.GuiMode {
		// Windowless detached execution (using w.exe)
		var stderrBuf bytes.Buffer
		cmd.Stderr = &stderrBuf

		if err := cmd.Start(); err != nil {
			return fmt.Errorf("failed to start emulator process: %w", err)
		}

		// Initial launch grace period to catch immediate startup errors (e.g. disk lock collisions)
		done := make(chan error, 1)
		go func() {
			done <- cmd.Wait()
		}()

		select {
		case err := <-done:
			if err != nil {
				errMsg := stderrBuf.String()
				if errMsg != "" {
					return fmt.Errorf("emulator startup failed:\n%s", errMsg)
				}
				return fmt.Errorf("emulator exited immediately with error: %w", err)
			}
			return nil
		case <-time.After(1500 * time.Millisecond):
			// Process is running healthy in background
			return nil
		}
	}

	// Interactive synchronous execution streaming stdout/stderr
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return fmt.Errorf("emulator exited with code %d", exitErr.ExitCode())
		}
		return fmt.Errorf("failed to run emulator: %w", err)
	}

	return nil
}
