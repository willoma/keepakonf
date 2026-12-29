package e2e_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/fsops"
)

// helperSession is a running `keepakonf --system-helper` process driven
// over its stdio pipes.
type helperSession struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	once   sync.Once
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

	session := &helperSession{cmd: cmd, stdin: stdin, stdout: bufio.NewReader(stdout)}
	DeferCleanup(session.kill)

	return session
}

// send writes one request line.
func (session *helperSession) send(request elevate.Request) {
	GinkgoHelper()

	data, err := json.Marshal(request)
	Expect(err).NotTo(HaveOccurred())

	_, err = session.stdin.Write(append(data, '\n'))
	Expect(err).NotTo(HaveOccurred())
}

// sendRaw writes one raw line.
func (session *helperSession) sendRaw(line string) {
	GinkgoHelper()

	_, err := session.stdin.Write([]byte(line + "\n"))
	Expect(err).NotTo(HaveOccurred())
}

// receive reads and decodes one reply line.
func (session *helperSession) receive() elevate.Reply {
	GinkgoHelper()

	line, err := session.stdout.ReadString('\n')
	Expect(err).NotTo(HaveOccurred())

	var reply elevate.Reply

	Expect(json.Unmarshal([]byte(line), &reply)).To(Succeed())

	return reply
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

var _ = Describe("Serving the system helper protocol", func() {
	It("checks, applies and re-checks a full copy", func() {
		target := filepath.Join(GinkgoT().TempDir(), "etc", "motd")
		operation := fullCopy(target, "hello system", new(fs.FileMode(0o644)))
		helper := startHelper()

		helper.send(elevate.Request{Kind: elevate.CheckRequest, Op: operation})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.VerdictReply)),
			HaveField("Verdict.Status", Equal(fsops.Drifted)),
			HaveField("Verdict.Summary", Equal("missing")),
		))

		helper.send(elevate.Request{Kind: elevate.ApplyRequest, Op: operation})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedReply)),
			HaveField("Error", BeEmpty()),
		))
		Expect(os.ReadFile(target)).To(Equal([]byte("hello system")))

		helper.send(elevate.Request{Kind: elevate.CheckRequest, Op: operation})
		Expect(helper.receive()).To(HaveField("Verdict.Status", Equal(fsops.Conforms)))

		modeDrift := operation
		modeDrift.Mode = new(fs.FileMode(0o600))
		helper.send(elevate.Request{Kind: elevate.CheckRequest, Op: modeDrift})
		Expect(helper.receive()).To(And(
			HaveField("Verdict.Status", Equal(fsops.Drifted)),
			HaveField("Verdict.Summary", ContainSubstring("mode")),
		))

		Expect(helper.finish()).To(BeZero())
	})

	It("reports an apply failure as a reply and keeps serving", func() {
		blocked := filepath.Join(GinkgoT().TempDir(), "blocked")
		Expect(os.Mkdir(blocked, 0o755)).To(Succeed())

		helper := startHelper()

		helper.send(elevate.Request{Kind: elevate.ApplyRequest, Op: fullCopy(blocked, "x", nil)})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedReply)),
			HaveField("Error", ContainSubstring("cannot write")),
		))

		helper.send(elevate.Request{
			Kind: elevate.CheckRequest,
			Op:   fullCopy(filepath.Join(GinkgoT().TempDir(), "free"), "x", nil),
		})
		Expect(helper.receive()).To(HaveField("Kind", Equal(elevate.VerdictReply)))

		Expect(helper.finish()).To(BeZero())
	})

	It("reports a bad request as a reply and keeps serving", func() {
		helper := startHelper()

		helper.sendRaw("{not json")
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.BadRequestReply)),
			HaveField("Message", Not(BeEmpty())),
		))

		helper.send(elevate.Request{
			Kind: elevate.CheckRequest,
			Op:   fullCopy(filepath.Join(GinkgoT().TempDir(), "missing"), "x", nil),
		})
		Expect(helper.receive()).To(HaveField("Kind", Equal(elevate.VerdictReply)))

		Expect(helper.finish()).To(BeZero())
	})

	It("installs the policy under the sysroot on request", func() {
		sysroot := GinkgoT().TempDir()
		GinkgoT().Setenv("KEEPAKONF_SYSROOT", sysroot)

		helper := startHelper()

		helper.send(elevate.Request{Kind: elevate.InstallPolicyRequest})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedReply)),
			HaveField("Error", BeEmpty()),
		))

		policy := filepath.Join(sysroot, "usr", "share", "polkit-1", "actions",
			"io.github.willoma.keepakonf.helper.policy")
		Expect(policy).To(BeAnExistingFile())
		Expect(os.ReadFile(policy)).To(ContainSubstring("io.github.willoma.keepakonf.helper"))

		Expect(helper.finish()).To(BeZero())
	})

	It("reports an install-policy failure as a reply and keeps serving", func() {
		sysroot := filepath.Join(GinkgoT().TempDir(), "not-a-dir")
		Expect(os.WriteFile(sysroot, nil, 0o644)).To(Succeed())
		GinkgoT().Setenv("KEEPAKONF_SYSROOT", sysroot)

		helper := startHelper()

		helper.send(elevate.Request{Kind: elevate.InstallPolicyRequest})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedReply)),
			HaveField("Error", ContainSubstring("cannot create")),
		))

		helper.send(elevate.Request{
			Kind: elevate.CheckRequest,
			Op:   fullCopy(filepath.Join(GinkgoT().TempDir(), "missing"), "x", nil),
		})
		Expect(helper.receive()).To(HaveField("Kind", Equal(elevate.VerdictReply)))

		Expect(helper.finish()).To(BeZero())
	})
})
