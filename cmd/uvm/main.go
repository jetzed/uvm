package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"uvm/pkg/compiler"
	"uvm/pkg/config"
	"uvm/pkg/doctor"
	"uvm/pkg/runtime"
	"uvm/pkg/supervisor"
	"uvm/pkg/template"
	"uvm/pkg/version"
)

func main() {
	if len(os.Args) < 2 {
		printHelp()
		os.Exit(0)
	}

	cmd := os.Args[1]

	switch cmd {
	case "version", "--version", "-v":
		fmt.Println(version.FullString())
		return

	case "help", "--help", "-h":
		printHelp()

	case "start":
		handleStart(os.Args[2:])

	case "stop":
		handleStop(os.Args[2:])

	case "status":
		handleStatus(os.Args[2:])

	case "logs":
		handleLogs(os.Args[2:])

	case "init", "create":
		handleInit(os.Args[2:])

	case "list":
		handleList()

	case "doctor":
		handleDoctor()

	case "setup":
		handleSetup()

	default:
		fmt.Printf("Unknown command '%s'. Run 'uvm help' for usage.\n", cmd)
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Printf(`UVM — Unified Virtual Machine Manager (v%s)

USAGE:
  uvm <command> [options]

COMMANDS:
  start [name]        Boot a virtual machine (target directory or machine name)
  stop <name>         Gracefully shutdown a running VM via QMP ACPI signal
  status [name]       Inspect live runtime status over QMP
  logs <name>         Display guest serial console output
  init, create <name> Initialize a new VM directory with template vm.yaml
  list                List registered machines in standard storage
  doctor              Validate host hypervisor and runtime availability
  setup               Self-install UVM binary to user bin and register PATH
  version             Print version information

FLAGS (for 'start'):
  -g, --gui           Launch detached windowless GUI mode (w.exe)
  -d, --debug         Enable verbose hardware logging
      --dry-run       Compile and print QEMU command arguments without launching
  -c, --config        Explicit path to vm.yaml
`, version.Version)
}

func resolveVMDir(target string) (string, string, error) {
	if target == "" || target == "." {
		cwd, err := os.Getwd()
		if err != nil {
			return "", "", err
		}
		cfgPath, err := config.FindVMConfig(cwd)
		if err != nil {
			return "", "", err
		}
		return cwd, cfgPath, nil
	}

	// Check if target is a path
	if fi, err := os.Stat(target); err == nil && fi.IsDir() {
		cfgPath, err := config.FindVMConfig(target)
		if err != nil {
			return "", "", err
		}
		absDir, _ := filepath.Abs(target)
		return absDir, cfgPath, nil
	}

	// Check standard machines store: %LOCALAPPDATA%\uvm\machines\<target>
	paths := config.GetStandardPaths()
	machineDir := filepath.Join(paths.Machines, target)
	if fi, err := os.Stat(machineDir); err == nil && fi.IsDir() {
		cfgPath, err := config.FindVMConfig(machineDir)
		if err != nil {
			return "", "", err
		}
		return machineDir, cfgPath, nil
	}

	return "", "", fmt.Errorf("machine or directory '%s' not found", target)
}

// separatePositionalAndFlags extracts the first non-flag positional argument as target
// while keeping value-bearing flags (e.g. -c file.yaml) paired with their values.
func separatePositionalAndFlags(args []string, valueFlags map[string]bool) (string, []string) {
	var target string
	var flagArgs []string

	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flagArgs = append(flagArgs, a)
			if valueFlags[a] && !strings.Contains(a, "=") && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		} else if target == "" {
			target = a
		} else {
			flagArgs = append(flagArgs, a)
		}
	}
	return target, flagArgs
}

func handleStart(args []string) {
	fs := flag.NewFlagSet("start", flag.ExitOnError)
	gui := fs.Bool("gui", false, "Launch in windowless GUI mode")
	fs.BoolVar(gui, "g", false, "Launch in windowless GUI mode (shorthand)")
	debug := fs.Bool("debug", false, "Enable verbose hardware logging")
	fs.BoolVar(debug, "d", false, "Enable verbose hardware logging (shorthand)")
	dryRun := fs.Bool("dry-run", false, "Print command without executing")
	configPath := fs.String("config", "", "Custom path to vm.yaml")
	fs.StringVar(configPath, "c", "", "Custom path to vm.yaml (shorthand)")

	target, flagArgs := separatePositionalAndFlags(args, map[string]bool{
		"-c":       true,
		"--config": true,
	})
	_ = fs.Parse(flagArgs)

	var vmDir, cfgFile string
	var err error

	if *configPath != "" {
		cfgFile = *configPath
		vmDir = filepath.Dir(cfgFile)
	} else {
		vmDir, cfgFile, err = resolveVMDir(target)
		if err != nil {
			fmt.Printf("[ERROR] %v\n", err)
			os.Exit(1)
		}
	}

	cfg, err := config.LoadVMConfig(cfgFile)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	env, err := runtime.ResolveEnvironment(cfg)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	_, qmpAddr, qmpArg, qmpErr := runtime.ResolveQMPEndpoint(cfg)
	if qmpErr != nil {
		used := runtime.CollectUsedQMPPorts(config.GetStandardPaths().Machines)
		qmpPort, allocErr := runtime.AllocateFreePortInRange(cfg.QMP.Host, runtime.DefaultQMPPortStart, runtime.DefaultQMPPortEnd, used)
		if allocErr != nil {
			qmpPort, _ = runtime.FindFreePort()
		}
		host := cfg.QMP.Host
		if host == "" {
			host = runtime.DefaultQMPHost
		}
		qmpAddr = net.JoinHostPort(host, strconv.Itoa(qmpPort))
		qmpArg = "tcp:" + qmpAddr
	}

	qemuArgs, err := compiler.Compile(cfg, env.ShareDir, qmpArg)
	if err != nil {
		fmt.Printf("[ERROR] Compilation failed: %v\n", err)
		os.Exit(1)
	}

	targetExe := env.QemuExe
	if *gui && env.QemuExeW != "" {
		targetExe = env.QemuExeW
	}

	if *dryRun {
		fmt.Println("[DRY-RUN] Compiled QEMU Command:")
		fmt.Printf("%s %s\n", targetExe, strings.Join(qemuArgs, " "))
		return
	}

	if !*gui {
		supervisor.PrintHardwareBanner(cfg, targetExe, qmpAddr)
		fmt.Printf("Starting %s VM with %s...\n", cfg.Name, filepath.Base(targetExe))
	}

	var logTarget string
	if cfg.Logging.Enabled && cfg.Logging.QemuLog != "" && cfg.Logging.QemuLog != "none" {
		logTarget = cfg.Logging.QemuLog
	} else if *debug {
		logTarget = "qemu.log"
	}

	launchOpts := supervisor.LaunchOptions{
		VMName:     cfg.Name,
		Executable: targetExe,
		Args:       qemuArgs,
		WorkDir:    vmDir,
		LogFile:    logTarget,
		GuiMode:    *gui,
		DebugMode:  *debug,
	}

	if err := supervisor.Launch(launchOpts); err != nil {
		fmt.Printf("\n[ERROR] %v\n", err)
		os.Exit(1)
	}
}

func handleStop(args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: uvm stop <machine-name>")
		os.Exit(1)
	}
	target := args[0]
	_, cfgFile, err := resolveVMDir(target)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.LoadVMConfig(cfgFile)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	qmpNet, qmpAddr, _, err := runtime.ResolveQMPEndpoint(cfg)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Sending ACPI powerdown signal to '%s' via QMP (%s)...\n", cfg.Name, qmpAddr)
	client := supervisor.NewQMPClientWithNetwork(qmpNet, qmpAddr)
	if err := client.Powerdown(); err != nil {
		fmt.Printf("[INFO] %v\n", err)
	} else {
		fmt.Printf("ACPI shutdown initiated cleanly for '%s'.\n", cfg.Name)
	}
}

func handleStatus(args []string) {
	target := ""
	if len(args) > 0 {
		target = args[0]
	}
	vmDir, cfgFile, err := resolveVMDir(target)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.LoadVMConfig(cfgFile)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Checking status for '%s' in: %s\n", cfg.Name, vmDir)
	qmpNet, qmpAddr, _, err := runtime.ResolveQMPEndpoint(cfg)
	if err != nil {
		fmt.Printf("Status: UNKNOWN (%v)\n", err)
		return
	}

	client := supervisor.NewQMPClientWithNetwork(qmpNet, qmpAddr)
	st, err := client.QueryStatus()
	if err != nil {
		fmt.Printf("Status: OFFLINE [QMP: %s] (%v)\n", qmpAddr, err)
		return
	}
	fmt.Printf("Status: ONLINE [QMP: %s] | State: %s | Running: %v\n", qmpAddr, st.Status, st.Running)
}

func handleLogs(args []string) {
	var showSerial bool
	var target string

	for _, a := range args {
		if a == "--serial" || a == "-s" {
			showSerial = true
		} else if !strings.HasPrefix(a, "-") && target == "" {
			target = a
		}
	}

	if target == "" {
		fmt.Println("Usage: uvm logs <machine-name> [--serial | -s]")
		fmt.Println("  Displays the QEMU hypervisor log (qemu.log) by default.")
		fmt.Println("  Use --serial (-s) to view the guest OS serial console stream (serial0.log).")
		os.Exit(1)
	}

	vmDir, cfgFile, err := resolveVMDir(target)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	cfg, _ := config.LoadVMConfig(cfgFile)

	resolveLogPath := func(configured, fallback string) string {
		name := configured
		if name == "" || name == "none" {
			name = fallback
		}
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(vmDir, name)
	}

	if showSerial {
		cfgSerial := ""
		if cfg != nil {
			cfgSerial = cfg.Logging.SerialLog
		}
		serialFile := resolveLogPath(cfgSerial, "serial0.log")
		data, err := os.ReadFile(serialFile)
		if err != nil {
			// Fallback check for legacy serial.log
			legacyFile := filepath.Join(vmDir, "serial.log")
			data, err = os.ReadFile(legacyFile)
			if err != nil {
				fmt.Printf("No guest serial console log found at %s\n", serialFile)
				fmt.Println("[Note] Serial logging is opt-in. To enable it, set in your vm.yaml:")
				fmt.Println("  logging:")
				fmt.Println("    enabled: true")
				return
			}
			serialFile = legacyFile
		}
		fmt.Printf("=== Guest Serial Console Log (%s) ===\n\n", filepath.Base(serialFile))
		fmt.Println(string(data))
		return
	}

	cfgQemu := ""
	if cfg != nil {
		cfgQemu = cfg.Logging.QemuLog
	}
	logFile := resolveLogPath(cfgQemu, "qemu.log")
	data, err := os.ReadFile(logFile)
	if err != nil {
		// Fallback check for legacy vm.log
		legacyFile := filepath.Join(vmDir, "vm.log")
		data, err = os.ReadFile(legacyFile)
		if err != nil {
			fmt.Printf("No hypervisor log found at %s\n", logFile)
			fmt.Println("[Note] Hypervisor logging is opt-in. To enable persistent logs, set in your vm.yaml:")
			fmt.Println("  logging:")
			fmt.Println("    enabled: true")
			return
		}
		logFile = legacyFile
	}
	fmt.Printf("=== QEMU Hypervisor Log (%s) ===\n\n", filepath.Base(logFile))
	fmt.Println(string(data))
	fmt.Printf("[Tip] To view guest kernel serial console logs, run: uvm logs %s --serial\n", target)
}

func handleInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	force := fs.Bool("force", false, "Overwrite existing vm.yaml if machine already exists")
	fs.BoolVar(force, "f", false, "Overwrite existing vm.yaml (shorthand)")
	qmpPortFlag := fs.Int("qmp-port", 0, "Explicit QMP port (0 = auto-allocate from 44000-44799)")

	name, flagArgs := separatePositionalAndFlags(args, map[string]bool{
		"--qmp-port": true,
	})
	_ = fs.Parse(flagArgs)

	if name == "" {
		fmt.Println("Usage: uvm init <machine-name> [--force] [--qmp-port <port>]")
		fmt.Println("       uvm create <machine-name> [--force] [--qmp-port <port>]")
		os.Exit(1)
	}

	if err := config.ValidateMachineName(name); err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	paths := config.GetStandardPaths()
	targetDir := filepath.Join(paths.Machines, name)
	destPath := filepath.Join(targetDir, "vm.yaml")

	if _, err := os.Stat(destPath); err == nil && !*force {
		fmt.Printf("[ERROR] Machine '%s' already exists at %s (use --force to overwrite vm.yaml)\n", name, destPath)
		os.Exit(1)
	}

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		fmt.Printf("[ERROR] Failed to create machine directory: %v\n", err)
		os.Exit(1)
	}

	qmpPort := *qmpPortFlag
	if qmpPort == 0 {
		used := runtime.CollectUsedQMPPorts(paths.Machines)
		allocated, allocErr := runtime.AllocateFreePortInRange(runtime.DefaultQMPHost, runtime.DefaultQMPPortStart, runtime.DefaultQMPPortEnd, used)
		if allocErr != nil {
			qmpPort, _ = runtime.FindFreePort()
		} else {
			qmpPort = allocated
		}
	}

	sample := template.GetSample()
	content := strings.ReplaceAll(string(sample), `name: "sample-vm"`, fmt.Sprintf(`name: "%s"`, name))
	content = strings.Replace(content, "port: 44000", fmt.Sprintf("port: %d", qmpPort), 1)

	if err := os.WriteFile(destPath, []byte(content), 0644); err != nil {
		fmt.Printf("[ERROR] Failed to write vm.yaml: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.LoadVMConfig(destPath)
	if err != nil {
		fmt.Printf("[ERROR] Generated configuration failed validation: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Initialized virtual machine '%s':\n", name)
	fmt.Printf("  Config  : %s\n", destPath)
	fmt.Printf("  QMP Port: %s:%d\n", cfg.QMP.Host, cfg.QMP.Port)

	provisionStorageAndFirmware(cfg, targetDir)
}

func provisionStorageAndFirmware(cfg *config.VMConfig, targetDir string) {
	env, err := runtime.ResolveEnvironment(cfg)
	if err != nil {
		fmt.Printf("  [Note] Skipping disk/UEFI provisioning (%v).\n", err)
		return
	}

	// Provision primary virtual disk if missing and sized
	if len(cfg.Storage.Disks) > 0 && cfg.Storage.Disks[0].Path != "" && cfg.Storage.Disks[0].Size != "" && env.QemuImg != "" {
		d := cfg.Storage.Disks[0]
		diskDest := d.Path
		if !filepath.IsAbs(diskDest) {
			diskDest = filepath.Join(targetDir, diskDest)
		}
		if _, err := os.Stat(diskDest); os.IsNotExist(err) {
			if err := os.MkdirAll(filepath.Dir(diskDest), 0755); err == nil {
				out, createErr := exec.Command(env.QemuImg, "create", "-f", d.Format, diskDest, d.Size).CombinedOutput()
				if createErr != nil {
					fmt.Printf("  [WARN] Failed to create disk %s: %v (%s)\n", diskDest, createErr, strings.TrimSpace(string(out)))
				} else {
					fmt.Printf("  Disk    : %s (%s, %s)\n", diskDest, d.Size, d.Format)
				}
			}
		}
	}

	// Provision per-machine UEFI NVRAM variables file if missing
	if cfg.Firmware.Type == "uefi" && cfg.Firmware.Vars != "" && cfg.Firmware.Vars != "none" && env.ShareDir != "" {
		varsDest := cfg.Firmware.Vars
		if !filepath.IsAbs(varsDest) {
			varsDest = filepath.Join(targetDir, varsDest)
		}
		if _, err := os.Stat(varsDest); os.IsNotExist(err) {
			candidates := []string{
				filepath.Join(env.ShareDir, filepath.Base(varsDest)),
				filepath.Join(env.ShareDir, "edk2-i386-vars.fd"),
				filepath.Join(env.ShareDir, "edk2-x86_64-vars.fd"),
				filepath.Join(env.ShareDir, "OVMF_VARS.fd"),
			}
			for _, src := range candidates {
				if data, err := os.ReadFile(src); err == nil {
					if writeErr := os.WriteFile(varsDest, data, 0644); writeErr == nil {
						fmt.Printf("  NVRAM   : %s (from %s)\n", varsDest, filepath.Base(src))
					}
					break
				}
			}
		}
	}
}

func handleList() {
	paths := config.GetStandardPaths()
	fmt.Printf("Machines Store: %s\n\n", paths.Machines)

	entries, err := os.ReadDir(paths.Machines)
	if err != nil {
		fmt.Println("No machines found or store directory not created yet.")
		return
	}

	count := 0
	for _, e := range entries {
		if e.IsDir() {
			cfgPath := filepath.Join(paths.Machines, e.Name(), "vm.yaml")
			if _, err := os.Stat(cfgPath); err == nil {
				fmt.Printf("  • %-20s [%s]\n", e.Name(), cfgPath)
				count++
			}
		}
	}

	if count == 0 {
		fmt.Println("  (No machines configured yet. Run 'uvm init <name>' to create one).")
	}
}

func handleDoctor() {
	fmt.Println("UVM Doctor Diagnostics:")
	fmt.Println("------------------------------------------------------------------------------")
	results := doctor.RunDiagnostics()
	for _, r := range results {
		fmt.Printf("[%s] %-25s : %s\n", r.Status, r.Component, r.Details)
	}
	fmt.Println("------------------------------------------------------------------------------")
}

func resolveBinInstallDir(goos string) string {
	home, _ := os.UserHomeDir()
	if goos == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(localAppData, "uvm", "bin")
	}
	if xdgBin := os.Getenv("XDG_BIN_HOME"); xdgBin != "" {
		return xdgBin
	}
	return filepath.Join(home, ".local", "bin")
}

func handleSetup() {
	exePath, err := os.Executable()
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	binDir := resolveBinInstallDir(goruntime.GOOS)
	if err := os.MkdirAll(binDir, 0755); err != nil {
		fmt.Printf("[ERROR] Failed to create install directory %s: %v\n", binDir, err)
		os.Exit(1)
	}

	dest := filepath.Join(binDir, filepath.Base(exePath))
	if absSrc, _ := filepath.Abs(exePath); absSrc == dest {
		fmt.Printf("UVM is already installed at: %s\n", dest)
		return
	}

	data, err := os.ReadFile(exePath)
	if err != nil {
		fmt.Printf("[ERROR] Failed to read current executable: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(dest, data, 0755); err != nil {
		fmt.Printf("[ERROR] Failed to install binary to %s: %v\n", dest, err)
		os.Exit(1)
	}

	fmt.Printf("UVM binary installed to: %s\n", dest)
	fmt.Println("Ensure this directory is added to your PATH environment variable.")
}
