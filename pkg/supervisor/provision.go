package supervisor

import (
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"github.com/jetzed/uvm/pkg/runtime"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// EnsureRuntimeAssets safely initializes missing relative virtual disks and UEFI NVRAM
// variables before starting QEMU, while refusing to auto-create missing external paths
// or modify files during dry-run checks.
func EnsureRuntimeAssets(cfg *config.VMConfig, env *runtime.Environment, vmDir string, dryRun bool) error {
	for _, d := range cfg.Storage.Disks {
		if strings.TrimSpace(d.Path) == "" {
			continue
		}

		isAbs := filepath.IsAbs(d.Path)
		diskDest := d.Path
		if !isAbs {
			diskDest = filepath.Join(vmDir, d.Path)
		}

		if _, err := os.Stat(diskDest); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("failed to inspect disk '%s': %w", diskDest, err)
		}

		if isAbs {
			return fmt.Errorf("external disk image not found at '%s' (refusing to auto-create external path)", diskDest)
		}
		if strings.TrimSpace(d.Size) == "" {
			return fmt.Errorf("disk image '%s' not found in %s and no size is specified in vm.yaml", d.Path, vmDir)
		}

		format := d.Format
		if format == "" {
			format = config.DetectDiskFormat(d.Path)
		}

		if dryRun {
			fmt.Printf("[DRY-RUN] Note: disk '%s' (%s, %s) will be created on first start.\n", d.Path, d.Size, format)
			continue
		}

		if env == nil || env.QemuImg == "" {
			return fmt.Errorf("disk image '%s' does not exist and qemu-img executable was not found to create it", d.Path)
		}

		if err := os.MkdirAll(filepath.Dir(diskDest), 0750); err != nil {
			return fmt.Errorf("failed to create directory for disk '%s': %w", diskDest, err)
		}

		fmt.Printf("[Provisioning] Creating initial virtual disk: %s (%s, %s)...\n", d.Path, d.Size, format)
		out, err := exec.Command(env.QemuImg, "create", "-f", format, diskDest, d.Size).CombinedOutput()
		if err != nil {
			return fmt.Errorf("qemu-img failed to create '%s': %w (%s)", diskDest, err, strings.TrimSpace(string(out)))
		}
	}

	// Provision per-machine UEFI NVRAM variables file if missing locally
	if cfg.Firmware.Type == "uefi" && cfg.Firmware.Vars != "" && cfg.Firmware.Vars != "none" && !filepath.IsAbs(cfg.Firmware.Vars) {
		varsDest := filepath.Join(vmDir, cfg.Firmware.Vars)
		vmDirAbs, absDirErr := filepath.Abs(vmDir)
		varsDestAbs, absDestErr := filepath.Abs(varsDest)
		if absDirErr != nil || absDestErr != nil {
			return fmt.Errorf("invalid UEFI NVRAM path %q", cfg.Firmware.Vars)
		}
		if rel, relErr := filepath.Rel(vmDirAbs, varsDestAbs); relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("refusing to write UEFI NVRAM outside VM directory: %q", cfg.Firmware.Vars)
		}
		if _, err := os.Stat(varsDestAbs); os.IsNotExist(err) && env != nil && env.ShareDir != "" {
			if dryRun {
				fmt.Printf("[DRY-RUN] Note: UEFI NVRAM '%s' will be initialized from runtime assets on first start.\n", cfg.Firmware.Vars)
				return nil
			}
			candidates := []string{
				filepath.Join(env.ShareDir, filepath.Base(varsDestAbs)),
			}
			if cfg.Machine.Arch == "aarch64" {
				candidates = append(candidates,
					filepath.Join(env.ShareDir, "edk2-arm-vars.fd"),
					filepath.Join(env.ShareDir, "QEMU_VARS.fd"),
				)
			} else {
				candidates = append(candidates,
					filepath.Join(env.ShareDir, "edk2-i386-vars.fd"),
					filepath.Join(env.ShareDir, "edk2-x86_64-vars.fd"),
					filepath.Join(env.ShareDir, "OVMF_VARS.fd"),
				)
			}
			for _, src := range candidates {
				if data, err := os.ReadFile(src); err == nil {
					if writeErr := os.WriteFile(varsDestAbs, data, 0600); writeErr != nil { //nolint:gosec // G703: containment inside vmDir enforced above via filepath.Rel
						return fmt.Errorf("failed to initialize UEFI NVRAM at '%s': %w", varsDestAbs, writeErr)
					}
					fmt.Printf("[Provisioning] Initialized UEFI NVRAM: %s (from %s)\n", cfg.Firmware.Vars, filepath.Base(src))
					break
				}
			}
		}
	}

	// Validate configured ISO images before launching QEMU
	for _, iso := range cfg.Storage.ISOs {
		isoTrim := strings.TrimSpace(iso)
		if isoTrim == "" {
			continue
		}
		isoPath := isoTrim
		if !filepath.IsAbs(isoPath) {
			isoPath = filepath.Join(vmDir, isoPath)
		}
		fi, err := os.Stat(isoPath)
		if err != nil {
			if os.IsNotExist(err) {
				if dryRun {
					fmt.Printf("[DRY-RUN] Warning: installer ISO '%s' not found at %s.\n", isoTrim, isoPath)
					continue
				}
				return fmt.Errorf("installer ISO '%s' not found at '%s' (verify storage.isos in vm.yaml)", isoTrim, isoPath)
			}
			return fmt.Errorf("failed to inspect ISO '%s': %w", isoPath, err)
		}
		if fi.IsDir() {
			if dryRun {
				fmt.Printf("[DRY-RUN] Warning: ISO path '%s' is a directory, expected an image file.\n", isoPath)
				continue
			}
			return fmt.Errorf("ISO path '%s' is a directory, expected an image file", isoPath)
		}
	}

	return nil
}
