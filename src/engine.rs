use std::path::Path;

use crate::config::Group;
use crate::directive::Verdict;

/// One directive's checked outcome — position-aligned with its group's
/// `directives`.
pub struct DirectiveOutcome {
    /// One-line identity of the directive (the managed path for `file`).
    pub label: String,
    pub verdict: Verdict,
    /// Applied this run — a re-check is due.
    mutated: bool,
}

/// A group's outcomes, in the config's run order.
pub struct GroupOutcome {
    pub name: String,
    pub outcomes: Vec<DirectiveOutcome>,
    /// Apply didn't fully run this group.
    stopped: Option<Halt>,
}

/// Why apply didn't fully run a group — a group is applied whole or not at
/// all.
enum Halt {
    /// A directive couldn't be checked — the group was never touched.
    Blocked(String),
    /// An apply failure stopped the group mid-way — remaining drift
    /// untouched.
    Aborted(String),
}

/// Check every directive in every group — errors never abort the survey.
pub fn check(groups: &[&Group], home: &Path) -> Vec<GroupOutcome> {
    groups
        .iter()
        .map(|g| GroupOutcome {
            name: g.name.clone(),
            outcomes: g
                .directives
                .iter()
                .map(|d| DirectiveOutcome {
                    label: d.describe(home),
                    verdict: d.check(home),
                    mutated: false,
                })
                .collect(),
            stopped: None,
        })
        .collect()
}

/// True when every directive in every group conforms.
pub fn all_conform(outcomes: &[GroupOutcome]) -> bool {
    outcomes.iter().all(|g| {
        g.outcomes
            .iter()
            .all(|i| matches!(i.verdict, Verdict::Conforms))
    })
}

/// Print the drift report: non-conforming outcomes grouped by group in run
/// order; conforming outcomes — and conforming groups — are hidden.
pub fn print_report(outcomes: &[GroupOutcome]) {
    for g in outcomes {
        let mut header = Some(g.name.as_str());
        for outcome in &g.outcomes {
            let line = match &outcome.verdict {
                Verdict::Conforms => continue,
                Verdict::Drifted(d) => format!("{}: {}", outcome.label, d.summary),
                Verdict::Failed(msg) => format!("{}: error: {msg}", outcome.label),
            };
            if let Some(name) = header.take() {
                println!("{name}:");
            }
            println!("  {line}");
        }
    }
}

/// Apply drifted directives, in run order. A group is applied whole or not
/// at all: a directive that couldn't be checked blocks the group — it is
/// never touched — and an apply failure aborts the rest of the group.
/// Sibling groups still apply. Mutated directives are re-checked; success
/// means everything converged on re-check.
pub fn apply(groups: &[&Group], home: &Path, outcomes: &mut [GroupOutcome]) {
    for (g, out) in groups.iter().zip(outcomes.iter_mut()) {
        let blocked = out.outcomes.iter().find_map(|o| match &o.verdict {
            Verdict::Failed(msg) => Some(msg.clone()),
            _ => None,
        });
        if let Some(msg) = blocked
            && out
                .outcomes
                .iter()
                .any(|o| matches!(o.verdict, Verdict::Drifted(_)))
        {
            out.stopped = Some(Halt::Blocked(msg));
            continue;
        }
        for (i, outcome) in out.outcomes.iter_mut().enumerate() {
            if out.stopped.is_some() || !matches!(outcome.verdict, Verdict::Drifted(_)) {
                continue;
            }
            match g.directives[i].apply(home) {
                Ok(()) => outcome.mutated = true,
                Err(e) => {
                    outcome.verdict = Verdict::Failed(e.clone());
                    out.stopped = Some(Halt::Aborted(e));
                }
            }
        }
        for (i, outcome) in out.outcomes.iter_mut().enumerate() {
            if outcome.mutated {
                outcome.verdict = g.directives[i].check(home);
            }
        }
    }
}

/// After apply: per-group verdict — `converged`, `blocked: <err>`,
/// `aborted: <err>`, or the remaining drift and errors listed under the
/// group name.
pub fn print_verdicts(outcomes: &[GroupOutcome]) {
    for g in outcomes {
        let touched = g.stopped.is_some()
            || g.outcomes
                .iter()
                .any(|i| i.mutated || !matches!(i.verdict, Verdict::Conforms));
        if !touched {
            continue;
        }
        match &g.stopped {
            Some(Halt::Blocked(err)) => println!("{}: blocked: {err}", g.name),
            Some(Halt::Aborted(err)) => println!("{}: aborted: {err}", g.name),
            None if g
                .outcomes
                .iter()
                .all(|i| matches!(i.verdict, Verdict::Conforms)) =>
            {
                println!("{}: converged", g.name)
            }
            None => println!("{}:", g.name),
        }
        for outcome in &g.outcomes {
            match &outcome.verdict {
                Verdict::Conforms => {}
                Verdict::Drifted(d) => println!("  {}: {}", outcome.label, d.summary),
                Verdict::Failed(msg) => println!("  {}: error: {msg}", outcome.label),
            }
        }
    }
}
