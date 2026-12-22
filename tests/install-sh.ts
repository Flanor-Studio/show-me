import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, readFileSync, renameSync, rmSync, statSync, symlinkSync, writeFileSync } from "node:fs";
import { basename, join, resolve } from "node:path";
import { checked, exec, repo, temp } from "./fixtures.ts";

const archive = resolve(process.argv[2]);
const asset = basename(archive);
const cwd = temp();
const bin = join(cwd, "tools");
const fixture = join(cwd, "downloads");
const installation = join(cwd, "install path");
const reports = join(cwd, ".showme");
const skill = join(cwd, ".agents", "skills", "show-me");
const installer = join(repo, "install.sh");
const wrapper = join(bin, "curl");

function entry(dir: string, name: string, content: string) {
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, name), content);
}

function fixtureRelease(version: string, name: string, file: string) {
  const dir = join(fixture, version);
  const hash = createHash("sha256").update(readFileSync(file)).digest("hex");
  entry(dir, "checksums.txt", `${hash}  ${name}\n`);
  copyFileSync(file, join(dir, name));
}

try {
  mkdirSync(bin);
  const utilities = ["awk", "chmod", "cp", "gzip", "mkdir", "mktemp", "mv", "rm", "sh", "tar", "tr", "uname"];
  for (const app of [...utilities, Bun.which("sha256sum") ? "sha256sum" : "shasum"]) {
    symlinkSync(Bun.which(app)!, join(bin, app));
  }
  writeFileSync(wrapper, `#!/bin/sh
set -eu
[ "$1" = -fsSL ] && [ "$3" = -o ]
url=$2
case "$url" in
  */latest/download/*) version=latest ;;
  */download/*) version=${"$"}{url%/*}; version=${"$"}{version##*/} ;;
  *) exit 99 ;;
esac
cp "$TEST_FIXTURE/$version/${"$"}{url##*/}" "$4"
`, { mode: 0o755 });
  const completionDir = join(cwd, "user completions");
  const env = {
    PATH: bin, HOME: join(cwd, "empty home"), SHOWME_INSTALL_DIR: installation, TEST_FIXTURE: fixture,
    SHELL: "/bin/bash", BASH_COMPLETION_USER_DIR: completionDir,
  };
  const install = ["sh", installer];
  fixtureRelease("latest", asset, archive);
  fixtureRelease("v0.3.0-rc.1", asset, archive);
  assert.match(checked(cwd, install, env), new RegExp(asset.replaceAll(".", "\\.")));
  const showme = join(installation, "showme");
  const version = checked(cwd, [showme, "--version"], env);
  assert.match(version, /^\d+\.\d+\.\d+(?:-rc\.\d+)?$/);
  const completion = join(completionDir, "completions", "showme");
  assert.match(readFileSync(completion, "utf8"), /complete -F __showme_complete showme/);
  assert.equal(checked(cwd, [Bun.which("bash")!, "-c", `
    source "$1"
    COMP_WORDS=(showme upd)
    COMP_CWORD=1
    __showme_complete
    printf '%s\n' "${"$"}{COMPREPLY[@]}"
  `, "bash", completion], { ...env, PATH: `${installation}:${bin}` }), "update");

  entry(reports, "index.html", "old report");
  entry(skill, "SKILL.md", "installed skill");
  const claudeSkill = join(cwd, ".claude", "skills", "show-me");
  entry(claudeSkill, "SKILL.md", "old Claude skill");
  const previous = join(bin, "showme");
  writeFileSync(previous, "#!/bin/sh\necho 0.2.0\n", { mode: 0o755 });
  const upgradeEnv = { PATH: bin, HOME: cwd, TEST_FIXTURE: fixture };
  const pathVersion = ["sh", "-c", "showme --version"];
  assert.equal(checked(cwd, pathVersion, upgradeEnv), "0.2.0");
  assert.ok(checked(cwd, install, upgradeEnv).includes(`Installed showme ${version} to ${previous}`));
  assert.equal(checked(cwd, pathVersion, upgradeEnv), version);
  assert.match(readFileSync(join(skill, "SKILL.md"), "utf8"), /showme verify/);
  assert.match(readFileSync(join(claudeSkill, "SKILL.md"), "utf8"), /showme verify/);
  entry(skill, "SKILL.md", "installed skill");
  entry(join(installation, ".showme-bun"), "bin.js", "old Bun bundle");
  entry(cwd, "launcher", "#!/bin/sh\nexit 99\n");
  renameSync(join(cwd, "launcher"), showme);
  writeFileSync(join(bin, "bun"), "#!/bin/sh\nexit 99\n", { mode: 0o755 });
  const checksum = readFileSync(join(fixture, "latest", "checksums.txt"), "utf8");
  writeFileSync(join(fixture, "latest", "checksums.txt"), checksum + "f".repeat(64) + "  showme-bun.tar.gz\n");
  checked(cwd, install, { ...env, SHOWME_VERSION: "v0.3.0-rc.1" });
  checked(cwd, install, env);
  assert.equal(checked(cwd, [showme, "--version"], env), version);
  assert.equal(readFileSync(join(reports, "index.html"), "utf8"), "old report");
  assert.equal(readFileSync(join(skill, "SKILL.md"), "utf8"), "installed skill");

  fixtureRelease("v0.2.0", asset, process.argv[3] ? resolve(process.argv[3]) : archive);
  const pinnedArchive = checked(cwd, install, { ...env, SHOWME_VERSION: "v0.2.0" });
  assert.match(pinnedArchive, /\/v0\.2\.0/);
  if (process.argv[3]) assert.equal(checked(cwd, [showme, "--version"], env), "0.2.0");
  if (process.argv[4]) {
    fixtureRelease("v0.1.0", asset.replace(/\.tar\.gz$/, ""), resolve(process.argv[4]));
    checked(cwd, install, { ...env, SHOWME_VERSION: "v0.1.0" });
    assert.equal(checked(cwd, [showme, "--version"], env), "0.1.0");
  } else {
    fixtureRelease("v0.1.0", asset.replace(/\.tar\.gz$/, ""), showme);
    checked(cwd, install, { ...env, SHOWME_VERSION: "v0.1.0" });
  }
  checked(cwd, install, env);
  const installed = readFileSync(showme);
  writeFileSync(join(fixture, "latest", "checksums.txt"), "0".repeat(64) + "  " + asset + "\n");
  const bad = exec(cwd, install, env);
  assert.equal(bad.exitCode, 1);
  assert.match(bad.stderr.toString(), /Checksum mismatch/);
  assert.deepEqual(readFileSync(showme), installed);
  assert.ok(existsSync(join(installation, ".showme-bun", "bin.js")));

  writeFileSync(join(fixture, "latest", "checksums.txt"), checksum);
  for (const target of process.argv[3] ? ["latest", "v0.2.0"] : ["latest"]) {
    const runs = [];
    for (let i = 0; i < 30; i++) {
      const start = performance.now();
      checked(cwd, install, { ...env, SHOWME_VERSION: target });
      runs.push(performance.now() - start);
    }
    runs.sort((a, b) => a - b);
    console.log(`${target}: ${statSync(join(fixture, target, asset)).size} download bytes, ${((runs[14] + runs[15]) / 2).toFixed(2)} ms median installer time (30 local-mirror runs)`);
  }
} finally {
  rmSync(cwd, { force: true, recursive: true });
}
