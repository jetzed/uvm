package version

import (
	"strings"
	"testing"
)

func TestFullString(t *testing.T) {
	origCommit := GitCommit
	origDate := BuildDate
	defer func() {
		GitCommit = origCommit
		BuildDate = origDate
	}()

	GitCommit = "dev"
	BuildDate = "unknown"
	v := FullString()
	if v != "uvm version "+Version {
		t.Errorf("unexpected default version string: %s", v)
	}

	GitCommit = "abc1234"
	BuildDate = "2026-11-29T00:00:00Z"
	v = FullString()
	if !strings.Contains(v, "abc1234") || !strings.Contains(v, "2026-11-29") {
		t.Errorf("unexpected injected version string: %s", v)
	}
}
