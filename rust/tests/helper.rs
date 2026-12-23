//! End-to-end coverage of the system-helper protocol: the real binary in
//! `--system-helper` mode, fed requests over stdin. Unprivileged — the
//! helper executes ops as the test user; elevation itself is untestable
//! in CI.

use std::io::{BufRead, BufReader, Write};
use std::process::{Child, Command, Stdio};

use std::ffi::OsString;
use std::os::unix::fs::PermissionsExt;
use std::path::Path;
use std::sync::Mutex;

use keepakonf::elevate::{
    Elevation, Frontend, HELPER_ARG, Helper, Reply, Request, SysOp, SysVerdict,
};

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
        owner: None,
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
    let SysOp::FullCopy { path, content, .. } = op else {
        panic!("expected a FullCopy op")
    };
    let op_mode = SysOp::FullCopy {
        path,
        content,
        mode: Some(0o600),
        owner: None,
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
        owner: None,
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
        owner: None,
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
            owner: None,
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
        owner: None,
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

/// A fake elevation front-end: logs its argv, skips its own flags, execs
/// the rest — enough to verify how keepakonf invokes it, not to emulate
/// the real tools' authorization semantics.
const FAKE_FRONTEND: &str = r#"#!/bin/sh
printf '%s\n' "$@" >> "{LOG}"
while [ $# -gt 0 ] && [ "${1#-}" != "$1" ]; do shift; done
exec "$@"
"#;

/// Serializes tests mutating PATH — env is process-global.
static PATH_LOCK: Mutex<()> = Mutex::new(());

/// A tempdir prepended to PATH, holding fake front-ends. `{LOG}` in the
/// script is replaced by the argv log's path.
struct FakePath {
    dir: tempfile::TempDir,
    old_path: OsString,
}

impl FakePath {
    fn with(tools: &[&str], script: &str) -> Self {
        let dir = tempfile::tempdir().unwrap();
        let body = script.replace("{LOG}", &dir.path().join("argv.log").display().to_string());
        for tool in tools {
            let path = dir.path().join(tool);
            std::fs::write(&path, &body).unwrap();
            std::fs::set_permissions(&path, std::fs::Permissions::from_mode(0o755)).unwrap();
        }
        let old_path = std::env::var_os("PATH").unwrap_or_default();
        let mut paths = vec![dir.path().to_path_buf()];
        paths.extend(std::env::split_paths(&old_path));
        // SAFETY: PATH_LOCK serializes env mutation across these tests.
        unsafe { std::env::set_var("PATH", std::env::join_paths(paths).unwrap()) };
        Self { dir, old_path }
    }

    /// The argv the fakes were invoked with, one argument per line.
    fn argv_log(&self) -> String {
        std::fs::read_to_string(self.dir.path().join("argv.log")).unwrap_or_default()
    }
}

impl FakePath {
    fn reset_log(&self) {
        std::fs::remove_file(self.dir.path().join("argv.log")).ok();
    }
}

impl Drop for FakePath {
    fn drop(&mut self) {
        // SAFETY: same as construction — under PATH_LOCK.
        unsafe { std::env::set_var("PATH", &self.old_path) };
    }
}

#[test]
fn via_frontend_invokes_tool_then_helper() {
    let _guard = PATH_LOCK.lock().unwrap();
    let fakes = FakePath::with(&["sudo"], FAKE_FRONTEND);
    let exe = Path::new(env!("CARGO_BIN_EXE_keepakonf"));

    // Non-interactive: fail-fast flag, then the binary, then helper mode.
    let mut helper = Helper::spawn_with(exe, Elevation::Via(Frontend::Sudo), false).unwrap();
    let dir = tempfile::tempdir().unwrap();
    let op = SysOp::FullCopy {
        path: dir.path().join("x"),
        content: b"v".to_vec(),
        mode: None,
        owner: None,
    };
    assert!(matches!(
        helper.check(&op).unwrap(),
        SysVerdict::Drifted { .. }
    ));
    assert_eq!(
        fakes.argv_log(),
        format!("-n\n{}\n{HELPER_ARG}\n", exe.display())
    );
    drop(helper);

    // Interactive: no fail-fast flag — a prompt may block.
    fakes.reset_log();
    let helper = Helper::spawn_with(exe, Elevation::Via(Frontend::Sudo), true).unwrap();
    drop(helper);
    assert_eq!(
        fakes.argv_log(),
        format!("{}\n{HELPER_ARG}\n", exe.display())
    );
}

#[test]
fn pkexec_spawn_offers_policy_install_best_effort() {
    let _guard = PATH_LOCK.lock().unwrap();
    let fakes = FakePath::with(&["pkexec"], FAKE_FRONTEND);
    let exe = Path::new(env!("CARGO_BIN_EXE_keepakonf"));

    // The helper answers InstallPolicy with an error unprivileged — the
    // spawn ignores it and the session still serves ops.
    let mut helper = Helper::spawn_with(exe, Elevation::Via(Frontend::Pkexec), false).unwrap();
    let dir = tempfile::tempdir().unwrap();
    let op = SysOp::FullCopy {
        path: dir.path().join("x"),
        content: b"v".to_vec(),
        mode: None,
        owner: None,
    };
    assert!(matches!(
        helper.check(&op).unwrap(),
        SysVerdict::Drifted { .. }
    ));
    assert_eq!(
        fakes.argv_log(),
        format!(
            "--disable-internal-agent\n{}\n{HELPER_ARG}\n",
            exe.display()
        )
    );
}

#[test]
fn frontend_failure_surfaces_as_helper_exit() {
    let _guard = PATH_LOCK.lock().unwrap();
    // A front-end that denies (pkexec's 127, sudo's 1) leaves a dead pipe —
    // the parent degrades to an error instead of hanging.
    let _fakes = FakePath::with(&["sudo"], "#!/bin/sh\nexit 127\n");
    let exe = Path::new(env!("CARGO_BIN_EXE_keepakonf"));
    let mut helper = Helper::spawn_with(exe, Elevation::Via(Frontend::Sudo), false).unwrap();
    let op = SysOp::FullCopy {
        path: "/whatever".into(),
        content: vec![],
        mode: None,
        owner: None,
    };
    assert!(helper.check(&op).is_err());
}

#[test]
fn apply_with_owner_chowns_file_and_created_parents() {
    use std::os::unix::fs::MetadataExt;
    let me = keepakonf::users::by_uid(keepakonf::users::euid().unwrap()).unwrap();
    let dir = tempfile::tempdir().unwrap();
    let target = dir.path().join("sub/owned");
    let op = SysOp::FullCopy {
        path: target.clone(),
        content: b"x".to_vec(),
        mode: None,
        owner: Some(keepakonf::elevate::Owner {
            uid: Some(me.uid),
            gid: Some(me.gid),
        }),
    };
    let (mut child, mut stdin, mut replies) = helper();

    send(&mut stdin, &Request::Apply(op));
    assert!(
        matches!(replies.next().unwrap(), Reply::Applied(Ok(()))),
        "chown-to-self must succeed unprivileged"
    );
    for p in [target.as_path(), dir.path().join("sub").as_path()] {
        let md = std::fs::metadata(p).unwrap();
        assert_eq!((md.uid(), md.gid()), (me.uid, me.gid), "{p:?}");
    }

    drop(stdin);
    assert_eq!(child.wait().unwrap().code(), Some(0));
}
