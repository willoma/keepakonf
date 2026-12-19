use std::process::{Command, Output};

use tempfile::TempDir;

fn keepakonf_in(xdg: &TempDir) -> Command {
    let mut cmd = Command::new(env!("CARGO_BIN_EXE_keepakonf"));
    cmd.env("XDG_CONFIG_HOME", xdg.path());
    cmd
}

fn stdout(out: &Output) -> String {
    String::from_utf8_lossy(&out.stdout).into_owned()
}

#[test]
fn info_dumps_context_without_a_config_dir() {
    let xdg = tempfile::tempdir().unwrap();
    let out = keepakonf_in(&xdg).arg("info").output().unwrap();
    assert_eq!(out.status.code(), Some(0));
    let stdout = stdout(&out);
    for field in [
        "version: 0.0.1",
        "hostname:",
        "distribution:",
        "distribution_family:",
        "codename:",
        "confdir:",
    ] {
        assert!(stdout.contains(field), "missing {field} in:\n{stdout}");
    }
}

#[test]
fn info_reflects_xdg_config_home() {
    let xdg = tempfile::tempdir().unwrap();
    let out = keepakonf_in(&xdg).arg("info").output().unwrap();
    let expected = format!("confdir: {}/keepakonf", xdg.path().display());
    assert!(stdout(&out).contains(&expected));
}
