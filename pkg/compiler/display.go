package compiler

import (
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
)

func compileDisplay(cfg *config.VMConfig) ([]string, error) {
	displayBackend := cfg.Graphics.Display
	if displayBackend == "" {
		displayBackend = "sdl"
	}
	glEnabled := cfg.Graphics.Mode == "venus-3d" || cfg.Graphics.Mode == "virgl-3d"
	if cfg.Graphics.GL != nil {
		glEnabled = *cfg.Graphics.GL
	}

	formatDisplay := func() string {
		if displayBackend == "none" {
			return "none"
		}
		if glEnabled {
			return displayBackend + ",gl=on"
		}
		return displayBackend
	}

	switch cfg.Graphics.Mode {
	case "venus-3d":
		hostMem := cfg.Graphics.HostMemory
		if hostMem == "" {
			hostMem = "4G"
		}
		return []string{
			"-device", fmt.Sprintf("virtio-vga-gl,blob=on,hostmem=%s,venus=on", hostMem),
			"-display", formatDisplay(),
		}, nil

	case "virgl-3d":
		return []string{
			"-device", "virtio-vga-gl",
			"-display", formatDisplay(),
		}, nil

	case "virtio-2d":
		return []string{
			"-vga", "none",
			"-device", "virtio-gpu-pci,id=gpu0",
			"-display", formatDisplay(),
		}, nil

	case "vga":
		return []string{
			"-vga", "std",
			"-display", formatDisplay(),
		}, nil

	case "headless":
		return []string{
			"-display", "none",
		}, nil

	default:
		return nil, fmt.Errorf("unrecognized graphics mode: %s", cfg.Graphics.Mode)
	}
}
