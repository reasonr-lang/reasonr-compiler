// The failures of a run of reasonrd test, for the test explorer (plan
// 0051, G4): kept apart from the editor's API, so a plain test reads them.
import * as path from "path";

export interface Failure {
  message: string;
  file?: string;
  line: number;
}

// failures reads reasonrd test's output: "--- FAIL: name", then its
// lines, the first "file:line: …" naming the failed step.
export function failures(out: string, dir: string): Map<string, Failure> {
  const res = new Map<string, Failure>();
  const lines = out.split("\n");
  for (let i = 0; i < lines.length; i++) {
    const m = /^--- FAIL: (.*)$/.exec(lines[i]);
    if (!m) {
      continue;
    }
    const body: string[] = [];
    for (let j = i + 1; j < lines.length && /^\s/.test(lines[j]); j++) {
      body.push(lines[j].trim());
    }
    const f: Failure = { message: body.join("\n") || "failed", line: 0 };
    for (const b of body) {
      const loc = /^(\S+\.rr):(\d+):/.exec(b);
      if (loc) {
        f.file = path.isAbsolute(loc[1]) ? loc[1] : path.join(dir, loc[1]);
        f.line = Number(loc[2]);
        break;
      }
    }
    res.set(m[1].trim(), f);
  }
  return res;
}

