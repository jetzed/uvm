package main

import (
	"bytes"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSeparatePositionalAndFlags(t *testing.T) {
	valueFlags := map[string]bool{
		"-c":       true,
		"--config": true,
	}

	target, flags := separatePositionalAndFlags([]string{"-c", "custom.yaml", "--dry-run"}, valueFlags)
	if target != "" {
		t.Errorf("expected empty positional target with -c custom.yaml, got %q", target)
	}
	if !reflect.DeepEqual(flags, []string{"-c", "custom.yaml", "--dry-run"}) {
		t.Errorf("unexpected flags: %v", flags)
	}

	target, flags = separatePositionalAndFlags([]string{"arch", "-c", "alt.yaml", "-g"}, valueFlags)
	if target != "arch" {
		t.Errorf("expected target 'arch', got %q", target)
	}
	if !reflect.DeepEqual(flags, []string{"-c", "alt.yaml", "-g"}) {
		t.Errorf("unexpected flags: %v", flags)
	}

	target, flags = separatePositionalAndFlags([]string{"--config=inline.yaml", "win11"}, valueFlags)
	if target != "win11" || !reflect.DeepEqual(flags, []string{"--config=inline.yaml"}) {
		t.Errorf("unexpected result for --config=: target=%q flags=%v", target, flags)
	}
}

func TestResolveBinInstallDir(t *testing.T) {
	winDir := resolveBinInstallDir("windows")
	if filepath.Base(winDir) != "bin" {
		t.Errorf("expected windows bin dir ending with bin, got %s", winDir)
	}
	linuxDir := resolveBinInstallDir("linux")
	if filepath.Base(linuxDir) != "bin" {
		t.Errorf("expected linux bin dir ending with bin, got %s", linuxDir)
	}
}

func TestParseCreateArgs(t *testing.T) {
	opts, err := parseCreateArgs([]string{
		"--os", "windows",
		"win11-dev",
		"--ram", "8G",
		"--cores", "6",
		"--disk-size", "80G",
		"--disk-format", "raw",
		"--iso", "Win11.iso",
		"--virtio-iso", "virtio-win.iso",
		"--host", "darwin/arm64",
		"--headless",
		"--qmp-port", "44120",
		"-f",
		"-i",
	})
	if err != nil {
		t.Fatalf("parseCreateArgs failed: %v", err)
	}

	if opts.Name != "win11-dev" || opts.Profile != "windows" {
		t.Errorf("expected win11-dev/windows, got %s/%s", opts.Name, opts.Profile)
	}
	if opts.Memory != "8G" || opts.Cores != 6 || opts.DiskSize != "80G" || opts.DiskFormat != "raw" {
		t.Errorf("unexpected compute/disk options: %+v", opts)
	}
	if opts.ISO != "Win11.iso" || opts.VirtioISO != "virtio-win.iso" {
		t.Errorf("unexpected ISO options: %s / %s", opts.ISO, opts.VirtioISO)
	}
	if opts.HostOS != "darwin" || opts.HostArch != "arm64" {
		t.Errorf("expected darwin/arm64, got %s/%s", opts.HostOS, opts.HostArch)
	}
	if !opts.Headless || !opts.Force || !opts.Interactive || opts.QMPPort != 44120 {
		t.Errorf("expected headless/force/interactive/44120, got %+v", opts)
	}
}

func TestRunCreateWizard(t *testing.T) {
	var out bytes.Buffer
	opts := createCLIOptions{}
	input := strings.NewReader("win-lab\nwindows\n4\n8G\n80G\n\"C:\\ISO\\Win11.iso\"\nC:\\ISO\\virtio.iso\n")

	if err := runCreateWizard(&opts, input, &out); err != nil {
		t.Fatalf("runCreateWizard failed: %v", err)
	}

	if opts.Name != "win-lab" || opts.Profile != "windows" || opts.Cores != 4 || opts.Memory != "8G" || opts.DiskSize != "80G" {
		t.Errorf("unexpected wizard options: %+v", opts)
	}
	if opts.ISO != `C:\ISO\Win11.iso` || opts.VirtioISO != `C:\ISO\virtio.iso` {
		t.Errorf("unexpected ISO paths: %q / %q", opts.ISO, opts.VirtioISO)
	}

	// Verify accepting safe defaults via blank Enters
	out.Reset()
	defOpts := createCLIOptions{}
	defInput := strings.NewReader("\n\n\n\n\n\n")
	if err := runCreateWizard(&defOpts, defInput, &out); err != nil {
		t.Fatalf("default runCreateWizard failed: %v", err)
	}
	if defOpts.Name != "my-vm" || defOpts.Profile != "linux" || defOpts.Cores != 2 || defOpts.Memory != "4G" || defOpts.DiskSize != "40G" {
		t.Errorf("unexpected default wizard options: %+v", defOpts)
	}
}
