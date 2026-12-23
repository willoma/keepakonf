use std::ffi::OsStr;
use std::io::IsTerminal;

use clap::{Parser, Subcommand};

/// Applies the expected configuration declared in the config directory and
/// reports drift. Bare `keepakonf` checks the system, reports drift grouped by
/// group, and offers to apply it on a TTY.
#[derive(Debug, Parser)]
#[command(name = "keepakonf", version, about)]
pub struct Args {
    /// Show conforming directives and content diffs
    #[arg(short, long, global = true, conflicts_with = "quiet")]
    pub verbose: bool,

    /// Print errors only
    #[arg(short, long, global = true)]
    pub quiet: bool,

    /// Apply drift without asking
    #[arg(short = 'a', long, conflicts_with = "no_apply")]
    pub apply: bool,

    /// Report drift without applying or asking
    #[arg(short = 'n', long)]
    pub no_apply: bool,

    /// Scope the run to this group (case-insensitive names and patterns); may be repeated
    #[arg(short = 'g', long, value_name = "GROUP")]
    pub group: Vec<String>,

    #[command(subcommand)]
    pub command: Option<Commands>,
}

#[derive(Debug, Subcommand)]
pub enum Commands {
    /// Initialize the config directory, optionally cloning it from a URL
    Init {
        /// Clone the config directory from this URL
        url: Option<String>,
    },

    /// Sync the config directory with its remote, optionally setting the URL
    Sync {
        /// Set the remote to this URL before syncing
        url: Option<String>,
    },

    /// Print the injected context vars and exit
    Context,

    /// Manage passwordless elevation grants — system scope without a
    /// per-run credential prompt. Bare `passwordless` reports the
    /// installed grant(s) and never elevates.
    ///
    /// A grant lets every keepakonf run by the granted user execute
    /// system-scope operations as root without authenticating — the
    /// system helper is a thin executor of streamed ops, so this is
    /// comparable to NOPASSWD: ALL for the binary. Opt-in only.
    Passwordless {
        /// `enable` installs the grant, `disable` revokes it; omitted: report status
        action: Option<crate::passwordless::Action>,
    },
}

/// Entry point for the CLI face. Returns the process exit code:
/// 0 = clean / converged, 1 = drift or directive failures, 2 = operational error.
pub fn run<I, T>(argv: I) -> i32
where
    I: IntoIterator<Item = T>,
    T: Into<std::ffi::OsString> + Clone,
{
    let argv: Vec<std::ffi::OsString> = argv.into_iter().map(Into::into).collect();
    // The system helper's re-exec flag — internal, never in help (ADR-0002).
    if argv
        .get(1)
        .is_some_and(|a| a == OsStr::new(crate::elevate::HELPER_ARG))
    {
        return crate::elevate::serve();
    }
    let args = Args::parse_from(argv);

    match args.command {
        Some(_) if args.apply || args.no_apply || !args.group.is_empty() => {
            eprintln!(
                "keepakonf: --apply, --no-apply and -g/--group modify the check/apply run; \
                 they cannot be combined with a subcommand"
            );
            2
        }
        Some(Commands::Init { .. }) => not_implemented("init"),
        Some(Commands::Sync { .. }) => not_implemented("sync"),
        Some(Commands::Context) => {
            let ctx = crate::context::gather();
            println!("hostname: {}", ctx.hostname);
            println!("distrib: {}", ctx.distrib);
            println!("family: {}", ctx.family);
            println!("codename: {}", ctx.codename);
            println!("confdir: {}", ctx.confdir);
            0
        }
        Some(Commands::Passwordless { action }) => crate::passwordless::run(action),
        Option::None => check_apply(&args),
    }
}

/// The bare run: load → check → report, then apply if asked or confirmed.
fn check_apply(args: &Args) -> i32 {
    let cfg = match crate::config::load() {
        Ok(cfg) => cfg,
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
    };
    let groups = match crate::config::select(&cfg, &args.group) {
        Ok(g) => g,
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
    };
    let home = match crate::config::target_home() {
        Ok(h) => h,
        Err(e) => {
            eprintln!("keepakonf: {e}");
            return 2;
        }
    };

    let verbosity = if args.quiet {
        crate::engine::Verbosity::Quiet
    } else if args.verbose {
        crate::engine::Verbosity::Verbose
    } else {
        crate::engine::Verbosity::Normal
    };

    let ctx = crate::context::gather();
    // Elevation preflight: the run prompts at most once, before any work
    // (ADR-0002) — only when a check needs root or `-a` makes apply
    // certain. Anything else spawns the helper lazily at apply time.
    let ops = crate::engine::system_ops(&groups, &home, &ctx);
    let mut sys =
        crate::elevate::System::preflight(&ops, args.apply, std::io::stdin().is_terminal());
    let mut outcomes = crate::engine::check(&groups, &home, &ctx, &mut sys);
    if crate::engine::all_conform(&outcomes) {
        if verbosity != crate::engine::Verbosity::Quiet {
            println!("everything conforms");
        }
        return 0;
    }
    crate::engine::print_report(&outcomes, verbosity);

    let do_apply = if args.apply {
        true
    } else if args.no_apply || !std::io::stdin().is_terminal() {
        false
    } else {
        prompt_apply()
    };
    if !do_apply {
        return 1;
    }

    crate::engine::apply(&groups, &home, &mut outcomes, &mut sys);
    crate::engine::print_verdicts(&outcomes, verbosity);
    if crate::engine::all_conform(&outcomes) {
        0
    } else {
        1
    }
}

/// `Apply? [y/N]` — anything but `y`/`yes` declines.
fn prompt_apply() -> bool {
    use std::io::Write;
    eprint!("Apply? [y/N] ");
    let _ = std::io::stderr().flush();
    let mut answer = String::new();
    match std::io::stdin().read_line(&mut answer) {
        Ok(_) => matches!(answer.trim().to_lowercase().as_str(), "y" | "yes"),
        Err(_) => false,
    }
}

fn not_implemented(command: &str) -> i32 {
    eprintln!("keepakonf: {command} is not implemented in this version");
    2
}
