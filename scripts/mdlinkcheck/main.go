// Command mdlinkcheck validates relative local links across all tracked Markdown files.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var mdLinkPattern = regexp.MustCompile(`\[[^\]]*\]\(([^)#]+)(?:#[^)]*)?\)`)

func main() {
	repoRoot, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mdlinkcheck: failed to determine working directory: %v\n", err)
		os.Exit(2)
	}
	repoRoot, err = filepath.Abs(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mdlinkcheck: failed to resolve repo root: %v\n", err)
		os.Exit(2)
	}

	out, err := exec.Command("git", "ls-files", "*.md").Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mdlinkcheck: failed to list tracked markdown files: %v\n", err)
		os.Exit(2)
	}

	var broken []string
	for _, raw := range bytes.Split(out, []byte{'\n'}) {
		relFile := strings.TrimSpace(string(raw))
		if relFile == "" {
			continue
		}
		data, err := os.ReadFile(relFile) //nolint:gosec // G304: file path comes from git ls-files
		if err != nil {
			broken = append(broken, fmt.Sprintf("%s: unable to read (%v)", relFile, err))
			continue
		}
		dir := filepath.Dir(relFile)
		for _, m := range mdLinkPattern.FindAllSubmatch(data, -1) {
			target := strings.TrimSpace(string(m[1]))
			if target == "" ||
				strings.HasPrefix(target, "http://") ||
				strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "mailto:") ||
				strings.HasPrefix(target, "file://") {
				continue
			}
			resolved, absErr := filepath.Abs(filepath.Join(dir, filepath.FromSlash(target)))
			if absErr != nil {
				broken = append(broken, fmt.Sprintf("%s -> %s (invalid path)", relFile, target))
				continue
			}
			relToRoot, relErr := filepath.Rel(repoRoot, resolved)
			if relErr != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(os.PathSeparator)) {
				broken = append(broken, fmt.Sprintf("%s -> %s (escapes repository root)", relFile, target))
				continue
			}
			if _, err := os.Stat(resolved); err != nil { //nolint:gosec // G703: contained within repoRoot via filepath.Rel
				broken = append(broken, fmt.Sprintf("%s -> %s", relFile, target))
			}
		}
	}

	if len(broken) > 0 {
		fmt.Fprintln(os.Stderr, "Broken local Markdown links:")
		for _, b := range broken {
			fmt.Fprintln(os.Stderr, "  "+b)
		}
		os.Exit(1)
	}
	fmt.Println("markdown links OK")
}
