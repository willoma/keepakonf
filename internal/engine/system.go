package engine

import (
	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/runctx"
)

// SystemOps collects the system-scope operations this run's live
// directives declare — the elevation preflight's input. `when`-skipped
// groups and directives never force elevation.
func SystemOps(ctx *runctx.Context, groups []*config.Group, env directive.Env) []elevate.SysOp {
	var ops []elevate.SysOp

	for _, group := range groups {
		if !group.When.Matches(ctx) {
			continue
		}

		for _, item := range group.Directives {
			if !item.When.Matches(ctx) {
				continue
			}

			ops = append(ops, item.SystemOps(env)...)
		}
	}

	return ops
}
