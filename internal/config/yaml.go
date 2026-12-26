package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v4"
)

// The node tag of a plain string scalar.
const tagString = "!!str"

var errMultipleDocs = errors.New("invalid YAML: expected a single document")

// decodeDocument reads path and returns its single YAML document's root
// node — an empty node for an empty file. Errors are unlocated: callers
// wrap them with the file path.
func decodeDocument(path string) (*yaml.Node, error) {
	text, err := os.ReadFile(path) //nolint:gosec // path is inside the config dir by construction
	if err != nil {
		return nil, fmt.Errorf("cannot read: %w", err)
	}

	var docs []yaml.Node

	if err := yaml.Load(text, &docs, yaml.WithAllDocuments()); err != nil {
		return nil, yamlError(err)
	}

	switch len(docs) {
	case 0:
		return &yaml.Node{}, nil
	case 1:
		if len(docs[0].Content) == 0 {
			return &yaml.Node{}, nil
		}

		return docs[0].Content[0], nil
	default:
		return nil, errMultipleDocs
	}
}

func isNull(n *yaml.Node) bool {
	return n == nil || n.Kind == 0 || n.Tag == "!!null"
}

// yamlError translates a yaml loading failure into a config error —
// syntax and construct errors keep their line information.
func yamlError(err error) error {
	loadErrors, found := errors.AsType[*yaml.LoadErrors](err)
	if found {
		msgs := make([]string, 0, len(loadErrors.Errors))
		for _, loadErr := range loadErrors.Errors {
			msgs = append(msgs, loadErrorMessages(loadErr)...)
		}

		return errorf("%s", strings.Join(msgs, "; "))
	}

	loadErr, found := errors.AsType[*yaml.LoadError](err)
	if found {
		return errorf("invalid YAML: line %d: %s", loadErr.Mark.Line, loadErr.Message)
	}

	return fmt.Errorf("invalid YAML: %w", err)
}

// loadErrorMessages formats one load error, unwrapping a nested decode
// failure to its own line and message.
func loadErrorMessages(loadErr *yaml.LoadError) []string {
	if inner, found := errors.AsType[*yaml.LoadErrors](loadErr.Unwrap()); found {
		msgs := make([]string, 0, len(inner.Errors))
		for _, nested := range inner.Errors {
			msgs = append(msgs, fmt.Sprintf("line %d: %s", nested.Mark.Line, nested.Message))
		}

		return msgs
	}

	return []string{fmt.Sprintf("line %d: %s", loadErr.Mark.Line, loadErr.Message)}
}
