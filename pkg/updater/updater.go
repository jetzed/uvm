package updater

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
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"strings"
	"time"
)

const (
	// DefaultRepo is the canonical upstream GitHub repository for UVM releases.
	DefaultRepo        = "jetzed/uvm"
	defaultAPIBase     = "https://api.github.com"
	maxDownloadBytes   = 256 << 20 // 256 MiB archive cap
	maxExtractedBytes  = 256 << 20 // 256 MiB binary cap
	maxChecksumDocSize = 1 << 20   // 1 MiB
)

var versionOutputRe = regexp.MustCompile(`\bversion\s+v?([0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)`)

// Action describes the planned update operation.
type Action string

// Update actions chosen by ResolvePlan.
const (
	ActionNoop           Action = "noop"
	ActionCopyLocal      Action = "copy-local"
	ActionDownloadGitHub Action = "download-github"
)

// Options configures a self-update check and execution.
type Options struct {
	Repo             string
	APIBase          string
	GOOS             string
	GOARCH           string
	CurrentExe       string
	CurrentVersion   string
	TargetExe        string // Optional explicit target binary for strict in-place self-upgrade (portable or installed)
	InstallDir       string
	InstalledVersion string // Optional pre-probed version override (primarily for tests)
	ProbeInstalled   func(installPath string) (string, error)
	Client           *http.Client
	RequireHTTPS     bool
}

// Plan holds the three-way version comparison result and the chosen action.
type Plan struct {
	Action           Action
	CurrentVersion   string
	InstalledVersion string
	LatestVersion    string
	TargetVersion    string
	InstallPath      string
	AssetName        string
	DownloadURL      string
	ExpectedSHA256   string
	Reason           string
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

func (o *Options) normalize() {
	if o.Repo == "" {
		o.Repo = DefaultRepo
	}
	if o.APIBase == "" {
		o.APIBase = defaultAPIBase
	}
	if o.GOOS == "" {
		o.GOOS = goruntime.GOOS
	}
	if o.GOARCH == "" {
		o.GOARCH = goruntime.GOARCH
	}
	if o.Client == nil {
		o.Client = defaultHTTPClient(o.RequireHTTPS)
	}
}

func defaultHTTPClient(requireHTTPS bool) *http.Client {
	return &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			if requireHTTPS && req.URL.Scheme != "https" {
				return fmt.Errorf("refusing redirect to non-HTTPS URL: %s", req.URL.String())
			}
			return nil
		},
	}
}

// BinaryName returns the platform executable filename ("uvm.exe" on Windows, "uvm" otherwise).
func BinaryName(goos string) string {
	if goos == "windows" {
		return "uvm.exe"
	}
	return "uvm"
}

// ResolvePlan compares the running executable, installed executable, and latest GitHub Release.
// Rules:
//   - If installed >= max(running, latest): noop.
//   - If running >= latest and (installed missing or running > installed): copy-local (no download).
//   - If latest > running and (installed missing or latest > installed): download-github (SHA-256 verified).
func ResolvePlan(opts Options) (*Plan, error) {
	opts.normalize()

	curVer, err := ParseSemVer(opts.CurrentVersion)
	if err != nil {
		return nil, fmt.Errorf("invalid running version %q: %w", opts.CurrentVersion, err)
	}

	installPath := filepath.Join(opts.InstallDir, BinaryName(opts.GOOS))
	if opts.TargetExe != "" {
		installPath = opts.TargetExe
	}
	CleanupStaleOld(installPath)

	apiURL := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(opts.APIBase, "/"), opts.Repo)
	rel, err := fetchRelease(opts, apiURL)
	if err != nil {
		return nil, err
	}
	latestVer, err := ParseSemVer(rel.TagName)
	if err != nil {
		return nil, fmt.Errorf("invalid latest GitHub release tag %q: %w", rel.TagName, err)
	}

	// Strict in-place mode: upgrade only TargetExe (portable updates itself; installed updates itself).
	if opts.TargetExe != "" {
		plan := &Plan{
			CurrentVersion:   curVer.Raw,
			InstalledVersion: curVer.Raw,
			LatestVersion:    latestVer.Raw,
			InstallPath:      installPath,
		}
		if curVer.Compare(latestVer) >= 0 {
			plan.Action = ActionNoop
			plan.TargetVersion = curVer.Raw
			plan.Reason = fmt.Sprintf("running version %s is already up to date (latest: %s)", curVer.Raw, latestVer.Raw)
			return plan, nil
		}
		asset, assetErr := pickReleaseAsset(rel.Assets, opts.GOOS, opts.GOARCH)
		if assetErr != nil {
			return nil, fmt.Errorf("release %s: %w", rel.TagName, assetErr)
		}
		sha, shaErr := resolveAssetSHA256(opts, rel.Assets, asset)
		if shaErr != nil {
			return nil, fmt.Errorf("refusing unverified update %s (%s): %w", rel.TagName, asset.Name, shaErr)
		}
		plan.Action = ActionDownloadGitHub
		plan.TargetVersion = latestVer.Raw
		plan.AssetName = asset.Name
		plan.DownloadURL = asset.BrowserDownloadURL
		plan.ExpectedSHA256 = sha
		plan.Reason = fmt.Sprintf("GitHub release %s is newer than running %s", latestVer.Raw, curVer.Raw)
		return plan, nil
	}

	installedRaw := strings.TrimSpace(opts.InstalledVersion)
	if installedRaw == "" {
		if opts.ProbeInstalled != nil {
			if v, probeErr := opts.ProbeInstalled(installPath); probeErr == nil {
				installedRaw = strings.TrimSpace(v)
			}
		} else {
			if v, probeErr := probeInstalledVersion(installPath); probeErr == nil {
				installedRaw = strings.TrimSpace(v)
			}
		}
	}

	var installedVer *SemVer
	if installedRaw != "" {
		parsed, parseErr := ParseSemVer(installedRaw)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid installed version %q: %w", installedRaw, parseErr)
		}
		installedVer = &parsed
	}

	plan := &Plan{
		CurrentVersion:   curVer.Raw,
		InstalledVersion: installedRaw,
		LatestVersion:    latestVer.Raw,
		InstallPath:      installPath,
	}

	// Best candidate version across running binary and GitHub latest.
	best := curVer
	bestIsRemote := false
	if latestVer.Compare(curVer) > 0 {
		best = latestVer
		bestIsRemote = true
	}

	if installedVer != nil && installedVer.Compare(best) >= 0 {
		plan.Action = ActionNoop
		plan.TargetVersion = installedVer.Raw
		plan.Reason = fmt.Sprintf("installed version %s is already up to date", installedVer.Raw)
		return plan, nil
	}

	if !bestIsRemote {
		if sameFilePath(opts.CurrentExe, installPath, opts.GOOS) {
			plan.Action = ActionNoop
			plan.TargetVersion = curVer.Raw
			plan.Reason = fmt.Sprintf("running from install path at version %s (already latest)", curVer.Raw)
			return plan, nil
		}
		plan.Action = ActionCopyLocal
		plan.TargetVersion = curVer.Raw
		if installedVer == nil {
			plan.Reason = fmt.Sprintf("running version %s matches/exceeds latest release %s; copying locally (no download)", curVer.Raw, latestVer.Raw)
		} else {
			plan.Reason = fmt.Sprintf("running version %s is newer than installed %s and >= latest release %s; copying locally (no download)", curVer.Raw, installedVer.Raw, latestVer.Raw)
		}
		return plan, nil
	}

	asset, err := pickReleaseAsset(rel.Assets, opts.GOOS, opts.GOARCH)
	if err != nil {
		return nil, fmt.Errorf("release %s: %w", rel.TagName, err)
	}
	sha, err := resolveAssetSHA256(opts, rel.Assets, asset)
	if err != nil {
		return nil, fmt.Errorf("refusing unverified update %s (%s): %w", rel.TagName, asset.Name, err)
	}

	plan.Action = ActionDownloadGitHub
	plan.TargetVersion = latestVer.Raw
	plan.AssetName = asset.Name
	plan.DownloadURL = asset.BrowserDownloadURL
	plan.ExpectedSHA256 = sha
	plan.Reason = fmt.Sprintf("GitHub release %s is newer than running %s", latestVer.Raw, curVer.Raw)
	return plan, nil
}

// Apply executes the resolved Plan atomically with zero leftover temporary files.
func Apply(opts Options, plan *Plan) error {
	opts.normalize()
	if plan == nil {
		return errors.New("update plan is nil")
	}
	CleanupStaleOld(plan.InstallPath)

	switch plan.Action {
	case ActionNoop:
		return nil
	case ActionCopyLocal:
		if opts.CurrentExe == "" {
			return errors.New("current executable path is empty")
		}
		return installBinaryAtomic(opts.CurrentExe, plan.InstallPath, opts.GOOS)
	case ActionDownloadGitHub:
		tmpDir, err := os.MkdirTemp("", "uvm-update-*")
		if err != nil {
			return fmt.Errorf("failed to create temp directory: %w", err)
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()

		archivePath := filepath.Join(tmpDir, filepath.Base(plan.AssetName))
		if err := downloadAndVerify(opts, plan.DownloadURL, archivePath, plan.ExpectedSHA256); err != nil {
			return err
		}
		extractedBin := filepath.Join(tmpDir, BinaryName(opts.GOOS))
		if err := extractBinary(archivePath, extractedBin, BinaryName(opts.GOOS)); err != nil {
			return err
		}
		return installBinaryAtomic(extractedBin, plan.InstallPath, opts.GOOS)
	default:
		return fmt.Errorf("unknown update action %q", plan.Action)
	}
}

// CleanupStaleOld removes any leftover ".old" binary from a previous Windows in-place update.
func CleanupStaleOld(installPath string) {
	if installPath == "" {
		return
	}
	oldPath := installPath + ".old"
	if _, err := os.Stat(oldPath); err == nil {
		_ = os.Remove(oldPath)
	}
}

func probeInstalledVersion(installPath string) (string, error) {
	if _, err := os.Stat(installPath); err != nil {
		return "", err
	}
	// Run `<installPath> version` directly without a shell.
	out, err := execVersion(installPath)
	if err != nil {
		return "", err
	}
	m := versionOutputRe.FindStringSubmatch(string(out))
	if len(m) < 2 {
		return "", fmt.Errorf("could not parse version output: %q", strings.TrimSpace(string(out)))
	}
	return m[1], nil
}

func fetchRelease(opts Options, apiURL string) (*ghRelease, error) {
	if opts.RequireHTTPS && !strings.HasPrefix(apiURL, "https://") {
		return nil, fmt.Errorf("refusing non-HTTPS URL: %s", apiURL)
	}
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "uvm-updater")

	resp, err := opts.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to query GitHub releases: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}
	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("failed to decode GitHub release JSON: %w", err)
	}
	return &rel, nil
}

func pickReleaseAsset(assets []ghAsset, goos, goarch string) (ghAsset, error) {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	suffix := fmt.Sprintf("-%s-%s%s", goos, goarch, ext)
	for _, a := range assets {
		name := strings.ToLower(a.Name)
		if strings.HasPrefix(name, "uvm-") && strings.HasSuffix(name, suffix) {
			return a, nil
		}
	}
	return ghAsset{}, fmt.Errorf("no matching release archive for %s/%s (expected *%s)", goos, goarch, suffix)
}

func resolveAssetSHA256(opts Options, assets []ghAsset, target ghAsset) (string, error) {
	if strings.HasPrefix(strings.ToLower(target.Digest), "sha256:") {
		sum := strings.ToLower(strings.TrimPrefix(target.Digest, "sha256:"))
		if len(sum) == 64 {
			if _, err := hex.DecodeString(sum); err == nil {
				return sum, nil
			}
		}
	}

	var sumAsset *ghAsset
	for i := range assets {
		upper := strings.ToUpper(assets[i].Name)
		if upper == "SHA256SUMS" || upper == "SHA256SUMS.TXT" {
			sumAsset = &assets[i]
			break
		}
	}
	if sumAsset == nil {
		return "", errors.New("no SHA-256 digest or SHA256SUMS asset found")
	}
	if opts.RequireHTTPS && !strings.HasPrefix(sumAsset.BrowserDownloadURL, "https://") {
		return "", fmt.Errorf("refusing non-HTTPS checksum URL: %s", sumAsset.BrowserDownloadURL)
	}

	req, err := http.NewRequest(http.MethodGet, sumAsset.BrowserDownloadURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := opts.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksum download returned HTTP %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(io.LimitReader(resp.Body, maxChecksumDocSize))
	wantName := strings.ToLower(target.Name)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		file := strings.ToLower(strings.TrimPrefix(fields[1], "*"))
		if file == wantName || path.Base(file) == wantName {
			sum := strings.ToLower(fields[0])
			if len(sum) == 64 {
				if _, err := hex.DecodeString(sum); err == nil {
					return sum, nil
				}
			}
		}
	}
	return "", fmt.Errorf("checksum for %s not found in %s", target.Name, sumAsset.Name)
}

func downloadAndVerify(opts Options, rawURL, destPath, expectedHex string) error {
	if opts.RequireHTTPS && !strings.HasPrefix(rawURL, "https://") {
		return fmt.Errorf("refusing non-HTTPS download URL: %s", rawURL)
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := opts.Client.Do(req)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600) //nolint:gosec // G304: destPath created inside private os.MkdirTemp dir
	if err != nil {
		return err
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxDownloadBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("failed writing download: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("failed closing download: %w", closeErr)
	}
	if written > maxDownloadBytes {
		return fmt.Errorf("archive exceeds max allowed size (%d bytes)", maxDownloadBytes)
	}

	gotHex := hex.EncodeToString(h.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(gotHex), []byte(strings.ToLower(expectedHex))) != 1 {
		return fmt.Errorf("SHA-256 checksum mismatch: expected %s, got %s", expectedHex, gotHex)
	}
	return nil
}

func extractBinary(archivePath, destPath, wantBase string) error {
	lower := strings.ToLower(archivePath)
	if strings.HasSuffix(lower, ".zip") {
		return extractFromZip(archivePath, destPath, wantBase)
	}
	if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		return extractFromTarGz(archivePath, destPath, wantBase)
	}
	return fmt.Errorf("unsupported archive format: %s", filepath.Base(archivePath))
}

func extractFromZip(zipPath, destPath, wantBase string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()

	for _, f := range zr.File {
		if strings.Contains(f.Name, "..") {
			return fmt.Errorf("refusing archive entry with traversal: %q", f.Name)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink entry in archive: %q", f.Name)
		}
		if f.FileInfo().IsDir() || !strings.EqualFold(path.Base(filepath.ToSlash(f.Name)), wantBase) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeExtractedBinary(destPath, rc)
		_ = rc.Close()
		return err
	}
	return fmt.Errorf("executable %q not found inside %s", wantBase, filepath.Base(zipPath))
}

func extractFromTarGz(tarPath, destPath, wantBase string) error {
	f, err := os.Open(tarPath) //nolint:gosec // G304: tarPath created inside private os.MkdirTemp dir
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gr.Close() }()

	tr := tar.NewReader(gr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if strings.Contains(hdr.Name, "..") {
			return fmt.Errorf("refusing archive entry with traversal: %q", hdr.Name)
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			return fmt.Errorf("refusing link entry in archive: %q", hdr.Name)
		}
		if hdr.Typeflag != tar.TypeReg || path.Base(hdr.Name) != wantBase {
			continue
		}
		return writeExtractedBinary(destPath, tr)
	}
	return fmt.Errorf("executable %q not found inside %s", wantBase, filepath.Base(tarPath))
}

func writeExtractedBinary(destPath string, r io.Reader) error {
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755) //nolint:gosec // G302/G304: extracted CLI binary must be executable
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(r, maxExtractedBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n > maxExtractedBytes {
		return fmt.Errorf("extracted binary exceeds max allowed size (%d bytes)", maxExtractedBytes)
	}
	return nil
}

func installBinaryAtomic(srcPath, destPath, goos string) error {
	destDir := filepath.Dir(destPath)
	if err := os.MkdirAll(destDir, 0750); err != nil {
		return fmt.Errorf("failed to create install directory %s: %w", destDir, err)
	}

	data, err := os.ReadFile(srcPath) //nolint:gosec // G304: controlled srcPath (running exe or verified temp extract)
	if err != nil {
		return fmt.Errorf("failed to read source binary: %w", err)
	}

	tmpFile, err := os.CreateTemp(destDir, ".uvm-update-*")
	if err != nil {
		return fmt.Errorf("failed to create staging file in %s: %w", destDir, err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Chmod(0755); err != nil { //nolint:gosec // G302: CLI binary must be executable
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}

	// On Windows, a running executable cannot be overwritten directly,
	// but it can be renamed aside before moving the new binary into place.
	if goos == "windows" {
		if _, err := os.Stat(destPath); err == nil {
			oldPath := destPath + ".old"
			_ = os.Remove(oldPath)
			if err := os.Rename(destPath, oldPath); err != nil {
				return fmt.Errorf("failed to move existing binary aside: %w", err)
			}
			if err := os.Rename(tmpPath, destPath); err != nil {
				_ = os.Rename(oldPath, destPath)
				return fmt.Errorf("failed to install new binary: %w", err)
			}
			cleanupTmp = false
			// Best-effort cleanup; succeeds immediately unless destPath was the running exe.
			_ = os.Remove(oldPath)
			return nil
		}
	}

	if err := os.Rename(tmpPath, destPath); err != nil {
		return fmt.Errorf("failed to install binary to %s: %w", destPath, err)
	}
	cleanupTmp = false
	return nil
}

func sameFilePath(a, b, goos string) bool {
	if a == "" || b == "" {
		return false
	}
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if goos == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}
