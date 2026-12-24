package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	. "github.com/onsi/gomega/success"
)

// keepakonf runs the binary to completion and returns the finished
// session. For specs that don't need an isolated config dir.
func keepakonf(args ...string) *gexec.Session {
	GinkgoHelper()

	session := Successfully(gexec.Start(exec.Command(binPath, args...), GinkgoWriter, GinkgoWriter))

	Eventually(session).Should(gexec.Exit())

	return session
}

// keepakonfIn runs the binary with XDG_CONFIG_HOME and HOME pointed at
// xdg — checks and applies stay in the temp dir. Mirrors the Rust
// suite's keepakonf_in.
func keepakonfIn(xdg string, args ...string) *gexec.Session {
	GinkgoHelper()

	cmd := exec.Command(binPath, args...)

	cmd.Env = append(os.Environ(),
		"XDG_CONFIG_HOME="+xdg,
		"HOME="+xdg,
	)
	session := Successfully(gexec.Start(cmd, GinkgoWriter, GinkgoWriter))

	Eventually(session).Should(gexec.Exit())

	return session
}

// confdir creates <xdg>/keepakonf with an empty keepakonf.yaml and
// returns its path.
func confdir(xdg string) string {
	GinkgoHelper()

	dir := filepath.Join(xdg, "keepakonf")
	Expect(os.MkdirAll(dir, 0o755)).To(Succeed())

	write(dir, "keepakonf.yaml", "")

	return dir
}

// write drops a file into dir.
func write(dir, name, content string) {
	GinkgoHelper()

	Expect(os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)).To(Succeed())
}

// fileGroup is a single-directive group file body.
func fileGroup(path, content string) string {
	return "- type: file\n  path: " + path + "\n  content: " + content + "\n"
}

// A fake `sudo` — logs its argv, skips its own leading flags, execs the
// rest. The helper ends up running unprivileged but through the real
// protocol; %s becomes the argv log's path.
const fakeSudoScript = `#!/bin/sh
printf '%%s\n' "$@" >> "%s"
while [ $# -gt 0 ] && [ "${1#-}" != "$1" ]; do shift; done
exec "$@"
`

// sudoOnlyDir returns a tempdir usable as PATH holding only the fake
// sudo; argv.log inside records invocations.
func sudoOnlyDir() string {
	GinkgoHelper()

	dir := GinkgoT().TempDir()
	log := filepath.Join(dir, "argv.log")
	sudo := filepath.Join(dir, "sudo")
	Expect(os.WriteFile(sudo, []byte(fmt.Sprintf(fakeSudoScript, log)), 0o600)).To(Succeed())

	Expect(os.Chmod(sudo, 0o755)).To(Succeed())

	return dir
}
