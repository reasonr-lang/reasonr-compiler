// The tools the extension downloads (plan 0062): their archives' names and
// addresses, the release's sums, an install from a stand-in release with a
// wrong sum refused, and finding a command on PATH.
const assert = require("assert");
const { execFileSync } = require("child_process");
const fs = require("fs");
const os = require("os");
const path = require("path");
const { createHash } = require("crypto");
const t = require("../out/toolset.js");

(async () => {
  assert.strictEqual(t.goPlatform("darwin", "arm64"), "darwin/arm64");
  assert.strictEqual(t.goPlatform("linux", "x64"), "linux/amd64");
  assert.strictEqual(t.goPlatform("darwin", "x64"), "", "no release for an Intel Mac");
  assert.strictEqual(t.goPlatform("win32", "x64"), "");
  const [reasonr, reasonrd] = t.tools;
  assert.strictEqual(t.asset(reasonrd, "0.8.0", "linux/amd64"), "reasonrd_0.8.0_linux_amd64.tar.gz");
  assert.strictEqual(t.url(reasonr, "0.8.0", "SHA256SUMS"), "https://github.com/reasonr-lang/reasonr-compiler/releases/download/v0.8.0/SHA256SUMS");

  // A stand-in release: each tool's archive and its SHA256SUMS.
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "reasonr-tools-"));
  const files = {};
  for (const tool of t.tools) {
    const src = path.join(work, "src-" + tool.name);
    fs.mkdirSync(src);
    fs.writeFileSync(path.join(src, tool.name), "#!/bin/sh\necho " + tool.name + "\n");
    const name = t.asset(tool, "0.8.0", "linux/amd64");
    execFileSync("tar", ["-czf", path.join(work, name), "-C", src, tool.name]);
    const data = fs.readFileSync(path.join(work, name));
    files[t.url(tool, "0.8.0", name)] = data;
    files[t.url(tool, "0.8.0", "SHA256SUMS")] = Buffer.from(createHash("sha256").update(data).digest("hex") + "  " + name + "\n");
  }
  const get = async (u) => {
    if (!files[u]) throw new Error(u + ": HTTP 404");
    return files[u];
  };
  const dir = path.join(work, "bin");
  assert.strictEqual(await t.installed(dir), undefined);
  const paths = await t.install(dir, "0.8.0", "linux/amd64", get);
  assert.strictEqual(execFileSync(paths.reasonr).toString().trim(), "reasonr");
  assert.deepStrictEqual(await t.installed(dir), paths);
  assert.strictEqual(await t.onPath("reasonrd", { PATH: dir }), path.join(dir, "reasonrd"));
  assert.strictEqual(await t.onPath("reasonrd", { PATH: work }), "");

  // A sum that does not match: nothing installed from it.
  const u = t.url(reasonrd, "0.8.0", "SHA256SUMS");
  files[u] = Buffer.from("0".repeat(64) + "  " + t.asset(reasonrd, "0.8.0", "linux/amd64") + "\n");
  await assert.rejects(t.install(path.join(work, "bad"), "0.8.0", "linux/amd64", get), /the release says/);
  assert.match(t.check("x.tar.gz", Buffer.from(""), new Map()), /not in the release's SHA256SUMS/);
  fs.rmSync(work, { recursive: true, force: true });
  console.log("toolset.test.js: ok");
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
