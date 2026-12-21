package compiler

import (
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"strings"
)

func compilePeripherals(cfg *config.VMConfig) ([]string, error) {
	var args []string

	// 1. Pointer Device
	switch cfg.Peripherals.Pointer {
	case "tablet-pinch":
		args = append(args, "-device", "virtio-tablet-pci", "-device", "virtio-pinch-pci")
	case "tablet":
		args = append(args, "-usb", "-device", "usb-tablet")
	case "ps2", "none", "":
		// Motherboard default or disabled
	default:
		return nil, fmt.Errorf("unrecognized pointer mode: %s", cfg.Peripherals.Pointer)
	}

	// 2. Keyboard Device
	switch cfg.Peripherals.Keyboard {
	case "virtio":
		args = append(args, "-device", "virtio-keyboard-pci")
	case "usb":
		args = append(args, "-usb", "-device", "usb-kbd")
	case "ps2", "none", "":
		// Motherboard default or disabled
	default:
		return nil, fmt.Errorf("unrecognized keyboard mode: %s", cfg.Peripherals.Keyboard)
	}

	// 3. Dynamic Memory Ballooning
	if cfg.Hardware.Memory.Balloon {
		opt := "virtio-balloon-pci"
		if cfg.Hardware.Memory.FreePageReporting {
			opt += ",free-page-reporting=on"
		}
		args = append(args, "-device", opt)
	}

	// 4. Shared Folder (VirtIO-9p)
	if cfg.Peripherals.SharedFolder.HostPath != "" {
		tag := cfg.Peripherals.SharedFolder.Tag
		if tag == "" {
			tag = "usbshare"
		}
		secModel := cfg.Peripherals.SharedFolder.SecurityModel
		if secModel == "" {
			secModel = "mapped-xattr"
		}
		args = append(args,
			"-fsdev", fmt.Sprintf("local,id=fsdev0,path=%s,security_model=%s",
				escapeQEMUParam(cfg.Peripherals.SharedFolder.HostPath), escapeQEMUParam(secModel)),
			"-device", fmt.Sprintf("virtio-9p-pci,fsdev=fsdev0,mount_tag=%s", escapeQEMUParam(tag)),
		)
	}

	// 5. Hardware Random Number Generator
	if cfg.Peripherals.RNG {
		args = append(args, "-device", "virtio-rng-pci")
	}

	// 6. Serial Console Output (Only active when logging.enabled is true)
	if cfg.Logging.Enabled && cfg.Logging.SerialLog != "" && cfg.Logging.SerialLog != "none" {
		args = append(args, "-serial", fmt.Sprintf("file:%s", escapeQEMUParam(cfg.Logging.SerialLog)))
	}

	// 7. USB Webcam Host Passthrough
	if cfg.Peripherals.Webcam.Enabled {
		args = append(args, "-device", "qemu-xhci,id=xhci0")
		if cfg.Peripherals.Webcam.USBID != "" {
			parts := strings.Split(cfg.Peripherals.Webcam.USBID, ":")
			if len(parts) == 2 {
				args = append(args, "-device", fmt.Sprintf("usb-host,vendorid=0x%s,productid=0x%s", parts[0], parts[1]))
			} else {
				args = append(args, "-device", "usb-host")
			}
		} else {
			args = append(args, "-device", "usb-host")
		}
	}

	return args, nil
}
