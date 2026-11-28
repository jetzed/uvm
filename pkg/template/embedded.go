package template

import (
	_ "embed"
)

//go:embed sample.yaml
var sampleYAML []byte

// GetSample returns the embedded offline sample template.
func GetSample() []byte {
	return sampleYAML
}

// GetMinimalSample is an alias for backward compatibility.
func GetMinimalSample() []byte {
	return sampleYAML
}
