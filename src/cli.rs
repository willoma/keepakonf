use clap::{Parser, Subcommand};

/// Applies the expected configuration declared in the config directory and
/// reports drift. Bare `keepakonf` checks the system, reports drift grouped by
/// group, and offers to apply it on a TTY.
#[derive(Debug, Parser)]
#[command(name = "keepakonf", version, about)]
pub struct Args {
    /// Show conforming items and content diffs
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

    /// Print context information and exit
    Info,
}

/// Entry point for the CLI face. Returns the process exit code:
/// 0 = clean / converged, 1 = drift or directive failures, 2 = operational error.
pub fn run<I, T>(argv: I) -> i32
where
    I: IntoIterator<Item = T>,
    T: Into<std::ffi::OsString> + Clone,
{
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
        Some(Commands::Info) => {
            let ctx = crate::context::gather();
            println!("version: {}", env!("CARGO_PKG_VERSION"));
            println!("config dir: {}", ctx.confdir);
            println!("hostname: {}", ctx.hostname);
            println!("distribution: {}", ctx.distribution);
            println!("distribution_family: {}", ctx.distribution_family);
            println!("codename: {}", ctx.codename);
            println!("confdir: {}", ctx.confdir);
            0
        }
        Option::None => match crate::config::load() {
            Ok(cfg) => {
                println!("{} group(s) loaded, in dependency order:", cfg.groups.len());
                for group in &cfg.groups {
                    println!("  {}", group.name);
                }
                0
            }
            Err(e) => {
                eprintln!("keepakonf: {e}");
                2
            }
        },
    }
}

fn not_implemented(command: &str) -> i32 {
    eprintln!("keepakonf: {command} is not implemented in this version");
    2
}
