---
name: show-me
description: Generate readable HTML reports for research, codebase investigations, and agent session reviews.
compatibility: Requires the showme CLI on PATH for collected evidence.
---

# Show Me

Run `showme update` to update the CLI and refresh existing user-level Show Me skills for all supported agents, even when the CLI is already current. Look in the agent's `.showme-backups` directory for previous copies of replaced files.

## Writing for fast scanning

Before presenting any text or data, decide what the reader needs to understand, compare, or act on. Choose the simplest format that makes that clear. When plain text is enough, use short, direct sentences and everyday words. Keep the context needed to understand the point.

Structure every report in layers: **5-second answer → visual proof → collapsed detail**.

- **Lead with the answer:** title + 1-sentence summary (≤ 25 words). Skip intros that restate the prompt.
- **No prose walls:** max 2 sentences (~45 words) per paragraph. Never repeat in prose what a chart, table, diagram, or diff already shows.
- **Pick the lightest format for each point:**
  - Verdict / headline numbers → `report-facts` (`<dl>`) or `metrics` (1 line each)
  - Comparisons / trends → chart or `data` (`compare`: 2 cols `[text, number]`, 3–12 rows; `trend`: 2 cols `[date YYYY-MM-DD, number]`, ≥ 3 rows)
  - Lookup / trade-offs → table (≤ 5 cols, ≤ 7 visible rows)
  - Flows / architecture → Mermaid `diagram` or `diagram-compare`
  - Takeaways / reasons → bullets with **bold 2–4 word lead-ins** (≤ 5 bullets, ≤ 18 words each)
  - Methodology, logs, raw JSON, tables > 7 rows → collapsed `<details>`
- **Don't duplicate:** don't restate `summary` in `session.task`, or copy `afterNote` into `git-diff.annotations`. Omit empty or filler sections.

## Research and investigations

1. Open [sample.html](references/reading/sample.html) and read [theme.css](references/reading/theme.css) before writing HTML. Copy `theme.css`, `layout.css`, `palette.css`, `logo.png`, and `fonts/` beside your report.
2. Write HTML directly using the sample's masthead, tight title/summary, and optional contents rail (long reports only). Follow the scanning rules above, keep prose at reading width, let charts/tables use available width, cite sources near claims, and label units, exact values, and missing data.
3. Open the report and check light and dark modes, a narrow viewport, and local assets. Return the answer and the HTML path. Keep the logo, stylesheets, and font directory with the HTML when sharing.

For research manifests, use `showme help article` and `showme help data`, then render with `showme render`.

## Session reviews

1. Run real checks with the CLI so results carry exit codes and logs:
   `showme verify --cmd "<command>" --name "<label>" --out .showme/checks.json --append`
2. For a single comparison or view, run `showme diff`, `showme image`, `showme video`, `showme audio`, `showme tree`, or `showme worktrees`.
3. For a session review, write `report.yaml` using the canonical `session` template (`showme schema` or `showme help <section>` for fields):
   - Include `session` (`verdict`, and only real `risks`, `gaps`, or a short `task` if it differs from `summary`).
   - Use `summary` for the 1-line outcome (≤ 25 words).
   - Add `metrics` (`better: lower|higher`) and `image-compare` / `video-compare` / `audio-compare` when measured or visually visible, following [references/evidence.md](references/evidence.md). If reading from stdout, run `showme skill show references/evidence.md`.
   - Add `diagram-compare` or `diagram` (Mermaid `architecture`, `sequence`, `data-flow`, `state`) for structural, API, or flow changes.
   - Add `acceptance-criteria` with short requirements linked to checks, diffs, sections, or files. Use `partial` or `gap` when incomplete.
   - Reference `.showme/checks.json` in `test-results` (`checksFile`).
   - Add `git-diff` with brief 1-line `annotations` explaining *why* key files changed.
4. Run `showme render report.yaml --open` (or `--no-open` headless). Return the generated `index.html` path and state any gaps. Use `showme view <index.html>` when the reviewer needs to open original files in their OS default app.
