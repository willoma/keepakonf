use std::fs::{self, DirBuilder, OpenOptions};
use std::io::{ErrorKind, Write};
use std::os::unix::fs::{DirBuilderExt, OpenOptionsExt, PermissionsExt};
use std::path::{Component, Path, PathBuf};

use serde_yaml_ng::{Mapping, Value};

use crate::config::{Env, Error};
use crate::directive::{Drift, Verdict};

use super::{At, RESERVED_ENVELOPE_KEYS};

/// `type: file` — a full copy under the target user's home.
#[derive(Debug)]
pub struct File {
    /// Normalized path relative to the target user's home — never empty,
    /// never escapes home.
    pub path: PathBuf,
    /// Verbatim content to place (scalars in their string form).
    pub content: String,
}

/// `file` arguments known to the schema but landing in a later version.
const RESERVED_ARGS: &[&str] = &[
    "source", "mode", "user", "group", "format", "ensure", "fields", "lines", "block",
];

/// The `file` directive takes exactly `path:` and `content:` in this
/// version — each resolves through the argument-defaults cascade.
pub(super) fn parse(at: &At, map: &Mapping, env: &mut Env) -> Result<File, Error> {
    for (key, _) in map {
        let key = key.as_str().unwrap();
        match key {
            "type" | "path" | "content" => {}
            key if RESERVED_ENVELOPE_KEYS.contains(&key) => {
                return Err(at.err(format!("'{key}' is not implemented in this version")));
            }
            key if RESERVED_ARGS.contains(&key) => {
                return Err(at.err(format!(
                    "file argument '{key}' is not implemented in this version"
                )));
            }
            key => {
                return Err(at.err(format!(
                    "unrecognized argument '{key}' for type 'file' \
                     (known arguments: path, content)"
                )));
            }
        }
    }

    let path = match env.arg(map, "path") {
        None => return Err(at.err("'file' requires 'path'")),
        Some(v) => match v.as_str() {
            Some(raw) => resolve(raw).map_err(|msg| at.err(msg))?,
            None => return Err(at.err("'path' must be a string")),
        },
    };
    let content = match env.arg(map, "content") {
        None => return Err(at.err("'file' requires 'content'")),
        Some(v) => scalar(&v).ok_or_else(|| at.err("'content' must be a scalar"))?,
    };
    Ok(File { path, content })
}

impl File {
    /// The absolute managed path — `path` relative to `home`.
    fn abs(&self, home: &Path) -> PathBuf {
        home.join(&self.path)
    }

    /// Existence plus byte-exact content — ownership and mode are unchecked.
    /// A symlink at `path` is drift; a directory or other non-file is an
    /// error.
    pub fn check(&self, home: &Path) -> Verdict {
        let target = self.abs(home);
        let md = match fs::symlink_metadata(&target) {
            Ok(md) => md,
            Err(e) if e.kind() == ErrorKind::NotFound => {
                return Verdict::Drifted(
                    Drift::new("missing").with_content(None, Some(self.content.clone())),
                );
            }
            Err(e) => return Verdict::Failed(format!("cannot stat {target:?}: {e}")),
        };
        let ft = md.file_type();
        if ft.is_symlink() {
            let summary = match fs::read_link(&target) {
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
        match fs::read(&target) {
            Ok(bytes) if bytes == self.content.as_bytes() => Verdict::Conforms,
            Ok(bytes) => Verdict::Drifted(Drift::new("content differs").with_content(
                Some(String::from_utf8_lossy(&bytes).into_owned()),
                Some(self.content.clone()),
            )),
            Err(e) => Verdict::Failed(format!("cannot read {target:?}: {e}")),
        }
    }

    /// Atomic write: temp file in the target directory, then rename. Parent
    /// dirs are created `0755 & ~umask`; a new file lands `0644 & ~umask`; an
    /// existing file keeps its mode; a symlink is replaced by the real file.
    /// No backups.
    pub fn apply(&self, home: &Path) -> Result<(), String> {
        let target = self.abs(home);
        let parent = target.parent().expect("path is never the root");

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
        }

        let existing_mode = fs::symlink_metadata(&target)
            .ok()
            .filter(|m| m.is_file())
            .map(|m| m.permissions().mode() & 0o777);

        let name = target
            .file_name()
            .expect("path is never empty")
            .to_string_lossy();
        let tmp = parent.join(format!(".{name}.keepakonf-{}", std::process::id()));

        let result = (|| -> std::io::Result<()> {
            let mut f = OpenOptions::new()
                .write(true)
                .create_new(true)
                .mode(existing_mode.unwrap_or(0o644))
                .open(&tmp)?;
            f.write_all(self.content.as_bytes())?;
            f.sync_all()?;
            if let Some(mode) = existing_mode {
                f.set_permissions(fs::Permissions::from_mode(mode))?;
            }
            fs::rename(&tmp, &target)
        })();
        if result.is_err() {
            let _ = fs::remove_file(&tmp);
        }
        result.map_err(|e| format!("cannot write {target:?}: {e}"))
    }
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

/// Validate and normalize a `path:` argument into a path relative to the
/// target user's home. `~/` prefixes and plain relative paths both resolve
/// under home; `..` is resolved and escaping home is an error. Absolute paths
/// are system scope and fail loudly.
fn resolve(raw: &str) -> Result<PathBuf, String> {
    let rel = if raw == "~" {
        ""
    } else if let Some(rest) = raw.strip_prefix("~/") {
        rest
    } else if raw.starts_with('/') {
        return Err("'path' is absolute — system scope is not implemented in this version".into());
    } else if raw.starts_with('~') {
        return Err("'~user' paths are not supported".into());
    } else {
        raw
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
    Ok(out)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn parse_directive(yaml: &str) -> Result<File, String> {
        parse_directive_env(yaml, &[])
    }

    /// Parse with extra group-level defaults (name → YAML value).
    fn parse_directive_env(yaml: &str, group_defaults: &[(&str, &str)]) -> Result<File, String> {
        let raw: Value = serde_yaml_ng::from_str(yaml).unwrap();
        let Value::Mapping(map) = raw else {
            panic!("test input must be a map");
        };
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
            path: Path::new("g.yaml"),
            group: "g",
            index: 0,
        };
        parse(&at, &map, &mut env).map_err(|e| e.to_string())
    }

    #[test]
    fn relative_path_resolves_under_home() {
        let f = parse_directive("type: file\npath: .config/x\ncontent: hi").unwrap();
        assert_eq!(f.path, PathBuf::from(".config/x"));
        assert_eq!(f.content, "hi");
    }

    #[test]
    fn tilde_path_resolves_under_home() {
        let f = parse_directive("type: file\npath: ~/a/b\ncontent: x").unwrap();
        assert_eq!(f.path, PathBuf::from("a/b"));
    }

    #[test]
    fn dotdot_inside_home_is_resolved() {
        let f = parse_directive("type: file\npath: a/../b\ncontent: x").unwrap();
        assert_eq!(f.path, PathBuf::from("b"));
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
    fn absolute_path_is_system_scope() {
        let err = parse_directive("type: file\npath: /etc/fstab\ncontent: x").unwrap_err();
        assert!(err.contains("system scope"), "{err}");
        assert!(err.contains("not implemented"), "{err}");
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
        assert_eq!(f.content, "42");
        let f = parse_directive("type: file\npath: x\ncontent: true").unwrap();
        assert_eq!(f.content, "true");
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
        assert_eq!(f.content, "fallback");
        let f = parse_directive_env(
            "type: file\npath: x\ncontent: own",
            &[("content", "fallback")],
        )
        .unwrap();
        assert_eq!(f.content, "own");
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
