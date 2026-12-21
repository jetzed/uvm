package compiler

import (
	"github.com/jetzed/uvm/pkg/config"
	"path/filepath"
	"strings"
	"testing"
)

func boolPtr(b bool) *bool { return &b }

func TestCompileLinuxVenus3D(t *testing.T) {
	cfg := &config.VMConfig{
		Name: "arch-omarchy",
		OS:   "linux",
		Hardware: config.HardwareConfig{
			CPU: config.CPUConfig{
				Cores:   4,
				Sockets: 1,
				Threads: 1,
				Model:   "host",
			},
			Memory: config.MemoryConfig{
				Size:              "12G",
				Balloon:           true,
				FreePageReporting: true,
			},
		},
		Acceleration: config.AccelConfig{
			Mode:    "raw-native",
			Backend: "whpx",
		},
		Graphics: config.GraphicsConfig{
			Mode:       "venus-3d",
			HostMemory: "6G",
			Display:    "sdl",
			GL:         boolPtr(true),
		},
		Storage: config.StorageConfig{
			Disks: []config.DiskConfig{
				{
					Path:   "arch.raw",
					Format: "raw",
					Cache:  "writeback",
					AIO:    "threads",
				},
			},
		},
		Firmware: config.FirmwareConfig{
			Type: "uefi",
			Vars: "edk2-i386-vars.fd",
		},
		Network: config.NetworkConfig{
			Mode: "nat-portfwd",
			Ports: []config.PortConfig{
				{Host: 2223, Guest: 22, Protocol: "tcp"},
				{Host: 3390, Guest: 3389, Protocol: "tcp"},
			},
		},
		Peripherals: config.PeripheralsConfig{
			Audio:    "virtio",
			Pointer:  "tablet-pinch",
			Keyboard: "virtio",
			RNG:      true,
		},
		Logging: config.LoggingConfig{
			Enabled:   true,
			SerialLog: "serial0.log",
		},
	}

	shareDir := filepath.Join("runtimes", "share")
	args, err := Compile(cfg, shareDir, "4444")
	if err != nil {
		t.Fatalf("Compile returned error: %v", err)
	}

	cmdStr := strings.Join(args, " ")

	// Parity assertions
	assertions := []string{
		"-name arch-omarchy",
		"-machine q35",
		"-m 12G",
		"-rtc base=utc",
		"-accel whpx -cpu host",
		"-device virtio-vga-gl,blob=on,hostmem=6G,venus=on -display sdl,gl=on",
		"-drive file=arch.raw,if=virtio,format=raw,cache=writeback,aio=threads,discard=unmap,detect-zeroes=unmap",
		"-drive if=pflash,format=raw,unit=0,readonly=on,file=" + filepath.Join(shareDir, "edk2-x86_64-code.fd"),
		"-drive if=pflash,format=raw,unit=1,file=edk2-i386-vars.fd",
		"-netdev user,id=net0,hostfwd=tcp::2223-:22,hostfwd=tcp::3390-:3389 -device virtio-net-pci,netdev=net0",
		"-device virtio-sound-pci,audiodev=snd0",
		"-device virtio-tablet-pci -device virtio-pinch-pci",
		"-device virtio-keyboard-pci",
		"-device virtio-balloon-pci,free-page-reporting=on",
		"-serial file:serial0.log",
		"-qmp tcp:127.0.0.1:4444,server,nowait",
	}

	for _, a := range assertions {
		if !strings.Contains(cmdStr, a) {
			t.Errorf("expected command to contain [%s], but not found in:\n%s", a, cmdStr)
		}
	}
}

func TestCompileWindowsSafeHyperV(t *testing.T) {
	cfg := &config.VMConfig{
		Name: "win11-box",
		OS:   "windows",
		Machine: config.MachineConfig{
			RTCBase: "localtime",
		},
		Hardware: config.HardwareConfig{
			CPU: config.CPUConfig{
				Cores:   4,
				Sockets: 1,
				Threads: 1,
				Model:   "host",
			},
			Memory: config.MemoryConfig{
				Size: "8G",
			},
		},
		Acceleration: config.AccelConfig{
			Mode:    "hyperv-safe",
			Backend: "whpx",
		},
		Graphics: config.GraphicsConfig{
			Mode:    "virtio-2d",
			Display: "sdl",
		},
		Storage: config.StorageConfig{
			Disks: []config.DiskConfig{
				{
					Path:   "win.vhdx",
					Format: "vhdx",
					Cache:  "writeback",
				},
			},
		},
		Peripherals: config.PeripheralsConfig{
			Audio:   "intel-hda",
			Pointer: "tablet",
		},
	}

	args, err := Compile(cfg, "", "")
	if err != nil {
		t.Fatalf("Compile returned error: %v", err)
	}

	cmdStr := strings.Join(args, " ")

	assertions := []string{
		"-rtc base=localtime",
		"-accel whpx,kernel-irqchip=off -cpu host,hv_relaxed,hv_spinlocks=0x1fff,hv_vapic,hv_time",
		"-vga none -device virtio-gpu-pci,id=gpu0 -display sdl",
		"-drive file=win.vhdx,if=virtio,format=vhdx,cache=writeback,discard=unmap,detect-zeroes=unmap",
		"-device intel-hda -device hda-output,audiodev=snd0",
		"-usb -device usb-tablet",
	}

	for _, a := range assertions {
		if !strings.Contains(cmdStr, a) {
			t.Errorf("expected command to contain [%s], but not found in:\n%s", a, cmdStr)
		}
	}
}

func TestCompileDefaultNoLogging(t *testing.T) {
	cfg := &config.VMConfig{
		Name: "headless-box",
		OS:   "linux",
		Hardware: config.HardwareConfig{
			CPU:    config.CPUConfig{Cores: 2, Model: "qemu64"},
			Memory: config.MemoryConfig{Size: "4G"},
		},
		Acceleration: config.AccelConfig{Mode: "tcg"},
		Graphics:     config.GraphicsConfig{Mode: "headless", Display: "none"},
		// Logging is left empty/disabled by default
	}

	args, err := Compile(cfg, "", "")
	if err != nil {
		t.Fatalf("Compile returned error: %v", err)
	}

	cmdStr := strings.Join(args, " ")
	if strings.Contains(cmdStr, "-serial") {
		t.Errorf("expected no -serial flag when logging is disabled, but got:\n%s", cmdStr)
	}
}

func TestCompileSMPTopologyAndConfigControls(t *testing.T) {
	cfg := &config.VMConfig{
		Name:        "multi-sock",
		ProcessName: "uvm-custom",
		OS:          "linux",
		Machine: config.MachineConfig{
			Chipset:      "pc",
			BootMenu:     boolPtr(false),
			NoReboot:     boolPtr(false),
			DisableSleep: boolPtr(false),
			RTCBase:      "localtime",
		},
		Hardware: config.HardwareConfig{
			CPU:    config.CPUConfig{Sockets: 2, Cores: 4, Threads: 2, Model: "host"},
			Memory: config.MemoryConfig{Size: "16G"},
		},
		Acceleration: config.AccelConfig{Mode: "raw-native", Backend: "kvm"},
		Graphics:     config.GraphicsConfig{Mode: "virgl-3d", Display: "gtk", GL: boolPtr(false)},
		QMP:          config.QMPConfig{Host: "127.0.0.1", Port: 44123},
	}

	args, err := Compile(cfg, "", "")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	cmdStr := strings.Join(args, " ")

	for _, want := range []string{
		"-name multi-sock,process=uvm-custom",
		"-machine pc",
		"-smp 16,sockets=2,cores=4,threads=2",
		"-rtc base=localtime",
		"-accel kvm -cpu host",
		"-display gtk",
		"-qmp tcp:127.0.0.1:44123,server,nowait",
	} {
		if !strings.Contains(cmdStr, want) {
			t.Errorf("expected [%s] in compiled command:\n%s", want, cmdStr)
		}
	}
	for _, unwanted := range []string{"-boot menu=on", "-no-reboot", "disable_s3", "gl=on"} {
		if strings.Contains(cmdStr, unwanted) {
			t.Errorf("did not expect [%s] when disabled by config:\n%s", unwanted, cmdStr)
		}
	}
}

func TestCompileAccelAutoByHostOS(t *testing.T) {
	cfg := &config.VMConfig{
		Name:         "auto-box",
		Hardware:     config.HardwareConfig{CPU: config.CPUConfig{Cores: 2, Model: "host"}, Memory: config.MemoryConfig{Size: "4G"}},
		Acceleration: config.AccelConfig{Mode: "raw-native", Backend: "auto"},
	}

	cases := map[string]string{
		"windows": "whpx",
		"linux":   "kvm",
		"darwin":  "hvf",
	}
	for hostOS, wantBackend := range cases {
		args, err := compileAccelForOS(cfg, hostOS)
		if err != nil {
			t.Fatalf("compileAccelForOS(%s) failed: %v", hostOS, err)
		}
		if len(args) < 2 || args[1] != wantBackend {
			t.Errorf("for OS %s expected backend %s, got %v", hostOS, wantBackend, args)
		}
	}
}

func TestCompileNVMeAndMultiISO(t *testing.T) {
	cfg := &config.VMConfig{
		Name: "win-nvme",
		OS:   "windows",
		Machine: config.MachineConfig{
			Arch:    "x86_64",
			Chipset: "q35",
		},
		Hardware: config.HardwareConfig{
			CPU:    config.CPUConfig{Cores: 4, Model: "host"},
			Memory: config.MemoryConfig{Size: "8G"},
		},
		Acceleration: config.AccelConfig{
			Mode:    "hyperv-safe",
			Backend: "whpx",
		},
		Storage: config.StorageConfig{
			Disks: []config.DiskConfig{
				{
					Path:      "disk.qcow2",
					Format:    "qcow2",
					Interface: "nvme",
					Cache:     "writeback",
					AIO:       "threads",
					Discard:   "unmap",
				},
			},
			ISOs: []string{"Win11,Pro.iso", "virtio-win.iso"},
		},
		Firmware: config.FirmwareConfig{Type: "uefi", Vars: "edk2-i386-vars.fd"},
		Graphics: config.GraphicsConfig{Mode: "vga", Display: "sdl"},
		Network:  config.NetworkConfig{Mode: "nat", Model: "e1000e"},
	}

	args, err := Compile(cfg, "/opt/qemu/share", "tcp:127.0.0.1:44005")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	cmdStr := strings.Join(args, " ")

	for _, want := range []string{
		"-drive file=disk.qcow2,if=none,id=disk0,format=qcow2,cache=writeback,aio=threads,discard=unmap,detect-zeroes=unmap",
		"-device nvme,serial=uvm-disk0,drive=disk0",
		"-drive file=Win11,,Pro.iso,media=cdrom,readonly=on",
		"-drive file=virtio-win.iso,media=cdrom,readonly=on",
	} {
		if !strings.Contains(cmdStr, want) {
			t.Errorf("expected [%s] in compiled command:\n%s", want, cmdStr)
		}
	}
}

func TestCompileARM64FirmwareAndUSBOptical(t *testing.T) {
	cfg := &config.VMConfig{
		Name: "arm-box",
		OS:   "linux",
		Machine: config.MachineConfig{
			Arch:    "aarch64",
			Chipset: "virt",
		},
		Hardware: config.HardwareConfig{
			CPU:    config.CPUConfig{Cores: 4, Model: "host"},
			Memory: config.MemoryConfig{Size: "4G"},
		},
		Acceleration: config.AccelConfig{
			Mode:    "raw-native",
			Backend: "hvf",
		},
		Storage: config.StorageConfig{
			Disks: []config.DiskConfig{{Path: "disk.qcow2", Format: "qcow2", Interface: "virtio"}},
			ISOs:  []string{"ubuntu-24.04-arm64.iso", "extra.iso"},
		},
		Firmware: config.FirmwareConfig{Type: "uefi", Vars: "edk2-arm-vars.fd"},
		Graphics: config.GraphicsConfig{Mode: "virtio-2d", Display: "cocoa"},
		Network:  config.NetworkConfig{Mode: "nat", Model: "virtio-net-pci"},
	}

	args, err := Compile(cfg, "/opt/homebrew/share/qemu", "tcp:127.0.0.1:44006")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	cmdStr := strings.Join(args, " ")

	for _, want := range []string{
		"edk2-aarch64-code.fd",
		"-drive if=pflash,format=raw,unit=1,file=edk2-arm-vars.fd",
		"-device qemu-xhci,id=uvmcdxhci",
		"-drive file=ubuntu-24.04-arm64.iso,if=none,id=cdrom0,media=cdrom,readonly=on",
		"-device usb-storage,bus=uvmcdxhci.0,drive=cdrom0",
		"-drive file=extra.iso,if=none,id=cdrom1,media=cdrom,readonly=on",
		"-device usb-storage,bus=uvmcdxhci.0,drive=cdrom1",
	} {
		if !strings.Contains(cmdStr, want) {
			t.Errorf("expected [%s] in compiled ARM64 command:\n%s", want, cmdStr)
		}
	}
	if count := strings.Count(cmdStr, "-device qemu-xhci,id=uvmcdxhci"); count != 1 {
		t.Errorf("expected exactly 1 qemu-xhci controller, found %d", count)
	}
}

func TestCompileNeutralRTCAndCommaEscaping(t *testing.T) {
	cfg := &config.VMConfig{
		Name:        "box,one",
		ProcessName: "proc,one",
		OS:          "windows", // Must NOT implicitly flip rtc_base to localtime
		Hardware: config.HardwareConfig{
			CPU:    config.CPUConfig{Cores: 2, Model: "host"},
			Memory: config.MemoryConfig{Size: "4G"},
		},
		Acceleration: config.AccelConfig{Mode: "tcg"},
		Graphics:     config.GraphicsConfig{Mode: "vga", Display: "none"},
		Peripherals: config.PeripheralsConfig{
			SharedFolder: config.SharedFolderConfig{
				HostPath: "/tmp/a,b",
				Tag:      "tag,1",
			},
		},
	}

	args, err := Compile(cfg, "", "")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	cmdStr := strings.Join(args, " ")
	for _, want := range []string{
		"-name box,,one,process=proc,,one",
		"-rtc base=utc",
		"path=/tmp/a,,b",
		"mount_tag=tag,,1",
	} {
		if !strings.Contains(cmdStr, want) {
			t.Errorf("expected [%s] in compiled command:\n%s", want, cmdStr)
		}
	}
}
