package elevate_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/fsops"
)

var (
	errReadFailed  = errors.New("read failed")
	errWriteFailed = errors.New("write failed")
)

// failingReader fails every read.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errReadFailed
}

// failingWriter fails every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errWriteFailed
}

// requestLine marshals request as one protocol line.
func requestLine(request elevate.Request) string {
	GinkgoHelper()

	data, err := json.Marshal(request)
	Expect(err).NotTo(HaveOccurred())

	return string(data) + "\n"
}

// replyLines parses every reply line written to out.
func replyLines(out string) []elevate.Reply {
	GinkgoHelper()

	lines := strings.Split(strings.TrimSpace(out), "\n")
	replies := make([]elevate.Reply, 0, len(lines))

	for _, line := range lines {
		if line == "" {
			continue
		}

		var reply elevate.Reply

		Expect(json.Unmarshal([]byte(line), &reply)).To(Succeed())

		replies = append(replies, reply)
	}

	return replies
}

var _ = Describe("Serving the helper", func() {
	It("exits 0 on empty input", func() {
		code := elevate.Serve(context.Background(), &bytes.Buffer{}, &bytes.Buffer{}, &bytes.Buffer{})
		Expect(code).To(BeZero())
	})

	It("replies to a malformed line with a bad request and keeps serving", func() {
		missing := filepath.Join(GinkgoT().TempDir(), "missing")
		input := "{not json\n" + requestLine(elevate.Request{
			Kind: elevate.CheckRequest,
			Op:   fullCopy(missing),
		})

		out := &bytes.Buffer{}
		code := elevate.Serve(context.Background(), strings.NewReader(input), out, &bytes.Buffer{})
		Expect(code).To(BeZero())

		replies := replyLines(out.String())
		Expect(replies).To(HaveLen(2))
		Expect(replies[0]).To(HaveField("Kind", Equal(elevate.BadRequestReply)))
		Expect(replies[1]).To(And(
			HaveField("Kind", Equal(elevate.VerdictReply)),
			HaveField("Verdict.Status", Equal(fsops.Drifted)),
			HaveField("Verdict.Summary", Equal("missing")),
		))
	})

	It("reports an apply failure as a reply instead of dying", func() {
		blocked := filepath.Join(GinkgoT().TempDir(), "blocked")
		Expect(os.Mkdir(blocked, 0o755)).To(Succeed())

		out := &bytes.Buffer{}
		input := requestLine(elevate.Request{Kind: elevate.ApplyRequest, Op: fullCopy(blocked)})

		code := elevate.Serve(context.Background(), strings.NewReader(input), out, &bytes.Buffer{})
		Expect(code).To(BeZero())

		replies := replyLines(out.String())
		Expect(replies).To(HaveLen(1))
		Expect(replies[0]).To(And(
			HaveField("Kind", Equal(elevate.AppliedReply)),
			HaveField("Error", ContainSubstring("cannot write")),
		))
	})

	It("exits 2 when stdin fails", func() {
		stderr := &bytes.Buffer{}

		code := elevate.Serve(context.Background(), failingReader{}, &bytes.Buffer{}, stderr)
		Expect(code).To(Equal(2))
		Expect(stderr.String()).To(ContainSubstring("stdin read failed"))
	})

	It("exits 2 when the reply cannot be written", func() {
		missing := filepath.Join(GinkgoT().TempDir(), "missing")
		input := requestLine(elevate.Request{Kind: elevate.CheckRequest, Op: fullCopy(missing)})

		code := elevate.Serve(context.Background(), strings.NewReader(input), failingWriter{}, &bytes.Buffer{})
		Expect(code).To(Equal(2))
	})

	It("exits 2 when stdin returns a non-EOF error after data", func() {
		reader := io.MultiReader(strings.NewReader("{not json\n"), failingReader{})
		code := elevate.Serve(context.Background(), reader, &bytes.Buffer{}, &bytes.Buffer{})
		Expect(code).To(Equal(2))
	})
})
