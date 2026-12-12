import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";
import { test } from "node:test";
import { join } from "node:path";

const server = join(import.meta.dirname, "../bin/Release/net10.0/OpenIDE.Sas.dll");
const file = { uri: "file:///source.sas" };

function frame(packet) {
  const data = Buffer.from(JSON.stringify({ jsonrpc: "2.0", ...packet }));
  return Buffer.concat([Buffer.from("Content-Length: " + data.length + "\r\n\r\n"), data]);
}

function run(messages) {
  const input = Buffer.concat([
    { id: 0, method: "initialize", params: { locale: "zh-CN" } },
    { method: "initialized", params: {} },
    ...messages,
    { id: 100, method: "shutdown" },
    { method: "exit" }
  ].map(frame));
  let buffer = execFileSync("dotnet", [server, "--lsp"], { input, timeout: 10000 });
  const packets = [];
  while (buffer.length) {
    const boundary = buffer.indexOf("\r\n\r\n");
    assert.ok(boundary > 0);
    const length = Number(buffer.subarray(0, boundary).toString().match(/Content-Length: (\d+)/i)[1]);
    packets.push(JSON.parse(buffer.subarray(boundary + 4, boundary + 4 + length)));
    buffer = buffer.subarray(boundary + 4 + length);
  }
  assert.equal(packets.shift().result.capabilities.hoverProvider, true);
  assert.deepEqual(packets.pop(), { jsonrpc: "2.0", id: 100, result: null });
  return packets;
}

function open(text) {
  return { method: "textDocument/didOpen", params: { textDocument: { ...file, version: 1, text, languageId: "sas" } } };
}

function at(id, name, line, character) {
  return { id, method: "textDocument/" + name, params: { textDocument: file, position: { line, character } } };
}

test("Procedure context, official documentation, function signatures and local DATA definitions", { timeout: 15000 }, () => {
  const [diagnostics, completion, hover, signature, definition, symbols, by] = run([
    open("data 売上;\r\nx=mean(1, 2);\r\nrun;\r\nproc means data=売上;\r\nclass region;\r\nrun;"),
    at(1, "completion", 3, 8),
    at(2, "hover", 3, 7),
    at(3, "signatureHelp", 1, 9),
    at(4, "definition", 3, 17),
    at(5, "documentSymbol", 0, 0),
    at(6, "completion", 4, 3)
  ]);
  assert.deepEqual(diagnostics.params.diagnostics, []);
  const means = completion.result.items.find(item => item.label === "MEANS");
  assert.equal(means.kind, 9);
  assert.deepEqual(means.textEdit.range, { start: { line: 3, character: 5 }, end: { line: 3, character: 10 } });
  assert.match(hover.result.contents.value, /descriptive statistics/);
  assert.match(signature.result.signatures[0].label, /^MEAN /);
  assert.deepEqual(definition.result.range.start, { line: 0, character: 5 });
  assert.deepEqual(symbols.result.map(item => item.name), ["売上", "means"]);
  assert.ok(by.result.items.some(item => item.label === "CLASS"));
});

test("UTF-16 diagnostics ignore comments, quoted strings and data, clear on edit and close", { timeout: 15000 }, () => {
  const line = "label a='🐱)'; x=(1;";
  const [opened, edited, closed] = run([
    open("data demo; /* ( */\ndatalines;\nfoo '(\n;\n" + line),
    { method: "textDocument/didChange", params: {
      textDocument: { ...file, version: 2 },
      contentChanges: [{ text: "data demo; x='a''b'; run;" }]
    } },
    { method: "textDocument/didChange", params: {
      textDocument: { ...file, version: 1 },
      contentChanges: [{ text: "x=(" }]
    } },
    { method: "textDocument/didClose", params: { textDocument: file } }
  ]);
  assert.equal(opened.params.diagnostics.length, 1);
  assert.deepEqual(opened.params.diagnostics[0].range.start, { line: 4, character: line.indexOf("(") });
  assert.equal(opened.params.diagnostics[0].message, "缺少右括号");
  assert.deepEqual(edited.params.diagnostics, []);
  assert.equal(edited.params.version, 2);
  assert.deepEqual(closed.params.diagnostics, []);
});

test("Macro and variable completion, method errors and incremental replacement", { timeout: 15000 }, () => {
  const [opened, macro, variable, unknown, edited] = run([
    open("%macro foo; %mend;\n%let table=a;\n%fo;\n&ta"),
    at(1, "completion", 2, 3),
    at(2, "completion", 3, 3),
    at("complex", "notSupported", 0, 0),
    { method: "textDocument/didChange", params: {
      textDocument: { ...file, version: 3 }, contentChanges: [
        { text: "run", range: { start: { line: 3, character: 0 }, end: { line: 3, character: 3 } } }
      ]
    } }
  ]);
  assert.deepEqual(opened.params.diagnostics, []);
  assert.ok(macro.result.items.some(item => item.label === "%foo"));
  assert.ok(variable.result.items.some(item => item.label === "&table"));
  assert.equal(unknown.id, "complex");
  assert.equal(unknown.error.code, -32601);
  assert.equal(edited.params.diagnostics.length, 1);
});

test("A qualified reference does not jump into a different library", { timeout: 15000 }, () => {
  const [opened, qualified, unqualified] = run([
    open("data work.demo; run;\ndata sample.demo; run;\nproc print data=sample.demo; run;\nproc print data=demo; run;"),
    at(1, "definition", 2, 24),
    at(2, "definition", 3, 18)
  ]);
  assert.deepEqual(opened.params.diagnostics, []);
  assert.equal(qualified.result.range.start.line, 1);
  assert.equal(unqualified.result.range.start.line, 0);
});

test("Qualified DATA completion replaces only the member in the named library", { timeout: 15000 }, () => {
  const [opened, partial, afterDot, other, unknown] = run([
    open("data work.demo; run; data b; set work.de;\n" +
         "data sample.detail; run; data WORK.DEMO; run;\n" +
         "set WoRk.;\nset sample.de;\nset missing.de;"),
    at(1, "completion", 0, 40),
    at(2, "completion", 2, 9),
    at(3, "completion", 3, 13),
    at(4, "completion", 4, 14)
  ]);
  assert.deepEqual(opened.params.diagnostics, []);
  assert.deepEqual(partial.result.items.map(item => item.label), ["demo"]);
  assert.deepEqual(partial.result.items[0].textEdit, {
    newText: "demo", range: { start: { line: 0, character: 38 }, end: { line: 0, character: 40 } }
  });
  assert.deepEqual(afterDot.result.items.map(item => item.label), ["demo", "b"]);
  assert.deepEqual(afterDot.result.items[0].textEdit, {
    newText: "demo", range: { start: { line: 2, character: 9 }, end: { line: 2, character: 9 } }
  });
  assert.deepEqual(other.result.items.map(item => item.label), ["detail"]);
  assert.deepEqual(unknown.result.items, []);
});
