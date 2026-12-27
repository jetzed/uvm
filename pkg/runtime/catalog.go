package runtime

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jetzed/uvm/pkg/config"
)

const (
	// CatalogSchemaVersion is the schema version of catalog.json (v2 unified packages model).
	CatalogSchemaVersion = 2
	// CatalogFileName is stored under PathsConfig.Cache (never inside user config).
	CatalogFileName = "catalog.json"
	// DefaultCatalogRefreshInterval defines the 7-day periodic staleness threshold.
	DefaultCatalogRefreshInterval = 7 * 24 * time.Hour
	// DefaultCatalogURL points to the repository's curated external catalog.
	// Override or disable it by setting catalog_urls in config.yaml (catalog_urls: []).
	DefaultCatalogURL = "https://raw.githubusercontent.com/jetzed/uvm/main/catalog/catalog.json"

	// PackageKindCLI identifies the UVM CLI binary itself.
	PackageKindCLI = "cli"
	// PackageKindRuntime identifies an emulator runtime repository.
	PackageKindRuntime = "runtime"

	// InstallModeReplace replaces the single active executable in place.
	InstallModeReplace = "replace"
	// InstallModeSideBySide keeps multiple installed versions side by side for per-VM pinning.
	InstallModeSideBySide = "side_by_side"
)

// CatalogAsset records a downloadable release archive discovered for a package.
type CatalogAsset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256,omitempty"`
}

// CatalogPackage holds unified remote release and local installation state for any package
// (either the UVM CLI itself or an emulator runtime).
type CatalogPackage struct {
	Repo              string         `json:"repo"`         // "owner/repo"
	Kind              string         `json:"kind"`         // "cli" | "runtime"
	InstallMode       string         `json:"install_mode"` // "replace" | "side_by_side"
	SourceURL         string         `json:"source_url,omitempty"`
	InstalledVersions []string       `json:"installed_versions,omitempty"`
	LatestTag         string         `json:"latest_tag,omitempty"`
	Assets            []CatalogAsset `json:"assets,omitempty"`
	UpdateAvailable   bool           `json:"update_available"`
	Error             string         `json:"error,omitempty"`
}

// Catalog is the unified cached catalog snapshot written by `uvm update`.
type Catalog struct {
	Schema              int              `json:"schema"`
	LastCheckedAt       string           `json:"last_checked_at"`
	RefreshIntervalDays int              `json:"refresh_interval_days"`
	Packages            []CatalogPackage `json:"packages"`
}

// RuntimePackages returns only packages with kind == "runtime".
func (c *Catalog) RuntimePackages() []CatalogPackage {
	if c == nil {
		return nil
	}
	var out []CatalogPackage
	for _, p := range c.Packages {
		if p.Kind == PackageKindRuntime {
			out = append(out, p)
		}
	}
	return out
}

// CatalogPath returns the cache path for catalog.json (OS cache when installed, <exeDir>/cache when portable).
func CatalogPath() string {
	return filepath.Join(config.GetStandardPaths().Cache, CatalogFileName)
}

// LoadCatalog reads catalog.json if present, returning (nil, nil) if absent.
func LoadCatalog(path string) (*Catalog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read catalog at %s: %w", path, err)
	}
	var cat Catalog
	if err := json.Unmarshal(data, &cat); err != nil {
		return nil, fmt.Errorf("failed to parse catalog at %s: %w", path, err)
	}
	return &cat, nil
}

// SaveCatalog writes catalog.json atomically into path.
func SaveCatalog(path string, cat *Catalog) error {
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cat, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), ".uvm-catalog-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// IsCatalogStale reports whether cat is nil, has an invalid timestamp, or is older than maxAge.
func IsCatalogStale(cat *Catalog, now time.Time, maxAge time.Duration) bool {
	if cat == nil || strings.TrimSpace(cat.LastCheckedAt) == "" {
		return true
	}
	checked, err := time.Parse(time.RFC3339, cat.LastCheckedAt)
	if err != nil {
		return true
	}
	if maxAge <= 0 {
		maxAge = DefaultCatalogRefreshInterval
	}
	return now.Sub(checked) > maxAge
}

// CatalogRefreshInput defines the repos, optional CLI package entry, and external catalog URLs to refresh.
type CatalogRefreshInput struct {
	Repos       []string
	CatalogURLs []string
	RuntimesDir string
	Arch        string
	CLIPackage  *CatalogPackage // Optional pre-checked CLI package entry (kind: "cli", install_mode: "replace")
}

type externalCatalogDoc struct {
	Schema   int `json:"schema"`
	Packages []struct {
		Repo        string `json:"repo"`
		Kind        string `json:"kind"`
		InstallMode string `json:"install_mode"`
	} `json:"packages"`
}

// RefreshCatalog queries GitHub Releases for all known runtime repos (plus optional external
// HTTPS catalog URLs) and merges them with locally installed 4-level versions and the optional CLI entry.
func RefreshCatalog(input CatalogRefreshInput) (*Catalog, error) {
	opts := defaultInstallerOptions()
	opts.runtimesBase = input.RuntimesDir
	return refreshCatalogWithOptions(input, opts)
}

func refreshCatalogWithOptions(input CatalogRefreshInput, opts installerOptions) (*Catalog, error) {
	if opts.apiBase == "" {
		opts.apiBase = githubAPIBase
	}
	if opts.client == nil {
		opts.client = defaultInstallerOptions().client
	}
	if opts.runtimesBase == "" {
		opts.runtimesBase = input.RuntimesDir
	}

	repoSet := make(map[string]bool)
	addRepo := func(raw string) {
		if owner, repo, err := config.ParseRepoFlavor(raw); err == nil {
			repoSet[owner+"/"+repo] = true
		}
	}

	for _, r := range input.Repos {
		addRepo(r)
	}

	// Discover installed runtimes directly from the 4-level store.
	installedByRepo := make(map[string][]string)
	for _, rt := range ListInstalledRuntimes(input.RuntimesDir, input.Arch) {
		key := rt.Owner + "/" + rt.Repo
		addRepo(key)
		installedByRepo[key] = appendUnique(installedByRepo[key], rt.Version)
	}

	// Fetch optional external HTTPS catalog lists (schema v2 packages[]).
	for _, u := range input.CatalogURLs {
		remoteRepos, err := fetchExternalCatalogRepos(opts, strings.TrimSpace(u))
		if err != nil {
			continue
		}
		for _, r := range remoteRepos {
			addRepo(r)
		}
	}

	repoNames := make([]string, 0, len(repoSet))
	for r := range repoSet {
		repoNames = append(repoNames, r)
	}
	sort.Strings(repoNames)

	apiBase := strings.TrimRight(opts.apiBase, "/")
	packages := make([]CatalogPackage, 0, len(repoNames)+1)

	if input.CLIPackage != nil {
		cli := *input.CLIPackage
		if cli.Kind == "" {
			cli.Kind = PackageKindCLI
		}
		if cli.InstallMode == "" {
			cli.InstallMode = InstallModeReplace
		}
		packages = append(packages, cli)
	}

	for _, full := range repoNames {
		owner, repo, err := config.ParseRepoFlavor(full)
		if err != nil {
			continue
		}
		installed := installedByRepo[full]
		sort.Strings(installed)

		entry := CatalogPackage{
			Repo:              full,
			Kind:              PackageKindRuntime,
			InstallMode:       InstallModeSideBySide,
			SourceURL:         fmt.Sprintf("https://github.com/%s/%s/releases", owner, repo),
			InstalledVersions: installed,
		}

		apiURL := fmt.Sprintf("%s/repos/%s/%s/releases/latest", apiBase, owner, repo)
		rel, err := fetchRelease(opts, apiURL)
		if err != nil {
			entry.Error = err.Error()
			packages = append(packages, entry)
			continue
		}

		entry.LatestTag = strings.TrimSpace(rel.TagName)
		for _, a := range rel.Assets {
			lower := strings.ToLower(a.Name)
			if !isSupportedRuntimeArchive(lower) || isExcludedArchiveName(lower) {
				continue
			}
			sum, _ := parseSHA256Hex(a.Digest)
			entry.Assets = append(entry.Assets, CatalogAsset{
				Name:   a.Name,
				Size:   a.Size,
				SHA256: sum,
			})
		}

		if entry.LatestTag != "" && len(installed) > 0 && !containsString(installed, entry.LatestTag) {
			entry.UpdateAvailable = true
		}
		packages = append(packages, entry)
	}

	return &Catalog{
		Schema:              CatalogSchemaVersion,
		LastCheckedAt:       time.Now().UTC().Format(time.RFC3339),
		RefreshIntervalDays: 7,
		Packages:            packages,
	}, nil
}

func fetchExternalCatalogRepos(opts installerOptions, url string) ([]string, error) {
	req, err := newGitHubRequest(opts, url, "application/json")
	if err != nil {
		return nil, err
	}
	resp, err := opts.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var doc externalCatalogDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxChecksumDocSize)).Decode(&doc); err != nil {
		return nil, err
	}
	var repos []string
	for _, pkg := range doc.Packages {
		if pkg.Kind == PackageKindCLI {
			continue
		}
		if strings.TrimSpace(pkg.Repo) != "" {
			repos = append(repos, pkg.Repo)
		}
	}
	return repos, nil
}

func appendUnique(list []string, item string) []string {
	if containsString(list, item) {
		return list
	}
	return append(list, item)
}

func containsString(list []string, item string) bool {
	for _, s := range list {
		if s == item {
			return true
		}
	}
	return false
}
