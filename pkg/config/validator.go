package config

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

var (
	validNameRegex    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$`)
	validSegmentRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}$`)
	validSizeRegex    = regexp.MustCompile(`^[1-9][0-9]*[KMGTPBkmgtpb]?$`)
)

// ValidateMachineName checks that a machine name is a safe identifier (1-63 ASCII
// alphanumeric characters, hyphens, or underscores, starting with alphanumeric)
// with no whitespace or path traversal characters.
func ValidateMachineName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("machine name cannot be empty")
	}
	if trimmed != name || !validNameRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid machine name %q: must be 1-63 ASCII alphanumeric characters, hyphens, or underscores", name)
	}
	return nil
}

// ValidatePathSegment checks that a runtime owner, repository, or version segment
// cannot traverse directories or contain unsafe characters.
func ValidatePathSegment(kind, value string) error {
	if value == "" || value == "." || value == ".." || strings.Contains(value, "..") {
		return fmt.Errorf("invalid runtime %s %q: must not be empty or contain '..'", kind, value)
	}
	if !validSegmentRegex.MatchString(value) {
		return fmt.Errorf("invalid runtime %s %q: must match %s", kind, value, validSegmentRegex.String())
	}
	return nil
}

// ParseRepoFlavor extracts and validates (owner, repo) from a GitHub runtime identifier
// such as "owner/repo", "github.com/owner/repo", or "https://github.com/owner/repo(.git)".
func ParseRepoFlavor(flavor string) (string, string, error) {
	s := strings.TrimSpace(flavor)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "github.com/")
	s = strings.TrimSuffix(s, ".git")
	s = strings.Trim(s, "/")

	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return "", "", fmt.Errorf("runtime.flavor must be an explicit repo reference 'owner/repo' (got %q)", flavor)
	}
	if err := ValidatePathSegment("owner", parts[0]); err != nil {
		return "", "", err
	}
	if err := ValidatePathSegment("repo", parts[1]); err != nil {
		return "", "", err
	}
	return parts[0], parts[1], nil
}

// ValidateAssetPattern checks that an optional runtime.asset selector is a safe
// filename or glob pattern without directory traversal or path separators.
func ValidateAssetPattern(pattern string) error {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return nil
	}
	if strings.ContainsAny(p, `/\`) || strings.Contains(p, "..") {
		return fmt.Errorf("invalid runtime.asset %q: must not contain path separators or '..'", pattern)
	}
	if _, err := path.Match(p, "test.zip"); err != nil {
		return fmt.Errorf("invalid runtime.asset glob %q: %w", pattern, err)
	}
	return nil
}

// ValidateVMConfig validates essential configuration parameters and schema v2 rules.
func ValidateVMConfig(cfg *VMConfig) error {
	if cfg.Version != SchemaVersion {
		return fmt.Errorf("unsupported vm.yaml schema version %q (expected %q; set version: %q and use runtime.flavor: \"owner/repo\")",
			cfg.Version, SchemaVersion, SchemaVersion)
	}

	if err := ValidateMachineName(cfg.Name); err != nil {
		return err
	}

	if cfg.Runtime.Executable == "" {
		if _, _, err := ParseRepoFlavor(cfg.Runtime.Flavor); err != nil {
			return err
		}
		if cfg.Runtime.Version != "" {
			if err := ValidatePathSegment("version", cfg.Runtime.Version); err != nil {
				return err
			}
		}
		if err := ValidateAssetPattern(cfg.Runtime.Asset); err != nil {
			return err
		}
	}

	if cfg.Hardware.CPU.Cores <= 0 || cfg.Hardware.CPU.Sockets <= 0 || cfg.Hardware.CPU.Threads <= 0 {
		return fmt.Errorf("cpu cores (%d), sockets (%d), and threads (%d) must be greater than 0",
			cfg.Hardware.CPU.Cores, cfg.Hardware.CPU.Sockets, cfg.Hardware.CPU.Threads)
	}

	if !validSizeRegex.MatchString(cfg.Hardware.Memory.Size) {
		return fmt.Errorf("invalid hardware.memory.size %q (expected positive integer with optional K/M/G/T suffix, e.g. '4G')", cfg.Hardware.Memory.Size)
	}

	validAccel := map[string]bool{
		"raw-native":  true,
		"hyperv-safe": true,
		"hyperv-perf": true,
		"tcg":         true,
	}
	if !validAccel[cfg.Acceleration.Mode] {
		return fmt.Errorf("unsupported acceleration mode %q", cfg.Acceleration.Mode)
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
		return fmt.Errorf("unsupported acceleration backend %q", cfg.Acceleration.Backend)
	}

	if cfg.Machine.RTCBase != "" && cfg.Machine.RTCBase != "utc" && cfg.Machine.RTCBase != "localtime" {
		return fmt.Errorf("unsupported machine rtc_base %q (must be 'utc' or 'localtime')", cfg.Machine.RTCBase)
	}

	validGfx := map[string]bool{
		"venus-3d":  true,
		"virgl-3d":  true,
		"virtio-2d": true,
		"vga":       true,
		"headless":  true,
	}
	if !validGfx[cfg.Graphics.Mode] {
		return fmt.Errorf("unsupported graphics mode %q", cfg.Graphics.Mode)
	}

	validDisplay := map[string]bool{
		"":      true,
		"sdl":   true,
		"gtk":   true,
		"cocoa": true,
		"vnc":   true,
		"none":  true,
	}
	if !validDisplay[cfg.Graphics.Display] {
		return fmt.Errorf("unsupported graphics display %q", cfg.Graphics.Display)
	}

	validGPUPref := map[string]bool{
		"":                 true,
		"system":           true,
		"auto":             true,
		"high-performance": true,
		"power-saving":     true,
	}
	if !validGPUPref[cfg.Graphics.GPUPreference] {
		return fmt.Errorf("unsupported graphics gpu_preference %q (supported: system, auto, high-performance, power-saving)", cfg.Graphics.GPUPreference)
	}

	validFirmware := map[string]bool{
		"":     true,
		"uefi": true,
		"bios": true,
	}
	if !validFirmware[cfg.Firmware.Type] {
		return fmt.Errorf("unsupported firmware type %q (supported: uefi, bios)", cfg.Firmware.Type)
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
		return fmt.Errorf("unsupported network mode %q", cfg.Network.Mode)
	}

	for _, p := range cfg.Network.Ports {
		if p.Host < 1 || p.Host > 65535 || p.Guest < 1 || p.Guest > 65535 {
			return fmt.Errorf("invalid port forward %d:%d (ports must be 1-65535)", p.Host, p.Guest)
		}
		if p.Protocol != "" && p.Protocol != "tcp" && p.Protocol != "udp" {
			return fmt.Errorf("unsupported port forward protocol %q (supported: tcp, udp)", p.Protocol)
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
	validFormat := map[string]bool{
		"":      true,
		"raw":   true,
		"qcow2": true,
		"vhdx":  true,
		"vpc":   true,
		"vmdk":  true,
	}
	for _, d := range cfg.Storage.Disks {
		if !validIface[d.Interface] {
			return fmt.Errorf("unsupported disk interface %q for %s (supported: virtio, nvme, ide, scsi, sd)", d.Interface, d.Path)
		}
		if !validFormat[d.Format] {
			return fmt.Errorf("unsupported disk format %q for %s (supported: raw, qcow2, vhdx, vpc, vmdk)", d.Format, d.Path)
		}
		if d.Size != "" && !validSizeRegex.MatchString(d.Size) {
			return fmt.Errorf("invalid disk size %q for %s (expected positive integer with optional K/M/G/T suffix)", d.Size, d.Path)
		}
	}

	validAudio := map[string]bool{
		"":          true,
		"none":      true,
		"virtio":    true,
		"intel-hda": true,
		"ac97":      true,
	}
	if !validAudio[cfg.Peripherals.Audio] {
		return fmt.Errorf("unsupported audio mode %q", cfg.Peripherals.Audio)
	}

	validPointer := map[string]bool{
		"":             true,
		"tablet-pinch": true,
		"tablet":       true,
		"ps2":          true,
		"none":         true,
	}
	if !validPointer[cfg.Peripherals.Pointer] {
		return fmt.Errorf("unsupported pointer mode %q", cfg.Peripherals.Pointer)
	}

	validKeyboard := map[string]bool{
		"":       true,
		"virtio": true,
		"usb":    true,
		"ps2":    true,
		"none":   true,
	}
	if !validKeyboard[cfg.Peripherals.Keyboard] {
		return fmt.Errorf("unsupported keyboard mode %q", cfg.Peripherals.Keyboard)
	}

	return nil
}
