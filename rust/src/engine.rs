use std::path::Path;

use crate::config::Group;
use crate::context::Context;
use crate::directive::{Drift, Verdict};

/// Report verbosity: `-q` prints errors only, `-v` adds conforming
/// directives and unified diffs.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Verbosity {
    Quiet,
    Normal,
    Verbose,
}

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

/// The system ops this run's live directives declare — the elevation
/// preflight's input. `when`-skipped directives never force elevation.
pub fn system_ops(groups: &[&Group], home: &Path, ctx: &Context) -> Vec<crate::elevate::SysOp> {
    groups
        .iter()
        .filter(|g| g.when.as_ref().is_none_or(|c| c.matches(ctx)))
        .flat_map(|g| {
            g.directives
                .iter()
                .filter(|d| d.when.as_ref().is_none_or(|c| c.matches(ctx)))
        })
        .flat_map(|d| d.system_ops(home))
        .collect()
}

/// Check every directive in every group — errors never abort the survey.
/// `when`-conditioned directives are skipped without being checked: the
/// group's `when` and each directive's `when` conjoin. System-scope
/// directives execute through `sys`.
pub fn check(
    groups: &[&Group],
    home: &Path,
    ctx: &Context,
    sys: &mut crate::elevate::System,
) -> Vec<GroupOutcome> {
    groups
        .iter()
        .map(|g| {
            let group_on = g.when.as_ref().is_none_or(|c| c.matches(ctx));
            GroupOutcome {
                name: g.name.clone(),
                outcomes: g
                    .directives
                    .iter()
                    .map(|d| DirectiveOutcome {
                        label: d.describe(home),
                        verdict: if !group_on || d.when.as_ref().is_some_and(|c| !c.matches(ctx)) {
                            Verdict::Skipped
                        } else {
                            d.check(home, sys)
                        },
                        mutated: false,
                    })
                    .collect(),
                stopped: None,
            }
        })
        .collect()
}

/// True when every directive in every group conforms — `when`-skipped
/// directives count as conforming.
pub fn all_conform(outcomes: &[GroupOutcome]) -> bool {
    outcomes.iter().all(|g| {
        g.outcomes
            .iter()
            .all(|o| matches!(o.verdict, Verdict::Conforms | Verdict::Skipped))
    })
}

fn show(verdict: &Verdict, verbosity: Verbosity) -> bool {
    match verbosity {
        Verbosity::Quiet => matches!(verdict, Verdict::Failed(_)),
        Verbosity::Normal => !matches!(verdict, Verdict::Conforms | Verdict::Skipped),
        Verbosity::Verbose => true,
    }
}

fn outcome_line(outcome: &DirectiveOutcome) -> String {
    match &outcome.verdict {
        Verdict::Conforms => format!("{}: conforms", outcome.label),
        Verdict::Drifted(d) => format!("{}: {}", outcome.label, d.summary),
        Verdict::Failed(msg) => format!("{}: error: {msg}", outcome.label),
        Verdict::Skipped => format!("{}: skipped", outcome.label),
    }
}

fn print_detail(outcome: &DirectiveOutcome) {
    if let Verdict::Drifted(drift) = &outcome.verdict
        && let Some(expected) = &drift.expected
    {
        for line in unified_diff(outcome_live(drift), expected) {
            println!("    {line}");
        }
    }
}

fn outcome_live(drift: &Drift) -> &str {
    drift.live.as_deref().unwrap_or("")
}

/// Print the drift report: non-conforming directives grouped by group in run
/// order; conforming directives — and conforming groups — are hidden at
/// normal verbosity.
pub fn print_report(outcomes: &[GroupOutcome], verbosity: Verbosity) {
    for g in outcomes {
        let mut header = Some(g.name.as_str());
        for outcome in &g.outcomes {
            if !show(&outcome.verdict, verbosity) {
                continue;
            }
            if let Some(name) = header.take() {
                println!("{name}:");
            }
            println!("  {}", outcome_line(outcome));
            if verbosity == Verbosity::Verbose {
                print_detail(outcome);
            }
        }
    }
}

/// Apply drifted directives, in run order. A group is applied whole or not
/// at all: a directive that couldn't be checked blocks the group — it is
/// never touched — and an apply failure aborts the rest of the group.
/// Sibling groups still apply. Mutated directives are re-checked; success
/// means everything converged on re-check.
pub fn apply(
    groups: &[&Group],
    home: &Path,
    outcomes: &mut [GroupOutcome],
    sys: &mut crate::elevate::System,
) {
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
            match g.directives[i].apply(home, sys) {
                Ok(()) => outcome.mutated = true,
                Err(e) => {
                    outcome.verdict = Verdict::Failed(e.clone());
                    out.stopped = Some(Halt::Aborted(e));
                }
            }
        }
        for (i, outcome) in out.outcomes.iter_mut().enumerate() {
            if outcome.mutated {
                outcome.verdict = g.directives[i].check(home, sys);
            }
        }
    }
}

/// After apply: per-group verdict — `converged`, `blocked: <err>`,
/// `aborted: <err>`, or the remaining drift and errors listed under the
/// group name.
pub fn print_verdicts(outcomes: &[GroupOutcome], verbosity: Verbosity) {
    for g in outcomes {
        match verbosity {
            Verbosity::Quiet => {
                let failures: Vec<&DirectiveOutcome> = g
                    .outcomes
                    .iter()
                    .filter(|o| matches!(o.verdict, Verdict::Failed(_)))
                    .collect();
                if g.stopped.is_none() && failures.is_empty() {
                    continue;
                }
                match &g.stopped {
                    Some(Halt::Blocked(err)) => println!("{}: blocked: {err}", g.name),
                    Some(Halt::Aborted(err)) => println!("{}: aborted: {err}", g.name),
                    None => println!("{}:", g.name),
                }
                for outcome in failures {
                    println!("  {}", outcome_line(outcome));
                }
            }
            Verbosity::Normal | Verbosity::Verbose => {
                let touched = g.stopped.is_some()
                    || g.outcomes
                        .iter()
                        .any(|o| o.mutated || show(&o.verdict, verbosity));
                if !touched {
                    continue;
                }
                match &g.stopped {
                    Some(Halt::Blocked(err)) => println!("{}: blocked: {err}", g.name),
                    Some(Halt::Aborted(err)) => println!("{}: aborted: {err}", g.name),
                    None if g
                        .outcomes
                        .iter()
                        .all(|o| matches!(o.verdict, Verdict::Conforms | Verdict::Skipped)) =>
                    {
                        println!("{}: converged", g.name)
                    }
                    None => println!("{}:", g.name),
                }
                for outcome in &g.outcomes {
                    if !show(&outcome.verdict, verbosity) {
                        continue;
                    }
                    println!("  {}", outcome_line(outcome));
                    if verbosity == Verbosity::Verbose {
                        print_detail(outcome);
                    }
                }
            }
        }
    }
}

/// Minimal unified diff (3 lines of context) from `live` to `expected`.
/// Emitted under `-v` for drift that carries content detail.
fn unified_diff(live: &str, expected: &str) -> Vec<String> {
    let a = split_lines(live);
    let b = split_lines(expected);
    let (n, m) = (a.len(), b.len());

    let mut dp = vec![vec![0usize; m + 1]; n + 1];
    for i in (0..n).rev() {
        for j in (0..m).rev() {
            dp[i][j] = if a[i] == b[j] {
                dp[i + 1][j + 1] + 1
            } else {
                dp[i + 1][j].max(dp[i][j + 1])
            };
        }
    }

    #[derive(Clone, Copy, PartialEq)]
    enum Op {
        Eq,
        Del,
        Ins,
    }
    let mut ops = Vec::with_capacity(n + m);
    let (mut i, mut j) = (0, 0);
    while i < n && j < m {
        if a[i] == b[j] {
            ops.push(Op::Eq);
            i += 1;
            j += 1;
        } else if dp[i + 1][j] >= dp[i][j + 1] {
            ops.push(Op::Del);
            i += 1;
        } else {
            ops.push(Op::Ins);
            j += 1;
        }
    }
    while i < n {
        ops.push(Op::Del);
        i += 1;
    }
    while j < m {
        ops.push(Op::Ins);
        j += 1;
    }

    const CTX: usize = 3;
    let mut hunks: Vec<(usize, usize)> = Vec::new();
    for (idx, op) in ops.iter().enumerate() {
        if *op == Op::Eq {
            continue;
        }
        match hunks.last_mut() {
            Some(h) if idx <= h.1 + CTX => h.1 = (idx + 1 + CTX).min(ops.len()),
            _ => hunks.push((idx.saturating_sub(CTX), (idx + 1 + CTX).min(ops.len()))),
        }
    }
    if hunks.is_empty() {
        return Vec::new();
    }

    let mut lines = vec!["--- live".to_string(), "+++ expected".to_string()];
    for &(s, e) in &hunks {
        let mut consumed_a = 0;
        let mut consumed_b = 0;
        for op in &ops[..s] {
            match op {
                Op::Eq => {
                    consumed_a += 1;
                    consumed_b += 1;
                }
                Op::Del => consumed_a += 1,
                Op::Ins => consumed_b += 1,
            }
        }
        let (mut count_a, mut count_b) = (0, 0);
        for op in &ops[s..e] {
            match op {
                Op::Eq => {
                    count_a += 1;
                    count_b += 1;
                }
                Op::Del => count_a += 1,
                Op::Ins => count_b += 1,
            }
        }
        let start_a = if count_a > 0 {
            consumed_a + 1
        } else {
            consumed_a
        };
        let start_b = if count_b > 0 {
            consumed_b + 1
        } else {
            consumed_b
        };
        lines.push(format!("@@ -{start_a},{count_a} +{start_b},{count_b} @@"));

        let (mut ai, mut bi) = (consumed_a, consumed_b);
        for op in &ops[s..e] {
            match op {
                Op::Eq => {
                    lines.push(format!(" {}", a[ai].0));
                    if !a[ai].1 {
                        lines.push("\\ No newline at end of file".to_string());
                    }
                    ai += 1;
                    bi += 1;
                }
                Op::Del => {
                    lines.push(format!("-{}", a[ai].0));
                    if !a[ai].1 {
                        lines.push("\\ No newline at end of file".to_string());
                    }
                    ai += 1;
                }
                Op::Ins => {
                    lines.push(format!("+{}", b[bi].0));
                    if !b[bi].1 {
                        lines.push("\\ No newline at end of file".to_string());
                    }
                    bi += 1;
                }
            }
        }
    }
    lines
}

/// Split into `(text, has_trailing_newline)` tokens so newline-only changes
/// diff as changed lines.
fn split_lines(s: &str) -> Vec<(&str, bool)> {
    s.split_inclusive('\n')
        .map(|chunk| match chunk.strip_suffix('\n') {
            Some(text) => (text, true),
            None => (chunk, false),
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn unified_diff_single_change() {
        let diff = unified_diff("alpha\nbeta\ngamma\n", "alpha\ndelta\ngamma\n");
        let text = diff.join("\n");
        assert!(text.contains("--- live"));
        assert!(text.contains("+++ expected"));
        assert!(text.contains("@@ -1,3 +1,3 @@"));
        assert!(text.contains("-beta"));
        assert!(text.contains("+delta"));
        assert!(text.contains(" alpha"));
    }

    #[test]
    fn unified_diff_insert_and_delete() {
        let diff = unified_diff("a\nb\nc\n", "a\nx\ny\nc\n").join("\n");
        assert!(diff.contains("@@ -1,3 +1,4 @@"), "{diff}");
        assert!(diff.contains("-b"), "{diff}");
        assert!(diff.contains("+x"), "{diff}");
        assert!(diff.contains("+y"), "{diff}");
    }

    #[test]
    fn unified_diff_missing_file_is_all_additions() {
        let diff = unified_diff("", "a\nb\n").join("\n");
        assert!(diff.contains("@@ -0,0 +1,2 @@"), "{diff}");
        assert!(diff.contains("+a\n+b"), "{diff}");
    }

    #[test]
    fn unified_diff_trailing_newline_change() {
        let diff = unified_diff("a\nb", "a\nb\n").join("\n");
        assert!(diff.contains("-b"), "{diff}");
        assert!(diff.contains("\\ No newline at end of file"), "{diff}");
        assert!(diff.contains("+b"), "{diff}");
    }

    #[test]
    fn unified_diff_distant_changes_make_separate_hunks() {
        let live = (0..20).map(|i| format!("l{i}\n")).collect::<String>();
        let mut expected = live.clone();
        expected = expected.replacen("l0", "E0", 1);
        expected = expected.replacen("l19", "E19", 1);
        let diff = unified_diff(&live, &expected).join("\n");
        assert_eq!(diff.matches("@@").count(), 4, "{diff}"); // two hunk headers
    }
}
