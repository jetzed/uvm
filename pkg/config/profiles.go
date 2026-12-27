package config

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// repeatableFlags are QEMU flags that can appear multiple times and should be appended
// when merging child profile args onto parent profile args.
var repeatableFlags = map[string]bool{
	"-device":   true,
	"-drive":    true,
	"-nic":      true,
	"-netdev":   true,
	"-net":      true,
	"-audiodev": true,
	"-chardev":  true,
	"-object":   true,
	"-global":   true,
	"-serial":   true,
	"-cdrom":    true,
	"-fda":      true,
	"-fdb":      true,
	"-add-fd":   true,
	"-fw_cfg":   true,
	"-smbios":   true,
	"-append":   false,
}

var unsafeSlugChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// ProfileDir returns the relative directory for a profile's mutable state (vars.fd, logs).
func ProfileDir(profileName string) string {
	slug := strings.TrimSpace(profileName)
	slug = unsafeSlugChars.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-.")
	if slug == "" {
		slug = "default"
	}
	return filepath.Join("profiles", slug)
}

// ResolveProfile finds a profile by name and resolves its full inheritance chain
// from root ancestor down to the target profile. Detects missing parents and cycles.
func ResolveProfile(cfg *VMConfig, name string) (*ProfileConfig, error) {
	byName := make(map[string]*ProfileConfig, len(cfg.Profiles))
	for i := range cfg.Profiles {
		p := &cfg.Profiles[i]
		byName[p.Name] = p
	}

	var chain []*ProfileConfig
	seen := make(map[string]bool)
	cur := name
	for cur != "" {
		if seen[cur] {
			return nil, fmt.Errorf("cyclic profile inheritance detected involving %q", cur)
		}
		p, ok := byName[cur]
		if !ok {
			return nil, fmt.Errorf("profile %q not found (referenced via extends)", cur)
		}
		seen[cur] = true
		chain = append(chain, p)
		cur = strings.TrimSpace(p.Extends)
	}

	// Merge from root ancestor (end of slice) to target child (index 0).
	merged := &ProfileConfig{
		Name:    chain[0].Name,
		Default: chain[0].Default,
	}
	for i := len(chain) - 1; i >= 0; i-- {
		p := chain[i]
		if p.Arch != "" {
			merged.Arch = p.Arch
		}
		if p.Runtime != nil {
			rt := *p.Runtime
			merged.Runtime = &rt
		}
		if len(p.Disks) > 0 {
			disks := make([]DiskConfig, len(p.Disks))
			copy(disks, p.Disks)
			merged.Disks = disks
		}
		if p.Firmware != nil {
			fw := *p.Firmware
			merged.Firmware = &fw
		}
		if len(p.Env) > 0 {
			if merged.Env == nil {
				merged.Env = make(map[string]string, len(p.Env))
			}
			for k, v := range p.Env {
				merged.Env[k] = v
			}
		}
		if len(p.Args) > 0 {
			merged.Args = MergeArgs(merged.Args, p.Args)
		}
	}

	if merged.Arch == "" {
		merged.Arch = "x86_64"
	}
	if merged.Runtime != nil && merged.Runtime.Executable == "" && merged.Runtime.Flavor != "" && strings.TrimSpace(merged.Runtime.Version) == "" {
		merged.Runtime.Version = "latest"
	}
	for i := range merged.Disks {
		if merged.Disks[i].Format == "" {
			merged.Disks[i].Format = DetectDiskFormat(merged.Disks[i].Path)
		}
	}
	return merged, nil
}

// SelectDefaultProfile returns the resolved profile when exactly one profile has
// default: true. Otherwise it returns nil, all available profiles, and a descriptive error.
func SelectDefaultProfile(cfg *VMConfig) (*ProfileConfig, []ProfileConfig, error) {
	var defaults []ProfileConfig
	for _, p := range cfg.Profiles {
		if p.Default {
			defaults = append(defaults, p)
		}
	}
	if len(defaults) == 1 {
		resolved, err := ResolveProfile(cfg, defaults[0].Name)
		return resolved, nil, err
	}
	if len(defaults) == 0 {
		return nil, cfg.Profiles, fmt.Errorf("no default profile set in vm.yaml (use --profile <name> or set default: true on one profile)")
	}
	var names []string
	for _, d := range defaults {
		names = append(names, d.Name)
	}
	return nil, cfg.Profiles, fmt.Errorf("multiple profiles marked default: true (%s); select one explicitly", strings.Join(names, ", "))
}

// MergeArgs merges child QEMU arg entries onto parent entries.
// Single-value flags (e.g. -m, -smp, -display, -machine) replace the parent entry in place.
// Repeatable flags (e.g. -device, -drive, -nic) are appended.
func MergeArgs(parent, child []string) []string {
	out := make([]string, len(parent))
	copy(out, parent)

	for _, c := range child {
		cTrim := strings.TrimSpace(c)
		if cTrim == "" {
			continue
		}
		flag := argFlagName(cTrim)
		if flag != "" && !repeatableFlags[flag] {
			replaced := false
			for i, existing := range out {
				if argFlagName(strings.TrimSpace(existing)) == flag {
					out[i] = cTrim
					replaced = true
					break
				}
			}
			if !replaced {
				out = append(out, cTrim)
			}
		} else {
			out = append(out, cTrim)
		}
	}
	return out
}

func argFlagName(entry string) string {
	fields := strings.Fields(entry)
	if len(fields) == 0 {
		return ""
	}
	if strings.HasPrefix(fields[0], "-") {
		return fields[0]
	}
	return ""
}

// SplitArg splits a single YAML arg string (e.g. "-smp 8,sockets=1") into argv tokens.
func SplitArg(entry string) []string {
	var tokens []string
	var cur strings.Builder
	var inQuote rune
	escaped := false

	for _, r := range strings.TrimSpace(entry) {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && inQuote != '\'' {
			escaped = true
			continue
		}
		if inQuote != 0 {
			if r == inQuote {
				inQuote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}
		if r == '"' || r == '\'' {
			inQuote = r
			continue
		}
		if r == ' ' || r == '\t' {
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// ExtractQMPFromArgs inspects raw QEMU args for a -qmp endpoint (tcp:host:port or unix:path).
func ExtractQMPFromArgs(args []string) (network, addr string, ok bool) {
	for i := 0; i < len(args); i++ {
		tokens := SplitArg(args[i])
		if len(tokens) == 0 || tokens[0] != "-qmp" {
			continue
		}
		var spec string
		if len(tokens) >= 2 {
			spec = tokens[1]
		} else if i+1 < len(args) {
			spec = strings.TrimSpace(args[i+1])
		}
		if spec == "" {
			continue
		}
		// Strip trailing ",server,nowait" options.
		if idx := strings.IndexByte(spec, ','); idx >= 0 {
			spec = spec[:idx]
		}
		if strings.HasPrefix(spec, "tcp:") {
			return "tcp", strings.TrimPrefix(spec, "tcp:"), true
		}
		if strings.HasPrefix(spec, "unix:") {
			return "unix", strings.TrimPrefix(spec, "unix:"), true
		}
	}
	return "", "", false
}
