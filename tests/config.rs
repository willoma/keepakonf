use std::fs;
use std::path::{Path, PathBuf};
use std::process::{Command, Output};

use tempfile::TempDir;

fn keepakonf_in(xdg: &TempDir) -> Command {
    let mut cmd = Command::new(env!("CARGO_BIN_EXE_keepakonf"));
    cmd.env("XDG_CONFIG_HOME", xdg.path());
    cmd
}

/// An empty config directory under the temp XDG root.
fn confdir(xdg: &TempDir) -> PathBuf {
    let dir = xdg.path().join("keepakonf");
    fs::create_dir_all(&dir).unwrap();
    dir
}

fn write(dir: &Path, name: &str, content: &str) {
    fs::write(dir.join(name), content).unwrap();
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

#[test]
fn missing_config_dir() {
    let xdg = tempfile::tempdir().unwrap();
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("config directory not found"));
}

#[test]
fn missing_keepakonf_yaml() {
    let xdg = tempfile::tempdir().unwrap();
    confdir(&xdg);
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("keepakonf.yaml"));
}

#[test]
fn empty_config_lists_no_groups() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "keepakonf.yaml", "");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert!(stdout(&out).contains("0 group(s)"));
}

#[test]
fn groups_load_in_dependency_order() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(
        &dir,
        "desk.yaml",
        "description: Desktop\ndepends: base\ndirectives: []\n",
    );
    write(&dir, "aaa.yaml", "depends: base\ndirectives: []\n");
    write(
        &dir,
        "base.yaml",
        "- type: file\n  path: .x\n  content: hi\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    let stdout = stdout(&out);
    let (base, aaa, desk) = (
        stdout.find("base").unwrap(),
        stdout.find("aaa").unwrap(),
        stdout.find("desk").unwrap(),
    );
    assert!(base < aaa && aaa < desk, "unexpected order: {stdout}");
}

#[test]
fn depends_unknown_group() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "depends: nope\ndirectives: []\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("unknown dependency 'nope'"));
}

#[test]
fn depends_cycle() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "depends: b\ndirectives: []\n");
    write(&dir, "b.yaml", "depends: a\ndirectives: []\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("cycle"));
}

#[test]
fn yml_extension_is_an_error() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "base.yml", "[]\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("rename"));
}

#[test]
fn non_yaml_top_level_file_is_an_error() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "notes.txt", "hi\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("top level"));
}

#[test]
fn subdirectory_files_are_ignored() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "base.yaml", "[]\n");
    fs::create_dir(dir.join("files")).unwrap();
    write(&dir.join("files"), "payload.txt", "x\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
}

#[test]
fn group_when_fails_loudly() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "when: {hostname: x}\ndirectives: []\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("'when'"));
}

#[test]
fn item_when_fails_loudly() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(
        &dir,
        "a.yaml",
        "- type: file\n  path: .x\n  content: hi\n  when: {hostname: x}\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("'when'"));
}

#[test]
fn group_level_defaults_fail_loudly() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "user: willow\ndirectives: []\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("argument defaults"));
}

#[test]
fn keepakonf_yaml_defaults_fail_loudly() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "defaults: {user: willow}\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("defaults"));
}

#[test]
fn unknown_keepakonf_yaml_key_warns_but_loads() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "future_key: 1\n");
    write(&dir, "a.yaml", "[]\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert!(stderr(&out).contains("unknown key 'future_key'"));
}

#[test]
fn newer_version_warns_but_loads() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "version: '99.0.0'\n");
    write(&dir, "a.yaml", "[]\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert!(stderr(&out).contains("99.0.0"));
}

#[test]
fn invalid_yaml_is_an_error() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "- [unclosed\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("invalid YAML"));
}

#[test]
fn directives_must_be_a_list() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "directives: nope\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("'directives' must be a list"));
}
