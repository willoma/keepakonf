package elevate_test

import (
	"bytes"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
)

var _ = Describe("Serving the helper", func() {
	Context("when invoked", func() {
		It("reports 'not implemented' with exit 2", func() {
			stderr := &bytes.Buffer{}

			code := elevate.Serve(context.Background(), &bytes.Buffer{}, &bytes.Buffer{}, stderr)

			Expect(code).To(Equal(2))
			Expect(stderr.String()).To(ContainSubstring("not implemented"))
		})
	})
})
