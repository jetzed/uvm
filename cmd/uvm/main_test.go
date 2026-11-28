package main

import (
	"path/filepath"
	"reflect"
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
