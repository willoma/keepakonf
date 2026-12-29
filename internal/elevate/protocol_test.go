package elevate_test

import (
	"encoding/json"
	"io/fs"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/fsops"
)

var _ = Describe("Encoding the helper protocol", func() {
	DescribeTable("when a request round-trips through JSON",
		func(request elevate.Request) {
			data, err := json.Marshal(request)
			Expect(err).NotTo(HaveOccurred())

			var back elevate.Request

			Expect(json.Unmarshal(data, &back)).To(Succeed())
			Expect(back).To(Equal(request))
		},
		Entry("a full-copy check with a mode", elevate.Request{
			Kind: elevate.CheckRequest,
			Op: elevate.SysOp{
				Kind:    elevate.FullCopy,
				Path:    "/etc/motd",
				Content: []byte("hi"),
				Mode:    new(fs.FileMode(0o644)),
			},
		}),
		Entry("a full-copy apply without a mode", elevate.Request{
			Kind: elevate.ApplyRequest,
			Op:   fullCopy("/etc/motd"),
		}),
		Entry("an install-policy request", elevate.Request{
			Kind: elevate.InstallPolicyRequest,
		}),
	)

	DescribeTable("when a reply round-trips through JSON",
		func(reply elevate.Reply) {
			data, err := json.Marshal(reply)
			Expect(err).NotTo(HaveOccurred())

			var back elevate.Reply

			Expect(json.Unmarshal(data, &back)).To(Succeed())
			Expect(back).To(Equal(reply))
		},
		Entry("a conforming verdict", elevate.Reply{
			Kind:    elevate.VerdictReply,
			Verdict: elevate.SysVerdict{Status: fsops.Conforms},
		}),
		Entry("a drifted verdict with content", elevate.Reply{
			Kind: elevate.VerdictReply,
			Verdict: elevate.SysVerdict{
				Status:   fsops.Drifted,
				Summary:  "content differs",
				Live:     new("old"),
				Expected: new("new"),
			},
		}),
		Entry("a failed verdict", elevate.Reply{
			Kind:    elevate.VerdictReply,
			Verdict: elevate.SysVerdict{Status: fsops.Failed, Summary: "cannot stat"},
		}),
		Entry("a successful apply", elevate.Reply{Kind: elevate.AppliedReply}),
		Entry("a failed apply", elevate.Reply{
			Kind:  elevate.AppliedReply,
			Error: "cannot write \"/etc/motd\"",
		}),
		Entry("a bad request", elevate.Reply{
			Kind:    elevate.BadRequestReply,
			Message: "invalid character",
		}),
	)

	It("rejects an unknown request kind", func() {
		var request elevate.Request

		Expect(json.Unmarshal([]byte(`{"kind":"bogus"}`), &request)).To(
			MatchError(ContainSubstring("unknown request kind")),
		)
	})

	It("rejects a check request without an operation", func() {
		var request elevate.Request

		Expect(json.Unmarshal([]byte(`{"kind":"check"}`), &request)).To(
			MatchError(ContainSubstring("missing its operation")),
		)
	})
})
