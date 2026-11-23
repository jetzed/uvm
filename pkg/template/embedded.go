package template

import (
	_ "embed"
)

//go:embed sample-minimal.yaml
var minimalSampleYAML []byte

// GetMinimalSample returns the embedded offline sample template.
func GetMinimalSample() []byte {
	return minimalSampleYAML
}
