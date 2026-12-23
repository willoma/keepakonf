mod file;

use std::fmt;
use std::path::Path;

use serde_yaml_ng::Value;

use crate::config::{Env, Error};

use crate::when::Cond;

use file::File;
pub(crate) use file::{apply_target, check_target};

/// A parsed directive — the unit of the expected configuration. The `type`
/// key discriminates; the kind carries that type's validated arguments.
/// Envelope keys like `when` live on the directive itself, never inside a
/// kind.
#[derive(Debug)]
pub struct Directive {
    /// Envelope condition — the engine evaluates it before the directive
    /// runs; a non-match means the directive is skipped.
    pub when: Option<Cond>,
    kind: Kind,
}

/// The directive's type-specific payload.
#[derive(Debug)]
enum Kind {
    File(File),
}

impl Directive {
    /// Check the live system against this directive — user scope runs
    /// in-process, system scope goes through `sys` (ADR-0002).
    pub fn check(&self, home: &Path, sys: &mut crate::elevate::System) -> Verdict {
        match &self.kind {
            Kind::File(f) => f.check(home, sys),
        }
    }

    /// Mutate the live system toward this directive. Only meaningful on a
    /// drifted directive — check first.
    pub fn apply(&self, home: &Path, sys: &mut crate::elevate::System) -> Result<(), String> {
        match &self.kind {
            Kind::File(f) => f.apply(home, sys),
        }
    }

    /// System-scope operations this directive needs the helper to execute
    /// as root — the elevation preflight's input.
    pub fn system_ops(&self, home: &Path) -> Vec<crate::elevate::SysOp> {
        match &self.kind {
            Kind::File(f) => f.sys_op(home).into_iter().collect(),
        }
    }

    /// One-line identity for reports — what the directive manages.
    pub fn describe(&self, home: &Path) -> String {
        match &self.kind {
            Kind::File(f) => f.describe(home),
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
    /// Conditioned out by `when` — never checked, never applied, never
    /// counted; listed as skipped under `-v` only.
    Skipped,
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
    let when = match map.iter().find(|(k, _)| k.as_str() == Some("when")) {
        None => None,
        Some((_, v)) => Some(Cond::parse(v).map_err(|msg| at.err(msg))?),
    };

    // Kinds receive arguments only — envelope keys are consumed by dispatch.
    let mut args = map.clone();
    args.remove("type");
    args.remove("when");

    let kind = match ty {
        "file" => Kind::File(file::parse(&at, &args, env)?),
        ty if RESERVED_TYPES.contains(&ty) => {
            return Err(at.err(format!(
                "directive type '{ty}' is not implemented in this version"
            )));
        }
        ty => {
            return Err(at.err(format!("unknown directive type '{ty}'")));
        }
    };
    Ok(Directive { when, kind })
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
    fn unknown_type_names_the_bad_type() {
        let err = parse_directive("type: bogus").unwrap_err();
        assert!(err.contains("unknown directive type 'bogus'"), "{err}");
    }

    #[test]
    fn envelope_when_is_parsed() {
        let d = parse_directive("type: file\npath: x\ncontent: y\nwhen: {hostname: h}").unwrap();
        assert!(d.when.is_some());
    }

    #[test]
    fn malformed_when_is_an_error() {
        let err =
            parse_directive("type: file\npath: x\ncontent: y\nwhen: {bogusvar: h}").unwrap_err();
        assert!(err.contains("bogusvar"), "{err}");
        assert!(err.contains("directive #0"), "{err}");
    }
}
