package supervisor

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/jetzed/uvm/pkg/config"
	"github.com/jetzed/uvm/pkg/runtime"
)

func TestEnsureRuntimeAssetsDryRunDoesNotWrite(t *testing.T) {
	vmDir := t.TempDir()
	shareDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(shareDir, "edk2-i386-vars.fd"), []byte("vars"), 0600); err != nil {
		t.Fatal(err)
	}

	profile := &config.ProfileConfig{
		Name:     "base",
		Arch:     "x86_64",
		Disks:    []config.DiskConfig{{Path: "disk.qcow2", Size: "40G", Format: "qcow2"}},
		Firmware: &config.FirmwareConfig{Vars: "edk2-i386-vars.fd"},
	}

	err := EnsureRuntimeAssets(profile, &runtime.Environment{ShareDir: shareDir}, vmDir, true)
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(vmDir, "disk.qcow2")); !os.IsNotExist(err) {
		t.Error("dry-run must not create disk.qcow2")
	}
	if _, err := os.Stat(filepath.Join(vmDir, config.ProfileDir("base"), "vars.fd")); !os.IsNotExist(err) {
		t.Error("dry-run must not copy UEFI NVRAM vars file")
	}
}

func TestEnsureRuntimeAssetsRejectsMissingExternalDisk(t *testing.T) {
	vmDir := t.TempDir()
	missingAbs := filepath.Join(t.TempDir(), "external-missing.qcow2")

	profile := &config.ProfileConfig{
		Name:  "base",
		Disks: []config.DiskConfig{{Path: missingAbs, Size: "40G", Format: "qcow2"}},
	}

	for _, dryRun := range []bool{false, true} {
		err := EnsureRuntimeAssets(profile, &runtime.Environment{}, vmDir, dryRun)
		if err == nil || !strings.Contains(err.Error(), "refusing to auto-create external path") {
			t.Errorf("dryRun=%v: expected external path refusal error, got %v", dryRun, err)
		}
	}
}

func TestEnsureRuntimeAssetsRequiresQemuImgForMissingDisk(t *testing.T) {
	vmDir := t.TempDir()
	profile := &config.ProfileConfig{
		Name:  "base",
		Disks: []config.DiskConfig{{Path: "disk.qcow2", Size: "40G", Format: "qcow2"}},
	}

	err := EnsureRuntimeAssets(profile, &runtime.Environment{}, vmDir, false)
	if err == nil || !strings.Contains(err.Error(), "qemu-img") {
		t.Errorf("expected qemu-img missing error, got %v", err)
	}
}

func TestEnsureRuntimeAssetsInitializesNVRAMWithoutTouchingExistingDisk(t *testing.T) {
	vmDir := t.TempDir()
	shareDir := t.TempDir()

	existingDisk := filepath.Join(vmDir, "disk.qcow2")
	if err := os.WriteFile(existingDisk, []byte("original-disk-data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shareDir, "edk2-arm-vars.fd"), []byte("arm-vars-template"), 0600); err != nil {
		t.Fatal(err)
	}

	profile := &config.ProfileConfig{
		Name:     "arm",
		Arch:     "aarch64",
		Disks:    []config.DiskConfig{{Path: "disk.qcow2", Size: "40G", Format: "qcow2"}},
		Firmware: &config.FirmwareConfig{Vars: "edk2-arm-vars.fd"},
	}

	if err := EnsureRuntimeAssets(profile, &runtime.Environment{ShareDir: shareDir}, vmDir, false); err != nil {
		t.Fatalf("EnsureRuntimeAssets failed: %v", err)
	}

	diskData, err := os.ReadFile(existingDisk)
	if err != nil || string(diskData) != "original-disk-data" {
		t.Errorf("existing disk should remain untouched, got %q (%v)", string(diskData), err)
	}

	varsPath := filepath.Join(vmDir, config.ProfileDir("arm"), "vars.fd")
	varsData, err := os.ReadFile(varsPath)
	if err != nil || string(varsData) != "arm-vars-template" {
		t.Errorf("expected NVRAM vars file copied to %s, got %q (%v)", varsPath, string(varsData), err)
	}
}

func TestEnsureRuntimeAssetsCreatesMissingRelativeDiskViaQemuImg(t *testing.T) {
	vmDir := t.TempDir()
	binDir := t.TempDir()

	var fakeImg string
	if goruntime.GOOS == "windows" {
		fakeImg = filepath.Join(binDir, "qemu-img.cmd")
		script := "@echo off\r\nif not \"%~1\"==\"create\" exit /b 2\r\nif not \"%~2\"==\"-f\" exit /b 3\r\nif not \"%~3\"==\"qcow2\" exit /b 4\r\nif not \"%~5\"==\"40G\" exit /b 5\r\necho created>\"%~4\"\r\n"
		if err := os.WriteFile(fakeImg, []byte(script), 0700); err != nil { //nolint:gosec // G306: fake test executable must be runnable
			t.Fatal(err)
		}
	} else {
		fakeImg = filepath.Join(binDir, "qemu-img")
		script := "#!/bin/sh\n[ \"$1\" = \"create\" ] && [ \"$2\" = \"-f\" ] && [ \"$3\" = \"qcow2\" ] && [ \"$5\" = \"40G\" ] && echo created > \"$4\"\n"
		if err := os.WriteFile(fakeImg, []byte(script), 0700); err != nil { //nolint:gosec // G306: fake test executable must be runnable
			t.Fatal(err)
		}
	}

	profile := &config.ProfileConfig{
		Name:  "base",
		Disks: []config.DiskConfig{{Path: filepath.Join("disks", "boot.qcow2"), Size: "40G", Format: "qcow2"}},
	}

	if err := EnsureRuntimeAssets(profile, &runtime.Environment{QemuImg: fakeImg}, vmDir, false); err != nil {
		t.Fatalf("EnsureRuntimeAssets failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(vmDir, "disks", "boot.qcow2")); err != nil {
		t.Errorf("expected provisioned disk at %s: %v", filepath.Join(vmDir, "disks", "boot.qcow2"), err)
	}
}
