// The framework's tools for the extension (plan 0062, the author's choice
// of 2026-12-22): reasonr and reasonrd of the extension's own version,
// downloaded from the releases of reasonr-compiler and reasonr-dist when
// the machine has none, each archive checked against its release's
// SHA256SUMS. No vscode here: the tests run it in Node.
import { createHash } from "crypto";
import { execFile } from "child_process";
import { promises as fs } from "fs";
import * as path from "path";

/** A tool the extension needs: its name and the repository releasing it. */
export interface Tool {
  name: "reasonr" | "reasonrd";
  repo: string;
}

export const tools: Tool[] = [
  { name: "reasonr", repo: "reasonr-lang/reasonr-compiler" },
  { name: "reasonrd", repo: "reasonr-lang/reasonr-dist" },
];

/** The platforms both tools are released for: os and arch as Go names them. */
const released = new Set(["linux/amd64", "linux/arm64", "darwin/arm64"]);

/** goPlatform is Node's platform and architecture as Go names them, or "" for one with no release. */
export function goPlatform(platform: string, arch: string): string {
  const os = { linux: "linux", darwin: "darwin" }[platform];
  const a = { x64: "amd64", arm64: "arm64" }[arch];
  const p = os && a ? `${os}/${a}` : "";
  return released.has(p) ? p : "";
}

/** asset is a tool's archive of a version for a platform (os/arch): reasonrd_0.8.0_linux_amd64.tar.gz. */
export function asset(tool: Tool, version: string, platform: string): string {
  return `${tool.name}_${version}_${platform.replace("/", "_")}.tar.gz`;
}

/** url is where a release's file is. */
export function url(tool: Tool, version: string, file: string): string {
  return `https://github.com/${tool.repo}/releases/download/v${version}/${file}`;
}

/** sums reads a SHA256SUMS file: the hex digest by file name. */
export function sums(text: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const line of text.split("\n")) {
    const m = /^([0-9a-f]{64})\s+\*?(\S+)\s*$/.exec(line.trim());
    if (m) out.set(m[2], m[1]);
  }
  return out;
}

/** check says what is wrong with an archive against its release's sums; "" — nothing. */
export function check(file: string, data: Buffer, list: Map<string, string>): string {
  const want = list.get(file);
  if (!want) return `${file} is not in the release's SHA256SUMS`;
  const got = createHash("sha256").update(data).digest("hex");
  return got === want ? "" : `${file}: its SHA-256 is ${got}, the release says ${want}`;
}

/** fetchBytes reads a URL; fetch follows GitHub's redirect to its storage. */
export async function fetchBytes(u: string): Promise<Buffer> {
  const resp = await fetch(u);
  if (!resp.ok) throw new Error(`${u}: HTTP ${resp.status}`);
  return Buffer.from(await resp.arrayBuffer());
}

/**
 * install puts the tools of version into dir (dir/<name>), each archive
 * checked; get reads a URL (fetchBytes, or the tests' stand-in). It
 * returns the tools' paths.
 */
export async function install(dir: string, version: string, platform: string, get = fetchBytes): Promise<Record<string, string>> {
  await fs.mkdir(dir, { recursive: true });
  const paths: Record<string, string> = {};
  for (const tool of tools) {
    const file = asset(tool, version, platform);
    const list = sums((await get(url(tool, version, "SHA256SUMS"))).toString("utf8"));
    const data = await get(url(tool, version, file));
    const wrong = check(file, data, list);
    if (wrong) throw new Error(wrong);
    const archive = path.join(dir, file);
    await fs.writeFile(archive, data);
    await run("tar", ["-xzf", archive, "-C", dir, tool.name]);
    await fs.rm(archive);
    paths[tool.name] = path.join(dir, tool.name);
    await fs.chmod(paths[tool.name], 0o755);
  }
  return paths;
}

/** installed are the tools in dir, or undefined when one is missing. */
export async function installed(dir: string): Promise<Record<string, string> | undefined> {
  const paths: Record<string, string> = {};
  for (const tool of tools) {
    const p = path.join(dir, tool.name);
    try {
      await fs.access(p);
    } catch {
      return undefined;
    }
    paths[tool.name] = p;
  }
  return paths;
}

/** onPath finds a command: itself when it is a path, else in a directory of PATH; "" — nowhere. */
export async function onPath(command: string, env: NodeJS.ProcessEnv = process.env): Promise<string> {
  const exts = process.platform === "win32" ? (env.PATHEXT ?? ".EXE").split(";") : [""];
  const dirs = command.includes(path.sep) || command.includes("/") ? [""] : (env.PATH ?? "").split(path.delimiter).filter(Boolean);
  for (const dir of dirs) {
    for (const ext of exts) {
      const p = path.join(dir, command + ext);
      try {
        const st = await fs.stat(p);
        if (st.isFile()) return p;
      } catch {
        // not here
      }
    }
  }
  return "";
}

function run(command: string, args: string[]): Promise<void> {
  return new Promise((resolve, reject) =>
    execFile(command, args, (err, _out, stderr) => (err ? reject(new Error(`${command} ${args.join(" ")}: ${stderr || err.message}`)) : resolve())),
  );
}
