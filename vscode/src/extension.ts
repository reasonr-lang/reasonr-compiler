// The VS Code extension for ReasonR: it starts the language server
// "reasonr lsp", adds the commands "ReasonR: Format", "ReasonR: Explain command" and "ReasonR: Show scenario",
// and highlights ```rr blocks in the Markdown preview.
import * as vscode from "vscode";
import * as path from "path";
import * as highlight from "./highlight";
import * as tests from "./tests";
import * as toolset from "./toolset";
import { reasonrd, tools } from "./paths";
import {
  ExecuteCommandRequest,
  LanguageClient,
  LanguageClientOptions,
  ServerOptions,
} from "vscode-languageclient/node";

let client: LanguageClient | undefined;
let testController: vscode.TestController | undefined;

export async function activate(context: vscode.ExtensionContext): Promise<{ extendMarkdownIt: typeof highlight.extendMarkdownIt }> {
  context.subscriptions.push(
    vscode.commands.registerCommand("reasonr.format", () =>
      vscode.commands.executeCommand("editor.action.formatDocument"),
    ),
    vscode.commands.registerCommand("reasonr.explain", explain),
    vscode.commands.registerCommand("reasonr.scenario", scenario),
    vscode.commands.registerCommand("reasonr.restart", async () => {
      await stop();
      await start(context);
    }),
    vscode.workspace.onDidChangeConfiguration(async (e) => {
      if (e.affectsConfiguration("reasonr")) {
        await stop();
        await start(context);
      }
    }),
  );
  await highlight.load(context.extensionPath);
  testController = tests.register(context, () => client);
  // The model's debugger (plan 0051, G5): reasonrd debug speaks the Debug
  // Adapter Protocol on its stdin and stdout.
  context.subscriptions.push(
    vscode.debug.registerDebugAdapterDescriptorFactory("reasonr", {
      createDebugAdapterDescriptor: () => {
        return new vscode.DebugAdapterExecutable(reasonrd(), ["debug"]);
      },
    }),
  );
  // The Markdown preview activates the extension in any workspace; the
  // server starts where there is a model or once a *.rr file is opened.
  if ((await vscode.workspace.findFiles("**/reasonr.yaml", "**/node_modules/**", 1)).length > 0) {
    await start(context);
  } else {
    const opened = vscode.workspace.onDidOpenTextDocument(async (doc) => {
      if (doc.languageId === "reasonr" && !client) {
        opened.dispose();
        await start(context);
      }
    });
    context.subscriptions.push(opened);
  }
  return { extendMarkdownIt: highlight.extendMarkdownIt };
}

export function deactivate(): Thenable<void> | undefined {
  return stop();
}

let declined = false;

// ensureTools finds reasonr and reasonrd: the settings' paths, PATH, or the
// ones this extension downloaded (its own version, from the releases),
// asking before it downloads. Their directory goes first on the PATH of
// the editor's terminals, so reasonr and reasonrd work there too.
async function ensureTools(context: vscode.ExtensionContext): Promise<void> {
  const config = vscode.workspace.getConfiguration("reasonr");
  const set = (key: string, name: string) => (config.get<string>(key) || name) !== name;
  if (set("server.path", "reasonr") && set("test.command", "reasonrd")) return;
  if ((await toolset.onPath("reasonr")) && (await toolset.onPath("reasonrd"))) return;
  const version: string = context.extension.packageJSON.version;
  const dir = vscode.Uri.joinPath(context.globalStorageUri, "bin", version).fsPath;
  let paths = await toolset.installed(dir);
  if (!paths) {
    const platform = toolset.goPlatform(process.platform, process.arch);
    if (!platform) {
      vscode.window.showWarningMessage(`ReasonR: no release of reasonr and reasonrd for ${process.platform}/${process.arch}: build them with Go (go install github.com/reasonr-lang/reasonr-compiler/cmd/reasonr@v${version}) and set reasonr.server.path and reasonr.test.command.`);
      return;
    }
    if (declined) return;
    const answer = await vscode.window.showInformationMessage(
      `ReasonR: reasonr and reasonrd ${version} are not on this machine. Download them from the releases on GitHub?`, "Download", "Not now");
    if (answer !== "Download") {
      declined = true; // asked once a session; the setting's paths or PATH serve meanwhile
      return;
    }
    try {
      paths = await vscode.window.withProgress(
        { location: vscode.ProgressLocation.Notification, title: `ReasonR: downloading reasonr and reasonrd ${version}` },
        () => toolset.install(dir, version, platform),
      );
    } catch (err) {
      vscode.window.showErrorMessage(`ReasonR: the tools were not downloaded: ${err}`);
      return;
    }
  }
  tools.reasonr = paths.reasonr;
  tools.reasonrd = paths.reasonrd;
  context.environmentVariableCollection.prepend("PATH", path.dirname(paths.reasonr) + path.delimiter);
}

async function start(context: vscode.ExtensionContext): Promise<void> {
  await ensureTools(context);
  const config = vscode.workspace.getConfiguration("reasonr");
  const setPath = config.get<string>("server.path");
  const command = setPath && setPath !== "reasonr" ? setPath : tools.reasonr || "reasonr";
  const serverOptions: ServerOptions = { command, args: ["lsp"] };
  const clientOptions: LanguageClientOptions = {
    documentSelector: [{ scheme: "file", language: "reasonr" }],
    synchronize: {
      fileEvents: vscode.workspace.createFileSystemWatcher("**/*.rr"),
    },
  };
  client = new LanguageClient("reasonr", "ReasonR", serverOptions, clientOptions);
  try {
    await client.start();
    if (testController) {
      await tests.discover(testController, client);
    }
  } catch (err) {
    client = undefined;
    vscode.window.showErrorMessage(
      `ReasonR: could not start "${command} lsp": ${err}. Set the compiler path in the reasonr.server.path setting.`,
    );
  }
}

function stop(): Thenable<void> | undefined {
  const c = client;
  client = undefined;
  return c?.stop();
}

// explain shows a description of the method or type at the cursor (reasonr explain).
// scenario opens the scenario of the test at the cursor in words, as
// reasonr scenarios says it (plan 0057, T4), in the Markdown preview.
async function scenario(): Promise<void> {
  const editor = vscode.window.activeTextEditor;
  if (!editor || editor.document.languageId !== "reasonr") {
    return;
  }
  if (!client) {
    vscode.window.showErrorMessage("ReasonR: the language server is not running");
    return;
  }
  const uri = editor.document.uri.toString();
  const position = client.code2ProtocolConverter.asPosition(editor.selection.active);
  try {
    const text = await client.sendRequest(ExecuteCommandRequest.type, {
      command: "reasonr.server.scenario",
      arguments: [uri, position],
    });
    const doc = await vscode.workspace.openTextDocument({ content: String(text), language: "markdown" });
    await vscode.commands.executeCommand("markdown.showPreviewToSide", doc.uri);
  } catch (err) {
    vscode.window.showWarningMessage(`ReasonR: ${err instanceof Error ? err.message : err}`);
  }
}

async function explain(): Promise<void> {
  const editor = vscode.window.activeTextEditor;
  if (!editor || editor.document.languageId !== "reasonr") {
    return;
  }
  if (!client) {
    vscode.window.showErrorMessage("ReasonR: the language server is not running");
    return;
  }
  const uri = editor.document.uri.toString();
  const position = client.code2ProtocolConverter.asPosition(editor.selection.active);
  try {
    const text = await client.sendRequest(ExecuteCommandRequest.type, {
      command: "reasonr.server.explain",
      arguments: [uri, position],
    });
    const doc = await vscode.workspace.openTextDocument({ content: String(text), language: "plaintext" });
    await vscode.window.showTextDocument(doc, { viewColumn: vscode.ViewColumn.Beside, preview: true });
  } catch (err) {
    vscode.window.showWarningMessage(`ReasonR: ${err instanceof Error ? err.message : err}`);
  }
}
