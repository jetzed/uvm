package supervisor

import (
	"reflect"
	"testing"
)

func TestParseRegDisplayValuesAndSelectGPU(t *testing.T) {
	vulkanOut := `
HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\0000
    VulkanDriverName    REG_SZ    C:\WINDOWS\System32\DriverStore\FileRepository\amd\amd-vulkan64.json

HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\0001
    VulkanDriverName    REG_MULTI_SZ    C:\WINDOWS\System32\DriverStore\FileRepository\nv\nv-vk64.json\0C:\ignored.json

End of search: 2 match(es) found.
`
	descOut := `
HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\0000
    DriverDesc    REG_SZ    AMD Radeon(TM) 890M Graphics

HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\0001
    DriverDesc    REG_SZ    NVIDIA GeForce RTX 4070 Laptop GPU
`
	memOut := `
HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\0000
    HardwareInformation.qwMemorySize    REG_QWORD    0x20000000

HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\0001
    HardwareInformation.qwMemorySize    REG_BINARY    0000C0FF01000000
`

	adapters := parseRegDisplayValues(vulkanOut, descOut, memOut)
	if len(adapters) != 2 {
		t.Fatalf("expected 2 adapters, got %+v", adapters)
	}

	onAC := selectGPUForPreference(adapters, "auto", true, true)
	if onAC.Resolved != "high-performance" || onAC.PowerSource != "ac" || onAC.AdapterName != "NVIDIA GeForce RTX 4070 Laptop GPU" {
		t.Fatalf("unexpected AC auto selection: %+v", onAC)
	}
	wantNV := []string{`VK_DRIVER_FILES=C:\WINDOWS\System32\DriverStore\FileRepository\nv\nv-vk64.json`}
	if !reflect.DeepEqual(onAC.Env, wantNV) {
		t.Errorf("got env %v, want %v", onAC.Env, wantNV)
	}

	onBat := selectGPUForPreference(adapters, "auto", false, true)
	if onBat.Resolved != "power-saving" || onBat.PowerSource != "battery" || onBat.AdapterName != "AMD Radeon(TM) 890M Graphics" {
		t.Fatalf("unexpected battery auto selection: %+v", onBat)
	}

	forcedLow := selectGPUForPreference(adapters, "power-saving", true, true)
	if forcedLow.Resolved != "power-saving" || len(forcedLow.Env) != 1 {
		t.Fatalf("unexpected forced power-saving: %+v", forcedLow)
	}

	forcedHigh := selectGPUForPreference(adapters, "high-performance", false, true)
	if forcedHigh.Resolved != "high-performance" || len(forcedHigh.Env) != 1 {
		t.Fatalf("unexpected forced high-performance: %+v", forcedHigh)
	}

	sys := selectGPUForPreference(adapters, "system", true, true)
	if sys.Resolved != "system" || len(sys.Env) != 0 {
		t.Fatalf("expected no-op for system preference, got %+v", sys)
	}

	// Single GPU hosts should not inject VK_DRIVER_FILES overrides.
	single := selectGPUForPreference(adapters[:1], "high-performance", true, true)
	if single.Resolved != "system" || len(single.Env) != 0 {
		t.Fatalf("expected no-op on single-GPU host, got %+v", single)
	}
}

func TestMergeEnvOverridesCaseHandling(t *testing.T) {
	base := []string{"PATH=/bin", "vk_driver_files=old.json", "HOME=/home/u"}
	gotWin := mergeEnv(base, []string{"VK_DRIVER_FILES=new.json"}, true)
	wantWin := []string{"PATH=/bin", "HOME=/home/u", "VK_DRIVER_FILES=new.json"}
	if !reflect.DeepEqual(gotWin, wantWin) {
		t.Errorf("windows mergeEnv got %v, want %v", gotWin, wantWin)
	}

	gotPOSIX := mergeEnv(base, []string{"VK_DRIVER_FILES=new.json"}, false)
	if len(gotPOSIX) != 4 {
		t.Errorf("POSIX mergeEnv should preserve distinct-case key, got %v", gotPOSIX)
	}
}
