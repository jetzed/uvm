package runtime

import (
	"github.com/jetzed/uvm/pkg/config"
	"net"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
)

func TestAllocateFreePortInRangeAndCollectUsed(t *testing.T) {
	occupiedLn, err := net.Listen("tcp", "127.0.0.1:44000")
	exclude := map[int]bool{44001: true}
	if err == nil {
		defer func() { _ = occupiedLn.Close() }()
	}

	port, err := AllocateFreePortInRange("127.0.0.1", 44000, 44005, exclude)
	if err != nil {
		t.Fatalf("AllocateFreePortInRange failed: %v", err)
	}
	if port < 44000 || port > 44005 {
		t.Errorf("allocated port %d out of range", port)
	}
	if port == 44001 {
		t.Errorf("allocated excluded port 44001")
	}
	if occupiedLn != nil && port == 44000 {
		t.Errorf("allocated currently bound port 44000")
	}

	machinesDir := t.TempDir()
	vmDir := filepath.Join(machinesDir, "box1")
	if err := os.MkdirAll(vmDir, 0750); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	vmYAML := "version: \"3\"\nname: box1\nprofiles:\n  - name: base\n    runtime:\n      flavor: owner/repo\n    args:\n      - \"-qmp tcp:127.0.0.1:44123,server,nowait\"\n"
	if err := os.WriteFile(filepath.Join(vmDir, "vm.yaml"), []byte(vmYAML), 0600); err != nil {
		t.Fatalf("write vm.yaml failed: %v", err)
	}

	used := CollectUsedQMPPorts(machinesDir)
	if !used[44123] {
		t.Errorf("expected port 44123 to be recorded in CollectUsedQMPPorts, got %v", used)
	}
}

func TestResolveQMPEndpoint(t *testing.T) {
	cfgTCP := &config.ProfileConfig{Args: []string{"-qmp tcp:127.0.0.1:44010,server,nowait"}}
	netType, addr, arg, err := ResolveQMPEndpoint(cfgTCP)
	if err != nil || netType != "tcp" || addr != "127.0.0.1:44010" || arg != "tcp:127.0.0.1:44010" {
		t.Errorf("unexpected TCP QMP endpoint resolution: (%s, %s, %s, %v)", netType, addr, arg, err)
	}

	cfgUnix := &config.ProfileConfig{Args: []string{"-qmp unix:/tmp/box.sock,server,nowait"}}
	netType, addr, arg, err = ResolveQMPEndpoint(cfgUnix)
	if err != nil || netType != "unix" || addr != "/tmp/box.sock" || arg != "unix:/tmp/box.sock" {
		t.Errorf("unexpected Unix QMP endpoint resolution: (%s, %s, %s, %v)", netType, addr, arg, err)
	}

	if _, _, _, err := ResolveQMPEndpoint(&config.ProfileConfig{}); err == nil {
		t.Errorf("expected error for empty QMP endpoint")
	}
}

func TestParseRepoFlavorAndResolveRuntimeDir(t *testing.T) {
	owner, repo, err := ParseRepoFlavor("https://github.com/cmspam/winq-emu.git")
	if err != nil || owner != "cmspam" || repo != "winq-emu" {
		t.Fatalf("unexpected ParseRepoFlavor result: (%q, %q, %v)", owner, repo, err)
	}

	base := t.TempDir()
	dir, err := ResolveRuntimeDir(base, "cmspam/winq-emu", "alpha10")
	want := filepath.Join(base, "cmspam", "winq-emu", "alpha10")
	if err != nil || dir != want {
		t.Fatalf("expected %q, got %q (err=%v)", want, dir, err)
	}

	if _, _, err := ParseRepoFlavor("winq-emu"); err == nil {
		t.Errorf("expected error for ambiguous flavor without owner/repo")
	}
	if _, err := ResolveRuntimeDir(base, "cmspam/winq-emu", "../../escape"); err == nil {
		t.Errorf("expected error for traversal version")
	}
}

func TestResolveEnvironmentStrictStoreAndOverride(t *testing.T) {
	runtimes := t.TempDir()
	suffix := ""
	if goruntime.GOOS == "windows" {
		suffix = ".exe"
	}

	// Flat legacy directory must be ignored.
	flatBin := filepath.Join(runtimes, "winq-emu-alpha10", "bin")
	if err := os.MkdirAll(flatBin, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(flatBin, "qemu-system-x86_64"+suffix), []byte("flat"), 0600); err != nil {
		t.Fatal(err)
	}

	// 3-level legacy directory (missing <asset-stem>) must be ignored.
	threeLevelBin := filepath.Join(runtimes, "cmspam", "winq-emu", "alpha10", "bin")
	if err := os.MkdirAll(threeLevelBin, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(threeLevelBin, "qemu-system-x86_64"+suffix), []byte("3lvl"), 0600); err != nil {
		t.Fatal(err)
	}

	rt := config.RuntimeConfig{Flavor: "cmspam/winq-emu", Version: "alpha10"}
	if _, err := resolveEnvironmentIn(rt, "x86_64", runtimes); err == nil {
		t.Fatal("expected flat and 3-level legacy folders to be ignored")
	}

	// Proper 4-level repo/version/asset-stem directory resolves cleanly.
	pkgBin := filepath.Join(runtimes, "cmspam", "winq-emu", "alpha10", "winq-emu-alpha10-portable", "bin")
	if err := os.MkdirAll(pkgBin, 0750); err != nil {
		t.Fatal(err)
	}
	qemuPath := filepath.Join(pkgBin, "qemu-system-x86_64"+suffix)
	if err := os.WriteFile(qemuPath, []byte("qemu"), 0600); err != nil {
		t.Fatal(err)
	}
	imgPath := filepath.Join(pkgBin, "qemu-img"+suffix)
	if err := os.WriteFile(imgPath, []byte("img"), 0600); err != nil {
		t.Fatal(err)
	}

	env, err := resolveEnvironmentIn(rt, "x86_64", runtimes)
	if err != nil {
		t.Fatalf("resolveEnvironmentIn failed: %v", err)
	}
	if env.QemuExe != qemuPath || env.QemuImg != imgPath {
		t.Errorf("unexpected resolved env: %+v", env)
	}

	// Second package under the same version triggers ambiguity unless runtime.asset is set.
	pkg2Bin := filepath.Join(runtimes, "cmspam", "winq-emu", "alpha10", "winq-emu-alt", "bin")
	if err := os.MkdirAll(pkg2Bin, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg2Bin, "qemu-system-x86_64"+suffix), []byte("alt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveEnvironmentIn(rt, "x86_64", runtimes); err == nil {
		t.Fatal("expected ambiguity error when multiple asset-stem dirs exist")
	}
	rt.Asset = "winq-emu-alt.zip"
	envAlt, err := resolveEnvironmentIn(rt, "x86_64", runtimes)
	if err != nil || envAlt.QemuExe != filepath.Join(pkg2Bin, "qemu-system-x86_64"+suffix) {
		t.Fatalf("expected runtime.asset to select winq-emu-alt, got (%+v, %v)", envAlt, err)
	}

	// Missing explicit executable must fail instead of falling through.
	rtBadOverride := config.RuntimeConfig{Executable: filepath.Join(t.TempDir(), "missing-qemu")}
	if _, err := resolveEnvironmentIn(rtBadOverride, "x86_64", runtimes); err == nil {
		t.Errorf("expected error for missing runtime.executable override")
	}
}

func TestResolveEnvironmentAcrossPrefersFirstBase(t *testing.T) {
	vmLocal := t.TempDir()
	shared := t.TempDir()
	suffix := ""
	if goruntime.GOOS == "windows" {
		suffix = ".exe"
	}

	for _, base := range []string{vmLocal, shared} {
		dir := filepath.Join(base, "owner", "repo", "v1.0.0", "pkg", "bin")
		if err := os.MkdirAll(dir, 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "qemu-system-x86_64"+suffix), []byte("qemu"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	rt := config.RuntimeConfig{Flavor: "owner/repo", Version: "v1.0.0"}
	env, matchedBase, err := ResolveEnvironmentAcross(rt, "x86_64", vmLocal, shared)
	if err != nil {
		t.Fatalf("ResolveEnvironmentAcross failed: %v", err)
	}
	if matchedBase != vmLocal || env == nil {
		t.Errorf("expected VM-local base %q to win, got %q", vmLocal, matchedBase)
	}
}
