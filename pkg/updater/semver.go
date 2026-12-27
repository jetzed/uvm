package updater

import (
	"fmt"
	"strconv"
	"strings"
)

// SemVer represents a parsed Semantic Version (major.minor.patch[-prerelease]).
type SemVer struct {
	Major int
	Minor int
	Patch int
	Pre   []string
	Raw   string
}

// ParseSemVer parses a version string such as "0.10.0", "v0.11.0", or "v1.0.0-rc.1".
// Build metadata ("+...") is ignored per SemVer 2.0.0 precedence rules.
func ParseSemVer(raw string) (SemVer, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return SemVer{}, fmt.Errorf("empty version string")
	}
	trimmed := strings.TrimPrefix(s, "v")
	trimmed, _, _ = strings.Cut(trimmed, "+")
	core, pre, hasPre := strings.Cut(trimmed, "-")

	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return SemVer{}, fmt.Errorf("invalid SemVer %q", raw)
	}
	nums := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return SemVer{}, fmt.Errorf("invalid SemVer component %q in %q", p, raw)
		}
		nums[i] = n
	}

	var preParts []string
	if hasPre {
		if pre == "" {
			return SemVer{}, fmt.Errorf("empty prerelease in %q", raw)
		}
		preParts = strings.Split(pre, ".")
	}

	return SemVer{
		Major: nums[0],
		Minor: nums[1],
		Patch: nums[2],
		Pre:   preParts,
		Raw:   s,
	}, nil
}

// Compare compares a with b per SemVer 2.0.0 precedence rules.
// Returns -1 if a < b, 0 if a == b, and +1 if a > b.
func (a SemVer) Compare(b SemVer) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}

	if len(a.Pre) == 0 && len(b.Pre) == 0 {
		return 0
	}
	if len(a.Pre) == 0 {
		return 1
	}
	if len(b.Pre) == 0 {
		return -1
	}

	n := len(a.Pre)
	if len(b.Pre) < n {
		n = len(b.Pre)
	}
	for i := 0; i < n; i++ {
		if a.Pre[i] == b.Pre[i] {
			continue
		}
		ai, aErr := strconv.Atoi(a.Pre[i])
		bi, bErr := strconv.Atoi(b.Pre[i])
		switch {
		case aErr == nil && bErr == nil:
			return cmpInt(ai, bi)
		case aErr == nil:
			return -1
		case bErr == nil:
			return 1
		default:
			if a.Pre[i] < b.Pre[i] {
				return -1
			}
			return 1
		}
	}
	return cmpInt(len(a.Pre), len(b.Pre))
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
