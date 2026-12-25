package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"go.yaml.in/yaml/v4"
)

// The node tag of a plain string scalar — a map key must be one.
const tagString = "!!str"

var errMultipleDocs = errors.New("invalid YAML: expected a single document")

// parseYAML decodes a single-document YAML file into its root node — a
// null node for an empty file. Multi-document input is an error:
// yaml.Unmarshal would silently keep only the first.
func parseYAML(text []byte) (*yaml.Node, error) {
	var doc yaml.Node

	dec := yaml.NewDecoder(bytes.NewReader(text))

	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}, nil
		}

		return nil, fmt.Errorf("invalid YAML: %w", err)
	}

	var extra yaml.Node

	switch err := dec.Decode(&extra); {
	case err == nil:
		return nil, errMultipleDocs
	case !errors.Is(err, io.EOF):
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}

	if len(doc.Content) == 0 {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}, nil
	}

	return doc.Content[0], nil
}

func isNull(n *yaml.Node) bool {
	return n == nil || n.Tag == "!!null"
}

// parseFile reads and single-doc-parses a YAML file.
func parseFile(path string) (*yaml.Node, error) {
	text, err := os.ReadFile(path) //nolint:gosec // path is inside the config dir by construction
	if err != nil {
		return nil, at(path, err)
	}

	root, err := parseYAML(text)
	if err != nil {
		return nil, at(path, err)
	}

	return root, nil
}
