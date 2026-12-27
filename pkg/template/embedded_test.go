package template

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jetzed/uvm/pkg/compiler"
	"github.com/jetzed/uvm/pkg/config"
)

func TestEmbeddedMinimalIsAgnosticAndValid(t *testing.T) {
	raw := GetMinimal()
	if strings.TrimSpace(raw) == "" {
		t.Fatal("embedded minimal template is empty")
	}

	tmp := filepath.Join(t.TempDir(), "vm.yaml")
	if err := os.WriteFile(tmp, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadVMConfig(tmp)
	if err != nil {
		t.Fatalf("embedded sample-minimal.yaml failed LoadVMConfig: %v", err)
	}
	if cfg.Version != config.SchemaVersion {
		t.Errorf("expected schema version %q, got %q", config.SchemaVersion, cfg.Version)
	}
	profile, _, err := config.SelectDefaultProfile(cfg)
	if err != nil {
		t.Fatalf("embedded minimal template failed SelectDefaultProfile: %v", err)
	}
	for _, arg := range profile.Args {
		if strings.Contains(arg, "hostfwd=") {
			t.Errorf("expected zero hardcoded port forwards in minimal template (ADR-0005), got %q", arg)
		}
	}
	if _, err := compiler.Compile(profile); err != nil {
		t.Fatalf("embedded minimal template failed Compile: %v", err)
	}
}

func TestRenderMinimalSubstitutesAndValidates(t *testing.T) {
	rendered, err := RenderMinimal(RenderOptions{
		Name:           "dev-box",
		RuntimeFlavor:  "https://github.com/cmspam/winq-emu.git",
		RuntimeVersion: "v1.0.0",
		QMPPort:        44120,
	})
	if err != nil {
		t.Fatalf("RenderMinimal failed: %v", err)
	}

	tmp := filepath.Join(t.TempDir(), "vm.yaml")
	if err := os.WriteFile(tmp, []byte(rendered), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadVMConfig(tmp)
	if err != nil {
		t.Fatalf("rendered vm.yaml failed validation: %v\n%s", err, rendered)
	}
	profile, _, err := config.SelectDefaultProfile(cfg)
	if err != nil {
		t.Fatalf("SelectDefaultProfile failed: %v", err)
	}
	if cfg.Name != "dev-box" || profile.Runtime == nil || profile.Runtime.Flavor != "cmspam/winq-emu" || profile.Runtime.Version != "v1.0.0" {
		t.Errorf("unexpected rendered config: %+v profile=%+v", cfg, profile)
	}

	if _, err := RenderMinimal(RenderOptions{Name: "../bad"}); err == nil {
		t.Error("expected error for invalid machine name")
	}
	if _, err := RenderMinimal(RenderOptions{Name: "ok", RuntimeFlavor: "winq-emu"}); err == nil {
		t.Error("expected error for non-repo runtime flavor")
	}
	if _, err := RenderMinimal(RenderOptions{Name: "ok", RuntimeVersion: "../../evil"}); err == nil {
		t.Error("expected error for traversal runtime version")
	}

	// Verify QMP port and runtime.asset are properly substituted with valid indentation.
	renderedAsset, err := RenderMinimal(RenderOptions{
		Name:           "asset-vm",
		RuntimeFlavor:  "omacom/try-omarchy-windows",
		RuntimeVersion: "v1.0.0",
		RuntimeAsset:   "winq-emu-*-portable.zip",
		QMPPort:        44125,
	})
	if err != nil {
		t.Fatalf("RenderMinimal(asset) failed: %v", err)
	}
	tmpAsset := filepath.Join(t.TempDir(), "vm.yaml")
	if err := os.WriteFile(tmpAsset, []byte(renderedAsset), 0600); err != nil {
		t.Fatal(err)
	}
	cfgAsset, err := config.LoadVMConfig(tmpAsset)
	if err != nil {
		t.Fatalf("rendered asset vm.yaml failed validation: %v\n%s", err, renderedAsset)
	}
	profAsset, _, err := config.SelectDefaultProfile(cfgAsset)
	if err != nil {
		t.Fatalf("SelectDefaultProfile(asset) failed: %v", err)
	}
	if profAsset.Runtime == nil || profAsset.Runtime.Asset != "winq-emu-*-portable.zip" {
		t.Errorf("expected runtime.asset preserved, got %+v", profAsset.Runtime)
	}
	netType, addr, ok := config.ExtractQMPFromArgs(profAsset.Args)
	if !ok || netType != "tcp" || addr != "127.0.0.1:44125" {
		t.Errorf("expected QMP tcp:127.0.0.1:44125 in args, got (%q, %q, %v) from %v", netType, addr, ok, profAsset.Args)
	}
}

func TestDocsExamplesLoadAndCompile(t *testing.T) {
	for _, example := range []string{"linux.yaml", "windows.yaml"} {
		path := filepath.Join("..", "..", "docs", "examples", example)
		cfg, err := config.LoadVMConfig(path)
		if err != nil {
			t.Fatalf("failed to load %s: %v", path, err)
		}
		if cfg.Version != config.SchemaVersion {
			t.Errorf("%s expected schema version %q, got %q", example, config.SchemaVersion, cfg.Version)
		}
		profile, _, err := config.SelectDefaultProfile(cfg)
		if err != nil {
			t.Fatalf("%s failed SelectDefaultProfile: %v", example, err)
		}
		if _, err := compiler.Compile(profile); err != nil {
			t.Fatalf("failed to compile %s: %v", example, err)
		}
	}
}

func TestEmbeddedSchemaIsValidJSONAndMatchesV3(t *testing.T) {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(GetSchema()), &parsed); err != nil {
		t.Fatalf("GetSchema() returned invalid JSON: %v", err)
	}
	props, ok := parsed["properties"].(map[string]any)
	if !ok {
		t.Fatal("schema missing top-level properties object")
	}
	ver, _ := props["version"].(map[string]any)
	if ver["const"] != config.SchemaVersion {
		t.Errorf("schema version const %v does not match config.SchemaVersion %q", ver["const"], config.SchemaVersion)
	}
	if _, hasProfiles := props["profiles"]; !hasProfiles {
		t.Error("schema missing required 'profiles' property")
	}
}
