package doctor

import (
	"errors"
	"github.com/jetzed/uvm/pkg/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDiagnosticsHypervisors(t *testing.T) {
	basePaths := config.PathsConfig{
		Machines: filepath.Join(t.TempDir(), "machines"),
		Runtimes: filepath.Join(t.TempDir(), "runtimes"),
	}

	cases := []struct {
		name       string
		deps       doctorDeps
		wantComp   string
		wantStatus string
		wantSubstr string
	}{
		{
			name: "windows WHPX user-mode active",
			deps: doctorDeps{
				goos:      "windows",
				paths:     basePaths,
				probeWHPX: func() (bool, bool) { return true, true },
			},
			wantComp:   "Hypervisor (WHPX)",
			wantStatus: "OK",
			wantSubstr: "active",
		},
		{
			name: "windows WHPX inactive reports WARN",
			deps: doctorDeps{
				goos:      "windows",
				paths:     basePaths,
				probeWHPX: func() (bool, bool) { return false, true },
			},
			wantComp:   "Hypervisor (WHPX)",
			wantStatus: "WARN",
			wantSubstr: "inactive",
		},
		{
			name: "windows falls back to PowerShell feature query",
			deps: doctorDeps{
				goos:         "windows",
				paths:        basePaths,
				probeWHPX:    func() (bool, bool) { return false, false },
				queryWinFeat: func() (string, error) { return "Enabled", nil },
			},
			wantComp:   "Hypervisor (WHPX)",
			wantStatus: "OK",
			wantSubstr: "Enabled",
		},
		{
			name: "linux KVM OK",
			deps: doctorDeps{
				goos:     "linux",
				paths:    basePaths,
				checkKVM: func() error { return nil },
			},
			wantComp:   "Hypervisor (KVM)",
			wantStatus: "OK",
			wantSubstr: "/dev/kvm is accessible",
		},
		{
			name: "linux KVM missing FAIL",
			deps: doctorDeps{
				goos:     "linux",
				paths:    basePaths,
				checkKVM: func() error { return errors.New("permission denied") },
			},
			wantComp:   "Hypervisor (KVM)",
			wantStatus: "FAIL",
			wantSubstr: "not accessible",
		},
		{
			name: "darwin HVF OK",
			deps: doctorDeps{
				goos:          "darwin",
				paths:         basePaths,
				queryDarwinHV: func() (string, error) { return "1", nil },
			},
			wantComp:   "Hypervisor (HVF)",
			wantStatus: "OK",
			wantSubstr: "supported",
		},
		{
			name: "unknown OS WARN",
			deps: doctorDeps{
				goos:  "freebsd",
				paths: basePaths,
			},
			wantComp:   "Hypervisor",
			wantStatus: "WARN",
			wantSubstr: "freebsd",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			results := runDiagnosticsWithDeps(tc.deps)
			if len(results) < 1 {
				t.Fatal("expected diagnostic results")
			}
			got := results[0]
			if got.Component != tc.wantComp || got.Status != tc.wantStatus || !strings.Contains(got.Details, tc.wantSubstr) {
				t.Errorf("got %+v, want comp=%q status=%q substr=%q", got, tc.wantComp, tc.wantStatus, tc.wantSubstr)
			}
		})
	}
}

func TestRunDiagnosticsStrictRepoScopedStore(t *testing.T) {
	runtimesRoot := t.TempDir()

	// Legacy flat directory must NOT be detected.
	flatBin := filepath.Join(runtimesRoot, "winq-emu-alpha10", "bin")
	if err := os.MkdirAll(flatBin, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(flatBin, "qemu-system-x86_64.exe"), []byte("exe"), 0644); err != nil {
		t.Fatal(err)
	}

	emptyResults := runDiagnosticsWithDeps(doctorDeps{
		goos: "windows",
		paths: config.PathsConfig{
			Machines: filepath.Join(t.TempDir(), "machines"),
			Runtimes: runtimesRoot,
		},
		probeWHPX: func() (bool, bool) { return true, true },
	})
	for _, r := range emptyResults {
		if r.Component == "QEMU Emulator" && r.Status != "WARN" {
			t.Errorf("expected flat legacy folder to be ignored, got %+v", r)
		}
	}

	// Proper 4-level <owner>/<repo>/<version>/<asset-stem> layout IS detected.
	rtBin := filepath.Join(runtimesRoot, "omacom", "try-omarchy-windows", "v1.0.0", "winq-emu-alpha10-portable", "bin")
	if err := os.MkdirAll(rtBin, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtBin, "qemu-system-x86_64.exe"), []byte("exe"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtBin, "qemu-img.exe"), []byte("img"), 0644); err != nil {
		t.Fatal(err)
	}

	results := runDiagnosticsWithDeps(doctorDeps{
		goos: "windows",
		paths: config.PathsConfig{
			Machines: filepath.Join(t.TempDir(), "machines"),
			Runtimes: runtimesRoot,
		},
		probeWHPX: func() (bool, bool) { return true, true },
	})

	byComp := make(map[string]CheckResult, len(results))
	for _, r := range results {
		byComp[r.Component] = r
	}

	if emu := byComp["QEMU Emulator"]; emu.Status != "OK" || !strings.Contains(emu.Details, "omacom/try-omarchy-windows@v1.0.0 (winq-emu-alpha10-portable)") {
		t.Errorf("unexpected QEMU Emulator check: %+v", emu)
	}
	if img := byComp["Disk Tool (qemu-img)"]; img.Status != "OK" || !strings.Contains(img.Details, "qemu-img.exe") {
		t.Errorf("unexpected Disk Tool check: %+v", img)
	}
}
