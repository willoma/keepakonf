use std::collections::{BTreeMap, BTreeSet};
use std::env;
use std::fmt;
use std::fs;
use std::path::{Path, PathBuf};

use serde_yaml_ng::Value;

use crate::directive::{self, Directive};

/// The resolved configuration: tool settings plus groups in dependency order.
pub struct Config {
    /// The config directory everything was loaded from.
    pub dir: PathBuf,
    /// Groups in run order (`depends` topological, alphabetical tiebreak).
    pub groups: Vec<Group>,
}

/// One top-level `*.yaml` file in the config directory.
pub struct Group {
    /// File stem — the group's name.
    pub name: String,
    pub description: Option<String>,
    /// Group names this group depends on (ordering + requirement).
    pub depends: Vec<String>,
    /// The group's directives, in declared order.
    pub directives: Vec<Directive>,
}

#[derive(Debug)]
pub struct Error {
    msg: String,
}

impl Error {
    fn new(msg: impl Into<String>) -> Self {
        Self { msg: msg.into() }
    }

    pub(crate) fn at(path: &Path, msg: impl fmt::Display) -> Self {
        Self::new(format!("{}: {msg}", path.display()))
    }
}

impl fmt::Display for Error {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.msg)
    }
}

impl std::error::Error for Error {}

fn warn(msg: impl fmt::Display) {
    eprintln!("keepakonf: warning: {msg}");
}

/// `$XDG_CONFIG_HOME/keepakonf` of the effective user, `~/.config/keepakonf`
/// as fallback (relative `XDG_CONFIG_HOME` values are ignored per the spec).
pub fn config_dir() -> Result<PathBuf, Error> {
    if let Some(dir) = env::var_os("XDG_CONFIG_HOME").map(PathBuf::from)
        && dir.is_absolute()
    {
        return Ok(dir.join("keepakonf"));
    }
    if let Some(home) = env::var_os("HOME").map(PathBuf::from)
        && home.is_absolute()
    {
        return Ok(home.join(".config").join("keepakonf"));
    }
    Err(Error::new(
        "cannot locate the config directory: neither XDG_CONFIG_HOME nor HOME is set",
    ))
}

/// The home directory of the target user — the effective user in this
/// version (ADR-0003); `user:` targeting lands later.
pub fn target_home() -> Result<PathBuf, Error> {
    match env::var_os("HOME").map(PathBuf::from) {
        Some(home) if home.is_absolute() => Ok(home),
        _ => Err(Error::new(
            "cannot locate the target user's home: HOME is not set",
        )),
    }
}

/// Resolve `-g` patterns into the groups to run: matched groups plus their
/// transitive `depends`, in dependency order. Empty patterns select all
/// groups. Patterns are case-insensitive globs (`*`, `?`, `[...]`); a
/// pattern matching nothing is an operational error.
pub fn select<'a>(cfg: &'a Config, patterns: &[String]) -> Result<Vec<&'a Group>, Error> {
    const OPTS: glob::MatchOptions = glob::MatchOptions {
        case_sensitive: false,
        require_literal_separator: false,
        require_literal_leading_dot: false,
    };

    let mut wanted: BTreeSet<&str> = BTreeSet::new();
    for raw in patterns {
        let pat = glob::Pattern::new(raw)
            .map_err(|e| Error::new(format!("invalid group pattern '{raw}': {e}")))?;
        let matched: Vec<&str> = cfg
            .groups
            .iter()
            .filter(|g| pat.matches_with(&g.name, OPTS))
            .map(|g| g.name.as_str())
            .collect();
        if matched.is_empty() {
            let names: Vec<&str> = cfg.groups.iter().map(|g| g.name.as_str()).collect();
            return Err(Error::new(format!(
                "no group matches '{raw}' — available groups: {}",
                names.join(", ")
            )));
        }
        wanted.extend(matched);
    }

    // Pull `depends` chains transitively.
    let by_name: BTreeMap<&str, &Group> = cfg.groups.iter().map(|g| (g.name.as_str(), g)).collect();
    let mut queue: Vec<&str> = wanted.iter().copied().collect();
    while let Some(name) = queue.pop() {
        for dep in &by_name[name].depends {
            if wanted.insert(dep) {
                queue.push(dep);
            }
        }
    }

    Ok(cfg
        .groups
        .iter()
        .filter(|g| patterns.is_empty() || wanted.contains(g.name.as_str()))
        .collect())
}

/// Load the config directory from its standard location.
pub fn load() -> Result<Config, Error> {
    load_from(&config_dir()?)
}

/// Load a config directory: required `keepakonf.yaml`, then one group per
/// top-level `*.yaml`, ordered by `depends`.
pub fn load_from(dir: &Path) -> Result<Config, Error> {
    if !dir.is_dir() {
        return Err(Error::new(format!(
            "config directory not found: {}\n\
             expected a directory holding keepakonf.yaml plus one *.yaml file per group",
            dir.display()
        )));
    }
    load_tool_config(dir)?;
    let groups = scan(dir)?;
    let order = order(&groups)?;
    let mut by_name: BTreeMap<String, Group> =
        groups.into_iter().map(|g| (g.name.clone(), g)).collect();
    Ok(Config {
        dir: dir.to_path_buf(),
        groups: order.iter().map(|n| by_name.remove(n).unwrap()).collect(),
    })
}

/// Parse `keepakonf.yaml`. `remote:`/`version:` are recognized; `defaults:`
/// fails loudly until the variable system lands; unknown keys warn and are
/// ignored for forward compatibility.
fn load_tool_config(dir: &Path) -> Result<(), Error> {
    let path = dir.join("keepakonf.yaml");
    if !path.is_file() {
        return Err(Error::at(
            &path,
            "missing required tool settings file keepakonf.yaml",
        ));
    }
    let text = fs::read_to_string(&path).map_err(|e| Error::at(&path, e))?;
    let doc: Value = serde_yaml_ng::from_str(&text)
        .map_err(|e| Error::at(&path, format!("invalid YAML: {e}")))?;
    let map = match doc {
        Value::Null => return Ok(()),
        Value::Mapping(m) => m,
        _ => {
            return Err(Error::at(&path, "expected a YAML map of tool settings"));
        }
    };
    for (key, value) in &map {
        let Some(key) = key.as_str() else {
            return Err(Error::at(&path, "non-string key in keepakonf.yaml"));
        };
        match key {
            "remote" => {
                if !value.is_string() && !value.is_null() {
                    warn(format!(
                        "{}: 'remote' should be a string — ignored",
                        path.display()
                    ));
                }
            }
            "version" => {
                if let Some(v) = value.as_str()
                    && version_newer(v)
                {
                    warn(format!(
                        "keepakonf.yaml was written by keepakonf {v}; you are running {}",
                        env!("CARGO_PKG_VERSION")
                    ));
                }
            }
            "defaults" => {
                return Err(Error::at(
                    &path,
                    "'defaults:' (config-wide argument defaults) is not implemented \
                     in this version",
                ));
            }
            other => warn(format!("ignoring unknown key '{other}' in keepakonf.yaml")),
        }
    }
    Ok(())
}

/// True when the config's `version:` stamps a keepakonf newer than this binary.
fn version_newer(config: &str) -> bool {
    fn parse(v: &str) -> Option<(u64, u64, u64)> {
        let mut parts = v.trim().split('.');
        Some((
            parts.next()?.parse().ok()?,
            parts.next()?.parse().ok()?,
            parts.next()?.parse().ok()?,
        ))
    }
    match (parse(config), parse(env!("CARGO_PKG_VERSION"))) {
        (Some(cfg), Some(bin)) => cfg > bin,
        _ => false,
    }
}

/// Collect top-level `*.yaml` files as groups. `.yml` and non-YAML files are
/// errors; subdirectories are payload space and ignored.
fn scan(dir: &Path) -> Result<Vec<Group>, Error> {
    let mut entries: Vec<_> = fs::read_dir(dir)
        .map_err(|e| Error::at(dir, e))?
        .collect::<Result<_, _>>()
        .map_err(|e| Error::at(dir, e))?;
    entries.sort_by_key(|e| e.file_name());

    let mut groups = Vec::new();
    for entry in entries {
        let path = entry.path();
        if path.is_dir() {
            continue;
        }
        let name = entry.file_name().to_string_lossy().into_owned();
        if name == "keepakonf.yaml" {
            continue;
        }
        if name.ends_with(".yml") {
            return Err(Error::at(
                &path,
                format!("group files use the .yaml extension — rename '{name}' to use it"),
            ));
        }
        if !name.ends_with(".yaml") {
            return Err(Error::at(
                &path,
                "only group files (*.yaml) may live at the top level — \
                 move everything else into a subdirectory",
            ));
        }
        let stem = name.trim_end_matches(".yaml");
        groups.push(parse_group(&path, stem)?);
    }
    Ok(groups)
}

/// A group file is either a bare YAML list of directives or a map with
/// the reserved keys `description`, `depends`, `directives:`.
fn parse_group(path: &Path, name: &str) -> Result<Group, Error> {
    let text = fs::read_to_string(path).map_err(|e| Error::at(path, e))?;
    let doc: Value = serde_yaml_ng::from_str(&text)
        .map_err(|e| Error::at(path, format!("invalid YAML: {e}")))?;

    let mut group = Group {
        name: name.to_string(),
        description: None,
        depends: Vec::new(),
        directives: Vec::new(),
    };
    let mut raw_directives = Vec::new();

    match doc {
        Value::Sequence(directives) => raw_directives = directives,
        Value::Mapping(map) => {
            for (key, value) in &map {
                let Some(key) = key.as_str() else {
                    return Err(Error::at(path, "non-string key in group file"));
                };
                match key {
                    "description" => {
                        group.description = Some(
                            value
                                .as_str()
                                .ok_or_else(|| Error::at(path, "'description' must be a string"))?
                                .to_string(),
                        );
                    }
                    "depends" => group.depends = parse_depends(path, value)?,
                    "directives" => {
                        raw_directives = match value {
                            Value::Sequence(directives) => directives.clone(),
                            _ => {
                                return Err(Error::at(path, "'directives' must be a list"));
                            }
                        };
                    }
                    "when" => {
                        return Err(Error::at(
                            path,
                            "'when' conditions are not implemented in this version",
                        ));
                    }
                    other => {
                        return Err(Error::at(
                            path,
                            format!(
                                "group-level argument defaults are not implemented \
                                 in this version (unexpected key '{other}')"
                            ),
                        ));
                    }
                }
            }
        }
        _ => {
            return Err(Error::at(
                path,
                "expected a list of directives or a map of group settings",
            ));
        }
    }

    for (i, raw) in raw_directives.iter().enumerate() {
        group.directives.push(directive::parse(path, name, i, raw)?);
    }
    Ok(group)
}

fn parse_depends(path: &Path, value: &Value) -> Result<Vec<String>, Error> {
    let one = |v: &Value| {
        v.as_str()
            .map(str::to_string)
            .ok_or_else(|| Error::at(path, "'depends' entries must be group names (strings)"))
    };
    match value {
        Value::Null => Ok(Vec::new()),
        Value::Sequence(list) => list.iter().map(one).collect(),
        other => Ok(vec![one(other)?]),
    }
}

/// Topological order over `depends` — ordering *and* requirement. Unknown
/// names and cycles are load errors.
fn order(groups: &[Group]) -> Result<Vec<String>, Error> {
    let names: BTreeSet<&str> = groups.iter().map(|g| g.name.as_str()).collect();
    // name -> groups that depend on it
    let mut dependents: BTreeMap<&str, Vec<&str>> = BTreeMap::new();
    let mut indegree: BTreeMap<&str, usize> = BTreeMap::new();
    for g in groups {
        let mut deps: BTreeSet<&str> = BTreeSet::new();
        for d in &g.depends {
            if !names.contains(d.as_str()) {
                return Err(Error::new(format!(
                    "group '{}': unknown dependency '{d}'",
                    g.name
                )));
            }
            deps.insert(d.as_str());
        }
        for d in deps {
            dependents.entry(d).or_default().push(&g.name);
            *indegree.entry(&g.name).or_default() += 1;
        }
    }

    let mut ready: BTreeSet<&str> = groups
        .iter()
        .map(|g| g.name.as_str())
        .filter(|n| indegree.get(n).copied().unwrap_or(0) == 0)
        .collect();
    let mut out = Vec::with_capacity(groups.len());
    while let Some(&name) = ready.iter().next() {
        ready.remove(name);
        out.push(name.to_string());
        for dep in dependents.get(name).into_iter().flatten() {
            let d = indegree.get_mut(dep).unwrap();
            *d -= 1;
            if *d == 0 {
                ready.insert(dep);
            }
        }
    }
    if out.len() != groups.len() {
        let mut remaining: Vec<&str> = names
            .iter()
            .copied()
            .filter(|n| !out.iter().any(|o| o == n))
            .collect();
        remaining.sort();
        return Err(Error::new(format!(
            "dependency cycle involving group(s): {}",
            remaining.join(", ")
        )));
    }
    Ok(out)
}
