use std::fs;
use std::path::Path;

/// Injected context variables — testable by `when` conditions and shown by
/// `keepakonf context`. Gathered fresh at every run.
pub struct Context {
    pub hostname: String,
    /// The distribution name (os-release `ID`, e.g. `arch`, `debian`) —
    /// the exact-match var.
    pub distrib: String,
    /// The family (or families) this distro belongs to — os-release
    /// `ID_LIKE`, falling back to `ID` itself when absent. `family: x`
    /// means "this distro or anything based on x".
    pub family: String,
    pub codename: String,
    pub confdir: String,
}

impl Context {
    /// A context var by name — the set `when` conditions may test.
    pub fn get(&self, var: &str) -> Option<&str> {
        Some(match var {
            "hostname" => &self.hostname,
            "distrib" => &self.distrib,
            "family" => &self.family,
            "codename" => &self.codename,
            "confdir" => &self.confdir,
            _ => return None,
        })
    }
}

const UNKNOWN: &str = "unknown";

/// Gather the context vars for this machine. Values that can't be determined
/// degrade to `unknown` rather than failing.
pub fn gather() -> Context {
    let distrib = os_release("ID");
    Context {
        hostname: hostname(),
        family: family(&distrib),
        distrib,
        codename: os_release("VERSION_CODENAME"),
        confdir: confdir(),
    }
}

/// `ID_LIKE`, or `ID` itself when the distro heads its own family.
fn family(distrib: &str) -> String {
    let like = os_release("ID_LIKE");
    if like != UNKNOWN {
        like
    } else {
        distrib.to_string()
    }
}

fn hostname() -> String {
    fs::read_to_string("/proc/sys/kernel/hostname")
        .map(|h| h.trim().to_string())
        .unwrap_or_else(|_| UNKNOWN.to_string())
}

fn confdir() -> String {
    crate::config::config_dir()
        .map(|p| p.display().to_string())
        .unwrap_or_else(|_| UNKNOWN.to_string())
}

/// Read a key from `/etc/os-release` (falling back to `/usr/lib/os-release`).
fn os_release(key: &str) -> String {
    for path in ["/etc/os-release", "/usr/lib/os-release"] {
        if let Some(value) = os_release_key(Path::new(path), key) {
            return value;
        }
    }
    UNKNOWN.to_string()
}

fn os_release_key(path: &Path, key: &str) -> Option<String> {
    let text = fs::read_to_string(path).ok()?;
    for line in text.lines() {
        let Some((k, v)) = line.split_once('=') else {
            continue;
        };
        if k == key {
            return Some(v.trim_matches('"').to_string());
        }
    }
    None
}
