package engine_test

import (
	"context"
	"io/fs"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/engine"
	"github.com/willoma/keepakonf/internal/runctx"
)

var _ = Describe("Collecting system operations", func() {
	mode := fs.FileMode(0o600)

	fileDirective := func(target directive.Target) *directive.Directive {
		return &directive.Directive{
			Type: "file",
			Kind: &directive.File{Target: target, Content: []byte("hi")},
		}
	}

	It("collects live system targets and skips home and conditional ones", func() {
		home := GinkgoT().TempDir()
		ctx := runctx.WithVars(context.Background(), home, "", map[string]string{"hostname": "desk"})
		skippedGroup := fileDirective(directive.SystemTarget{Path: "/etc/skipped-group"})
		skippedDirective := fileDirective(directive.SystemTarget{Path: "/etc/skipped-directive"})
		skippedDirective.When = cond("{hostname: other}")

		groups := []*config.Group{
			{
				Name:       "skipped-group",
				When:       cond("{hostname: other}"),
				Directives: []*directive.Directive{skippedGroup},
			},
			{
				Name: "live",
				Directives: []*directive.Directive{
					fileDirective(directive.HomeTarget{Rel: ".x"}),
					{
						Type: "file",
						Kind: &directive.File{
							Target:  directive.SystemTarget{Path: "/etc/live"},
							Content: []byte("hi"),
							Mode:    &mode,
						},
					},
					skippedDirective,
				},
			},
		}

		Expect(engine.SystemOps(ctx, groups)).To(Equal([]elevate.SysOp{{
			Kind:    elevate.FullCopy,
			Path:    "/etc/live",
			Content: []byte("hi"),
			Mode:    &mode,
		}}))
	})

	It("returns no ops for a run of home targets", func() {
		ctx := runctx.WithVars(context.Background(), GinkgoT().TempDir(), "", map[string]string{"hostname": "desk"})
		groups := []*config.Group{{
			Name:       "live",
			Directives: []*directive.Directive{fileDirective(directive.HomeTarget{Rel: "sub/x"})},
		}}

		Expect(engine.SystemOps(ctx, groups)).To(BeEmpty())
	})
})
