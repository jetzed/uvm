package compiler

import (
	"fmt"
	"github.com/jetzed/uvm/pkg/config"
	"strings"
)

func compileNetwork(cfg *config.VMConfig) ([]string, error) {
	nicModel := cfg.Network.Model
	if nicModel == "" {
		nicModel = "virtio-net-pci"
	}

	switch cfg.Network.Mode {
	case "nat-portfwd":
		fwdStr := formatPortForwards(cfg.Network.Ports)
		netdev := "user,id=net0"
		if fwdStr != "" {
			netdev += "," + fwdStr
		}
		return []string{
			"-netdev", netdev,
			"-device", fmt.Sprintf("%s,netdev=net0", nicModel),
		}, nil

	case "nat":
		return []string{
			"-netdev", "user,id=net0",
			"-device", fmt.Sprintf("%s,netdev=net0", nicModel),
		}, nil

	case "isolated":
		fwdStr := formatPortForwards(cfg.Network.Ports)
		netdev := "user,id=net0,restrict=on"
		if fwdStr != "" {
			netdev += "," + fwdStr
		}
		return []string{
			"-netdev", netdev,
			"-device", fmt.Sprintf("%s,netdev=net0", nicModel),
		}, nil

	case "tap":
		return []string{
			"-netdev", fmt.Sprintf("tap,id=net0,ifname=%s", cfg.Network.TapInterface),
			"-device", fmt.Sprintf("%s,netdev=net0", nicModel),
		}, nil

	case "hyperv-switch":
		return []string{
			"-netdev", fmt.Sprintf("tap,id=net0,ifname=%s", cfg.Network.HyperVSwitch),
			"-device", fmt.Sprintf("%s,netdev=net0", nicModel),
		}, nil

	case "none", "":
		return nil, nil

	default:
		return nil, fmt.Errorf("unrecognized network mode: %s", cfg.Network.Mode)
	}
}

func formatPortForwards(ports []config.PortConfig) string {
	var list []string
	for _, p := range ports {
		proto := p.Protocol
		if proto == "" {
			proto = "tcp"
		}
		list = append(list, fmt.Sprintf("hostfwd=%s::%d-:%d", proto, p.Host, p.Guest))
	}
	return strings.Join(list, ",")
}
