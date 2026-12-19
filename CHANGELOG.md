# Changelog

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
