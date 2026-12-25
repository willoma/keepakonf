package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	. "github.com/onsi/gomega/success"
)

// runKeepakonfWithExitCode runs the binary isolated in a fresh config
// root — a temp dir as XDG_CONFIG_HOME and HOME — and asserts it exits
// with code. files, when non-nil, is written under <tmp>/keepakonf
// before the run (keepakonf.yaml is just one more key); nil leaves no
// config dir. The returned session is finished — assert its output.
func runKeepakonfWithExitCode(code int, files map[string]string, args ...string) *gexec.Session {
	GinkgoHelper()

	xdg := GinkgoT().TempDir()

	if files != nil {
		writeConfig(xdg, files)
	}

	return runKeepakonfIn(code, xdg, args...)
}

// runKeepakonfIn runs the binary isolated in xdg — set as both
// XDG_CONFIG_HOME and HOME — and asserts it exits with code. The
// returned session is finished — assert its output.
func runKeepakonfIn(code int, xdg string, args ...string) *gexec.Session {
	GinkgoHelper()

	// Setenv replaces the entries in os.Environ (a plain append would
	// leave duplicates when the runner already exports them); it is
	// restored after the spec.
	GinkgoT().Setenv("XDG_CONFIG_HOME", xdg)
	GinkgoT().Setenv("HOME", xdg)

	cmd := exec.Command(binPath, args...)
	cmd.Env = os.Environ()

	session := Successfully(gexec.Start(cmd, GinkgoWriter, GinkgoWriter))

	Eventually(session).Should(gexec.Exit(code))

	return session
}

// writeConfig writes config files under <xdg>/keepakonf, creating
// parent directories.
func writeConfig(xdg string, files map[string]string) {
	GinkgoHelper()

	dir := filepath.Join(xdg, "keepakonf")
	Expect(os.MkdirAll(dir, 0o755)).To(Succeed())

	for name, content := range files {
		path := filepath.Join(dir, name)
		Expect(os.MkdirAll(filepath.Dir(path), 0o755)).To(Succeed())
		Expect(os.WriteFile(path, []byte(content), 0o644)).To(Succeed())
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
	return "- type: file\n  path: " + path + "\n  content: " + content + "\n"
}

// A fake `sudo` — logs its argv, skips its own leading flags, execs the
// rest. The helper ends up running unprivileged but through the real
// protocol; %s becomes the argv log's path.
//
//nolint:unused // scaffolding for #82 via sudoOnlyDir
const fakeSudoScript = `#!/bin/sh
printf '%%s\n' "$@" >> "%s"
while [ $# -gt 0 ] && [ "${1#-}" != "$1" ]; do shift; done
exec "$@"
`

// sudoOnlyDir returns a tempdir usable as PATH holding only the fake
// sudo; argv.log inside records invocations. Scaffolding for the
// system-scope elevation ticket (#82), unused until it lands.
//
//nolint:unused // scaffolding for #82
func sudoOnlyDir() string {
	GinkgoHelper()

	dir := GinkgoT().TempDir()
	log := filepath.Join(dir, "argv.log")
	sudo := filepath.Join(dir, "sudo")
	Expect(os.WriteFile(sudo, []byte(fmt.Sprintf(fakeSudoScript, log)), 0o600)).To(Succeed())

	Expect(os.Chmod(sudo, 0o755)).To(Succeed())

	return dir
}
