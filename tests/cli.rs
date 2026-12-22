use std::process::Command;

fn keepakonf() -> Command {
    Command::new(env!("CARGO_BIN_EXE_keepakonf"))
}

fn stderr(out: &std::process::Output) -> String {
    String::from_utf8_lossy(&out.stderr).into_owned()
}

#[test]
fn version() {
    let out = keepakonf().arg("--version").output().unwrap();
    assert!(out.status.success());
    assert_eq!(
        String::from_utf8_lossy(&out.stdout).trim(),
        format!("keepakonf {}", env!("CARGO_PKG_VERSION"))
    );
}

#[test]
fn help() {
    let out = keepakonf().arg("--help").output().unwrap();
    assert!(out.status.success());
    let stdout = String::from_utf8_lossy(&out.stdout);
    for expected in [
        "init",
        "sync",
        "context",
        "--apply",
        "--no-apply",
        "--group",
    ] {
        assert!(stdout.contains(expected), "missing {expected}");
    }
}

#[test]
fn init_is_not_implemented() {
    for argv in [vec!["init"], vec!["init", "https://example.com/cfg.git"]] {
        let out = keepakonf().args(&argv).output().unwrap();
        assert_eq!(out.status.code(), Some(2));
        assert!(stderr(&out).contains("not implemented"));
    }
}

#[test]
fn sync_is_not_implemented() {
    for argv in [vec!["sync"], vec!["sync", "https://example.com/cfg.git"]] {
        let out = keepakonf().args(&argv).output().unwrap();
        assert_eq!(out.status.code(), Some(2));
        assert!(stderr(&out).contains("not implemented"));
    }
}

#[test]
fn bare_run_needs_a_config_dir() {
    let xdg = tempfile::tempdir().unwrap();
    for argv in [
        vec![],
        vec!["-a"],
        vec!["-n"],
        vec!["--apply"],
        vec!["--no-apply"],
    ] {
        let out = keepakonf()
            .env("XDG_CONFIG_HOME", xdg.path())
            .args(&argv)
            .output()
            .unwrap();
        assert_eq!(out.status.code(), Some(2));
        assert!(stderr(&out).contains("config directory not found"));
    }
}

#[test]
fn unmatched_group_pattern_is_an_error() {
    let xdg = tempfile::tempdir().unwrap();
    let dir = xdg.path().join("keepakonf");
    std::fs::create_dir_all(&dir).unwrap();
    std::fs::write(dir.join("keepakonf.yaml"), "").unwrap();
    std::fs::write(dir.join("base.yaml"), "[]\n").unwrap();
    for argv in [vec!["-g", "desktop"], vec!["--group", "desk*"]] {
        let out = keepakonf()
            .env("XDG_CONFIG_HOME", xdg.path())
            .env("HOME", xdg.path())
            .args(&argv)
            .output()
            .unwrap();
        assert_eq!(out.status.code(), Some(2));
        let stderr = stderr(&out);
        assert!(stderr.contains("no group matches"), "{stderr}");
        assert!(stderr.contains("base"), "{stderr}");
    }
}

#[test]
fn apply_and_no_apply_conflict() {
    let out = keepakonf().args(["-a", "-n"]).output().unwrap();
    assert_eq!(out.status.code(), Some(2));
}

#[test]
fn verbose_and_quiet_conflict() {
    let out = keepakonf().args(["-v", "-q"]).output().unwrap();
    assert_eq!(out.status.code(), Some(2));
}

#[test]
fn run_flags_cannot_combine_with_subcommands() {
    for argv in [
        vec!["-a", "init"],
        vec!["-n", "context"],
        vec!["-g", "desktop", "sync"],
        vec!["init", "-a"],
    ] {
        let out = keepakonf().args(&argv).output().unwrap();
        assert_eq!(out.status.code(), Some(2));
    }
}

#[test]
fn verbosity_is_global() {
    for argv in [vec!["-v", "init"], vec!["init", "-v"]] {
        let out = keepakonf().args(&argv).output().unwrap();
        assert_eq!(out.status.code(), Some(2));
        assert!(stderr(&out).contains("not implemented"));
    }
}

#[test]
fn positional_groups_are_rejected() {
    let out = keepakonf().arg("desktop").output().unwrap();
    assert_eq!(out.status.code(), Some(2));
}
