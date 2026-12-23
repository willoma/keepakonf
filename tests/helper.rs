//! End-to-end coverage of the system-helper protocol: the real binary in
//! `--system-helper` mode, fed requests over stdin. Unprivileged — the
//! helper executes ops as the test user; elevation itself is untestable
//! in CI.

use std::io::{BufRead, BufReader, Write};
use std::process::{Child, Command, Stdio};

use std::path::Path;

use keepakonf::elevate::{Elevation, HELPER_ARG, Helper, Reply, Request, SysOp, SysVerdict};

fn helper() -> (Child, impl Write, impl Iterator<Item = Reply>) {
    let mut child = Command::new(env!("CARGO_BIN_EXE_keepakonf"))
        .arg(HELPER_ARG)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .unwrap();
    let stdin = child.stdin.take().unwrap();
    let replies = BufReader::new(child.stdout.take().unwrap())
        .lines()
        .map(|l| serde_json::from_str(&l.unwrap()).expect("every helper line is a reply"));
    (child, stdin, replies)
}

fn send(stdin: &mut impl Write, request: &Request) {
    writeln!(stdin, "{}", serde_json::to_string(request).unwrap()).unwrap();
    stdin.flush().unwrap();
}

#[test]
fn check_apply_check_round_trip() {
    let dir = tempfile::tempdir().unwrap();
    let target = dir.path().join("etc/motd");
    let op = SysOp::FullCopy {
        path: target.clone(),
        content: b"hello system".to_vec(),
        mode: Some(0o644),
    };
    let (mut child, mut stdin, mut replies) = helper();

    // Missing target drifts.
    send(&mut stdin, &Request::Check(op.clone()));
    assert!(
        matches!(replies.next().unwrap(), Reply::Verdict(SysVerdict::Drifted { ref summary, .. }) if summary == "missing"),
        "missing target should drift"
    );

    // Apply writes it — parent dirs included.
    send(&mut stdin, &Request::Apply(op.clone()));
    assert!(
        matches!(replies.next().unwrap(), Reply::Applied(Ok(()))),
        "apply should succeed"
    );
    assert_eq!(std::fs::read(&target).unwrap(), b"hello system");

    // Now it conforms — and the apply created the missing parent dir.
    send(&mut stdin, &Request::Check(op.clone()));
    assert!(
        matches!(
            replies.next().unwrap(),
            Reply::Verdict(SysVerdict::Conforms)
        ),
        "written target should conform"
    );

    // Mode drift is detected.
    let SysOp::FullCopy { path, content, .. } = op;
    let op_mode = SysOp::FullCopy {
        path,
        content,
        mode: Some(0o600),
    };
    send(&mut stdin, &Request::Check(op_mode));
    assert!(
        matches!(replies.next().unwrap(), Reply::Verdict(SysVerdict::Drifted { ref summary, .. }) if summary.contains("mode")),
        "mode drift should be reported"
    );

    drop(stdin); // EOF ends the serve loop
    assert_eq!(child.wait().unwrap().code(), Some(0));
}

#[test]
fn apply_failure_is_a_reply_not_a_crash() {
    let dir = tempfile::tempdir().unwrap();
    // A directory where the file should be — apply cannot succeed.
    let target = dir.path().join("blocked");
    std::fs::create_dir(&target).unwrap();
    let op = SysOp::FullCopy {
        path: target,
        content: b"x".to_vec(),
        mode: None,
    };
    let (mut child, mut stdin, mut replies) = helper();

    send(&mut stdin, &Request::Apply(op));
    assert!(
        matches!(replies.next().unwrap(), Reply::Applied(Err(_))),
        "unwritable target should report an error"
    );

    // The helper is still alive and serving.
    let op = SysOp::FullCopy {
        path: dir.path().join("free"),
        content: b"x".to_vec(),
        mode: None,
    };
    send(&mut stdin, &Request::Check(op));
    assert!(matches!(replies.next().unwrap(), Reply::Verdict(_)));

    drop(stdin);
    assert_eq!(child.wait().unwrap().code(), Some(0));
}

#[test]
fn bad_request_is_a_reply_not_a_crash() {
    let (mut child, mut stdin, mut replies) = helper();
    writeln!(stdin, "{{not json").unwrap();
    stdin.flush().unwrap();
    assert!(matches!(replies.next().unwrap(), Reply::BadRequest(_)));

    // Still serving after the malformed line.
    send(
        &mut stdin,
        &Request::Check(SysOp::FullCopy {
            path: "/definitely/missing".into(),
            content: vec![],
            mode: None,
        }),
    );
    assert!(matches!(replies.next().unwrap(), Reply::Verdict(_)));
    drop(stdin);
    assert_eq!(child.wait().unwrap().code(), Some(0));
}

#[test]
fn install_policy_reports_failure_unprivileged() {
    // Unprivileged, the helper cannot write /usr/share/polkit-1 — the
    // InstallPolicy op reports the failure instead of dying. Under root it
    // would succeed; either way a reply comes back.
    let (mut child, mut stdin, mut replies) = helper();
    send(&mut stdin, &Request::InstallPolicy);
    let reply = replies.next().unwrap();
    match reply {
        Reply::Applied(_) => {}
        other => panic!("expected Applied, got {other:?}"),
    }
    drop(stdin);
    assert_eq!(child.wait().unwrap().code(), Some(0));
}

/// The parent side of the transport — `Helper::spawn_with` points at the
/// real binary, so request framing, reply parsing and Drop are covered
/// unprivileged (Direct spawns without a front-end).
#[test]
fn parent_side_transport_round_trip() {
    let exe = Path::new(env!("CARGO_BIN_EXE_keepakonf"));
    let mut helper = Helper::spawn_with(exe, Elevation::Direct, false).unwrap();
    let dir = tempfile::tempdir().unwrap();
    let op = SysOp::FullCopy {
        path: dir.path().join("nested/motd"),
        content: b"v".to_vec(),
        mode: Some(0o644),
    };

    assert!(matches!(
        helper.check(&op).unwrap(),
        SysVerdict::Drifted { .. }
    ));
    assert_eq!(helper.apply(&op).unwrap(), Ok(()));
    assert!(matches!(helper.check(&op).unwrap(), SysVerdict::Conforms));

    drop(helper); // closes stdin, the serve loop exits, wait() reaps
}

#[test]
fn unavailable_elevation_does_not_spawn() {
    let exe = Path::new(env!("CARGO_BIN_EXE_keepakonf"));
    assert!(Helper::spawn_with(exe, Elevation::Unavailable, false).is_err());
}
