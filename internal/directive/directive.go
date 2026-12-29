// Package directive validates directive envelopes and dispatches each
// type to its kind parser — `file` is the only kind so far.
package directive

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/runctx"
	"github.com/willoma/keepakonf/internal/when"
)

type (
	// Env is the context a directive's kind needs to check or apply it.
	// Fields grow with the tickets that need them.
	Env struct {
		// Home is the target user's home directory.
		Home string
		// System executes system-scope operations — required for system
		// targets, unused by user-scope ones.
		System *elevate.System
	}

	// Kind is a directive's type-specific payload.
	Kind interface {
		Check(env Env) Verdict
		Apply(env Env) error
		// Describe returns the one-line identity for reports — what the
		// directive manages.
		Describe(env Env) string
		// SystemOps returns the system-scope operations the directive
		// declares for this run — the elevation preflight's input.
		SystemOps(env Env) []elevate.SysOp
	}

	// Envelope is the directive envelope — inlined into each kind's
	// argument struct.
	Envelope struct {
		Type string    `yaml:"type"`
		When yaml.Node `yaml:"when"`
	}

	// kindBuilder parses a directive type's arguments into its Kind.
	kindBuilder func(ctx *runctx.Context, raw *yaml.Node, resolver Resolver) (Kind, error)

	// Resolver resolves a directive argument from the default-argument
	// scopes — the group's defaults, then the global ones. It returns the
	// raw YAML value node, or nil when unset.
	Resolver interface {
		Arg(name string) *yaml.Node
	}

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
		// Expected is the expected content, for `-v` diffs; nil when the
		// drift carries no content (symlink, mode-only).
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

		// When is the envelope condition — nil when unconditional.
		When *when.Cond
		// Type discriminates the kind.
		Type string
	}
)

var (
	errExpectedMap = errors.New("expected a map of 'type' plus arguments")
	errMissingType = errors.New("missing required 'type'")
	errUnknownType = errors.New("unknown directive type")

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

// Parse parses a directive node — its envelope, `when` condition and
// kind arguments. ctx carries the config directory `source:` payloads
// resolve against and the known context var names; resolver supplies
// arguments from the default-argument scopes (nil resolves the
// directive's own keys only). Unknown `when` var names come back as
// warnings.
func Parse(ctx *runctx.Context, raw *yaml.Node, resolver Resolver) (*Directive, []string, error) {
	if raw.Kind != yaml.MappingNode {
		return nil, nil, errExpectedMap
	}

	var envelope Envelope

	if err := raw.Decode(&envelope); err != nil {
		//nolint:wrapcheck // config translates yaml decode errors
		return nil, nil, err
	}

	if envelope.Type == "" {
		return nil, nil, errMissingType
	}

	builder, found := kindBuilders[envelope.Type]
	if !found {
		return nil, nil, fmt.Errorf("%w '%s'", errUnknownType, envelope.Type)
	}

	var (
		cond     *when.Cond
		warnings []string
	)

	if envelope.When.Kind != 0 {
		parsed, whenWarnings, err := when.Parse(ctx, &envelope.When)
		if err != nil {
			//nolint:wrapcheck // config attaches the file, group and directive context
			return nil, nil, err
		}

		cond = parsed
		warnings = whenWarnings
	}

	kind, err := builder(ctx, raw, resolver)
	if err != nil {
		return nil, nil, err
	}

	return &Directive{Kind: kind, When: cond, Type: envelope.Type}, warnings, nil
}

// resolveArg returns an argument's raw YAML value — the directive's own
// mapping first, then resolver when present.
func resolveArg(own *yaml.Node, resolver Resolver, name string) *yaml.Node {
	if node := mappingValue(own, name); node != nil {
		return node
	}

	if resolver == nil {
		return nil
	}

	return resolver.Arg(name)
}

// mappingValue returns the value node of a key in a YAML mapping.
func mappingValue(mapping *yaml.Node, name string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key := mapping.Content[i]
		if key.Kind == yaml.ScalarNode && key.Value == name {
			return mapping.Content[i+1]
		}
	}

	return nil
}
