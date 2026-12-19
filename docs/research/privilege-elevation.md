# Privilege-elevation mechanisms for a single binary

Research output for [#3](https://github.com/willoma/keepakonf/issues/3).
Surfaces facts and trade-offs only — the decision belongs to [#4](https://github.com/willoma/keepakonf/issues/4).

## Problem shape

keepakonf is planned as one self-contained Rust binary. When the user runs e.g.
`keepakonf apply`, it must perform two kinds of work with different privilege
requirements:

- **User scope** — dotfiles, dconf: must run as the *invoking user*, with access
  to that user's session bus (`/run/user/<uid>/bus`) and home directory.
- **System scope** — packages, `/etc`: needs root.

A hard constraint shapes everything below: **a running process can never raise
its own privileges.** There is no "become root" syscall for a process that
started unprivileged. Every mechanism therefore reduces to one of two families:

1. **Re-exec** — a setuid front-end (sudo, doas, pkexec) or the kernel (setuid
   bit) starts a *new* process as root. The unprivileged half must hand work to
   that new process and correlate the results.
2. **Ask a privileged process** — IPC (D-Bus, Unix socket, transient systemd
   unit) to something that is already root, or that PID 1 spawns as root.

This means "one binary" and "one process" are different things: every viable
design has *at least two processes* at apply-time, but they can come from the
same binary file (e.g. `keepakonf` re-executing itself as
`keepakonf --system-helper`, or the same binary serving as both client and
service).

A future daemon mode must be a *single centralized process*, which favors
mechanisms whose privileged half is a long-lived service rather than a
per-invocation re-exec.

---

## 1. pkexec / polkit

### How it works

polkit is the standard Linux authorization framework. A system daemon,
`polkitd`, runs on the system D-Bus as an unprivileged user and answers one
question for privileged processes ("mechanisms"): *is this subject allowed to
do this action?* Actions are declared in XML files under
`/usr/share/polkit-1/actions/*.policy`; each action has implicit
authorizations per session type:

| Setting | Meaning |
|---|---|
| `allow_active` | user in the foreground local session |
| `allow_inactive` | user in a background local session (other VT) |
| `allow_any` | everything else (SSH, cron, system services) |

Each resolves to `no`, `yes`, `auth_self`, `auth_admin`,
`auth_self_keep`, or `auth_admin_keep`. The `_keep` variants retain the
authorization for a few minutes (default 300 s, `ExpirationSeconds` in
`polkitd.conf`) like sudo's timestamp. Admins and packages can override policy
with JavaScript rules in `/etc/polkit-1/rules.d/` and
`/usr/share/polkit-1/rules.d/`.

`pkexec` is polkit's setuid front-end — "execute a program as another user,
subject to polkit authorization." Running `pkexec /path/to/prog`:

- checks the action `org.freedesktop.policykit.exec` (default `auth_admin`),
  or a more specific action if a `.policy` file annotates
  `org.freedesktop.policykit.exec.path` for that program;
- pops an authentication dialog via the session's polkit agent (GNOME/KDE
  provide one); if **no agent is registered, pkexec registers its own textual
  agent**, so it still works on a bare TTY;
- on success, executes the program as root with a **minimally sanitized
  environment** — `DISPLAY`, `XAUTHORITY`, `LD_*`, etc. are stripped (GUI apps
  need the discouraged `allow_gui` annotation);
- sets `PKEXEC_UID` to the invoking user's uid — the elevated process can
  identify who asked;
- exit codes: `126` = user dismissed the dialog, `127` = not
  authorized/error; the program's own exit code is propagated otherwise.

### User experience

One graphical password prompt (or terminal prompt headless) naming the action
and the binary path — *if* a `.policy` file is installed; without one the
prompt shows a generic "run a program" message with the full path. With
`auth_admin_keep` the prompt reappears at most every ~5 minutes.

### Security posture

Strong and well-audited *as a mechanism*: the decision is centralized,
policy is admin-overridable, the env is scrubbed, and authentication happens
in a separate agent. pkexec itself is a setuid binary and had PwnKit
(CVE-2021-4034, argv handling); the env sanitization exists precisely because
re-exec inherits attacker-controlled state. The authorization check is subject
to PID-reuse races unless the mechanism passes a **pidfd subject** (see Rust
notes below). A named action also lets admins write targeted `.rules` (e.g.
grant keepakonf's actions to group `wheel` without a password).

### Rust ecosystem

- Re-exec path: just `Command::new("pkexec").arg("/proc/self/exe").arg("--mode=system")` —
  no crate needed. Read `PKEXEC_UID` in the child.
- Mechanism path (checking authorization of a client): the
  [`zbus_polkit`](https://github.com/z-galaxy/zbus_polkit) crate wraps
  `org.freedesktop.PolicyKit1.Authority` — `AuthorityProxy::check_authorization`.
  Caveat: **RUSTSEC-2026-0278 / CVE-2026-78422** — versions < 5.1.0 sent the
  subject uid as `u32` instead of polkit's `i32`, silently discarding it and
  falling back to racy `/proc` PID lookup → authorization bypass via PID
  reuse. Fix: `zbus_polkit ≥ 5.1.0`, and prefer `Subject::new_for_owner` with
  a pidfd (`pidfd_open`/`SO_PEERPIDFD`) plus a uid from `SO_PEERCRED`.

### Portability

polkit is effectively universal on systemd desktop distros (GNOME/KDE pull it
in). On minimal servers, containers, Alpine/Void/non-systemd systems it may be
absent — pkexec then fails entirely. No agent → textual fallback still works.

### Single-binary feasibility

**High.** `keepakonf` detects `geteuid() != 0` for system-scope work and
re-execs `pkexec /proc/self/exe --system-helper …`. A `.policy` file gives a
named action and nicer prompt, but requires an install step (writing to
`/usr/share/polkit-1/actions` needs root — chicken-and-egg, solvable by
installing it during the first elevated run). Downside for keepakonf: the
elevated child is a *fresh root process*, so user-scope results and the
system half must be correlated over pipes/exit codes, and the sanitised
environment must be reconstructed deliberately. Per-invocation only — does not
itself yield a persistent daemon.

---

## 2. Spawning `sudo` (or `doas`/`run0` fallback)

### How it works

The binary spawns `sudo /proc/self/exe --system-helper …` (or equivalent).
sudo is a setuid binary that consults `/etc/sudoers` + `/etc/sudoers.d`,
authenticates the *caller* via PAM, then forks the command as root. Useful
flags for a program-driven flow:

- `sudo -n <cmd>` — non-interactive: succeeds only if cached credentials are
  valid; else exits immediately (good probe).
- `sudo -v` — validate/refresh the timestamp without running anything
  ("warm up" the credential cache first, then call `sudo -n` for real work).
- `sudo -S` — read the password from stdin instead of the TTY (lets the
  parent own the prompt UX; password briefly transits a pipe).
- `sudo -A` / `SUDO_ASKPASS` — delegate the prompt to a GUI helper binary, so
  a non-terminal invocation can still prompt graphically.
- `timestamp_timeout` (sudoers) — credential cache lifetime, upstream default
  ~5 min (distro-configurable), per-tty by default (`tty_tickets`).
- env is scrubbed per `env_reset`; the child sees `SUDO_UID`, `SUDO_USER`,
  `SUDO_GID` identifying the invoker.

### User experience

Familiar terminal password prompt; nothing new to learn. Without a TTY and
without an askpass helper, sudo fails — the app must detect this (`-n`
probe, `isatty`) and fall back or print the exact command for the user.

### Security posture

The heavy lifting (auth, policy, logging) is sudo's — a mature but very large
setuid codebase with a CVE history (e.g. Baron Samedit, CVE-2021-3156).
Policy is admin-controlled (`sudoers`), including per-command NOPASSWD rules.
The app inherits sudo's coarse granularity: the user authorizes "run this
binary as root," not "install these packages" — once elevated, the child can
do anything. Piping a password (`-S`) puts it through the app, which is worse
than letting sudo own the prompt.

### Portability

sudo is near-universal on mainstream distros but **not guaranteed**:

- `doas`/OpenDoas: Alpine, Void, OpenBSD-derived setups.
- `run0`: shipped with systemd ≥ 256 (mid-2024); hardened images like
  secureblue *remove* sudo in favor of it.
- Minimal containers may have none.

Real-world precedent: `mise` hit exactly this in the field (issue discussing
sudo→run0→doas fallback detection and never-hang-noninteractive guarantees).
A robust implementation probes: cached sudo → sudo → doas → run0 → pkexec.

### Single-binary feasibility

**Highest — zero installation.** Nothing needs to exist on the system except
the binary and an elevation tool that is already there. Same two-process shape
as pkexec. Like pkexec, it is per-invocation: a daemon mode would still need a
service (though `sudo keepakonf daemon` is a legitimate bootstrap).

---

## 3. setuid root binary or helper

### How it works

`chmod u+s` on the binary (or a tiny helper); the kernel then `execve`s it
with euid 0 regardless of caller. The process starts fully privileged, checks
who invoked it (real uid), optionally authenticates them itself, does the
privileged work, and drops privileges (`setresuid`, `setgroups`, `capset`) for
anything else. A tighter variant is **file capabilities** (`setcap
cap_dac_override+ep …`) granting a subset of root powers.

### User experience

Perfect UX: **no prompt at all** — the tool just works as whoever runs it.
That is precisely the problem: authorization now lives entirely in the
program.

### Security posture

**The worst of the options, and distros treat it accordingly.** A setuid
binary starts life holding root while *everything* about its context is
attacker-controlled: argv, environment (glibc strips `LD_*` via `AT_SECURE`,
but everything else is the program's job), open file descriptors, cwd, umask,
rlimits, controlling TTY, signal dispositions. Every historical sudo/pkexec
CVE is a bug in exactly this boundary. For keepakonf specifically: the root
process would parse a **user-controlled YAML Expected configuration** — any
parser or logic bug is instant local privesc. File capabilities don't help
much here: "install packages and write /etc" needs `CAP_DAC_OVERRIDE`,
`CAP_CHOWN`, `CAP_FOWNER`, package-manager powers ≈ full root in practice.

Distro stance:

- **Fedora**: the RemoveSETUID feature (F15, 2011) systematically replaced
  setuid with file capabilities; Fedora's privilege-escalation policy requires
  admin authentication for system-wide changes.
- **openSUSE**: setuid binaries are *rejected by the build system* unless the
  SUSE security team audits the source and lists them in the `permissions`
  package.
- **Debian**: keeps a curated allow-list of expected setuid programs
  (~16–17 on a fresh image); anything unexpected is flagged.
- Trend generally: run0's raison d'être is removing setuid from the
  elevation path entirely; `NoNewPrivileges` systems break setuid wholesale.

Also: a self-contained binary *cannot set its own bit* — the setuid bit must
be applied by a root-owned install step (distro package or a one-time manual
`chmod`), so "just download and run" is incompatible with setuid anyway.

### Rust ecosystem

`caps` (pure-Rust capability sets incl. ambient/bounding) or `capctl`
(lower-level, `capget`/`capset`/`setresuid`/`prctl`); `rustix` for uid/gid
ops. Feasible, but all the hardening is on you: scrub env before anything
(`std::env` reads are your responsibility), close inherited fds, set dumpable
flags, order the uid/gid drops correctly. Nothing in the ecosystem makes this
"safe by default."

### Single-binary feasibility

Mechanically yes (one file, no external tools, works with no dbus/systemd/
polkit anywhere), but: it can't self-install the bit, it grants the *whole*
binary root rather than scoping to system scope, and it is the option most
likely to be rejected by distro packaging and security-conscious users.
Precedent exists for *narrow* helpers (`newuidmap`, `ping`→`cap_net_raw`,
`dumpcap`), not for a whole config-management binary.

---

## 4. systemd-run / run0 / D-Bus activation

Two distinct sub-mechanisms sharing infrastructure.

### 4a. Transient units: `systemd-run` / `run0`

`systemd-run` asks PID 1 (via `org.freedesktop.systemd1.Manager`
`StartTransientUnit` on the system bus) to spawn a command as a service.
`systemd-run --wait --pipe -p User=root -- cmd` runs `cmd` as root with
stdout/stderr plumbed back. Authorization is polkit action
`org.freedesktop.systemd1.manage-units` — note this is **coarse**: passing it
means permission to run *anything* as root (it's admin-equivalent, but the
prompt text is generic and, per systemd issue #43181, historically showed
only the attacker-influenced unit name, not the command).

`run0` (systemd ≥ 256, released mid-2024) is a dedicated sudo-like frontend —
a symlink to `systemd-run` — explicitly designed to replace sudo:

- **no setuid bit anywhere**; the command is forked fresh by PID 1, inheriting
  *no* security context or credentials from the caller;
- polkit authentication, prompt isolated from the terminal where possible;
- own pseudo-TTY; runs through the `systemd-run0` PAM stack;
- `-k`/`--empower` variants; requires polkit installed (and
  `polkit-agent-helper` socket active).

### 4b. D-Bus-activated system service

The classic split: ship a `com.keepakonf1.service` file in
`/usr/share/dbus-1/system-services/` plus a systemd unit and a D-Bus policy
snippet. When any user process calls the well-known bus name, dbus-daemon
(via systemd) starts the service **as root on demand**; it can stay resident
or exit when idle. The service then does per-call
`CheckAuthorization` (§1) with its own named actions.

### User experience

4a: one polkit prompt (graphical agent or `pkttyagent` on headless), generic
wording ("manage system services" / transient unit name). 4b: no prompt at
all to *reach* the service; prompts appear per-action inside, with nice
wording ("Authentication is required to apply the system configuration")
— best-in-class UX when done right (this is how GNOME Settings, udisks,
fwupd feel).

### Security posture

Strong. No setuid; the privileged process is spawned by PID 1 with a clean
context (inheriting nothing from the caller — the inverse of the
pkexec/sudo env problem). Per-action polkit checks give least-authorization
granularity and admin-overridable `.rules`. Costs: correctness lives in the
service's IPC surface and per-method auth checks (SUSE's fwupd audits focus
exactly on "which D-Bus methods forgot the polkit check").

### Portability

systemd-only. Covers Fedora/Debian/Ubuntu/openSUSE/Arch — the mainstream
desktop distros keepakonf targets — and *excludes* Alpine, Void, Devuan,
Gentoo-openrc, containers. `run0` additionally needs systemd ≥ 256 and
polkit.

### Single-binary feasibility

- 4a: good — spawn `systemd-run --wait --pipe /proc/self/exe --system-helper`
  (or `run0`), or call `StartTransientUnit` directly over zbus (no external
  binary needed). Still per-invocation.
- 4b: the service mode fits "one binary, two roles" — same file contains
  client and service — but the `.service`/unit/policy *files* must be
  installed, i.e. either distro packaging or a one-time self-install that
  itself needs elevation (mechanisms compose: elevate once via sudo/pkexec,
  drop the files, thereafter the service self-activates).
  **This is also the only mechanism that natively produces the persistent
  centralized process the future daemon mode wants.**

---

## 5. Root-owned helper daemon + user client

### How it works

The reference architecture on modern Linux: a root service (started at boot
or activated on demand) listens on a Unix socket or the system bus; the
unprivileged client connects and requests operations. Identity is established
race-free via `SO_PEERCRED`/`SCM_CREDENTIALS`/`SO_PEERPIDFD` (kernel-provided
credentials the client cannot forge); each request is gated by a polkit check
or the service's own policy. This is the model used by systemd itself,
snapd, fwupd, udisks2, NetworkManager, cups, Docker (root `dockerd` + `docker`
CLI), and flatpak's system-helper.

Relation to mechanism 4b: D-Bus activation is just the on-demand *launch
strategy*; the socket/daemon design is the substance. A private Unix socket
(e.g. `/run/keepakonf.sock`) works without D-Bus but then you re-implement
naming, ordering, serialization, activation.

### User experience

Identical to 4b: per-action prompts with meaningful text, `_keep` actions
absorb bursts, rules can grant passwordless access to trusted groups. Daemon
startup is invisible (activation) once installed.

### Security posture

Best structural properties: privilege boundary is a kernel-checked IPC
channel with unforgeable credentials; the root side never executes
attacker-supplied code paths, only services declared actions; policy is
fine-grained and auditable. Risks are in implementation: every method must
check authorization *per call* (and `_KEEP` results must not be returned from
rules that inspect action details, since keep-authorization ignores detail
changes); subject lookups need pidfd+uid (RUSTSEC-2026-0278 class of bug);
the IPC protocol and YAML input are still attack surface running as root.

### Portability

Transport is portable (Unix sockets everywhere; D-Bus near-universal).
The *plumbing* is not self-installing: unit + socket-dir + policy files, and
lifecycle (activation vs. always-on) — same packaging/bootstrap story as 4b.

### Single-binary feasibility

As a *split model* — separate daemon package and client — this is what the
project wants to avoid. But the architecture does not require separate
binaries: one file can be both (`keepakonf apply` = client;
`ExecStart=/usr/bin/keepakonf --system-service`). What it cannot avoid is
*installed files* and *two runtime processes* — which every mechanism has
anyway. It is the only option whose steady-state matches the future
daemon mode's "single centralized process," and it composes: a first run can
self-install its unit/policy via one-time pkexec/sudo elevation.

Caveat specific to keepakonf's scope split: a root daemon performing **user
scope** work must act *as* the invoking user — fork a child that
`setresuid`s to that uid and talks to `/run/user/<uid>/bus` for dconf, or
use `systemd-run --user --machine <user>@`. Straightforward but must be
designed deliberately (file ownership, session bus access, no root-owned
files left in `$HOME`).

---

## Trade-off comparison

| Mechanism | Prompt UX | Security posture | Portability | Zero-install? | Per-invocation vs. persistent | Rust ergonomics |
|---|---|---|---|---|---|---|
| **pkexec** | GUI agent or text fallback; named action needs installed `.policy`; `_keep` ≈ 5 min | Good: centralized policy, env scrubbed, admin-overridable; PID-reuse care needed | Desktop systemd distros; absent on minimal/headless-polkit-free systems | Binary: yes; `.policy` needs root once | Per-invocation only | Spawn CLI; `zbus_polkit ≥5.1.0` for checks |
| **sudo / doas / run0 spawn** | TTY password (or askpass GUI); cached ~5 min per tty | Good mechanism-side; coarse authorization (whole binary as root); sudo absent on doas/run0/systems | sudo near-universal, but real gaps (Alpine/Void, secureblue, containers) → needs fallback chain | Yes — nothing to install | Per-invocation only | Spawn CLI, probe `-n`/`-v`, detect fallbacks |
| **setuid binary/helper** | None (implicit trust) | Weakest: whole env/argv/fd surface attacker-controlled; YAML-parsing-as-root; distros actively audit/reject | Everywhere, incl. no-systemd — but can't self-install the bit; broken under `NoNewPrivileges` | No — needs root-owned install | Per-invocation | `caps`/`capctl`/`rustix`; all hardening is manual |
| **systemd-run / run0 (transient)** | Polkit prompt, generic wording (unit name, not command) | Strong: no setuid, fresh PID-1 context, nothing inherited; `manage-units` action is coarse | systemd only; run0 needs ≥256 + polkit | Binary: yes | Per-invocation only | Spawn CLI or `StartTransientUnit` via zbus |
| **Root daemon + client socket (D-Bus-activated)** | Per-action named prompts, best UX; rules can silence | Strongest structurally: unforgeable peer creds, per-call checks; risk = own IPC/auth bugs | Transport universal; plumbing systemd/D-Bus-centric | No — unit/policy files needed (one-time elevated self-install possible) | **Persistent — matches future daemon mode** | `zbus` server + `zbus_polkit`, or raw socket + `rustix` peercred |

### Facts that constrain the decision (for ticket #4)

1. **Two processes are unavoidable.** The realistic question is not
   "one process or two" but *who spawns the root half* (setuid front-end /
   PID 1 / dbus-daemon) and *how long it lives* (per-invocation vs. daemon).
2. **UX and install cost trade against each other.** The zero-install
   options (sudo-spawn, pkexec, systemd-run) all produce per-invocation
   prompts and a fresh root process. The daemon model produces the best UX
   *and* the future architecture, but needs installed files — which a
   re-exec mechanism can bootstrap once.
3. **The mechanisms compose.** A fallback chain (sudo → doas → run0 →
   pkexec, as `mise` moved toward) covers day one on any distro; a
   polkit-authorized service installed during the first elevated run covers
   the daemon end-state. These are compatible, not exclusive.
4. **User scope stays in the unprivileged half regardless.** Whatever root
   mechanism is chosen, dotfiles/dconf must run as the invoking user with
   session-bus access — either because the client half never elevates, or
   because a root daemon explicitly forks back down into user context
   (`setresuid` + `/run/user/<uid>/bus`, or `systemd-run --user
   --machine=`). Root-owned files in `$HOME` are a classic bug here.
5. **Every re-exec mechanism hands the root child an attacker-shaped
   environment.** pkexec/systemd scrub it for you; sudo partially; setuid
   not at all. Whoever the root half is, it must re-derive the invoking
   user from a trusted source (`PKEXEC_UID`, `SUDO_UID`, `SO_PEERCRED`),
   not from inherited env.

### Sources consulted

- polkit reference: `polkit(8)`, `pkexec(1)` (freedesktop.org); Arch Wiki
  polkit/run0 pages; openSUSE Security & Hardening Guide ch. 18.
- `zbus_polkit` crate + RUSTSEC-2026-0278 / CVE-2026-78422 (PID-reuse via
  uid type bug, fixed 5.1.0).
- `sudoers(5)` (timestamp_timeout, tty_tickets, askpass); sudo/doas/run0
  comparisons; jdx/mise discussion #14280 (sudo→run0→doas fallback on
  secureblue).
- Fedora RemoveSETUID (F15) + Privilege escalation policy; openSUSE package
  security guidelines (setuid requires security-team audit); CIRSEC Debian
  setuid baseline.
- `systemd-run(1)`, `run0(1)` man pages (systemd ≥256); systemd issue #43181
  (transient-unit polkit prompt wording).
- Collabora "Why polkit" (D-Bus vs. setuid, udisks2 model); oss-sec thread on
  privileged file access (SO_PEERCRED race-free credentials); SUSE Security
  Team fwupd 2.0 D-Bus/polkit audit notes.
- Re-exec precedents: `pkexec /proc/self/exe` GUI relaunch patterns, Go
  `syscall.Exec(sudo, …)` examples; caps/capctl crate docs.
