import assert from "node:assert/strict";
import { existsSync, mkdirSync, readFileSync, rmSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { checked, diagrams, exec, temp } from "./fixtures.ts";

const cli = resolve(process.argv[2] ?? "dist/showme");
const cwd = temp();
try {
  const bin = join(cwd, "Empty path");
  mkdirSync(bin);
  const env = { PATH: bin };
  const version = checked(cwd, [cli, "--version"], env);
  assert.match(version, /^\d+\.\d+\.\d+(?:-rc\.\d+)?$/);
  assert.equal(checked(cwd, [cli, "version"], env), version);
  assert.equal(checked(cwd, [cli, "-V"], env), version);
  const versionJSON = JSON.parse(checked(cwd, [cli, "version", "--json"], env));
  assert.equal(versionJSON.version, version);

  const help = checked(cwd, [cli, "--help"], env);
  assert.match(help, /^DESCRIPTION\n  Build HTML reports with evidence\n\nUSAGE\n  showme <subcommand> \[flags\]/);
  assert.match(help, /^GLOBAL FLAGS\n  --help, -h +Show help information\n  --version, -V +Show version information/m);
  assert.match(help, /^SUBCOMMANDS\n  render +Build an HTML report from an evidence manifest/m);
  assert.doesNotMatch(help, /\x1b/);
  assert.equal(checked(cwd, [cli, "help"], env), help);
  assert.equal(checked(cwd, [cli], env), help);

  const coloredHelp = checked(cwd, [cli, "--color=always", "--help"], { ...env, TERM: "xterm-ghostty", COLORTERM: "truecolor" });
  assert.match(coloredHelp, /\x1b\[/);
  assert.doesNotMatch(checked(cwd, [cli, "--no-color", "--help"], { ...env, FORCE_COLOR: "1" }), /\x1b/);

  const renderHelp = checked(cwd, [cli, "render", "-h"], env);
  assert.match(renderHelp, /^USAGE\n  showme render \[flags\] <manifest\.yaml\|manifest\.json>\n\nARGUMENTS\n  file string +Path to a YAML or JSON evidence manifest/m);
  assert.match(renderHelp, /^FLAGS\n  --open, -o +Open the report after rendering\n  --no-open +Keep the report closed\n  --portable, -p +Write portable\.html/m);
  assert.match(renderHelp, /^GLOBAL FLAGS\n  --help, -h +Show help information/m);
  assert.equal(checked(cwd, [cli, "help", "render"], env), renderHelp);
  assert.match(checked(cwd, [cli, "skill", "--help"], env), /showme skill show/);
  assert.match(checked(cwd, [cli, "skill", "--help"], env), /antigravity/);
  assert.match(checked(cwd, [cli, "worktrees", "--help"], env), /^USAGE\n  showme worktrees \[flags\]\n\nFLAGS\n  --no-open /m);
  assert.match(checked(cwd, [cli, "help", "worktrees"], env), /"const": "worktrees"/);
  assert.match(checked(cwd, [cli, "browse"], env), /No reports yet/);
  assert.deepEqual(JSON.parse(checked(cwd, [cli, "browse", "--json"], env)), []);

  // Did-you-mean suggestions for typos.
  const typoCmd = exec(cwd, [cli, "rendr"], env);
  assert.equal(typoCmd.exitCode, 1);
  assert.match(typoCmd.stderr.toString(), /Did you mean "render"/);
  const typoFlag = exec(cwd, [cli, "render", "--opne"], env);
  assert.equal(typoFlag.exitCode, 1);
  assert.match(typoFlag.stderr.toString(), /Did you mean '--open'/);
  const typoAgent = exec(cwd, [cli, "skill", "install", "antigraity"], env);
  assert.equal(typoAgent.exitCode, 1);
  assert.match(typoAgent.stderr.toString(), /Did you mean "antigravity"/);

  // Tab completion scripts and dynamic __complete protocol.
  for (const shell of ["bash", "zsh", "fish", "powershell"]) {
    const script = checked(cwd, [cli, "completion", shell], env);
    assert.match(script, /showme __complete/);
  }
  const compCmds = checked(cwd, [cli, "__complete", "re"], env);
  assert.match(compCmds, /^render\t/m);
  assert.match(compCmds, /^refresh\t/m);
  const compAgents = checked(cwd, [cli, "__complete", "skill", "--install", ""], env);
  assert.match(compAgents, /^antigravity\t/m);
  assert.match(compAgents, /^claude\t/m);
  const compHome = join(cwd, "comp-home");
  const compPath = checked(cwd, [cli, "completion", "fish", "--install"], { ...env, HOME: compHome, USERPROFILE: compHome, XDG_CONFIG_HOME: join(compHome, ".config") });
  assert.ok(existsSync(compPath));
  assert.match(readFileSync(compPath, "utf8"), /__showme_complete/);

  const path = checked(cwd, [cli, "render", diagrams, "--portable", "--no-open"], env);
  const html = readFileSync(join(dirname(path), "portable.html"), "utf8");
  assert.equal((html.match(/class="diagram-canvas"[^>]* data-mermaid><svg/g) || []).length, 6);
  assert.match(readFileSync(join(cwd, ".showme", "index.html"), "utf8"), /Six Mermaid diagrams/);

  // Refresh alias and verbose logs.
  const refreshRun = exec(cwd, [cli, "-v", "refresh", "--no-open"], env);
  assert.equal(refreshRun.exitCode, 0, refreshRun.stderr.toString());
  assert.equal(refreshRun.stdout.toString().trim(), join(cwd, ".showme", "index.html"));
  assert.match(refreshRun.stderr.toString(), /Refreshed report hub/);

  // Doctor JSON diagnostics.
  const diag = JSON.parse(checked(cwd, [cli, "doctor", "--json"], { ...env, TERM_PROGRAM: "ghostty", TERM: "xterm-ghostty", COLORTERM: "truecolor" }));
  assert.equal(diag.version, version);
  assert.equal(diag.terminal.name, "Ghostty");
  assert.equal(diag.reports.count, 1);

  const reports = JSON.parse(checked(cwd, [cli, "browse", "--json"], env));
  assert.equal(reports.length, 1);
  assert.equal(reports[0].title, "Six Mermaid diagrams");
  assert.equal(reports[0].path, path);

  const skill = checked(cwd, [cli, "install-skill", "--dir", "Skill with spaces"], env);
  assert.match(readFileSync(join(skill, "SKILL.md"), "utf8"), /showme verify/);
  for (const name of ["SKILL.md", "references/evidence.md", "references/reading/sample.html", "references/reading/theme.css"]) {
    const args = name === "SKILL.md" ? [] : [name];
    const result = exec(cwd, [cli, "skill", "show", ...args], env);
    assert.equal(result.exitCode, 0, result.stderr.toString());
    assert.deepEqual(result.stdout, readFileSync(join(skill, name)));
  }
  const headless = exec(cwd, [cli, "browse"], env);
  assert.equal(headless.exitCode, 1);
  assert.match(headless.stderr.toString(), /requires an interactive terminal/);
  for (const [agent, directory] of Object.entries({ claude: ".claude", codex: ".agents", opencode: ".opencode", antigravity: ".agents", cursor: ".cursor", gemini: ".gemini", copilot: ".github" })) {
    const target = checked(cwd, [cli, "skill", "install", agent, "--project"], env);
    assert.equal(target, join(cwd, directory, "skills", "show-me"));
    assert.match(readFileSync(join(target, "SKILL.md"), "utf8"), /showme verify/);
  }
  const home = join(cwd, "home");
  const homeEnv = { ...env, HOME: home, USERPROFILE: home };
  const userSkill = checked(cwd, [cli, "skill", "install", "opencode"], homeEnv);
  assert.equal(userSkill, join(home, ".config", "opencode", "skills", "show-me"));
  assert.match(readFileSync(join(userSkill, "references", "evidence.md"), "utf8"), /evidence/i);

  const agyGlobal = checked(cwd, [cli, "skill", "--install", "antigravity"], homeEnv);
  assert.equal(agyGlobal, join(home, ".gemini", "config", "skills", "show-me"));
  assert.match(readFileSync(join(agyGlobal, "SKILL.md"), "utf8"), /showme verify/);

  const multi = checked(cwd, [cli, "skill", "--install=claude,codex"], homeEnv).split(/\r?\n/);
  assert.deepEqual(multi, [
    join(home, ".claude", "skills", "show-me"),
    join(home, ".agents", "skills", "show-me"),
  ]);

  const skillStatus = JSON.parse(checked(cwd, [cli, "skill", "status", "--json"], homeEnv));
  const byAgent = Object.fromEntries(skillStatus.map((s: any) => [s.agent, s]));
  assert.equal(byAgent.antigravity.installed, true);
  assert.equal(byAgent.antigravity.upToDate, true);
  assert.equal(byAgent.claude.installed, true);
  assert.equal(byAgent.cursor.installed, false);

  checked(cwd, [cli, "skill", "uninstall", "antigravity"], homeEnv);
  assert.equal(existsSync(agyGlobal), false);

  const invalid = exec(cwd, [cli, "skill", "install", "unknown"], env);
  assert.equal(invalid.exitCode, 1);
  assert.match(invalid.stderr.toString(), /Unknown skill agent/);

  const artifact = checked(cwd, [cli, "verify", "--cmd", 'echo "quoted value" && echo ERR >&2 && exit 7', "--out", "my checks.json"]);
  const check = JSON.parse(readFileSync(artifact, "utf8")).checks[0];
  assert.equal(check.exitCode, 7);
  assert.equal(check.status, "failed");
  assert.match(check.output, /quoted value[\s\S]+ERR/);
  const writes = ["first", "second", "third"].map((name) =>
    Bun.spawn([cli, "verify", "--cmd", "echo " + name, "--out", artifact, "--append"], {
      cwd, stdout: "ignore",
    }).exited);
  assert.deepEqual(await Promise.all(writes), [0, 0, 0]);
  assert.equal(JSON.parse(readFileSync(artifact, "utf8")).checks.length, 4);
  console.log("CLI, completions, doctor, diagrams, checks and skill passed. Portable rendering succeeded with an empty PATH.");
} finally {
  rmSync(cwd, { force: true, recursive: true });
}
