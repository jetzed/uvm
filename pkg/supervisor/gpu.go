package supervisor

import (
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
)

// GPUAdapter describes a host GPU discovered with a Vulkan ICD manifest.
type GPUAdapter struct {
	Name        string
	ICDPath     string
	MemoryBytes uint64
}

// GPUSelection records the resolved per-launch Vulkan GPU environment override.
type GPUSelection struct {
	Requested   string
	Resolved    string // "system", "high-performance", or "power-saving"
	PowerSource string // "ac", "battery", or "unknown"
	AdapterName string
	ICDPath     string
	Env         []string
}

func parseRegDisplayValues(vulkanOut, descOut, memOut string) []GPUAdapter {
	byKey := make(map[string]*GPUAdapter)
	ensure := func(key string) *GPUAdapter {
		if a, ok := byKey[key]; ok {
			return a
		}
		a := &GPUAdapter{}
		byKey[key] = a
		return a
	}

	parseSection := func(out string, apply func(a *GPUAdapter, regType, val string)) {
		var curKey string
		for _, rawLine := range strings.Split(out, "\n") {
			line := strings.TrimSpace(rawLine)
			if line == "" || strings.HasPrefix(line, "End of search:") {
				continue
			}
			if strings.HasPrefix(line, "HKEY_") {
				curKey = strings.ToLower(line)
				continue
			}
			if curKey == "" {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			regType := strings.ToUpper(fields[1])
			// Preserve spaces inside values such as GPU names or paths.
			idx := strings.Index(line, fields[1])
			if idx < 0 {
				continue
			}
			val := strings.TrimSpace(line[idx+len(fields[1]):])
			apply(ensure(curKey), regType, val)
		}
	}

	parseSection(vulkanOut, func(a *GPUAdapter, regType, val string) {
		if regType == "REG_MULTI_SZ" {
			parts := strings.Split(val, `\0`)
			val = strings.TrimSpace(parts[0])
		}
		if strings.HasSuffix(strings.ToLower(val), ".json") {
			a.ICDPath = val
		}
	})
	parseSection(descOut, func(a *GPUAdapter, _ string, val string) {
		a.Name = val
	})
	parseSection(memOut, func(a *GPUAdapter, regType, val string) {
		switch regType {
		case "REG_QWORD", "REG_DWORD":
			trimmed := strings.TrimPrefix(strings.ToLower(val), "0x")
			if n, err := strconv.ParseUint(trimmed, 16, 64); err == nil {
				a.MemoryBytes = n
			}
		case "REG_BINARY":
			b, err := hex.DecodeString(strings.TrimSpace(val))
			if err == nil && len(b) >= 4 {
				var n uint64
				limit := len(b)
				if limit > 8 {
					limit = 8
				}
				for i := 0; i < limit; i++ {
					n |= uint64(b[i]) << (8 * i)
				}
				a.MemoryBytes = n
			}
		}
	})

	var adapters []GPUAdapter
	for _, a := range byKey {
		if a.ICDPath != "" {
			adapters = append(adapters, *a)
		}
	}
	return adapters
}

func selectGPUForPreference(adapters []GPUAdapter, pref string, onAC bool, powerKnown bool) GPUSelection {
	sel := GPUSelection{
		Requested:   pref,
		Resolved:    "system",
		PowerSource: "unknown",
	}
	if powerKnown {
		if onAC {
			sel.PowerSource = "ac"
		} else {
			sel.PowerSource = "battery"
		}
	}

	mode := strings.ToLower(strings.TrimSpace(pref))
	if mode == "" || mode == "system" {
		return sel
	}

	target := mode
	if mode == "auto" {
		if powerKnown && !onAC {
			target = "power-saving"
		} else {
			target = "high-performance"
		}
	}
	if target != "high-performance" && target != "power-saving" {
		return sel
	}

	// Deduplicate by lowercase ICD path.
	seen := make(map[string]bool)
	unique := make([]GPUAdapter, 0, len(adapters))
	for _, a := range adapters {
		k := strings.ToLower(strings.TrimSpace(a.ICDPath))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		unique = append(unique, a)
	}
	if len(unique) < 2 {
		return sel
	}

	sort.Slice(unique, func(i, j int) bool {
		if unique[i].MemoryBytes != unique[j].MemoryBytes {
			return unique[i].MemoryBytes < unique[j].MemoryBytes
		}
		return unique[i].Name < unique[j].Name
	})

	chosen := unique[0]
	if target == "high-performance" {
		chosen = unique[len(unique)-1]
	}

	sel.Resolved = target
	sel.AdapterName = chosen.Name
	sel.ICDPath = chosen.ICDPath
	sel.Env = []string{"VK_DRIVER_FILES=" + chosen.ICDPath}
	return sel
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
