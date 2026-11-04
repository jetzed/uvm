package compiler

import (
	"fmt"
	"path/filepath"
	"strings"
	"uvm/pkg/config"
)

func compileStorage(cfg *config.VMConfig, runtimeShareDir string) ([]string, error) {
	var args []string

	// Primary VirtIO Disks
	for _, d := range cfg.Storage.Disks {
		var params []string
		params = append(params, fmt.Sprintf("file=%s", d.Path))
		params = append(params, "if=virtio")
		params = append(params, fmt.Sprintf("format=%s", d.Format))

		if d.Cache != "" {
			params = append(params, fmt.Sprintf("cache=%s", d.Cache))
		}
		if d.AIO != "" {
			params = append(params, fmt.Sprintf("aio=%s", d.AIO))
		}
		params = append(params, "discard=unmap", "detect-zeroes=unmap")

		args = append(args, "-drive", strings.Join(params, ","))
	}

	// Firmware configuration (UEFI pflash vs Legacy SeaBIOS)
	if cfg.Firmware.Type == "uefi" {
		codeFile := cfg.Firmware.Code
		if codeFile == "" && runtimeShareDir != "" {
			codeFile = filepath.Join(runtimeShareDir, "edk2-x86_64-code.fd")
		}
		if codeFile != "" {
			args = append(args, "-drive", fmt.Sprintf("if=pflash,format=raw,unit=0,readonly=on,file=%s", codeFile))
		}
		if cfg.Firmware.Vars != "" {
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
