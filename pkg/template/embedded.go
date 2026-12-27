package template

import (
	_ "embed"
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"strconv"
	"strings"
)

//go:embed sample-minimal.yaml
var minimalTemplate string

// PlaceholderFlavor is the default unconfigured runtime.flavor value written into
// newly scaffolded vm.yaml files when --runtime is not supplied.
const PlaceholderFlavor = "owner/repo"

// GetMinimal returns the single embedded, OS-agnostic fallback vm.yaml template (ADR-0001).
func GetMinimal() string {
	return minimalTemplate
}

// RenderOptions supplies explicit values substituted into the embedded minimal template.
type RenderOptions struct {
	Name           string
	RuntimeFlavor  string
	RuntimeVersion string
	RuntimeAsset   string
	QMPPort        int
}

// RenderMinimal renders the embedded fallback template with validated machine identity,
// optional runtime override, and allocated QMP port without hardcoding OS or service presets.
func RenderMinimal(opts RenderOptions) (string, error) {
	if err := config.ValidateMachineName(opts.Name); err != nil {
		return "", err
	}

	flavor := strings.TrimSpace(opts.RuntimeFlavor)
	if flavor == "" {
		flavor = PlaceholderFlavor
	} else {
		owner, repo, err := config.ParseRepoFlavor(flavor)
		if err != nil {
			return "", err
		}
		flavor = owner + "/" + repo
	}

	version := strings.TrimSpace(opts.RuntimeVersion)
	if version == "" {
		version = "latest"
	} else if err := config.ValidatePathSegment("version", version); err != nil {
		return "", err
	}

	asset := strings.TrimSpace(opts.RuntimeAsset)
	if err := config.ValidateAssetPattern(asset); err != nil {
		return "", err
	}

	qmpPort := opts.QMPPort
	if qmpPort == 0 {
		qmpPort = 44000
	}
	if qmpPort < 1 || qmpPort > 65535 {
		return "", fmt.Errorf("invalid QMP port %d (must be 1-65535)", qmpPort)
	}

	out := minimalTemplate
	out = strings.Replace(out, `name: "my-vm"`, fmt.Sprintf(`name: %q`, opts.Name), 1)
	out = strings.Replace(out, `flavor: "owner/repo"`, fmt.Sprintf(`flavor: %q`, flavor), 1)
	if asset != "" {
		out = strings.Replace(out, `      version: "latest"`, fmt.Sprintf("      version: %q\n      asset: %q", version, asset), 1)
	} else {
		out = strings.Replace(out, `      version: "latest"`, fmt.Sprintf(`      version: %q`, version), 1)
	}
	out = strings.Replace(out, `127.0.0.1:44000`, "127.0.0.1:"+strconv.Itoa(qmpPort), 1)
	return out, nil
}
