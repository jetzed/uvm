package main

import (
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"github.com/jetzed/uvm/pkg/runtime"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"
)

func handleRuntime(args []string) {
	if len(args) == 0 {
		printRuntimeHelp()
		os.Exit(1)
	}

	switch args[0] {
	case "update":
		handleRuntimeUpdate()
	case "list":
		handleRuntimeList()
	case "help", "--help", "-h":
		printRuntimeHelp()
	default:
		fmt.Printf("Unknown runtime subcommand '%s'. Run 'uvm runtime help' for usage.\n", args[0])
		os.Exit(1)
	}
}

func printRuntimeHelp() {
	fmt.Println(`Usage: uvm runtime <command>

COMMANDS:
  update    Refresh catalog.json from known repos (installed, VM configs, config.yaml)
  list      Show cached catalog status (installed, updates available, downloadable archives)`)
}

func collectKnownRuntimeRepos(paths config.PathsConfig, userCfg *config.UserConfig) []string {
	var repos []string
	if userCfg != nil {
		if userCfg.DefaultRuntime.Flavor != "" {
			repos = append(repos, userCfg.DefaultRuntime.Flavor)
		}
		repos = append(repos, userCfg.RuntimeSources...)
	}

	entries, err := os.ReadDir(paths.Machines)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			cfgPath, findErr := config.FindVMConfig(filepath.Join(paths.Machines, e.Name()))
			if findErr != nil {
				continue
			}
			if cfg, loadErr := config.LoadVMConfigRaw(cfgPath); loadErr == nil {
				for _, p := range cfg.Profiles {
					if p.Runtime != nil && p.Runtime.Flavor != "" {
						repos = append(repos, p.Runtime.Flavor)
					}
				}
			}
		}
	}
	return repos
}

func hostQEMUArch() string {
	if goruntime.GOARCH == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}

func handleRuntimeUpdate() {
	if cat := refreshAndSaveCatalog(nil); cat == nil {
		os.Exit(1)
	}
}

func refreshAndSaveCatalog(cliPkg *runtime.CatalogPackage) *runtime.Catalog {
	paths := config.GetStandardPaths()
	userCfg, err := config.LoadUserConfig(config.GetUserConfigPath())
	if err != nil {
		fmt.Printf("[WARN] Ignoring user config: %v\n", err)
	}

	catalogURLs := []string{runtime.DefaultCatalogURL}
	if userCfg != nil && userCfg.CatalogURLs != nil {
		catalogURLs = *userCfg.CatalogURLs
	}

	repos := collectKnownRuntimeRepos(paths, userCfg)
	fmt.Println("Refreshing catalog...")
	cat, err := runtime.RefreshCatalog(runtime.CatalogRefreshInput{
		Repos:       repos,
		CatalogURLs: catalogURLs,
		RuntimesDir: paths.Runtimes,
		Arch:        hostQEMUArch(),
		CLIPackage:  cliPkg,
	})
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		return nil
	}

	catPath := runtime.CatalogPath()
	if err := runtime.SaveCatalog(catPath, cat); err != nil {
		fmt.Printf("[ERROR] Failed to save catalog cache: %v\n", err)
		return nil
	}

	fmt.Printf("Saved catalog (%d package(s)) to: %s\n", len(cat.Packages), catPath)
	printCatalogSummary(cat)
	return cat
}

func handleRuntimeList() {
	catPath := runtime.CatalogPath()
	cat, err := runtime.LoadCatalog(catPath)
	if err != nil {
		fmt.Printf("[ERROR] %v\n", err)
		os.Exit(1)
	}

	if cat == nil {
		fmt.Printf("No runtime catalog cache found at %s\n", catPath)
		fmt.Println("Run 'uvm runtime update' to populate it from installed runtimes, VM configs, and config.yaml.")
		return
	}

	if runtime.IsCatalogStale(cat, time.Now().UTC(), runtime.DefaultCatalogRefreshInterval) {
		fmt.Printf("[INFO] Runtime catalog is older than 7 days (last checked: %s). Run 'uvm runtime update' to refresh.\n\n", cat.LastCheckedAt)
	} else {
		fmt.Printf("Runtime catalog (last checked: %s | refresh interval: %d days)\n\n", cat.LastCheckedAt, cat.RefreshIntervalDays)
	}

	printCatalogSummary(cat)
}

func printCatalogSummary(cat *runtime.Catalog) {
	runtimes := cat.RuntimePackages()
	if len(runtimes) == 0 {
		fmt.Println("  (No runtime repositories discovered yet. Configure runtime_sources in config.yaml or create a VM.)")
		return
	}

	for _, r := range runtimes {
		status := "available"
		if len(r.InstalledVersions) > 0 {
			if r.UpdateAvailable {
				status = "update available"
			} else {
				status = "installed"
			}
		}
		if r.Error != "" {
			status = "check failed"
		}
		fmt.Printf("  • %s [%s]\n", r.Repo, status)
		if len(r.InstalledVersions) > 0 {
			fmt.Printf("      Installed : %s\n", strings.Join(r.InstalledVersions, ", "))
		}
		if r.LatestTag != "" {
			fmt.Printf("      Latest    : %s\n", r.LatestTag)
		}
		if len(r.Assets) > 0 {
			var names []string
			for _, a := range r.Assets {
				names = append(names, a.Name)
			}
			fmt.Printf("      Assets    : %s\n", strings.Join(names, ", "))
		}
		if r.Error != "" {
			fmt.Printf("      Error     : %s\n", r.Error)
		}
	}
}
