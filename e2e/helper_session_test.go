package e2e_test

import (
	"encoding/gob"
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
)

// helperSession is a running `keepakonf --system-helper` process driven
// over its stdio pipes.
type helperSession struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	encoder *gob.Encoder
	decoder *gob.Decoder
	once    sync.Once
}

// startHelper spawns the binary in helper mode and registers its cleanup.
func startHelper() *helperSession {
	GinkgoHelper()

	cmd := exec.Command(binPath, elevate.HelperArg)

	stdin, err := cmd.StdinPipe()
	Expect(err).NotTo(HaveOccurred())

	stdout, err := cmd.StdoutPipe()
	Expect(err).NotTo(HaveOccurred())

	cmd.Stderr = GinkgoWriter

	Expect(cmd.Start()).To(Succeed())

	session := &helperSession{
		cmd:     cmd,
		stdin:   stdin,
		encoder: gob.NewEncoder(stdin),
		decoder: gob.NewDecoder(stdout),
	}
	DeferCleanup(session.kill)

	return session
}

// send encodes one message.
func (session *helperSession) send(message elevate.Message) {
	GinkgoHelper()

	Expect(session.encoder.Encode(message)).To(Succeed())
}

// sendRaw writes raw bytes to the helper's stdin.
func (session *helperSession) sendRaw(data []byte) {
	GinkgoHelper()

	_, err := session.stdin.Write(data)
	Expect(err).NotTo(HaveOccurred())
}

// receive decodes one message.
func (session *helperSession) receive() elevate.Message {
	GinkgoHelper()

	var message elevate.Message

	Expect(session.decoder.Decode(&message)).To(Succeed())

	return message
}

// finish closes stdin, waits for the helper to exit and returns its exit
// code.
func (session *helperSession) finish() int {
	GinkgoHelper()

	code := -1

	session.once.Do(func() {
		Expect(session.stdin.Close()).To(Succeed())

		err := session.cmd.Wait()

		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			code = exitErr.ExitCode()

			return
		}

		Expect(err).NotTo(HaveOccurred())

		code = 0
	})

	return code
}

// kill closes stdin and kills the helper — cleanup for a failed spec.
func (session *helperSession) kill() {
	session.once.Do(func() {
		//nolint:errcheck // best-effort cleanup of a failed helper
		_ = session.stdin.Close()
		//nolint:errcheck // best-effort cleanup of a failed helper
		_ = session.cmd.Process.Kill()
		//nolint:errcheck // best-effort cleanup of a failed helper
		_ = session.cmd.Wait()
	})
}

// fullCopy builds a full-copy op writing content at path.
func fullCopy(path, content string, mode *fs.FileMode) elevate.SysOp {
	return elevate.SysOp{
		Kind:    elevate.FullCopy,
		Path:    path,
		Content: []byte(content),
		Mode:    mode,
	}
}
