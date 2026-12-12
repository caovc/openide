// Integration test of the actual packaged stdio server and a local R runtime.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const bin = fileURLToPath(new URL(
  "../../../.artifacts/integrations/r-language/io.github.caovc.r/bin/", import.meta.url,
));

async function* messages(output) {
  let bytes = Buffer.alloc(0);
  for await (const chunk of output) {
    bytes = Buffer.concat([bytes, chunk]);
    while (true) {
      const headerEnd = bytes.indexOf("\r\n\r\n");
      if (headerEnd < 0) break;
      const header = bytes.subarray(0, headerEnd).toString("ascii");
      const match = /^Content-Length:\s*(\d+)/im.exec(header);
      assert.ok(match, "expected LSP message on stdout");
      const end = headerEnd + 4 + Number(match[1]);
      if (bytes.length < end) break;
      yield JSON.parse(bytes.subarray(headerEnd + 4, end));
      bytes = bytes.subarray(end);
    }
  }
}

test("Ark serves a real R document over stdio", { timeout: 30_000 }, async (t) => {
  const root = mkdtempSync(join(tmpdir(), "openide-ark-"));
  const state = join(root, "state");
  const path = join(root, "数据.R");
  const text = "my_fun <- function(x) x + 1\nmy_fun(2)\nmean(c(1, 2))\nmea\n";
  const doc = { uri: pathToFileURL(path).href };
  writeFileSync(path, text);
  const exe = process.platform === "win32" ? "openide-ark-lsp.exe" : "openide-ark-lsp";
  const proc = spawn(join(bin, exe), [state], { cwd: root, stdio: ["pipe", "pipe", "inherit"] });
  const closed = once(proc, "close");
  async function waitForClose(ms) {
    let timer;
    try {
      const deadline = new Promise((resolve) => { timer = setTimeout(resolve, ms); });
      return await Promise.race([closed, deadline]);
    } finally {
      clearTimeout(timer);
    }
  }
  t.after(async () => {
    try {
      proc.stdin.end();
      if (await waitForClose(3000)) return;
      proc.kill("SIGTERM");
      if (await waitForClose(2000)) return;
      proc.kill("SIGKILL");
      assert.ok(await waitForClose(2000), "Ark adapter did not exit after SIGKILL");
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });
  const send = (message) => {
    const body = JSON.stringify({ jsonrpc: "2.0", ...message });
    proc.stdin.write(`Content-Length: ${Buffer.byteLength(body)}\r\n\r\n${body}`);
  };
  const inbox = messages(proc.stdout);
  async function receive(matches) {
    while (true) {
      const { value: message, done } = await inbox.next();
      assert.ok(!done, "unexpected Ark shutdown");
      if (matches(message)) return message;
      if (message.method && message.id !== undefined) {
        const settings = { "positron.r.diagnostics.enabled": true, "oak.sourceFetching.enabled": false };
        const result = message.method === "workspace/configuration"
          ? message.params.items.map(({ section }) => settings[section] ?? null)
          : null;
        send({ id: message.id, result });
      }
    }
  }
  let seq = 0;
  async function request(method, params) {
    const id = ++seq;
    send({ id, method, params });
    const reply = await receive((x) => !x.method && x.id === id);
    assert.equal(reply.error, undefined);
    return reply.result;
  }

  const init = await request("initialize", {
    processId: process.pid,
    rootUri: pathToFileURL(root).href,
    capabilities: { workspace: { configuration: true } },
  });
  assert.match(init.serverInfo.name, /Ark/);
  assert.ok(init.capabilities.completionProvider);
  assert.deepEqual(readdirSync(state), [], "registration file must be gone");
  send({ method: "initialized", params: {} });
  send({
    method: "textDocument/didOpen",
    params: { textDocument: { ...doc, version: 1, languageId: "r", text } },
  });
  const at = (line, character) => ({ textDocument: doc, position: { line, character } });
  const completions = await request("textDocument/completion", at(3, 3));
  const mean = (completions.items ?? completions).find((item) => item.label === "mean");
  assert.ok(mean, "expected completion for mean");
  const locations = await request("textDocument/definition", at(1, 2));
  assert.equal(fileURLToPath(locations[0].targetUri), path);
  assert.equal(locations[0].targetSelectionRange.start.line, 0);
  const hover = await request("textDocument/hover", at(2, 2));
  assert.match(hover.contents.value, /mean/);
  const help = await request("textDocument/signatureHelp", at(2, 5));
  assert.match(help.signatures[0].label, /^mean\(x/);
  const symbols = await request("textDocument/documentSymbol", { textDocument: doc });
  assert.ok(symbols.some(({ name }) => name === "my_fun"));
  send({
    method: "textDocument/didChange",
    params: { textDocument: { ...doc, version: 2 }, contentChanges: [{ text: "x <- )\n" }] },
  });
  await receive((x) => x.method === "textDocument/publishDiagnostics"
    && fileURLToPath(x.params.uri) === path
    && x.params.diagnostics.some((d) => d.range.start.line === 0 && d.range.start.character === 5));
  await request("shutdown");
  send({ method: "exit" });
  proc.stdin.end();
  assert.deepEqual(await waitForClose(5000), [0, null]);
});
