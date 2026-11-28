package compiler

import (
	"fmt"
	"strconv"
	"strings"
	"uvm/pkg/config"
)

// Compile transforms a validated VMConfig into a verified slice of QEMU command-line arguments.
func Compile(cfg *config.VMConfig, runtimeShareDir string, qmpSocket string) ([]string, error) {
	var args []string

	// 1. Identity & Base Chipset
	nameFlag := fmt.Sprintf("%s,process=uvm-%s", cfg.Name, cfg.Name)
	args = append(args,
		"-name", nameFlag,
		"-machine", "q35",
		"-smp", fmt.Sprintf("%d,sockets=%d,cores=%d,threads=%d",
			cfg.Hardware.CPU.Cores, cfg.Hardware.CPU.Sockets, cfg.Hardware.CPU.Cores, cfg.Hardware.CPU.Threads),
		"-m", cfg.Hardware.Memory.Size,
		"-boot", "menu=on",
		"-no-reboot",
		"-global", "ICH9-LPC.disable_s3=1",
		"-global", "ICH9-LPC.disable_s4=1",
	)

	// RTC Clock Base
	if cfg.OS == "windows" {
		args = append(args, "-rtc", "base=localtime")
	} else {
		args = append(args, "-rtc", "base=utc")
	}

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
			args = append(args, "-qmp", fmt.Sprintf("%s,server,nowait", qmpEndpoint))
		} else if strings.Contains(qmpEndpoint, ":") && !strings.ContainsAny(qmpEndpoint, `/\`) {
			args = append(args, "-qmp", fmt.Sprintf("tcp:%s,server,nowait", qmpEndpoint))
		} else {
			args = append(args, "-qmp", fmt.Sprintf("unix:%s,server,nowait", qmpEndpoint))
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

	// 8. Custom Extra Arguments (Uncapped Extensibility)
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
