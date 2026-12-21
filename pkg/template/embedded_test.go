package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uvm/pkg/compiler"
	"uvm/pkg/config"
)

func TestEmbeddedMinimalIsAgnosticAndValid(t *testing.T) {
	raw := GetMinimal()
	if strings.TrimSpace(raw) == "" {
		t.Fatal("embedded minimal template is empty")
	}

	tmp := filepath.Join(t.TempDir(), "vm.yaml")
	if err := os.WriteFile(tmp, []byte(raw), 0644); err != nil {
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
	if err := os.WriteFile(tmp, []byte(rendered), 0644); err != nil {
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
