use std::fs;
use std::io::Write;
use std::os::unix::fs::PermissionsExt;
use std::path::Path;
use std::process::{Command, Output, Stdio};

use tempfile::TempDir;

/// A fake elevation front-end — skips its leading flags, execs the rest;
/// the helper runs unprivileged but through the real protocol.
const FAKE_FRONTEND: &str = r#"#!/bin/sh
while [ $# -gt 0 ] && [ "${1#-}" != "$1" ]; do shift; done
exec "$@"
"#;

/// A fake `visudo` — exits with the given status, ignoring the file.
fn fake_tool(dir: &TempDir, name: &str, script: &str) {
    let path = dir.path().join(name);
    fs::write(&path, script).unwrap();
    fs::set_permissions(&path, fs::Permissions::from_mode(0o755)).unwrap();
}

fn frontend_dir(names: &[&str]) -> TempDir {
    let dir = tempfile::tempdir().unwrap();
    for name in names {
        fake_tool(&dir, name, FAKE_FRONTEND);
    }
    dir
}

fn as_root() -> bool {
    keepakonf::users::euid() == Some(0)
}

fn stderr(out: &Output) -> String {
    String::from_utf8_lossy(&out.stderr).into_owned()
}

fn stdout(out: &Output) -> String {
    String::from_utf8_lossy(&out.stdout).into_owned()
}

fn run_pw(path: &Path, sysroot: &Path, args: &[&str], input: Option<&str>) -> Output {
    let mut cmd = Command::new(env!("CARGO_BIN_EXE_keepakonf"));
    cmd.env("PATH", path)
        .env("KEEPAKONF_SYSROOT", sysroot)
        .args(args)
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());
    if input.is_some() {
        cmd.stdin(Stdio::piped());
    }
    let mut child = cmd.spawn().unwrap();
    if let Some(text) = input {
        child
            .stdin
            .as_mut()
            .unwrap()
            .write_all(text.as_bytes())
            .unwrap();
    }
    child.wait_with_output().unwrap()
}

#[test]
fn status_reports_nothing_and_exits_1() {
    let path = tempfile::tempdir().unwrap();
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(path.path(), sysroot.path(), &["passwordless"], None);
    assert_eq!(out.status.code(), Some(1));
    assert!(
        stdout(&out).contains("no passwordless grant"),
        "{}",
        stdout(&out)
    );
}

#[test]
fn enable_installs_a_valid_sudo_grant() {
    if as_root() {
        return;
    }
    let me = keepakonf::users::by_uid(keepakonf::users::euid().unwrap()).unwrap();
    let path = frontend_dir(&["sudo"]);
    fake_tool(&path, "visudo", "#!/bin/sh\nexit 0\n");
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("y\n"),
    );
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let file = sysroot.path().join("etc/sudoers.d/keepakonf");
    let content = fs::read_to_string(&file).unwrap();
    assert!(
        content.contains(&format!("{} ALL=(root) NOPASSWD:", me.name)),
        "{content}"
    );
    assert!(content.contains("--system-helper"), "{content}");
    assert_eq!(
        fs::metadata(&file).unwrap().permissions().mode() & 0o777,
        0o440
    );
    let out = run_pw(path.path(), sysroot.path(), &["passwordless"], None);
    assert_eq!(out.status.code(), Some(0));
    assert!(stdout(&out).contains("sudo"), "{}", stdout(&out));
    assert!(
        stdout(&out).contains("/etc/sudoers.d/keepakonf"),
        "{}",
        stdout(&out)
    );
}

#[test]
fn enable_declined_installs_nothing() {
    if as_root() {
        return;
    }
    let path = frontend_dir(&["sudo"]);
    fake_tool(&path, "visudo", "#!/bin/sh\nexit 0\n");
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("n\n"),
    );
    assert_eq!(out.status.code(), Some(1));
    assert!(!sysroot.path().join("etc/sudoers.d/keepakonf").exists());
}

#[test]
fn enable_is_idempotent_and_disable_revokes() {
    if as_root() {
        return;
    }
    let path = frontend_dir(&["sudo"]);
    fake_tool(&path, "visudo", "#!/bin/sh\nexit 0\n");
    let sysroot = tempfile::tempdir().unwrap();
    let file = sysroot.path().join("etc/sudoers.d/keepakonf");
    for _ in 0..2 {
        let out = run_pw(
            path.path(),
            sysroot.path(),
            &["passwordless", "enable"],
            Some("y\n"),
        );
        assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    }
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("y\n"),
    );
    assert!(
        stdout(&out).contains("already installed"),
        "{}",
        stdout(&out)
    );
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "disable"],
        None,
    );
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    assert!(!file.exists());
    let out = run_pw(path.path(), sysroot.path(), &["passwordless"], None);
    assert_eq!(out.status.code(), Some(1));
}

#[test]
fn disable_without_a_grant_is_a_noop() {
    if as_root() {
        return;
    }
    let path = frontend_dir(&["sudo"]);
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "disable"],
        None,
    );
    assert_eq!(out.status.code(), Some(0));
    assert!(
        stdout(&out).contains("no passwordless grant"),
        "{}",
        stdout(&out)
    );
}

#[test]
fn visudo_rejection_blocks_the_install() {
    if as_root() {
        return;
    }
    let path = frontend_dir(&["sudo"]);
    fake_tool(
        &path,
        "visudo",
        "#!/bin/sh\necho 'parse error' >&2\nexit 1\n",
    );
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("y\n"),
    );
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("visudo"), "{}", stderr(&out));
    assert!(!sysroot.path().join("etc/sudoers.d/keepakonf").exists());
}

#[test]
fn pkexec_installs_rules_and_policy() {
    if as_root() {
        return;
    }
    let me = keepakonf::users::by_uid(keepakonf::users::euid().unwrap()).unwrap();
    let path = frontend_dir(&["pkexec"]);
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("y\n"),
    );
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let rules = sysroot
        .path()
        .join("etc/polkit-1/rules.d/50-keepakonf.rules");
    let content = fs::read_to_string(&rules).unwrap();
    assert!(
        content.contains("io.github.willoma.keepakonf.helper"),
        "{content}"
    );
    assert!(
        content.contains(&format!("subject.user == \"{}\"", me.name)),
        "{content}"
    );
    // The named action must be installed first — the grant is
    // meaningless without it.
    let policy = sysroot
        .path()
        .join("usr/share/polkit-1/actions/io.github.willoma.keepakonf.helper.policy");
    assert!(policy.exists(), "the .policy action was not installed");
    let out = run_pw(path.path(), sysroot.path(), &["passwordless"], None);
    assert!(stdout(&out).contains("pkexec"), "{}", stdout(&out));
}

#[test]
fn doas_ensures_then_removes_one_line() {
    if as_root() {
        return;
    }
    let me = keepakonf::users::by_uid(keepakonf::users::euid().unwrap()).unwrap();
    let path = frontend_dir(&["doas"]);
    let sysroot = tempfile::tempdir().unwrap();
    let conf = sysroot.path().join("etc/doas.conf");
    fs::create_dir_all(conf.parent().unwrap()).unwrap();
    fs::write(&conf, "# mine\npermit nobody as root\n").unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("y\n"),
    );
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let text = fs::read_to_string(&conf).unwrap();
    assert!(text.contains("# mine"), "{text}");
    assert!(
        text.contains(&format!("permit nopass {} as root cmd", me.name)),
        "{text}"
    );
    assert!(text.contains("--system-helper"), "{text}");
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "disable"],
        None,
    );
    assert_eq!(out.status.code(), Some(0), "{}", stderr(&out));
    let text = fs::read_to_string(&conf).unwrap();
    assert!(text.contains("# mine"), "{text}");
    assert!(text.contains("permit nobody as root"), "{text}");
    assert!(!text.contains("nopass"), "{text}");
}

#[test]
fn run0_refuses_plainly() {
    if as_root() {
        return;
    }
    let path = frontend_dir(&["run0"]);
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("y\n"),
    );
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("run0"), "{}", stderr(&out));
    assert!(stderr(&out).contains("manage-units"), "{}", stderr(&out));
}

#[test]
fn no_frontend_errors() {
    if as_root() {
        return;
    }
    let path = tempfile::tempdir().unwrap();
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("y\n"),
    );
    assert_eq!(out.status.code(), Some(2));
    assert!(
        stderr(&out).contains("no elevation front-end"),
        "{}",
        stderr(&out)
    );
}

#[test]
fn root_is_refused() {
    if !as_root() {
        return;
    }
    let path = frontend_dir(&["sudo"]);
    let sysroot = tempfile::tempdir().unwrap();
    let out = run_pw(
        path.path(),
        sysroot.path(),
        &["passwordless", "enable"],
        Some("y\n"),
    );
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("root"), "{}", stderr(&out));
}
