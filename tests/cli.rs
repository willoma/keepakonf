use std::process::Command;

fn keepakonf() -> Command {
    Command::new(env!("CARGO_BIN_EXE_keepakonf"))
}

#[test]
fn version() {
    let out = keepakonf().arg("--version").output().unwrap();
    assert!(out.status.success());
    assert_eq!(
        String::from_utf8_lossy(&out.stdout).trim(),
        "keepakonf 0.0.1"
    );
}

#[test]
fn help() {
    let out = keepakonf().arg("--help").output().unwrap();
    assert!(out.status.success());
    let stdout = String::from_utf8_lossy(&out.stdout);
    assert!(stdout.contains("--yes"));
    assert!(stdout.contains("--info"));
    assert!(stdout.contains("--init"));
    assert!(stdout.contains("--sync"));
}

#[test]
fn init_is_not_implemented() {
    for argv in [vec!["--init"], vec!["--init=https://example.com/cfg.git"]] {
        let out = keepakonf().args(&argv).output().unwrap();
        assert_eq!(out.status.code(), Some(2));
        assert!(String::from_utf8_lossy(&out.stderr).contains("not implemented"));
    }
}

#[test]
fn sync_is_not_implemented() {
    for argv in [vec!["--sync"], vec!["--sync=https://example.com/cfg.git"]] {
        let out = keepakonf().args(&argv).output().unwrap();
        assert_eq!(out.status.code(), Some(2));
        assert!(String::from_utf8_lossy(&out.stderr).contains("not implemented"));
    }
}

#[test]
fn bare_run_is_not_implemented_yet() {
    let out = keepakonf().output().unwrap();
    assert_eq!(out.status.code(), Some(2));
}

#[test]
fn verbose_and_quiet_conflict() {
    let out = keepakonf().args(["-v", "-q"]).output().unwrap();
    assert_eq!(out.status.code(), Some(2));
}
