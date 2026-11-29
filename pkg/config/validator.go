package config

import (
	"fmt"
	"regexp"
	"strings"
)

var validNameRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$`)

// ValidateMachineName validates that a machine name adheres to RFC 1123 identifier rules
// and contains no whitespace or path traversal characters.
func ValidateMachineName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("machine name cannot be empty")
	}
	if trimmed != name || !validNameRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid machine name '%s': must be 1-63 alphanumeric characters, hyphens, or underscores", name)
	}
	return nil
}

// ValidateVMConfig validates essential configuration parameters.
func ValidateVMConfig(cfg *VMConfig) error {
	if err := ValidateMachineName(cfg.Name); err != nil {
		return err
	}

	if cfg.Hardware.CPU.Cores <= 0 || cfg.Hardware.CPU.Sockets <= 0 || cfg.Hardware.CPU.Threads <= 0 {
		return fmt.Errorf("cpu cores (%d), sockets (%d), and threads (%d) must be greater than 0",
			cfg.Hardware.CPU.Cores, cfg.Hardware.CPU.Sockets, cfg.Hardware.CPU.Threads)
	}

	validAccel := map[string]bool{
		"raw-native":  true,
		"hyperv-safe": true,
		"hyperv-perf": true,
		"tcg":         true,
	}
	if !validAccel[cfg.Acceleration.Mode] {
		return fmt.Errorf("unsupported acceleration mode '%s'", cfg.Acceleration.Mode)
	}

	validBackend := map[string]bool{
		"":     true,
		"auto": true,
		"whpx": true,
		"kvm":  true,
		"hvf":  true,
		"tcg":  true,
	}
	if !validBackend[cfg.Acceleration.Backend] {
		return fmt.Errorf("unsupported acceleration backend '%s'", cfg.Acceleration.Backend)
	}

	if cfg.Machine.RTCBase != "" && cfg.Machine.RTCBase != "utc" && cfg.Machine.RTCBase != "localtime" {
		return fmt.Errorf("unsupported machine rtc_base '%s' (must be 'utc' or 'localtime')", cfg.Machine.RTCBase)
	}

	validGfx := map[string]bool{
		"venus-3d":  true,
		"virgl-3d":  true,
		"virtio-2d": true,
		"vga":       true,
		"headless":  true,
	}
	if !validGfx[cfg.Graphics.Mode] {
		return fmt.Errorf("unsupported graphics mode '%s'", cfg.Graphics.Mode)
	}

	validNet := map[string]bool{
		"nat-portfwd":   true,
		"nat":           true,
		"isolated":      true,
		"tap":           true,
		"hyperv-switch": true,
		"none":          true,
	}
	if !validNet[cfg.Network.Mode] {
		return fmt.Errorf("unsupported network mode '%s'", cfg.Network.Mode)
	}

	for _, p := range cfg.Network.Ports {
		if p.Host <= 0 || p.Guest <= 0 {
			return fmt.Errorf("invalid port forward %d:%d (ports must be > 0)", p.Host, p.Guest)
		}
	}

	if cfg.QMP.Port < 0 || cfg.QMP.Port > 65535 {
		return fmt.Errorf("invalid QMP port %d (must be 0 or 1-65535)", cfg.QMP.Port)
	}

	validIface := map[string]bool{
		"":       true,
		"virtio": true,
		"nvme":   true,
		"ide":    true,
		"scsi":   true,
		"sd":     true,
	}
	for _, d := range cfg.Storage.Disks {
		if !validIface[d.Interface] {
			return fmt.Errorf("unsupported disk interface '%s' for %s (supported: virtio, nvme, ide, scsi)", d.Interface, d.Path)
		}
	}

	return nil
}
