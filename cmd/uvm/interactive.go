package main

import (
	"bufio"
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"github.com/jetzed/uvm/pkg/runtime"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

func isTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

type runtimeChoice struct {
	label    string
	baseDir  string
	exec     string
	flavor   string
	ver      string
	asset    string
	download bool
	custom   bool
}

// selectRuntimeInteractive lets a TTY user explicitly pick a VM-local runtime,
// shared-store runtime, cached catalog download, system PATH QEMU binary, or custom input.
// It never writes vm.yaml unless the user explicitly confirms.
func selectRuntimeInteractive(
	cfg *config.VMConfig,
	cfgFile string,
	sharedBase string,
	vmLocalBase string,
	in io.Reader,
	out io.Writer,
) (*runtime.Environment, config.RuntimeConfig, bool, error) {
	var choices []runtimeChoice

	if vmLocalBase != "" {
		for _, rt := range runtime.ListInstalledRuntimes(vmLocalBase, cfg.Machine.Arch) {
			assetLabel := rt.AssetStem
			if rt.Meta != nil && rt.Meta.Asset != "" {
				assetLabel = rt.Meta.Asset
			}
			choices = append(choices, runtimeChoice{
				label:   fmt.Sprintf("[VM-local] %s/%s@%s (%s)", rt.Owner, rt.Repo, rt.Version, assetLabel),
				baseDir: vmLocalBase,
				exec:    rt.Env.QemuExe,
				flavor:  rt.Owner + "/" + rt.Repo,
				ver:     rt.Version,
				asset:   assetLabel,
			})
		}
	}

	for _, rt := range runtime.ListInstalledRuntimes(sharedBase, cfg.Machine.Arch) {
		assetLabel := rt.AssetStem
		if rt.Meta != nil && rt.Meta.Asset != "" {
			assetLabel = rt.Meta.Asset
		}
		choices = append(choices, runtimeChoice{
			label:   fmt.Sprintf("[installed] %s/%s@%s (%s)", rt.Owner, rt.Repo, rt.Version, assetLabel),
			baseDir: sharedBase,
			exec:    rt.Env.QemuExe,
			flavor:  rt.Owner + "/" + rt.Repo,
			ver:     rt.Version,
			asset:   assetLabel,
		})
	}

	if cat, err := runtime.LoadCatalog(runtime.CatalogPath()); err == nil && cat != nil {
		if runtime.IsCatalogStale(cat, time.Now().UTC(), runtime.DefaultCatalogRefreshInterval) {
			_, _ = fmt.Fprintf(out, "\n[INFO] Runtime catalog cache is older than 7 days (last checked: %s). Run 'uvm runtime update' to refresh.\n", cat.LastCheckedAt)
		}
		for _, r := range cat.Repos {
			if r.LatestTag == "" || r.Error != "" {
				continue
			}
			tagLabel := "download"
			if r.UpdateAvailable {
				tagLabel = "update available"
			} else if len(r.InstalledVersions) > 0 {
				continue
			}
			choices = append(choices, runtimeChoice{
				label:    fmt.Sprintf("[catalog: %s] %s@%s", tagLabel, r.Repo, r.LatestTag),
				flavor:   r.Repo,
				ver:      r.LatestTag,
				download: true,
			})
		}
	}

	for _, p := range runtime.FindSystemQEMUs(cfg.Machine.Arch) {
		choices = append(choices, runtimeChoice{
			label: "[system PATH - host-managed] " + p,
			exec:  p,
		})
	}

	choices = append(choices, runtimeChoice{
		label:  "Enter custom executable path or GitHub repo (owner/repo[@tag])",
		custom: true,
	})

	_, _ = fmt.Fprintln(out, "\nNo matching runtime is ready for this VM. Choose one for this run:")
	for i, c := range choices {
		_, _ = fmt.Fprintf(out, "  [%d] %s\n", i+1, c.label)
	}
	_, _ = fmt.Fprint(out, "Select option (or press Enter to cancel): ")

	reader := bufio.NewReader(in)
	line, _ := reader.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, config.RuntimeConfig{}, false, fmt.Errorf("runtime selection cancelled")
	}

	idx, err := strconv.Atoi(line)
	if err != nil || idx < 1 || idx > len(choices) {
		return nil, config.RuntimeConfig{}, false, fmt.Errorf("invalid selection %q", line)
	}

	chosen := choices[idx-1]
	var selectedRT config.RuntimeConfig
	var env *runtime.Environment

	promptInstallDest := func() string {
		if vmLocalBase == "" || filepath.Clean(vmLocalBase) == filepath.Clean(sharedBase) {
			return sharedBase
		}
		_, _ = fmt.Fprintf(out, "Install destination:\n  [1] Shared store (%s) [default]\n  [2] Inside this VM (%s)\nChoose destination [1]: ", sharedBase, vmLocalBase)
		destLine, _ := reader.ReadString('\n')
		if strings.TrimSpace(destLine) == "2" {
			return vmLocalBase
		}
		return sharedBase
	}

	if chosen.custom {
		_, _ = fmt.Fprint(out, "Enter executable path or owner/repo[@tag]: ")
		customIn, _ := reader.ReadString('\n')
		customIn = strings.Trim(strings.TrimSpace(customIn), `"`)
		if customIn == "" {
			return nil, config.RuntimeConfig{}, false, fmt.Errorf("empty runtime input")
		}
		if fi, statErr := os.Stat(customIn); statErr == nil && !fi.IsDir() {
			selectedRT = config.RuntimeConfig{Executable: customIn}
			tmpCfg := *cfg
			tmpCfg.Runtime = selectedRT
			env, err = runtime.ResolveEnvironmentIn(&tmpCfg, sharedBase)
			if err != nil {
				return nil, config.RuntimeConfig{}, false, err
			}
		} else {
			repoPart, tagPart := customIn, "latest"
			if at := strings.LastIndex(customIn, "@"); at > 0 {
				repoPart = customIn[:at]
				tagPart = customIn[at+1:]
			}
			owner, repo, parseErr := config.ParseRepoFlavor(repoPart)
			if parseErr != nil {
				return nil, config.RuntimeConfig{}, false, fmt.Errorf("input is neither an existing file nor a valid owner/repo[@tag]: %w", parseErr)
			}
			if verErr := config.ValidatePathSegment("version", tagPart); verErr != nil {
				return nil, config.RuntimeConfig{}, false, verErr
			}
			destBase := promptInstallDest()
			selectedRT = config.RuntimeConfig{Flavor: owner + "/" + repo, Version: tagPart}
			tmpCfg := *cfg
			tmpCfg.Runtime = selectedRT
			env, err = runtime.EnsureRuntimeWithBase(&tmpCfg, destBase)
			if err != nil {
				return nil, config.RuntimeConfig{}, false, err
			}
		}
	} else if chosen.download {
		destBase := promptInstallDest()
		selectedRT = config.RuntimeConfig{Flavor: chosen.flavor, Version: chosen.ver}
		tmpCfg := *cfg
		tmpCfg.Runtime = selectedRT
		env, err = runtime.EnsureRuntimeWithBase(&tmpCfg, destBase)
		if err != nil {
			return nil, config.RuntimeConfig{}, false, err
		}
	} else {
		resolveBase := sharedBase
		if chosen.baseDir != "" {
			resolveBase = chosen.baseDir
		}
		if chosen.flavor != "" && chosen.ver != "" {
			selectedRT = config.RuntimeConfig{Flavor: chosen.flavor, Version: chosen.ver, Asset: chosen.asset}
		} else {
			selectedRT = config.RuntimeConfig{Executable: chosen.exec}
		}
		tmpCfg := *cfg
		tmpCfg.Runtime = selectedRT
		env, err = runtime.ResolveEnvironmentIn(&tmpCfg, resolveBase)
		if err != nil {
			return nil, config.RuntimeConfig{}, false, err
		}
	}

	save := false
	if cfgFile != "" {
		_, _ = fmt.Fprintf(out, "Save this runtime selection to %s? [y/N]: ", cfgFile)
		ans, _ := reader.ReadString('\n')
		ans = strings.ToLower(strings.TrimSpace(ans))
		save = ans == "y" || ans == "yes"
	}

	return env, selectedRT, save, nil
}

// updateVMConfigRuntime replaces only the runtime mapping inside vm.yaml using yaml.Node
// so unrelated keys and comments are preserved.
func updateVMConfigRuntime(cfgFile string, rt config.RuntimeConfig) error {
	data, err := os.ReadFile(cfgFile) //nolint:gosec // G703: updating user-specified vm.yaml path
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("unexpected YAML structure in %s", cfgFile)
	}

	root := doc.Content[0]
	rtNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	addKV := func(k, v string) {
		if v == "" {
			return
		}
		rtNode.Content = append(rtNode.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v, Style: yaml.DoubleQuotedStyle},
		)
	}
	if rt.Executable != "" {
		addKV("executable", rt.Executable)
	} else {
		addKV("flavor", rt.Flavor)
		addKV("version", rt.Version)
		addKV("asset", rt.Asset)
	}

	replaced := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "runtime" {
			root.Content[i+1] = rtNode
			replaced = true
			break
		}
	}
	if !replaced {
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "runtime"},
			rtNode,
		)
	}

	var buf strings.Builder
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	return os.WriteFile(cfgFile, []byte(buf.String()), 0600) //nolint:gosec // G703: updating user-specified vm.yaml path after explicit confirmation
}
