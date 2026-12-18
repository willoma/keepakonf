use clap::Parser;

/// Applies the expected configuration declared in the config directory and
/// reports drift. Bare `keepakonf` checks the system, reports drift grouped by
/// group, and offers to apply it on a TTY.
#[derive(Debug, Parser)]
#[command(name = "keepakonf", version, about)]
pub struct Args {
    /// Show conforming items and content diffs
    #[arg(short, long, conflicts_with = "quiet")]
    pub verbose: bool,

    /// Print errors only
    #[arg(short, long)]
    pub quiet: bool,

    /// Apply drift without asking
    #[arg(short = 'y', long)]
    pub yes: bool,

    /// Print context information and exit
    #[arg(long)]
    pub info: bool,

    /// Initialize the config directory, optionally cloning it from a URL
    #[arg(long, value_name = "URL", num_args = 0..=1, require_equals = true)]
    pub init: Option<Option<String>>,

    /// Sync the config directory with its remote, optionally setting the URL
    #[arg(long, value_name = "URL", num_args = 0..=1, require_equals = true)]
    pub sync: Option<Option<String>>,

    /// Scope the run to these groups (case-insensitive names and patterns)
    #[arg(value_name = "GROUP")]
    pub groups: Vec<String>,
}

/// Entry point for the CLI face. Returns the process exit code:
/// 0 = clean / converged, 1 = drift or directive failures, 2 = operational error.
pub fn run<I, T>(argv: I) -> i32
where
    I: IntoIterator<Item = T>,
    T: Into<std::ffi::OsString> + Clone,
{
    let args = Args::parse_from(argv);

    if args.info {
        return not_implemented("--info");
    }
    if args.init.is_some() {
        return not_implemented("--init");
    }
    if args.sync.is_some() {
        return not_implemented("--sync");
    }

    eprintln!("keepakonf: the check/apply loop is not implemented in this version");
    2
}

fn not_implemented(flag: &str) -> i32 {
    eprintln!("keepakonf: {flag} is not implemented in this version");
    2
}
