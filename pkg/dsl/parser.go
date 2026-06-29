package dsl

import (
	"encoding/json"

	"gopkg.in/yaml.v3"
)

// ParseWorkflow parses a YAML or JSON workflow definition, validates it against
// the DWOSM DSL specification, and returns an executable DAG.
//
// format may be "yaml", "yml", "json", or "" (auto-detect from content).
func ParseWorkflow(data []byte, format string) (*DAG, error) {
	var wf WorkflowDefinition
	if err := decodeWorkflow(data, format, &wf); err != nil {
		return nil, &ParseError{Cause: err}
	}

	if err := validateSchema(&wf); err != nil {
		return nil, err
	}
	if err := validateSemantics(&wf); err != nil {
		return nil, err
	}

	return buildDAG(&wf), nil
}

func decodeWorkflow(data []byte, format string, wf *WorkflowDefinition) error {
	switch normalizeFormat(format, data) {
	case "json":
		return json.Unmarshal(data, wf)
	default:
		return yaml.Unmarshal(data, wf)
	}
}

func normalizeFormat(format string, data []byte) string {
	switch format {
	case "json":
		return "json"
	case "yaml", "yml":
		return "yaml"
	}
	trimmed := trimLeadingSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		return "json"
	}
	return "yaml"
}

func trimLeadingSpace(data []byte) []byte {
	i := 0
	for i < len(data) {
		switch data[i] {
		case ' ', '\t', '\r', '\n':
			i++
		default:
			return data[i:]
		}
	}
	return data[i:]
}
