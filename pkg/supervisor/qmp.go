package supervisor

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"
)

// QMPClient manages JSON-RPC communication with QEMU Monitor Protocol.
type QMPClient struct {
	network string
	address string
	timeout time.Duration
	dial    func(network, address string, timeout time.Duration) (net.Conn, error)
}

// NewQMPClient creates a client targeting a TCP host:port or unix socket path.
func NewQMPClient(address string) *QMPClient {
	network := "tcp"
	if strings.HasPrefix(address, "unix:") {
		network = "unix"
		address = strings.TrimPrefix(address, "unix:")
	} else if !strings.Contains(address, ":") || strings.ContainsAny(address, `/\`) {
		network = "unix"
	}
	return &QMPClient{
		network: network,
		address: address,
		timeout: 3 * time.Second,
		dial:    net.DialTimeout,
	}
}

// NewQMPClientWithNetwork creates a client with an explicit network transport ("tcp" or "unix").
func NewQMPClientWithNetwork(network, address string) *QMPClient {
	if network == "" {
		network = "tcp"
	}
	return &QMPClient{
		network: network,
		address: address,
		timeout: 3 * time.Second,
		dial:    net.DialTimeout,
	}
}

// VMStatus represents the status returned by query-status.
type VMStatus struct {
	Running    bool   `json:"running"`
	Status     string `json:"status"` // e.g. "running", "paused", "shutdown"
	Singlestep bool   `json:"singlestep"`
}

type qmpGreeting struct {
	QMP struct {
		Version struct {
			QEMU struct {
				Major int `json:"major"`
				Minor int `json:"minor"`
				Micro int `json:"micro"`
			} `json:"qemu"`
		} `json:"version"`
	} `json:"QMP"`
}

type qmpCommand struct {
	Execute string `json:"execute"`
}

type qmpResponse struct {
	Return json.RawMessage `json:"return"`
	Error  *struct {
		Class string `json:"class"`
		Desc  string `json:"desc"`
	} `json:"error"`
}

// ConnectAndHandshake establishes socket connection and enters command mode.
func (c *QMPClient) connect() (net.Conn, *bufio.Reader, error) {
	dialFn := c.dial
	if dialFn == nil {
		dialFn = net.DialTimeout
	}
	conn, err := dialFn(c.network, c.address, c.timeout)
	if err != nil {
		return nil, nil, fmt.Errorf("machine is offline or QMP socket unavailable: %w", err)
	}

	reader := bufio.NewReader(conn)

	// 1. Read greeting banner
	greetingLine, err := reader.ReadBytes('\n')
	if err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("failed to read QMP greeting: %w", err)
	}

	var greeting qmpGreeting
	if err := json.Unmarshal(greetingLine, &greeting); err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("invalid QMP greeting JSON: %w", err)
	}

	// 2. Enable capabilities handshake
	handshake := qmpCommand{Execute: "qmp_capabilities"}
	data, _ := json.Marshal(handshake)
	if _, err := conn.Write(append(data, '\n')); err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("failed to send qmp_capabilities: %w", err)
	}

	respLine, err := reader.ReadBytes('\n')
	if err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("failed to read qmp_capabilities response: %w", err)
	}

	var resp qmpResponse
	if err := json.Unmarshal(respLine, &resp); err != nil || resp.Error != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("QMP capabilities handshake rejected: %v", resp.Error)
	}

	return conn, reader, nil
}

// QueryStatus queries QEMU for current run status.
func (c *QMPClient) QueryStatus() (*VMStatus, error) {
	conn, reader, err := c.connect()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	cmd := qmpCommand{Execute: "query-status"}
	data, _ := json.Marshal(cmd)
	if _, err := conn.Write(append(data, '\n')); err != nil {
		return nil, err
	}

	respLine, err := reader.ReadBytes('\n')
	if err != nil {
		return nil, err
	}

	var resp qmpResponse
	if err := json.Unmarshal(respLine, &resp); err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("query-status error: %s", resp.Error.Desc)
	}

	var st VMStatus
	if err := json.Unmarshal(resp.Return, &st); err != nil {
		return nil, err
	}

	return &st, nil
}

// Powerdown sends ACPI power button event for graceful guest shutdown.
func (c *QMPClient) Powerdown() error {
	conn, reader, err := c.connect()
	if err != nil {
		return err
	}
	defer conn.Close()

	cmd := qmpCommand{Execute: "system_powerdown"}
	data, _ := json.Marshal(cmd)
	if _, err := conn.Write(append(data, '\n')); err != nil {
		return err
	}

	respLine, err := reader.ReadBytes('\n')
	if err != nil {
		return err
	}

	var resp qmpResponse
	if err := json.Unmarshal(respLine, &resp); err != nil {
		return err
	}
	if resp.Error != nil {
		return fmt.Errorf("powerdown error: %s", resp.Error.Desc)
	}

	return nil
}
