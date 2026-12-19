mod file;

use std::fmt;
use std::path::Path;

use serde_yaml_ng::Value;

use crate::config::Error;

pub use file::File;

/// A parsed directive — the unit of the expected configuration. The `type`
/// key discriminates; each variant carries that type's validated arguments.
#[derive(Debug)]
pub enum Directive {
    File(File),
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

/// Validate one directive. Errors name the group, the directive index and the
/// offending key.
pub(crate) fn parse(
    path: &Path,
    group: &str,
    index: usize,
    raw: &Value,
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
        "file" => file::parse(&at, map).map(Directive::File),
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
        parse(Path::new("g.yaml"), "g", 0, &raw).map_err(|e| e.to_string())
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
