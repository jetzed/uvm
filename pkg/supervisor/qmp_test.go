package supervisor

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func newMockPipeQMPClient(t *testing.T) *QMPClient {
	t.Helper()
	client := NewQMPClientWithNetwork("tcp", "127.0.0.1:44000")
	client.dial = func(network, address string, timeout time.Duration) (net.Conn, error) {
		clientConn, serverConn := net.Pipe()
		go func(c net.Conn) {
			defer c.Close()
			_, _ = c.Write([]byte(`{"QMP":{"version":{"qemu":{"major":9,"minor":1,"micro":0}},"capabilities":[]}}` + "\n"))
			scanner := bufio.NewScanner(c)
			for scanner.Scan() {
				var req qmpCommand
				if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
					return
				}
				switch req.Execute {
				case "qmp_capabilities", "system_powerdown":
					_, _ = c.Write([]byte(`{"return":{}}` + "\n"))
				case "query-status":
					_, _ = c.Write([]byte(`{"return":{"running":true,"singlestep":false,"status":"running"}}` + "\n"))
				default:
					_, _ = c.Write([]byte(`{"error":{"class":"CommandNotFound","desc":"unknown command"}}` + "\n"))
				}
			}
		}(serverConn)
		return clientConn, nil
	}
	return client
}

func TestQMPClientQueryStatusAndPowerdown(t *testing.T) {
	client := newMockPipeQMPClient(t)

	st, err := client.QueryStatus()
	if err != nil {
		t.Fatalf("QueryStatus failed: %v", err)
	}
	if !st.Running || st.Status != "running" {
		t.Errorf("unexpected status: %+v", st)
	}

	if err := client.Powerdown(); err != nil {
		t.Fatalf("Powerdown failed: %v", err)
	}
}

func TestQMPClientOfflineError(t *testing.T) {
	client := NewQMPClient("127.0.0.1:44000")
	client.dial = func(network, address string, timeout time.Duration) (net.Conn, error) {
		return nil, fmt.Errorf("connection refused")
	}

	_, err := client.QueryStatus()
	if err == nil || !strings.Contains(err.Error(), "offline") {
		t.Errorf("expected offline QMP error, got: %v", err)
	}
}
