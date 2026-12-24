// Package directive validates directive envelopes: the `type` key
// discriminates the kind, `when` is collected raw for the when ticket.
// Kind parsing lands per directive — `file` is next.
package directive

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v4"
)

// Directive types known to the schema but landing in a later version.
var reservedTypes = []string{"package", "dconf"} //nolint:gochecknoglobals // read-only lookup table

// Directive is a parsed directive — the unit of the expected
// configuration. The `type` key discriminates; Args carries that type's
// raw arguments for the kind's parser (the file ticket). Envelope keys
// like `when` live on the directive itself, never inside Args.
type Directive struct {
	// When is the raw envelope condition — parsed by the when ticket.
	When *yaml.Node
	// Type discriminates the kind.
	Type string
	// Args are the type-specific arguments — `type`/`when` removed.
	Args map[string]*yaml.Node
}

// parseError locates a malformed directive — group name and list index —
// to build self-explanatory error messages; config adds the path prefix.
type parseError struct {
	group string
	index int
	msg   string
}

func (e *parseError) Error() string {
	return fmt.Sprintf("group '%s', directive #%d: %s", e.group, e.index, e.msg)
}

// Parse validates one directive's envelope. Errors name the group, the
// directive index and the offending key.
func Parse(group string, index int, raw *yaml.Node) (*Directive, error) {
	errf := func(format string, args ...any) error {
		return &parseError{group, index, fmt.Sprintf(format, args...)}
	}

	if raw.Kind != yaml.MappingNode {
		return nil, errf("expected a map of 'type' plus arguments")
	}

	parsed := &Directive{Args: map[string]*yaml.Node{}}

	dtype, err := scanEnvelope(group, index, raw, parsed)
	if err != nil {
		return nil, err
	}

	if dtype == "" {
		return nil, errf("missing required 'type'")
	}

	if err := checkType(group, index, dtype); err != nil {
		return nil, err
	}

	parsed.Type = dtype

	return parsed, nil
}

// scanEnvelope reads the map's pairs into the directive: `type` and
// `when` are envelope keys, everything else lands in Args.
func scanEnvelope(
	group string, index int, raw *yaml.Node, parsed *Directive,
) (string, error) {
	var dtype string

	for i := 0; i < len(raw.Content); i += 2 {
		key, value := raw.Content[i], raw.Content[i+1]
		if key.Tag != "!!str" {
			return "", &parseError{group, index, "non-string key"}
		}

		switch key.Value {
		case "type":
			if value.Tag != "!!str" {
				return "", &parseError{group, index, "'type' must be a string"}
			}

			dtype = value.Value
		case "when":
			parsed.When = value
		default:
			parsed.Args[key.Value] = value
		}
	}

	return dtype, nil
}

// checkType rejects reserved and unknown directive types — `file` is the
// only kind whose args are validated, in its own ticket.
func checkType(group string, index int, dtype string) error {
	switch {
	case dtype == "file":
		return nil
	case slices.Contains(reservedTypes, dtype):
		return &parseError{
			group, index,
			fmt.Sprintf("directive type '%s' is not implemented in this version", dtype),
		}
	default:
		return &parseError{group, index, fmt.Sprintf("unknown directive type '%s'", dtype)}
	}
}
