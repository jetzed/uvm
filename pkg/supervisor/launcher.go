package supervisor

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// LaunchOptions defines runtime execution parameters.
type LaunchOptions struct {
	VMName     string
	Executable string
	Args       []string
	Env        []string
	WorkDir    string
	LogFile    string // Empty if logging is disabled by config
	GuiMode    bool
}

// Launch executes the emulator process synchronously (CLI) or detached (GUI).
// Concurrency safety is enforced at the OS kernel level via QEMU's native block layer
// locking (ADR-0002), without artificial lock files.
func Launch(opts LaunchOptions) error {
	cmd := exec.Command(opts.Executable, opts.Args...)
	cmd.Dir = opts.WorkDir
	if len(opts.Env) > 0 {
		cmd.Env = mergeEnv(os.Environ(), opts.Env, runtime.GOOS == "windows")
	}

	var logWriter io.WriteCloser
	if opts.LogFile != "" {
		logPath := opts.LogFile
		if !filepath.IsAbs(logPath) {
			logPath = filepath.Join(opts.WorkDir, logPath)
		}
		if err := os.MkdirAll(filepath.Dir(logPath), 0750); err != nil {
			return fmt.Errorf("failed to create log directory: %w", err)
		}
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return fmt.Errorf("failed to open log file %s: %w", opts.LogFile, err)
		}
		logWriter = f
		defer func() { _ = f.Close() }()

		timestamp := time.Now().Format("2006-01-02 15:04:05")
		header := fmt.Sprintf("\n--- [UVM Session Start: %s | Executable: %s] ---\nCommand: %s %s\n\n",
			timestamp, filepath.Base(opts.Executable), opts.Executable, strings.Join(opts.Args, " "))
		_, _ = f.WriteString(header)
	}

	if opts.GuiMode {
		// Windowless detached execution (using w.exe)
		var stderrBuf bytes.Buffer
		if logWriter != nil {
			cmd.Stdout = logWriter
			cmd.Stderr = io.MultiWriter(&stderrBuf, logWriter)
		} else {
			cmd.Stderr = &stderrBuf
		}

		if err := cmd.Start(); err != nil {
			return fmt.Errorf("failed to start emulator process: %w", err)
		}

		// Initial launch grace period to catch immediate startup errors (e.g. disk block lock collisions)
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
			// Process is running healthy in background and has passed QEMU block-layer lock checks
			return nil
		}
	}

	// Interactive synchronous execution
	if logWriter != nil {
		cmd.Stdout = io.MultiWriter(os.Stdout, logWriter)
		cmd.Stderr = io.MultiWriter(os.Stderr, logWriter)
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	cmd.Stdin = os.Stdin

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return fmt.Errorf("emulator exited with code %d", exitErr.ExitCode())
		}
		return fmt.Errorf("failed to run emulator: %w", err)
	}

	return nil
}

func mergeEnv(base, overrides []string, caseInsensitive bool) []string {
	if len(overrides) == 0 {
		return base
	}
	keyOf := func(kv string) string {
		k, _, _ := strings.Cut(kv, "=")
		if caseInsensitive {
			return strings.ToUpper(k)
		}
		return k
	}
	skip := make(map[string]bool, len(overrides))
	for _, ov := range overrides {
		skip[keyOf(ov)] = true
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		if !skip[keyOf(kv)] {
			out = append(out, kv)
		}
	}
	return append(out, overrides...)
}
