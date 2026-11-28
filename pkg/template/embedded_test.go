package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uvm/pkg/compiler"
	"uvm/pkg/config"
)

func TestSampleTemplateValidAndNoDefaultSerial(t *testing.T) {
	raw := GetSample()
	if len(raw) == 0 {
		t.Fatal("GetSample returned empty content")
	}

	rendered := strings.ReplaceAll(string(raw), `name: "sample-vm"`, `name: "ci-box"`)
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "vm.yaml")
	if err := os.WriteFile(cfgPath, []byte(rendered), 0644); err != nil {
		t.Fatalf("failed to write sample vm.yaml: %v", err)
	}

	cfg, err := config.LoadVMConfig(cfgPath)
	if err != nil {
		t.Fatalf("sample.yaml failed LoadVMConfig validation: %v", err)
	}
	if cfg.Name != "ci-box" {
		t.Errorf("expected name ci-box, got %s", cfg.Name)
	}
	if cfg.Logging.Enabled {
		t.Errorf("expected logging.enabled to be false by default in sample.yaml")
	}
	if cfg.QMP.Port != 44000 {
		t.Errorf("expected default sample QMP port 44000, got %d", cfg.QMP.Port)
	}

	args, err := compiler.Compile(cfg, "", "")
	if err != nil {
		t.Fatalf("sample.yaml failed compiler.Compile: %v", err)
	}
	cmdStr := strings.Join(args, " ")
	if strings.Contains(cmdStr, "-serial") {
		t.Errorf("sample.yaml has logging disabled, should not emit -serial flag: %s", cmdStr)
	}
	if !strings.Contains(cmdStr, "-qmp tcp:127.0.0.1:44000,server,nowait") {
		t.Errorf("expected sample QMP flag in compiled args: %s", cmdStr)
	}
}
