use std::path::{Component, Path, PathBuf};

use serde_yaml_ng::Value;

use crate::config::Error;

/// A parsed directive — the unit of the expected configuration. The `type`
/// key discriminates; each variant carries that type's validated arguments.
#[derive(Debug)]
pub enum Directive {
    File(File),
}

/// `type: file` — a full copy under the target user's home.
#[derive(Debug)]
pub struct File {
    /// Normalized path relative to the target user's home — never empty,
    /// never escapes home.
    pub path: PathBuf,
    /// Verbatim content to place (scalars in their string form).
    pub content: String,
}

/// Directive types known to the schema but landing in a later version.
const RESERVED_TYPES: &[&str] = &["package", "dconf"];

/// `file` arguments known to the schema but landing in a later version.
const RESERVED_FILE_ARGS: &[&str] = &[
    "source", "mode", "user", "group", "format", "ensure", "fields", "lines", "block",
];

/// Envelope keys applying to every directive type, unimplemented for now.
/// (`depends` is group-level only — on a directive it is an unrecognized
/// argument.)
const RESERVED_ENVELOPE_KEYS: &[&str] = &["when"];

/// Validate one directive. Errors name the group, the directive index and
/// the offending key.
pub(crate) fn parse(
    path: &Path,
    group: &str,
    index: usize,
    raw: &Value,
) -> Result<Directive, Error> {
    let fail = |msg: std::fmt::Arguments<'_>| {
        Error::at(path, format!("group '{group}', directive #{index}: {msg}"))
    };

    let Value::Mapping(map) = raw else {
        return Err(fail(format_args!(
            "expected a map of 'type' plus arguments"
        )));
    };
    for key in map.keys() {
        if key.as_str().is_none() {
            return Err(fail(format_args!("non-string key")));
        }
    }
    let ty = match map
        .iter()
        .find(|(k, _)| k.as_str() == Some("type"))
        .map(|(_, v)| v)
    {
        None => return Err(fail(format_args!("missing required 'type'"))),
        Some(v) => match v.as_str() {
            Some(ty) => ty,
            None => return Err(fail(format_args!("'type' must be a string"))),
        },
    };

    match ty {
        "file" => parse_file(path, group, index, map).map(Directive::File),
        ty if RESERVED_TYPES.contains(&ty) => Err(fail(format_args!(
            "directive type '{ty}' is not implemented in this version"
        ))),
        ty => Err(fail(format_args!(
            "unknown directive type '{ty}' — known types: file, {}",
            RESERVED_TYPES.join(", ")
        ))),
    }
}

/// The `file` directive takes exactly `path:` and `content:` in this version.
fn parse_file(
    path: &Path,
    group: &str,
    index: usize,
    map: &serde_yaml_ng::Mapping,
) -> Result<File, Error> {
    let fail = |msg: std::fmt::Arguments<'_>| {
        Error::at(path, format!("group '{group}', directive #{index}: {msg}"))
    };
    let mut raw_path: Option<&str> = None;
    let mut content: Option<&Value> = None;
    for (key, value) in map {
        let key = key.as_str().unwrap();
        match key {
            "type" => {}
            key if RESERVED_ENVELOPE_KEYS.contains(&key) => {
                return Err(fail(format_args!(
                    "'{key}' is not implemented in this version"
                )));
            }
            "path" => {
                raw_path = Some(match value.as_str() {
                    Some(s) => s,
                    None => return Err(fail(format_args!("'path' must be a string"))),
                });
            }
            "content" => content = Some(value),
            key if RESERVED_FILE_ARGS.contains(&key) => {
                return Err(fail(format_args!(
                    "file argument '{key}' is not implemented in this version"
                )));
            }
            key => {
                return Err(fail(format_args!(
                    "unrecognized argument '{key}' for type 'file' \
                     (known arguments: path, content)"
                )));
            }
        }
    }

    let path = match raw_path {
        None => return Err(fail(format_args!("'file' requires 'path'"))),
        Some(raw) => resolve(raw).map_err(|msg| fail(format_args!("{msg}")))?,
    };
    let content = match content {
        None => return Err(fail(format_args!("'file' requires 'content'"))),
        Some(value) => {
            scalar(value).ok_or_else(|| fail(format_args!("'content' must be a scalar")))?
        }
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

    fn parse_directive(yaml: &str) -> Result<Directive, String> {
        let raw: Value = serde_yaml_ng::from_str(yaml).unwrap();
        parse(Path::new("g.yaml"), "g", 0, &raw).map_err(|e| e.to_string())
    }

    #[test]
    fn relative_path_resolves_under_home() {
        let Ok(Directive::File(f)) = parse_directive("type: file\npath: .config/x\ncontent: hi")
        else {
            panic!("expected a file directive");
        };
        assert_eq!(f.path, PathBuf::from(".config/x"));
        assert_eq!(f.content, "hi");
    }

    #[test]
    fn tilde_path_resolves_under_home() {
        let Ok(Directive::File(f)) = parse_directive("type: file\npath: ~/a/b\ncontent: x") else {
            panic!("expected a file directive");
        };
        assert_eq!(f.path, PathBuf::from("a/b"));
    }

    #[test]
    fn dotdot_inside_home_is_resolved() {
        let Ok(Directive::File(f)) = parse_directive("type: file\npath: a/../b\ncontent: x") else {
            panic!("expected a file directive");
        };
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
        let Ok(Directive::File(f)) = parse_directive("type: file\npath: x\ncontent: 42") else {
            panic!("expected a file directive");
        };
        assert_eq!(f.content, "42");
        let Ok(Directive::File(f)) = parse_directive("type: file\npath: x\ncontent: true") else {
            panic!("expected a file directive");
        };
        assert_eq!(f.content, "true");
    }

    #[test]
    fn non_map_directive_is_an_error() {
        let err = parse_directive("- nope").unwrap_err();
        assert!(err.contains("expected a map"), "{err}");
    }

    #[test]
    fn missing_type_is_an_error() {
        let err = parse_directive("path: x\ncontent: y").unwrap_err();
        assert!(err.contains("missing required 'type'"), "{err}");
    }

    #[test]
    fn reserved_types_fail_loudly() {
        for ty in RESERVED_TYPES {
            let err = parse_directive(&format!("type: {ty}")).unwrap_err();
            assert!(err.contains("not implemented"), "{ty}: {err}");
        }
    }

    #[test]
    fn unknown_type_lists_known_types() {
        let err = parse_directive("type: bogus").unwrap_err();
        assert!(err.contains("unknown directive type 'bogus'"), "{err}");
        assert!(err.contains("file"), "{err}");
    }

    #[test]
    fn reserved_envelope_keys_fail_loudly() {
        for key in RESERVED_ENVELOPE_KEYS {
            let yaml = format!("type: file\npath: x\ncontent: y\n{key}: whatever");
            let err = parse_directive(&yaml).unwrap_err();
            assert!(err.contains(key), "{key}: {err}");
            assert!(err.contains("not implemented"), "{key}: {err}");
        }
    }

    #[test]
    fn reserved_file_args_fail_loudly() {
        for key in RESERVED_FILE_ARGS {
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
