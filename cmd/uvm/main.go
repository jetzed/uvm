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
	"github.com/jetzed/uvm/pkg/updater"
	"github.com/jetzed/uvm/pkg/version"
	"io"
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
		handleSetup(os.Args[2:])

	case "update":
		handleUpdate()

	case "upgrade":
		handleUpgrade(os.Args[2:])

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
  setup [--force]      Install/upgrade running binary into standard user install dir and PATH
  update               Refresh catalog.json (UVM + runtimes) without modifying binaries
  upgrade [target]     Upgrade UVM and outdated runtimes (or pass 'self' / 'owner/repo')
  runtime <cmd>        Manage cached catalog ('update', 'list')
  schema               Print the embedded JSON Schema for vm.yaml (schema v3)
  version              Print version information

FLAGS (for 'start'):
  -p, --profile <name>     Select profile to launch (overrides default: true)
  -g, --gui                Launch detached windowless GUI mode (w.exe)
      --dry-run            Compile and print QEMU command arguments without launching
  -c, --config <file>      Explicit path to vm.yaml
      --runtime-dir <dir>  Override runtimes store directory (portable mode)

FLAGS (for 'create'):
      --runtime <repo>         GitHub emulator repository (owner/repo)
      --runtime-version <tag>  Emulator release tag (default: latest)
      --runtime-asset <glob>   Exact archive filename (.zip/.tar.gz/.tgz) or glob pattern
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

func selectProfileForVM(cfg *config.VMConfig, requested string) (*config.ProfileConfig, error) {
	if strings.TrimSpace(requested) != "" {
		return config.ResolveProfile(cfg, strings.TrimSpace(requested))
	}
	profile, all, err := config.SelectDefaultProfile(cfg)
	if err == nil {
		return profile, nil
	}
	fmt.Printf("[WARN] %v\n", err)
	fmt.Println("Available profiles:")
	for i, p := range all {
		mark := ""
		if p.Default {
			mark = " [default]"
		}
		ext := ""
		if p.Extends != "" {
			ext = fmt.Sprintf(" (extends %s)", p.Extends)
		}
		fmt.Printf("  %d) %s%s%s\n", i+1, p.Name, mark, ext)
	}
	if !isTerminal(os.Stdin) {
		return nil, err
	}
	fmt.Print("Select profile number or name: ")
	var input string
	if _, scanErr := fmt.Scanln(&input); scanErr != nil {
		return nil, fmt.Errorf("failed to read profile selection: %w", scanErr)
	}
	input = strings.TrimSpace(input)
	if idx, convErr := strconv.Atoi(input); convErr == nil && idx >= 1 && idx <= len(all) {
		return config.ResolveProfile(cfg, all[idx-1].Name)
	}
	return config.ResolveProfile(cfg, input)
}

func handleStart(args []string) {
	fs := flag.NewFlagSet("start", flag.ExitOnError)
	gui := fs.Bool("gui", false, "Launch in windowless GUI mode")
	fs.BoolVar(gui, "g", false, "Launch in windowless GUI mode (shorthand)")
	dryRun := fs.Bool("dry-run", false, "Print command without executing")
	configPath := fs.String("config", "", "Custom path to vm.yaml")
	fs.StringVar(configPath, "c", "", "Custom path to vm.yaml (shorthand)")
	profileName := fs.String("profile", "", "Profile name to launch")
	fs.StringVar(profileName, "p", "", "Profile name to launch (shorthand)")
	runtimeDir := fs.String("runtime-dir", "", "Override runtimes store directory (portable mode)")

	target, flagArgs := separatePositionalAndFlags(args, map[string]bool{
		"-c":            true,
		"--config":      true,
		"-p":            true,
		"--profile":     true,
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

	cfg, err := config.LoadVMConfig(cfgFile)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	profile, err := selectProfileForVM(cfg, *profileName)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	if profile.Runtime == nil {
		fmt.Printf("[ERROR] profile %q has no runtime configured (set runtime.flavor or runtime.executable)\n", profile.Name)
		os.Exit(1)
	}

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
	if vmLocalRuntimes != "" {
		env, _, err = runtime.ResolveEnvironmentAcross(*profile.Runtime, profile.Arch, vmLocalRuntimes, runtimesBase)
	} else {
		env, err = runtime.ResolveEnvironmentIn(*profile.Runtime, profile.Arch, runtimesBase)
	}
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	_, qmpAddr, _, _ := runtime.ResolveQMPEndpoint(profile)

	qemuArgs, err := compiler.Compile(profile)
	if err != nil {
		fmt.Printf("[ERROR] Compilation failed: %v\n", err)
		os.Exit(1)
	}

	targetExe := env.QemuExe
	if *gui && env.QemuExeW != "" {
		targetExe = env.QemuExeW
	}

	if err := supervisor.EnsureRuntimeAssets(profile, env, vmDir, *dryRun); err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	var envSlice []string
	for k, v := range profile.Env {
		envSlice = append(envSlice, k+"="+v)
	}

	if *dryRun {
		fmt.Printf("[DRY-RUN] Profile '%s' QEMU Command:\n", profile.Name)
		fmt.Printf("%s %s\n", targetExe, strings.Join(qemuArgs, " "))
		return
	}

	if !*gui {
		supervisor.PrintHardwareBanner(cfg, profile, targetExe, qmpAddr)
		fmt.Printf("Starting %s (profile: %s) with %s...\n", cfg.Name, profile.Name, filepath.Base(targetExe))
	}

	profileRelDir := config.ProfileDir(profile.Name)
	if err := os.MkdirAll(filepath.Join(vmDir, profileRelDir), 0750); err != nil { //nolint:gosec // G703: profileRelDir sanitized by config.ProfileDir
		fmt.Printf("[ERROR] Failed to create profile directory: %v\n", err)
		os.Exit(1)
	}
	logTarget := filepath.Join(profileRelDir, "qemu.log")

	launchOpts := supervisor.LaunchOptions{
		VMName:     cfg.Name,
		Executable: targetExe,
		Args:       qemuArgs,
		Env:        envSlice,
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

	profile, err := selectProfileForVM(cfg, "")
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	qmpNet, qmpAddr, _, err := runtime.ResolveQMPEndpoint(profile)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Sending ACPI powerdown signal to '%s' (profile: %s) via QMP (%s)...\n", cfg.Name, profile.Name, qmpAddr)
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

	profile, err := selectProfileForVM(cfg, "")
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Checking status for '%s' (profile: %s) in: %s\n", cfg.Name, profile.Name, vmDir)
	qmpNet, qmpAddr, _, err := runtime.ResolveQMPEndpoint(profile)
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
		fmt.Printf("[ERROR] Could not parse %s: %v\n", cfgFile, loadErr)
		os.Exit(1)
	}

	profile, err := selectProfileForVM(cfg, "")
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	logName := "qemu.log"
	if showSerial {
		logName = "serial0.log"
	}
	logFile := filepath.Join(vmDir, config.ProfileDir(profile.Name), logName)
	data, err := os.ReadFile(logFile) //nolint:gosec // G703: profile log inside vmDir
	if err != nil {
		fmt.Printf("No log found at %s\n", logFile)
		return
	}
	fmt.Printf("=== %s (%s) ===\n\n", logName, profile.Name)
	fmt.Println(string(data))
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
	fmt.Printf("  Schema  : v%s (profiles + raw QEMU args)\n", loaded.Version)
	fmt.Printf("  Profiles: %d\n", len(loaded.Profiles))
	fmt.Println("\nNext steps:")
	fmt.Printf("  1. Review or edit config   : %s\n", destPath)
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

func sameFilePath(a, b, goos string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if goos == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func handleSetup(args []string) {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	force := fs.Bool("force", false, "Overwrite installed binary even if it is the same or newer version")
	fs.BoolVar(force, "f", false, "Alias for --force")
	_ = fs.Parse(args)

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

	binDir := config.ResolveBinInstallDir(goruntime.GOOS)
	if err := os.MkdirAll(binDir, 0750); err != nil {
		fmt.Printf("[ERROR] Failed to create install directory %s: %v\n", binDir, err)
		os.Exit(1)
	}

	dest := filepath.Join(binDir, filepath.Base(absSrc))
	if sameFilePath(absSrc, dest, goruntime.GOOS) {
		fmt.Printf("UVM is already installed at: %s\n", dest)
		return
	}

	if !*force {
		if existingVer, ok := probeBinaryVersion(dest); ok {
			curSV, curErr := updater.ParseSemVer(version.Version)
			extSV, extErr := updater.ParseSemVer(existingVer)
			if curErr == nil && extErr == nil && extSV.Compare(curSV) > 0 {
				fmt.Printf("[INFO] Installed version (%s) is newer than running (%s); keeping installed copy. Use 'uvm setup --force' to overwrite.\n", existingVer, version.Version)
				return
			}
			if curErr == nil && extErr == nil && extSV.Compare(curSV) == 0 {
				fmt.Printf("UVM %s is already installed at: %s (use --force to overwrite).\n", existingVer, dest)
				return
			}
		}
	}

	if err := updater.Apply(updater.Options{
		GOOS:       goruntime.GOOS,
		GOARCH:     goruntime.GOARCH,
		CurrentExe: absSrc,
		InstallDir: binDir,
	}, &updater.Plan{
		Action:      updater.ActionCopyLocal,
		InstallPath: dest,
	}); err != nil {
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

func probeBinaryVersion(binPath string) (string, bool) {
	if _, err := os.Stat(binPath); err != nil {
		return "", false
	}
	out, err := exec.Command(binPath, "version").Output() //nolint:gosec // G204: probes user's own installed uvm binary
	if err != nil {
		return "", false
	}
	fields := strings.Fields(string(out))
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "version" {
			return fields[i+1], true
		}
	}
	return "", false
}

func resolveSelfUpdatePlan() (string, string, updater.Options, *updater.Plan, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", "", updater.Options{}, nil, err
	}
	absExe, err := filepath.Abs(exePath)
	if err != nil {
		return "", "", updater.Options{}, nil, fmt.Errorf("failed to resolve executable path: %w", err)
	}

	opts := updater.Options{
		Repo:           updater.DefaultRepo,
		GOOS:           goruntime.GOOS,
		GOARCH:         goruntime.GOARCH,
		CurrentExe:     absExe,
		CurrentVersion: version.Version,
		TargetExe:      absExe, // Portable upgrades itself; installed upgrades itself.
		InstallDir:     filepath.Dir(absExe),
		RequireHTTPS:   true,
	}
	plan, err := updater.ResolvePlan(opts)
	if err != nil {
		return absExe, filepath.Dir(absExe), opts, nil, err
	}
	return absExe, filepath.Dir(absExe), opts, plan, nil
}

func printUpdatePlan(absExe string, plan *updater.Plan) {
	fmt.Printf("Mode      : %s\n", config.ExecutionMode())
	fmt.Printf("Running   : %s (%s)\n", plan.CurrentVersion, absExe)
	fmt.Printf("GitHub    : %s (%s)\n", plan.LatestVersion, updater.DefaultRepo)
	fmt.Printf("Action    : %s — %s\n", plan.Action, plan.Reason)
}

func buildCLIPackage(currentVersion string, plan *updater.Plan, checkErr error) *runtime.CatalogPackage {
	pkg := &runtime.CatalogPackage{
		Repo:              updater.DefaultRepo,
		Kind:              runtime.PackageKindCLI,
		InstallMode:       runtime.InstallModeReplace,
		SourceURL:         "https://github.com/" + updater.DefaultRepo + "/releases",
		InstalledVersions: []string{"v" + strings.TrimPrefix(currentVersion, "v")},
	}
	if checkErr != nil {
		pkg.Error = checkErr.Error()
		return pkg
	}
	pkg.LatestTag = plan.LatestVersion
	pkg.UpdateAvailable = plan.Action != updater.ActionNoop
	return pkg
}

func handleUpdate() {
	fmt.Printf("Mode: %s\n", config.ExecutionMode())
	fmt.Println("Updating unified catalog...")

	absExe, _, _, plan, err := resolveSelfUpdatePlan()
	if err != nil {
		fmt.Printf("[WARN] Could not check UVM release version: %v\n", err)
	} else {
		printUpdatePlan(absExe, plan)
	}
	cliPkg := buildCLIPackage(version.Version, plan, err)

	fmt.Println()
	cat := refreshAndSaveCatalog(cliPkg)
	if cat == nil {
		return
	}

	var upgradable int
	for _, p := range cat.Packages {
		if p.UpdateAvailable {
			upgradable++
		}
	}
	if upgradable > 0 {
		fmt.Printf("\n%d upgrade(s) available. Run 'uvm upgrade' (or 'uvm upgrade --check' to preview).\n", upgradable)
	} else {
		fmt.Println("\nEverything is up to date.")
	}
}

func handleUpgrade(args []string) {
	fs := flag.NewFlagSet("upgrade", flag.ExitOnError)
	checkOnly := fs.Bool("check", false, "Print planned upgrades without modifying files")
	fs.BoolVar(checkOnly, "dry-run", false, "Alias for --check")
	_ = fs.Parse(args)

	target := ""
	if fs.NArg() > 0 {
		target = strings.TrimSpace(fs.Arg(0))
	}

	lowerTarget := strings.ToLower(target)
	upgradeSelfOnly := lowerTarget == "self" || lowerTarget == "uvm" || lowerTarget == strings.ToLower(updater.DefaultRepo)
	upgradeAll := target == "" || lowerTarget == "all"

	if !upgradeAll && !upgradeSelfOnly {
		// Selective runtime upgrade: `uvm upgrade owner/repo`
		owner, repo, err := config.ParseRepoFlavor(target)
		if err != nil {
			fmt.Printf("[ERROR] Invalid upgrade target %q (use 'self', 'all', or 'owner/repo'): %v\n", target, err)
			os.Exit(1)
		}
		fullRepo := owner + "/" + repo
		if *checkOnly {
			fmt.Printf("[DRY-RUN] Would check and install/upgrade runtime %s@latest into %s\n", fullRepo, config.GetStandardPaths().Runtimes)
			return
		}
		rtCfg := config.RuntimeConfig{Flavor: fullRepo, Version: "latest"}
		fmt.Printf("Upgrading runtime %s to latest (SHA-256 verified)...\n", fullRepo)
		env, err := runtime.EnsureRuntimeWithBase(rtCfg, hostQEMUArch(), config.GetStandardPaths().Runtimes)
		if err != nil {
			fmt.Printf("[ERROR] Runtime upgrade failed for %s: %v\n", fullRepo, err)
			os.Exit(1)
		}
		fmt.Printf("Runtime %s ready: %s\n", fullRepo, env.QemuExe)
		_ = refreshAndSaveCatalog(nil)
		return
	}

	// 1. Check/upgrade UVM itself in place.
	absExe, _, opts, plan, err := resolveSelfUpdatePlan()
	if err != nil {
		fmt.Printf("[ERROR] Failed to check UVM release: %v\n", err)
		os.Exit(1)
	}
	printUpdatePlan(absExe, plan)

	if !*checkOnly && plan.Action != updater.ActionNoop {
		fmt.Printf("Downloading and verifying %s (SHA-256)...\n", plan.AssetName)
		if err := updater.Apply(opts, plan); err != nil {
			fmt.Printf("[ERROR] UVM upgrade failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Upgraded UVM (%s mode) at %s to %s.\n", config.ExecutionMode(), plan.InstallPath, plan.TargetVersion)
	}

	if upgradeSelfOnly {
		return
	}

	// 2. Check/upgrade outdated installed runtimes from catalog.json.
	catPath := runtime.CatalogPath()
	cat, err := runtime.LoadCatalog(catPath)
	if err != nil {
		fmt.Printf("[WARN] Could not load %s: %v\n", catPath, err)
		return
	}
	if cat == nil {
		fmt.Println("\n[INFO] No catalog.json found yet. Run 'uvm update' first to check installed runtimes.")
		return
	}

	var outdated []runtime.CatalogPackage
	for _, p := range cat.RuntimePackages() {
		if len(p.InstalledVersions) > 0 && p.UpdateAvailable && p.LatestTag != "" {
			outdated = append(outdated, p)
		}
	}
	if len(outdated) == 0 {
		fmt.Println("\nAll installed runtimes are up to date.")
		return
	}

	fmt.Printf("\nOutdated installed runtimes (%d):\n", len(outdated))
	runtimesDir := config.GetStandardPaths().Runtimes
	arch := hostQEMUArch()
	var updatedAny bool
	for _, p := range outdated {
		if *checkOnly {
			fmt.Printf("  • %s [%s]: %s -> %s (would download & verify SHA-256)\n", p.Repo, p.InstallMode, strings.Join(p.InstalledVersions, ", "), p.LatestTag)
			continue
		}
		fmt.Printf("  • Upgrading %s [%s] (%s -> %s)...\n", p.Repo, p.InstallMode, strings.Join(p.InstalledVersions, ", "), p.LatestTag)
		rtCfg := config.RuntimeConfig{Flavor: p.Repo, Version: p.LatestTag}
		if _, err := runtime.EnsureRuntimeWithBase(rtCfg, arch, runtimesDir); err != nil {
			fmt.Printf("    [ERROR] Failed to upgrade %s: %v\n", p.Repo, err)
			continue
		}
		updatedAny = true
	}

	if updatedAny {
		fmt.Println("\nRefreshing catalog.json...")
		_ = refreshAndSaveCatalog(buildCLIPackage(plan.TargetVersion, plan, nil))
	}
}

func ensureWindowsUserPath(dir string) error {
	ps := `$d = $env:UVM_BIN_DIR; $p = [Environment]::GetEnvironmentVariable('Path', 'User'); $parts = @(); if ($p) { $parts = $p -split ';' | Where-Object { $_ -ne '' } }; if ($parts -notcontains $d) { [Environment]::SetEnvironmentVariable('Path', (($parts + $d) -join ';'), 'User') }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	cmd.Env = append(os.Environ(), "UVM_BIN_DIR="+dir)
	return cmd.Run()
}
