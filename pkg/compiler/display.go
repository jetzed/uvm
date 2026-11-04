package compiler

import (
	"fmt"
	"uvm/pkg/config"
)

func compileDisplay(cfg *config.VMConfig) ([]string, error) {
	switch cfg.Graphics.Mode {
	case "venus-3d":
		hostMem := cfg.Graphics.HostMemory
		if hostMem == "" {
			hostMem = "4G"
		}
		return []string{
			"-device", fmt.Sprintf("virtio-vga-gl,blob=on,hostmem=%s,venus=on", hostMem),
			"-display", "sdl,gl=on",
		}, nil

	case "virgl-3d":
		return []string{
			"-device", "virtio-vga-gl",
			"-display", "sdl,gl=on",
		}, nil

	case "virtio-2d":
		return []string{
			"-vga", "none",
			"-device", "virtio-gpu-pci,id=gpu0",
			"-display", "sdl",
		}, nil

	case "vga":
		return []string{
			"-vga", "std",
			"-display", "sdl",
		}, nil

	case "headless":
		return []string{
			"-display", "none",
		}, nil

	default:
		return nil, fmt.Errorf("unrecognized graphics mode: %s", cfg.Graphics.Mode)
	}
}
