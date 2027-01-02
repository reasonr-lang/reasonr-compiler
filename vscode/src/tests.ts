// The test explorer (plan 0051, G4): the model's tests and demos from the
// language server (reasonr.server.tests), run one or several by
// "reasonrd test --run", a failure shown at its step's line. A test marked
// @pending runs only when chosen itself (--pending); in a module's run it
// is skipped.
import * as cp from "child_process";
import * as path from "path";
import * as vscode from "vscode";
import { ExecuteCommandRequest, LanguageClient } from "vscode-languageclient/node";
import { failures } from "./failures";
import { reasonrd } from "./paths";

interface TestItem {
  name: string;
  uri: string;
  line: number;
  kind: string;
  pending?: string;
}

// A module's tests are keyed by the folder of its reasonr.yaml.
const moduleOf = new WeakMap<vscode.TestItem, string>();
// The reasons of the tests marked @pending.
const pendingOf = new WeakMap<vscode.TestItem, string>();

export function register(context: vscode.ExtensionContext, client: () => LanguageClient | undefined): vscode.TestController {
  const ctrl = vscode.tests.createTestController("reasonr", "ReasonR");
  context.subscriptions.push(ctrl);
  ctrl.resolveHandler = async () => {
    await discover(ctrl, client());
  };
  ctrl.refreshHandler = async () => {
    await discover(ctrl, client());
  };
  ctrl.createRunProfile("Run", vscode.TestRunProfileKind.Run, (req, token) => run(ctrl, req, token), true);
  ctrl.createRunProfile("Debug", vscode.TestRunProfileKind.Debug, async (req) => {
    // One test at a time, in the model's debugger (reasonrd debug).
    const it = req.include?.find((i) => moduleOf.has(i) && i.children.size === 0);
    const dir = it && moduleOf.get(it);
    if (!it || !dir) {
      return;
    }
    await vscode.debug.startDebugging(vscode.workspace.getWorkspaceFolder(vscode.Uri.file(dir)), {
      type: "reasonr",
      request: "launch",
      name: it.label,
      module: path.join(dir, "src"),
      test: it.label,
    });
  });
  context.subscriptions.push(
    vscode.workspace.onDidSaveTextDocument(async (doc) => {
      if (doc.languageId === "reasonr" && doc.fileName.endsWith(".test.rr")) {
        await discover(ctrl, client());
      }
    }),
  );
  return ctrl;
}

// discover asks the language server for each module's tests.
export async function discover(ctrl: vscode.TestController, c: LanguageClient | undefined): Promise<void> {
  if (!c) {
    return;
  }
  const modules = await vscode.workspace.findFiles("**/reasonr.yaml", "**/node_modules/**");
  for (const yaml of modules) {
    const dir = path.dirname(yaml.fsPath);
    const files = await vscode.workspace.findFiles(new vscode.RelativePattern(dir, "**/*.rr"), "**/node_modules/**", 1);
    if (files.length === 0) {
      continue;
    }
    let list: TestItem[];
    try {
      list = (await c.sendRequest(ExecuteCommandRequest.type, {
        command: "reasonr.server.tests",
        arguments: [files[0].toString()],
      })) as TestItem[];
    } catch {
      continue;
    }
    const root = ctrl.createTestItem(dir, path.basename(dir), yaml);
    moduleOf.set(root, dir);
    for (const t of list) {
      const uri = vscode.Uri.parse(t.uri);
      const item = ctrl.createTestItem(dir + "#" + t.name, t.name, uri);
      item.range = new vscode.Range(t.line, 0, t.line, 0);
      item.description = t.kind === "demo" ? "demo" : path.basename(uri.fsPath);
      if (t.pending) {
        item.description = "pending: " + t.pending;
        pendingOf.set(item, t.pending);
      }
      moduleOf.set(item, dir);
      root.children.add(item);
    }
    ctrl.items.add(root);
  }
}

// escape quotes a test's name as a regular expression.
function escape(name: string): string {
  return name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

async function run(ctrl: vscode.TestController, req: vscode.TestRunRequest, token: vscode.CancellationToken): Promise<void> {
  const tr = ctrl.createTestRun(req);
  const byModule = new Map<string, vscode.TestItem[]>();
  const pending = new Set<string>(); // the modules a chosen pending test runs in
  const add = (it: vscode.TestItem, chosen: boolean) => {
    if (it.children.size > 0) {
      it.children.forEach((c) => add(c, false));
      return;
    }
    const dir = moduleOf.get(it);
    if (!dir || req.exclude?.includes(it)) {
      return;
    }
    if (pendingOf.has(it)) {
      if (!chosen) {
        tr.skipped(it);
        return;
      }
      pending.add(dir);
    }
    byModule.set(dir, [...(byModule.get(dir) ?? []), it]);
  };
  (req.include ?? [...collect(ctrl.items)]).forEach((it) => add(it, req.include !== undefined));
  const command = reasonrd();
  for (const [dir, items] of byModule) {
    if (token.isCancellationRequested) {
      break;
    }
    items.forEach((it) => tr.started(it));
    const pattern = "^(" + items.map((it) => escape(it.label)).join("|") + ")$";
    const src = path.join(dir, "src");
    const args = ["test", "--run", pattern, ...(pending.has(dir) ? ["--pending"] : []), src];
    const out = await exec(command, args, dir, token);
    tr.appendOutput(out.replace(/\n/g, "\r\n"));
    const failed = failures(out, dir);
    for (const it of items) {
      const f = failed.get(it.label);
      if (f) {
        const msg = new vscode.TestMessage(f.message);
        if (f.file) {
          msg.location = new vscode.Location(vscode.Uri.file(f.file), new vscode.Position(Math.max(f.line - 1, 0), 0));
        }
        tr.failed(it, msg);
      } else if (/^ok\s/m.test(out)) {
        tr.passed(it);
      } else {
        tr.errored(it, new vscode.TestMessage(out.trim() || "the run failed"));
      }
    }
  }
  tr.end();
}

function* collect(items: vscode.TestItemCollection): Generator<vscode.TestItem> {
  const all: vscode.TestItem[] = [];
  items.forEach((it) => all.push(it));
  yield* all;
}

function exec(command: string, args: string[], cwd: string, token: vscode.CancellationToken): Promise<string> {
  return new Promise((resolve) => {
    const p = cp.execFile(command, args, { cwd, maxBuffer: 64 << 20 }, (err, stdout, stderr) => {
      resolve(stdout + stderr + (err && !stdout && !stderr ? String(err) : ""));
    });
    token.onCancellationRequested(() => p.kill());
  });
}
