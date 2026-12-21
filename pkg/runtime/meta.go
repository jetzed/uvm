package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const metaFileName = ".uvm-meta.json"

// RuntimeMeta records provenance for an installed runtime directory so manual folder
// moves or deletions never drift from a central index, and identical SHA-256 archives
// across releases are reused without re-downloading.
type RuntimeMeta struct {
	Owner       string `json:"owner"`
	Repo        string `json:"repo"`
	Version     string `json:"version"`
	Asset       string `json:"asset"`
	SHA256      string `json:"sha256"`
	InstalledAt string `json:"installed_at"`
}

// InstalledRuntime describes a discovered runtime directory under runtimesBase.
type InstalledRuntime struct {
	Owner   string
	Repo    string
	Version string
	Dir     string
	Meta    *RuntimeMeta
	Env     *Environment
}

// WriteRuntimeMeta writes .uvm-meta.json inside runtimeDir.
func WriteRuntimeMeta(runtimeDir string, meta RuntimeMeta) error {
	meta.SHA256 = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(meta.SHA256), "sha256:"))
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(runtimeDir, metaFileName), data, 0644)
}

// ReadRuntimeMeta reads .uvm-meta.json inside runtimeDir, returning (nil, nil) if absent.
func ReadRuntimeMeta(runtimeDir string) (*RuntimeMeta, error) {
	data, err := os.ReadFile(filepath.Join(runtimeDir, metaFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var m RuntimeMeta
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	m.SHA256 = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(m.SHA256), "sha256:"))
	return &m, nil
}

// FindInstalledBySHA256 scans <runtimesBase>/<owner>/<repo>/*/.uvm-meta.json for an
// existing runtime matching sha256Hex that contains a QEMU binary for arch.
func FindInstalledBySHA256(runtimesBase, owner, repo, sha256Hex, arch string) (string, *Environment, bool) {
	want := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(sha256Hex), "sha256:"))
	if want == "" {
		return "", nil, false
	}
	repoDir := filepath.Join(runtimesBase, owner, repo)
	entries, err := os.ReadDir(repoDir)
	if err != nil {
		return "", nil, false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		rtDir := filepath.Join(repoDir, entry.Name())
		meta, err := ReadRuntimeMeta(rtDir)
		if err != nil || meta == nil || meta.SHA256 != want {
			continue
		}
		if env := findQemuEnvInDir(rtDir, arch); env != nil {
			return rtDir, env, true
		}
	}
	return "", nil, false
}

// ListInstalledRuntimes discovers all valid 3-level isolated runtimes under runtimesBase
// containing a QEMU binary for arch.
func ListInstalledRuntimes(runtimesBase, arch string) []InstalledRuntime {
	var found []InstalledRuntime
	owners, err := os.ReadDir(runtimesBase)
	if err != nil {
		return found
	}
	for _, owner := range owners {
		if !owner.IsDir() {
			continue
		}
		ownerDir := filepath.Join(runtimesBase, owner.Name())
		repos, err := os.ReadDir(ownerDir)
		if err != nil {
			continue
		}
		for _, repo := range repos {
			if !repo.IsDir() {
				continue
			}
			repoDir := filepath.Join(ownerDir, repo.Name())
			versions, err := os.ReadDir(repoDir)
			if err != nil {
				continue
			}
			for _, ver := range versions {
				if !ver.IsDir() {
					continue
				}
				rtDir := filepath.Join(repoDir, ver.Name())
				env := findQemuEnvInDir(rtDir, arch)
				if env == nil {
					continue
				}
				meta, _ := ReadRuntimeMeta(rtDir)
				found = append(found, InstalledRuntime{
					Owner:   owner.Name(),
					Repo:    repo.Name(),
					Version: ver.Name(),
					Dir:     rtDir,
					Meta:    meta,
					Env:     env,
				})
			}
		}
	}
	return found
}
