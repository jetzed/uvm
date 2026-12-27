package compiler

import (
	"fmt"
	"strings"

	"github.com/jetzed/uvm/pkg/config"
)

// Compile expands a resolved profile's raw QEMU args into an argv slice.
// Each YAML entry may contain a flag and its value (e.g. "-smp 8,sockets=1")
// or a single standalone token.
func Compile(profile *config.ProfileConfig) ([]string, error) {
	if profile == nil {
		return nil, fmt.Errorf("profile cannot be nil")
	}
	var argv []string
	for _, entry := range profile.Args {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		argv = append(argv, config.SplitArg(entry)...)
	}
	return argv, nil
}
