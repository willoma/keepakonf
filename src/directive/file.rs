use std::path::{Component, Path, PathBuf};

use serde_yaml_ng::{Mapping, Value};

use crate::config::Error;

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

/// The `file` directive takes exactly `path:` and `content:` in this version.
pub(super) fn parse(at: &At, map: &Mapping) -> Result<File, Error> {
    let mut raw_path: Option<&str> = None;
    let mut content: Option<&Value> = None;
    for (key, value) in map {
        let key = key.as_str().unwrap();
        match key {
            "type" => {}
            key if RESERVED_ENVELOPE_KEYS.contains(&key) => {
                return Err(at.err(format!("'{key}' is not implemented in this version")));
            }
            "path" => {
                raw_path = Some(match value.as_str() {
                    Some(s) => s,
                    None => return Err(at.err("'path' must be a string")),
                });
            }
            "content" => content = Some(value),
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

    let path = match raw_path {
        None => return Err(at.err("'file' requires 'path'")),
        Some(raw) => resolve(raw).map_err(|msg| at.err(msg))?,
    };
    let content = match content {
        None => return Err(at.err("'file' requires 'content'")),
        Some(value) => scalar(value).ok_or_else(|| at.err("'content' must be a scalar"))?,
    };
    Ok(File { path, content })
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
        let raw: Value = serde_yaml_ng::from_str(yaml).unwrap();
        let Value::Mapping(map) = raw else {
            panic!("test input must be a map");
        };
        let at = At {
            path: Path::new("g.yaml"),
            group: "g",
            index: 0,
        };
        parse(&at, &map).map_err(|e| e.to_string())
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
    fn missing_path_or_content_is_an_error() {
        let err = parse_directive("type: file\ncontent: y").unwrap_err();
        assert!(err.contains("requires 'path'"), "{err}");
        let err = parse_directive("type: file\npath: x").unwrap_err();
        assert!(err.contains("requires 'content'"), "{err}");
        let err = parse_directive("type: file").unwrap_err();
        assert!(err.contains("requires 'path'"), "{err}");
    }
}
