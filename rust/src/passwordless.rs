//! `keepakonf passwordless` — persistent authorization grants opting an
//! account out of the per-run credential prompt (#59).
//!
//! Every elevation front-end in the chain (ADR-0002) has a per-command
//! authentication opt-out, but it lives in root-owned config — installing
//! it goes through the same elevation it bypasses. `enable` writes the
//! grant through the system helper once; afterwards system-scope runs
//! never prompt. `disable` revokes it; bare `passwordless` reports state
//! and never elevates.
//!
//! The blast radius is surfaced at confirmation time, not hidden: the
//! system helper is a thin executor of streamed ops, so a grant for it
//! is comparable to `NOPASSWD: ALL` — opt-in only, never offered
//! automatically.

use std::env;
use std::fs;
use std::io::{IsTerminal, Write};
use std::os::unix::fs::PermissionsExt;
use std::path::Path;
use std::process::Command;

use clap::ValueEnum;

use crate::elevate::{ACTION_ID, Frontend, HELPER_ARG, Helper, SysOp, decide, sysroot};
use crate::users;

/// The `passwordless` sub-sub-command — `None` reports status.
#[derive(Debug, Clone, Copy, ValueEnum)]
pub enum Action {
    /// Install the front-end's grant
    Enable,
    /// Revoke the front-end's grant
    Disable,
}

/// The grant files, relative to the sysroot.
const RULES_FILE: &str = "etc/polkit-1/rules.d/50-keepakonf.rules";
const SUDOERS_FILE: &str = "etc/sudoers.d/keepakonf";
const DOAS_CONF: &str = "etc/doas.conf";

/// Front-ends that can hold a grant — run0 is listed nowhere: its
/// authorization gate is shared by all transient units, so no
/// keepakonf-scoped grant exists for it.
const GRANTABLE: [Frontend; 3] = [Frontend::Pkexec, Frontend::Sudo, Frontend::Doas];

/// The subcommand's entry point. Exit codes mirror the bare run:
/// 0 = grant installed / action done, 1 = no grant / declined, 2 = error.
pub fn run(action: Option<Action>) -> i32 {
    match action {
        None => status(),
        Some(Action::Enable) => enable(),
        Some(Action::Disable) => disable(),
    }
}

/// One front-end's grant — where it lives, the ops installing and
/// revoking it, and whether it is in place.
struct Grant {
    /// The path as the user knows it — the real `/etc/…`.
    display: String,
    /// One line describing what gets installed — shown before confirming.
    summary: String,
    /// What the helper applies to install the grant.
    install: SysOp,
    /// What the helper applies to revoke it.
    revoke: SysOp,
    /// Whether the grant is currently in place — `Err` when unreadable.
    installed: Result<bool, String>,
}

/// The grant for `frontend` naming `user` — built for display even when
/// not installed.
fn grant(frontend: Frontend, user: &str, exe: &Path) -> Grant {
    match frontend {
        Frontend::Pkexec => {
            let path = sysroot().join(RULES_FILE);
            Grant {
                display: format!("/{RULES_FILE}"),
                summary: format!("polkit returns YES for action {ACTION_ID} requested by '{user}'"),
                install: SysOp::FullCopy {
                    path: path.clone(),
                    content: rules_js(user).into_bytes(),
                    mode: None,
                    owner: None,
                },
                revoke: SysOp::Remove { path: path.clone() },
                installed: exists(&path, RULES_FILE),
            }
        }
        Frontend::Sudo => {
            let path = sysroot().join(SUDOERS_FILE);
            Grant {
                display: format!("/{SUDOERS_FILE}"),
                summary: sudoers_line(user, exe),
                install: SysOp::FullCopy {
                    path: path.clone(),
                    content: sudoers(user, exe).into_bytes(),
                    mode: Some(0o440),
                    owner: None,
                },
                revoke: SysOp::Remove { path: path.clone() },
                installed: exists(&path, SUDOERS_FILE),
            }
        }
        Frontend::Doas => {
            let path = sysroot().join(DOAS_CONF);
            let line = doas_line(user, exe);
            Grant {
                display: format!("/{DOAS_CONF}"),
                summary: line.clone(),
                install: SysOp::EnsureLine {
                    path: path.clone(),
                    line: line.clone(),
                },
                revoke: SysOp::RemoveLine { path, line },
                installed: has_line(user, exe),
            }
        }
        Frontend::Run0 => unreachable!("run0 holds no grant — refused earlier"),
    }
}

/// Whether `path` exists — an unreadable file is an error, not absence.
fn exists(path: &Path, rel: &str) -> Result<bool, String> {
    match fs::metadata(path) {
        Ok(_) => Ok(true),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(false),
        Err(e) => Err(format!("cannot inspect /{rel}: {e}")),
    }
}

/// Whether `path` contains the doas grant line for `user` — an
/// unreadable file is an error, not absence.
fn has_line(user: &str, exe: &Path) -> Result<bool, String> {
    let path = sysroot().join(DOAS_CONF);
    match fs::read_to_string(&path) {
        Ok(text) => {
            let want = doas_line(user, exe);
            Ok(text.lines().any(|l| l.trim() == want))
        }
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(false),
        Err(e) => Err(format!("cannot read /{DOAS_CONF}: {e}")),
    }
}

fn rules_js(user: &str) -> String {
    format!(
        "// Installed by `keepakonf passwordless enable` —\n\
         // `keepakonf passwordless disable` revokes.\n\
         polkit.addRule(function(action, subject) {{\n\
         \x20   if (action.id == \"{ACTION_ID}\" &&\n\
         \x20       subject.user == \"{user}\") {{\n\
         \x20       return polkit.Result.YES;\n\
         \x20   }}\n\
         }});\n"
    )
}

fn sudoers_line(user: &str, exe: &Path) -> String {
    format!("{user} ALL=(root) NOPASSWD: {} {HELPER_ARG}", exe.display())
}

fn sudoers(user: &str, exe: &Path) -> String {
    format!(
        "# Installed by `keepakonf passwordless enable` —\n\
         # `keepakonf passwordless disable` revokes.\n\
         {}\n",
        sudoers_line(user, exe)
    )
}

fn doas_line(user: &str, exe: &Path) -> String {
    format!(
        "permit nopass {user} as root cmd {} args {HELPER_ARG}",
        exe.display()
    )
}

/// The account a grant names — the effective user (ADR-0003). Root is
/// refused: system scope never prompts it.
fn grant_user() -> Result<String, String> {
    let euid = users::euid().ok_or("cannot determine the effective uid")?;
    if euid == 0 {
        return Err(
            "keepakonf already runs as root — system scope never prompts; nothing to grant"
                .to_string(),
        );
    }
    users::by_uid(euid)
        .map(|a| a.name)
        .ok_or_else(|| format!("no account in /etc/passwd for uid {euid}"))
}

/// The front-end an unprivileged run would elevate through — the grant's
/// front-end. Refusals (no front-end, run0) return the message.
fn grant_frontend() -> Result<Frontend, String> {
    match Frontend::first_on_path() {
        None => Err(
            "no elevation front-end on PATH — a passwordless grant has nothing to bypass"
                .to_string(),
        ),
        Some(Frontend::Run0) => Err(
            "run0 cannot grant passwordless elevation — its authorization gate \
             (org.freedesktop.systemd1.manage-units) is shared by all transient units; \
             no keepakonf-scoped grant exists"
                .to_string(),
        ),
        Some(f) => Ok(f),
    }
}

/// `keepakonf passwordless` — report installed grants. Read-only, never
/// elevates: 0 when a grant is installed, 1 when not, 2 on error.
fn status() -> i32 {
    let user = users::by_uid(users::euid().unwrap_or(u32::MAX))
        .map(|a| a.name)
        .unwrap_or_default();
    let exe = match env::current_exe().and_then(|p| p.canonicalize()) {
        Ok(e) => e,
        Err(e) => {
            eprintln!("keepakonf: cannot resolve self path: {e}");
            return 2;
        }
    };
    let mut found = false;
    let mut failed = false;
    for frontend in GRANTABLE {
        let g = grant(frontend, &user, &exe);
        match g.installed {
            Ok(true) => {
                println!("{}: grant installed at {}", frontend.program(), g.display);
                found = true;
            }
            Ok(false) => {}
            Err(e) => {
                eprintln!("keepakonf: {e}");
                failed = true;
            }
        }
    }
    if failed {
        2
    } else if found {
        0
    } else {
        println!("no passwordless grant installed");
        1
    }
}

/// `keepakonf passwordless enable` — write the grant through the helper,
/// elevating once.
fn enable() -> i32 {
    let user = match grant_user() {
        Ok(u) => u,
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
    };
    let frontend = match grant_frontend() {
        Ok(f) => f,
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
    };
    let exe = match env::current_exe().and_then(|p| p.canonicalize()) {
        Ok(e) => e,
        Err(e) => {
            eprintln!("keepakonf: cannot resolve self path: {e}");
            return 2;
        }
    };
    let g = grant(frontend, &user, &exe);
    match &g.installed {
        Ok(true) => {
            println!(
                "passwordless grant already installed for {} at {}",
                frontend.program(),
                g.display
            );
            return 0;
        }
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
        Ok(false) => {}
    }
    // A malformed sudoers.d fragment can break every sudo call — validate
    // before asking anything.
    if frontend == Frontend::Sudo
        && let Err(e) = check_sudoers(&sudoers(&user, &exe))
    {
        eprintln!("keepakonf: {e}");
        return 2;
    }
    if !confirm(&user, &g) {
        println!("aborted — no grant installed");
        return 1;
    }
    let mut helper = match Helper::spawn(decide(), std::io::stdin().is_terminal()) {
        Ok(h) => h,
        Err(e) => {
            eprintln!("keepakonf: elevation unavailable ({e}); run `sudo keepakonf`");
            return 2;
        }
    };
    // The rules file is meaningless without the named action — install it
    // first, in the same elevated session.
    if frontend == Frontend::Pkexec {
        match helper.install_policy() {
            Ok(Ok(())) => {}
            Ok(Err(e)) => {
                eprintln!("keepakonf: cannot install the polkit action: {e}");
                return 2;
            }
            Err(e) => {
                eprintln!("keepakonf: system helper: {e}");
                return 2;
            }
        }
    }
    match helper.apply(&g.install) {
        Ok(Ok(())) => {}
        Ok(Err(e)) => {
            eprintln!("keepakonf: not installed: {e}");
            return 2;
        }
        Err(e) => {
            eprintln!("keepakonf: system helper: {e}");
            return 2;
        }
    }
    println!(
        "passwordless grant installed for {} at {}",
        frontend.program(),
        g.display
    );
    println!("revoke with `keepakonf passwordless disable`");
    0
}

/// `keepakonf passwordless disable` — remove the grant through the
/// helper, restoring per-run prompting.
fn disable() -> i32 {
    let user = match grant_user() {
        Ok(u) => u,
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
    };
    let frontend = match grant_frontend() {
        Ok(f) => f,
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
    };
    let exe = match env::current_exe().and_then(|p| p.canonicalize()) {
        Ok(e) => e,
        Err(e) => {
            eprintln!("keepakonf: cannot resolve self path: {e}");
            return 2;
        }
    };
    let g = grant(frontend, &user, &exe);
    match &g.installed {
        Ok(false) => {
            println!(
                "no passwordless grant installed for {} ({})",
                frontend.program(),
                g.display
            );
            return 0;
        }
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
        Ok(true) => {}
    }
    let mut helper = match Helper::spawn(decide(), std::io::stdin().is_terminal()) {
        Ok(h) => h,
        Err(e) => {
            eprintln!("keepakonf: elevation unavailable ({e}); run `sudo keepakonf`");
            return 2;
        }
    };
    match helper.apply(&g.revoke) {
        Ok(Ok(())) => {}
        Ok(Err(e)) => {
            eprintln!("keepakonf: not revoked: {e}");
            return 2;
        }
        Err(e) => {
            eprintln!("keepakonf: system helper: {e}");
            return 2;
        }
    }
    println!(
        "passwordless grant revoked for {} ({})",
        frontend.program(),
        g.display
    );
    0
}

/// The opt-in confirmation — prints the grant and its blast radius, then
/// `Install the grant? [y/N]`; anything but `y`/`yes` declines.
fn confirm(user: &str, g: &Grant) -> bool {
    eprintln!("passwordless grant for '{user}':");
    eprintln!("  {}", g.summary);
    eprintln!("  → {}", g.display);
    eprintln!();
    eprintln!(
        "warning: every keepakonf run by '{user}' will execute system-scope operations \
         as root without authenticating. The system helper is a thin executor of \
         streamed ops, so this grant is comparable to NOPASSWD: ALL for the binary."
    );
    eprint!("Install the grant? [y/N] ");
    let _ = std::io::stderr().flush();
    let mut answer = String::new();
    match std::io::stdin().read_line(&mut answer) {
        Ok(_) => matches!(answer.trim().to_lowercase().as_str(), "y" | "yes"),
        Err(_) => false,
    }
}

/// `visudo -cf` the fragment before it goes anywhere near /etc — an
/// unvalidated file is never installed.
fn check_sudoers(content: &str) -> Result<(), String> {
    if !crate::elevate::on_path("visudo") {
        return Err(
            "visudo not found on PATH — refusing to install an unvalidated sudoers fragment"
                .to_string(),
        );
    }
    let tmp = env::temp_dir().join(format!("keepakonf-sudoers-{}", std::process::id()));
    let written = fs::write(&tmp, content)
        .and_then(|()| fs::set_permissions(&tmp, fs::Permissions::from_mode(0o440)));
    if let Err(e) = written {
        let _ = fs::remove_file(&tmp);
        return Err(format!("cannot stage the sudoers fragment: {e}"));
    }
    let out = Command::new("visudo").arg("-cf").arg(&tmp).output();
    let _ = fs::remove_file(&tmp);
    match out {
        Ok(o) if o.status.success() => Ok(()),
        Ok(o) => Err(format!(
            "visudo rejected the sudoers fragment: {}",
            String::from_utf8_lossy(&o.stderr).trim()
        )),
        Err(e) => Err(format!("cannot run visudo: {e}")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rules_match_the_named_action_and_user() {
        let js = rules_js("alice");
        assert!(js.contains(ACTION_ID), "{js}");
        assert!(js.contains("subject.user == \"alice\""), "{js}");
        assert!(js.contains("polkit.Result.YES"), "{js}");
    }

    #[test]
    fn sudoers_restricts_to_the_helper_invocation() {
        let line = sudoers_line("alice", Path::new("/usr/bin/keepakonf"));
        assert_eq!(
            line,
            "alice ALL=(root) NOPASSWD: /usr/bin/keepakonf --system-helper"
        );
    }

    #[test]
    fn doas_line_matches_the_helper_invocation() {
        let line = doas_line("alice", Path::new("/usr/bin/keepakonf"));
        assert_eq!(
            line,
            "permit nopass alice as root cmd /usr/bin/keepakonf args --system-helper"
        );
    }

    #[test]
    fn grant_summaries_exist_for_every_grantable() {
        let exe = Path::new("/usr/bin/keepakonf");
        for f in GRANTABLE {
            let g = grant(f, "alice", exe);
            assert!(!g.summary.is_empty());
            assert!(g.display.starts_with('/'), "{}", g.display);
        }
    }
}
