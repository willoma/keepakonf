package server_test

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"io"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/elevate/server"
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

// encodeMessages encodes messages as one gob stream.
func encodeMessages(messages ...elevate.Message) []byte {
	GinkgoHelper()

	var buffer bytes.Buffer

	encoder := gob.NewEncoder(&buffer)

	for _, message := range messages {
		Expect(encoder.Encode(message)).To(Succeed())
	}

	return buffer.Bytes()
}

// decodeMessages decodes every gob message written to out.
func decodeMessages(out []byte) []elevate.Message {
	GinkgoHelper()

	var (
		decoder  = gob.NewDecoder(bytes.NewReader(out))
		messages []elevate.Message
	)

	for {
		var message elevate.Message

		err := decoder.Decode(&message)
		if errors.Is(err, io.EOF) {
			return messages
		}

		Expect(err).NotTo(HaveOccurred())

		messages = append(messages, message)
	}
}

var _ = Describe("Serving the helper", func() {
	It("exits 0 on empty input", func() {
		code := server.Serve(context.Background(), &bytes.Buffer{}, &bytes.Buffer{}, &bytes.Buffer{})
		Expect(code).To(BeZero())
	})

	It("reports a malformed stream with exit 2", func() {
		stderr := &bytes.Buffer{}

		code := server.Serve(
			context.Background(),
			strings.NewReader("{not gob"),
			&bytes.Buffer{},
			stderr,
		)
		Expect(code).To(Equal(2))
		Expect(stderr.String()).To(ContainSubstring("system helper"))
	})

	It("replies to an unknown message kind with a bad request", func() {
		input := encodeMessages(elevate.Message{Kind: "bogus", ID: 7})
		out := &bytes.Buffer{}

		code := server.Serve(context.Background(), bytes.NewReader(input), out, &bytes.Buffer{})
		Expect(code).To(BeZero())

		Expect(decodeMessages(out.Bytes())).To(ConsistOf(And(
			HaveField("Kind", Equal(elevate.BadRequestKind)),
			HaveField("ID", Equal(uint64(7))),
			HaveField("Error", ContainSubstring("message kind")),
		)))
	})

	It("replies to a check with an unknown operation kind with a bad request", func() {
		input := encodeMessages(elevate.Message{
			Kind: elevate.CheckKind,
			ID:   4,
			Op:   &elevate.SysOp{Kind: "bogus"},
		})
		out := &bytes.Buffer{}

		code := server.Serve(context.Background(), bytes.NewReader(input), out, &bytes.Buffer{})
		Expect(code).To(BeZero())

		Expect(decodeMessages(out.Bytes())).To(ConsistOf(And(
			HaveField("Kind", Equal(elevate.BadRequestKind)),
			HaveField("ID", Equal(uint64(4))),
			HaveField("Error", ContainSubstring("unknown system operation kind")),
		)))
	})

	It("replies to a check without an operation with a bad request", func() {
		input := encodeMessages(elevate.Message{Kind: elevate.CheckKind, ID: 3})
		out := &bytes.Buffer{}

		code := server.Serve(context.Background(), bytes.NewReader(input), out, &bytes.Buffer{})
		Expect(code).To(BeZero())

		Expect(decodeMessages(out.Bytes())).To(ConsistOf(And(
			HaveField("Kind", Equal(elevate.BadRequestKind)),
			HaveField("ID", Equal(uint64(3))),
			HaveField("Error", ContainSubstring("missing its operation")),
		)))
	})

	It("exits 2 when stdin fails", func() {
		stderr := &bytes.Buffer{}

		code := server.Serve(context.Background(), failingReader{}, &bytes.Buffer{}, stderr)
		Expect(code).To(Equal(2))
		Expect(stderr.String()).To(ContainSubstring("system helper"))
	})

	It("exits 2 when the reply cannot be written", func() {
		input := encodeMessages(elevate.Message{Kind: "bogus", ID: 1})

		code := server.Serve(context.Background(), bytes.NewReader(input), failingWriter{}, &bytes.Buffer{})
		Expect(code).To(Equal(2))
	})
})
