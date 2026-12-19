# Survey: personal config-management tools

Research for [#2](https://github.com/willoma/keepakonf/issues/2) (part of wayfinder map [#1](https://github.com/willoma/keepakonf/issues/1)). Question: how do existing
tools for personal Linux system/dotfile management work, and where do they fall
short on **ease of use**?

Keepakonf's reference shape: a single Rust binary that applies a YAML-declared
**Expected configuration** — packages, `/etc`, dotfiles (full copies *and*
format-aware partial edits), and dconf — to a personal Linux system, detecting
**Drift** by comparing expected vs live state. No symlinks. One binary elevates
internally for **system scope**. Ease of use is the differentiator; cfgd is the
cited anti-reference.

Legend for the summary table: **file model** = how managed content reaches its
target path; **privilege** = how the tool handles system vs user scope.

## TL;DR comparison

| Tool | Config format | File model | Privilege / scope | Drift detection | Git as source | Ease of use |
|---|---|---|---|---|---|---|
| **chezmoi** | Go templates + `.chezmoi*` metadata files | Rendered/copy into place (real files) | User scope only; system files need `sudo chezmoi` or scripts | `status`/`diff`/`verify`, onchange scripts | Source dir *is* a git repo; autoCommit/autoPush | High; the source-state↔target-state mental model is the main hurdle |
| **Nix / home-manager / NixOS** | Nix language (modules/options) | Generated files in `/nix/store`, symlinked | home-manager = user; NixOS/nixos-rebuild = root | Activation rebuild + link checks; generations rollback | `flake.nix` in git is the norm | Low–medium: most powerful model, steepest ramp |
| **cfgd** | KRM-style YAML (`apiVersion`/`kind`/`spec`; TOML alt) | Copies; reconciler engine | **Long-lived daemon**; `--scope system` installs a second, privileged daemon | Continuous reconcile loop + inotify; driftPolicy notify/auto-correct | Sync loop pulls remote, optional auto-commit/push, multi-source | The anti-reference: daemon lifecycle, scope split, KRM ceremony |
| **ansible / ansible-pull** | YAML playbooks, Jinja2 templates | Modules write real files; `lineinfile`/`ini_file` do partial edits | `become`/`become_user` per task; one run mixes scopes | `--check` + `--diff`; idempotency by convention | ansible-pull: playbook cloned from git on a timer | Medium-low for personal use: inventory+YAML verbosity, slow, but universal |
| **GNU stow** | Directory layout *is* the config | Symlinks only | Run as whichever user owns the target | None (conflict check at stow time only) | Repo = stow dir | Extremely simple; extremely limited |
| **yadm** | Filename suffixes (`##os.Linux`, `##class.x`) + optional j2 templates | Real files — git worktree *is* `$HOME` | User only | `yadm status` = git status of `$HOME` | Native — yadm wraps git directly | High for git-fluent users; cryptic alternate naming |
| **rcm** | Conventional dirs (`~/.dotfiles`, `host-*`, `tag-*`) | Symlinks | User only | `lsrc` shows link state; no real drift check | Repo = dotfiles dir | Simple; same symlink ceiling as stow |
| **dotter** | TOML (`global.toml` + per-machine `local.toml`), Handlebars templates | Symlink **or** copy | User; per-file `sudo` escalation when an owner is declared | `deploy --dry-run` diffs; deploy cache tracks state | Config dir is typically a git repo | Good; closest sibling in spirit, dotfiles-only |
| **dotbot** | YAML (`install.conf.yaml`) | Symlinks + arbitrary shell steps | User | None | Repo + `install` script | Bootstrap-oriented, minimal |
| **Guix Home** | Guile Scheme (`home-environment` records) | Store-symlinked, generated | User (`guix system` for system scope) | Generations; same model as Nix | Config repo | Niche; same cost profile as Nix |
| **etckeeper** | n/a — tracker, not a manager | Real files, git history of `/etc` | Root | It *is* drift detection (history) | Internal only | Not a manager — listed because it solves the "watch /etc" slice |

---

## chezmoi

- **What it is:** the de-facto standard personal dotfile manager. Single Go
  binary, cross-platform, ~10k stars class.
- **Config format:** no manifest language per se. The *source state*
  (`~/.local/share/chezmoi`, conventionally a git repo) encodes intent through
  filename decorations (`private_`, `dot_`, `executable_`, `run_once_`,
  `run_onchange_`, `.tmpl` suffixes) plus `.chezmoi.toml` for settings,
  `.chezmoiignore`, `.chezmoiexternal` for pulling outside content, and
  `.chezmoidata.*` for template variables. Templates use Go's `text/template`
  with sprig functions.
- **File model:** **copies**. `chezmoi apply` renders source state into real
  target files. No symlinks — same model as keepakonf.
- **Privilege model:** user scope. Managing `/etc` or system files means running
  `chezmoi -d`/`sudo chezmoi` as root, which conflates root's home with the
  user's and is generally discouraged; the community answer is scripts or a
  second source repo. No first-class scope concept.
- **Drift:** `chezmoi status` (target vs last-applied), `chezmoi diff`,
  `chezmoi verify` (target vs source). `run_onchange_` scripts re-execute when
  their hash changes — a pragmatic drift-ish trigger for imperative bits
  (e.g. `dconf load`, `flatpak install`).
- **Git as source:** first-class. `chezmoi init <repo>` clones; `autoCommit`,
  `autoPush`, `autoMerge` options; `chezmoi git` passthrough.
- **Ease-of-use assessment:** the friendliest serious tool here. Single binary,
  `chezmoi init <repo>` bootstrap, excellent docs. Costs: users must learn the
  source-state/target-state distinction, the filename-decoration mini-language,
  and Go templates. Editing a managed file "wrongly" (in place) then running
  `chezmoi apply` silently reverts it — the `chezmoi edit`/`merge`/`re-add`
  loop is the classic stumbling block.
- **Relevant to keepakonf:** proof that *single binary + git repo + real files*
  is a winning UX. Its gaps — no packages, no `/etc`, no partial edits, no
  settings backends beyond script hacks — are exactly keepakonf's scope.

## Nix / home-manager / NixOS

- **What it is:** the declarative gold standard. home-manager manages a user's
  packages and dotfiles through Nix modules; NixOS extends the same model to
  the whole system (`/etc`, services, users, kernel).
- **Config format:** the Nix expression language — a full functional language
  — structured as a module system of `options`/`config`. Typically a `flake.nix`
  plus `home.nix`/`configuration.nix`. Per-program structured options
  (`programs.git.settings.user.name = "…"`) generate config files; escape
  hatches (`home.file."x".text/source`, `xdg.configFile`) place literal files.
- **File model:** **generated store files + symlinks**. `home.file` entries are
  built into the immutable `/nix/store` and linked into `$HOME` at activation.
  `mkOutOfStoreSymlink` links back to a live repo path as an escape hatch —
  with the known caveat that under flakes the "live" path still resolves through
  the store unless hardcoded.
- **Privilege model:** two tools, two scopes. home-manager runs unprivileged
  (builds go through the nix daemon); system scope is a separate program —
  `nixos-rebuild` as root on NixOS, nothing equivalent on other distros
  (`system-manager` tries, niche). Installing a *system* package on Debian via
  nix is out of scope entirely.
- **Drift:** activation (`home-manager switch`) rebuilds and re-links
  everything, detecting collisions with pre-existing files (fails or `-b
  backup`). Generations give atomic rollback. But there is no ongoing *watch*:
  edit a symlinked file's target link away and nothing notices until the next
  activation — and because targets are symlinks into a read-only store, live
  edits of config content by other programs are structurally impossible, which
  breaks apps that rewrite their own config.
- **Git as source:** the flake-idomatic norm (`flakes` = the config *is* a repo).
- **Ease-of-use assessment:** the ceiling everyone acknowledges. Learning Nix
  language + module system + flakes is a project, not an install; error
  messages are notoriously opaque; the payoff is total reproducibility. Not
  the target audience for keepakonf, but the *model* — one declarative spec,
  compare-and-apply, rollback — is the ideal.
- **Relevant to keepakonf:** borrow the structured-settings idea (typed keys
  rendered into format-aware files ≈ keepakonf's **Partial edit**) and the
  generation/rollback notion (snapshot before apply). Avoid: new language,
  symlink-in-$HOME model, store indirection.

## cfgd (the anti-reference)

- **What it is:** Rust, "GitOps for your machine". Declares packages, files,
  secrets, system settings; diffs desired vs actual, builds a plan, and
  *reconciles continuously* — conceptually the closest existing tool to
  keepakonf's goal, and the author's cited counterexample on UX.
- **Config format:** Kubernetes-inspired YAML — every document is
  `apiVersion`/`kind`/`metadata`/`spec` (TOML also accepted). **Profiles**
  compose via inheritance (`base → work → laptop`); **modules** are shareable
  config packages; cross-platform package resolution. Powerful, but the
  KRM boilerplate is heavy for a personal tool.
- **File model:** copies, managed via a reconcile engine; declarative backups
  (`spec.backups[]`) exist too.
- **Privilege model:** a **long-lived daemon** is the heart of the design.
  `cfgd daemon install` creates a user-scope service (systemd `--user` unit on
  Linux, LaunchAgent on macOS, Windows Service). `--scope system` installs a
  *second*, privileged, machine-wide daemon with FHS paths — so a machine that
  wants both scopes runs **two daemons**, each with its own state store (the
  docs literally have you `cfgd host bind` twice, once per scope). This is the
  split the keepakonf author rejects.
- **Drift:** the strongest drift story in the survey — inotify/FSEvents file
  watching, a reconcile tick (default 5 m), `driftPolicy: NotifyOnly` vs
  auto-correct, per-category `autoApply` policies, failed actions logged and
  skipped rather than aborting.
- **Git as source:** a sync loop pulls remotes on interval, optional
  auto-commit/push, multi-source configs.
- **Ease-of-use assessment:** impressive engineering, wrong complexity budget
  for "personal config": a service to install/uninstall/monitor, two scopes to
  reason about, KRM ceremony in every file, plus features (backups, module
  registries, update policies) beyond the job. The daemon answers "is my config
  applied?" with "eventually, when the loop ticks" — users generally prefer
  "run a command, see the result."
- **Relevant to keepakonf:** keep the *concepts* (diff → plan → apply,
  driftPolicy, profile inheritance ≈ keepakonf's conditional directives) and
  drop the *runtime* (no daemon, on-demand reconcile, one binary that elevates
  internally rather than two services).

## ansible / ansible-pull

- **What it is:** general-purpose config management bent to local use. `ansible
  -c local` or `ansible-pull` (clone a playbook repo, run it locally — typically
  on a cron/systemd timer for GitOps-y hosts).
- **Config format:** YAML playbooks of tasks calling modules; Jinja2 templates;
  inventories; roles/collections. Verbosity is the price of generality.
- **File model:** real files via `copy`/`template`; and — most relevant to
  keepakonf — **format-aware partial edits**: `lineinfile`, `blockinfile`,
  `ini_file`, `xml`, plus `community.general.dconf` for dconf keys. Ansible is
  the one tool here that natively does "ensure this key in this file" without
  owning the whole file.
- **Privilege model:** `become`/`become_user`/`become_method` (sudo, doas,
  pkexec…) at play or task granularity — a single playbook run mixes user and
  system scope cleanly. This is the *prior art for "one invocation, internal
  elevation"*.
- **Drift:** `--check` (dry run) + `--diff` (show changes) is a real plan
  mode; idempotency is a convention, not a guarantee (modules vary). No
  standing watch; ansible-pull on a timer approximates continuous reconcile.
  No notion of files Ansible *should* have removed — unmanaged state is
  invisible.
- **Git as source:** ansible-pull's entire premise: `ansible-pull -U <repo>`
  clones and runs. First-class.
- **Ease-of-use assessment:** overkill as *personal* tooling — you install
  Python+Ansible, write an inventory (`localhost` hacks), learn module names,
  accept slow runs. Its strengths are ubiquity, the module library, and
  `become`. Tasks are imperative-looking despite the declarative intent —
  ordering and `failed_when` debugging eat newcomers.
- **Relevant to keepakonf:** borrow `check`/`diff` semantics, `become`-style
  internal elevation, and the existence proof that partial edits
  (`ini_file`-class backends) are the right primitive. Avoid: playbook
  verbosity, imperative task lists, Python dependency.

## GNU stow

- **What it is:** 1990s Perl; the symlink farm manager.
- **Config format:** the directory layout itself — `~/dotfiles/<pkg>/<mirror of
  target tree>`; `stow -t ~ <pkg>` links it in, `-D` unstows.
- **File model:** symlinks only. Tree-folding links whole directories.
- **Privilege:** none — run as whichever user owns the target; `sudo stow -t /
  pkg` for system paths.
- **Drift:** none. It detects *conflicts* (non-link targets blocking a stow)
  but never verifies the live system afterwards; a deleted/replaced symlink is
  invisible.
- **Git as source:** trivially — the stow dir is a repo.
- **Ease-of-use assessment:** near-zero learning curve, near-zero capability:
  no templating, no conditionals, no partial edits, no verification, no
  packages or settings. Also: symlinks into a repo break when apps rewrite
  their config file (they replace the *link*), which is the failure mode
  keepakonf's no-symlink stance avoids.
- **Relevant to keepakonf:** the layout-as-config elegance is worth stealing —
  but as one *view* (a file-tree section of the manifest), not the whole model.

## yadm

- **What it is:** "Yet Another Dotfiles Manager" — a thin Bash layer over git
  where `$HOME` is the worktree (`GIT_DIR=~/.local/share/yadm/repo.git`).
- **Config format:** git itself, plus filename suffixes for alternates
  (`##os.Linux`, `##class.work`, `##hostname`, `##default`); built-in template
  support via jinja (`envtpl`), esh, etc.; optional symmetric encryption of
  private files.
- **File model:** **real files in place** — no symlinks, no copies; the tracked
  file *is* the live file. Closest model to keepakonf's, arrived at from the
  git side instead of the manifest side.
- **Privilege:** user only.
- **Drift:** `yadm status` is `git status` on `$HOME` — surprisingly good live-
  drift detection for *tracked* files; untracked noise is handled via
  `.gitignore`-style exclusions, which is awkward.
- **Git as source:** isomorphic — yadm *is* git with a fixed worktree.
- **Ease-of-use assessment:** best-in-class *if* you already think in git;
  otherwise the alternate-suffix scheme and "your home is a repo" leak git
  complexity upward.
- **Relevant to keepakonf:** validates comparing expected-vs-live in place.
  Keepakonf differs deliberately: the expected config is a *manifest*, not a
  mirror of `$HOME`, and git stays an optional transport.

## rcm (thoughtbot)

- Shell suite (`rcup`, `rcdn`, `mkrc`, `lsrc`) around a `~/.dotfiles` dir;
  `host-<hostname>/` and `tag-<name>/` subdirs give per-host/per-feature
  layering — a nicer convention for conditionals than most.
- Symlinks only, user scope, `lsrc` reports link status (the closest thing to a
  verify). Pre/post hook scripts allow imperative extras.
- Simple and tidy; same ceiling as stow.

## dotter

- Rust single binary; `global.toml` (package/file map) + `local.toml`
  (per-machine selection and variables), **Handlebars** templating.
- File model: symlink **or** copy per entry — the only surveyed tool offering
  both deliberately. Per-target `owner` triggers `sudo -u` escalation for
  system paths.
- `dotter deploy`/`undeploy`/`watch`; `--dry-run` prints diffs; a local cache
  tracks deployed state (undeploy works without re-reading config).
- Closest single-binary sibling; scope stops at files — no packages, no
  settings backends, no drift *report* beyond dry-run.

## dotbot / Guix Home / etckeeper (briefly)

- **dotbot:** YAML-driven symlink installer + shell steps; plugin-extensible.
  Good bootstrap story, little management depth.
- **Guix Home:** home-manager's Guile cousin (`home-environment` records,
  `home-dotfiles-service-type` adopts a Stow layout, generations/rollback,
  `guix home container` for dry-run-in-a-box). Same cost/benefit profile as
  Nix; smaller community.
- **etckeeper:** not a manager — git history for `/etc` triggered by package
  hooks. Worth remembering as prior art for "watching `/etc`" and for the
  insight that system-scope config benefits from versioned drift history.

## Cross-cutting observations

- **Nobody does all four of keepakonf's pillars** (packages + `/etc` + dotfile
  full-copies + format-aware partial edits + dconf) in one on-demand tool.
  chezmoi/yadm/dotter stop at user files; stow/rcm at links; home-manager at
  the nix world; ansible does everything but with ops-tooling ergonomics; cfgd
  attempts it but pays with a daemon and KRM ceremony.
- **dconf is everyone's blind spot.** Ansible has a module; chezmoi users bolt
  `dconf load` into `run_onchange_` scripts; home-manager's dconf options are
  widely reported as brittle (dconf is a live database, not a file — drift is
  unobservable by file-watching tools). A first-class dconf **backend** is a
  genuine differentiator.
- **Symlinks are the dominant failure mode of the old guard.** Keepakonf's
  copy/partial-edit stance sidesteps the whole class (app rewrites, store
  indirection, link-vs-real-file ambiguity).
- **Partial edits** exist only in Ansible (`lineinfile`/`ini_file`/`blockinfile`)
  and as structured options in Nix/Guix. Doing them declaratively with friendly
  YAML is open territory.

## What keepakonf should borrow / avoid

### Borrow

- **Single static binary + `init <config-source>` bootstrap** (chezmoi, dotter,
  cfgd's `init --from`). Clone-or-point, then `apply`.
- **Diff → plan → apply as the core loop**, with a real `check`/dry-run and
  human-readable diff output (ansible `--check --diff`, cfgd's reconcile plan,
  chezmoi `diff`/`verify`).
- **Internal, per-action elevation** (ansible `become`, dotter's `sudo -u`,
  cfgd's "re-run with sudo" hints) — but as one binary elevating internally
  (e.g. polkit/sudo escalation mid-run), not two scopes the user juggles.
- **Format-aware partial-edit backends** (ansible `ini_file`/`lineinfile`,
  Nix structured settings) plus a **dconf backend** — the feature nobody gets
  right.
- **Conditional/profile composition** kept flat: cfgd profile inheritance and
  rcm `host-*`/`tag-*` dirs both map to keepakonf's conditional directives;
  hostname-in-v1 is the right narrow start.
- **Snapshot/backup before apply** (home-manager generations, cfgd backups,
  ansible `-b`) — cheap insurance for a tool that writes real files in place.
- **Drift as a read-only report command** (`keepakonf status|diff`) that works
  without applying — `yadm status` and `chezmoi status` set user expectations
  here.

### Avoid

- **Daemons, services, reconcile loops** (cfgd). On-demand commands: `check`,
  `apply`, `status`. If continuous enforcement is wanted later, a
  user-installed systemd timer calling the same binary — never a shipped
  long-lived process, and never a separate "system daemon" with its own state.
- **KRM-style document ceremony** (`apiVersion`/`kind`/`metadata`) and dual
  config formats. Plain YAML with a small schema; ergonomics beat extensibility
  theatre for a personal tool.
- **Symlinks as the file model** (stow, rcm, home-manager, default-dotbot).
  Real files only; treat "want a link to the repo" as out of scope.
- **Exposing a template language as the primary interface** (chezmoi `.tmpl`,
  dotter Handlebars). If templating appears at all, keep it an opt-in per-file
  feature — the manifest should carry most of the weight.
- **A bespoke language** (Nix, Guile). YAML + structured keys already cover
  it; the marginal expressiveness is not worth a compiler's worth of UX debt.
- **git-as-interface** (yadm). Git is a transport for the config source
  (`init <repo>`, optional pull), never something the user operates through
  keepakonf.
- **Imperative task lists dressed as declarative** (ansible playbooks). Keep
  the manifest purely declarative; scripts/hooks, if they ever exist, must be
  clearly marked escape hatches (chezmoi's `run_` prefix convention is a decent
  honesty mechanism).
