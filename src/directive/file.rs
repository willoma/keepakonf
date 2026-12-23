use std::fs::{self, DirBuilder, OpenOptions};
use std::io::{ErrorKind, Write};
use std::os::unix::fs::{DirBuilderExt, OpenOptionsExt, PermissionsExt};
use std::path::{Component, Path, PathBuf};

use serde_yaml_ng::{Mapping, Value};

use crate::config::{Env, Error};
use crate::directive::{Drift, Verdict};
use crate::elevate::{Owner, SysOp, System};

use super::At;

/// `type: file` — a full copy, user scope or system scope.
#[derive(Debug)]
pub struct File {
    /// Where the managed file lands.
    target: Target,
    /// Verbatim content to place — the inline scalar or the payload file's
    /// bytes.
    content: Vec<u8>,
    /// Declared permissions, when `mode:` is set — compared and applied
    /// exactly (`& 0o777`).
    mode: Option<u32>,
}

/// Where a `file` directive lands.
#[derive(Debug)]
enum Target {
    /// Under the effective user's home — the invoking account's own files,
    /// checked and applied in-process (ADR-0003). `owner` is set only by a
    /// `group:` the process may chgrp into; `root_write` routes the write
    /// through the helper (a `group:` it may not) — checks still run
    /// locally.
    Home {
        rel: PathBuf,
        owner: Option<Owner>,
        root_write: bool,
    },
    /// An absolute path — system scope (`/etc/…`) or another account's
    /// home (`user:`/`~user`). Executed through the system helper;
    /// `owner` is who a root-mediated write chowns to — `None` lands
    /// root:root.
    System { path: PathBuf, owner: Option<Owner> },
}

/// `file` arguments known to the schema but landing in a later version.
const RESERVED_ARGS: &[&str] = &["format", "ensure", "fields", "lines", "block"];

/// The `file` directive takes `path:` plus `content:` or `source:` (mutually
/// exclusive), and optional `mode:`/`user:`/`group:` — each resolves through
/// the argument-defaults cascade.
pub(super) fn parse(at: &At, map: &Mapping, env: &mut Env) -> Result<File, Error> {
    for (key, _) in map {
        let key = key.as_str().unwrap();
        match key {
            "path" | "content" | "source" | "mode" | "user" | "group" => {}
            key if RESERVED_ARGS.contains(&key) => {
                return Err(at.err(format!(
                    "file argument '{key}' is not implemented in this version"
                )));
            }
            key => {
                return Err(at.err(format!(
                    "unrecognized argument '{key}' for type 'file' \
                     (known arguments: path, content, source, mode, user, group)"
                )));
            }
        }
    }

    let user = match env.arg(map, "user") {
        None => None,
        Some(v) => match v.as_str() {
            Some("") => return Err(at.err("'user' must not be empty")),
            Some(u) => Some(u.to_string()),
            None => return Err(at.err("'user' must be a string")),
        },
    };
    let group = match env.arg(map, "group") {
        None => None,
        Some(v) => match v.as_str() {
            Some("") => return Err(at.err("'group' must not be empty")),
            Some(g) => Some(crate::users::group(g).map_err(|e| at.err(e))?),
            None => return Err(at.err("'group' must be a string")),
        },
    };
    let target = match env.arg(map, "path") {
        None => return Err(at.err("'file' requires 'path'")),
        Some(v) => match v.as_str() {
            Some(raw) => resolve(raw, user.as_deref(), group).map_err(|msg| at.err(msg))?,
            None => return Err(at.err("'path' must be a string")),
        },
    };
    let content = match (env.arg(map, "content"), env.arg(map, "source")) {
        (Some(_), Some(_)) => {
            return Err(at.err("'content' and 'source' are mutually exclusive"));
        }
        (None, None) => return Err(at.err("'file' requires 'content' or 'source'")),
        (Some(v), None) => scalar(&v)
            .map(String::into_bytes)
            .ok_or_else(|| at.err("'content' must be a scalar"))?,
        (None, Some(v)) => match v.as_str() {
            Some(raw) => read_source(raw, at).map_err(|msg| at.err(msg))?,
            None => return Err(at.err("'source' must be a string")),
        },
    };
    let mode = match env.arg(map, "mode") {
        None => None,
        Some(v) => Some(parse_mode(&v).map_err(|msg| at.err(msg))?),
    };
    Ok(File {
        target,
        content,
        mode,
    })
}

/// Existence plus byte-exact content at `target` — ownership is unchecked;
/// mode is checked only when declared. A symlink at `target` is drift; a
/// directory or other non-file is an error. Shared by user scope (target
/// under home) and the system helper's `FullCopy` op (ADR-0002).
pub(crate) fn check_target(target: &Path, content: &[u8], mode: Option<u32>) -> Verdict {
    let md = match fs::symlink_metadata(target) {
        Ok(md) => md,
        Err(e) if e.kind() == ErrorKind::NotFound => {
            return Verdict::Drifted(
                Drift::new("missing")
                    .with_content(None, Some(String::from_utf8_lossy(content).into_owned())),
            );
        }
        Err(e) => return Verdict::Failed(format!("cannot stat {target:?}: {e}")),
    };
    let ft = md.file_type();
    if ft.is_symlink() {
        let summary = match fs::read_link(target) {
            Ok(dest) => format!("is a symlink -> {}", dest.display()),
            Err(_) => "is a symlink".to_string(),
        };
        return Verdict::Drifted(Drift::new(summary));
    }
    if !ft.is_file() {
        return Verdict::Failed(if ft.is_dir() {
            format!("{target:?} is a directory")
        } else {
            format!("{target:?} is not a regular file")
        });
    }
    let mut drift = Vec::new();
    let mut detail = None;
    match fs::read(target) {
        Ok(bytes) => {
            if bytes != content {
                drift.push("content differs".to_string());
                detail = Some((
                    Some(String::from_utf8_lossy(&bytes).into_owned()),
                    Some(String::from_utf8_lossy(content).into_owned()),
                ));
            }
        }
        Err(e) => return Verdict::Failed(format!("cannot read {target:?}: {e}")),
    }
    if let Some(mode) = mode {
        let live = md.permissions().mode() & 0o777;
        if live != mode {
            drift.push(format!("mode is {live:04o}, expected {mode:04o}"));
        }
    }
    match drift.as_slice() {
        [] => Verdict::Conforms,
        parts => {
            let mut d = Drift::new(parts.join(", "));
            if let Some((live, expected)) = detail {
                d = d.with_content(live, expected);
            }
            Verdict::Drifted(d)
        }
    }
}

impl File {
    /// The absolute managed path — `path` relative to `home`, or the
    /// absolute path itself for system-scope targets.
    fn abs(&self, home: &Path) -> PathBuf {
        match &self.target {
            Target::Home { rel, .. } => home.join(rel),
            Target::System { path, .. } => path.clone(),
        }
    }

    /// The system-scope op this file becomes — `None` for user-scope
    /// targets applied in-process.
    pub(crate) fn sys_op(&self, home: &Path) -> Option<SysOp> {
        let (path, owner) = match &self.target {
            Target::Home {
                root_write: false, ..
            } => return None,
            Target::Home { rel, owner, .. } => (home.join(rel), *owner),
            Target::System { path, owner } => (path.clone(), *owner),
        };
        Some(SysOp::FullCopy {
            path,
            content: self.content.clone(),
            mode: self.mode,
            owner,
        })
    }

    /// One-line identity for reports — the absolute managed path.
    pub fn describe(&self, home: &Path) -> String {
        self.abs(home).display().to_string()
    }

    /// Existence plus byte-exact content — see `check_target`; system
    /// targets go through `sys`.
    pub fn check(&self, home: &Path, sys: &mut System) -> Verdict {
        match self.sys_op(home) {
            None => check_target(&self.abs(home), &self.content, self.mode),
            Some(op) => sys.check(&op),
        }
    }

    /// Atomic write — see `apply_target`; system targets and `root_write`
    /// homes go through `sys`.
    pub fn apply(&self, home: &Path, sys: &mut System) -> Result<(), String> {
        match &self.target {
            Target::Home {
                root_write: false,
                rel,
                owner,
            } => apply_target(&home.join(rel), &self.content, self.mode, *owner),
            _ => sys.apply(&self.sys_op(home).expect("non-local targets have an op")),
        }
    }
}

/// Atomic write: temp file in the target directory, then rename. Parent
/// dirs are created `0755 & ~umask`; a declared mode is applied exactly,
/// otherwise a new file lands `0644 & ~umask` and an existing file keeps
/// its mode; a symlink is replaced by the real file. `owner` chowns the
/// placed file and any dirs this write creates — never anything that
/// already existed. No backups.
pub(crate) fn apply_target(
    target: &Path,
    content: &[u8],
    mode: Option<u32>,
    owner: Option<Owner>,
) -> Result<(), String> {
    let Some(parent) = target.parent() else {
        return Err(format!("{target:?} has no parent directory"));
    };

    let mut missing = Vec::new();
    let mut dir = parent;
    while !dir.is_dir() {
        if dir.exists() {
            return Err(format!("{dir:?} is not a directory"));
        }
        missing.push(dir.to_path_buf());
        dir = dir.parent().expect("filesystem root always exists");
    }
    for d in missing.iter().rev() {
        DirBuilder::new()
            .mode(0o755)
            .create(d)
            .map_err(|e| format!("cannot create {d:?}: {e}"))?;
        if let Some(Owner { uid, gid }) = owner {
            std::os::unix::fs::chown(d, uid, gid)
                .map_err(|e| format!("cannot chown {d:?}: {e}"))?;
        }
    }

    let existing_mode = fs::symlink_metadata(target)
        .ok()
        .filter(|m| m.is_file())
        .map(|m| m.permissions().mode() & 0o777);
    let effective_mode = mode.or(existing_mode);

    let Some(name) = target.file_name().map(|n| n.to_string_lossy()) else {
        return Err(format!("{target:?} has no file name"));
    };
    let tmp = parent.join(format!(".{name}.keepakonf-{}", std::process::id()));

    let result = (|| -> std::io::Result<()> {
        let mut f = OpenOptions::new()
            .write(true)
            .create_new(true)
            .mode(effective_mode.unwrap_or(0o644))
            .open(&tmp)?;
        f.write_all(content)?;
        f.sync_all()?;
        if let Some(mode) = effective_mode {
            f.set_permissions(fs::Permissions::from_mode(mode))?;
        }
        if let Some(Owner { uid, gid }) = owner {
            std::os::unix::fs::chown(&tmp, uid, gid)?;
        }
        fs::rename(&tmp, target)
    })();
    if result.is_err() {
        let _ = fs::remove_file(&tmp);
    }
    result.map_err(|e| format!("cannot write {target:?}: {e}"))
}

/// A YAML scalar in its string form — what `content:` is written as.
fn scalar(value: &Value) -> Option<String> {
    match value {
        Value::String(s) => Some(s.clone()),
        Value::Number(n) => Some(n.to_string()),
        Value::Bool(b) => Some(b.to_string()),
        _ => None,
    }
}

/// Validate and normalize `path:` + `user:` + `group:` into a target.
/// `~/` prefixes and plain relative paths resolve under the target user's
/// home; `~user/` names a target account like `user:` does (they must
/// agree); absolute paths are system scope — `user:`/`group:` then only
/// set ownership. `..` is resolved and escaping home is an error.
fn resolve(raw: &str, user: Option<&str>, group: Option<u32>) -> Result<Target, String> {
    if raw.starts_with('/') {
        let owner = match (user, group) {
            (None, None) => None,
            // Absolute paths default to the writer's ids — root:root under
            // elevation; `user:`/`group:` override each side.
            (user, group) => {
                let acct = user.map(crate::users::account).transpose()?;
                Some(Owner {
                    uid: acct.as_ref().map(|a| a.uid),
                    gid: group.or(acct.as_ref().map(|a| a.gid)),
                })
            }
        };
        return Ok(Target::System {
            path: PathBuf::from(raw),
            owner,
        });
    }

    let (named, rel) = if raw == "~" {
        (None, "")
    } else if let Some(rest) = raw.strip_prefix("~/") {
        (None, rest)
    } else if let Some(rest) = raw.strip_prefix('~') {
        match rest.split_once('/') {
            Some((name, rest)) => (Some(name), rest),
            None => (Some(rest), ""),
        }
    } else {
        (None, raw)
    };

    let user = match (named, user) {
        (Some(named), Some(user)) if named != user => {
            return Err(format!("'path' targets ~{named} but 'user' is '{user}'"));
        }
        (Some(named), _) => Some(named),
        (None, user) => user,
    };

    let mut out = PathBuf::new();
    for comp in Path::new(rel).components() {
        match comp {
            Component::CurDir => {}
            Component::Normal(part) => out.push(part),
            Component::ParentDir => {
                if !out.pop() {
                    return Err("'path' escapes the target user's home".into());
                }
            }
            _ => unreachable!("relative path has no root or prefix"),
        }
    }
    if out.as_os_str().is_empty() {
        return Err("'path' must not be empty".into());
    }

    let acct = match user {
        Some(name) => Some(crate::users::account(name)?),
        None => None,
    };
    // A `user:`/`~user` naming another account — helper-executed and
    // chowned to them; `group:` overrides their primary group.
    if let Some(acct) = &acct
        && Some(acct.uid) != crate::users::euid()
    {
        return Ok(Target::System {
            path: acct.home.join(&out),
            owner: Some(Owner {
                uid: Some(acct.uid),
                gid: Some(group.unwrap_or(acct.gid)),
            }),
        });
    }
    // The invoking account's own files — `group:` pins the file's group:
    // chgrp it in-process when it's one of the process's gids (root
    // chowns anything), else the write goes through the helper and
    // chowns back to the effective user.
    let root_write = group.is_some_and(|gid| {
        crate::users::euid() != Some(0) && !crate::users::groups().contains(&gid)
    });
    let owner = group.map(|gid| Owner {
        uid: root_write.then(|| crate::users::euid().unwrap_or(0)),
        gid: Some(gid),
    });
    Ok(Target::Home {
        rel: out,
        owner,
        root_write,
    })
}

/// Read a `source:` payload — a path resolved under the config directory
/// (the group file's parent), read at load time.
fn read_source(raw: &str, at: &At) -> Result<Vec<u8>, String> {
    if raw.starts_with('/') {
        return Err("'source' must be a path relative to the config directory".into());
    }
    if raw.starts_with('~') {
        return Err("'~' paths are not supported for 'source'".into());
    }
    let mut rel = PathBuf::new();
    for comp in Path::new(raw).components() {
        match comp {
            Component::CurDir => {}
            Component::Normal(part) => rel.push(part),
            Component::ParentDir => {
                if !rel.pop() {
                    return Err("'source' escapes the config directory".into());
                }
            }
            _ => unreachable!("relative path has no root or prefix"),
        }
    }
    if rel.as_os_str().is_empty() {
        return Err("'source' must not be empty".into());
    }
    let confdir = at.path.parent().unwrap_or(Path::new("."));
    let path = confdir.join(&rel);
    fs::read(&path).map_err(|e| format!("cannot read source {path:?}: {e}"))
}

/// A `mode:` argument — a string of octal digits (`"600"`, `"0600"`),
/// `0o777` at most.
fn parse_mode(v: &Value) -> Result<u32, String> {
    let Value::String(s) = v else {
        return Err("'mode' must be a string of octal digits".into());
    };
    let digits = s.trim();
    if digits.is_empty() || !digits.chars().all(|c| ('0'..='7').contains(&c)) {
        return Err(format!(
            "'mode' must be a string of octal digits, got '{s}'"
        ));
    }
    let mode = u32::from_str_radix(digits, 8).expect("digits are octal");
    if mode > 0o777 {
        return Err(format!("'mode' must not exceed 0o777, got '{s}'"));
    }
    Ok(mode)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn parse_directive(yaml: &str) -> Result<File, String> {
        parse_directive_env(yaml, &[])
    }

    /// Parse with extra group-level defaults (name → YAML value).
    fn parse_directive_env(yaml: &str, group_defaults: &[(&str, &str)]) -> Result<File, String> {
        parse_at(yaml, group_defaults, Path::new("g.yaml"))
    }

    /// Parse as if `group_path` were the group file — its parent stands in
    /// for the config directory, so `source:` resolves inside it.
    fn parse_at(
        yaml: &str,
        group_defaults: &[(&str, &str)],
        group_path: &Path,
    ) -> Result<File, String> {
        let raw: Value = serde_yaml_ng::from_str(yaml).unwrap();
        let Value::Mapping(mut map) = raw else {
            panic!("test input must be a map");
        };
        // Mirror dispatch: kinds see arguments only.
        map.remove("type");
        map.remove("when");
        let mut group = crate::config::Scope::new("g");
        for (name, raw_v) in group_defaults {
            let v: Value = serde_yaml_ng::from_str(raw_v).unwrap();
            group.set(*name, v);
        }
        let mut global = crate::config::Scope::new("keepakonf.yaml");
        let mut env = Env {
            group: &mut group,
            global: &mut global,
        };
        let at = At {
            path: group_path,
            group: "g",
            index: 0,
        };
        parse(&at, &map, &mut env).map_err(|e| e.to_string())
    }

    /// The home-relative path a Home target carries.
    fn rel(f: &File) -> &Path {
        match &f.target {
            Target::Home { rel, .. } => rel,
            Target::System { path, .. } => panic!("expected Home, got {path:?}"),
        }
    }

    /// The (path, owner) a System target carries.
    fn abs(f: &File) -> (&Path, Option<Owner>) {
        match &f.target {
            Target::System { path, owner } => (path, *owner),
            Target::Home { rel, .. } => panic!("expected System, got {rel:?}"),
        }
    }

    #[test]
    fn relative_path_resolves_under_home() {
        let f = parse_directive("type: file\npath: .config/x\ncontent: hi").unwrap();
        assert_eq!(rel(&f), PathBuf::from(".config/x"));
        assert_eq!(f.content, b"hi".to_vec());
    }

    #[test]
    fn tilde_path_resolves_under_home() {
        let f = parse_directive("type: file\npath: ~/a/b\ncontent: x").unwrap();
        assert_eq!(rel(&f), PathBuf::from("a/b"));
    }

    #[test]
    fn dotdot_inside_home_is_resolved() {
        let f = parse_directive("type: file\npath: a/../b\ncontent: x").unwrap();
        assert_eq!(rel(&f), PathBuf::from("b"));
    }

    #[test]
    fn dotdot_escaping_home_is_an_error() {
        for path in ["../x", "a/../../b", "~/../../etc/passwd"] {
            let yaml = format!("type: file\npath: {path}\ncontent: x");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains("escapes"), "{path}: {err}");
        }
    }

    #[test]
    fn empty_path_is_an_error() {
        for path in ["''", "'~'", "'.'"] {
            let yaml = format!("type: file\npath: {path}\ncontent: x");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains("empty"), "{path}: {err}");
        }
    }

    #[test]
    fn absolute_path_is_system_scope_root_owned() {
        let f = parse_directive("type: file\npath: /etc/fstab\ncontent: x").unwrap();
        let (path, owner) = abs(&f);
        assert_eq!(path, PathBuf::from("/etc/fstab"));
        assert_eq!(owner, None);
    }

    #[test]
    fn user_arg_targets_that_account() {
        let f = parse_directive("type: file\npath: ~/.ssh/config\ncontent: x\nuser: root").unwrap();
        if crate::users::euid() == Some(0) {
            // Under root, `user: root` is plain user scope.
            assert_eq!(rel(&f), PathBuf::from(".ssh/config"));
        } else {
            let (path, owner) = abs(&f);
            assert_eq!(path, PathBuf::from("/root/.ssh/config"));
            assert_eq!(
                owner,
                Some(Owner {
                    uid: Some(0),
                    gid: Some(0)
                })
            );
        }
    }

    #[test]
    fn tilde_user_targets_that_account() {
        let f = parse_directive("type: file\npath: ~root/x\ncontent: x").unwrap();
        if crate::users::euid() == Some(0) {
            assert_eq!(rel(&f), PathBuf::from("x"));
        } else {
            let (path, owner) = abs(&f);
            assert_eq!(path, PathBuf::from("/root/x"));
            assert_eq!(
                owner,
                Some(Owner {
                    uid: Some(0),
                    gid: Some(0)
                })
            );
        }
    }

    #[test]
    fn tilde_user_and_user_arg_must_agree() {
        let err =
            parse_directive("type: file\npath: ~root/x\ncontent: x\nuser: daemon").unwrap_err();
        assert!(err.contains("~root"), "{err}");
        assert!(err.contains("daemon"), "{err}");
        let same = parse_directive("type: file\npath: ~root/x\ncontent: x\nuser: root").unwrap();
        assert!(same.sys_op(Path::new("/h")).is_some() || crate::users::euid() == Some(0));
    }

    #[test]
    fn user_arg_on_absolute_path_sets_ownership() {
        // `user:` outside the home it resolves is an ownership override —
        // a file owned by someone outside their home.
        let f = parse_directive("type: file\npath: /etc/fstab\ncontent: x\nuser: root").unwrap();
        let (path, owner) = abs(&f);
        assert_eq!(path, PathBuf::from("/etc/fstab"));
        assert_eq!(
            owner,
            Some(Owner {
                uid: Some(0),
                gid: Some(0)
            })
        );
    }

    #[test]
    fn unknown_users_are_errors() {
        for yaml in [
            "type: file\npath: x\ncontent: y\nuser: keepakonf-no-such-user",
            "type: file\npath: ~keepakonf-no-such-user/x\ncontent: y",
        ] {
            let err = parse_directive(yaml).unwrap_err();
            assert!(err.contains("unknown user"), "{yaml}: {err}");
        }
    }

    #[test]
    fn user_must_be_a_nonempty_string() {
        for v in ["''", "42", "[x]"] {
            let yaml = format!("type: file\npath: x\ncontent: y\nuser: {v}");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains("'user'"), "{v}: {err}");
        }
    }

    #[test]
    fn user_naming_self_is_plain_user_scope() {
        let me = crate::users::by_uid(crate::users::euid().unwrap()).unwrap();
        let f = parse_directive(&format!(
            "type: file\npath: ~/x\ncontent: y\nuser: {}",
            me.name
        ))
        .unwrap();
        assert_eq!(rel(&f), PathBuf::from("x"));
    }

    /// The (owner, root_write) a Home target carries.
    fn home_target(f: &File) -> (Option<Owner>, bool) {
        match &f.target {
            Target::Home {
                owner, root_write, ..
            } => (*owner, *root_write),
            Target::System { path, .. } => panic!("expected Home, got {path:?}"),
        }
    }

    #[test]
    fn group_arg_on_absolute_path_keeps_the_root_uid() {
        // `group:` alone touches the group only — the uid stays the
        // writer's (root under elevation).
        let f = parse_directive("type: file\npath: /etc/fstab\ncontent: x\ngroup: root").unwrap();
        let (path, owner) = abs(&f);
        assert_eq!(path, PathBuf::from("/etc/fstab"));
        assert_eq!(
            owner,
            Some(Owner {
                uid: None,
                gid: Some(0)
            })
        );
    }

    #[test]
    fn user_and_group_combine_on_absolute_path() {
        let f =
            parse_directive("type: file\npath: /etc/fstab\ncontent: x\nuser: daemon\ngroup: root")
                .unwrap();
        let (_, owner) = abs(&f);
        // uid is daemon's (1 on essentially every system), gid overridden.
        assert_eq!(owner.unwrap().gid, Some(0));
    }

    #[test]
    fn group_in_own_groups_stays_local() {
        let name = crate::users::group_name(crate::users::egid().unwrap())
            .expect("the primary group has a name");
        let f =
            parse_directive(&format!("type: file\npath: x\ncontent: y\ngroup: {name}")).unwrap();
        let (owner, root_write) = home_target(&f);
        assert_eq!(
            owner,
            Some(Owner {
                uid: None,
                gid: Some(crate::users::egid().unwrap())
            })
        );
        assert!(!root_write, "a chgrp-able group applies in-process");
    }

    #[test]
    fn group_outside_own_groups_needs_the_helper() {
        let f = parse_directive("type: file\npath: x\ncontent: y\ngroup: root").unwrap();
        let (owner, root_write) = home_target(&f);
        if crate::users::euid() == Some(0) {
            assert!(!root_write, "root chowns anything in-process");
        } else {
            assert!(root_write, "an unchgrp-able group needs root");
            assert_eq!(
                owner,
                Some(Owner {
                    uid: Some(crate::users::euid().unwrap()),
                    gid: Some(0)
                })
            );
            // The write is a system op under the effective home.
            let op = f.sys_op(Path::new("/h")).unwrap();
            assert!(matches!(
                op,
                SysOp::FullCopy {
                    owner: Some(Owner { gid: Some(0), .. }),
                    ..
                }
            ));
        }
    }

    #[test]
    fn group_with_other_user_overrides_the_primary_gid() {
        let f = parse_directive("type: file\npath: ~root/x\ncontent: y\ngroup: daemon").unwrap();
        if crate::users::euid() == Some(0) {
            // Root chowns anything in-process — uid stays the writer's.
            let (owner, _) = home_target(&f);
            assert_eq!(
                owner,
                Some(Owner {
                    uid: None,
                    gid: Some(crate::users::group("daemon").unwrap())
                })
            );
        } else {
            let (path, owner) = abs(&f);
            assert_eq!(path, PathBuf::from("/root/x"));
            assert_eq!(
                owner,
                Some(Owner {
                    uid: Some(0),
                    gid: Some(crate::users::group("daemon").unwrap())
                })
            );
        }
    }

    #[test]
    fn group_must_be_a_nonempty_known_name() {
        for (v, needle) in [
            ("''", "'group'"),
            ("42", "'group'"),
            ("[x]", "'group'"),
            ("keepakonf-no-such-group", "unknown group"),
        ] {
            let yaml = format!("type: file\npath: x\ncontent: y\ngroup: {v}");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains(needle), "{v}: {err}");
        }
    }

    #[test]
    fn non_scalar_content_is_an_error() {
        for content in ["[a, b]", "{k: v}", "~"] {
            let yaml = format!("type: file\npath: x\ncontent: {content}");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains("scalar"), "{content}: {err}");
        }
    }

    #[test]
    fn scalar_content_uses_its_string_form() {
        let f = parse_directive("type: file\npath: x\ncontent: 42").unwrap();
        assert_eq!(f.content, b"42".to_vec());
        let f = parse_directive("type: file\npath: x\ncontent: true").unwrap();
        assert_eq!(f.content, b"true".to_vec());
    }

    #[test]
    fn source_reads_payload_from_the_config_directory() {
        let dir = tempfile::tempdir().unwrap();
        fs::create_dir(dir.path().join("files")).unwrap();
        fs::write(dir.path().join("files/gitconfig"), "payload").unwrap();
        let f = parse_at(
            "type: file\npath: x\nsource: files/gitconfig",
            &[],
            &dir.path().join("g.yaml"),
        )
        .unwrap();
        assert_eq!(f.content, b"payload".to_vec());
    }

    #[test]
    fn source_bad_paths_are_errors() {
        let dir = tempfile::tempdir().unwrap();
        for (src, needle) in [
            ("/etc/passwd", "relative"),
            ("~/x", "~"),
            ("'~'", "~"),
            ("../x", "escapes"),
            ("''", "empty"),
            ("missing.txt", "cannot read source"),
        ] {
            let yaml = format!("type: file\npath: x\nsource: {src}");
            let err = parse_at(&yaml, &[], &dir.path().join("g.yaml")).unwrap_err();
            assert!(err.contains(needle), "{src}: {err}");
        }
    }

    #[test]
    fn content_and_source_are_mutually_exclusive() {
        let dir = tempfile::tempdir().unwrap();
        fs::write(dir.path().join("p"), "x").unwrap();
        let err = parse_at(
            "type: file\npath: x\ncontent: y\nsource: p",
            &[],
            &dir.path().join("g.yaml"),
        )
        .unwrap_err();
        assert!(err.contains("mutually exclusive"), "{err}");
    }

    #[test]
    fn mode_parses_octal_digits() {
        let f = parse_directive("type: file\npath: x\ncontent: y\nmode: \"600\"").unwrap();
        assert_eq!(f.mode, Some(0o600));
        let f = parse_directive("type: file\npath: x\ncontent: y\nmode: \"0644\"").unwrap();
        assert_eq!(f.mode, Some(0o644));
    }

    #[test]
    fn bad_modes_are_errors() {
        for mode in ["888", "1000", "u+rw", "''", "600x"] {
            let yaml = format!("type: file\npath: x\ncontent: y\nmode: \"{mode}\"");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains("'mode'"), "{mode}: {err}");
        }
        for mode in ["600", "0o600", "true"] {
            let yaml = format!("type: file\npath: x\ncontent: y\nmode: {mode}");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains("string"), "{mode}: {err}");
        }
    }

    #[test]
    fn reserved_file_args_fail_loudly() {
        for key in RESERVED_ARGS {
            let yaml = format!("type: file\npath: x\ncontent: y\n{key}: whatever");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains(key), "{key}: {err}");
            assert!(err.contains("not implemented"), "{key}: {err}");
        }
    }

    #[test]
    fn unknown_file_arg_is_an_error() {
        for key in ["bogus", "depends", "defaults"] {
            let yaml = format!("type: file\npath: x\ncontent: y\n{key}: 1");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(
                err.contains(&format!("unrecognized argument '{key}'")),
                "{key}: {err}"
            );
        }
    }

    #[test]
    fn defaults_fill_missing_args_and_directive_wins() {
        let f = parse_directive_env("type: file\npath: x", &[("content", "fallback")]).unwrap();
        assert_eq!(f.content, b"fallback".to_vec());
        let f = parse_directive_env(
            "type: file\npath: x\ncontent: own",
            &[("content", "fallback")],
        )
        .unwrap();
        assert_eq!(f.content, b"own".to_vec());
    }

    #[test]
    fn missing_path_or_content_is_an_error() {
        let err = parse_directive("type: file\ncontent: y").unwrap_err();
        assert!(err.contains("requires 'path'"), "{err}");
        let err = parse_directive("type: file\npath: x").unwrap_err();
        assert!(err.contains("requires 'content'"), "{err}");
        let err = parse_directive("type: file").unwrap_err();
        assert!(err.contains("requires 'path'"), "{err}");
    }
}
