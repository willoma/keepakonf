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
    /// The group's default arguments — its top-level keys other than the
    /// reserved `description`/`depends`/`directives`/`when`.
    pub defaults: Scope,
    /// Envelope condition — the whole group is skipped when it doesn't
    /// match; conjoins with each directive's own `when`.
    pub when: Option<crate::when::Cond>,
    /// The group's directives, in declared order.
    pub directives: Vec<Directive>,
}

/// One default-argument scope — a labeled map plus the names pulled from
/// it. Consumption is recorded so unconsumed defaults can be warned about.
pub struct Scope {
    /// Where these defaults were declared — for warnings.
    site: String,
    values: BTreeMap<String, Value>,
    /// Argument names consumed by at least one directive.
    consumed: BTreeSet<String>,
}

impl Scope {
    pub(crate) fn new(site: impl Into<String>) -> Self {
        Self {
            site: site.into(),
            values: BTreeMap::new(),
            consumed: BTreeSet::new(),
        }
    }

    /// Insert a default — used by scope construction and tests.
    pub(crate) fn set(&mut self, name: impl Into<String>, value: Value) {
        self.values.insert(name.into(), value);
    }

    /// Keys never pulled by any directive — the lax-cascade warnings.
    fn unconsumed(&self) -> impl Iterator<Item = &String> {
        self.values.keys().filter(|k| !self.consumed.contains(*k))
    }
}

/// The default-argument scopes around a directive — the group's top-level
/// keys, then `defaults:` from `keepakonf.yaml`. The directive's own keys
/// are the innermost scope and always win.
pub struct Env<'a> {
    pub(crate) group: &'a mut Scope,
    pub(crate) global: &'a mut Scope,
}

impl Env<'_> {
    /// Resolve an argument through the cascade: the directive's own key
    /// first, then group defaults, then global defaults. A hit in a scope
    /// is recorded as consumed.
    pub fn arg(&mut self, map: &serde_yaml_ng::Mapping, name: &str) -> Option<Value> {
        if let Some(v) = map.get(name) {
            return Some(v.clone());
        }
        for scope in [&mut self.group, &mut self.global] {
            if let Some(v) = scope.values.get(name) {
                scope.consumed.insert(name.to_string());
                return Some(v.clone());
            }
        }
        None
    }
}

/// Names that cannot be set as defaults — envelope and group-reserved keys.
const RESERVED_SCOPE_KEYS: &[&str] = &[
    "type",
    "when",
    "depends",
    "description",
    "directives",
    "defaults",
];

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
    let mut global = load_tool_config(dir)?;
    let groups = scan(dir, &mut global)?;
    let order = order(&groups)?;
    let mut by_name: BTreeMap<String, Group> =
        groups.into_iter().map(|g| (g.name.clone(), g)).collect();
    for g in by_name.values() {
        for key in g.defaults.unconsumed() {
            warn(format!(
                "{}: default '{key}' was never consumed",
                g.defaults.site
            ));
        }
    }
    for key in global.unconsumed() {
        warn(format!(
            "{}: default '{key}' was never consumed",
            global.site
        ));
    }
    Ok(Config {
        dir: dir.to_path_buf(),
        groups: order.iter().map(|n| by_name.remove(n).unwrap()).collect(),
    })
}

/// Parse `keepakonf.yaml` into the global default-argument scope.
/// `remote:`/`version:` are recognized; `defaults:` is the outermost scope
/// of the cascade; unknown keys warn and are ignored for forward
/// compatibility.
fn load_tool_config(dir: &Path) -> Result<Scope, Error> {
    let path = dir.join("keepakonf.yaml");
    let mut scope = Scope::new(path.display().to_string());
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
        Value::Null => return Ok(scope),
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
                let Value::Mapping(values) = value else {
                    return Err(Error::at(&path, "'defaults:' must be a map"));
                };
                for (name, v) in values {
                    let name = name
                        .as_str()
                        .ok_or_else(|| Error::at(&path, "non-string key in 'defaults:'"))?;
                    check_scope_name(&path, name)?;
                    scope.set(name, v.clone());
                }
            }
            other => warn(format!("ignoring unknown key '{other}' in keepakonf.yaml")),
        }
    }
    Ok(scope)
}

/// A default-argument name must not shadow an envelope or group key.
fn check_scope_name(path: &Path, name: &str) -> Result<(), Error> {
    if RESERVED_SCOPE_KEYS.contains(&name) {
        return Err(Error::at(
            path,
            format!("'{name}' cannot be set as a default — it is a reserved name"),
        ));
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
fn scan(dir: &Path, global: &mut Scope) -> Result<Vec<Group>, Error> {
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
        groups.push(parse_group(&path, stem, global)?);
    }
    Ok(groups)
}

/// A group file is either a bare YAML list of directives or a map with
/// the reserved keys `description`, `depends`, `directives:` — every other
/// top-level key is a group-level default argument.
fn parse_group(path: &Path, name: &str, global: &mut Scope) -> Result<Group, Error> {
    let text = fs::read_to_string(path).map_err(|e| Error::at(path, e))?;
    let doc: Value = serde_yaml_ng::from_str(&text)
        .map_err(|e| Error::at(path, format!("invalid YAML: {e}")))?;

    let mut group = Group {
        name: name.to_string(),
        description: None,
        depends: Vec::new(),
        defaults: Scope::new(format!("{} (group '{name}')", path.display())),
        when: None,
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
                        group.when = Some(
                            crate::when::Cond::parse(value).map_err(|msg| Error::at(path, msg))?,
                        );
                    }
                    other => {
                        check_scope_name(path, other)?;
                        group.defaults.set(other, value.clone());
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
        let mut env = Env {
            group: &mut group.defaults,
            global,
        };
        group
            .directives
            .push(directive::parse(path, name, i, raw, &mut env)?);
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
