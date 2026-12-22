# Changelog

## 0.8.2

- Refresh existing user-level Show Me skills for every supported agent when running `showme update`, even when the CLI is current. Back up any bundled files that are replaced.
- Tell agents to keep plain text short and choose how to present evidence based on what the reader needs to understand.

## 0.8.1

- Set up Tab completion during shell-script installs for Bash, Fish, and Zsh. Existing installs can enable completion with `showme completion --install`.
- Honor Bash's user completion directory and preserve paths with spaces in Bash completion.

## 0.8.0

- Added dynamic shell tab completion for bash, zsh, fish, and PowerShell via `showme completion [shell] [--install]` and `showme __complete` (completing commands, flags, git refs, skill agents, manifest sections, report paths, and file types).
- Added Antigravity agent skill support (`antigravity` / `agy`, installing globally to `~/.gemini/config/skills/show-me` and per-project to `.agents/skills/show-me`), flexible `showme skill --install` / `-i` syntax (including multi-agent installs and an interactive TTY multi-select picker), `showme skill status [--json]`, and `showme skill uninstall`.
- Added TrueColor terminal styling and modern terminal support (including Ghostty) with automatic color profile detection, `NO_COLOR`/`FORCE_COLOR`/`--color`/`--no-color` handling, OSC 8 clickable hyperlinks, and OSC 9;4 progress indicators while keeping piped/non-TTY output plain and script-safe.
- Added structured, color-coded progress spinners and command logs on stderr (controlled via `--quiet`/`-q` and `--verbose`/`-v`), the `showme refresh` alias for `hub`, colored HTTP request logs and graceful Ctrl+C shutdown in `showme view`, and step-by-step progress in `showme update`.
- Added `showme doctor [--json]`, `showme version --json`, grouped colorized `--help` with examples, short flags across subcommands, fuzzy "Did you mean...?" suggestions for typos, and live hub refresh (`r`) with color-coded verdict badges in `showme browse`.
- Updated `install.sh` and `install.ps1` to auto-refresh installed Antigravity skills on upgrade.

## 0.7.0

- Added scannability rules and format-selection budgets to the `show-me` skill so reports lead with a short answer, favor visuals over prose, and hide secondary detail in disclosures.
- Trimmed the research `sample.html` to model tighter layouts with collapsed methodology and history.
- Documented `data` auto-chart shape rules (`compare` and `trend`) in `showme help data`.
- Reordered session review sections so metrics, media comparisons, and diagrams appear before context, acceptance criteria, checks, and diffs.
- Renamed the default `article` section title from `Overview` to `Context` to avoid duplicating the verdict strip heading.
- Removed duplicate file rationales inside expanded diff bodies, collapsed diff folders with more than 5 files by default, and collapsed section source citations into `Sources (N)` disclosures.
- Switched headings and table headers to semibold `Inter` while keeping `OpenMono` for code, metrics, paths, and labels, and tightened hero/section spacing.

## 0.6.0

- Use a shared report layout with a contents rail, a session overview, and responsive light and dark themes.
- Write research directly in HTML with the bundled reading theme and sample. Existing research manifests with articles, data tables, charts, and citations still render.
- Find command arguments and flags in the expanded CLI help.
- Group embedded manifest and report assets under `internal/` and keep the Bun compatibility implementation with its tests.

## 0.5.0

- Write research reports with ordered findings, cited web and repository sources, and typed data tables. Eligible comparisons and dated series include offline charts.
- Record acceptance criteria and link them to checks, diffs, and other report evidence.
- Open local reports with `showme view` to launch original evidence in the system’s default apps.
- Give report content more room by removing the Report details sidebar. Generation and Git metadata remain in each report’s `metadata.json`.
- Browse reports in an interactive terminal with `showme browse`, or list them as JSON with `showme browse --json`.
- Print the bundled agent skill and its evidence guide with `showme skill show`.
- Install the latest stable GitHub release in place with `showme update`. The updater verifies the checksum and version before replacing the executable.

## 0.4.0

- Collapse Contents and Report details independently to give the report more room.
- Improve Mermaid diagram contrast in light and dark themes. Wide diagrams keep readable labels at the default zoom and can fit to the panel on demand.
- Keep diagram controls visible in fullscreen and preserve the selected zoom.
- Add `showme version` and improve upgrades for existing user-local installs.
- Install the bundled skill with `showme skill install <agent>` and refresh existing user-level skills during upgrades.

## 0.3.0

- Ship standalone Go executables for Linux, macOS, and Windows on x64 and ARM64.
- Render Mermaid and changes offline with embedded QuickJS.
- Publish reports and update the hub under a lock. Existing reports, manifests, checks, and Codex skill files remain usable.

## 0.2.0

- Added Windows x64 and ARM64 builds with PowerShell and Git Bash installers.
- Packaged downloads as ZIP files on Windows and tarballs on Linux and macOS.
- Refreshed report branding, example screenshots, and the demo.
