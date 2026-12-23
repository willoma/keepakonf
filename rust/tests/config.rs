use std::fs;
use std::path::{Path, PathBuf};
use std::process::{Command, Output};

use tempfile::TempDir;

fn keepakonf_in(xdg: &TempDir) -> Command {
    let mut cmd = Command::new(env!("CARGO_BIN_EXE_keepakonf"));
    cmd.env("XDG_CONFIG_HOME", xdg.path());
    // Directive paths resolve under the target user's home — keep checks out
    // of the real one.
    cmd.env("HOME", xdg.path());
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
fn empty_config_conforms() {
    let xdg = tempfile::tempdir().unwrap();
    write(&confdir(&xdg), "keepakonf.yaml", "");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert!(stdout(&out).contains("conforms"));
}

#[test]
fn groups_report_in_dependency_order() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    let drifted = "- type: file\n  path: .missing\n  content: hi\n";
    write(
        &dir,
        "desk.yaml",
        &format!("description: Desktop\ndepends: base\ndirectives:\n{drifted}"),
    );
    write(
        &dir,
        "aaa.yaml",
        &format!("depends: base\ndirectives:\n{drifted}"),
    );
    write(&dir, "base.yaml", drifted);
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    let stdout = stdout(&out);
    let (base, aaa, desk) = (
        stdout.find("base:").unwrap(),
        stdout.find("aaa:").unwrap(),
        stdout.find("desk:").unwrap(),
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
fn group_when_with_unknown_var_fails_loudly() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "when: {hostnam: x}\ndirectives: []\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("hostnam"), "{}", stderr(&out));
    assert!(stderr(&out).contains("a.yaml"), "{}", stderr(&out));
}

#[test]
fn directive_when_with_unknown_var_fails_loudly() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(
        &dir,
        "a.yaml",
        "- type: file\n  path: .x\n  content: hi\n  when: {hostnam: x}\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("hostnam"), "{}", stderr(&out));
    assert!(stderr(&out).contains("directive #0"), "{}", stderr(&out));
}

#[test]
fn malformed_group_when_fails_loudly() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "when: hostname\ndirectives: []\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("when"), "{}", stderr(&out));
}

#[test]
fn unconsumed_group_defaults_warn_but_load() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "user: willow\ndirectives: []\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert!(stderr(&out).contains("'user'"), "{}", stderr(&out));
    assert!(stderr(&out).contains("never consumed"), "{}", stderr(&out));
}

#[test]
fn unconsumed_keepakonf_yaml_defaults_warn_but_load() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "defaults: {user: willow}\n");
    write(&dir, "a.yaml", "[]\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(0));
    assert!(stderr(&out).contains("'user'"), "{}", stderr(&out));
    assert!(stderr(&out).contains("never consumed"), "{}", stderr(&out));
}

#[test]
fn reserved_names_cannot_be_defaults() {
    for yaml in [
        "defaults: {type: file}\n",
        "defaults: {when: {hostname: x}}\n",
    ] {
        let xdg = tempfile::tempdir().unwrap();
        let dir = confdir(&xdg);
        write(&dir, "keepakonf.yaml", yaml);
        write(&dir, "a.yaml", "[]\n");
        let out = run(&xdg);
        assert_eq!(out.status.code(), Some(2), "{yaml}");
        assert!(
            stderr(&out).contains("reserved"),
            "{yaml}: {}",
            stderr(&out)
        );
    }
}

#[test]
fn reserved_names_cannot_be_group_defaults() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "type: file\ndirectives: []\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("reserved"), "{}", stderr(&out));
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

#[test]
fn bad_directive_names_group_index_and_key() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(
        &dir,
        "base.yaml",
        "- type: file\n  path: .x\n  content: hi\n- type: file\n  path: .y\n  content: yo\n  format: 'ini'\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    let stderr = stderr(&out);
    assert!(stderr.contains("base.yaml"), "{stderr}");
    assert!(stderr.contains("group 'base'"), "{stderr}");
    assert!(stderr.contains("directive #1"), "{stderr}");
    assert!(stderr.contains("'format'"), "{stderr}");
    assert!(stderr.contains("not implemented"), "{stderr}");
}

#[test]
fn non_map_directive_is_an_error() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "- just a string\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("expected a map"));
}

#[test]
fn directive_without_type_is_an_error() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "- path: .x\n  content: hi\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("missing required 'type'"));
}

#[test]
fn reserved_directive_types_fail_loudly() {
    for ty in ["package", "dconf"] {
        let xdg = tempfile::tempdir().unwrap();
        let dir = confdir(&xdg);
        write(&dir, "keepakonf.yaml", "");
        write(&dir, "a.yaml", &format!("- type: {ty}\n"));
        let out = run(&xdg);
        assert_eq!(out.status.code(), Some(2), "{ty}");
        assert!(stderr(&out).contains("not implemented"), "{ty}");
    }
}

#[test]
fn unknown_directive_type_names_the_bad_type() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(&dir, "a.yaml", "- type: bogus\n");
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    let stderr = stderr(&out);
    assert!(
        stderr.contains("unknown directive type 'bogus'"),
        "{stderr}"
    );
}

#[test]
fn absolute_file_path_is_system_scope() {
    // `/etc/fstab` is a real file — check reports drift (content differs)
    // unprivileged, not a load error.
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(
        &dir,
        "a.yaml",
        "- type: file\n  path: /etc/fstab\n  content: x\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(1));
    let stdout = String::from_utf8_lossy(&out.stdout);
    assert!(stdout.contains("/etc/fstab"), "{stdout}");
}

#[test]
fn file_path_escaping_home_is_an_error() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = confdir(&xdg);
    write(&dir, "keepakonf.yaml", "");
    write(
        &dir,
        "a.yaml",
        "- type: file\n  path: ../elsewhere\n  content: x\n",
    );
    let out = run(&xdg);
    assert_eq!(out.status.code(), Some(2));
    assert!(stderr(&out).contains("escapes"));
}

#[test]
fn file_directive_requires_path_and_content() {
    for directives in ["- type: file\n  content: x\n", "- type: file\n  path: .x\n"] {
        let xdg = tempfile::tempdir().unwrap();
        let dir = confdir(&xdg);
        write(&dir, "keepakonf.yaml", "");
        write(&dir, "a.yaml", directives);
        let out = run(&xdg);
        assert_eq!(out.status.code(), Some(2), "{directives}");
        assert!(stderr(&out).contains("requires"), "{directives}");
    }
}
