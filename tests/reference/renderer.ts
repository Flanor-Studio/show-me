import { readFileSync, statSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import reportCss from "../../internal/web/report.css" with { type: "text" };
import reportJs from "../../internal/web/report.js" with { type: "text" };
import { renderResearchCitations, renderResearchData } from "./research.ts";
import diff2htmlCss from "../../internal/web/vendor/diff2html.min.css" with { type: "text" };
import diff2htmlLicense from "../../internal/web/vendor/diff2html-LICENSE.md" with { type: "text" };
import readingLayout from "../../skills/show-me/references/reading/layout.css" with { type: "text" };
import readingPalette from "../../skills/show-me/references/reading/palette.css" with { type: "text" };
import interWoff2 from "../../skills/show-me/references/reading/fonts/inter.woff2" with { type: "file" };
import openMonoWoff2 from "../../skills/show-me/references/reading/fonts/openmono-regular.woff2" with { type: "file" };
import openMonoBoldWoff2 from "../../skills/show-me/references/reading/fonts/openmono-bold.woff2" with { type: "file" };
import interLicense from "../../skills/show-me/references/reading/fonts/inter-LICENSE.txt" with { type: "text" };
import openMonoLicense from "../../skills/show-me/references/reading/fonts/openmono-LICENSE.txt" with { type: "text" };
import logoFile from "../../skills/show-me/references/reading/logo.png" with { type: "file" };
import {
  changedFileTree,
  diffAnchor,
  inlinePatch,
  checksList,
  diagramBlock,
  diagramCompareBlock,
  escape,
  executiveHeader,
  mediaCompare,
  metricsTable,
  sectionTitles,
  sourceLink,
  table,
  treeMarkup,
  type ReportStats,
} from "./components.ts";
import type { DiffFileEntry, HubReportEntry, fileTree, gitContext, gitDiff, worktrees } from "./collectors.ts";
import type { Manifest, Section, SessionMeta, TestItem } from "./schema.ts";

type GitDiff = ReturnType<typeof gitDiff>;
type MediaSection = Extract<Section, { type: "image-compare" | "video-compare" | "audio-compare" }>;
type Dim = { width: number; height: number } | null;

export type ResolvedMediaSection = MediaSection & {
  beforePath?: string;
  afterPath?: string;
  beforeDimensions?: Dim;
  afterDimensions?: Dim;
};

export type ResolvedDiagramSection = Extract<Section, { type: "diagram" }> & {
  sourceText: string;
};

export type ResolvedDiagramCompareSection = Omit<Extract<Section, { type: "diagram-compare" }>, "before" | "after"> & {
  before?: { format: "mermaid" | "svg"; sourceText: string; note?: string; path?: string };
  after?: { format: "mermaid" | "svg"; sourceText: string; note?: string; path?: string };
};

export type ResolvedTestResultsSection = Extract<Section, { type: "test-results" }> & {
  resolvedItems: (TestItem & { logAsset?: string })[];
};

export type ResolvedDiffFile = Omit<DiffFileEntry, "patch"> & { asset?: string };

type CriterionSection = Extract<Section, { type: "acceptance-criteria" }>;
export type ResolvedSection =
  | CriterionSection
  | ResolvedMediaSection
  | ResolvedDiagramSection
  | ResolvedDiagramCompareSection
  | ResolvedTestResultsSection
  | Extract<Section, { type: "article" | "data" | "metrics" }>
  | (Extract<Section, { type: "git-diff" }> & {
    revision: GitDiff["revision"];
    untracked: GitDiff["untracked"];
    groups: { label: string; files: ResolvedDiffFile[] }[];
  })
  | (Extract<Section, { type: "file-tree" }> & ReturnType<typeof fileTree>)
  | (Extract<Section, { type: "worktrees" }> & { items: ReturnType<typeof worktrees> });

export type Report = {
  title: string;
  summary?: string;
  template: "session" | "custom";
  session?: SessionMeta;
  sources?: Manifest["sources"];
  sections: ResolvedSection[];
  metadata: {
    title: string;
    summary?: string;
    createdAt: string;
    rendererVersion: string;
    git: ReturnType<typeof gitContext>;
    session?: SessionMeta;
    stats?: ReportStats;
    assets: { path: string; sha256: string; bytes: number; mime: string }[];
  };
};

type Assets = { url: (path: string) => string; read: (path: string) => string };

const sessionOrder: Record<Section["type"], number> = {
  metrics: 1,
  "image-compare": 2,
  "video-compare": 2,
  "audio-compare": 2,
  diagram: 3,
  "diagram-compare": 3,
  data: 4,
  article: 5,
  "acceptance-criteria": 6,
  "test-results": 7,
  "git-diff": 8,
  "file-tree": 9,
  worktrees: 10,
};

export function computeReportStats(sections: ResolvedSection[], session?: SessionMeta): ReportStats {
  let filesChanged = 0;
  let additions = 0;
  let deletions = 0;
  let untrackedCount = 0;
  let checksPassed = 0;
  let checksFailed = 0;
  let checksSkipped = 0;
  let checksCollected = 0;
  let metricsImproved = 0;
  let metricsRegressed = 0;

  for (const section of sections) {
    if (section.type === "git-diff") {
      untrackedCount += section.untracked.length;
      for (const group of section.groups) {
        filesChanged += group.files.length;
        for (const file of group.files) {
          additions += file.additions ?? 0;
          deletions += file.deletions ?? 0;
        }
      }
    } else if (section.type === "test-results") {
      for (const item of section.resolvedItems) {
        if (item.status === "passed") checksPassed++;
        else if (item.status === "failed") checksFailed++;
        else checksSkipped++;
        if (item.source === "collected") checksCollected++;
      }
    } else if (section.type === "metrics") {
      for (const item of section.items) {
        const delta = item.after - item.before;
        if (delta === 0 || item.better === "neutral") continue;
        const improved = item.better === "lower" ? delta < 0 : delta > 0;
        if (improved) metricsImproved++;
        else metricsRegressed++;
      }
    }
  }

  let verdict: ReportStats["verdict"] = session?.verdict ?? "unverified";
  if (checksFailed > 0) {
    verdict = "failed";
  } else if (!session?.verdict) {
    if (checksPassed > 0 && checksSkipped === 0) verdict = "verified";
    else if (checksPassed > 0) verdict = "partial";
  }

  return {
    verdict,
    filesChanged,
    additions,
    deletions,
    untrackedCount,
    checksPassed,
    checksFailed,
    checksSkipped,
    checksCollected,
    metricsImproved,
    metricsRegressed,
  };
}

function renderArticle(section: Extract<Section, { type: "article" }>) {
  const paragraphs = (section.paragraphs ?? []).map((p) => `<p>${escape(p)}</p>`).join("");
  const bullets = section.bullets?.length
    ? `<ul class="summary-bullets">${section.bullets.map((b) => `<li>${escape(b)}</li>`).join("")}</ul>`
    : "";
  const steps = section.steps ? `<ol>${section.steps.map((step) => `<li>${escape(step)}</li>`).join("")}</ol>` : "";
  const callouts = (section.callouts ?? []).map((c) => {
    const label = c.kind[0].toUpperCase() + c.kind.slice(1);
    return `<div class="callout callout-${escape(c.kind)}"><strong>${escape(label)}</strong> ${escape(c.text)}</div>`;
  }).join("");
  return `${paragraphs}${bullets}${steps}${callouts}`;
}

type Entry = { id: string; title: string; section: ResolvedSection };

function evidenceTarget(ref: NonNullable<CriterionSection["items"][number]["evidence"]>[number], entries: Entry[], assets: Assets) {
  const matches = entries.filter(({ title }) => title === ref.section);
  if (matches.length !== 1) return "";
  const { id, section } = matches[0];
  if (ref.check) {
    if (section.type !== "test-results") return "";
    const indexes = section.resolvedItems.flatMap((item, index) => item.name === ref.check ? [index + 1] : []);
    return indexes.length === 1 ? `${id}-check-${indexes[0]}` : "";
  }
  if (ref.file) {
    if (section.type !== "git-diff") return "";
    const files = section.groups.flatMap((group) => group.files)
      .concat(section.untracked.map((path) => ({ path } as ResolvedDiffFile)))
      .filter((file) => file.path === ref.file && (!ref.hunk || (file.asset &&
        inlinePatch(assets.read(file.asset)).split("\n").filter((line) => /^@@ .* @@/.test(line)).length >= ref.hunk)));
    if (files.length !== 1) return "";
    return diffAnchor(id, files[0]) + (ref.hunk ? `-hunk-${ref.hunk}` : "");
  }
  return id;
}

function renderCriteria(section: CriterionSection, entries: Entry[], assets: Assets, source: (path?: string) => string, localFile: (path: string) => boolean) {
  const rows = section.items.map((row) => {
    let status = row.status;
    let available = 0;
    const evidence = (row.evidence ?? []).map((ref) => {
      const url = source(ref.path);
      const target = ref.section && evidenceTarget(ref, entries, assets);
      const local = ref.path && localFile(ref.path);
      if (url || target || local) available++;
      if (url) return `<li>${sourceLink(url, ref.label)}</li>`;
      if (target) return `<li><a href="#${target}">${escape(ref.label)}</a></li>`;
      return `<li>${escape(ref.label)} <small>(${local ? "Local file" : "Unavailable"})</small></li>`;
    });
    if (status === "met" && !available) status = "gap";
    else if (status === "met" && available < evidence.length) status = "partial";
    return `<tr><th scope="row">${escape(row.requirement)}</th><td>${status[0].toUpperCase() + status.slice(1)}${row.note ? `<p>${escape(row.note)}</p>` : ""}</td>
      <td>${evidence.length ? `<ul class="criteria-evidence">${evidence.join("")}</ul>` : "—"}</td></tr>`;
  }).join("");
  return `<div class="table-scroll" tabindex="0"><table>
    <thead><tr><th scope="col">Requirement</th><th scope="col">Status</th><th scope="col">Evidence</th></tr></thead><tbody>${rows}</tbody>
  </table></div>`;
}

function renderSection(section: Exclude<ResolvedSection, CriterionSection>, id: string, assets: Assets, source: (path?: string) => string, base: string, worktree?: string): string {

  switch (section.type) {
    case "image-compare":
    case "audio-compare":
    case "video-compare": {
      const kind = section.type === "image-compare" ? "image" : section.type === "audio-compare" ? "audio" : "video";
      return mediaCompare(kind, [
        {
          label: "Before",
          src: section.before && assets.url(section.before),
          sourceUrl: source(section.beforePath),
          note: section.beforeNote,
          capturedAt: section.beforeCapturedAt,
          dimensions: section.beforeDimensions,
        },
        {
          label: "After",
          src: section.after && assets.url(section.after),
          sourceUrl: source(section.afterPath),
          note: section.afterNote,
          capturedAt: section.afterCapturedAt,
          dimensions: section.afterDimensions,
        },
      ], id, section.area);
    }
    case "article":
      return renderArticle(section);
    case "data":
      return renderResearchData(section);
    case "diagram":
      return diagramBlock(section.kind, section.format, section.sourceText, section.note, source(section.code ? undefined : section.path));
    case "diagram-compare":
      return diagramCompareBlock(
        section.kind,
        [
          { label: "Before", format: section.before?.format, sourceText: section.before?.sourceText, note: section.before?.note, sourceUrl: source(section.before?.path) },
          { label: "After", format: section.after?.format, sourceText: section.after?.sourceText, note: section.after?.note, sourceUrl: source(section.after?.path) },
        ],
        section.summary,
      );
    case "git-diff": {
      const resolvedGroups = section.groups.map(({ label, files }) => ({
        label,
        files: files.map((file) => ({
          ...file,
          patchText: file.asset ? assets.read(file.asset) : "",
          assetUrl: file.asset ? assets.url(file.asset) : "",
        })),
      }));
      return changedFileTree(id, resolvedGroups, section.untracked, section.layout, section.annotations, (path) => source(worktree && join(worktree, path)));
    }
    case "file-tree":
      return `<p>Directory <code>${escape(section.path)}</code> · Depth ${section.depth}</p>${section.truncated
        ? "<p>Showing the first 4,000 entries.</p>" : ""}${section.nodes.length
        ? `<div data-tree><label class="toolbar" hidden data-enhance>Filter files <input type="search"></label>
          <p role="status" hidden>No matching paths.</p>${treeMarkup(section.nodes, resolve(base, section.path), source)}</div>` : "<p>No entries.</p>"}`;
    case "worktrees":
      return table(["Worktree", "Branch", "Commit", "Changes", "State"], section.items.map((item) =>
        [item.path, item.branch, item.commit?.slice(0, 12) ?? "—", item.changes ?? "—", item.state ?? "—"]));
    case "metrics":
      return metricsTable(section.items);
    case "test-results":
      const artifact = sourceLink(source(section.checksFile), "Open checks file");
      return (artifact ? `<p>${artifact}</p>` : "") + checksList(section.resolvedItems.map((item) => ({
        ...item,
        logUrl: item.logAsset ? assets.url(item.logAsset) : undefined,
        sourceUrl: source(item.logFile),
      })), id);
  }
}

const toData = (file: string, mime: string) => `data:${mime};base64,${readFileSync(file).toString("base64")}`;
const logo = toData(resolve(import.meta.dir, logoFile), "image/png");
const fonts = [
  { family: "Inter", file: interWoff2, weight: "100 900" },
  { family: "OpenMono", file: openMonoWoff2, weight: "400" },
  { family: "OpenMono", file: openMonoBoldWoff2, weight: "700" },
].map(({ family, file, weight }) =>
  `@font-face { font-family: "${family}"; src: url("${toData(resolve(import.meta.dir, file), "font/woff2")}") format("woff2"); font-weight: ${weight}; font-display: swap; }`).join("\n");
const css = [fonts, diff2htmlCss, readingPalette, readingLayout, reportCss].join("\n");
const notices = [diff2htmlLicense, interLicense, openMonoLicense].join("\n").replaceAll("--", "&#45;&#45;");
const scriptHash = createHash("sha256").update(reportJs).digest("base64");

function documentShell(title: string, body: string, homeHref = "#report") {
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'sha256-${scriptHash}'; style-src 'unsafe-inline'; img-src 'self' data: file:; media-src 'self' data: file:; font-src data:; connect-src 'self'; base-uri 'none'; form-action 'none'; object-src 'none'">
<title>${escape(title)} · Show Me</title>
<!-- Bundled asset notices
${notices}
-->
<style>${css}</style>
</head>
<body>
<a class="skip" href="#report">Skip to report</a>
<header class="masthead"><div><a class="wordmark" href="${escape(homeHref)}" aria-label="Show Me"><img src="${logo}" alt="" width="98" height="18"></a>
  <label data-enhance hidden>Theme <select data-theme-picker><option value="system">System</option>
    <option value="light">Light</option><option value="dark">Dark</option></select></label></div></header>
${body}
<script>${reportJs}</script>
</body>
</html>\n`;
}

export function renderReport(report: Report, directory: string, portable: boolean, base: string) {
  const files: Record<string, string> = {};
  const localFile = (path: string) => {
    try {
      return statSync(resolve(base, path)).isFile();
    } catch {
      return false;
    }
  };
  const source = (path?: string) => {
    if (portable || !path || !localFile(path)) return "";
    const absolute = resolve(base, path);
    const url = pathToFileURL(absolute).href.replace(/[()']/g, (char) => "%" + char.charCodeAt(0).toString(16));
    files[url] = absolute;
    return url;
  };

  const byPath = new Map(report.metadata.assets.map((asset) => [asset.path, asset]));
  const assets: Assets = {
    url: (path: string) => portable ? toData(`${directory}/${path}`, byPath.get(path)!.mime) : path,
    read: (path: string) => readFileSync(`${directory}/${path}`, "utf8"),
  };

  const ordered = report.template === "session"
    ? [...report.sections].sort((a, b) => sessionOrder[a.type] - sessionOrder[b.type])
    : report.sections;

  const entries = ordered.map((section, index) => ({
    id: `section-${index + 1}`,
    title: section.title ?? sectionTitles[section.type],
    section,
  }));
  const stats = computeReportStats(ordered, report.session);
  const checkTotal = stats.checksPassed + stats.checksFailed + stats.checksSkipped;
  const links = entries.map((entry) => `<li><a href="#${entry.id}">${escape(entry.title)}</a></li>`).join("");
  const changed = entries.flatMap(({ id, section }) => section.type === "git-diff"
    ? section.groups.flatMap(({ files }) => files
      .filter((file) => file.asset)
      .map(({ path, asset }) => `<li><a href="#${id}-${asset!.split("/")[1]}">${escape(path)}</a></li>`))
    : []);
  const htmlBody = entries.map(({ id, title, section }) => {
    const content = section.type === "acceptance-criteria"
      ? renderCriteria(section, entries, assets, source, localFile)
      : renderSection(section, id, assets, source, base, report.metadata.git?.worktree);
    const citations = "sourceRefs" in section
      ? renderResearchCitations(section.sourceRefs, report.sources, source, report.metadata.git?.worktree)
      : "";
    return `<section id="${id}"><h2 class="section-title">${escape(title)}</h2>${content}${citations}</section>`;
  }).join("\n");
  if (Object.keys(files).length) writeFileSync(join(directory, "sources.json"), JSON.stringify(files), { mode: 0o600 });

  const verdictHtml = report.template === "session" || report.session || checkTotal > 0 || stats.filesChanged > 0
    ? executiveHeader(report.session, stats)
    : "";
  const hubLink = portable ? "" : '<a class="report-back" href="../../index.html">← All session reports</a>';

  const body = `<main id="report" class="report-frame" tabindex="-1">
  <header class="report-intro">${hubLink}<h1>${escape(report.title)}</h1>${report.summary ? `<p>${escape(report.summary)}</p>` : ""}</header>
  <div class="report-layout">
    <aside class="contents sections"><details open data-preference="sections"><summary>Contents</summary>
      <nav aria-label="Report contents"><ul>${verdictHtml ? '<li><a href="#overview">Overview</a></li>' : ""}${links}</ul></nav>
      ${changed.length ? `<details class="changed-paths"><summary>Changed files (${changed.length})</summary><nav aria-label="Changed files">
        <ul>${changed.join("")}</ul></nav></details>` : ""}
    </details></aside>
    <article class="report-content">${verdictHtml}${htmlBody}</article>
  </div>
</main>`;

  return documentShell(report.title, body);
}

export function renderHub(entries: HubReportEntry[], rendererVersion: string) {
  const rows = entries.map((entry) => {
    const verdict = `<span class="badge verdict-${escape(entry.verdict)}">${escape(entry.verdict)}</span>`;
    const checks = entry.checksPassed + entry.checksFailed > 0
      ? `${entry.checksPassed} passed${entry.checksFailed ? ` · ${entry.checksFailed} failed` : ""}`
      : "—";
    const code = entry.filesChanged > 0
      ? `${entry.filesChanged} files (+${entry.additions}/-${entry.deletions})`
      : "—";
    const search = [entry.title, entry.summary, entry.branch, entry.verdict, entry.createdAt].filter(Boolean).join(" ").toLowerCase();
    return `<tr data-hub-row data-verdict="${escape(entry.verdict)}" data-search="${escape(search)}">
      <th scope="row"><a href="${escape(entry.href)}">${escape(entry.title)}</a>${entry.summary ? `<p class="hub-summary">${escape(entry.summary)}</p>` : ""}</th>
      <td>${verdict}</td>
      <td>${escape(checks)}</td>
      <td>${escape(code)}</td>
      <td><code>${escape(entry.branch ?? "—")}</code></td>
      <td><time datetime="${escape(entry.createdAt)}">${escape(entry.createdAt.slice(0, 19).replace("T", " "))}</time></td>
    </tr>`;
  }).join("");

  const body = `<div class="hub-shell">
  <main id="report" tabindex="-1">
    <header class="report-intro">
      <h1>Session Reports</h1>
      <p>${entries.length} generated ${entries.length === 1 ? "report" : "reports"} · Show Me ${escape(rendererVersion)}</p>
    </header>
    <div class="toolbar" data-enhance hidden>
      <label>Filter <input type="search" data-hub-filter placeholder="title, branch, verdict..."></label>
      <label>Verdict <select data-hub-verdict>
        <option value="">All</option>
        <option value="verified">Verified</option>
        <option value="partial">Partial</option>
        <option value="failed">Failed</option>
        <option value="blocked">Blocked</option>
        <option value="unverified">Unverified</option>
      </select></label>
    </div>
    ${entries.length
      ? `<div class="table-scroll" tabindex="0"><table>
          <thead><tr><th scope="col">Session</th><th scope="col">Verdict</th><th scope="col">Checks</th><th scope="col">Code</th><th scope="col">Branch</th><th scope="col">Generated</th></tr></thead>
          <tbody>${rows}</tbody>
        </table></div>`
      : "<p>No reports generated yet.</p>"}
  </main>
</div>`;

  return documentShell("Session Reports", body, "index.html");
}
