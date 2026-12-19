import { createHash } from "node:crypto";
import { join } from "node:path";
import { renderDiff } from "../../internal/web/diff.ts";
import { renderMermaid } from "../../internal/web/mermaid.ts";
import type { DiffFileEntry, TreeNode } from "./collectors.ts";
import type { SectionType, SessionMeta, TestItem } from "./schema.ts";

export const escape = (value: string | number) => String(value).replace(/[&<>"']/g, (character) =>
  ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[character]!);

export const sectionTitles = {
  article: "Context",
  data: "Data",
  "acceptance-criteria": "Acceptance criteria",
  "test-results": "Verification",
  metrics: "Measurements",
  "image-compare": "Image comparison",
  "video-compare": "Video comparison",
  "audio-compare": "Audio comparison",
  diagram: "Diagram",
  "diagram-compare": "Architecture & flow comparison",
  "git-diff": "Changed files",
  "file-tree": "File tree",
  worktrees: "Worktrees",
} satisfies Record<SectionType, string>;

const diagramLabels: Record<string, string> = {
  architecture: "Architecture",
  sequence: "Sequence",
  "data-flow": "Data flow",
  state: "State",
  class: "Class",
  er: "Entity relationship",
};

export function sourceLink(url: string | undefined, label = "Open original") {
  return url ? `<a href="${escape(url)}" data-source>${escape(label)}</a>` : "";
}

export type MediaSide = {
  label: string;
  src?: string;
  sourceUrl?: string;
  note?: string;
  capturedAt?: string;
  dimensions?: { width: number; height: number } | null;
};

export type ReportStats = {
  verdict: "verified" | "partial" | "failed" | "blocked" | "unverified";
  filesChanged: number;
  additions: number;
  deletions: number;
  untrackedCount: number;
  checksPassed: number;
  checksFailed: number;
  checksSkipped: number;
  checksCollected: number;
  metricsImproved: number;
  metricsRegressed: number;
};

export function executiveHeader(
  session: SessionMeta | undefined,
  stats: ReportStats,
) {
  const verdictLabel: Record<ReportStats["verdict"], string> = {
    verified: "Verified",
    partial: "Partial",
    failed: "Failed",
    blocked: "Blocked",
    unverified: "Unverified",
  };
  const fact = (label: string, value: string) => `<div><dt>${label}</dt><dd>${value}</dd></div>`;
  const facts = [fact("Verdict", `<span class="badge verdict-${stats.verdict}">${verdictLabel[stats.verdict]}</span>`)];
  if (stats.checksPassed + stats.checksFailed + stats.checksSkipped > 0) {
    const provenance = stats.checksCollected > 0 ? "Collected" : "Reported";
    const failed = stats.checksFailed ? ` · ${stats.checksFailed} failed` : "";
    const skipped = stats.checksSkipped ? ` · ${stats.checksSkipped} skipped` : "";
    facts.push(fact("Checks", `${stats.checksPassed} passed${failed}${skipped}<small>${provenance}</small>`));
  }
  if (stats.filesChanged > 0 || stats.untrackedCount > 0) {
    const untracked = stats.untrackedCount ? ` · ${stats.untrackedCount} untracked` : "";
    facts.push(fact("Code", `${stats.filesChanged} changed${untracked}<small>+${stats.additions} / -${stats.deletions} lines</small>`));
  }
  if (stats.metricsImproved + stats.metricsRegressed > 0) {
    facts.push(fact("Metrics", `${stats.metricsImproved} improved · ${stats.metricsRegressed} regressed`));
  }
  if (session?.agent || session?.model) {
    facts.push(fact("Agent", escape([session.agent, session.model].filter(Boolean).join(" / "))));
  }
  if (session?.durationMs !== undefined) {
    facts.push(fact("Duration", `${(session.durationMs / 1000).toFixed(1)}s`));
  }

  const taskLine = session?.task
    ? `<p class="session-task"><strong>Task</strong> ${escape(session.task)}</p>`
    : "";

  const callouts = [
    ...(session?.risks ?? []).map((text) => `<div class="callout callout-risk"><strong>Risk</strong> ${escape(text)}</div>`),
    ...(session?.gaps ?? []).map((text) => `<div class="callout callout-gap"><strong>Gap</strong> ${escape(text)}</div>`),
  ].join("");

  return `<section class="verdict-strip" id="overview" aria-labelledby="overview-title">
    <h2 class="section-title" id="overview-title">Overview</h2>
    ${taskLine}
    <dl class="report-facts">${facts.join("")}</dl>
    ${callouts ? `<div class="verdict-callouts">${callouts}</div>` : ""}
  </section>`;
}

export function mediaCompare(
  kind: "image" | "video" | "audio",
  sides: MediaSide[],
  id: string,
  area?: string,
) {
  const paired = sides.every((side) => side.src);
  const [before, after] = sides;
  const dimMismatch = kind === "image" && before?.dimensions && after?.dimensions
    && (before.dimensions.width !== after.dimensions.width || before.dimensions.height !== after.dimensions.height);

  const panels = sides.map(({ label, src, sourceUrl, note, capturedAt, dimensions }, index) => {
    const noteId = `${id}-note-${index}`;
    const dimBadge = dimensions ? ` <small class="dim-badge">${dimensions.width}×${dimensions.height}</small>` : "";
    const caption = `<figcaption id="${noteId}"><strong>${label}</strong>${dimBadge}${src
      ? ` <a href="${escape(src)}" download>Download</a>` : ""}${sourceUrl ? " " + sourceLink(sourceUrl) : ""}${note || !src
      ? `<p>${escape(note ?? "Capture unavailable.")}</p>` : ""}${capturedAt
      ? `<p>Captured <time datetime="${escape(capturedAt)}">${escape(capturedAt)}</time></p>` : ""}</figcaption>`;
    if (!src) return `<figure>${caption}</figure>`;
    const media = kind === "image"
      ? `<img src="${escape(src)}" alt="${escape(note ?? `${label} capture`)}">`
      : `<${kind} controls preload="metadata" src="${escape(src)}" aria-describedby="${noteId}"${kind === "video" ? " playsinline" : ""}></${kind}>`;
    return `<figure>${caption}${media}</figure>`;
  }).join("");

  const areaBanner = area ? `<p class="area-tag"><strong>Area of impact:</strong> ${escape(area)}</p>` : "";
  const mismatchWarning = dimMismatch
    ? `<div class="callout callout-risk"><strong>Alignment notice</strong> Before (${before.dimensions!.width}×${before.dimensions!.height}) and After (${after.dimensions!.width}×${after.dimensions!.height}) resolutions differ; swipe, overlay, and difference modes may misalign.</div>`
    : "";

  let controls = "";
  if (kind === "image") {
    controls = `<div class="toolbar" data-enhance hidden>
      ${paired ? `<label>View <select data-image-mode>
        <option value="side">Side by side</option><option value="swipe">Swipe</option>
        <option value="overlay">Overlay</option><option value="difference">Visual difference</option>
      </select></label>
      <label data-blend-label hidden>Divider <input data-blend type="range" min="0" max="100" value="50"></label>` : ""}
      <label>Zoom <input data-zoom type="range" min="100" max="300" value="100" step="10"></label>
      <button type="button" data-fullscreen hidden>Fullscreen</button>
    </div>`;
  } else if (paired) {
    controls = `<div class="toolbar media-sync" data-enhance data-media-sync hidden>
      <button type="button" data-sync-play>Play both</button>
      <label class="sync-seek-wrap"><span data-sync-time>0:00 / 0:00</span><input data-sync-seek type="range" min="0" max="1000" value="0"></label>
      <label>Speed <select data-sync-rate>
        <option value="0.25">0.25×</option><option value="0.5">0.5×</option>
        <option value="1" selected>1×</option><option value="1.5">1.5×</option><option value="2">2×</option>
      </select></label>
      ${kind === "video" ? `<button type="button" data-sync-step="-1" title="Back 1 frame">-1f</button>
      <button type="button" data-sync-step="1" title="Forward 1 frame">+1f</button>
      <label>View <select data-image-mode>
        <option value="side">Side by side</option><option value="swipe">Swipe</option><option value="overlay">Overlay</option>
      </select></label>
      <label data-blend-label hidden>Divider <input data-blend type="range" min="0" max="100" value="50"></label>` : ""}
      <label><input type="checkbox" data-sync-loop> Loop</label>
    </div>`;
  }

  const swipeHandle = paired && (kind === "image" || kind === "video")
    ? '<div class="swipe-handle" data-swipe-handle hidden aria-hidden="true"></div>'
    : "";

  return `${areaBanner}${mismatchWarning}<div class="media-compare" data-media-compare data-kind="${kind}">${controls}
    <div class="media-scroll"><div class="pair" data-mode="side">${panels}${swipeHandle}</div></div>
  </div>`;
}

function sanitizeSvg(raw: string): string {
  return raw
    .replace(/<script[\s\S]*?<\/script>/gi, "")
    .replace(/\son[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, "")
    .replace(/javascript:/gi, "");
}

export function renderDiagramGraphic(format: "mermaid" | "svg", sourceText: string): string {
  if (format === "svg") {
    return sanitizeSvg(sourceText);
  }
  return renderMermaid(sourceText);
}

export function diagramBlock(
  kind: string,
  format: "mermaid" | "svg",
  sourceText: string,
  note?: string,
  sourceUrl?: string,
) {
  const svg = renderDiagramGraphic(format, sourceText);
  const kindLabel = diagramLabels[kind] ?? kind;
  return `<div class="diagram-wrap" data-diagram-wrap>
    <div class="toolbar" data-enhance hidden>
      <span class="badge badge-neutral">${escape(kindLabel)}</span>
      <label>Zoom <input data-diagram-zoom type="range" min="50" max="250" value="100" step="10"></label>
      <button type="button" data-fit-width aria-pressed="false">Fit width</button>
      <button type="button" data-fullscreen hidden>Fullscreen</button>
    </div>
    <figure class="diagram-frame">
      <div class="diagram-canvas" role="region" aria-label="Diagram" tabindex="0"${format === "mermaid" ? " data-mermaid" : ""}>${svg}</div>
      ${note || sourceUrl ? `<figcaption>${[note && escape(note), sourceLink(sourceUrl)].filter(Boolean).join(" ")}</figcaption>` : ""}
    </figure>
    ${format === "mermaid" ? `<details class="diagram-source"><summary>Mermaid source</summary><pre><code>${escape(sourceText)}</code></pre></details>` : ""}
  </div>`;
}

export function diagramCompareBlock(
  kind: string,
  sides: { label: string; format?: "mermaid" | "svg"; sourceText?: string; note?: string; sourceUrl?: string }[],
  summary?: string,
) {
  const kindLabel = diagramLabels[kind] ?? kind;
  const paired = sides.every((side) => side.sourceText);
  const panels = sides.map(({ label, format, sourceText, note, sourceUrl }) => {
    if (!sourceText || !format) {
      return `<figure class="diagram-panel"><figcaption><strong>${label}</strong><p>${escape(note ?? "Diagram unavailable.")}</p></figcaption></figure>`;
    }
    const svg = renderDiagramGraphic(format, sourceText);
    return `<figure class="diagram-panel">
      <figcaption><strong>${label}</strong>${sourceUrl ? " " + sourceLink(sourceUrl) : ""}${note ? `<p>${escape(note)}</p>` : ""}</figcaption>
      <div class="diagram-canvas" role="region" aria-label="${label} diagram" tabindex="0"${format === "mermaid" ? " data-mermaid" : ""}>${svg}</div>
      ${format === "mermaid" ? `<details class="diagram-source"><summary>Source</summary><pre><code>${escape(sourceText)}</code></pre></details>` : ""}
    </figure>`;
  }).join("");

  return `${summary ? `<p>${escape(summary)}</p>` : ""}<div class="diagram-wrap" data-diagram-wrap data-diagram-compare>
    <div class="toolbar" data-enhance hidden>
      <span class="badge badge-neutral">${escape(kindLabel)}</span>
      ${paired ? `<label>View <select data-diagram-mode>
        <option value="side">Side by side</option><option value="before">Before only</option><option value="after">After only</option>
      </select></label>` : ""}
      <label>Zoom <input data-diagram-zoom type="range" min="50" max="250" value="100" step="10"></label>
      <button type="button" data-fit-width aria-pressed="false">Fit width</button>
      <button type="button" data-fullscreen hidden>Fullscreen</button>
    </div>
    <div class="diagram-pair" data-view="side">${panels}</div>
  </div>`;
}

const MAX_INLINE_PATCH_CHARS = 160_000;
const PREVIEW_PATCH_LINES = 250;

export function inlinePatch(patch: string) {
  return patch.length > MAX_INLINE_PATCH_CHARS ? patch.split("\n", PREVIEW_PATCH_LINES).join("\n") : patch;
}

export function diffPatch(patch: string, assetUrl: string, layout: "split" | "unified", binary = false) {
  if (!patch) {
    return binary
      ? `<p class="muted-note">Binary file changed. <a href="${escape(assetUrl)}" download>Download patch metadata</a></p>`
      : `<p class="muted-note">Empty file change. <a href="${escape(assetUrl)}" download>Download patch</a></p>`;
  }
  const truncatedNotice = patch.length > MAX_INLINE_PATCH_CHARS
    ? `<div class="callout callout-gap"><strong>Large patch</strong> Showing first ${PREVIEW_PATCH_LINES} lines inline. <a href="${escape(assetUrl)}" download>Download full patch</a></div>` : "";
  const renderable = inlinePatch(patch);
  const rendered = renderDiff(renderable);
  if (!rendered.length) {
    return `${truncatedNotice}<a href="${escape(assetUrl)}" download>Download patch</a><pre>${escape(renderable)}</pre>`;
  }
  const views = (["unified", "split"] as const).map((mode, index) =>
    `<div data-diff-view="${mode}"${layout === mode ? "" : " hidden"}>
      ${rendered[index]}
    </div>`).join("");
  return `${truncatedNotice}<div data-diff>
    <div class="toolbar"><label data-enhance hidden>Layout <select data-diff-layout>
      <option value="unified"${layout === "unified" ? " selected" : ""}>Unified</option>
      <option value="split"${layout === "split" ? " selected" : ""}>Split</option>
    </select></label><a href="${escape(assetUrl)}" download>Download patch</a></div>
    <div class="patch-view" tabindex="0" role="region" aria-label="Patch">${views}</div>
  </div>`;
}

export type AnnotatedDiffFile = Omit<DiffFileEntry, "patch"> & {
  asset?: string;
  patchText?: string;
  assetUrl?: string;
  summary?: string;
  group?: string;
};

type DiffFolderNode = {
  folders: Map<string, DiffFolderNode>;
  files: (AnnotatedDiffFile & { leafName: string })[];
  fileCount: number;
  additions: number;
  deletions: number;
};

function statusCodeLabel(status: string): { code: string; name: string; tone: string } {
  const first = status[0];
  if (first === "A") return { code: "A", name: "Added", tone: "ok" };
  if (first === "D") return { code: "D", name: "Deleted", tone: "fail" };
  if (first === "R") return { code: "R", name: "Renamed", tone: "warn" };
  if (first === "C") return { code: "C", name: "Copied", tone: "warn" };
  if (first === "?") return { code: "?", name: "Untracked", tone: "neutral" };
  return { code: first || "M", name: "Modified", tone: "accent" };
}

function buildDiffFolderTree(files: AnnotatedDiffFile[]): DiffFolderNode {
  const root: DiffFolderNode = { folders: new Map(), files: [], fileCount: 0, additions: 0, deletions: 0 };
  for (const file of files) {
    const parts = file.path.split("/").filter(Boolean);
    const leafName = parts.pop() ?? file.path;
    let cursor = root;
    cursor.fileCount++;
    cursor.additions += file.additions ?? 0;
    cursor.deletions += file.deletions ?? 0;
    for (const part of parts) {
      let next = cursor.folders.get(part);
      if (!next) {
        next = { folders: new Map(), files: [], fileCount: 0, additions: 0, deletions: 0 };
        cursor.folders.set(part, next);
      }
      cursor = next;
      cursor.fileCount++;
      cursor.additions += file.additions ?? 0;
      cursor.deletions += file.deletions ?? 0;
    }
    cursor.files.push({ ...file, leafName });
  }
  return root;
}

export function diffAnchor(id: string, file: { path: string; asset?: string }) {
  return file.asset ? `${id}-${file.asset.split("/")[1]}`
    : `${id}-file-${createHash("sha256").update(file.path).digest("hex").slice(0, 16)}`;
}

export function changedFileTree(
  sectionId: string,
  groups: { label: string; files: AnnotatedDiffFile[] }[],
  untrackedNames: string[],
  layout: "split" | "unified",
  annotations: Record<string, { summary?: string; group?: string }> | undefined,
  source: (path: string) => string,
) {
  const annotate = (file: AnnotatedDiffFile): AnnotatedDiffFile => {
    const note = annotations?.[file.path];
    return note ? { ...file, summary: note.summary, group: note.group } : file;
  };

  function renderFolder(node: DiffFolderNode): string {
    const folders = [...node.folders.entries()]
      .sort(([a], [b]) => a.localeCompare(b, "en"))
      .map(([name, child]) => {
        const delta = child.additions || child.deletions ? ` · +${child.additions} / -${child.deletions}` : "";
        return `<li class="tree-folder" data-diff-entry><details${child.fileCount <= 5 ? " open" : ""}>
          <summary><span class="folder-name">${escape(name)}/</span> <small>${child.fileCount} ${child.fileCount === 1 ? "file" : "files"}${delta}</small></summary>
          <ul>${renderFolder(child)}</ul>
        </details></li>`;
      });

    const files = node.files
      .sort((a, b) => a.leafName.localeCompare(b.leafName, "en"))
      .map((file) => {
        const badge = statusCodeLabel(file.status);
        const statText = file.binary
          ? "binary"
          : file.additions !== null && file.deletions !== null
            ? `+${file.additions} / -${file.deletions}`
            : "";
        const displayName = file.from ? `${file.from} → ${file.leafName}` : file.leafName;
        const groupChip = file.group ? `<span class="badge badge-neutral">${escape(file.group)}</span>` : "";
        const searchBlob = [file.path, file.from, file.summary, file.group, badge.name].filter(Boolean).join(" ").toLowerCase();

        const original = sourceLink(source(file.path));
        const anchorId = diffAnchor(sectionId, file);
        if (file.untracked && !file.patchText) {
          return `<li class="tree-file" data-diff-entry data-status="${escape(badge.code)}" data-search="${escape(searchBlob)}">
            <div class="untracked-leaf" id="${anchorId}">
              <span class="status-pill status-${badge.tone}" title="${escape(badge.name)}">${escape(badge.code)}</span>
              <code>${escape(displayName)}</code>
              ${groupChip}
              <small>untracked path only</small>${original ? " " + original : ""}
              ${file.summary ? `<p class="file-rationale">${escape(file.summary)}</p>` : ""}
            </div>
          </li>`;
        }

        const patchHtml = diffPatch(file.patchText ?? "", file.assetUrl ?? "", layout, file.binary);
        return `<li class="tree-file" data-diff-entry data-status="${escape(badge.code)}" data-search="${escape(searchBlob)}">
          <details class="changed-file" id="${escape(anchorId)}">
            <summary>
              <span class="status-pill status-${badge.tone}" title="${escape(badge.name)}">${escape(badge.code)}</span>
              <code>${escape(displayName)}</code>
              ${statText ? `<small class="diff-stat">${escape(statText)}</small>` : ""}
              ${groupChip}
              ${file.summary ? `<span class="file-rationale-inline">${escape(file.summary)}</span>` : ""}
            </summary>
            <div class="changed-file-body">
              ${original ? `<p>${original}</p>` : ""}
              ${patchHtml}
            </div>
          </details>
        </li>`;
      });

    return [...folders, ...files].join("");
  }

  const untrackedStubs: AnnotatedDiffFile[] = untrackedNames.map((path) => annotate({
    status: "?",
    path,
    additions: null,
    deletions: null,
    binary: false,
    untracked: true,
  }));

  const hasAny = groups.some((g) => g.files.length > 0) || untrackedStubs.length > 0;
  if (!hasAny) {
    return "<p>No tracked or untracked changes.</p>";
  }

  const toolbar = `<div class="toolbar diff-toolbar" data-enhance hidden>
    <label>Filter <input type="search" data-diff-filter placeholder="path, reason, group..."></label>
    <label>Status <select data-diff-status-filter>
      <option value="">All</option>
      <option value="M">Modified</option>
      <option value="A">Added</option>
      <option value="D">Deleted</option>
      <option value="R">Renamed</option>
      <option value="?">Untracked</option>
    </select></label>
    <label>Layout <select data-diff-global-layout>
      <option value="unified"${layout === "unified" ? " selected" : ""}>Unified</option>
      <option value="split"${layout === "split" ? " selected" : ""}>Split</option>
    </select></label>
    <button type="button" data-diff-expand-all>Expand files</button>
    <button type="button" data-diff-collapse-all>Collapse files</button>
  </div>`;

  const renderedGroups = groups.map((group, index) => {
    const mergedFiles = index === 0 && groups.length === 1
      ? [...group.files.map(annotate), ...untrackedStubs]
      : group.files.map(annotate);
    if (!mergedFiles.length) return `<h3>${escape(group.label)}</h3><p>No tracked changes.</p>`;
    const tree = buildDiffFolderTree(mergedFiles);
    return `<h3>${escape(group.label)}</h3>
      <ul class="file-tree diff-tree">${renderFolder(tree)}</ul>`;
  }).join("");

  const extraUntracked = groups.length > 1 && untrackedStubs.length
    ? `<h3>Untracked files (${untrackedStubs.length})</h3>
      <ul class="file-tree diff-tree">${renderFolder(buildDiffFolderTree(untrackedStubs))}</ul>`
    : "";

  return `<div data-diff-section>
    ${toolbar}
    <p role="status" data-diff-empty hidden>No matching changed files.</p>
    ${renderedGroups}${extraUntracked}
  </div>`;
}

export function treeMarkup(nodes: TreeNode[], root: string, source: (path: string) => string): string {
  return `<ul class="file-tree">${nodes.map(({ name, kind, children }) => {
    const label = escape(name) + (kind === "directory" ? "/" : kind === "link" ? " ↗" : "");
    const path = join(root, name);
    const url = children?.length ? "" : source(path);
    return children?.length
      ? `<li data-entry="${escape(name)}"><details><summary>${label}</summary>${treeMarkup(children, path, source)}</details></li>`
      : `<li data-entry="${escape(name)}">${url ? `<a href="${escape(url)}" data-source><span>${label}</span></a>` : `<span>${label}</span>`}</li>`;
  }).join("")}</ul>`;
}

export function table(headers: string[], rows: (string | number)[][]) {
  return `<div class="table-scroll" tabindex="0"><table><thead><tr>${headers.map((heading) =>
    `<th scope="col">${escape(heading)}</th>`).join("")}</tr></thead>
    <tbody>${rows.map((row) => `<tr>${row.map((value, index) => index === 0
      ? `<th scope="row">${escape(value)}</th>` : `<td>${escape(value)}</td>`).join("")}</tr>`).join("")}</tbody>
  </table></div>`;
}

export function metricsTable(items: {
  name: string;
  before: number;
  after: number;
  unit?: string;
  better?: "lower" | "higher" | "neutral";
  target?: number;
}[]) {
  const rows = items.map((item) => {
    const delta = Number((item.after - item.before).toPrecision(12));
    const signed = delta > 0 ? `+${delta}` : String(delta);
    const pct = item.before !== 0 ? `${delta > 0 ? "+" : ""}${((delta / Math.abs(item.before)) * 100).toFixed(1)}%` : "—";
    const better = item.better ?? "neutral";
    let tone = "neutral";
    if (delta !== 0 && better !== "neutral") {
      const improved = better === "lower" ? delta < 0 : delta > 0;
      tone = improved ? "ok" : "fail";
    }
    const unit = item.unit ? ` ${escape(item.unit)}` : "";
    let targetCell = "—";
    if (item.target !== undefined) {
      const hit = better === "lower" ? item.after <= item.target
        : better === "higher" ? item.after >= item.target
          : item.after === item.target;
      targetCell = `<span class="badge badge-${hit ? "ok" : "fail"}">${hit ? "Pass" : "Miss"} (${escape(item.target)}${unit})</span>`;
    }
    const maxVal = Math.max(Math.abs(item.before), Math.abs(item.after), 1e-9);
    const beforePct = Math.round((Math.abs(item.before) / maxVal) * 100);
    const afterPct = Math.round((Math.abs(item.after) / maxVal) * 100);
    const bar = `<div class="metric-bars" aria-hidden="true">
      <span class="bar-before" style="width:${beforePct}%"></span>
      <span class="bar-after bar-${tone}" style="width:${afterPct}%"></span>
    </div>`;

    return `<tr>
      <th scope="row">${escape(item.name)}</th>
      <td>${escape(item.before)}${unit}</td>
      <td>${escape(item.after)}${unit}${bar}</td>
      <td><span class="delta delta-${tone}">${escape(signed)}${unit}</span></td>
      <td><span class="delta delta-${tone}">${escape(pct)}</span></td>
      <td>${targetCell}</td>
    </tr>`;
  }).join("");

  return `<div class="table-scroll measurements" tabindex="0"><table>
    <thead><tr><th scope="col">Measurement</th><th scope="col">Before</th><th scope="col">After</th><th scope="col">Delta</th><th scope="col">Change</th><th scope="col">Target</th></tr></thead>
    <tbody>${rows}</tbody>
  </table></div>`;
}

export function checksList(items: (TestItem & { logUrl?: string; sourceUrl?: string })[], id: string) {
  return `<ul class="checks">${items.map((item, index) => {
    const tone = item.status === "passed" ? "ok" : item.status === "failed" ? "fail" : "warn";
    const meta = [
      item.source === "collected" ? "collected" : "reported",
      item.durationMs !== undefined ? `${item.durationMs}ms` : null,
      item.exitCode !== undefined ? `exit ${item.exitCode}` : null,
    ].filter(Boolean).join(" · ");
    const bodyParts = [
      item.command ? `<p class="check-cmd"><code>$ ${escape(item.command)}</code></p>` : "",
      item.detail ? `<p>${escape(item.detail)}</p>` : "",
      item.output ? `<pre>${escape(item.output)}</pre>` : "",
      item.logUrl ? `<p><a href="${escape(item.logUrl)}" download>Download full log</a>${item.sourceUrl ? " " + sourceLink(item.sourceUrl) : ""}</p>` : "",
    ].filter(Boolean).join("");
    const badge = `<span class="status-pill status-${tone}">${escape(item.status)}</span>`;

    return `<li id="${id}-check-${index + 1}">${bodyParts
      ? `<details${item.status === "failed" ? " open" : ""}><summary>${badge} <span>${escape(item.name)}</span> <small>${escape(meta)}</small></summary><div class="check-body">${bodyParts}</div></details>`
      : `<div class="check-line">${badge} <span>${escape(item.name)}</span> <small>${escape(meta)}</small></div>`}</li>`;
  }).join("")}</ul>`;
}
