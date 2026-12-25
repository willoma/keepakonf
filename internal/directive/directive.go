// Package directive validates directive envelopes and dispatches each
// type to its kind parser — `file` is the only kind so far.
package directive

import (
	"fmt"

	"go.yaml.in/yaml/v4"
)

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
	// Describe returns the one-line identity for reports — what the
	// directive manages.
	Describe(env Env) string
}

// kindBuilder parses a directive type's arguments into its Kind.
type kindBuilder func(args map[string]*yaml.Node) (Kind, error)

// kindBuilders maps a directive type to its argument parser.
var kindBuilders = map[string]kindBuilder{ //nolint:gochecknoglobals // read-only registry
	"file": buildFile,
}

// Verdict is the outcome of checking one directive against the live
// system. The unexported verdict method seals the set to this package.
type Verdict interface {
	verdict()
}

// Conforms reports that the live system already matches the expected
// configuration.
type Conforms struct{}

func (Conforms) verdict() {}

// Drifted reports that the live system differs — Drift says how.
type Drifted struct {
	Drift Drift
}

func (Drifted) verdict() {}

// Failed reports that the live state couldn't be determined — not
// drift; never aborts the survey.
type Failed struct {
	Message string
}

func (Failed) verdict() {}

// Skipped reports that a `when` condition excluded the directive —
// never checked, never applied, never counted.
type Skipped struct{}

func (Skipped) verdict() {}

// Drift describes what differs between the expected configuration and
// the live system.
type Drift struct {
	// Summary is the one-line description for the report.
	Summary string
	// Live is the live content as read at check time, for `-v` diffs;
	// nil when the target is absent or not textual.
	Live *string
	// Expected is the expected content, for `-v` diffs.
	Expected *string
}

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

// Describe returns the one-line identity for reports — what the
// directive manages.
func (d *Directive) Describe(env Env) string {
	return d.Kind.Describe(env)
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

// kindError is a directive kind failure — parseKind adds the group and
// directive index location.
type kindError struct {
	msg string
}

func (e *kindError) Error() string { return e.msg }

func kindErrorf(format string, args ...any) error {
	return &kindError{msg: fmt.Sprintf(format, args...)}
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
	builder, found := kindBuilders[d.Type]
	if !found {
		return &parseError{group, index, fmt.Sprintf("unknown directive type '%s'", d.Type)}
	}

	kind, err := builder(args)
	if err != nil {
		return &parseError{group, index, err.Error()}
	}

	d.Kind = kind

	return nil
}
