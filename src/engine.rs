use std::path::Path;

use crate::config::Config;
use crate::directive::Verdict;

/// One directive's checked outcome — position-aligned with its group's
/// `directives`.
pub struct Item {
    /// One-line identity of the directive (the managed path for `file`).
    pub label: String,
    pub verdict: Verdict,
    /// Applied this run — a re-check is due.
    mutated: bool,
}

/// A group's outcomes, in the config's run order.
pub struct GroupOutcome {
    pub name: String,
    pub items: Vec<Item>,
    /// An apply failure aborted this group — remaining drift untouched.
    aborted: Option<String>,
}

/// Check every directive in every group — errors never abort the survey.
pub fn check(cfg: &Config, home: &Path) -> Vec<GroupOutcome> {
    cfg.groups
        .iter()
        .map(|g| GroupOutcome {
            name: g.name.clone(),
            items: g
                .directives
                .iter()
                .map(|d| Item {
                    label: d.describe(home),
                    verdict: d.check(home),
                    mutated: false,
                })
                .collect(),
            aborted: None,
        })
        .collect()
}

/// True when every directive in every group conforms.
pub fn all_conform(outcomes: &[GroupOutcome]) -> bool {
    outcomes.iter().all(|g| {
        g.items
            .iter()
            .all(|i| matches!(i.verdict, Verdict::Conforms))
    })
}

/// Print the drift report: non-conforming items grouped by group in run
/// order; conforming items — and conforming groups — are hidden.
pub fn print_report(outcomes: &[GroupOutcome]) {
    for g in outcomes {
        let mut header = Some(g.name.as_str());
        for item in &g.items {
            let line = match &item.verdict {
                Verdict::Conforms => continue,
                Verdict::Drifted(d) => format!("{}: {}", item.label, d.summary),
                Verdict::Failed(msg) => format!("{}: error: {msg}", item.label),
            };
            if let Some(name) = header.take() {
                println!("{name}:");
            }
            println!("  {line}");
        }
    }
}

/// Apply every drifted directive, in run order. A failure aborts its group
/// only — sibling groups still apply. Mutated directives are re-checked;
/// success means everything converged on re-check.
pub fn apply(cfg: &Config, home: &Path, outcomes: &mut [GroupOutcome]) {
    for (g, out) in cfg.groups.iter().zip(outcomes.iter_mut()) {
        for (i, item) in out.items.iter_mut().enumerate() {
            if out.aborted.is_some() || !matches!(item.verdict, Verdict::Drifted(_)) {
                continue;
            }
            match g.directives[i].apply(home) {
                Ok(()) => item.mutated = true,
                Err(e) => {
                    item.verdict = Verdict::Failed(e.clone());
                    out.aborted = Some(e);
                }
            }
        }
        for (i, item) in out.items.iter_mut().enumerate() {
            if item.mutated {
                item.verdict = g.directives[i].check(home);
            }
        }
    }
}

/// After apply: per-group verdict — `converged`, `aborted: <err>`, or the
/// remaining drift and errors listed under the group name.
pub fn print_verdicts(outcomes: &[GroupOutcome]) {
    for g in outcomes {
        let touched = g.aborted.is_some()
            || g.items
                .iter()
                .any(|i| i.mutated || !matches!(i.verdict, Verdict::Conforms));
        if !touched {
            continue;
        }
        match &g.aborted {
            Some(err) => println!("{}: aborted: {err}", g.name),
            None if g
                .items
                .iter()
                .all(|i| matches!(i.verdict, Verdict::Conforms)) =>
            {
                println!("{}: converged", g.name)
            }
            None => println!("{}:", g.name),
        }
        for item in &g.items {
            match &item.verdict {
                Verdict::Conforms => {}
                Verdict::Drifted(d) => println!("  {}: {}", item.label, d.summary),
                Verdict::Failed(msg) => println!("  {}: error: {msg}", item.label),
            }
        }
    }
}
