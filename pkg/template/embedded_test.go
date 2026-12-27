package template

import (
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
}
