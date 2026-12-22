// The tools' commands: the settings', else the ones the extension
// downloaded (extension.ts, ensureTools), else from PATH.
import * as vscode from "vscode";

/** The tools this extension downloaded; "" — none. */
export const tools = { reasonr: "", reasonrd: "" };

/** reasonrd is the engine's command: the setting's, else the downloaded one, else from PATH. */
export function reasonrd(): string {
  const set = vscode.workspace.getConfiguration("reasonr").get<string>("test.command");
  return set && set !== "reasonrd" ? set : tools.reasonrd || "reasonrd";
}
