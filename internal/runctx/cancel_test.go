package runctx_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/runctx"
)

var _ = Describe("Carrying cancellation in the run context", func() {
	It("forwards cancellation from the base context", func() {
		base, cancel := context.WithCancel(context.Background())
		ctx := runctx.NewFrom(base, "", "/cfg", "missing", "also-missing")

		Expect(ctx.Err()).NotTo(HaveOccurred())

		cancel()

		Expect(ctx.Done()).To(BeClosed())
		Expect(ctx.Err()).To(MatchError(context.Canceled))
	})

	It("forwards values from the base context", func() {
		type key struct{}

		base := context.WithValue(context.Background(), key{}, "v")
		ctx := runctx.NewFrom(base, "", "/cfg", "missing", "also-missing")

		Expect(ctx.Value(key{})).To(Equal("v"))
	})
})
