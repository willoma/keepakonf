// Package when parses and evaluates the `when` envelope conditions that
// make groups and directives conditional.
package when

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/runctx"
)

type (
	// Cond is a `when` condition: alternatives OR-ed together; within an
	// alternative every var ANDs; a var matches any of its accepted
	// values.
	Cond struct {
		alternatives []alternative
	}

	// alternative is one map of clauses — every clause must match.
	alternative []clause

	// clause tests one context var against its accepted values.
	clause struct {
		name     string
		accepted []string
	}
)

// Static condition-parse errors.
var (
	errWhenShape       = errors.New("'when' must be a map or a list of maps")
	errWhenAlternative = errors.New("'when' alternatives must be maps")
	errWhenKey         = errors.New("'when' keys must be context var names")
	errWhenValueShape  = errors.New("must be a string or a list of strings")
	errWhenValueString = errors.New("must be strings")
)

// Parse parses a `when` value node — a map, or a list of maps — and
// checks its var names against ctx. Unknown names are kept and reported
// as warnings: their clauses never match. Callers skip absent `when`
// nodes (Kind 0) before parsing. Errors are plain messages; the caller
// attaches its location context.
func Parse(ctx *runctx.Context, raw *yaml.Node) (*Cond, []string, error) {
	var cond *Cond

	switch raw.Kind {
	case yaml.MappingNode:
		alt, err := parseAlternative(raw)
		if err != nil {
			return nil, nil, err
		}

		cond = &Cond{alternatives: []alternative{alt}}
	case yaml.SequenceNode:
		parsed, err := parseAlternatives(raw)
		if err != nil {
			return nil, nil, err
		}

		cond = parsed
	case yaml.DocumentNode, yaml.ScalarNode, yaml.AliasNode, yaml.StreamNode:
		return nil, nil, errWhenShape
	}

	return cond, unknownVarWarnings(ctx, cond), nil
}

// unknownVarWarnings lists the condition's var names unknown to ctx,
// once each, in condition order.
func unknownVarWarnings(ctx *runctx.Context, cond *Cond) []string {
	var warnings []string

	seen := map[string]bool{}

	for _, alt := range cond.alternatives {
		for _, part := range alt {
			if seen[part.name] {
				continue
			}

			seen[part.name] = true

			if _, ok := ctx.Var(part.name); !ok {
				warnings = append(warnings,
					fmt.Sprintf("unknown context var '%s' in 'when'", part.name))
			}
		}
	}

	return warnings
}

// parseAlternatives parses a list of alternatives — any may hold.
func parseAlternatives(raw *yaml.Node) (*Cond, error) {
	alternatives := make([]alternative, 0, len(raw.Content))

	for _, item := range raw.Content {
		alt, err := parseAlternative(item)
		if err != nil {
			return nil, err
		}

		alternatives = append(alternatives, alt)
	}

	return &Cond{alternatives: alternatives}, nil
}

// parseAlternative parses one map: every key ANDs, every value any-ofs.
func parseAlternative(raw *yaml.Node) (alternative, error) {
	if raw.Kind != yaml.MappingNode {
		return nil, errWhenAlternative
	}

	alt := make(alternative, 0, len(raw.Content)/2)

	for i := 0; i+1 < len(raw.Content); i += 2 {
		part, err := parseClause(raw.Content[i], raw.Content[i+1])
		if err != nil {
			return nil, err
		}

		alt = append(alt, part)
	}

	return alt, nil
}

// parseClause parses one var-to-values pair.
func parseClause(key, value *yaml.Node) (clause, error) {
	if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
		return clause{}, errWhenKey
	}

	accepted, err := parseValues(key.Value, value)
	if err != nil {
		return clause{}, err
	}

	return clause{name: key.Value, accepted: accepted}, nil
}

// parseValues parses a var's accepted values — a string or a list of
// strings.
func parseValues(name string, value *yaml.Node) ([]string, error) {
	if value.Kind == yaml.ScalarNode && value.Tag == "!!str" {
		return []string{value.Value}, nil
	}

	if value.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("'when' value for '%s' %w", name, errWhenValueShape)
	}

	accepted := make([]string, 0, len(value.Content))
	for _, item := range value.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return nil, fmt.Errorf("'when' values for '%s' %w", name, errWhenValueString)
		}

		accepted = append(accepted, item.Value)
	}

	return accepted, nil
}

// Matches reports whether the condition holds on this machine — a nil
// condition (no `when`) always holds.
func (cond *Cond) Matches(ctx *runctx.Context) bool {
	if cond == nil {
		return true
	}

	for _, alt := range cond.alternatives {
		if alt.matches(ctx) {
			return true
		}
	}

	return false
}

// matches reports whether every clause of the alternative holds.
func (alt alternative) matches(ctx *runctx.Context) bool {
	for _, part := range alt {
		if !part.matches(ctx) {
			return false
		}
	}

	return true
}

// matches reports whether the clause's var matches any accepted value.
// An undetermined var (empty live value) never matches; the family var
// is a set of space-separated tokens, any of which may match.
func (part clause) matches(ctx *runctx.Context) bool {
	live, ok := ctx.Var(part.name)
	if !ok || live == "" {
		return false
	}

	liveValues := []string{live}
	if part.name == "family" {
		liveValues = strings.Fields(live)
	}

	for _, accepted := range part.accepted {
		for _, value := range liveValues {
			if strings.EqualFold(value, accepted) {
				return true
			}
		}
	}

	return false
}
