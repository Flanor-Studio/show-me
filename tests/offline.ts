import assert from "node:assert/strict";
import { existsSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { checked, checksFixture, fixture, standard, temp } from "./fixtures.ts";

const cli = resolve(process.argv[2] ?? "dist/showme");
const chrome = process.env.SHOWME_CHROME || Bun.which("google-chrome") || Bun.which("chromium");
assert.ok(chrome, "Set SHOWME_CHROME to a Chromium executable");
const cwd = temp();
let browser: ReturnType<typeof Bun.spawn> | undefined;
let viewer: ReturnType<typeof Bun.spawn> | undefined;
let socket: WebSocket | undefined;
try {
  fixture(cwd);
  writeFileSync(join(cwd, ".showme", "checks.json"), JSON.stringify(checksFixture));
  const wideDiagram = "flowchart LR\n " + Array.from({ length: 10 }, (_, i) => `N${i}[Pipeline step ${i + 1}]`).join(" --> ");
  const bars = { type: "data", intent: "compare", columns: [{ label: "Group", type: "text" }, { label: "Items", type: "number" }] };
  const trend = { type: "data", intent: "trend", columns: [{ label: "Date", type: "date" }, { label: "Time", type: "number", unit: "ms" }] };
  writeFileSync(join(cwd, ".showme", "offline.json"), JSON.stringify({
    ...standard,
    sections: [
      ...standard.sections,
      { type: "diagram-compare", before: { code: wideDiagram }, after: { code: "flowchart TD\n A --> C" } },
      { ...bars, rows: [["Loss", -2], ["Largest", 4], ["Other", 1]] },
      { ...bars, rows: [["First", 0], ["Second", null], ["Third", 1]] },
      { ...trend, rows: [["2025-01-03", null], ["2025-01-10", 5], ["2025-01-01", 1], ["2025-01-02", 3]] },
      { ...trend, rows: [["2025-02-29", 1], ["2025-03-01", 2], ["2025-03-02", 3]] },
    ],
  }));
  const output = checked(cwd, [cli, "render", ".showme/offline.json", "--portable"]);
  const portable = join(cwd, "portable only.html");
  writeFileSync(portable, readFileSync(join(dirname(output), "portable.html")));
  rmSync(join(cwd, ".showme"), { recursive: true });

  const profile = join(cwd, "chrome");
  const log = join(cwd, "chromium.log");
  browser = Bun.spawn([chrome, "--headless", "--no-first-run", "--disable-background-networking", "--disable-dev-shm-usage", "--no-proxy-server",
    "--user-data-dir=" + profile, "--remote-debugging-port=0", "about:blank"], {
    cwd, stdout: "ignore", stderr: Bun.file(log),
  });
  const portFile = join(profile, "DevToolsActivePort");
  for (let i = 0; i < 600 && !existsSync(portFile) && browser.exitCode === null; i++) await Bun.sleep(50);
  if (!existsSync(portFile)) {
    const details = existsSync(log) ? readFileSync(log, "utf8") : "";
    throw Error("Chromium did not start\n" + details);
  }
  const [port, path] = readFileSync(portFile, "utf8").trim().split("\n");
  socket = new WebSocket(`ws://127.0.0.1:${port}${path}`);
  const ws = socket;
  await new Promise<void>((ready, fail) => {
    ws.addEventListener("open", () => ready(), { once: true });
    ws.addEventListener("error", fail, { once: true });
  });
  let id = 0;
  let sessionId: string | undefined;
  const calls = new Map<number, (reply: any) => void>();
  const external = new Set<string>();
  const blocked = new Set<string>();
  let loaded: () => void;
  ws.addEventListener("message", ({ data }) => {
    const message = JSON.parse(String(data));
    if (message.id) calls.get(message.id)?.(message);
    if (message.method === "Page.loadEventFired") loaded?.();
    if (message.method === "Network.requestWillBeSent" && /^https?:/.test(message.params.request.url)) {
      external.add(message.params.requestId);
    }
    if (message.method === "Network.loadingFailed" && message.params.blockedReason === "csp") {
      blocked.add(message.params.requestId);
    }
  });
  function send(method: string, params = {}) {
    const call = ++id;
    return new Promise<any>((done, fail) => {
      const timeout = setTimeout(() => fail(new Error("Chromium timeout: " + method)), 10_000);
      calls.set(call, (reply) => {
        clearTimeout(timeout);
        calls.delete(call);
        if (reply.error) fail(Error(JSON.stringify(reply.error)));
        else done(reply.result);
      });
      ws.send(JSON.stringify({ id: call, method, params, sessionId }));
    });
  }
  async function navigate(url: string) {
    const load = new Promise<void>((done, fail) => {
      const timeout = setTimeout(() => fail(Error("Report load timed out")), 10_000);
      loaded = () => { clearTimeout(timeout); done(); };
    });
    await send("Page.navigate", { url });
    await load;
  }
  const { targetId } = await send("Target.createTarget", { url: "about:blank" });
  ({ sessionId } = await send("Target.attachToTarget", { targetId, flatten: true }));
  await send("Page.enable");
  await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  await send("Network.enable");
  await send("Network.emulateNetworkConditions", {
    offline: true, latency: 0, downloadThroughput: 0, uploadThroughput: 0,
  });
  await navigate(pathToFileURL(portable).href);

  const verify = async () => {
    const find = (selector: string) => document.querySelector(selector) as HTMLElement;
    const expect = (condition: unknown, name: string) => { if (!condition) throw Error(name); };
    const set = (selector: string, value: string, event = "change") => {
      const element = find(selector) as HTMLInputElement;
      expect(!element.hidden, selector + " is disabled");
      element.value = value;
      element.dispatchEvent(new Event(event, { bubbles: true }));
    };
    expect(!navigator.onLine, "browser should be offline");
    expect(!find("[data-theme-picker]").closest("label")!.hidden, "CSP permits the report script");
    expect(document.querySelectorAll(".research-chart").length === 2, "charts only enhance data with a usable shape");
    expect(find(".research-bars li").firstElementChild!.textContent === "Largest", "bars rank values");
    const firstBar = find(".research-bars li:first-child .research-bar-track > span");
    const lastBar = find(".research-bars li:last-child .research-bar-track > span");
    expect(parseFloat(firstBar.style.left) > 0 && lastBar.style.left === "0%", "positive and negative bars share zero");
    const values = find('[data-data-intent="compare"] details') as HTMLDetailsElement;
    expect(!values.open, "exact values start collapsed for a chart");
    (values.querySelector("summary") as HTMLElement).click();
    expect(values.open && values.querySelector("tbody tr th")!.textContent === "Loss", "exact values preserve the manifest order");
    expect(find(".research-data > .table-scroll [data-unavailable]").textContent === "Unavailable", "table fallback preserves missing values");
    const trendPath = find(".research-trend-plot path").getAttribute("d")!;
    expect(trendPath.match(/M/g)?.length === 2, "line chart breaks at missing data");
    const dates = Array.from(document.querySelectorAll(".research-trend-plot circle"), (dot) => Number(dot.getAttribute("cx")));
    expect(dates[2] - dates[1] > 4 * (dates[1] - dates[0]), "line chart uses real time spacing");
    expect((find(".media-compare img") as HTMLImageElement).naturalWidth > 0, "portable image decodes");
    expect(!document.querySelector("a[data-source]"), "portable report omits local source links");
    expect(find(".criteria-evidence a[href*='-check-']").textContent === "Verification result", "portable check evidence");
    expect(find(".criteria-evidence a[href*='-hunk-']").textContent === "First hunk", "portable diff evidence");
    expect(find(".criteria-evidence").closest("tbody")!.textContent!.includes("Gap"), "unavailable evidence is a gap");
    const hunk = find(".criteria-evidence a[href*='-hunk-']") as HTMLAnchorElement;
    const changedFile = document.getElementById(hunk.hash.slice(1).split("-hunk-")[0]) as HTMLDetailsElement;
    const folder = changedFile.closest(".tree-folder")!.firstElementChild as HTMLDetailsElement;
    folder.open = false;
    set("[data-diff-filter]", "no matching file", "input");
    const hashChanged = new Promise((done) => addEventListener("hashchange", done, { once: true }));
    hunk.click();
    await hashChanged;
    expect(changedFile.open && folder.open && !changedFile.closest("[hidden]"), "hunk reveals the collapsed, filtered changed file");
    const selected = find('.contents nav[aria-label="Report contents"] a[aria-current="location"]');
    expect(selected.getAttribute("href") === "#" + changedFile.closest(".report-content > section")!.id, "deep links identify their report section");
    expect(document.querySelectorAll(".report-layout > aside").length === 1, "Contents is the only sidebar");
    expect(find(".contents").getBoundingClientRect().left > find(".report-content").getBoundingClientRect().left, "Contents is on the right on desktop");
    const mainWidth = () => find(".report-content").clientWidth;
    const contents = find(".sections > details") as HTMLDetailsElement;
    const expandedWidth = mainWidth();
    find(".sections summary").click();
    expect(!contents.open && mainWidth() > expandedWidth, "collapsing Contents frees space");
    find(".sections summary").click();
    expect(contents.open && mainWidth() === expandedWidth, "Contents reopens");

    const canvas = find(".diagram-canvas");
    const svg = canvas.querySelector("svg")!;
    const node = svg.querySelector(".node rect")!;
    set("[data-theme-picker]", "light");
    expect(getComputedStyle(document.body).backgroundColor === "rgb(251, 251, 251)", "light evidence palette");
    const wordmark = find(".wordmark img") as HTMLImageElement;
    expect(wordmark.naturalWidth === 49 && wordmark.width === 98, "embedded pixel wordmark loads at 2×");
    expect(getComputedStyle(wordmark).filter === "none", "light wordmark uses black pixels");
    const lightFill = getComputedStyle(node).fill;
    expect(canvas.scrollWidth > canvas.clientWidth, "wide Mermaid diagram scrolls at native size");
    expect(Math.abs(svg.getBoundingClientRect().width - Number(svg.getAttribute("width"))) < 1, "default zoom preserves SVG width");
    set("[data-theme-picker]", "dark");
    expect(document.documentElement.dataset.theme === "dark", "theme picker");
    expect(getComputedStyle(wordmark).filter === "invert(1)", "dark wordmark uses white pixels");
    await document.fonts.ready;
    expect(getComputedStyle(document.body).backgroundColor === "rgb(12, 12, 12)", "dark evidence palette");
    expect(getComputedStyle(find("h1")).fontFamily.startsWith("Inter"), "dark report headings use Inter");
    expect(getComputedStyle(document.body).fontFamily.startsWith("Inter"), "dark report prose uses Inter");
    expect([...document.fonts].filter(font => font.status === "loaded").some(font => font.family === "OpenMono"), "OpenMono loads offline");
    expect(find("#overview .report-facts dt").textContent === "Verdict", "overview pairs labels with status and measured values");
    expect(getComputedStyle(find(".report-facts")).borderRadius === "0px", "dark report panels have square corners");
    expect(getComputedStyle(node).fill !== lightFill && getComputedStyle(node).stroke !== "none", "diagram palette follows the report theme");
    const fit = find("[data-fit-width]");
    fit.click();
    expect(fit.getAttribute("aria-pressed") === "true" && canvas.scrollWidth === canvas.clientWidth, "fit width displays the full graph");
    set("[data-diagram-zoom]", "150", "input");
    expect(fit.getAttribute("aria-pressed") === "false" && svg.getBoundingClientRect().width > Number(svg.getAttribute("width")), "zoom restores manual sizing");
    set('[data-kind="image"] [data-image-mode]', "overlay");
    expect(find('[data-kind="image"] .pair').dataset.mode === "overlay", "image overlay");
    set("[data-diagram-mode]", "before");
    expect(find(".diagram-pair").dataset.view === "before", "diagram comparison");
    const diagram = find("[data-diagram-wrap]");
    const fullscreen = find("[data-diagram-wrap] [data-fullscreen]");
    const toggleFullscreen = async () => {
      const changed = new Promise((done) => diagram.addEventListener("fullscreenchange", done, { once: true }));
      fullscreen.click();
      await changed;
    };
    const zoomedWidth = svg.getBoundingClientRect().width;
    await toggleFullscreen();
    expect(document.fullscreenElement === diagram && fullscreen.textContent === "Exit fullscreen", "diagram enters fullscreen");
    expect(getComputedStyle(fullscreen.parentElement!).position === "sticky", "fullscreen controls stay visible");
    expect(svg.getBoundingClientRect().width === zoomedWidth, "fullscreen preserves the selected zoom");
    await toggleFullscreen();
    expect(!document.fullscreenElement && fullscreen.textContent === "Fullscreen", "diagram exits fullscreen");
    set("[data-diff-global-layout]", "unified");
    expect(!find('[data-diff-view="unified"]').hidden && find('[data-diff-view="split"]').hidden, "diff layout");
    set("[data-diff-filter]", "no matching file", "input");
    expect(!find("[data-diff-empty]").hidden, "diff search");
    set("[data-tree] input", "no matching file", "input");
    expect(!find('[data-tree] [role="status"]').hidden, "file tree search");
    return "OK";
  };
  const evaluated = await send("Runtime.evaluate", {
    expression: `(${verify.toString()})()`, returnByValue: true, awaitPromise: true, userGesture: true,
  });
  assert.equal(evaluated.result.value, "OK", JSON.stringify(evaluated.exceptionDetails));
  await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 900, deviceScaleFactor: 1, mobile: false });
  const mobile = await send("Runtime.evaluate", {
    expression: `(() => {
      const contents = document.querySelector(".sections > details");
      contents.open = false;
      window.scrollTo(0, 0);
      const panel = contents.closest(".contents");
      return getComputedStyle(contents.firstElementChild).writingMode === "horizontal-tb"
        && panel.getBoundingClientRect().bottom <= document.querySelector(".report-content").getBoundingClientRect().top
        && document.documentElement.scrollWidth === document.documentElement.clientWidth;
    })()`,
    returnByValue: true,
  });
  assert.equal(mobile.result.value, true, "collapsed Contents stays horizontal on mobile without overflow");
  assert.ok([...external].every((id) => blocked.has(id)), "CSP blocks every external request");
  console.log("Portable report and controls passed in offline Chromium");

  const skill = checked(cwd, [cli, "install-skill", "--dir", "Installed skill"]);
  await navigate(pathToFileURL(join(skill, "references", "reading", "sample.html")).href);
  for (const [width, theme, background] of [[1440, "light", "rgb(251, 251, 251)"], [390, "dark", "rgb(12, 12, 12)"]] as const) {
    await send("Emulation.setDeviceMetricsOverride", { width, height: 900, deviceScaleFactor: 1, mobile: false });
    await send("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: theme }] });
    const reading = await send("Runtime.evaluate", {
      expression: `(async () => {
        await document.fonts.ready;
        const wordmark = document.querySelector(".wordmark img");
        return {
          logoWidth: wordmark.naturalWidth,
          logoFilter: getComputedStyle(wordmark).filter,
          background: getComputedStyle(document.body).backgroundColor,
          fonts: [...new Set([...document.fonts].filter(font => font.status === "loaded").map(font => font.family))].sort(),
          fits: document.documentElement.scrollWidth === document.documentElement.clientWidth
        };
      })()`, returnByValue: true, awaitPromise: true,
    });
    assert.deepEqual(reading.result.value, {
      logoWidth: 49, logoFilter: theme === "dark" ? "invert(1)" : "none", background,
      fonts: ["Inter", "OpenMono"], fits: true,
    });
  }
  console.log("Installed research sample passed offline in desktop light and mobile dark");

  if (process.platform === "linux") {
    const launcher = join(cwd, "xdg-open");
    const opened = join(cwd, "opened.txt");
    writeFileSync(launcher, '#!/bin/sh\nprintf "%s\\n" "$1" >> "$SHOWME_OPENED"\n', { mode: 0o700 });
    const evidence = join(cwd, "evidence", "example #1's.txt");
    writeFileSync(evidence, "original evidence");
    const input = join(cwd, "native.json");
    writeFileSync(input, JSON.stringify({
      title: "Native evidence",
      sections: [{ type: "file-tree", path: "evidence" }],
    }));
    const report = checked(cwd, [cli, "render", input, "--no-open"]);
    viewer = Bun.spawn([cli, "view", report], {
      cwd, env: { ...process.env, PATH: cwd + ":" + process.env.PATH, DISPLAY: ":test", SHOWME_OPENED: opened },
      stdout: "pipe", stderr: "inherit",
    });
    const reader = (viewer.stdout as ReadableStream<Uint8Array>).getReader();
    const address = new TextDecoder().decode((await reader.read()).value).trim();
    reader.releaseLock();
    await send("Network.emulateNetworkConditions", {
      offline: false, latency: 0, downloadThroughput: 0, uploadThroughput: 0,
    });
    await navigate(address);
    const position = await send("Runtime.evaluate", {
      expression: `(() => {
        const link = document.querySelector('a[data-source][href*="example%20%23"]');
        link.scrollIntoView();
        const { x, y, width, height } = link.getBoundingClientRect();
        return { x: x + width / 2, y: y + height / 2 };
      })()`, returnByValue: true,
    });
    await send("Input.dispatchMouseEvent", { ...position.result.value, type: "mousePressed", button: "left", clickCount: 1 });
    await send("Input.dispatchMouseEvent", { ...position.result.value, type: "mouseReleased", button: "left", clickCount: 1 });
    for (let i = 0; i < 100 && (!existsSync(opened) || !readFileSync(opened, "utf8").includes(evidence)); i++) await Bun.sleep(20);
    assert.deepEqual(readFileSync(opened, "utf8").trimEnd().split("\n"), [address, evidence]);
    console.log("Chromium opened the original evidence path through the Linux launcher");
  }
} finally {
  socket?.close();
  browser?.kill();
  viewer?.kill();
  if (browser) await browser.exited;
  if (viewer) await viewer.exited;
  rmSync(cwd, { force: true, recursive: true });
}
