package compiler

import (
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"strconv"
	"strings"
)

func escapeQEMUParam(val string) string {
	return strings.ReplaceAll(val, ",", ",,")
}

// Compile transforms a validated VMConfig into a verified slice of QEMU command-line arguments.
func Compile(cfg *config.VMConfig, runtimeShareDir string, qmpSocket string) ([]string, error) {
	var args []string

	// 1. Identity & Base Chipset (all driven by config with neutral defaults)
	nameFlag := escapeQEMUParam(cfg.Name)
	if cfg.ProcessName != "" {
		nameFlag = fmt.Sprintf("%s,process=%s", escapeQEMUParam(cfg.Name), escapeQEMUParam(cfg.ProcessName))
	}
	chipset := cfg.Machine.Chipset
	if chipset == "" {
		if cfg.Machine.Arch == "aarch64" {
			chipset = "virt"
		} else {
			chipset = "q35"
		}
	}

	cores := cfg.Hardware.CPU.Cores
	if cores <= 0 {
		cores = 1
	}
	sockets := cfg.Hardware.CPU.Sockets
	if sockets <= 0 {
		sockets = 1
	}
	threads := cfg.Hardware.CPU.Threads
	if threads <= 0 {
		threads = 1
	}
	totalVCPUs := cores * sockets * threads

	args = append(args,
		"-name", nameFlag,
		"-machine", chipset,
		"-smp", fmt.Sprintf("%d,sockets=%d,cores=%d,threads=%d", totalVCPUs, sockets, cores, threads),
		"-m", cfg.Hardware.Memory.Size,
	)

	bootMenu := true
	if cfg.Machine.BootMenu != nil {
		bootMenu = *cfg.Machine.BootMenu
	}
	if bootMenu {
		args = append(args, "-boot", "menu=on")
	}

	noReboot := true
	if cfg.Machine.NoReboot != nil {
		noReboot = *cfg.Machine.NoReboot
	}
	if noReboot {
		args = append(args, "-no-reboot")
	}

	disableSleep := strings.HasPrefix(chipset, "q35")
	if cfg.Machine.DisableSleep != nil {
		disableSleep = *cfg.Machine.DisableSleep
	}
	if disableSleep {
		args = append(args,
			"-global", "ICH9-LPC.disable_s3=1",
			"-global", "ICH9-LPC.disable_s4=1",
		)
	}

	// RTC Clock Base (neutral default: utc; override explicitly via machine.rtc_base)
	rtcBase := cfg.Machine.RTCBase
	if rtcBase == "" {
		rtcBase = "utc"
	}
	args = append(args, "-rtc", "base="+rtcBase)

	// QMP Control Socket (override takes precedence over config endpoint)
	qmpEndpoint := qmpSocket
	if qmpEndpoint == "" {
		if cfg.QMP.Socket != "" {
			qmpEndpoint = cfg.QMP.Socket
		} else if cfg.QMP.Port > 0 {
			host := cfg.QMP.Host
			if host == "" {
				host = "127.0.0.1"
			}
			qmpEndpoint = netHostPort(host, cfg.QMP.Port)
		}
	}
	if qmpEndpoint != "" {
		if _, err := strconv.Atoi(qmpEndpoint); err == nil {
			host := cfg.QMP.Host
			if host == "" {
				host = "127.0.0.1"
			}
			args = append(args, "-qmp", fmt.Sprintf("tcp:%s:%s,server,nowait", host, qmpEndpoint))
		} else if strings.HasPrefix(qmpEndpoint, "tcp:") || strings.HasPrefix(qmpEndpoint, "unix:") {
			args = append(args, "-qmp", fmt.Sprintf("%s,server,nowait", escapeQEMUParam(qmpEndpoint)))
		} else if strings.Contains(qmpEndpoint, ":") && !strings.ContainsAny(qmpEndpoint, `/\`) {
			args = append(args, "-qmp", fmt.Sprintf("tcp:%s,server,nowait", escapeQEMUParam(qmpEndpoint)))
		} else {
			args = append(args, "-qmp", fmt.Sprintf("unix:%s,server,nowait", escapeQEMUParam(qmpEndpoint)))
		}
	}

	// 2. Virtualization Accelerator & CPU
	accelArgs, err := compileAccel(cfg)
	if err != nil {
		return nil, err
	}
	args = append(args, accelArgs...)

	// 3. Storage & Drives
	storageArgs, err := compileStorage(cfg, runtimeShareDir)
	if err != nil {
		return nil, err
	}
	args = append(args, storageArgs...)

	// 4. Graphics & Display
	gfxArgs, err := compileDisplay(cfg)
	if err != nil {
		return nil, err
	}
	args = append(args, gfxArgs...)

	// 5. Audio
	audioArgs, err := compileAudio(cfg)
	if err != nil {
		return nil, err
	}
	args = append(args, audioArgs...)

	// 6. Network
	netArgs, err := compileNetwork(cfg)
	if err != nil {
		return nil, err
	}
	args = append(args, netArgs...)

	// 7. Peripherals & Input Devices
	periphArgs, err := compilePeripherals(cfg)
	if err != nil {
		return nil, err
	}
	args = append(args, periphArgs...)

	// 8. Custom Extra Arguments (uncapped extensibility)
	if len(cfg.ExtraArgs) > 0 {
		args = append(args, cfg.ExtraArgs...)
	}

	return args, nil
}

func netHostPort(host string, port int) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}
