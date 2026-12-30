package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	. "github.com/onsi/gomega/success"
)

// runKeepakonfWithExitCode runs the binary isolated in a fresh root — a
// temp dir as XDG_CONFIG_HOME, HOME and KEEPAKONF_HOME — and asserts it
// exits with code. setup, when non-nil, prepares the root before the
// run: the config directory is <root>/keepakonf, the home root is <root>
// itself. The returned session is finished — assert its output.
func runKeepakonfWithExitCode(code int, setup func(root string), args ...string) *gexec.Session {
	GinkgoHelper()

	root := GinkgoT().TempDir()
	if setup != nil {
		setup(root)
	}

	return runKeepakonfIn(root, code, args...)
}

// runKeepakonfIn runs the binary with root as XDG_CONFIG_HOME, HOME and
// KEEPAKONF_HOME and asserts it exits with code.
func runKeepakonfIn(root string, code int, args ...string) *gexec.Session {
	GinkgoHelper()

	// Setenv replaces the entries in os.Environ (a plain append would
	// leave duplicates when the runner already exports them); it is
	// restored after the spec.
	GinkgoT().Setenv("XDG_CONFIG_HOME", root)
	GinkgoT().Setenv("HOME", root)
	GinkgoT().Setenv("KEEPAKONF_HOME", root)

	cmd := exec.Command(binPath, args...)
	cmd.Env = os.Environ()

	session := Successfully(gexec.Start(cmd, GinkgoWriter, GinkgoWriter))

	Eventually(session).Should(gexec.Exit(code))

	return session
}

// runKeepakonfOnTTY runs keepakonf under a pseudo-TTY via script(1),
// feeding input to its stdin and asserting it exits with code. It skips
// the spec when script(1) is unavailable.
func runKeepakonfOnTTY(root string, code int, input string, args ...string) *gexec.Session {
	GinkgoHelper()

	if _, err := exec.LookPath("script"); err != nil {
		Skip("script(1) is unavailable")
	}

	GinkgoT().Setenv("XDG_CONFIG_HOME", root)
	GinkgoT().Setenv("HOME", root)
	GinkgoT().Setenv("KEEPAKONF_HOME", root)

	parts := make([]string, 0, len(args)+1)
	parts = append(parts, shellQuote(binPath))

	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}

	cmd := exec.Command("script", "-qec", strings.Join(parts, " "), "/dev/null")
	cmd.Env = os.Environ()
	cmd.Stdin = strings.NewReader(input)

	session := Successfully(gexec.Start(cmd, GinkgoWriter, GinkgoWriter))

	// script(1) can linger ~2s after its child exits when stdin stays
	// unread (e.g. --no-apply), so allow more than the default timeout.
	Eventually(session, 10*time.Second).Should(gexec.Exit(code))

	return session
}

// shellQuote quotes s for a POSIX shell command line.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// withConfig returns a setup function that seeds config files under
// <root>/keepakonf, creating parent directories. files are name/content
// pairs.
func withConfig(files ...string) func(root string) {
	return func(root string) {
		writeConfig(root, files...)
	}
}

// writeConfig writes config files under <root>/keepakonf, creating
// parent directories. files are name/content pairs.
func writeConfig(root string, files ...string) {
	GinkgoHelper()

	dir := filepath.Join(root, "keepakonf")
	Expect(os.MkdirAll(dir, 0o755)).To(Succeed())

	writeFiles(dir, files...)
}

// seedHome writes live home files under <root>, creating parent
// directories. files are name/content pairs.
func seedHome(root string, files ...string) {
	GinkgoHelper()

	writeFiles(root, files...)
}

// writeFiles writes files under dir, creating parent directories.
// files are name/content pairs.
func writeFiles(dir string, files ...string) {
	GinkgoHelper()

	Expect(len(files)%2).To(BeZero(), "files must be name/content pairs")

	for i := 0; i < len(files); i += 2 {
		path := filepath.Join(dir, files[i])
		Expect(os.MkdirAll(filepath.Dir(path), 0o755)).To(Succeed())
		Expect(os.WriteFile(path, []byte(files[i+1]+"\n"), 0o644)).To(Succeed())
	}
}

// envValue extracts name's value from the env a session's command ran
// with — "" when unset.
func envValue(session *gexec.Session, name string) string {
	for _, entry := range session.Command.Env {
		if v, ok := strings.CutPrefix(entry, name+"="); ok {
			return v
		}
	}

	return ""
}

// fileGroup is a single-directive group file body.
func fileGroup(path, content string) string {
	return "- type: file\n  path: " + path + "\n  content: " + content
}

// A fake elevation front-end — logs its argv, skips its own leading
// flags, execs the rest. The helper ends up running unprivileged but
// through the real protocol; %s becomes the argv log's path.
const fakeFrontendScript = `#!/bin/sh
printf '%%s\n' "$@" >> "%s"
while [ $# -gt 0 ] && [ "${1#-}" != "$1" ]; do shift; done
exec "$@"
`

// fakeFrontendDir returns a tempdir usable as PATH holding only a fake
// front-end named tool; argv.log inside records invocations.
func fakeFrontendDir(tool string) string {
	GinkgoHelper()

	dir := GinkgoT().TempDir()
	log := filepath.Join(dir, "argv.log")
	Expect(os.WriteFile(
		filepath.Join(dir, tool),
		[]byte(fmt.Sprintf(fakeFrontendScript, log)),
		0o755,
	)).To(Succeed())

	return dir
}

// sudoOnlyDir returns a tempdir usable as PATH holding only the fake
// sudo; argv.log inside records invocations.
func sudoOnlyDir() string {
	GinkgoHelper()

	return fakeFrontendDir("sudo")
}

// ownerIDs returns path's numeric owner ids.
func ownerIDs(path string) (uid, gid uint32) {
	GinkgoHelper()

	info, err := os.Stat(path)
	Expect(err).NotTo(HaveOccurred())

	stat, ok := info.Sys().(*syscall.Stat_t)
	Expect(ok).To(BeTrue())

	return stat.Uid, stat.Gid
}
