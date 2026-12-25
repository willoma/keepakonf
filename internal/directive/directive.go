// Package directive validates directive envelopes and dispatches each
// type to its kind parser — `file` is the only kind so far.
package directive

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v4"
)

type (
	// Env is the context a directive's kind needs to check or apply it.
	// Fields grow with the tickets that need them.
	Env struct {
		// Home is the target user's home directory.
		Home string
	}

	// Kind is a directive's type-specific payload.
	Kind interface {
		Check(env Env) Verdict
		Apply(env Env) error
		// Describe returns the one-line identity for reports — what the
		// directive manages.
		Describe(env Env) string
	}

	// kindBuilder parses a directive type's arguments into its Kind.
	kindBuilder func(args map[string]*yaml.Node) (Kind, error)

	// Verdict is the outcome of checking one directive against the live
	// system. The unexported verdict method seals the set to this package;
	// String renders the verdict's side of a report line, and Conforming
	// reports whether the verdict counts as conforming.
	Verdict interface {
		fmt.Stringer
		// Conforming reports whether the verdict counts as conforming —
		// `when`-skipped directives count.
		Conforming() bool
		verdict()
	}

	// Conforms reports that the live system already matches the expected
	// configuration.
	Conforms struct{}

	// Drifted reports that the live system differs — Summary says how.
	Drifted struct {
		// Summary is the one-line description for the report.
		Summary string
		// Live is the live content as read at check time, for `-v` diffs;
		// nil when the target is absent or not textual.
		Live *string
		// Expected is the expected content, for `-v` diffs.
		Expected *string
	}

	// Failed reports that the live state couldn't be determined — not
	// drift; never aborts the survey.
	Failed struct {
		Message string
	}

	// Skipped reports that a `when` condition excluded the directive —
	// never checked, never applied, never counted.
	Skipped struct{}

	// Directive is a parsed directive — the unit of the expected
	// configuration. The `type` key discriminates; the embedded Kind carries
	// the parsed payload and promotes its Check/Apply/Describe behavior.
	// Envelope keys like `when` live on the directive itself, never inside
	// the kind.
	Directive struct {
		// Kind is the parsed type-specific payload.
		Kind

		// When is the raw envelope condition — parsed by the when ticket.
		When *yaml.Node
		// Type discriminates the kind.
		Type string
	}
)

// Static directive errors — wrapped with context where a message needs
// the group, directive index or offending value.
var (
	errExpectedMap   = errors.New("expected a map of 'type' plus arguments")
	errMissingType   = errors.New("missing required 'type'")
	errNonStringKey  = errors.New("non-string key")
	errTypeNotString = errors.New("'type' must be a string")
	errUnknownType   = errors.New("unknown directive type")

	// kindBuilders maps a directive type to its argument parser.
	kindBuilders = map[string]kindBuilder{ //nolint:gochecknoglobals // read-only registry
		"file": buildFile,
	}
)

func (Conforms) String() string { return "conforms" }

// Conforming reports that the directive conforms.
func (Conforms) Conforming() bool { return true }

func (Conforms) verdict() {}

func (drift Drifted) String() string { return drift.Summary }

// Conforming reports that drift doesn't conform.
func (Drifted) Conforming() bool { return false }

func (Drifted) verdict() {}

func (failure Failed) String() string { return "error: " + failure.Message }

// Conforming reports that a failed check doesn't conform.
func (Failed) Conforming() bool { return false }

func (Failed) verdict() {}

func (Skipped) String() string { return "skipped" }

// Conforming reports that a skipped directive counts as conforming.
func (Skipped) Conforming() bool { return true }

func (Skipped) verdict() {}

// parseErrorf locates a malformed directive — group name and list index —
// to build self-explanatory error messages; config adds the path prefix.
func parseErrorf(group string, index int, err error) error {
	return fmt.Errorf("group '%s', directive #%d: %w", group, index, err)
}

// Parse validates one directive's envelope and kind arguments. Errors
// name the group, the directive index and the offending key.
func Parse(group string, index int, raw *yaml.Node) (*Directive, error) {
	if raw.Kind != yaml.MappingNode {
		return nil, parseErrorf(group, index, errExpectedMap)
	}

	parsed := &Directive{}

	args, err := parsed.scanEnvelope(group, index, raw)
	if err != nil {
		return nil, err
	}

	if parsed.Type == "" {
		return nil, parseErrorf(group, index, errMissingType)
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
			return nil, parseErrorf(group, index, errNonStringKey)
		}

		switch key.Value {
		case "type":
			if value.Tag != "!!str" {
				return nil, parseErrorf(group, index, errTypeNotString)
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
		return parseErrorf(group, index, fmt.Errorf("%w '%s'", errUnknownType, d.Type))
	}

	kind, err := builder(args)
	if err != nil {
		return parseErrorf(group, index, err)
	}

	d.Kind = kind

	return nil
}
