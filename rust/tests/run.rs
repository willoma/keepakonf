use std::fs;
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::process::{Command, Output, Stdio};

use tempfile::TempDir;

fn keepakonf_in(xdg: &TempDir) -> Command {
    let mut cmd = Command::new(env!("CARGO_BIN_EXE_keepakonf"));
    // HOME doubles as the target user's home — checks and applies stay in
    // the temp dir.
    cmd.env("XDG_CONFIG_HOME", xdg.path())
        .env("HOME", xdg.path());
    cmd
}

fn confdir(xdg: &TempDir) -> PathBuf {
    let dir = xdg.path().join("keepakonf");
    fs::create_dir_all(&dir).unwrap();
    fs::write(dir.join("keepakonf.yaml"), "").unwrap();
    dir
}

fn write(dir: &Path, name: &str, content: &str) {
    fs::write(dir.join(name), content).unwrap();
}

fn file_group(path: &str, content: &str) -> String {
    format!("- type: file\n  path: {path}\n  content: {content}\n")
}

/// A fake `sudo` — logs its argv, skips its own leading flags, execs the
/// rest. The helper ends up running unprivileged but through the real
/// protocol; `{LOG}` becomes the argv log's path.
const FAKE_SUDO: &str = r#"#!/bin/sh
printf '%s\n' "$@" >> "{LOG}"
while [ $# -gt 0 ] && [ "${1#-}" != "$1" ]; do shift; done
exec "$@"
"#;

/// A tempdir usable as PATH holding only the fake `sudo`; `argv.log`
/// inside records invocations.
fn sudo_only_dir() -> TempDir {
    let dir = tempfile::tempdir().unwrap();
    let sudo = dir.path().join("sudo");
    fs::write(
        &sudo,
        FAKE_SUDO.replace("{LOG}", &dir.path().join("argv.log").display().to_string()),
    )
    .unwrap();
    fs::set_permissions(&sudo, fs::Permissions::from_mode(0o755)).unwrap();
    dir
}

/// True when the test process runs as root — permission-based
/// expectations don't hold then.
fn as_root() -> bool {
    keepakonf::users::euid() == Some(0)
}

fn stderr(out: &Output) -> String {
    String::from_utf8_lossy(&out.stderr).into_owned()
}

fn stdout(out: &Output) -> String {
    String::from_utf8_lossy(&out.stdout).into_owned()
}

fn run(xdg: &TempDir) -> Output {
    keepakonf_in(xdg).output().unwrap()
}

fn run_args(xdg: &TempDir, args: &[&str]) -> Output {
    keepakonf_in(xdg).args(args).output().unwrap()
}

#[test]
fn missing_file_reports_drift_grouped() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "gtk.yaml",
        &file_group(".config/gtk-3.0/bookmarks", "hi"),
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("gtk:"), "{stdout}");
    assert!(
        stdout.contains(&format!(
            "{}: missing",
            xdg.path().join(".config/gtk-3.0/bookmarks").display()
        )),
        "{stdout}"
    );
}

#[test]
fn conforming_file_exits_0() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "hi"));
    write(xdg.path(), ".x", "hi");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
}

#[test]
fn differing_content_is_drift() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "wanted"));
    write(xdg.path(), ".x", "actual");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    assert!(stdout(&out).contains("content differs"));
}

#[test]
fn symlink_is_drift() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "hi"));
    std::os::unix::fs::symlink("/etc/hostname", xdg.path().join(".x")).unwrap();
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    assert!(stdout(&out).contains("is a symlink"));
}

#[test]
fn directory_at_managed_path_is_an_error() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "a.yaml", &file_group(".x", "hi"));
    write(&dir, "b.yaml", &file_group(".y", "yo"));
    fs::create_dir(xdg.path().join(".x")).unwrap();
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    // The error doesn't hide the other group's drift.
    assert!(stdout.contains("is a directory"), "{stdout}");
    assert!(stdout.contains("b:"), "{stdout}");
    assert!(stdout.contains("missing"), "{stdout}");
}

#[test]
fn headless_run_reports_and_never_mutates() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "hi"));
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    assert!(!xdg.path().join(".x").exists());
    assert!(!stderr(&out).contains("Apply?"));
}

#[test]
fn no_apply_reports_and_never_mutates() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "hi"));
    let out = run_args(&xdg, &["-n"]);
    assert_eq!(out.status.code(), Some(1));
    assert!(stdout(&out).contains("missing"));
    assert!(!xdg.path().join(".x").exists());
}

#[test]
fn apply_converges_and_is_idempotent() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "gtk.yaml",
        &file_group(".config/gtk-3.0/bookmarks", "hi"),
    );
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let target = xdg.path().join(".config/gtk-3.0/bookmarks");
    assert_eq!(fs::read_to_string(&target).unwrap(), "hi");
    assert!(stdout(&out).contains("gtk: converged"));

    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert!(stdout(&out).contains("conforms"));
}

#[test]
fn apply_creates_parents_and_modes() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group("d/e/f", "hi"));
    let umask_out = Command::new("sh").args(["-c", "umask"]).output().unwrap();
    let umask = u32::from_str_radix(String::from_utf8_lossy(&umask_out.stdout).trim(), 8).unwrap();

    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let target = xdg.path().join("d/e/f");
    assert_eq!(fs::read_to_string(&target).unwrap(), "hi");
    let mode = |p: &Path| fs::metadata(p).unwrap().permissions().mode() & 0o777;
    assert_eq!(mode(&target), 0o644 & !umask, "file mode");
    assert_eq!(mode(&xdg.path().join("d")), 0o755 & !umask, "dir mode");
    assert_eq!(mode(&xdg.path().join("d/e")), 0o755 & !umask, "dir mode");
}

#[test]
fn apply_keeps_existing_mode() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "wanted"));
    let target = xdg.path().join(".x");
    write(xdg.path(), ".x", "actual");
    fs::set_permissions(&target, fs::Permissions::from_mode(0o600)).unwrap();
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(fs::read_to_string(&target).unwrap(), "wanted");
    assert_eq!(
        fs::metadata(&target).unwrap().permissions().mode() & 0o777,
        0o600
    );
}

#[test]
fn apply_replaces_symlink_with_real_file() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "hi"));
    std::os::unix::fs::symlink("/etc/hostname", xdg.path().join(".x")).unwrap();
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let target = xdg.path().join(".x");
    let md = fs::symlink_metadata(&target).unwrap();
    assert!(md.is_file() && !md.file_type().is_symlink());
    assert_eq!(fs::read_to_string(&target).unwrap(), "hi");
}

#[test]
fn check_error_does_not_hide_other_groups() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "a.yaml", &file_group("blocker/child", "hi"));
    write(&dir, "b.yaml", &file_group(".y", "yo"));
    // `blocker` is a regular file — stat of blocker/child fails ENOTDIR.
    write(xdg.path(), "blocker", "not a dir");
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("error:"), "{stdout}");
    assert!(stdout.contains("b: converged"), "{stdout}");
    assert_eq!(fs::read_to_string(xdg.path().join(".y")).unwrap(), "yo");
}

#[test]
fn apply_failure_aborts_its_group_only() {
    // Permission checks don't hold as root — nothing meaningful to assert.
    if String::from_utf8_lossy(&Command::new("id").args(["-u"]).output().unwrap().stdout).trim()
        == "0"
    {
        return;
    }
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(
        &dir,
        "a.yaml",
        &format!(
            "{}{}",
            file_group("ro/child", "hi"),
            file_group("skipped", "x")
        ),
    );
    write(&dir, "b.yaml", &file_group(".y", "yo"));
    // `ro` is read-only — ro/child is drifted (missing) but its write fails.
    let ro = xdg.path().join("ro");
    fs::create_dir(&ro).unwrap();
    fs::set_permissions(&ro, fs::Permissions::from_mode(0o555)).unwrap();

    let out = run_args(&xdg, &["-a"]);
    fs::set_permissions(&ro, fs::Permissions::from_mode(0o755)).unwrap();
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("a: aborted"), "{stdout}");
    assert!(stdout.contains("b: converged"), "{stdout}");
    // The failure stopped the group — the sibling drift was never applied.
    assert!(!xdg.path().join("skipped").exists());
    assert_eq!(fs::read_to_string(xdg.path().join(".y")).unwrap(), "yo");
}

#[test]
fn check_failure_blocks_the_whole_group() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(
        &dir,
        "a.yaml",
        &format!(
            "{}{}",
            file_group("blocker/child", "hi"),
            file_group("skipped", "x")
        ),
    );
    write(&dir, "b.yaml", &file_group(".y", "yo"));
    // `blocker` is a regular file — blocker/child can't be checked, so the
    // whole group is blocked: `skipped` must not be applied either.
    write(xdg.path(), "blocker", "not a dir");
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("a: blocked"), "{stdout}");
    assert!(stdout.contains("b: converged"), "{stdout}");
    assert!(!xdg.path().join("skipped").exists());
    assert_eq!(fs::read_to_string(xdg.path().join(".y")).unwrap(), "yo");
}

/// Run `keepakonf <args>` under a pseudo-TTY via `script(1)`, feeding `input`
/// to its stdin. Returns None when `script` is unavailable.
fn run_tty(xdg: &TempDir, args: &[&str], input: &str) -> Option<Output> {
    if Command::new("script").arg("--version").output().is_err() {
        return None;
    }
    let command = std::iter::once(env!("CARGO_BIN_EXE_keepakonf").to_string())
        .chain(args.iter().map(|a| a.to_string()))
        .collect::<Vec<_>>()
        .join(" ");
    let mut child = Command::new("script")
        .args(["-qec", &command, "/dev/null"])
        .env("XDG_CONFIG_HOME", xdg.path())
        .env("HOME", xdg.path())
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    use std::io::Write;
    child
        .stdin
        .take()
        .unwrap()
        .write_all(input.as_bytes())
        .unwrap();
    Some(child.wait_with_output().unwrap())
}

#[test]
fn tty_prompt_yes_applies() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "hi"));
    let Some(out) = run_tty(&xdg, &[], "y\n") else {
        return;
    };
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(fs::read_to_string(xdg.path().join(".x")).unwrap(), "hi");
}

#[test]
fn tty_prompt_no_leaves_drift() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "hi"));
    let Some(out) = run_tty(&xdg, &[], "n\n") else {
        return;
    };
    assert_eq!(out.status.code(), Some(1));
    assert!(!xdg.path().join(".x").exists());
}

#[test]
fn tty_no_apply_never_prompts() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".x", "hi"));
    let Some(out) = run_tty(&xdg, &["-n"], "y\n") else {
        return;
    };
    assert_eq!(out.status.code(), Some(1));
    assert!(!xdg.path().join(".x").exists());
}

#[test]
fn group_selection_matches_case_insensitive_names() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "gtk.yaml", &file_group(".x", "hi"));
    write(&dir, "other.yaml", &file_group(".y", "yo"));
    let out = run_args(&xdg, &["-g", "GTK"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("gtk:"), "{stdout}");
    assert!(!stdout.contains("other:"), "{stdout}");
}

#[test]
fn group_selection_matches_glob_patterns() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "desktop.yaml", &file_group(".x", "hi"));
    write(&dir, "base.yaml", &file_group(".y", "yo"));
    let out = run_args(&xdg, &["-g", "desk*"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("desktop:"), "{stdout}");
    assert!(!stdout.contains("base:"), "{stdout}");
}

#[test]
fn group_selection_pulls_depends_transitively() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(
        &dir,
        "desk.yaml",
        "depends: mid\ndirectives:\n- type: file\n  path: .desk\n  content: d\n",
    );
    write(
        &dir,
        "mid.yaml",
        "depends: base\ndirectives:\n- type: file\n  path: .mid\n  content: m\n",
    );
    write(&dir, "base.yaml", &file_group(".base", "b"));
    write(&dir, "other.yaml", &file_group(".other", "o"));
    let out = run_args(&xdg, &["-g", "desk"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    // base → mid → desk in dependency order; other is out of scope.
    let (base, mid, desk) = (
        stdout.find("base:").unwrap(),
        stdout.find("mid:").unwrap(),
        stdout.find("desk:").unwrap(),
    );
    assert!(base < mid && mid < desk, "unexpected order: {stdout}");
    assert!(!stdout.contains("other:"), "{stdout}");
}

#[test]
fn group_selection_scopes_apply() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "a.yaml", &file_group(".x", "hi"));
    write(&dir, "b.yaml", &file_group(".y", "yo"));
    let out = run_args(&xdg, &["-g", "a", "-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(fs::read_to_string(xdg.path().join(".x")).unwrap(), "hi");
    assert!(!xdg.path().join(".y").exists());
}

#[test]
fn repeated_group_selection_unions() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "a.yaml", &file_group(".x", "hi"));
    write(&dir, "b.yaml", &file_group(".y", "yo"));
    write(&dir, "c.yaml", &file_group(".z", "zz"));
    let out = run_args(&xdg, &["-g", "a", "-g", "b"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("a:"), "{stdout}");
    assert!(stdout.contains("b:"), "{stdout}");
    assert!(!stdout.contains("c:"), "{stdout}");
}

#[test]
fn verbose_shows_conforming_and_unified_diff() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(
        &dir,
        "a.yaml",
        &format!(
            "{}{}",
            file_group(".ok", "\"same\\n\""),
            file_group(".y", "\"new\\n\"")
        ),
    );
    write(xdg.path(), ".ok", "same\n");
    write(xdg.path(), ".y", "old\n");
    let out = run_args(&xdg, &["-v"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("conforms"), "{stdout}");
    assert!(stdout.contains("--- live"), "{stdout}");
    assert!(stdout.contains("+++ expected"), "{stdout}");
    assert!(stdout.contains("-old"), "{stdout}");
    assert!(stdout.contains("+new"), "{stdout}");
}

#[test]
fn default_report_has_no_diff() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".y", "\"new\\n\""));
    write(xdg.path(), ".y", "old\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("content differs"), "{stdout}");
    assert!(!stdout.contains("---"), "{stdout}");
    assert!(!stdout.contains("-old"), "{stdout}");
}

#[test]
fn quiet_prints_nothing_on_drift_only() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "a.yaml", &file_group(".y", "yo"));
    let out = run_args(&xdg, &["-q"]);
    assert_eq!(out.status.code(), Some(1));
    assert_eq!(stdout(&out).trim(), "");
}

#[test]
fn quiet_prints_only_errors() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(
        &dir,
        "a.yaml",
        &format!("{}{}", file_group(".dir", "x"), file_group(".y", "yo")),
    );
    fs::create_dir(xdg.path().join(".dir")).unwrap();
    let out = run_args(&xdg, &["-q"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("error:"), "{stdout}");
    assert!(!stdout.contains("missing"), "{stdout}");
}

#[test]
fn verbose_missing_file_diffs_as_all_added() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        &file_group(".x", "\"line1\\nline2\\n\""),
    );
    let out = run_args(&xdg, &["-v"]);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("+++ expected"), "{stdout}");
    assert!(stdout.contains("+line1"), "{stdout}");
    assert!(stdout.contains("+line2"), "{stdout}");
}

#[test]
fn global_defaults_fill_missing_directive_args() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "defaults: {content: shared}\n");
    write(&dir, "a.yaml", "- type: file\n  path: .x\n");
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(fs::read_to_string(xdg.path().join(".x")).unwrap(), "shared");
}

#[test]
fn group_defaults_override_global_and_directive_wins() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "defaults: {content: global}\n");
    write(
        &dir,
        "a.yaml",
        "content: group\ndirectives:\n- type: file\n  path: .x\n- type: file\n  path: .y\n  content: own\n",
    );
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    // Group scope beats the global default; the directive's own key wins.
    assert_eq!(fs::read_to_string(xdg.path().join(".x")).unwrap(), "group");
    assert_eq!(fs::read_to_string(xdg.path().join(".y")).unwrap(), "own");
}

#[test]
fn bad_default_value_fails_the_consumer() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "defaults: {content: {a: b}}\n");
    write(&dir, "a.yaml", "- type: file\n  path: .x\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(
        stderr(&out).contains("'content' must be a scalar"),
        "{}",
        stderr(&out)
    );
    assert!(stderr(&out).contains("directive #0"), "{}", stderr(&out));
}

#[test]
fn consumed_defaults_do_not_warn() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "defaults: {content: shared}\n");
    write(&dir, "a.yaml", "- type: file\n  path: .x\n");
    write(xdg.path(), ".x", "shared");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert!(!stderr(&out).contains("never consumed"), "{}", stderr(&out));
}

#[test]
fn when_nonmatching_directive_is_silently_ignored() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        "- type: file\n  path: .x\n  content: hi\n  when: {confdir: /nonexistent/definitely}\n",
    );
    // Nothing to report — a skipped directive is not drift.
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert_eq!(stdout(&out).trim(), "everything conforms");
    // And apply never touches it.
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert!(!xdg.path().join(".x").exists());
}

#[test]
fn when_matching_directive_runs() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(
        &dir,
        "a.yaml",
        &format!(
            "- type: file\n  path: .x\n  content: hi\n  when: {{confdir: \"{}\"}}\n",
            dir.display()
        ),
    );
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(fs::read_to_string(xdg.path().join(".x")).unwrap(), "hi");
}

#[test]
fn when_list_of_maps_is_or() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(
        &dir,
        "a.yaml",
        &format!(
            "- type: file\n  path: .x\n  content: hi\n  when: [{{confdir: /nope}}, {{confdir: \"{}\"}}]\n",
            dir.display()
        ),
    );
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert!(xdg.path().join(".x").exists());
}

#[test]
fn group_when_and_directive_when_conjoin() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    // Group `when` fails: the directive is skipped even though its own
    // `when` would match.
    write(
        &dir,
        "a.yaml",
        &format!(
            "when: {{confdir: /nonexistent}}\ndirectives:\n- type: file\n  path: .x\n  content: hi\n  when: {{confdir: \"{}\"}}\n",
            dir.display()
        ),
    );
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert!(!xdg.path().join(".x").exists());
}

#[test]
fn verbose_lists_skipped_normal_hides_them() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(
        &dir,
        "a.yaml",
        &format!(
            "{}- type: file\n  path: .s\n  content: x\n  when: {{confdir: /nonexistent}}\n",
            file_group(".y", "yo")
        ),
    );
    let out = run(&xdg);
    assert!(!stdout(&out).contains("skipped"), "{}", stdout(&out));
    let out = run_args(&xdg, &["-v"]);
    let stdout = stdout(&out);
    assert!(stdout.contains(".s: skipped"), "{stdout}");
    assert!(stdout.contains(".y: missing"), "{stdout}");
}

#[test]
fn source_payload_is_applied() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    fs::create_dir(dir.join("files")).unwrap();
    write(&dir.join("files"), "gitconfig", "payload\n");
    write(
        &dir,
        "a.yaml",
        "- type: file\n  path: .x\n  source: files/gitconfig\n",
    );
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(
        fs::read_to_string(xdg.path().join(".x")).unwrap(),
        "payload\n"
    );
}

#[test]
fn source_escaping_config_dir_is_a_load_error() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        "- type: file\n  path: .x\n  source: ../outside\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("escapes"), "{}", stderr(&out));
}

#[test]
fn content_and_source_together_is_a_load_error() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        "- type: file\n  path: .x\n  content: y\n  source: p\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(
        stderr(&out).contains("mutually exclusive"),
        "{}",
        stderr(&out)
    );
}

#[test]
fn mode_is_written_and_repaired() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        "- type: file\n  path: .x\n  content: hi\n  mode: \"600\"\n",
    );
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let mode = fs::metadata(xdg.path().join(".x"))
        .unwrap()
        .permissions()
        .mode()
        & 0o777;
    assert_eq!(mode, 0o600);
}

#[test]
fn differing_mode_is_drift_and_apply_fixes() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        "- type: file\n  path: .x\n  content: hi\n  mode: \"600\"\n",
    );
    let x = xdg.path().join(".x");
    write(xdg.path(), ".x", "hi");
    fs::set_permissions(&x, fs::Permissions::from_mode(0o644)).unwrap();
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    assert!(
        stdout(&out).contains("mode is 0644, expected 0600"),
        "{}",
        stdout(&out)
    );
    let out = run_args(&xdg, &["-a"]);
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(
        fs::metadata(&x).unwrap().permissions().mode() & 0o777,
        0o600
    );
}

#[test]
fn absolute_path_checks_locally_without_elevation() {
    let xdg = tempfile::tempdir().unwrap();
    let target = xdg.path().join("etc/foo.conf");
    write(
        &confdir(&xdg),
        "sys.yaml",
        &file_group(&target.display().to_string(), "hi"),
    );
    // No front-end on PATH at all — a missing target needs no elevation.
    let empty = tempfile::tempdir().unwrap();
    let out = keepakonf_in(&xdg)
        .env("PATH", empty.path())
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(1), "{}", stderr(&out));
    assert!(
        stdout(&out).contains(&format!("{}: missing", target.display())),
        "{}",
        stdout(&out)
    );
}

#[test]
fn absolute_path_applies_through_the_helper() {
    let xdg = tempfile::tempdir().unwrap();
    let target = xdg.path().join("etc/foo.conf");
    write(
        &confdir(&xdg),
        "sys.yaml",
        &format!(
            "{}\n  mode: \"600\"\n",
            file_group(&target.display().to_string(), "hi").trim_end()
        ),
    );
    let front = sudo_only_dir();
    let out = keepakonf_in(&xdg)
        .env("PATH", front.path())
        .arg("-a")
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(fs::read_to_string(&target).unwrap(), "hi");
    assert_eq!(
        fs::metadata(&target).unwrap().permissions().mode() & 0o777,
        0o600
    );
    assert!(stdout(&out).contains("sys: converged"), "{}", stdout(&out));
}

#[test]
fn apply_without_frontend_reports_elevation_unavailable() {
    if as_root() {
        return;
    }
    let xdg = tempfile::tempdir().unwrap();
    let target = xdg.path().join("etc/foo.conf");
    write(
        &confdir(&xdg),
        "sys.yaml",
        &file_group(&target.display().to_string(), "hi"),
    );
    let empty = tempfile::tempdir().unwrap();
    let out = keepakonf_in(&xdg)
        .env("PATH", empty.path())
        .arg("-a")
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(
        stdout.contains("not applied: elevation unavailable"),
        "{stdout}"
    );
    assert!(stdout.contains("sudo keepakonf"), "{stdout}");
    assert!(!target.exists());
}

#[test]
fn restricted_system_read_reports_cleanly_through_helper() {
    if as_root() {
        return;
    }
    let xdg = tempfile::tempdir().unwrap();
    let locked = xdg.path().join("locked");
    fs::create_dir(&locked).unwrap();
    let target = locked.join("f");
    write(
        &confdir(&xdg),
        "sys.yaml",
        &file_group(&target.display().to_string(), "hi"),
    );
    fs::set_permissions(&locked, fs::Permissions::from_mode(0o000)).unwrap();
    // The read is restricted even for the fake-unprivileged helper —
    // the run must report a clean error, not crash or prompt.
    let front = sudo_only_dir();
    let out = keepakonf_in(&xdg)
        .env("PATH", front.path())
        .arg("-n")
        .output()
        .unwrap();
    fs::set_permissions(&locked, fs::Permissions::from_mode(0o755)).unwrap();
    assert_eq!(out.status.code(), Some(1));
    assert!(stdout(&out).contains("error:"), "{}", stdout(&out));
}

#[test]
fn skipped_system_directive_never_elevates() {
    let xdg = tempfile::tempdir().unwrap();
    let target = xdg.path().join("etc/foo.conf");
    write(
        &confdir(&xdg),
        "sys.yaml",
        &format!(
            "- type: file\n  path: {}\n  content: hi\n  when: {{confdir: /nonexistent/definitely}}\n",
            target.display()
        ),
    );
    let front = sudo_only_dir();
    let out = keepakonf_in(&xdg)
        .env("PATH", front.path())
        .arg("-a")
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert!(
        !front.path().join("argv.log").exists(),
        "a skipped directive must not spawn the helper"
    );
}

#[test]
fn tilde_user_resolves_under_that_users_home() {
    if as_root() {
        return;
    }
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "sys.yaml",
        "- type: file\n  path: ~root/x\n  content: hi\n",
    );
    // Unprivileged, /root can't even be stat'ed — through the helper
    // (fake, still unprivileged) the run reports a clean error.
    let front = sudo_only_dir();
    let out = keepakonf_in(&xdg)
        .env("PATH", front.path())
        .arg("-n")
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    assert!(stdout.contains("/root/x"), "{stdout}");
    assert!(stdout.contains("error:"), "{stdout}");
}

#[test]
fn user_self_is_plain_user_scope() {
    let me = keepakonf::users::by_uid(keepakonf::users::euid().unwrap()).unwrap();
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        &format!(
            "- type: file\n  path: .x\n  content: hi\n  user: {}\n",
            me.name
        ),
    );
    // `user: <self>` resolves under HOME and never touches the helper —
    // even with no front-end on PATH.
    let empty = tempfile::tempdir().unwrap();
    let out = keepakonf_in(&xdg)
        .env("PATH", empty.path())
        .arg("-a")
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert_eq!(fs::read_to_string(xdg.path().join(".x")).unwrap(), "hi");
}

#[test]
fn user_on_absolute_path_owns_the_file() {
    use std::os::unix::fs::MetadataExt;
    let me = keepakonf::users::by_uid(keepakonf::users::euid().unwrap()).unwrap();
    let xdg = tempfile::tempdir().unwrap();
    let target = xdg.path().join("etc/foo.conf");
    write(
        &confdir(&xdg),
        "sys.yaml",
        &format!(
            "- type: file\n  path: {}\n  content: hi\n  user: {}\n",
            target.display(),
            me.name
        ),
    );
    // `user:` is an ownership override: the write goes through the helper
    // (fake — unprivileged, so chown-to-self is the observable assertion).
    let front = sudo_only_dir();
    let out = keepakonf_in(&xdg)
        .env("PATH", front.path())
        .arg("-a")
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let md = fs::metadata(&target).unwrap();
    assert_eq!((md.uid(), md.gid()), (me.uid, me.gid));
}

#[test]
fn unknown_user_is_a_load_error() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        "- type: file\n  path: x\n  content: y\n  user: keepakonf-no-such-user\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("unknown user"), "{}", stderr(&out));
}

#[test]
fn group_in_own_groups_applies_locally() {
    let me = keepakonf::users::by_uid(keepakonf::users::euid().unwrap()).unwrap();
    let gname = keepakonf::users::group_name(me.gid).unwrap();
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        &format!("- type: file\n  path: .x\n  content: hi\n  group: {gname}\n"),
    );
    // Own group — chgrp needs no helper: no front-end required on PATH.
    let empty = tempfile::tempdir().unwrap();
    let out = keepakonf_in(&xdg)
        .env("PATH", empty.path())
        .arg("-a")
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    use std::os::unix::fs::MetadataExt;
    let md = fs::metadata(xdg.path().join(".x")).unwrap();
    assert_eq!((md.uid(), md.gid()), (me.uid, me.gid));
}

#[test]
fn group_outside_own_groups_goes_through_the_helper() {
    if as_root() {
        return;
    }
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        "- type: file\n  path: .x\n  content: hi\n  group: root\n",
    );
    // `group: root` is not chgrp-able unprivileged — the write routes
    // through the helper. The fake helper can't chown either, but the
    // argv log proves the op was root-mediated and the error is clean.
    let front = sudo_only_dir();
    let out = keepakonf_in(&xdg)
        .env("PATH", front.path())
        .arg("-a")
        .output()
        .unwrap();
    assert!(front.path().join("argv.log").exists());
    assert_eq!(out.status.code(), Some(1));
    assert!(stdout(&out).contains("error:"), "{}", stdout(&out));
}

#[test]
fn group_on_absolute_path_is_group_owned() {
    use std::os::unix::fs::MetadataExt;
    let me = keepakonf::users::by_uid(keepakonf::users::euid().unwrap()).unwrap();
    let gname = keepakonf::users::group_name(me.gid).unwrap();
    let xdg = tempfile::tempdir().unwrap();
    let target = xdg.path().join("etc/foo.conf");
    write(
        &confdir(&xdg),
        "sys.yaml",
        &format!(
            "- type: file\n  path: {}\n  content: hi\n  group: {gname}\n",
            target.display()
        ),
    );
    let front = sudo_only_dir();
    let out = keepakonf_in(&xdg)
        .env("PATH", front.path())
        .arg("-a")
        .output()
        .unwrap();
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let md = fs::metadata(&target).unwrap();
    assert_eq!(md.gid(), me.gid);
}

#[test]
fn unknown_group_is_a_load_error() {
    let xdg = tempfile::tempdir().unwrap();
    write(
        &confdir(&xdg),
        "a.yaml",
        "- type: file\n  path: x\n  content: y\n  group: keepakonf-no-such-group\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("unknown group"), "{}", stderr(&out));
}
