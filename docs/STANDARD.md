# Project Standard

The base requirements for every project, whatever the language, platform or machine. A project may add its own rules on top in its `AGENTS.md`, but it never drops any of these.

Each new project carries a copy of this file in `docs/STANDARD.md`, so the project still makes sense when it is cloned on a machine without the starter.

## 1. Ground rules

- **Version control only on request.** Commit, push, tag or open a pull request only when the user asks.
- **Before every commit:**
  - run `scripts/scan-personal.sh`, which checks the staged changes for personal details (names, emails, hostnames, home folders) from a local list kept outside the repo
  - fix anything it finds
  - follow the user's commit-message conventions
- **Mark AI-written work.** A commit made with an AI agent says so, naming the model (for example a `Co-Authored-By:` trailer), so it is always clear which changes an AI wrote.
- **No secrets anywhere.** Keys, tokens and passwords never go in code, config, logs, docs, tests or chat. They come from the environment or a secret store, and example config files hold placeholders.
- **Careful with what goes to an AI.** Secrets, other people's personal data and private material don't go into prompts, pasted logs or examples given to an AI tool. Use placeholders or made-up data that has the same shape.
- **No elevated rights without the user.** If something needs administrator or root rights, give the exact command and let the user run it.
- **Ask before fetching** anything beyond the normal dependency downloads the build needs. That includes new tools, models and installers. The vulnerability databases `scripts/check.sh` reads count as normal downloads.
- **New remote repositories are private** unless the user says otherwise.
- **The user's machine and data are theirs:**
  - Don't stop or restart programs that may hold unsaved work.
  - Don't change system settings in tests.
  - Ask before deleting anything you didn't create in the current task.
  - Never type the user's passwords.

## 2. Starting a project

1. **Research first.** If the project matches or replaces an existing product, list that product's current features from its own docs and write them into `docs/features.md` as the checklist.
2. **Plan before building.** Show the components, what each one owns, the build order and what "done" means. Get a yes before writing large amounts of code.
3. **Keep names in one place.** The display name, command, package and app identifiers, folders and environment variables are defined once. A rename then touches one file plus the docs. When the user renames something, rename it everywhere.
4. **Use original branding.** Use your own names, icons and artwork, never another company's, even when matching its features.

## 3. Structure

- **Split by responsibility into components** (crates, packages, modules, services):
  - Core logic lives in components with no UI, no I/O framework and no platform calls, so it can be tested in isolation.
  - Platform and UI code sits at the edge and calls the core.
- **Dependencies point inward.** The entry point depends on the components and the components depend on the core. There are no cycles, and no component reaches into another's internals.
- **The architecture you designed is the one you built.** `docs/architecture.md` declares every component in a table: its name, the paths it owns, what it owns, and the components it depends on. Every source file belongs to a component, and the code uses only the dependencies the table declares. When the design changes, the table changes in the same change. AI agents optimise for the task in front of them, so this is where their mistakes cost most.
- **No large files.** Every source file has at most **450 lines**. Split a file by responsibility before it gets there.
- **Required project files:**
  - `AGENTS.md` (with `CLAUDE.md` pointing to it)
  - `README.md`
  - `CHANGELOG.md`
  - `docs/architecture.md`
  - `docs/features.md`
  - `docs/STANDARD.md`
  - `scripts/check.sh`, and `scripts/loop-check.sh` for the per-edit checks
  - `scripts/checks/<part>.sh` (each language's format, lint, test and audit commands)
  - `scripts/quality.py`, with `scripts/quality_strip.py`, `scripts/quality_braces.py`, `scripts/quality_rust.py`, `scripts/quality_python.py` and `scripts/quality_changed.py`
  - `scripts/baseline.py`, and `scripts/quality-baseline.json` in a project that adopted the standard late
  - `scripts/changes.py` (what changed since the last commit, for the per-edit checks)
  - `scripts/licences.py` and `scripts/licences_names.py`
  - `scripts/changelog.py`
  - `scripts/rule_changes.py` and `scripts/rule_changes_packages.py`
  - `scripts/trend.py`, and `docs/quality-trend.md` from the first release on
  - `scripts/architecture.py` and `scripts/architecture_imports.py`
  - `scripts/agent-check.sh`, run after every edit (`.claude/settings.json` wires it up for Claude Code)
  - `scripts/scan-personal.sh`
- **External programs are optional.** If a helper program is missing, the feature that needs it is turned off with a clear message, and the app never crashes. The README lists every helper and what needs it.
- **Strictest compiler or interpreter settings the language offers**: all warnings, warnings as errors in the checks, and unsafe or unchecked features off unless the docs say why.

## 4. Docs an agent can work from: DOX

Use [agent0ai/dox](https://github.com/agent0ai/dox), a hierarchy of `AGENTS.md` files that work as binding contracts for their folders.

- **Root `AGENTS.md`**: the DOX framework, then **User Preferences**, then the **Child DOX Index**. Every lasting rule the user gives is recorded in User Preferences when it is given.
- **Child `AGENTS.md`**: one per component, and one per folder with its own rules. Each uses the sections Purpose, Ownership, Local Contracts, Work Guidance, Verification and Child DOX Index.
- **Ownership** names every file and what it holds. Adding, moving or splitting a file updates that list in the same change.
- **Other docs:**
  - `README.md`: what it is, how to install it, how to use it, and its helper programs.
  - `docs/architecture.md`: the Components table (name, paths, what it owns, what it depends on), the main flows step by step, and the **decisions** that shaped them (what was chosen, over what, and why), so the reasons outlive the conversation they were made in.
  - `docs/features.md`: the checklist, marking each item done, partial, missing or won't do, with a reason where needed.
- **`CHANGELOG.md`** follows [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/):
  - It's written for people: what a user would notice, in their words. It's not a commit log.
  - `## [Unreleased]` comes first and collects changes as they're made. Each change sits under one of `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed` or `Security`, each type once per release.
  - Releases run newest first as `## [1.2.3] - YYYY-MM-DD`, with versions following [Semantic Versioning](https://semver.org/spec/v2.0.0.html). A pulled release stays listed, marked ` [YANKED]`.
  - Deprecations, removals and breaking changes are always listed, so users can see what will break before they upgrade.
  - Releasing (only when the user asks): move the Unreleased entries into a new version section dated today, bump the version where the project defines it, record the quality trend (`scripts/trend.py --record 1.2.3`), and tag it `v1.2.3`. Once the project has a remote, link each version heading to its comparison at the bottom of the file.
  - Fixing the changelog is fine: add a missed release or a forgotten breaking change.
- **Every change ends with a DOX pass.** Update every doc the change affects. Delete stale text; don't explain it.
- **Every task ends with an explanation the user can follow.** In plain words: what changed, why, how it fits the design, and what was not checked. Code that passes every check but that nobody can explain is still debt: the docs and this account are what let the user review, steer and take over the work.

## 5. Quality gates

`scripts/check.sh` runs these in order. A change is not done until it prints `All checks passed.` (`--offline` skips only the vulnerability lookup, and says so.)

1. **Formatting**, with the language's standard formatter, in check mode.
2. **File length:** no source file over 450 lines (`scripts/baseline.py long-files`).
3. **Maintainability.** `scripts/quality.py` applies SIG's published 4-star limits (from *Building Maintainable Software*) to production code only. Tests, examples, vendored and generated code, and `scripts/` are left out.

   | Measure | Limit on the share of code in functions with… |
   |---|---|
   | Unit size (lines of code) | > 60: 6.9% · > 30: 22.3% · > 15: 43.7% |
   | Unit complexity (McCabe) | > 25: 1.5% · > 10: 10% · > 5: 25.2% |
   | Unit interfacing (parameters) | ≥ 7: 0.7% · ≥ 5: 2.7% · ≥ 3: 13.8% |
   | Duplication (repeated 6-line blocks) | 4.6% of all code |

   `quality.py` measures Rust, Python, JavaScript, TypeScript, Svelte, Vue, C, C++, Java, C# and Go itself. For other languages it uses [lizard](https://github.com/terryyin/lizard), if it is installed. If a language can't be measured, or a file can't be read or parsed, the gate fails rather than passing unmeasured code. It leaves out generated code, git-ignored files, and `scripts/`, `docs/` and build output (`target/`, `dist/`, `build/` and the like) only at the project root or a package root, so a source folder named `build` deeper down is still measured. It approximates SIG's Sigrid tool; it is not Sigrid. Sigrid also rates architecture, which section 3 covers.
4. **Architecture.** `scripts/architecture.py` reads each file's imports and fails on:
   - a source file that belongs to no component
   - a use between components that the table doesn't declare (it names the import)
   - a dependency cycle
   - a table entry naming a path or component that doesn't exist

   It reads imports in Rust, Python, Java, PowerShell, C# (`using` a namespace of another project), JavaScript, TypeScript, Svelte, Vue and GJS (relative imports, and the `paths` aliases in the nearest folder's `tsconfig*.json` or `jsconfig.json`), Go (against the nearest `go.mod`, so a module in a subfolder works), C and C++, and names any other language it couldn't read. SIG's architecture model also scores coupling, cohesion, data access and change history, but publishes no thresholds, so those are left to review; the report lists each component's uses for that.
5. **Changelog.** `scripts/changelog.py` checks `CHANGELOG.md`'s layout: Unreleased first, release headings and dates, newest first, only the six change types, and a link for every section once there are any. It can't tell whether a change was left out; the definition of done covers that.
6. **Lint**, with warnings as errors, including the language's security rules where its linter has them.
7. **Tests.**
8. **Dependencies.** Every dependency's licence is on the allowed list (`scripts/licences.py`: permissive licences by default; a project adds others in `scripts/licences-allow.txt`, each with a reason). No dependency has a known vulnerability, checked with the language's own auditor (`cargo audit`, `pip-audit`, `npm audit`). A vulnerability that can't be fixed yet is ignored only by its advisory id, with a reason, in that part's checks file. Fix a critical one within days, not at the next release: published vulnerabilities are now exploited within a day or so.

### Dependencies are a trust decision

Every package is code from a stranger that runs with the user's rights, at install time as well as at run time. Supply-chain attacks go through exactly this: in March 2026 a hijacked maintainer account published two Axios versions whose new dependency ran an install script that stole cloud keys, SSH keys and tokens, and the first machine was infected 89 seconds after release. Projects that installed only exact, locked versions were untouched. So:

- **A new package needs the user's OK,** like any loosened rule: say what it is for, who maintains it, and why the standard library or code already in the project won't do. `scripts/rule_changes.py` lists every new package in `Cargo.toml`, `package.json`, `pyproject.toml`, `requirements*.txt`, `Directory.Packages.props`, `*.csproj`, `go.mod`, `gradle/libs.versions.toml`, `*.gradle.kts`, PowerShell module manifests (`*.psd1`), the base images in a `Dockerfile` (also `Dockerfile.*`, `*.Dockerfile`, `Containerfile` and `COPY --from`), images in a `compose.yaml`, and new package sources: `go.mod` `replace`, Cargo `[patch]`, and package indexes in `requirements*.txt`. Prefer a few well-known packages to many small ones.
- **Lockfiles are committed** (`Cargo.lock`, `package-lock.json`, each .NET project's `packages.lock.json`, `go.sum`, each Gradle project's `gradle.lockfile`), and the checks fail without them. Checks and builds use exactly what is locked: `cargo … --locked`, `dotnet restore --locked-mode`, Go with `-mod=readonly`, Gradle with strict dependency locking, PowerShell modules pinned with `RequiredVersion` in the manifest (PowerShell has no lockfile), and `npm ci` rather than `npm install` on a fresh checkout.
- **Exact versions.** npm packages are recorded with exact versions (`save-exact`), Python's runtime dependencies use `==`, and .NET package versions are exact ranges (`[1.2.3]`) in `Directory.Packages.props`, the only place versions are written. Update deliberately, one package at a time, reading what changed, never by a blanket `npm update`.
- **npm, in each project's `.npmrc`:** dependency install scripts fail the install unless approved (`strict-allow-scripts`); a version must have been published at least 7 days ago (`min-release-age=7`), which is longer than poisoned releases usually last; and no dependencies straight from git. Approving an install script (`npm approve-scripts`) is a loosened rule. To install a security fix sooner, use `--min-release-age=0` for that one install and say so.
- **Never paste install commands from a web page, issue or package README** without the user seeing them first.

### Watching the trend

Passing the checks says the code is inside the limits; the trend says which way it is moving. Architectural debt builds up one reasonable-looking change at a time, so a measure creeping towards its limit, or one component growing to dominate the code, matters before any check fails.

- Each release adds a row to `docs/quality-trend.md` with `scripts/trend.py --record VERSION`: the lowest band of each 4-star measure, duplication, how many measures are over, and the architecture (components, uses between them, the largest component's share, problems).
- `scripts/trend.py` on its own compares the code now with the last row and marks what got worse. Run it before a release and mention any worsening to the user.
- Across many projects, the starter's `portfolio.py PARENT` measures every project with the same scripts and ranks them by how far over the limits they are and how often they change. Code that is both poor and busy costs the most, so fix it first; a poor project nobody touches can usually wait.

### Loosening a rule

Every check has a legitimate way to let something through. An agent stuck on a failing check must never take one of those ways just to make the check pass. Loosening a rule needs the user's OK first, and the reason is recorded: in the commit message, beside the entry itself (a comment in an allow list), and under Decisions in `docs/architecture.md` for a new dependency. Loosening means any of:

- a dependency added to a component's Depends on
- a new third-party package, or an npm install script approved in `allowScripts`
- recording the baseline again (`scripts/quality-baseline.json`)
- a change to the checks: `scripts/`, the per-edit hook, `licences-allow.txt`, `quality-exclude.txt`, an ignored vulnerability
- a change to lint, format or type-check settings, including a checker's ignore file (`.prettierignore` and the like), `.cargo/` flags, any Gradle build file, and warning settings in MSBuild files
- a suppression in code (`#[allow(...)]`, `# noqa`, `eslint-disable`, `@ts-ignore` and the like)

`scripts/check.sh` ends by listing every such change since the last commit (`scripts/rule_changes.py`), and its last line says when some are waiting for the user's OK.

### Checking in the loop

Checks that run only at the end let mistakes pile up. Checks the agent gets back the moment it writes the code get them fixed while the code is fresh, and cost fewer tokens than reworking it later.

- After every file edit, `scripts/agent-check.sh` runs `scripts/check.sh --loop` and hands any failure back to the agent. The starter wires this up for Claude Code in `.claude/settings.json`. With another agent tool, hook it up the same way, or run `scripts/check.sh --loop` after each file.
- `--loop` (`scripts/loop-check.sh`) looks only at what changed since the last commit, so it stays well under a second and reports the agent's own work rather than old problems:
  - changed source files over 450 lines
  - changed functions over the hard caps (30 lines, 10 branch points, 4 parameters; `scripts/quality_changed.py`)
  - new imports the architecture table doesn't allow (`scripts/architecture.py --changed`)
  - `CHANGELOG.md`'s format, if it changed
  - each part's fast linter on the changed files, security rules included (`lint_files` in `scripts/checks/<part>.sh`)
- It ratchets: a new function must meet the caps; a function that was already over may be changed but not made worse (longer, more branches or more parameters); one that was already over and didn't get worse, or a file that was already over 450 lines, is a note, not a failure. When a change makes an old function worse, move the new logic into a new, small function.
- Run the full `scripts/check.sh` before calling a task done, and whenever lint or tests could have changed.

### Adopting the standard in an existing project

A project that predates the standard is usually over the limits, and fixing everything first is rarely worth it. Fix what you touch instead:

1. Run the starter's `adopt.py PROJECT --with ADD-ONS`. It adds the standard's tools, checks, docs and per-edit hook, never loses one of the project's own files (a file of the same name that isn't one of the starter's versions is kept and listed), and lists what is left to do by hand, including what it found the checks will need.
2. Write the Components table in `docs/architecture.md` from the code as it is, and record any use between components that ought not to be there under Decisions as debt to remove.
3. With the user's OK, run `scripts/baseline.py --record` and commit `scripts/quality-baseline.json`. From then on the full checks fail only where the code got worse: a 4-star measure rising above its recorded share, or a new file over 450 lines.
4. New and changed code meets the standard in full, through the per-edit checks.
5. Pay debt down where it costs most: code that changes often, matters to the user and has weak tests, and especially code the next planned change has to touch (`portfolio.py` ranks projects; `scripts/quality.py --list` names the functions). Code nobody touches can stay as it is. Record the baseline again only when the numbers have improved, so the gains stay locked in.

### Writing code that passes the first time

Fixing code afterwards costs far more than writing it this way to begin with:

- **Functions:** aim for 15 lines or fewer, 5 branch points or fewer, and 2 parameters or fewer. Never go over 30 lines, 10 branch points or 4 parameters.
- **Inline callbacks and lambdas count toward the function that holds them.** Event handlers call named functions; they never hold the logic themselves.
- **UI building:** one small builder function per section. A window constructor only assembles the parts.
- **Several related arguments** become a small struct or object, or a method on a context.
- **Long `match`, `switch` or `if` chains over a fixed set** become a table or a method per variant.
- **Nested conditions** become early returns and named predicates.
- **Decisions** (geometry, state changes, formatting, parsing) live in plain functions with unit tests, not in UI callbacks.
- **Before importing from another component,** check its row in `docs/architecture.md`. If the design doesn't allow the use, move the shared part inward instead of adding the dependency, or ask.
- `scripts/quality.py --list` names every function over a limit.

## 6. Testing

- **Unit tests** cover all core logic, and every helper pulled out of UI or platform code.
- **Test isolation.** One environment variable, `<APP>_CONFIG_DIR` set to an absolute scratch folder, turns a run into a test run. One function is the only place that checks it, and a relative or empty value counts as unset. In a test run:
  - Settings, cache and default output folders all live inside that folder.
  - The run uses a separate app identity, so it never talks to an installed copy.
  - Anything that changes the user's system (shortcuts, autostart, default apps, services) refuses to run.
- **Test it the way a user would.** Passing tests aren't enough for software with a UI or a device:
  - Run the test copy and use it.
  - Take screenshots or recordings, look at them, and check positions and output files.
  - Re-test every feature a change touched.
  - Report by name anything that was not checked.
- **Test files** go in a scratch folder, never in the user's real folders.

## 7. Installing and changing the user's system

- **Install with one command and no admin rights** where the platform allows: a per-user install script, package or bundle. After installing, check the app appears where users look for it (menu, launcher, PATH), and start it from there.
- **Never stop a running copy during an install.** Tell the user, or restart it only after checking it has no unsaved work.
- **Anything that takes over a system setting can be undone:**
  - an on/off command and a matching setting
  - the original value backed up once and never overwritten
  - commands quoted properly
  - refuses in test runs
- **Record platform pitfalls** you hit, and their fixes, in the nearest `AGENTS.md`, so the next agent doesn't rediscover them.

## 8. Working with several agents

1. **Snapshot first.** Commit if the user allows; otherwise archive the sources to a scratch folder.
2. **Write one brief file:** goal, limits, rules and report format. Each agent's prompt is "read the brief" plus its list of files.
3. **Give each agent a disjoint set of files.** An agent may add a single declaration line (such as `mod x;` or an import) to a parent it doesn't own, re-reading the file just before editing.
4. **Agents don't commit, don't install, and don't touch running copies.** They format and check only their own files. A temporary error in someone else's file is waited out, not fixed.
5. **Each report includes:**
   - before and after numbers
   - anything left over a limit, and why
   - any behaviour it was unsure about
6. **The lead then:**
   - fixes whatever crossed ownership lines
   - runs the full `scripts/check.sh`
   - tests the result by hand
   - checks surprises against the snapshot

## 9. Definition of done

- [ ] `scripts/check.sh` prints `All checks passed.`
- [ ] Every feature touched was used for real in a test run, and anything not checked is named
- [ ] DOX pass done: ownership lists, child indexes, README, architecture (with its decisions) and features are current
- [ ] `CHANGELOG.md`'s Unreleased section lists every change a user would notice
- [ ] The user has a plain-language account of what changed, why, and what was not checked
- [ ] Every loosened rule `scripts/check.sh` lists was approved by the user, with its reason recorded
- [ ] User preferences given during the work are recorded in `AGENTS.md`
- [ ] If installed: installed with the one-command install, checked where users find it, and a running copy restarted only if it had no unsaved work
- [ ] Test files removed from the user's folders, or listed for the user to decide
- [ ] Nothing committed unless asked; if asked, `scripts/scan-personal.sh` passed
