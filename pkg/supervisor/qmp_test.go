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

func newMockPipeQMPClient(t *testing.T, sendAsyncEvent bool) *QMPClient {
	t.Helper()
	client := NewQMPClientWithNetwork("tcp", "127.0.0.1:44000")
	client.dial = func(network, address string, timeout time.Duration) (net.Conn, error) {
		clientConn, serverConn := net.Pipe()
		go func(c net.Conn) {
			defer func() { _ = c.Close() }()
			_, _ = c.Write([]byte(`{"QMP":{"version":{"qemu":{"major":9,"minor":1,"micro":0}},"capabilities":[]}}` + "\n"))
			scanner := bufio.NewScanner(c)
			for scanner.Scan() {
				var req qmpCommand
				if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
					return
				}
				if sendAsyncEvent {
					_, _ = c.Write([]byte(`{"event":"STOP","timestamp":{"seconds":1,"microseconds":0}}` + "\n"))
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
	for _, withEvents := range []bool{false, true} {
		client := newMockPipeQMPClient(t, withEvents)

		st, err := client.QueryStatus()
		if err != nil {
			t.Fatalf("withEvents=%v: QueryStatus failed: %v", withEvents, err)
		}
		if !st.Running || st.Status != "running" {
			t.Errorf("withEvents=%v: unexpected status: %+v", withEvents, st)
		}

		if err := client.Powerdown(); err != nil {
			t.Fatalf("withEvents=%v: Powerdown failed: %v", withEvents, err)
		}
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

func TestQMPClientReadDeadlineTimeout(t *testing.T) {
	client := NewQMPClientWithNetwork("tcp", "127.0.0.1:44000")
	client.timeout = 50 * time.Millisecond
	client.dial = func(network, address string, timeout time.Duration) (net.Conn, error) {
		clientConn, serverConn := net.Pipe()
		t.Cleanup(func() { _ = serverConn.Close() })
		return clientConn, nil
	}

	if _, err := client.QueryStatus(); err == nil || !strings.Contains(err.Error(), "greeting") {
		t.Errorf("expected timeout error reading QMP greeting, got: %v", err)
	}
}
