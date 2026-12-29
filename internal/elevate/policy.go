package elevate

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// actionID names the polkit action installed opportunistically by the
	// first successful pkexec elevation — descriptive prompts plus
	// auth_admin_keep credential caching where the generic
	// org.freedesktop.policykit.exec offers neither.
	actionID = "io.github.willoma.keepakonf.helper"

	policyDir = "usr/share/polkit-1/actions"
)

// sysroot returns the root system config paths resolve under — "/"
// normally. Tests redirect the whole tree with KEEPAKONF_SYSROOT so the
// real /etc and /usr are never touched; an internal seam, not a supported
// setting.
func sysroot() string {
	if root, ok := os.LookupEnv("KEEPAKONF_SYSROOT"); ok {
		return root
	}

	return "/"
}

// installPolicy writes the named .policy action so pkexec prompts name
// keepakonf and cache authorization via auth_admin_keep. Runs helper-side
// on the first successful pkexec elevation; errors are ignored by the
// caller — the generic exec action works without it.
func installPolicy() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot resolve self path: %w", err)
	}

	canonical, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return fmt.Errorf("cannot canonicalize self path: %w", err)
	}

	dir := filepath.Join(sysroot(), policyDir)
	//nolint:gosec // G301: the polkit policy directory is world-readable 0755
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cannot create %q: %w", dir, err)
	}

	path := filepath.Join(dir, actionID+".policy")

	//nolint:gosec // G306: polkit reads the policy file as a non-root user
	if err := os.WriteFile(path, []byte(PolicyXML(canonical)), 0o644); err != nil {
		return fmt.Errorf("cannot write %q: %w", path, err)
	}

	return nil
}

// PolicyXML renders the named polkit action pointing at exe.
func PolicyXML(exe string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE policyconfig PUBLIC
 "-//freedesktop//DTD PolicyKit Policy Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/PolicyKit/1.0/policyconfig.dtd">
<policyconfig>
  <vendor>keepakonf</vendor>
  <vendor_url>https://willoma.github.io/keepakonf/</vendor_url>
  <action id="%s">
    <description>Apply keepakonf's expected configuration</description>
    <message>Authentication is required for keepakonf to apply system-scope configuration.</message>
    <defaults>
      <allow_any>auth_admin</allow_any>
      <allow_inactive>auth_admin</allow_inactive>
      <allow_active>auth_admin_keep</allow_active>
    </defaults>
    <annotate key="org.freedesktop.policykit.exec.path">%s</annotate>
  </action>
</policyconfig>
`, actionID, exe)
}
