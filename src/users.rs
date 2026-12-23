//! Account lookup — `/etc/passwd` parsing and `/proc` uid reading, no
//! libc dependency. NSS-only accounts (LDAP…) don't resolve in this
//! version.

use std::collections::BTreeSet;
use std::fs;
use std::path::PathBuf;

/// A local account — its ids and home directory.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Account {
    pub name: String,
    pub uid: u32,
    pub gid: u32,
    pub home: PathBuf,
}

/// Look up an account by name in `/etc/passwd`.
pub fn account(name: &str) -> Result<Account, String> {
    parse_passwd(&read_passwd()?)
        .into_iter()
        .find(|a| a.name == name)
        .ok_or_else(|| format!("unknown user '{name}'"))
}

/// The account with `uid`, when it exists in `/etc/passwd`.
pub fn by_uid(uid: u32) -> Option<Account> {
    parse_passwd(&read_passwd().ok()?)
        .into_iter()
        .find(|a| a.uid == uid)
}

/// Look up a group's gid by name in `/etc/group`.
pub fn group(name: &str) -> Result<u32, String> {
    let text =
        fs::read_to_string("/etc/group").map_err(|e| format!("cannot read /etc/group: {e}"))?;
    // name:passwd:gid:members
    for line in text.lines() {
        let mut f = line.split(':');
        let (Some(n), _, Some(gid), _) = (f.next(), f.next(), f.next(), f.next()) else {
            continue;
        };
        if n == name {
            return gid
                .parse()
                .map_err(|_| format!("malformed gid for group '{name}'"));
        }
    }
    Err(format!("unknown group '{name}'"))
}

/// The name of the group with `gid`, when it exists in `/etc/group`.
pub fn group_name(gid: u32) -> Option<String> {
    fs::read_to_string("/etc/group")
        .ok()?
        .lines()
        .find_map(|line| {
            let mut f = line.split(':');
            let (name, _, g) = (f.next()?, f.next()?, f.next()?);
            (g.parse() == Ok(gid)).then(|| name.to_string())
        })
}

/// The effective uid, read from `/proc/self/status` — field 3 of the
/// `Uid:` line (real, effective, saved, fs).
pub fn euid() -> Option<u32> {
    status_id("Uid:")
}

/// The effective gid, read from `/proc/self/status` — field 3 of the
/// `Gid:` line.
pub fn egid() -> Option<u32> {
    status_id("Gid:")
}

/// The gids this process may chgrp into without privileges — the
/// effective gid plus the supplementary `Groups:` list.
pub fn groups() -> BTreeSet<u32> {
    let Ok(text) = fs::read_to_string("/proc/self/status") else {
        return BTreeSet::new();
    };
    let mut gids = BTreeSet::new();
    for line in text.lines() {
        if let Some(rest) = line.strip_prefix("Gid:") {
            if let Some(gid) = rest.split_whitespace().nth(2).and_then(|s| s.parse().ok()) {
                gids.insert(gid);
            }
        } else if let Some(rest) = line.strip_prefix("Groups:") {
            gids.extend(
                rest.split_whitespace()
                    .filter_map(|s| s.parse::<u32>().ok()),
            );
        }
    }
    gids
}

fn status_id(key: &str) -> Option<u32> {
    fs::read_to_string("/proc/self/status")
        .ok()?
        .lines()
        .find(|l| l.starts_with(key))
        .and_then(|l| l.split_whitespace().nth(2)?.parse().ok())
}

fn read_passwd() -> Result<String, String> {
    fs::read_to_string("/etc/passwd").map_err(|e| format!("cannot read /etc/passwd: {e}"))
}

/// `name:passwd:uid:gid:gecos:home:shell` per line — malformed lines are
/// skipped.
fn parse_passwd(text: &str) -> Vec<Account> {
    text.lines()
        .filter_map(|line| {
            let mut f = line.split(':');
            let (Some(name), _, Some(uid), Some(gid), _, Some(home), _) = (
                f.next(),
                f.next(),
                f.next(),
                f.next(),
                f.next(),
                f.next(),
                f.next(),
            ) else {
                return None;
            };
            Some(Account {
                name: name.to_string(),
                uid: uid.parse().ok()?,
                gid: gid.parse().ok()?,
                home: PathBuf::from(home),
            })
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn root_is_always_there() {
        let root = account("root").unwrap();
        assert_eq!(root.uid, 0);
        assert_eq!(root.gid, 0);
        assert!(root.home.is_absolute());
    }

    #[test]
    fn unknown_user_is_a_clean_error() {
        let err = account("keepakonf-definitely-no-such-user").unwrap_err();
        assert!(err.contains("unknown user"), "{err}");
    }

    #[test]
    fn by_uid_finds_the_effective_user() {
        let me = by_uid(euid().unwrap()).unwrap();
        assert_eq!(me.uid, euid().unwrap());
        assert!(me.home.is_absolute());
    }

    #[test]
    fn group_lookup_round_trips() {
        assert_eq!(group("root"), Ok(0));
        assert_eq!(group_name(0).as_deref(), Some("root"));
        assert!(
            group("keepakonf-definitely-no-such-group")
                .unwrap_err()
                .contains("unknown group")
        );
    }

    #[test]
    fn groups_include_the_egid() {
        assert!(groups().contains(&egid().unwrap()));
    }

    #[test]
    fn malformed_lines_are_skipped() {
        let text = "bad line\nroot:x:0:0:root:/root:/bin/sh\nno:ids\n";
        let accounts = parse_passwd(text);
        assert_eq!(accounts.len(), 1);
        assert_eq!(accounts[0].name, "root");
    }
}
