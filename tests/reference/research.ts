import { realpathSync } from "node:fs";
import { isAbsolute, relative, resolve, sep } from "node:path";
import { escape } from "./components.ts";
import type { Manifest, Section } from "./schema.ts";

export function renderResearchData(section: Extract<Section, { type: "data" }>) {
  const headings = section.columns.map(({ label, type, unit }) =>
    `<th scope="col" data-type="${type}">${escape(label)}${unit ? ` (${escape(unit)})` : ""}</th>`).join("");
  const rows = section.rows.map((row) => `<tr>${row.map((cell, index) => {
    const tag = index === 0 ? "th" : "td";
    return `<${tag}${index === 0 ? ' scope="row"' : ""}${cell === null ? " data-unavailable" : ""}>${escape(cell === null ? "Unavailable" : String(cell))}</${tag}>`;
  }).join("")}</tr>`).join("");
  return `${section.summary ? `<p>${escape(section.summary)}</p>` : ""}<div class="research-data" data-data-intent="${section.intent}">
  <div class="table-scroll" tabindex="0" role="region" aria-label="Data table"><table>
    <thead><tr>${headings}</tr></thead><tbody>${rows}</tbody>
  </table></div>
</div>`;
}

export function renderResearchCitations(refs: string[] | undefined, sources: Manifest["sources"], source: (path?: string) => string, worktree?: string) {
  if (!refs?.length) return "";
  const citations = refs.map((ref) => {
    const { title, url, path, lines, revision } = sources![ref];
    const location = (path ?? "") + (lines ? `:${lines.join("–")}` : "") + (revision ? ` · ${revision}` : "");
    let local = "";
    if (!url && path && worktree && (!revision || revision === "working-tree")) {
      try {
        const absolute = realpathSync(resolve(worktree, path));
        const fromRoot = relative(worktree, absolute);
        if (!isAbsolute(fromRoot) && fromRoot !== ".." && !fromRoot.startsWith(".." + sep)) local = source(absolute);
      } catch {
        // Keep the citation readable when the worktree file is unavailable.
      }
    }
    const href = url || local;
    const label = href ? `<a href="${escape(href)}"${local ? " data-source" : ""}>${escape(title)}</a>` : escape(title);
    return `<li>${label}${location ? ` <code>${escape(location)}</code>` : ""}</li>`;
  });
  return `<details class="research-citations"><summary>Sources (${citations.length})</summary><ul>${citations.join("")}</ul></details>`;
}
