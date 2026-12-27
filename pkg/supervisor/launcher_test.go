package supervisor

import (
	"reflect"
	"testing"
)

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
