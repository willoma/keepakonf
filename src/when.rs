use serde_yaml_ng::Value;

use crate::context::Context;

/// Context vars a `when` condition may test — the same set `keepakonf
/// context` dumps.
const VARS: &[&str] = &["hostname", "distrib", "family", "codename", "confdir"];

/// A `when` condition: a list of alternatives — the condition holds when
/// any alternative holds (OR). Each alternative maps context vars to
/// accepted values — every listed var must match (AND), and a var matches
/// when the context value equals any of its accepted values.
#[derive(Debug)]
pub struct Cond {
    alternatives: Vec<Vec<(String, Vec<String>)>>,
}

impl Cond {
    /// Parse a `when` value — a map, or a list of maps. Errors are plain
    /// messages; the caller attaches its own location context.
    pub fn parse(raw: &Value) -> Result<Cond, String> {
        let alternatives = match raw {
            Value::Mapping(_) => vec![parse_alternative(raw)?],
            Value::Sequence(list) => list
                .iter()
                .map(parse_alternative)
                .collect::<Result<_, _>>()?,
            _ => return Err("'when' must be a map or a list of maps".into()),
        };
        Ok(Cond { alternatives })
    }

    /// Whether the condition holds on this machine.
    pub fn matches(&self, ctx: &Context) -> bool {
        self.alternatives.iter().any(|alt| {
            alt.iter().all(|(var, accepted)| {
                ctx.get(var)
                    .is_some_and(|live| accepted.iter().any(|a| a == live))
            })
        })
    }
}

/// One map of a `when` value: every key ANDs, every value any-OFs.
fn parse_alternative(raw: &Value) -> Result<Vec<(String, Vec<String>)>, String> {
    let Value::Mapping(map) = raw else {
        return Err("'when' alternatives must be maps".into());
    };
    let mut alt = Vec::new();
    for (key, value) in map {
        let var = key
            .as_str()
            .ok_or_else(|| "'when' keys must be context var names".to_string())?;
        if !VARS.contains(&var) {
            return Err(format!(
                "unknown context var '{var}' in 'when' — testable vars: {}",
                VARS.join(", ")
            ));
        }
        let accepted = match value {
            Value::String(s) => vec![s.clone()],
            Value::Sequence(list) => list
                .iter()
                .map(|v| {
                    v.as_str()
                        .map(str::to_string)
                        .ok_or_else(|| format!("'when' values for '{var}' must be strings"))
                })
                .collect::<Result<_, _>>()?,
            _ => {
                return Err(format!(
                    "'when' value for '{var}' must be a string or a list of strings"
                ));
            }
        };
        alt.push((var.to_string(), accepted));
    }
    Ok(alt)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ctx() -> Context {
        Context {
            hostname: "desk".into(),
            distrib: "arch".into(),
            family: "arch".into(),
            codename: "none".into(),
            confdir: "/home/u/.config/keepakonf".into(),
        }
    }

    fn parse(yaml: &str) -> Result<Cond, String> {
        let raw: Value = serde_yaml_ng::from_str(yaml).unwrap();
        Cond::parse(&raw)
    }

    #[test]
    fn map_is_and_over_keys() {
        let c = parse("{hostname: desk, distrib: arch}").unwrap();
        assert!(c.matches(&ctx()));
        let c = parse("{hostname: desk, distrib: debian}").unwrap();
        assert!(!c.matches(&ctx()));
    }

    #[test]
    fn list_is_or_over_maps() {
        let c = parse("[{hostname: other}, {distrib: arch}]").unwrap();
        assert!(c.matches(&ctx()));
        let c = parse("[{hostname: other}, {distrib: debian}]").unwrap();
        assert!(!c.matches(&ctx()));
    }

    #[test]
    fn list_value_is_any_of() {
        let c = parse("{distrib: [debian, arch]}").unwrap();
        assert!(c.matches(&ctx()));
    }

    #[test]
    fn unknown_var_is_an_error() {
        let err = parse("{hostnam: x}").unwrap_err();
        assert!(err.contains("unknown context var 'hostnam'"), "{err}");
        assert!(err.contains("hostname"), "{err}");
    }

    #[test]
    fn bad_shapes_are_errors() {
        for bad in [
            "hostname",
            "42",
            "[[hostname]]",
            "{distrib: {a: b}}",
            "{distrib: [1]}",
        ] {
            assert!(parse(bad).is_err(), "{bad}");
        }
    }
}
