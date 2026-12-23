//! System scope — the elevation helper chain (ADR-0002).
//!
//! A process cannot raise its own privileges, so system-scope work runs in
//! a short-lived second copy of this binary: the unprivileged parent
//! parses, checks and plans, then streams serialized check/apply
//! operations over stdio to a thin-executor **system helper** spawned
//! through the first available elevation front-end. The helper never sees
//! the config source, never parses YAML — it only executes operations.
//!
//! The protocol is transport-agnostic: a future D-Bus-activated service
//! replaces stdio, not the message set.

use std::env;
use std::fmt;
use std::fs;
use std::io::{self, BufRead, BufReader, Write};
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::process::{Child, ChildStdin, ChildStdout, Command, Stdio};

use serde::{Deserialize, Serialize};

use crate::directive::{Drift, Verdict};

/// The argv flag selecting helper mode — internal re-exec detail, never in
/// the CLI's help surface.
pub const HELPER_ARG: &str = "--system-helper";

/// The named polkit action installed opportunistically by the first
/// successful pkexec elevation — descriptive prompts plus `auth_admin_keep`
/// credential caching where the generic `org.freedesktop.policykit.exec`
/// offers neither.
pub(crate) const ACTION_ID: &str = "io.github.willoma.keepakonf.helper";
const POLICY_DIR: &str = "usr/share/polkit-1/actions";

/// The root system config paths resolve under — "/" normally. Tests
/// redirect the whole tree with `KEEPAKONF_SYSROOT` so the real /etc and
/// /usr are never touched; an internal seam, not a supported setting.
pub(crate) fn sysroot() -> PathBuf {
    env::var_os("KEEPAKONF_SYSROOT")
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("/"))
}

/// An elevation front-end — the setuid or polkit tool that spawns the
/// helper as root. Probed in ADR-0002 order.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Frontend {
    Pkexec,
    Sudo,
    Doas,
    Run0,
}

impl Frontend {
    /// Probe order — the first available wins.
    const ORDER: [Frontend; 4] = [
        Frontend::Pkexec,
        Frontend::Sudo,
        Frontend::Doas,
        Frontend::Run0,
    ];

    /// The front-end's executable name — also its display name.
    pub fn program(self) -> &'static str {
        match self {
            Frontend::Pkexec => "pkexec",
            Frontend::Sudo => "sudo",
            Frontend::Doas => "doas",
            Frontend::Run0 => "run0",
        }
    }

    /// The first front-end on PATH, in probe order — the one an
    /// unprivileged run would use. Unlike `decide`, ignores whether the
    /// process is already root: grants target the tool, not the uid.
    pub fn first_on_path() -> Option<Frontend> {
        Self::ORDER.into_iter().find(|f| on_path(f.program()))
    }

    /// Flags making the front-end fail fast instead of blocking on a
    /// credential prompt — non-interactive runs probe, never hang.
    fn fail_fast_args(self) -> &'static [&'static str] {
        match self {
            Frontend::Pkexec => &["--disable-internal-agent"],
            Frontend::Sudo => &["-n"],
            Frontend::Doas => &["-n"],
            Frontend::Run0 => &["--no-ask-password"],
        }
    }
}

/// How a run can spawn its system helper.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Elevation {
    /// Already root (`sudo keepakonf`, a root session) — the helper spawns
    /// directly and user scope still follows the effective uid (ADR-0003).
    Direct,
    /// Spawn through the first available front-end.
    Via(Frontend),
    /// No front-end on PATH — system scope degrades.
    Unavailable,
}

/// Probe the environment for this process: already root → direct; else the
/// first front-end on PATH; else unavailable.
pub fn decide() -> Elevation {
    pick(is_root(), |f| on_path(f.program()))
}

fn pick(is_root: bool, available: impl Fn(Frontend) -> bool) -> Elevation {
    if is_root {
        return Elevation::Direct;
    }
    Frontend::ORDER
        .into_iter()
        .find(|f| available(*f))
        .map(Elevation::Via)
        .unwrap_or(Elevation::Unavailable)
}

/// Effective uid 0, read from /proc — no libc dependency.
fn is_root() -> bool {
    crate::users::euid() == Some(0)
}

/// True when `program` is an executable file on PATH.
pub(crate) fn on_path(program: &str) -> bool {
    env::var_os("PATH").is_some_and(|path| {
        env::split_paths(&path).any(|dir| {
            dir.join(program)
                .metadata()
                .is_ok_and(|m| m.is_file() && m.permissions().mode() & 0o111 != 0)
        })
    })
}

/// One system-scope operation — the unit the helper executes as root. The
/// enum is the protocol's message set; JSON lines are only the stdio
/// transport's serialization.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub enum SysOp {
    /// A **full copy** at an absolute path — verbatim content, optional
    /// mode. `owner` chowns the placed file (and any parent dirs the write
    /// creates) — a `user:`/`~user` file lands owned by that account, not
    /// root; `None` lands root:root.
    FullCopy {
        path: PathBuf,
        content: Vec<u8>,
        mode: Option<u32>,
        owner: Option<Owner>,
    },
    /// Remove the file at `path` — an absent file is a success
    /// (`passwordless disable` is idempotent).
    Remove { path: PathBuf },
    /// Ensure `line` appears in `path` — appends it when absent, creates
    /// the file when missing (`passwordless enable` on doas).
    EnsureLine { path: PathBuf, line: String },
    /// Remove every line of `path` equal to `line` — the file stays
    /// (`passwordless disable` on doas never clobbers the config).
    RemoveLine { path: PathBuf, line: String },
}

/// What a root-mediated write chowns to — `None` keeps the writer's uid
/// or gid (root's, under elevation).
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub struct Owner {
    pub uid: Option<u32>,
    pub gid: Option<u32>,
}

impl SysOp {
    /// True when the unprivileged parent cannot determine the target's
    /// state — such a check elevates. An absent or readable target never
    /// does (ADR-0002's restricted-read rule).
    pub fn check_needs_root(&self) -> bool {
        match self {
            SysOp::FullCopy { path, .. }
            | SysOp::Remove { path }
            | SysOp::EnsureLine { path, .. }
            | SysOp::RemoveLine { path, .. } => match fs::read(path) {
                Ok(_) => false,
                Err(e) => e.kind() != io::ErrorKind::NotFound,
            },
        }
    }

    /// Check without the helper — the parent-side read for ops the
    /// preflight found unrestricted.
    fn check_local(&self) -> Verdict {
        self.check().into()
    }

    /// The op's identity for degraded reports — what the user would check
    /// manually.
    pub fn describe(&self) -> String {
        match self {
            SysOp::FullCopy { path, .. }
            | SysOp::Remove { path }
            | SysOp::EnsureLine { path, .. }
            | SysOp::RemoveLine { path, .. } => path.display().to_string(),
        }
    }

    /// The check itself — filesystem reads only, identical whichever side
    /// runs it (helper-side for restricted reads, parent-side locally).
    fn check(&self) -> SysVerdict {
        match self {
            SysOp::FullCopy {
                path,
                content,
                mode,
                ..
            } => crate::directive::check_target(path, content, *mode).into(),
            SysOp::Remove { path } => {
                if path.exists() {
                    SysVerdict::Drifted {
                        summary: "exists".to_string(),
                        live: None,
                        expected: None,
                    }
                } else {
                    SysVerdict::Conforms
                }
            }
            SysOp::EnsureLine { path, line } => match has_line(path, line) {
                Ok(true) => SysVerdict::Conforms,
                Ok(false) => SysVerdict::Drifted {
                    summary: "line missing".to_string(),
                    live: None,
                    expected: None,
                },
                Err(e) => SysVerdict::Failed(e),
            },
            SysOp::RemoveLine { path, line } => match has_line(path, line) {
                Ok(true) => SysVerdict::Drifted {
                    summary: "line present".to_string(),
                    live: None,
                    expected: None,
                },
                Ok(false) => SysVerdict::Conforms,
                Err(e) => SysVerdict::Failed(e),
            },
        }
    }

    /// Root-side apply — same atomic write as user scope, chowned to
    /// `owner` when set.
    fn apply(&self) -> Result<(), String> {
        match self {
            SysOp::FullCopy {
                path,
                content,
                mode,
                owner,
            } => crate::directive::apply_target(path, content, *mode, *owner),
            SysOp::Remove { path } => match fs::remove_file(path) {
                Ok(()) => Ok(()),
                Err(e) if e.kind() == io::ErrorKind::NotFound => Ok(()),
                Err(e) => Err(format!("cannot remove {path:?}: {e}")),
            },
            SysOp::EnsureLine { path, line } => match has_line(path, line) {
                Ok(true) => Ok(()),
                Ok(false) => {
                    let mut text = fs::read_to_string(path).unwrap_or_default();
                    if !text.is_empty() && !text.ends_with('\n') {
                        text.push('\n');
                    }
                    text.push_str(line);
                    text.push('\n');
                    crate::directive::apply_target(path, text.as_bytes(), None, None)
                }
                Err(e) => Err(e),
            },
            SysOp::RemoveLine { path, line } => remove_line(path, line),
        }
    }
}

/// True when `line` (trim-compared) already appears in `path`; a missing
/// file has no lines.
fn has_line(path: &Path, line: &str) -> Result<bool, String> {
    match fs::read_to_string(path) {
        Ok(text) => Ok(text.lines().any(|l| l.trim() == line.trim())),
        Err(e) if e.kind() == io::ErrorKind::NotFound => Ok(false),
        Err(e) => Err(format!("cannot read {path:?}: {e}")),
    }
}

/// Rewrite `path` without the lines equal to `line` — the same atomic
/// write as a full copy, preserving the existing mode.
fn remove_line(path: &Path, line: &str) -> Result<(), String> {
    let text = match fs::read_to_string(path) {
        Ok(text) => text,
        Err(e) if e.kind() == io::ErrorKind::NotFound => return Ok(()),
        Err(e) => return Err(format!("cannot read {path:?}: {e}")),
    };
    let kept: String = text
        .lines()
        .filter(|l| l.trim() != line.trim())
        .map(|l| format!("{l}\n"))
        .collect();
    crate::directive::apply_target(path, kept.as_bytes(), None, None)
}

/// Whether the run needs the helper — decided eagerly, once, before any
/// work. Applies always need root for system ops; checks need it only when
/// a target's read is restricted (ADR-0002).
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Need {
    /// No system ops, or every op readable unprivileged — no elevation.
    None,
    /// A check needs root — elevate before the survey.
    Check,
    /// Only the apply needs root — elevate when the run applies.
    Apply,
}

/// The unprivileged preflight over the directives' declared system ops.
pub fn need(ops: &[SysOp], will_apply: bool) -> Need {
    if ops.is_empty() {
        return Need::None;
    }
    if ops.iter().any(SysOp::check_needs_root) {
        Need::Check
    } else if will_apply {
        Need::Apply
    } else {
        Need::None
    }
}

/// The run's system-scope executor — ops go through a lazily spawned
/// helper; a spawn failure degrades to clean errors instead of aborting
/// the run. Checks an idle `System` can satisfy unprivileged never touch
/// the helper.
pub struct System {
    elevation: Elevation,
    interactive: bool,
    state: State,
}

enum State {
    /// No spawn attempted yet — checks run locally, apply spawns.
    Idle,
    /// The helper is live — every op goes over the wire.
    Live(Helper),
    /// Spawn or transport failed — every op reports this.
    Down(String),
}

impl System {
    /// The preflight entry point: elevate before any work when a declared
    /// op's check needs root or the run certainly applies (ADR-0002).
    /// Otherwise stay idle — checks probe locally and the helper spawns
    /// on first apply.
    pub fn preflight(ops: &[SysOp], will_apply: bool, interactive: bool) -> System {
        let mut sys = System {
            elevation: decide(),
            interactive,
            state: State::Idle,
        };
        if need(ops, will_apply) != Need::None {
            let _ = sys.ensure();
        }
        sys
    }

    /// Spawn the helper if not attempted — errors stick: a `Down` system
    /// reports the same failure for every later op.
    fn ensure(&mut self) -> Result<&mut Helper, &str> {
        if let State::Idle = self.state {
            self.state = match Helper::spawn(self.elevation, self.interactive) {
                Ok(h) => State::Live(h),
                Err(e) => State::Down(format!("elevation unavailable ({e}); run `sudo keepakonf`")),
            };
        }
        match &mut self.state {
            State::Live(h) => Ok(h),
            State::Down(e) => Err(e.as_str()),
            State::Idle => unreachable!(),
        }
    }

    /// A helper failure — the system goes `Down` and every later op
    /// reports it instead of retrying a dead transport.
    fn down(&mut self, err: impl fmt::Display) -> String {
        let msg = format!("system helper: {err}");
        self.state = State::Down(msg.clone());
        msg
    }

    /// Check one system op — locally when the read is unrestricted and
    /// no helper is up; through the helper otherwise (a live helper
    /// checks everything, for the uniform as-root view). A restricted
    /// read with no working helper reports the stored failure.
    pub fn check(&mut self, op: &SysOp) -> Verdict {
        if !matches!(self.state, State::Live(_)) && !op.check_needs_root() {
            return op.check_local();
        }
        if matches!(self.state, State::Idle) {
            let _ = self.ensure();
        }
        match &self.state {
            State::Down(e) => return Verdict::Failed(e.clone()),
            State::Idle => unreachable!("ensure either lives or goes down"),
            State::Live(_) => {}
        }
        let State::Live(h) = &mut self.state else {
            unreachable!()
        };
        match h.check(op) {
            Ok(v) => v.into(),
            Err(e) => Verdict::Failed(self.down(e)),
        }
    }

    /// Apply one system op — always through the helper: spawning on
    /// demand, `Down` reporting *not applied*.
    pub fn apply(&mut self, op: &SysOp) -> Result<(), String> {
        let h = match self.ensure() {
            Err(e) => return Err(format!("not applied: {e}")),
            Ok(h) => h,
        };
        match h.apply(op) {
            Ok(inner) => inner,
            Err(e) => Err(self.down(e)),
        }
    }
}

/// The wire form of a `Verdict`. `Skipped` never crosses — skipping is a
/// parent-side envelope decision the helper knows nothing about.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub enum SysVerdict {
    Conforms,
    Drifted {
        summary: String,
        live: Option<String>,
        expected: Option<String>,
    },
    Failed(String),
}

impl From<Verdict> for SysVerdict {
    fn from(v: Verdict) -> Self {
        match v {
            Verdict::Conforms => SysVerdict::Conforms,
            Verdict::Drifted(d) => SysVerdict::Drifted {
                summary: d.summary,
                live: d.live,
                expected: d.expected,
            },
            Verdict::Failed(msg) => SysVerdict::Failed(msg),
            Verdict::Skipped => {
                unreachable!("skipped directives are never sent to the helper")
            }
        }
    }
}

impl From<SysVerdict> for Verdict {
    fn from(v: SysVerdict) -> Self {
        match v {
            SysVerdict::Conforms => Verdict::Conforms,
            SysVerdict::Drifted {
                summary,
                live,
                expected,
            } => Verdict::Drifted(Drift {
                summary,
                live,
                expected,
            }),
            SysVerdict::Failed(msg) => Verdict::Failed(msg),
        }
    }
}

/// Parent → helper, one JSON object per line.
#[derive(Debug, Serialize, Deserialize)]
pub enum Request {
    Check(SysOp),
    Apply(SysOp),
    /// Write the named polkit action — the first successful pkexec
    /// elevation sends this, best-effort.
    InstallPolicy,
}

/// Helper → parent, one per request, in order.
#[derive(Debug, Serialize, Deserialize)]
pub enum Reply {
    Verdict(SysVerdict),
    Applied(Result<(), String>),
    /// Undecodable request — a protocol bug, not a system error.
    BadRequest(String),
}

/// A live system-helper child — requests go down its stdin, replies come
/// up its stdout, one JSON object per line.
pub struct Helper {
    child: Child,
    stdin: Option<ChildStdin>,
    stdout: BufReader<ChildStdout>,
}

impl Helper {
    /// Spawn the helper through `elevation`. `interactive` allows a
    /// credential prompt; a headless run makes front-ends fail fast instead
    /// of hanging.
    pub fn spawn(elevation: Elevation, interactive: bool) -> io::Result<Helper> {
        Self::spawn_with(&env::current_exe()?, elevation, interactive)
    }

    /// `spawn` with an explicit binary — the seam tests and embedded
    /// callers use to point at this binary.
    pub fn spawn_with(exe: &Path, elevation: Elevation, interactive: bool) -> io::Result<Helper> {
        let mut cmd = match elevation {
            Elevation::Direct => Command::new(exe),
            Elevation::Via(f) => {
                let mut c = Command::new(f.program());
                if !interactive {
                    c.args(f.fail_fast_args());
                }
                c.arg(exe);
                c
            }
            Elevation::Unavailable => {
                return Err(io::Error::new(
                    io::ErrorKind::NotFound,
                    "no elevation front-end on PATH",
                ));
            }
        };
        // stderr stays attached: front-end prompts and helper diagnostics
        // are not part of the protocol.
        let mut child = cmd
            .arg(HELPER_ARG)
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::inherit())
            .spawn()?;
        let mut helper = Helper {
            stdin: child.stdin.take(),
            stdout: BufReader::new(child.stdout.take().unwrap()),
            child,
        };
        // The first successful pkexec elevation installs the named action —
        // descriptive prompts and `_keep` caching next time. Best-effort.
        if elevation == Elevation::Via(Frontend::Pkexec) {
            let _ = helper.install_policy();
        }
        Ok(helper)
    }

    fn call(&mut self, request: &Request) -> io::Result<Reply> {
        let line = serde_json::to_string(request)
            .map_err(|e| io::Error::new(io::ErrorKind::InvalidData, e))?;
        let stdin = self.stdin.as_mut().expect("stdin lives until drop");
        writeln!(stdin, "{line}")?;
        stdin.flush()?;
        let mut reply = String::new();
        if self.stdout.read_line(&mut reply)? == 0 {
            return Err(io::Error::new(
                io::ErrorKind::UnexpectedEof,
                "system helper exited",
            ));
        }
        serde_json::from_str(&reply).map_err(|e| io::Error::new(io::ErrorKind::InvalidData, e))
    }

    /// Run one check on the helper.
    pub fn check(&mut self, op: &SysOp) -> io::Result<SysVerdict> {
        match self.call(&Request::Check(op.clone()))? {
            Reply::Verdict(v) => Ok(v),
            other => Err(bad_reply(&other)),
        }
    }

    /// Run one apply on the helper — the inner `Err` is the system-side
    /// failure, the outer is transport failure.
    pub fn apply(&mut self, op: &SysOp) -> io::Result<Result<(), String>> {
        match self.call(&Request::Apply(op.clone()))? {
            Reply::Applied(r) => Ok(r),
            other => Err(bad_reply(&other)),
        }
    }

    /// Ask the helper to write the named polkit action.
    pub fn install_policy(&mut self) -> io::Result<Result<(), String>> {
        match self.call(&Request::InstallPolicy)? {
            Reply::Applied(r) => Ok(r),
            other => Err(bad_reply(&other)),
        }
    }
}

impl Drop for Helper {
    /// Closing stdin ends the helper's serve loop; wait reaps it.
    fn drop(&mut self) {
        drop(self.stdin.take());
        let _ = self.child.wait();
    }
}

fn bad_reply(reply: &Reply) -> io::Error {
    io::Error::new(
        io::ErrorKind::InvalidData,
        format!("unexpected helper reply: {reply:?}"),
    )
}

/// The helper's half — `keepakonf --system-helper`. Reads requests on
/// stdin, writes replies on stdout until EOF. Runs elevated; never touches
/// the config source.
pub fn serve() -> i32 {
    let stdin = io::stdin();
    let mut stdout = io::stdout().lock();
    for line in stdin.lock().lines() {
        let Ok(line) = line else {
            eprintln!("keepakonf: system helper: stdin read failed");
            return 2;
        };
        if line.trim().is_empty() {
            continue;
        }
        let reply = match serde_json::from_str(&line) {
            Ok(Request::Check(op)) => Reply::Verdict(op.check()),
            Ok(Request::Apply(op)) => Reply::Applied(op.apply()),
            Ok(Request::InstallPolicy) => Reply::Applied(install_policy()),
            Err(e) => Reply::BadRequest(e.to_string()),
        };
        let line = serde_json::to_string(&reply).expect("replies always serialize");
        if writeln!(stdout, "{line}").is_err() || stdout.flush().is_err() {
            return 2; // the parent is gone
        }
    }
    0
}

/// Write the named `.policy` action so pkexec prompts name keepakonf and
/// cache authorization via `auth_admin_keep`. Runs helper-side on the first
/// successful pkexec elevation; errors are ignored by the caller — the
/// generic exec action works without it.
fn install_policy() -> Result<(), String> {
    let exe = env::current_exe()
        .map_err(|e| format!("cannot resolve self path: {e}"))?
        .canonicalize()
        .map_err(|e| format!("cannot canonicalize self path: {e}"))?;
    let dir = sysroot().join(POLICY_DIR);
    fs::create_dir_all(&dir).map_err(|e| format!("cannot create {dir:?}: {e}"))?;
    let path = dir.join(format!("{ACTION_ID}.policy"));
    fs::write(&path, policy_xml(&exe)).map_err(|e| format!("cannot write {path:?}: {e}"))
}

fn policy_xml(exe: &Path) -> String {
    format!(
        r#"<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE policyconfig PUBLIC
 "-//freedesktop//DTD PolicyKit Policy Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/PolicyKit/1.0/policyconfig.dtd">
<policyconfig>
  <vendor>keepakonf</vendor>
  <vendor_url>https://willoma.github.io/keepakonf/</vendor_url>
  <action id="{ACTION_ID}">
    <description>Apply keepakonf's expected configuration</description>
    <message>Authentication is required for keepakonf to apply system-scope configuration.</message>
    <defaults>
      <allow_any>auth_admin</allow_any>
      <allow_inactive>auth_admin</allow_inactive>
      <allow_active>auth_admin_keep</allow_active>
    </defaults>
    <annotate key="org.freedesktop.policykit.exec.path">{}</annotate>
  </action>
</policyconfig>
"#,
        exe.display()
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    fn frontends(available: &[Frontend]) -> impl Fn(Frontend) -> bool + '_ {
        move |f| available.contains(&f)
    }

    #[test]
    fn root_is_direct() {
        assert_eq!(pick(true, |_| false), Elevation::Direct);
        assert_eq!(pick(true, frontends(&[Frontend::Sudo])), Elevation::Direct);
    }

    #[test]
    fn probe_order_first_available_wins() {
        assert_eq!(
            pick(false, frontends(&Frontend::ORDER)),
            Elevation::Via(Frontend::Pkexec)
        );
        assert_eq!(
            pick(false, frontends(&[Frontend::Doas, Frontend::Run0])),
            Elevation::Via(Frontend::Doas)
        );
        assert_eq!(
            pick(false, frontends(&[Frontend::Run0])),
            Elevation::Via(Frontend::Run0)
        );
    }

    #[test]
    fn nothing_available_is_unavailable() {
        assert_eq!(pick(false, |_| false), Elevation::Unavailable);
    }

    #[test]
    fn no_ops_never_elevates() {
        assert_eq!(need(&[], true), Need::None);
        assert_eq!(need(&[], false), Need::None);
    }

    #[test]
    fn apply_always_needs_elevation() {
        let ops = vec![SysOp::FullCopy {
            path: PathBuf::from("/definitely/missing/target"),
            content: b"x".to_vec(),
            mode: None,
            owner: None,
        }];
        assert_eq!(need(&ops, true), Need::Apply);
    }

    #[test]
    fn missing_target_checks_unprivileged() {
        let ops = vec![SysOp::FullCopy {
            path: PathBuf::from("/definitely/missing/target"),
            content: b"x".to_vec(),
            mode: None,
            owner: None,
        }];
        assert_eq!(need(&ops, false), Need::None);
    }

    #[test]
    fn restricted_read_elevates_the_check() {
        // Under root everything reads — the restricted-read rule only
        // meaningfully applies to unprivileged runs.
        if is_root() {
            return;
        }
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("locked");
        fs::write(&path, b"x").unwrap();
        fs::set_permissions(&path, fs::Permissions::from_mode(0o000)).unwrap();
        let ops = vec![SysOp::FullCopy {
            path,
            content: b"x".to_vec(),
            mode: None,
            owner: None,
        }];
        assert_eq!(need(&ops, false), Need::Check);
    }

    #[test]
    fn request_reply_round_trip() {
        let req = Request::Check(SysOp::FullCopy {
            path: PathBuf::from("/etc/motd"),
            content: b"hi".to_vec(),
            mode: Some(0o644),
            owner: None,
        });
        let back: Request = serde_json::from_str(&serde_json::to_string(&req).unwrap()).unwrap();
        assert!(matches!(back, Request::Check(_)));

        let reply = Reply::Verdict(SysVerdict::Drifted {
            summary: "content differs".to_string(),
            live: Some("old".to_string()),
            expected: Some("hi".to_string()),
        });
        let back: Reply = serde_json::from_str(&serde_json::to_string(&reply).unwrap()).unwrap();
        assert!(matches!(back, Reply::Verdict(SysVerdict::Drifted { .. })));
    }

    #[test]
    fn policy_names_the_action_and_binary() {
        let xml = policy_xml(Path::new("/usr/bin/keepakonf"));
        assert!(xml.contains(ACTION_ID), "{xml}");
        assert!(xml.contains("auth_admin_keep"), "{xml}");
        assert!(xml.contains("exec.path\">/usr/bin/keepakonf<"), "{xml}");
    }
}
