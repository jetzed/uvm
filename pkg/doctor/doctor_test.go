package doctor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uvm/pkg/config"
)

func TestRunDiagnosticsHypervisors(t *testing.T) {
	basePaths := config.PathsConfig{
		Machines: filepath.Join(t.TempDir(), "machines"),
		Runtimes: filepath.Join(t.TempDir(), "runtimes"),
	}
	missingLookPath := func(string) (string, error) { return "", errors.New("not found") }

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
				lookPath:  missingLookPath,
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
				lookPath:  missingLookPath,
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
				lookPath:     missingLookPath,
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
				lookPath: missingLookPath,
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
				lookPath: missingLookPath,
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
				lookPath:      missingLookPath,
			},
			wantComp:   "Hypervisor (HVF)",
			wantStatus: "OK",
			wantSubstr: "supported",
		},
		{
			name: "unknown OS WARN",
			deps: doctorDeps{
				goos:     "freebsd",
				paths:    basePaths,
				lookPath: missingLookPath,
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

func TestRunDiagnosticsQEMUStoreAndPath(t *testing.T) {
	runtimesRoot := t.TempDir()
	rtBin := filepath.Join(runtimesRoot, "winq-emu-alpha10", "bin")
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
		lookPath:  func(string) (string, error) { return "", errors.New("unused") },
	})

	byComp := make(map[string]CheckResult, len(results))
	for _, r := range results {
		byComp[r.Component] = r
	}

	if emu := byComp["QEMU Emulator"]; emu.Status != "OK" || !strings.Contains(emu.Details, "winq-emu-alpha10") {
		t.Errorf("unexpected QEMU Emulator check: %+v", emu)
	}
	if img := byComp["Disk Tool (qemu-img)"]; img.Status != "OK" || !strings.Contains(img.Details, "qemu-img.exe") {
		t.Errorf("unexpected Disk Tool check: %+v", img)
	}

	// Verify PATH fallback on Linux when runtimes store is empty
	emptyRuntimes := t.TempDir()
	pathResults := runDiagnosticsWithDeps(doctorDeps{
		goos: "linux",
		paths: config.PathsConfig{
			Machines: filepath.Join(t.TempDir(), "machines"),
			Runtimes: emptyRuntimes,
		},
		checkKVM: func() error { return nil },
		lookPath: func(name string) (string, error) {
			if name == "qemu-system-x86_64" || name == "qemu-img" {
				return "/usr/bin/" + name, nil
			}
			return "", errors.New("not found")
		},
	})
	byComp = make(map[string]CheckResult, len(pathResults))
	for _, r := range pathResults {
		byComp[r.Component] = r
	}
	if emu := byComp["QEMU Emulator"]; emu.Status != "OK" || !strings.Contains(emu.Details, "/usr/bin/qemu-system-x86_64") {
		t.Errorf("expected system PATH QEMU fallback, got %+v", emu)
	}
	if img := byComp["Disk Tool (qemu-img)"]; img.Status != "OK" || img.Details != "/usr/bin/qemu-img" {
		t.Errorf("expected system PATH qemu-img fallback, got %+v", img)
	}
}
