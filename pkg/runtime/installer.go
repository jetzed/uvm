package runtime

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	githubAPIBase      = "https://api.github.com"
	maxArchiveBytes    = 8 << 30 // 8 GiB compressed download cap
	maxExtractedBytes  = 8 << 30 // 8 GiB total extracted cap (zip-bomb defense)
	maxArchiveEntries  = 50000
	maxChecksumDocSize = 1 << 20 // 1 MiB
)

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"` // GitHub API format: "sha256:<64-hex>"
}

type installerOptions struct {
	apiBase      string
	runtimesBase string
	client       *http.Client
	requireHTTPS bool
}

func defaultInstallerOptions() installerOptions {
	client := &http.Client{
		Timeout: 10 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing redirect to non-HTTPS URL: %s", req.URL.String())
			}
			return nil
		},
	}
	return installerOptions{
		apiBase:      githubAPIBase,
		runtimesBase: config.GetStandardPaths().Runtimes,
		client:       client,
		requireHTTPS: true,
	}
}

// EnsureRuntime resolves the runtime strictly from runtime.executable or
// <runtimes>/<owner>/<repo>/<version>/<asset-stem>, downloading and SHA-256-verifying
// the portable .zip, .tar.gz, or .tgz archive from GitHub Releases when absent locally.
func EnsureRuntime(cfg *config.VMConfig) (*Environment, error) {
	return ensureRuntimeWithOptions(cfg, defaultInstallerOptions())
}

// EnsureRuntimeWithBase behaves like EnsureRuntime using an explicit runtimes store directory
// (supporting portable --runtime-dir layouts without touching OS standard folders).
func EnsureRuntimeWithBase(cfg *config.VMConfig, runtimesBase string) (*Environment, error) {
	opts := defaultInstallerOptions()
	opts.runtimesBase = runtimesBase
	return ensureRuntimeWithOptions(cfg, opts)
}

func ensureRuntimeWithOptions(cfg *config.VMConfig, opts installerOptions) (*Environment, error) {
	if cfg.Runtime.Executable != "" {
		return resolveEnvironmentIn(cfg, opts.runtimesBase)
	}

	ver := strings.TrimSpace(cfg.Runtime.Version)
	if ver == "" {
		ver = "latest"
	}
	if ver != "latest" {
		if env, err := resolveEnvironmentIn(cfg, opts.runtimesBase); err == nil {
			return env, nil
		}
	}

	owner, repo, err := config.ParseRepoFlavor(cfg.Runtime.Flavor)
	if err != nil {
		return nil, err
	}
	if err := config.ValidatePathSegment("version", ver); err != nil {
		return nil, err
	}

	apiBase := strings.TrimRight(opts.apiBase, "/")
	apiURL := fmt.Sprintf("%s/repos/%s/%s/releases/tags/%s", apiBase, owner, repo, ver)
	if ver == "latest" {
		apiURL = fmt.Sprintf("%s/repos/%s/%s/releases/latest", apiBase, owner, repo)
	}

	fmt.Printf("Runtime %s/%s@%s not found locally. Checking %s ...\n", owner, repo, ver, apiURL)

	rel, err := fetchRelease(opts, apiURL)
	if err != nil {
		return nil, err
	}

	resolvedVer := ver
	if ver == "latest" {
		resolvedVer = strings.TrimSpace(rel.TagName)
		if resolvedVer == "" {
			return nil, fmt.Errorf("GitHub release for %s/%s returned an empty tag_name", owner, repo)
		}
		if err := config.ValidatePathSegment("version", resolvedVer); err != nil {
			return nil, fmt.Errorf("invalid release tag %q from GitHub: %w", resolvedVer, err)
		}
		resolvedCfg := *cfg
		resolvedCfg.Runtime.Version = resolvedVer
		if env, err := resolveEnvironmentIn(&resolvedCfg, opts.runtimesBase); err == nil {
			return env, nil
		}
	}

	asset, err := pickArchiveAsset(rel.Assets, cfg.Runtime.Asset)
	if err != nil {
		return nil, fmt.Errorf("failed to select runtime archive in %s/%s@%s: %w", owner, repo, rel.TagName, err)
	}

	targetDir, err := ResolveRuntimeAssetDir(opts.runtimesBase, cfg.Runtime.Flavor, resolvedVer, asset.Name)
	if err != nil {
		return nil, err
	}

	expectedSHA, err := resolveAssetSHA256(opts, rel.Assets, asset)
	if err != nil {
		return nil, fmt.Errorf("refusing unverified runtime download for %s/%s@%s (%s): %w",
			owner, repo, rel.TagName, asset.Name, err)
	}

	// Deduplicate across releases when an identical archive SHA-256 is already installed locally.
	if existingDir, existingEnv, found := FindInstalledBySHA256(opts.runtimesBase, owner, repo, expectedSHA, cfg.Machine.Arch); found {
		fmt.Printf("Reusing identical runtime %s/%s from %s (matching SHA-256) — skipping download.\n",
			owner, repo, existingDir)
		return existingEnv, nil
	}

	fmt.Printf("Downloading %s (%d bytes)...\n", asset.Name, asset.Size)
	tmpArchive, err := downloadAndVerifySHA256(opts, asset.BrowserDownloadURL, asset.Name, expectedSHA)
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(tmpArchive) }()

	parentDir := filepath.Dir(targetDir)
	if err := os.MkdirAll(parentDir, 0750); err != nil {
		return nil, err
	}
	tmpDir, err := os.MkdirTemp(parentDir, ".uvm-runtime-*")
	if err != nil {
		return nil, err
	}
	if err := extractArchive(tmpArchive, tmpDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, fmt.Errorf("failed to extract %s: %w", asset.Name, err)
	}
	if err := WriteRuntimeMeta(tmpDir, Meta{
		Owner:       owner,
		Repo:        repo,
		Version:     resolvedVer,
		Asset:       asset.Name,
		SHA256:      expectedSHA,
		InstalledAt: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, fmt.Errorf("failed to write runtime metadata: %w", err)
	}

	if err := atomicReplaceDir(tmpDir, targetDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, fmt.Errorf("failed to finalize runtime directory: %w", err)
	}

	finalCfg := *cfg
	finalCfg.Runtime.Version = resolvedVer
	return resolveEnvironmentIn(&finalCfg, opts.runtimesBase)
}

func newGitHubRequest(opts installerOptions, url string, accept string) (*http.Request, error) {
	if opts.requireHTTPS && !strings.HasPrefix(url, "https://") {
		return nil, fmt.Errorf("refusing non-HTTPS URL: %s", url)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "uvm-cli")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if strings.Contains(accept, "github") {
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	return req, nil
}

func fetchRelease(opts installerOptions, apiURL string) (*ghRelease, error) {
	req, err := newGitHubRequest(opts, apiURL, "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	resp, err := opts.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to query GitHub release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub release query failed (%s): HTTP %d", apiURL, resp.StatusCode)
	}

	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("failed to decode GitHub release JSON: %w", err)
	}
	return &rel, nil
}

func isExcludedArchiveName(lowerName string) bool {
	stem := strings.ToLower(AssetStem(lowerName))
	for _, marker := range []string{"-source", "_source", ".source", "-sources", "_sources", "-src", "_src", "-debug", "_debug", "-symbols", "_symbols"} {
		if strings.HasSuffix(stem, marker) || strings.Contains(stem, marker+"-") || strings.Contains(stem, marker+"_") {
			return true
		}
	}
	return false
}

func assetNames(assets []ghAsset) string {
	names := make([]string, 0, len(assets))
	for _, a := range assets {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

func pickArchiveAsset(assets []ghAsset, pattern string) (ghAsset, error) {
	pat := strings.TrimSpace(pattern)
	if pat != "" {
		lowerPat := strings.ToLower(pat)
		var matches []ghAsset
		for _, a := range assets {
			lowerName := strings.ToLower(a.Name)
			if lowerName == lowerPat {
				return a, nil
			}
			if ok, err := path.Match(lowerPat, lowerName); err == nil && ok {
				matches = append(matches, a)
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) == 0 {
			return ghAsset{}, fmt.Errorf("no release asset matched runtime.asset %q (available: %s)", pat, assetNames(assets))
		}
		return ghAsset{}, fmt.Errorf("multiple release assets matched runtime.asset %q (%s); refine the pattern", pat, assetNames(matches))
	}

	var candidates []ghAsset
	for _, a := range assets {
		lower := strings.ToLower(a.Name)
		if !isSupportedRuntimeArchive(lower) || isExcludedArchiveName(lower) {
			continue
		}
		candidates = append(candidates, a)
	}
	if len(candidates) == 0 {
		return ghAsset{}, fmt.Errorf("no supported runtime archive (.zip, .tar.gz, .tgz) found (available: %s)", assetNames(assets))
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}

	var portable []ghAsset
	for _, a := range candidates {
		if strings.Contains(strings.ToLower(a.Name), "portable") {
			portable = append(portable, a)
		}
	}
	if len(portable) == 1 {
		return portable[0], nil
	}
	return ghAsset{}, fmt.Errorf("multiple candidate runtime archives found (%s); set runtime.asset in vm.yaml to choose one explicitly", assetNames(candidates))
}

func parseSHA256Hex(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "sha256:")
	if len(s) != 64 {
		return "", false
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", false
	}
	return s, true
}

func resolveAssetSHA256(opts installerOptions, assets []ghAsset, target ghAsset) (string, error) {
	if target.Digest != "" {
		if hexSum, ok := parseSHA256Hex(target.Digest); ok {
			return hexSum, nil
		}
		return "", fmt.Errorf("unsupported or invalid asset digest %q", target.Digest)
	}

	sidecarNames := map[string]bool{
		strings.ToLower(target.Name + ".sha256"): true,
		"sha256sums":                             true,
		"sha256sums.txt":                         true,
		"checksums.txt":                          true,
	}
	for _, a := range assets {
		if !sidecarNames[strings.ToLower(a.Name)] {
			continue
		}
		sum, err := fetchChecksumFromAsset(opts, a.BrowserDownloadURL, target.Name)
		if err == nil && sum != "" {
			return sum, nil
		}
	}

	return "", errors.New("no SHA-256 digest found in release asset metadata or checksum sidecar file")
}

func fetchChecksumFromAsset(opts installerOptions, url, assetName string) (string, error) {
	req, err := newGitHubRequest(opts, url, "application/octet-stream")
	if err != nil {
		return "", err
	}
	resp, err := opts.client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksum download failed (%s): HTTP %d", url, resp.StatusCode)
	}

	scanner := bufio.NewScanner(io.LimitReader(resp.Body, maxChecksumDocSize))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 1 {
			if hexSum, ok := parseSHA256Hex(fields[0]); ok {
				return hexSum, nil
			}
			continue
		}
		if len(fields) >= 2 {
			fileField := strings.TrimPrefix(fields[1], "*")
			if fileField == assetName || filepath.Base(fileField) == assetName {
				if hexSum, ok := parseSHA256Hex(fields[0]); ok {
					return hexSum, nil
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksum entry for %q not found", assetName)
}

func archiveTempPattern(assetName string) string {
	lower := strings.ToLower(strings.TrimSpace(assetName))
	switch {
	case strings.HasSuffix(lower, ".tar.gz"):
		return "uvm-runtime-*.tar.gz"
	case strings.HasSuffix(lower, ".tgz"):
		return "uvm-runtime-*.tgz"
	default:
		return "uvm-runtime-*.zip"
	}
}

func downloadAndVerifySHA256(opts installerOptions, url, assetName, expectedSHA256 string) (string, error) {
	req, err := newGitHubRequest(opts, url, "application/octet-stream")
	if err != nil {
		return "", err
	}
	resp, err := opts.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed (%s): HTTP %d", url, resp.StatusCode)
	}

	f, err := os.CreateTemp("", archiveTempPattern(assetName))
	if err != nil {
		return "", err
	}
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxArchiveBytes+1)
	written, err := io.Copy(io.MultiWriter(f, hasher), limited)
	if err != nil {
		cleanup()
		return "", err
	}
	if written > maxArchiveBytes {
		cleanup()
		return "", fmt.Errorf("download exceeds maximum allowed archive size (%d bytes)", maxArchiveBytes)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}

	actual := hex.EncodeToString(hasher.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(actual), []byte(strings.ToLower(expectedSHA256))) != 1 {
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("SHA-256 checksum mismatch: expected %s, got %s", expectedSHA256, actual)
	}

	return f.Name(), nil
}

func atomicReplaceDir(tmpDir, targetDir string) error {
	var backupDir string
	if _, err := os.Stat(targetDir); err == nil {
		backupDir = fmt.Sprintf("%s.bak.%d", targetDir, time.Now().UnixNano())
		if err := os.Rename(targetDir, backupDir); err != nil {
			return fmt.Errorf("failed to move existing runtime to backup: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	if err := os.Rename(tmpDir, targetDir); err != nil {
		if backupDir != "" {
			if rbErr := os.Rename(backupDir, targetDir); rbErr != nil {
				return fmt.Errorf("swap failed (%w) and rollback failed (%v)", err, rbErr)
			}
		}
		return err
	}

	if backupDir != "" {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}

func extractArchive(archivePath, destDir string) error {
	lower := strings.ToLower(archivePath)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return extractZip(archivePath, destDir)
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return extractTarGz(archivePath, destDir)
	default:
		return fmt.Errorf("unsupported runtime archive format: %s (supported: .zip, .tar.gz, .tgz)", filepath.Base(archivePath))
	}
}

func extractTarGz(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gzr.Close() }()

	destAbs, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destAbs, 0750); err != nil {
		return err
	}

	tr := tar.NewReader(gzr)
	var entries int
	var totalExtracted int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		entries++
		if entries > maxArchiveEntries {
			return fmt.Errorf("archive contains too many entries (%d > %d)", entries, maxArchiveEntries)
		}

		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			return fmt.Errorf("refusing link entry in runtime archive: %s", hdr.Name)
		}
		if hdr.Typeflag != tar.TypeDir && hdr.Typeflag != tar.TypeReg {
			return fmt.Errorf("refusing unsupported tar entry type (%d) in runtime archive: %s", hdr.Typeflag, hdr.Name)
		}
		if filepath.IsAbs(hdr.Name) {
			return fmt.Errorf("refusing absolute path in runtime archive: %s", hdr.Name)
		}

		target := filepath.Join(destAbs, filepath.FromSlash(hdr.Name)) //nolint:gosec // G305: containment checked below via filepath.Rel
		targetAbs, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(destAbs, targetAbs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("invalid archive path escaping destination: %s", hdr.Name)
		}

		if hdr.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(targetAbs, 0750); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(targetAbs), 0750); err != nil {
			return err
		}

		out, err := os.OpenFile(targetAbs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, hdr.FileInfo().Mode().Perm())
		if err != nil {
			return err
		}

		remaining := maxExtractedBytes - totalExtracted
		n, copyErr := io.Copy(out, io.LimitReader(tr, remaining+1))
		closeErr := out.Close()
		totalExtracted += n

		if copyErr != nil {
			return copyErr
		}
		if totalExtracted > maxExtractedBytes {
			return fmt.Errorf("archive extraction exceeds maximum allowed size (%d bytes)", maxExtractedBytes)
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func extractZip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	if len(r.File) > maxArchiveEntries {
		return fmt.Errorf("archive contains too many entries (%d > %d)", len(r.File), maxArchiveEntries)
	}

	destAbs, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destAbs, 0750); err != nil {
		return err
	}

	var totalExtracted int64
	for _, f := range r.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink entry in runtime archive: %s", f.Name)
		}
		if filepath.IsAbs(f.Name) {
			return fmt.Errorf("refusing absolute path in runtime archive: %s", f.Name)
		}

		target := filepath.Join(destAbs, f.Name) //nolint:gosec // G305: contained check enforced below via filepath.Rel
		targetAbs, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(destAbs, targetAbs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("invalid zip path escaping destination: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(targetAbs, 0750); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(targetAbs), 0750); err != nil {
			return err
		}

		in, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(targetAbs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode().Perm())
		if err != nil {
			_ = in.Close()
			return err
		}

		remaining := maxExtractedBytes - totalExtracted
		n, copyErr := io.Copy(out, io.LimitReader(in, remaining+1))
		closeOutErr := out.Close()
		closeInErr := in.Close()
		totalExtracted += n

		if copyErr != nil {
			return copyErr
		}
		if totalExtracted > maxExtractedBytes {
			return fmt.Errorf("archive extraction exceeds maximum allowed size (%d bytes)", maxExtractedBytes)
		}
		if closeOutErr != nil {
			return closeOutErr
		}
		if closeInErr != nil {
			return closeInErr
		}
	}
	return nil
}
