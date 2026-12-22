package config

import (
	"strings"
	"testing"
)

func TestValidateGPUPreference(t *testing.T) {
	base := func(pref string) *VMConfig {
		cfg := &VMConfig{
			Version: SchemaVersion,
			Name:    "gpu-test",
			Runtime: RuntimeConfig{Flavor: "owner/repo", Version: "v1.0.0"},
			Hardware: HardwareConfig{
				CPU:    CPUConfig{Cores: 2, Sockets: 1, Threads: 1},
				Memory: MemoryConfig{Size: "4G"},
			},
			Acceleration: AccelConfig{Mode: "raw-native"},
			Graphics:     GraphicsConfig{Mode: "venus-3d", GPUPreference: pref},
			Network:      NetworkConfig{Mode: "nat"},
		}
		return cfg
	}

	for _, valid := range []string{"", "system", "auto", "high-performance", "power-saving"} {
		if err := ValidateVMConfig(base(valid)); err != nil {
			t.Errorf("expected gpu_preference %q to be valid, got %v", valid, err)
		}
	}

	if err := ValidateVMConfig(base("ultra")); err == nil || !strings.Contains(err.Error(), "gpu_preference") {
		t.Errorf("expected invalid gpu_preference error, got %v", err)
	}
}
