// Package directive validates directive envelopes and dispatches each
// type to its kind parser — `file` is the only kind so far.
package directive

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive/file"
)

// Directive types known to the schema but landing in a later version.
var reservedTypes = []string{"package", "dconf"} //nolint:gochecknoglobals // read-only lookup table

// Directive is a parsed directive — the unit of the expected
// configuration. The `type` key discriminates; File carries the parsed
// payload when Type is "file". Envelope keys like `when` live on the
// directive itself, never inside the kind.
type Directive struct {
	// When is the raw envelope condition — parsed by the when ticket.
	When *yaml.Node
	// Type discriminates the kind.
	Type string
	// File is the parsed `type: file` payload — nil for other types.
	File *file.File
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

// Parse validates one directive's envelope and kind arguments. Errors
// name the group, the directive index and the offending key.
func Parse(group string, index int, raw *yaml.Node) (*Directive, error) {
	if raw.Kind != yaml.MappingNode {
		return nil, &parseError{group, index, "expected a map of 'type' plus arguments"}
	}

	parsed := &Directive{}
	args := map[string]*yaml.Node{}

	dtype, err := scanEnvelope(group, index, raw, parsed, args)
	if err != nil {
		return nil, err
	}

	if dtype == "" {
		return nil, &parseError{group, index, "missing required 'type'"}
	}

	parsed.Type = dtype

	if parsed.File, err = parseKind(group, index, dtype, args); err != nil {
		return nil, err
	}

	return parsed, nil
}

// scanEnvelope reads the map's pairs into the directive: `type` and
// `when` are envelope keys, everything else lands in args.
func scanEnvelope(
	group string, index int, raw *yaml.Node, parsed *Directive, args map[string]*yaml.Node,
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
			args[key.Value] = value
		}
	}

	return dtype, nil
}

// parseKind validates the type and parses its arguments.
func parseKind(
	group string, index int, dtype string, args map[string]*yaml.Node,
) (*file.File, error) {
	switch {
	case dtype == "file":
		parsed, err := file.Parse(args)
		if err != nil {
			return nil, &parseError{group, index, err.Error()}
		}

		return parsed, nil
	case slices.Contains(reservedTypes, dtype):
		return nil, &parseError{
			group, index,
			fmt.Sprintf("directive type '%s' is not implemented in this version", dtype),
		}
	default:
		return nil, &parseError{group, index, fmt.Sprintf("unknown directive type '%s'", dtype)}
	}
}
