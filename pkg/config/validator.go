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

// ValidateVMConfig validates schema v3 configuration and profile inheritance integrity.
func ValidateVMConfig(cfg *VMConfig) error {
	if cfg.Version != SchemaVersion {
		return fmt.Errorf("unsupported vm.yaml schema version %q (expected %q)", cfg.Version, SchemaVersion)
	}
	if err := ValidateMachineName(cfg.Name); err != nil {
		return err
	}
	if len(cfg.Profiles) == 0 {
		return fmt.Errorf("at least one profile is required under 'profiles'")
	}

	seen := make(map[string]bool, len(cfg.Profiles))
	for _, p := range cfg.Profiles {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			return fmt.Errorf("profile name cannot be empty")
		}
		if seen[p.Name] {
			return fmt.Errorf("duplicate profile name %q", p.Name)
		}
		seen[p.Name] = true
	}

	validFormat := map[string]bool{
		"":      true,
		"raw":   true,
		"qcow2": true,
		"vhdx":  true,
		"vpc":   true,
		"vmdk":  true,
	}

	for _, p := range cfg.Profiles {
		resolved, err := ResolveProfile(cfg, p.Name)
		if err != nil {
			return err
		}
		if resolved.Runtime != nil && resolved.Runtime.Executable == "" && resolved.Runtime.Flavor != "" {
			if _, _, err := ParseRepoFlavor(resolved.Runtime.Flavor); err != nil {
				return fmt.Errorf("profile %q: %w", p.Name, err)
			}
			if resolved.Runtime.Version != "" {
				if err := ValidatePathSegment("version", resolved.Runtime.Version); err != nil {
					return fmt.Errorf("profile %q: %w", p.Name, err)
				}
			}
			if err := ValidateAssetPattern(resolved.Runtime.Asset); err != nil {
				return fmt.Errorf("profile %q: %w", p.Name, err)
			}
		}
		for _, d := range resolved.Disks {
			if !validFormat[d.Format] {
				return fmt.Errorf("profile %q: unsupported disk format %q for %s", p.Name, d.Format, d.Path)
			}
			if d.Size != "" && !validSizeRegex.MatchString(d.Size) {
				return fmt.Errorf("profile %q: invalid disk size %q for %s", p.Name, d.Size, d.Path)
			}
		}
	}

	return nil
}
