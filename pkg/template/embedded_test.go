package template

import (
	"encoding/json"
	"github.com/jetzed/uvm/pkg/compiler"
	"github.com/jetzed/uvm/pkg/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if len(cfg.Network.Ports) != 0 {
		t.Errorf("expected zero hardcoded ports in minimal template (ADR-0005), got %+v", cfg.Network.Ports)
	}
	if _, err := compiler.Compile(cfg, "/opt/qemu/share", "tcp:127.0.0.1:44000"); err != nil {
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
	if cfg.Name != "dev-box" || cfg.Runtime.Flavor != "cmspam/winq-emu" || cfg.Runtime.Version != "v1.0.0" || cfg.QMP.Port != 44120 {
		t.Errorf("unexpected rendered config: %+v", cfg)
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
		if _, err := compiler.Compile(cfg, "/opt/qemu/share", "tcp:127.0.0.1:44000"); err != nil {
			t.Fatalf("failed to compile %s: %v", path, err)
		}
	}
}

func TestEmbeddedSchemaIsValidJSONAndMatchesV2(t *testing.T) {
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
	rt, _ := props["runtime"].(map[string]any)
	rtProps, _ := rt["properties"].(map[string]any)
	if _, hasAsset := rtProps["asset"]; !hasAsset {
		t.Errorf("schema runtime.properties missing optional 'asset' field")
	}
}

func TestRenderMinimalSupportsRuntimeAsset(t *testing.T) {
	rendered, err := RenderMinimal(RenderOptions{
		Name:           "asset-vm",
		RuntimeFlavor:  "omacom/try-omarchy-windows",
		RuntimeVersion: "v1.0.0",
		RuntimeAsset:   "winq-emu-*-portable.zip",
		QMPPort:        44125,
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
		t.Fatalf("LoadVMConfig failed: %v\n%s", err, rendered)
	}
	if cfg.Runtime.Asset != "winq-emu-*-portable.zip" {
		t.Errorf("expected runtime.asset preserved, got %q", cfg.Runtime.Asset)
	}
}
