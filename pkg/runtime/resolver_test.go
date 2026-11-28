package runtime

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"uvm/pkg/config"
)

func TestAllocateFreePortInRangeAndCollectUsed(t *testing.T) {
	// Bind one port to verify allocator skips active host sockets
	occupiedLn, err := net.Listen("tcp", "127.0.0.1:44000")
	exclude := map[int]bool{44001: true}
	if err == nil {
		defer occupiedLn.Close()
	}

	port, err := AllocateFreePortInRange("127.0.0.1", 44000, 44005, exclude)
	if err != nil {
		t.Fatalf("AllocateFreePortInRange failed: %v", err)
	}
	if port < 44000 || port > 44005 {
		t.Errorf("allocated port %d out of range", port)
	}
	if port == 44001 {
		t.Errorf("allocated excluded port 44001")
	}
	if occupiedLn != nil && port == 44000 {
		t.Errorf("allocated currently bound port 44000")
	}

	// Verify CollectUsedQMPPorts reads registered machine configs
	machinesDir := t.TempDir()
	vmDir := filepath.Join(machinesDir, "box1")
	if err := os.MkdirAll(vmDir, 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	vmYAML := "name: box1\nqmp:\n  host: 127.0.0.1\n  port: 44123\n"
	if err := os.WriteFile(filepath.Join(vmDir, "vm.yaml"), []byte(vmYAML), 0644); err != nil {
		t.Fatalf("write vm.yaml failed: %v", err)
	}

	used := CollectUsedQMPPorts(machinesDir)
	if !used[44123] {
		t.Errorf("expected port 44123 to be recorded in CollectUsedQMPPorts, got %v", used)
	}
}

func TestResolveQMPEndpoint(t *testing.T) {
	cfgTCP := &config.VMConfig{QMP: config.QMPConfig{Host: "127.0.0.1", Port: 44010}}
	netType, addr, arg, err := ResolveQMPEndpoint(cfgTCP)
	if err != nil || netType != "tcp" || addr != "127.0.0.1:44010" || arg != "tcp:127.0.0.1:44010" {
		t.Errorf("unexpected TCP QMP endpoint resolution: (%s, %s, %s, %v)", netType, addr, arg, err)
	}

	cfgUnix := &config.VMConfig{QMP: config.QMPConfig{Socket: "/tmp/box.sock"}}
	netType, addr, arg, err = ResolveQMPEndpoint(cfgUnix)
	if err != nil || netType != "unix" || addr != "/tmp/box.sock" || arg != "unix:/tmp/box.sock" {
		t.Errorf("unexpected Unix QMP endpoint resolution: (%s, %s, %s, %v)", netType, addr, arg, err)
	}

	if _, _, _, err := ResolveQMPEndpoint(&config.VMConfig{}); err == nil {
		t.Errorf("expected error for empty QMPConfig")
	}
}
