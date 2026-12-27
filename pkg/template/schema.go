package template

import _ "embed"

//go:embed vm.schema.json
var vmJSONSchema string

// GetSchema returns the canonical JSON Schema for vm.yaml schema v3.
func GetSchema() string {
	return vmJSONSchema
}
