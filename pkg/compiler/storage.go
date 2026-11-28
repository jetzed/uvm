package compiler

import (
	"fmt"
	"path/filepath"
	"strings"
	"uvm/pkg/config"
)

func compileStorage(cfg *config.VMConfig, runtimeShareDir string) ([]string, error) {
	var args []string

	// Primary Drives
	for _, d := range cfg.Storage.Disks {
		iface := d.Interface
		if iface == "" {
			iface = "virtio"
		}
		var params []string
		params = append(params, fmt.Sprintf("file=%s", d.Path))
		params = append(params, fmt.Sprintf("if=%s", iface))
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
	}

	// Firmware configuration (UEFI pflash vs Legacy SeaBIOS)
	if cfg.Firmware.Type == "uefi" {
		codeFile := cfg.Firmware.Code
		if codeFile == "" && runtimeShareDir != "" {
			codeFile = filepath.Join(runtimeShareDir, "edk2-x86_64-code.fd")
		}
		if codeFile != "" && codeFile != "none" {
			args = append(args, "-drive", fmt.Sprintf("if=pflash,format=raw,unit=0,readonly=on,file=%s", codeFile))
		}
		if cfg.Firmware.Vars != "" && cfg.Firmware.Vars != "none" {
			args = append(args, "-drive", fmt.Sprintf("if=pflash,format=raw,unit=1,file=%s", cfg.Firmware.Vars))
		}
	}

	// Optional ISO images
	for _, iso := range cfg.Storage.ISOs {
		if iso != "" {
			args = append(args, "-cdrom", iso)
		}
	}

	return args, nil
}
