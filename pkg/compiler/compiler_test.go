package compiler

import (
	"reflect"
	"testing"

	"github.com/jetzed/uvm/pkg/config"
)

func TestCompileNilProfile(t *testing.T) {
	if _, err := Compile(nil); err == nil {
		t.Fatal("expected error for nil profile")
	}
}

func TestCompileExpandsArgsAndSkipsEmpty(t *testing.T) {
	profile := &config.ProfileConfig{
		Name: "base",
		Args: []string{
			"-name arch-box",
			"",
			"   ",
			"-smp 8,sockets=1,cores=8,threads=1",
			"-m 16G",
			"-display sdl,gl=on",
			`-drive "file=my disk.qcow2,if=virtio"`,
		},
	}

	got, err := Compile(profile)
	if err != nil {
		t.Fatalf("Compile returned error: %v", err)
	}

	want := []string{
		"-name", "arch-box",
		"-smp", "8,sockets=1,cores=8,threads=1",
		"-m", "16G",
		"-display", "sdl,gl=on",
		"-drive", "file=my disk.qcow2,if=virtio",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Compile() mismatch:\ngot:  %#v\nwant: %#v", got, want)
	}
}
