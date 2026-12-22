package main

import (
	"flag"
	"fmt"
	"github.com/jetzed/uvm/pkg/compiler"
	"github.com/jetzed/uvm/pkg/config"
	"github.com/jetzed/uvm/pkg/doctor"
	"github.com/jetzed/uvm/pkg/runtime"
	"github.com/jetzed/uvm/pkg/supervisor"
	"github.com/jetzed/uvm/pkg/template"
	"github.com/jetzed/uvm/pkg/version"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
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

	case "create":
		handleCreate(os.Args[2:])

	case "list":
		handleList()

	case "doctor":
		handleDoctor()

	case "setup":
		handleSetup()

	case "runtime":
		handleRuntime(os.Args[2:])

	case "schema":
		fmt.Print(template.GetSchema())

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
  start [target]       Boot a VM (machine name, directory, or path to vm.yaml)
  stop <name>          Gracefully shutdown a running VM via QMP ACPI signal
  status [name]        Inspect live runtime status over QMP
  logs <name>          Display hypervisor or guest serial logs (--serial)
  create <name>        Create a new VM from the minimal embedded template
  list                 List registered machines in standard storage
  doctor               Validate host hypervisor and isolated runtime store
  setup                Self-install UVM binary to user bin and register PATH
  runtime <cmd>        Manage cached runtime catalog ('update', 'list')
  schema               Print the embedded JSON Schema for vm.yaml (schema v2)
  version              Print version information

FLAGS (for 'start'):
  -g, --gui                Launch detached windowless GUI mode (w.exe)
      --dry-run            Compile and print QEMU command arguments without launching
  -c, --config <file>      Explicit path to vm.yaml
      --runtime-dir <dir>  Override runtimes store directory (portable mode)

FLAGS (for 'create'):
      --runtime <repo>         GitHub emulator repository (owner/repo)
      --runtime-version <tag>  Emulator release tag (default: latest)
      --runtime-asset <glob>   Exact zip filename or glob pattern
  -f, --force                  Overwrite existing vm.yaml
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

	// Check if target is a direct path to a vm.yaml file or directory
	if fi, err := os.Stat(target); err == nil { //nolint:gosec // G703: direct user-supplied CLI path
		if !fi.IsDir() {
			absFile, err := filepath.Abs(target)
			if err != nil {
				return "", "", err
			}
			return filepath.Dir(absFile), absFile, nil
		}
		cfgPath, err := config.FindVMConfig(target)
		if err != nil {
			return "", "", err
		}
		absDir, err := filepath.Abs(target)
		if err != nil {
			return "", "", err
		}
		return absDir, cfgPath, nil
	}

	// Check standard machines store: %USERPROFILE%\uvm\machines\<target> (Windows) or XDG (POSIX)
	if err := config.ValidateMachineName(target); err != nil {
		return "", "", fmt.Errorf("machine or directory '%s' not found", target)
	}
	paths := config.GetStandardPaths()
	machineDir := filepath.Join(paths.Machines, target)
	if fi, err := os.Stat(machineDir); err == nil && fi.IsDir() { //nolint:gosec // G703: target validated by ValidateMachineName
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
	runtimeDir := fs.String("runtime-dir", "", "Override runtimes store directory (portable mode)")

	target, flagArgs := separatePositionalAndFlags(args, map[string]bool{
		"-c":            true,
		"--config":      true,
		"--runtime-dir": true,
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

	cfg, err := config.LoadVMConfigRaw(cfgFile)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	// Apply optional lazy user config.yaml default_runtime only when vm.yaml leaves runtime unset.
	runtimeUnset := cfg.Runtime.Executable == "" && (cfg.Runtime.Flavor == "" || cfg.Runtime.Flavor == template.PlaceholderFlavor)
	if runtimeUnset {
		userCfg, ucErr := config.LoadUserConfig(config.GetUserConfigPath())
		if ucErr != nil {
			fmt.Printf("[WARN] Ignoring user config: %v\n", ucErr)
		} else if userCfg != nil && (userCfg.DefaultRuntime.Executable != "" || userCfg.DefaultRuntime.Flavor != "") {
			cfg.Runtime = userCfg.DefaultRuntime
			runtimeUnset = false
		}
	}

	config.ApplyDefaults(cfg)

	runtimesBase := config.GetStandardPaths().Runtimes
	vmLocalRuntimes := filepath.Join(vmDir, "runtimes")
	if *runtimeDir != "" {
		absRT, absErr := filepath.Abs(*runtimeDir)
		if absErr != nil {
			fmt.Printf("[ERROR] Invalid --runtime-dir %q: %v\n", *runtimeDir, absErr)
			os.Exit(1)
		}
		runtimesBase = absRT
		vmLocalRuntimes = ""
	}

	var env *runtime.Environment
	if runtimeUnset {
		if !isTerminal(os.Stdin) {
			fmt.Printf("[ERROR] runtime.flavor in %s is unset or placeholder %q; set it to a real GitHub repo (owner/repo), configure runtime.executable, or set default_runtime in %s\n",
				cfgFile, template.PlaceholderFlavor, config.GetUserConfigPath())
			os.Exit(1)
		}
		selectedEnv, selectedRT, save, selErr := selectRuntimeInteractive(cfg, cfgFile, runtimesBase, vmLocalRuntimes, os.Stdin, os.Stdout)
		if selErr != nil {
			fmt.Printf("[ERROR] %v\n", selErr)
			os.Exit(1)
		}
		env = selectedEnv
		cfg.Runtime = selectedRT
		if save {
			if saveErr := updateVMConfigRuntime(cfgFile, selectedRT); saveErr != nil {
				fmt.Printf("[WARN] Failed to save runtime selection to %s: %v\n", cfgFile, saveErr)
			} else {
				fmt.Printf("Saved runtime selection to %s.\n", cfgFile)
			}
		}
	}

	if err := config.ValidateVMConfig(cfg); err != nil {
		fmt.Printf("[ERROR] invalid vm config in %s: %v\n", cfgFile, err)
		os.Exit(1)
	}

	if env == nil {
		// Check VM-local <vmDir>/runtimes first (unless --runtime-dir overrides it), then shared store.
		if vmLocalRuntimes != "" {
			env, _, err = runtime.ResolveEnvironmentAcross(cfg, vmLocalRuntimes, runtimesBase)
		} else {
			env, err = runtime.ResolveEnvironmentIn(cfg, runtimesBase)
		}
		if err != nil {
			env, err = runtime.EnsureRuntimeWithBase(cfg, runtimesBase)
		}
		if err != nil {
			if isTerminal(os.Stdin) {
				fmt.Printf("[WARN] %v\n", err)
				selectedEnv, selectedRT, save, selErr := selectRuntimeInteractive(cfg, cfgFile, runtimesBase, vmLocalRuntimes, os.Stdin, os.Stdout)
				if selErr != nil {
					fmt.Printf("[ERROR] %v\n", selErr)
					os.Exit(1)
				}
				env = selectedEnv
				cfg.Runtime = selectedRT
				if save {
					if saveErr := updateVMConfigRuntime(cfgFile, selectedRT); saveErr != nil {
						fmt.Printf("[WARN] Failed to save runtime selection to %s: %v\n", cfgFile, saveErr)
					} else {
						fmt.Printf("Saved runtime selection to %s.\n", cfgFile)
					}
				}
			} else {
				fmt.Printf("[ERROR] %v\n", err)
				os.Exit(1)
			}
		}
	}

	_, qmpAddr, qmpArg, qmpErr := runtime.ResolveQMPEndpoint(cfg)
	if qmpErr != nil {
		used := runtime.CollectUsedQMPPorts(config.GetStandardPaths().Machines)
		qmpPort, allocErr := runtime.AllocateFreePortInRange(cfg.QMP.Host, runtime.DefaultQMPPortStart, runtime.DefaultQMPPortEnd, used)
		if allocErr != nil {
			qmpPort, err = runtime.FindFreePort()
			if err != nil {
				fmt.Printf("[ERROR] Failed to allocate QMP port: %v\n", err)
				os.Exit(1)
			}
		}
		host := cfg.QMP.Host
		if host == "" {
			host = runtime.DefaultQMPHost
		}
		qmpAddr = net.JoinHostPort(host, strconv.Itoa(qmpPort))
		qmpArg = "tcp:" + qmpAddr
		fmt.Printf("[WARN] No qmp.port or qmp.socket set in vm.yaml; using ephemeral %s ('uvm status'/'uvm stop' will not discover this VM automatically).\n", qmpAddr)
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

	gpuSel := supervisor.ResolveGPUSelection(cfg.Graphics.GPUPreference)

	if *dryRun {
		fmt.Println("[DRY-RUN] Compiled QEMU Command:")
		if len(gpuSel.Env) > 0 {
			fmt.Printf("[DRY-RUN] GPU Selection (%s, power=%s): %s -> %s\n",
				gpuSel.Resolved, gpuSel.PowerSource, gpuSel.AdapterName, strings.Join(gpuSel.Env, " "))
		}
		fmt.Printf("%s %s\n", targetExe, strings.Join(qemuArgs, " "))
		return
	}

	if !*gui {
		supervisor.PrintHardwareBanner(cfg, targetExe, qmpAddr)
		if len(gpuSel.Env) > 0 {
			fmt.Printf("GPU      : %s (%s, power=%s)\n", gpuSel.AdapterName, gpuSel.Resolved, gpuSel.PowerSource)
		}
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
		Env:        gpuSel.Env,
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

	cfg, loadErr := config.LoadVMConfig(cfgFile)
	if loadErr != nil {
		fmt.Printf("[WARN] Could not parse %s (%v); falling back to default log filenames.\n", cfgFile, loadErr)
	}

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
		data, err := os.ReadFile(serialFile) //nolint:gosec // G703: user-configured log path
		if err != nil {
			legacyFile := filepath.Join(vmDir, "serial.log")
			data, err = os.ReadFile(legacyFile) //nolint:gosec // G703: legacy log inside vmDir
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
	data, err := os.ReadFile(logFile) //nolint:gosec // G703: user-configured log path
	if err != nil {
		legacyFile := filepath.Join(vmDir, "vm.log")
		data, err = os.ReadFile(legacyFile) //nolint:gosec // G703: legacy log inside vmDir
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
	template.RenderOptions
	Force bool
}

func parseCreateArgs(args []string) (createCLIOptions, error) {
	var opts createCLIOptions
	fs := flag.NewFlagSet("create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	fs.BoolVar(&opts.Force, "force", false, "Overwrite existing vm.yaml if machine already exists")
	fs.BoolVar(&opts.Force, "f", false, "Overwrite existing vm.yaml (shorthand)")
	fs.StringVar(&opts.RuntimeFlavor, "runtime", "", "GitHub emulator repository (owner/repo)")
	fs.StringVar(&opts.RuntimeVersion, "runtime-version", "", "Emulator release tag (default: latest)")
	fs.StringVar(&opts.RuntimeAsset, "runtime-asset", "", "Exact zip filename or glob pattern")

	valueFlags := map[string]bool{
		"--runtime":         true,
		"-runtime":          true,
		"--runtime-version": true,
		"-runtime-version":  true,
		"--runtime-asset":   true,
		"-runtime-asset":    true,
	}

	name, flagArgs := separatePositionalAndFlags(args, valueFlags)
	if err := fs.Parse(flagArgs); err != nil {
		return opts, err
	}
	if fs.NArg() > 0 {
		return opts, fmt.Errorf("unexpected argument %q (customize specs directly inside vm.yaml)", fs.Arg(0))
	}
	if name == "" {
		return opts, fmt.Errorf("machine name is required (usage: uvm create <name> [--runtime owner/repo] [--runtime-version tag] [-f])")
	}

	opts.Name = name
	return opts, nil
}

func handleCreate(args []string) {
	opts, err := parseCreateArgs(args)
	if err != nil {
		if err == flag.ErrHelp {
			printHelp()
			os.Exit(0)
		}
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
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

	if opts.QMPPort == 0 {
		used := runtime.CollectUsedQMPPorts(paths.Machines)
		allocated, allocErr := runtime.AllocateFreePortInRange(runtime.DefaultQMPHost, runtime.DefaultQMPPortStart, runtime.DefaultQMPPortEnd, used)
		if allocErr != nil {
			opts.QMPPort, err = runtime.FindFreePort()
			if err != nil {
				fmt.Printf("[ERROR] Failed to allocate QMP port: %v\n", err)
				os.Exit(1)
			}
		} else {
			opts.QMPPort = allocated
		}
	}

	content, err := template.RenderMinimal(opts.RenderOptions)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	if err := os.MkdirAll(targetDir, 0750); err != nil {
		fmt.Printf("[ERROR] Failed to create machine directory: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(destPath, []byte(content), 0600); err != nil {
		fmt.Printf("[ERROR] Failed to write vm.yaml: %v\n", err)
		os.Exit(1)
	}

	loaded, err := config.LoadVMConfig(destPath)
	if err != nil {
		fmt.Printf("[ERROR] Generated configuration failed validation: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("\nCreated virtual machine '%s':\n", loaded.Name)
	fmt.Printf("  Config  : %s\n", destPath)
	fmt.Printf("  Schema  : v%s (minimal neutral fallback)\n", loaded.Version)
	fmt.Printf("  Runtime : %s@%s\n", loaded.Runtime.Flavor, loaded.Runtime.Version)
	fmt.Printf("  QMP     : %s:%d\n", loaded.QMP.Host, loaded.QMP.Port)
	fmt.Println("\nNext steps:")
	if loaded.Runtime.Flavor == template.PlaceholderFlavor {
		fmt.Printf("  1. Set runtime.flavor in %s (e.g. \"owner/repo\")\n", destPath)
	} else {
		fmt.Printf("  1. Review or edit config   : %s\n", destPath)
	}
	fmt.Printf("  2. Preview QEMU flags      : uvm start %s --dry-run\n", loaded.Name)
	fmt.Printf("  3. Boot & create disk image: uvm start %s\n", loaded.Name)
	fmt.Println("  Tip (editors & AI tools)   : run 'uvm schema' offline, or read https://github.com/jetzed/uvm/blob/main/docs/specification.md")
}

func listRegisteredMachines(machinesDir string) []struct{ name, cfgPath string } {
	var found []struct{ name, cfgPath string }
	entries, err := os.ReadDir(machinesDir)
	if err != nil {
		return found
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if cfgPath, err := config.FindVMConfig(filepath.Join(machinesDir, e.Name())); err == nil {
			found = append(found, struct{ name, cfgPath string }{name: e.Name(), cfgPath: cfgPath})
		}
	}
	return found
}

func handleList() {
	paths := config.GetStandardPaths()
	fmt.Printf("Machines Store: %s\n\n", paths.Machines)

	machines := listRegisteredMachines(paths.Machines)
	if len(machines) == 0 {
		fmt.Println("  (No machines configured yet. Run 'uvm create <name>' to create one).")
		return
	}
	for _, m := range machines {
		fmt.Printf("  • %-20s [%s]\n", m.name, m.cfgPath)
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
		// Microsoft FOLDERID_UserProgramFiles convention separates executables from data.
		return filepath.Join(localAppData, "Programs", "uvm")
	}
	if xdgBin := os.Getenv("XDG_BIN_HOME"); xdgBin != "" {
		return xdgBin
	}
	return filepath.Join(home, ".local", "bin")
}

func sameFilePath(a, b, goos string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if goos == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func handleSetup() {
	exePath, err := os.Executable()
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	absSrc, err := filepath.Abs(exePath)
	if err != nil {
		fmt.Printf("[ERROR] Failed to resolve executable path: %v\n", err)
		os.Exit(1)
	}

	binDir := resolveBinInstallDir(goruntime.GOOS)
	if err := os.MkdirAll(binDir, 0750); err != nil {
		fmt.Printf("[ERROR] Failed to create install directory %s: %v\n", binDir, err)
		os.Exit(1)
	}

	dest := filepath.Join(binDir, filepath.Base(absSrc))
	if sameFilePath(absSrc, dest, goruntime.GOOS) {
		fmt.Printf("UVM is already installed at: %s\n", dest)
		return
	}

	data, err := os.ReadFile(absSrc)
	if err != nil {
		fmt.Printf("[ERROR] Failed to read current executable: %v\n", err)
		os.Exit(1)
	}

	tmpFile, err := os.CreateTemp(binDir, ".uvm-install-*")
	if err != nil {
		fmt.Printf("[ERROR] Failed to create temporary file in %s: %v\n", binDir, err)
		os.Exit(1)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		fmt.Printf("[ERROR] Failed to write temporary binary: %v\n", err)
		os.Exit(1)
	}
	if err := tmpFile.Chmod(0755); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		fmt.Printf("[ERROR] Failed to set executable permissions: %v\n", err)
		os.Exit(1)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		fmt.Printf("[ERROR] Failed to finalize temporary binary: %v\n", err)
		os.Exit(1)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		fmt.Printf("[ERROR] Failed to install binary to %s: %v\n", dest, err)
		os.Exit(1)
	}

	fmt.Printf("UVM binary installed to: %s\n", dest)
	if goruntime.GOOS == "windows" {
		if err := ensureWindowsUserPath(binDir); err != nil {
			fmt.Printf("[WARN] Could not update user PATH automatically: %v\n", err)
			fmt.Println("Ensure this directory is added to your PATH environment variable.")
		} else {
			fmt.Printf("Ensured %s is in your user PATH (open a new terminal to use 'uvm').\n", binDir)
		}
	} else {
		fmt.Println("Ensure this directory is added to your PATH environment variable.")
	}
}

func ensureWindowsUserPath(dir string) error {
	ps := `$d = $env:UVM_BIN_DIR; $p = [Environment]::GetEnvironmentVariable('Path', 'User'); $parts = @(); if ($p) { $parts = $p -split ';' | Where-Object { $_ -ne '' } }; if ($parts -notcontains $d) { [Environment]::SetEnvironmentVariable('Path', (($parts + $d) -join ';'), 'User') }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	cmd.Env = append(os.Environ(), "UVM_BIN_DIR="+dir)
	return cmd.Run()
}
