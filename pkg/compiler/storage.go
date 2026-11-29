package compiler

import (
	"fmt"
	"path/filepath"
	"strings"
	"uvm/pkg/config"
)

func escapeQEMUParam(val string) string {
	return strings.ReplaceAll(val, ",", ",,")
}

func compileStorage(cfg *config.VMConfig, runtimeShareDir string) ([]string, error) {
	var args []string

	// Primary Drives
	for idx, d := range cfg.Storage.Disks {
		iface := d.Interface
		if iface == "" {
			iface = "virtio"
		}
		var params []string
		params = append(params, fmt.Sprintf("file=%s", escapeQEMUParam(d.Path)))
		if iface == "nvme" {
			params = append(params, "if=none", fmt.Sprintf("id=disk%d", idx))
		} else {
			params = append(params, fmt.Sprintf("if=%s", iface))
		}
		params = append(params, fmt.Sprintf("format=%s", d.Format))

		if d.Cache != "" {
			params = append(params, fmt.Sprintf("cache=%s", d.Cache))
		}
		if d.AIO != "" {
			params = append(params, fmt.Sprintf("aio=%s", d.AIO))
		}
		discard := d.Discard
		if discard == "" {
			discard = "unmap"
		}
		if discard != "none" && discard != "ignore" {
			params = append(params, fmt.Sprintf("discard=%s", discard), fmt.Sprintf("detect-zeroes=%s", discard))
		}

		args = append(args, "-drive", strings.Join(params, ","))
		if iface == "nvme" {
			args = append(args, "-device", fmt.Sprintf("nvme,serial=uvm-disk%d,drive=disk%d", idx, idx))
		}
	}

	// Firmware configuration (UEFI pflash vs Legacy SeaBIOS)
	if cfg.Firmware.Type == "uefi" {
		codeFile := cfg.Firmware.Code
		if codeFile == "" && runtimeShareDir != "" {
			defaultCode := "edk2-x86_64-code.fd"
			if cfg.Machine.Arch == "aarch64" {
				defaultCode = "edk2-aarch64-code.fd"
			}
			codeFile = filepath.Join(runtimeShareDir, defaultCode)
		}
		if codeFile != "" && codeFile != "none" {
			args = append(args, "-drive", fmt.Sprintf("if=pflash,format=raw,unit=0,readonly=on,file=%s", escapeQEMUParam(codeFile)))
		}
		if cfg.Firmware.Vars != "" && cfg.Firmware.Vars != "none" {
			args = append(args, "-drive", fmt.Sprintf("if=pflash,format=raw,unit=1,file=%s", escapeQEMUParam(cfg.Firmware.Vars)))
		}
	}

	// Optional ISO images (multi-ISO safe via media=cdrom; USB optical on ARM64 virt)
	hasArmISO := false
	for idx, iso := range cfg.Storage.ISOs {
		if iso == "" {
			continue
		}
		if cfg.Machine.Arch == "aarch64" {
			if !hasArmISO {
				args = append(args, "-device", "qemu-xhci,id=uvmcdxhci")
				hasArmISO = true
			}
			args = append(args,
				"-drive", fmt.Sprintf("file=%s,if=none,id=cdrom%d,media=cdrom,readonly=on", escapeQEMUParam(iso), idx),
				"-device", fmt.Sprintf("usb-storage,bus=uvmcdxhci.0,drive=cdrom%d", idx),
			)
		} else {
			args = append(args, "-drive", fmt.Sprintf("file=%s,media=cdrom,readonly=on", escapeQEMUParam(iso)))
		}
	}

	return args, nil
}
