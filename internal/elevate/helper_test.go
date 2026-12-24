package elevate_test

import (
	"bytes"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
)

var _ = Describe("Serve", func() {
	It("stubs with an operational error until the elevation ticket lands", func() {
		stderr := &bytes.Buffer{}

		code := elevate.Serve(context.Background(), &bytes.Buffer{}, &bytes.Buffer{}, stderr)

		Expect(code).To(Equal(2))
		Expect(stderr.String()).To(ContainSubstring("not implemented"))
	})
})
