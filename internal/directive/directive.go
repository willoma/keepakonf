// Package directive validates directive envelopes and dispatches each
// type to its kind parser — `file` is the only kind so far.
package directive

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v4"
)

// Directive types known to the schema but landing in a later version.
var reservedTypes = []string{"package", "dconf"} //nolint:gochecknoglobals // read-only lookup table

// Env is the context a directive's kind needs to check or apply it.
// Fields grow with the tickets that need them.
type Env struct {
	// Home is the target user's home directory.
	Home string
}

// Kind is a directive's type-specific payload.
type Kind interface {
	Check(env Env) Verdict
	Apply(env Env) error
}

// Verdict is the outcome of checking one directive against the live
// system. The variants land with the check engine ticket.
type Verdict struct{}

// Drift describes what differs between the expected configuration and
// the live system. The shape lands with the check engine ticket.
type Drift struct{}

// Directive is a parsed directive — the unit of the expected
// configuration. The `type` key discriminates; Kind carries the parsed
// payload. Envelope keys like `when` live on the directive itself, never
// inside the kind.
type Directive struct {
	// When is the raw envelope condition — parsed by the when ticket.
	When *yaml.Node
	// Type discriminates the kind.
	Type string
	// Kind is the parsed type-specific payload.
	Kind Kind
}

// Check checks the live system against this directive.
func (d *Directive) Check(env Env) Verdict {
	return d.Kind.Check(env)
}

// Apply mutates the live system toward this directive. Only meaningful
// on a drifted directive — check first.
func (d *Directive) Apply(env Env) error {
	if err := d.Kind.Apply(env); err != nil {
		return fmt.Errorf("apply: %w", err)
	}

	return nil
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

	args, err := parsed.scanEnvelope(group, index, raw)
	if err != nil {
		return nil, err
	}

	if parsed.Type == "" {
		return nil, &parseError{group, index, "missing required 'type'"}
	}

	if err := parsed.parseKind(group, index, args); err != nil {
		return nil, err
	}

	return parsed, nil
}

// scanEnvelope reads the map's pairs into the directive: `type` and
// `when` are envelope keys, everything else lands in the returned args.
func (d *Directive) scanEnvelope(group string, index int, raw *yaml.Node) (map[string]*yaml.Node, error) {
	args := map[string]*yaml.Node{}

	for i := 0; i < len(raw.Content); i += 2 {
		key, value := raw.Content[i], raw.Content[i+1]
		if key.Tag != "!!str" {
			return nil, &parseError{group, index, "non-string key"}
		}

		switch key.Value {
		case "type":
			if value.Tag != "!!str" {
				return nil, &parseError{group, index, "'type' must be a string"}
			}

			d.Type = value.Value
		case "when":
			d.When = value
		default:
			args[key.Value] = value
		}
	}

	return args, nil
}

// parseKind validates the type and parses its arguments into the
// directive's kind.
func (d *Directive) parseKind(group string, index int, args map[string]*yaml.Node) error {
	switch {
	case d.Type == "file":
		file, err := parseFile(args)
		if err != nil {
			return &parseError{group, index, err.Error()}
		}

		d.Kind = file

		return nil
	case slices.Contains(reservedTypes, d.Type):
		return &parseError{
			group, index,
			fmt.Sprintf("directive type '%s' is not implemented in this version", d.Type),
		}
	default:
		return &parseError{group, index, fmt.Sprintf("unknown directive type '%s'", d.Type)}
	}
}
