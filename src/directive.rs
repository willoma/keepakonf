mod file;

use std::fmt;
use std::path::{Path, PathBuf};

use serde_yaml_ng::Value;

use crate::config::{Env, Error};

pub use file::File;

/// A parsed directive — the unit of the expected configuration. The `type`
/// key discriminates; each variant carries that type's validated arguments.
#[derive(Debug)]
pub enum Directive {
    File(File),
}

impl Directive {
    /// Check the live system against this directive.
    pub fn check(&self, home: &Path) -> Verdict {
        match self {
            Directive::File(f) => f.check(home),
        }
    }

    /// Mutate the live system toward this directive. Only meaningful on a
    /// drifted directive — check first.
    pub fn apply(&self, home: &Path) -> Result<(), String> {
        match self {
            Directive::File(f) => f.apply(home),
        }
    }

    /// One-line identity for reports — what the directive manages.
    pub fn describe(&self, home: &Path) -> String {
        match self {
            Directive::File(f) => PathBuf::from(home).join(&f.path).display().to_string(),
        }
    }
}

/// The outcome of checking one directive against the live system.
#[derive(Debug)]
pub enum Verdict {
    /// The live system already matches the expected configuration.
    Conforms,
    /// The live system differs — the drift says how.
    Drifted(Drift),
    /// The live state couldn't be determined — not drift; never aborts the
    /// survey.
    Failed(String),
}

/// What differs between the expected configuration and the live system.
#[derive(Debug)]
pub struct Drift {
    /// One-line description for the report.
    pub summary: String,
    /// Live content as read at check time, for `-v` diffs. `None` when the
    /// target is absent or not textual.
    pub live: Option<String>,
    /// Expected content, for `-v` diffs.
    pub expected: Option<String>,
}

impl Drift {
    pub(crate) fn new(summary: impl Into<String>) -> Self {
        Self {
            summary: summary.into(),
            live: None,
            expected: None,
        }
    }

    pub(crate) fn with_content(mut self, live: Option<String>, expected: Option<String>) -> Self {
        self.live = live;
        self.expected = expected;
        self
    }
}

/// Directive types known to the schema but landing in a later version.
const RESERVED_TYPES: &[&str] = &["package", "dconf"];

/// Envelope keys applying to every directive type, unimplemented for now.
/// (`depends` is group-level only — on a directive it is an unrecognized
/// argument.)
const RESERVED_ENVELOPE_KEYS: &[&str] = &["when"];

/// Where a directive sits in the expected configuration — group file, group
/// name and list index — to build self-explanatory error messages.
struct At<'a> {
    path: &'a Path,
    group: &'a str,
    index: usize,
}

impl At<'_> {
    fn err(&self, msg: impl fmt::Display) -> Error {
        Error::at(
            self.path,
            format!("group '{}', directive #{}: {msg}", self.group, self.index),
        )
    }
}

/// Validate one directive. `env` carries the default-argument scopes the
/// directive resolves against. Errors name the group, the directive index
/// and the offending key.
pub(crate) fn parse(
    path: &Path,
    group: &str,
    index: usize,
    raw: &Value,
    env: &mut Env,
) -> Result<Directive, Error> {
    let at = At { path, group, index };

    let Value::Mapping(map) = raw else {
        return Err(at.err("expected a map of 'type' plus arguments"));
    };
    for key in map.keys() {
        if key.as_str().is_none() {
            return Err(at.err("non-string key"));
        }
    }
    let ty = match map
        .iter()
        .find(|(k, _)| k.as_str() == Some("type"))
        .map(|(_, v)| v)
    {
        None => return Err(at.err("missing required 'type'")),
        Some(v) => match v.as_str() {
            Some(ty) => ty,
            None => return Err(at.err("'type' must be a string")),
        },
    };

    match ty {
        "file" => file::parse(&at, map, env).map(Directive::File),
        ty if RESERVED_TYPES.contains(&ty) => Err(at.err(format!(
            "directive type '{ty}' is not implemented in this version"
        ))),
        ty => Err(at.err(format!(
            "unknown directive type '{ty}' — known types: file, {}",
            RESERVED_TYPES.join(", ")
        ))),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn parse_directive(yaml: &str) -> Result<Directive, String> {
        let raw: Value = serde_yaml_ng::from_str(yaml).unwrap();
        let mut group = crate::config::Scope::new("g");
        let mut global = crate::config::Scope::new("keepakonf.yaml");
        let mut env = Env {
            group: &mut group,
            global: &mut global,
        };
        parse(Path::new("g.yaml"), "g", 0, &raw, &mut env).map_err(|e| e.to_string())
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
}
