package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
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
  start [name]         Boot a virtual machine (target directory or machine name)
  stop <name>          Gracefully shutdown a running VM via QMP ACPI signal
  status [name]        Inspect live runtime status over QMP
  logs <name>          Display hypervisor or guest serial logs (--serial)
  create, init [name]  Create a new VM configuration (runs wizard if omitted)
  list                 List registered machines in standard storage
  doctor               Validate host hypervisor and runtime availability
  setup                Self-install UVM binary to user bin and register PATH
  version              Print version information

FLAGS (for 'start'):
  -g, --gui            Launch detached windowless GUI mode (w.exe)
      --dry-run        Compile and print QEMU command arguments without launching
  -c, --config         Explicit path to vm.yaml

FLAGS (for 'create' / 'init'):
      --os <profile>   Guest profile: linux (default), linux-server, windows
      --cores <n>      Virtual CPU core count (defaults to profile minimum)
      --memory <size>  Guest RAM allocation, e.g. 4G, 8G (--ram alias)
      --disk-size <s>  Primary virtual disk capacity, e.g. 40G, 64G
      --disk-format f  Disk container format: qcow2 (default) or raw
      --iso <path>     Primary installer ISO image path
      --virtio-iso p   Secondary VirtIO driver ISO (enables VirtIO on Windows)
      --host <os[/a]>  Target host preset: windows, linux, darwin, darwin/arm64
      --headless       Configure headless display (display: none, audio: false)
  -i, --interactive    Launch interactive setup wizard
  -f, --force          Overwrite existing vm.yaml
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

	if err := supervisor.EnsureRuntimeAssets(cfg, env, vmDir, *dryRun); err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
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
	}

	launchOpts := supervisor.LaunchOptions{
		VMName:     cfg.Name,
		Executable: targetExe,
		Args:       qemuArgs,
		WorkDir:    vmDir,
		LogFile:    logTarget,
		GuiMode:    *gui,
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

type createCLIOptions struct {
	template.CreateOptions
	Force       bool
	Interactive bool
}

func parseCreateArgs(args []string) (createCLIOptions, error) {
	var opts createCLIOptions
	fs := flag.NewFlagSet("create", flag.ContinueOnError)

	fs.BoolVar(&opts.Force, "force", false, "Overwrite existing vm.yaml if machine already exists")
	fs.BoolVar(&opts.Force, "f", false, "Overwrite existing vm.yaml (shorthand)")
	fs.BoolVar(&opts.Interactive, "interactive", false, "Run interactive setup wizard")
	fs.BoolVar(&opts.Interactive, "i", false, "Run interactive setup wizard (shorthand)")
	fs.IntVar(&opts.QMPPort, "qmp-port", 0, "Explicit QMP port (0 = auto-allocate from 44000-44799)")
	fs.StringVar(&opts.Profile, "os", "linux", "Guest profile: linux, linux-server, windows")
	fs.IntVar(&opts.Cores, "cores", 0, "Virtual CPU core count (0 = profile safe minimum)")
	fs.StringVar(&opts.Memory, "memory", "", "Guest RAM size (e.g. 4G, 8G)")
	fs.StringVar(&opts.Memory, "ram", "", "Alias for --memory")
	fs.StringVar(&opts.DiskSize, "disk-size", "", "Primary disk size (e.g. 40G, 64G)")
	fs.StringVar(&opts.DiskFormat, "disk-format", "qcow2", "Primary disk format (qcow2 or raw)")
	fs.StringVar(&opts.ISO, "iso", "", "Primary installer ISO path")
	fs.StringVar(&opts.VirtioISO, "virtio-iso", "", "VirtIO driver ISO path (enables VirtIO on Windows)")
	var hostSpec string
	fs.StringVar(&hostSpec, "host", "", "Target host OS preset (windows, linux, darwin, darwin/arm64)")
	fs.BoolVar(&opts.Headless, "headless", false, "Configure headless display and disable audio")

	valueFlags := map[string]bool{
		"--qmp-port":    true,
		"-qmp-port":     true,
		"--os":          true,
		"-os":           true,
		"--cores":       true,
		"-cores":        true,
		"--memory":      true,
		"-memory":       true,
		"--ram":         true,
		"-ram":          true,
		"--disk-size":   true,
		"-disk-size":    true,
		"--disk-format": true,
		"-disk-format":  true,
		"--iso":         true,
		"-iso":          true,
		"--virtio-iso":  true,
		"-virtio-iso":   true,
		"--host":        true,
		"-host":         true,
	}

	name, flagArgs := separatePositionalAndFlags(args, valueFlags)
	if err := fs.Parse(flagArgs); err != nil {
		return opts, err
	}

	opts.Name = name
	if hostSpec != "" {
		if parts := strings.SplitN(hostSpec, "/", 2); len(parts) == 2 {
			opts.HostOS = strings.TrimSpace(parts[0])
			opts.HostArch = strings.TrimSpace(parts[1])
		} else {
			opts.HostOS = strings.TrimSpace(hostSpec)
		}
	}

	return opts, nil
}

func promptWithDefault(reader *bufio.Reader, out io.Writer, label, def string) string {
	if def != "" {
		fmt.Fprintf(out, "  %s [%s]: ", label, def)
	} else {
		fmt.Fprintf(out, "  %s: ", label)
	}
	line, _ := reader.ReadString('\n')
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return def
	}
	return trimmed
}

func runCreateWizard(opts *createCLIOptions, in io.Reader, out io.Writer) error {
	fmt.Fprintln(out, "UVM Interactive Machine Wizard (press Enter to accept defaults)")
	fmt.Fprintln(out, "---------------------------------------------------------------")

	reader := bufio.NewReader(in)
	defaultName := opts.Name
	if defaultName == "" {
		defaultName = "my-vm"
	}
	opts.Name = promptWithDefault(reader, out, "Machine name", defaultName)
	if err := config.ValidateMachineName(opts.Name); err != nil {
		return err
	}

	defaultProfile := opts.Profile
	if defaultProfile == "" {
		defaultProfile = "linux"
	}
	opts.Profile = strings.ToLower(promptWithDefault(reader, out,
		fmt.Sprintf("Guest profile (%s)", strings.Join(template.SupportedProfiles(), ", ")), defaultProfile))

	// Resolve profile minimums cleanly via generator without duplicating defaults.
	preview, err := template.BuildVMConfig(opts.CreateOptions)
	if err != nil {
		return err
	}

	defCores := opts.Cores
	if defCores <= 0 {
		defCores = preview.Hardware.CPU.Cores
	}
	coresStr := promptWithDefault(reader, out, "CPU cores", strconv.Itoa(defCores))
	parsedCores, convErr := strconv.Atoi(coresStr)
	if convErr != nil || parsedCores <= 0 {
		return fmt.Errorf("invalid CPU core count '%s'", coresStr)
	}
	opts.Cores = parsedCores

	defMem := opts.Memory
	if defMem == "" {
		defMem = preview.Hardware.Memory.Size
	}
	opts.Memory = promptWithDefault(reader, out, "Memory (RAM)", defMem)

	defDiskSize := opts.DiskSize
	defDiskFmt := preview.Storage.Disks[0].Format
	if defDiskSize == "" {
		defDiskSize = preview.Storage.Disks[0].Size
	}
	opts.DiskSize = promptWithDefault(reader, out, fmt.Sprintf("Disk capacity (%s)", defDiskFmt), defDiskSize)

	iso := promptWithDefault(reader, out, "Installer ISO path (optional)", opts.ISO)
	opts.ISO = strings.Trim(iso, "\"")

	if opts.Profile == "windows" {
		vio := promptWithDefault(reader, out, "VirtIO driver ISO (optional, enables VirtIO on Windows)", opts.VirtioISO)
		opts.VirtioISO = strings.Trim(vio, "\"")
	}

	return nil
}

func printCreateSummary(cfg *config.VMConfig, profile, hostOS, hostArch, targetDir, destPath string) {
	if hostOS == "" {
		hostOS = goruntime.GOOS
	}
	if hostArch == "" {
		hostArch = goruntime.GOARCH
	}
	if profile == "" {
		profile = cfg.OS
	}

	fmt.Printf("\nCreated virtual machine '%s':\n", cfg.Name)
	fmt.Printf("  Config  : %s\n", destPath)
	fmt.Printf("  Profile : guest=%s, host=%s/%s, arch=%s (%s), accel=%s (%s)\n",
		profile, hostOS, hostArch, cfg.Machine.Arch, cfg.Machine.Chipset, cfg.Acceleration.Backend, cfg.Acceleration.Mode)
	fmt.Printf("  Compute : %d vCPU, %s RAM\n", cfg.Hardware.CPU.Cores, cfg.Hardware.Memory.Size)
	if len(cfg.Storage.Disks) > 0 {
		d := cfg.Storage.Disks[0]
		diskPath := d.Path
		if !filepath.IsAbs(diskPath) {
			diskPath = filepath.Join(targetDir, diskPath)
		}
		fmt.Printf("  Disk    : %s (%s, %s, %s — created lazily on first 'uvm start')\n",
			diskPath, d.Size, d.Format, d.Interface)
	}
	if len(cfg.Storage.ISOs) > 0 {
		fmt.Printf("  ISOs    : %s\n", strings.Join(cfg.Storage.ISOs, ", "))
	}
	fmt.Printf("  QMP     : %s:%d\n", cfg.QMP.Host, cfg.QMP.Port)
	fmt.Println("\nNext steps:")
	fmt.Printf("  1. Review or edit config   : %s\n", destPath)
	fmt.Printf("  2. Preview QEMU flags      : uvm start %s --dry-run\n", cfg.Name)
	fmt.Printf("  3. Boot & create disk image: uvm start %s\n", cfg.Name)
}

func handleInit(args []string) {
	opts, err := parseCreateArgs(args)
	if err != nil {
		if err == flag.ErrHelp {
			os.Exit(0)
		}
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	if opts.Name == "" || opts.Interactive {
		if err := runCreateWizard(&opts, os.Stdin, os.Stdout); err != nil {
			fmt.Printf("[ERROR] %v\n", err)
			os.Exit(1)
		}
	}

	if err := config.ValidateMachineName(opts.Name); err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	paths := config.GetStandardPaths()
	targetDir := filepath.Join(paths.Machines, opts.Name)
	destPath := filepath.Join(targetDir, "vm.yaml")

	if _, err := os.Stat(destPath); err == nil && !opts.Force {
		fmt.Printf("[ERROR] Machine '%s' already exists at %s (use --force to overwrite vm.yaml)\n", opts.Name, destPath)
		os.Exit(1)
	}

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		fmt.Printf("[ERROR] Failed to create machine directory: %v\n", err)
		os.Exit(1)
	}

	if opts.QMPPort == 0 {
		used := runtime.CollectUsedQMPPorts(paths.Machines)
		allocated, allocErr := runtime.AllocateFreePortInRange(runtime.DefaultQMPHost, runtime.DefaultQMPPortStart, runtime.DefaultQMPPortEnd, used)
		if allocErr != nil {
			opts.QMPPort, _ = runtime.FindFreePort()
		} else {
			opts.QMPPort = allocated
		}
	}

	cfg, err := template.BuildVMConfig(opts.CreateOptions)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	content, err := template.RenderVMConfigYAML(cfg)
	if err != nil {
		fmt.Printf("[ERROR] Failed to serialize vm.yaml: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(destPath, []byte(content), 0644); err != nil {
		fmt.Printf("[ERROR] Failed to write vm.yaml: %v\n", err)
		os.Exit(1)
	}

	loaded, err := config.LoadVMConfig(destPath)
	if err != nil {
		fmt.Printf("[ERROR] Generated configuration failed validation: %v\n", err)
		os.Exit(1)
	}

	printCreateSummary(loaded, opts.Profile, opts.HostOS, opts.HostArch, targetDir, destPath)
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
