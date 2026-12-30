package elevate_test

import (
	"bytes"
	"encoding/gob"
	"io/fs"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
)

var _ = Describe("Encoding helper messages", func() {
	DescribeTable("when a message round-trips through gob",
		func(message elevate.Message) {
			var buffer bytes.Buffer

			Expect(gob.NewEncoder(&buffer).Encode(message)).To(Succeed())

			var back elevate.Message

			Expect(gob.NewDecoder(&buffer).Decode(&back)).To(Succeed())
			Expect(back).To(Equal(message))
		},
		Entry("a full-copy check with a mode", elevate.Message{
			Kind: elevate.CheckKind,
			ID:   1,
			Op: &elevate.SysOp{
				Kind:    elevate.FullCopy,
				Path:    "/etc/motd",
				Content: []byte("hi"),
				Mode:    new(fs.FileMode(0o644)),
				Owner:   &elevate.Owner{UID: new(uint32), GID: new(uint32)},
			},
		}),
		Entry("a full-copy apply without a mode", elevate.Message{
			Kind: elevate.ApplyKind,
			ID:   2,
			Op: &elevate.SysOp{
				Kind:    elevate.FullCopy,
				Path:    "/etc/motd",
				Content: []byte("x"),
			},
		}),
		Entry("an install-policy request", elevate.Message{
			Kind: elevate.InstallPolicyKind,
			ID:   3,
		}),
		Entry("a cancel request", elevate.Message{
			Kind: elevate.CancelKind,
			ID:   2,
		}),
		Entry("a progress update", elevate.Message{
			Kind:     elevate.ProgressKind,
			ID:       2,
			Progress: &elevate.Progress{Message: "installing", Done: 1, Total: 2},
		}),
		Entry("a conforming verdict", elevate.Message{
			Kind:    elevate.VerdictKind,
			ID:      1,
			Verdict: &elevate.SysVerdict{Status: elevate.VerdictConforms},
		}),
		Entry("a drifted verdict with content", elevate.Message{
			Kind: elevate.VerdictKind,
			ID:   1,
			Verdict: &elevate.SysVerdict{
				Status:   elevate.VerdictDrifted,
				Summary:  "content differs",
				Live:     new("old"),
				Expected: new("new"),
			},
		}),
		Entry("a failed verdict", elevate.Message{
			Kind: elevate.VerdictKind,
			ID:   1,
			Verdict: &elevate.SysVerdict{
				Status:  elevate.VerdictFailed,
				Summary: "cannot stat",
			},
		}),
		Entry("a successful apply", elevate.Message{
			Kind: elevate.AppliedKind,
			ID:   2,
		}),
		Entry("a failed apply", elevate.Message{
			Kind:  elevate.AppliedKind,
			ID:    2,
			Error: "cannot write \"/etc/motd\"",
		}),
		Entry("a bad request", elevate.Message{
			Kind:  elevate.BadRequestKind,
			ID:    4,
			Error: "missing its operation",
		}),
	)
})
