// Integration test of the actual packaged stdio server and a local R runtime.
import assert from "node:assert/strict";
import { execFileSync, spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, watch, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const bin = fileURLToPath(new URL(
  "../../../.artifacts/integrations/r-language/io.github.caovc.r/bin/", import.meta.url,
));

test("The archived R plugin matches the installed console and language adapter", { timeout: 20000 }, t => {
  const windows = process.platform === "win32";
  const target = (windows ? "windows" : process.platform) + "-" + process.arch;
  const source = JSON.parse(readFileSync(new URL("io.github.caovc.r/plugin.json", import.meta.url)));
  const archive = join(bin, "..", "..", source.id + "-" + source.version + "-" + target + ".zip");
  const manifest = JSON.parse(readFileSync(join(bin, "..", "plugin.json")));
  const entry = source.id + "/plugin.json";
  const archived = windows
    ? execFileSync("tar.exe", ["-xOf", archive, entry], { timeout: 5000 })
    : execFileSync("unzip", ["-p", archive, entry], { timeout: 5000 });
  assert.deepEqual(JSON.parse(archived), manifest);
  assert.equal(manifest.id, source.id);
  assert.equal(manifest.version, source.version);
  const adapter = windows ? "openide-ark-lsp.exe" : "openide-ark-lsp";
  assert.equal(manifest.languageServers[0].launch.path, "bin/" + adapter);
  assert.equal(manifest.debugAdapters[0].launch.process.launch.path, "bin/" + adapter);
  // Exercise session argument handling without creating a kernel or using
  // a real project's credentials. Old adapters only understand --dap.
  const root = mkdtempSync(join(tmpdir(), "openide-ark-release-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const probe = spawnSync(join(bin, adapter), ["--session", join(root, "missing")],
    { cwd: root, timeout: 5000, encoding: "utf8" });
  assert.ifError(probe.error);
  assert.equal(probe.status, 1);
  assert.match(probe.stderr, /private .*session directory/);
  assert.deepEqual(readdirSync(root), []);
});

async function* messages(output) {
  let bytes = Buffer.alloc(0);
  for await (const chunk of output) {
    bytes = Buffer.concat([bytes, chunk]);
    while (true) {
      const headerEnd = bytes.indexOf("\r\n\r\n");
      if (headerEnd < 0) break;
      const header = bytes.subarray(0, headerEnd).toString("ascii");
      const match = /^Content-Length:\s*(\d+)/im.exec(header);
      assert.ok(match, "expected protocol message on stdout");
      const end = headerEnd + 4 + Number(match[1]);
      if (bytes.length < end) break;
      yield JSON.parse(bytes.subarray(headerEnd + 4, end));
      bytes = bytes.subarray(end);
    }
  }
}

function startAdapter(t, root, args, env = process.env) {
  const exe = process.platform === "win32" ? "openide-ark-lsp.exe" : "openide-ark-lsp";
  const proc = spawn(join(bin, exe), args, { cwd: root, env, stdio: ["pipe", "pipe", "inherit"] });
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
    const body = JSON.stringify(message);
    proc.stdin.write(`Content-Length: ${Buffer.byteLength(body)}\r\n\r\n${body}`);
  };
  return { proc, send, waitForClose, inbox: messages(proc.stdout) };
}

test("Ark serves a real R document over stdio", { timeout: 30_000 }, async (t) => {
  const root = mkdtempSync(join(tmpdir(), "openide-ark-"));
  const state = join(root, "state");
  const path = join(root, "数据.R");
  const text = "my_fun <- function(x) x + 1\nmy_fun(2)\nmean(c(1, 2))\nmea\n";
  const doc = { uri: pathToFileURL(path).href };
  writeFileSync(path, text);
  const { proc, send: write, waitForClose, inbox } = startAdapter(t, root, [state]);
  const send = message => write({ jsonrpc: "2.0", ...message });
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

// IOPub events may race their control replies. Wait for the requested DAP
// message without losing an earlier stop, breakpoint verification or output.
async function debugScript(t, code, { conditionInfo = false, live } = {}) {
  const root = live?.root ?? mkdtempSync(join(tmpdir(), "openide-ark-dap-"));
  const state = join(root, "state");
  const program = join(root, process.platform === "win32" ? "分析 ' sample.R" : '分析 "sample" \' study.R');
  writeFileSync(program, code);
  const env = { ...process.env };
  if (conditionInfo) env.OPENIDE_ARK_EXCEPTION_INFO = "1";
  else delete env.OPENIDE_ARK_EXCEPTION_INFO;
  const { send, inbox, waitForClose } = live ? live.debug() : startAdapter(t, root, ["--dap", state], env);
  let seq = 0, received = 0;
  const pending = [];
  const output = { stdout: "", stderr: "" };
  async function receive(matches, label) {
    const index = pending.findIndex(matches);
    if (index >= 0) return pending.splice(index, 1)[0];
    for (let count = 0; count < 100; count++) {
      let timer;
      const timeout = new Promise((_, reject) => {
        timer = setTimeout(() => reject(new Error("DAP timeout waiting for " + label)), 20000);
      });
      const { value: msg, done } = await Promise.race([inbox.next(), timeout]).finally(() => clearTimeout(timer));
      assert.ok(!done, "DAP exited while waiting for " + label);
      assert.equal(msg.seq, ++received);
      if (msg.event === "output") output[msg.body.category] += msg.body.output;
      if (matches(msg)) return msg;
      if (msg.event !== "output") pending.push(msg);
    }
    assert.fail("too many messages before " + label);
  }
  async function request(command, args = {}, expected = true) {
    const id = ++seq;
    send({ type: "request", seq: id, command, arguments: args });
    const reply = await receive(x => x.type === "response" && x.request_seq === id, command);
    assert.equal(reply.command, command);
    assert.equal(reply.success, expected, reply.message);
    return reply.body;
  }
  const event = async (name) => (await receive(x => x.event === name, name)).body;
  const capabilities = await request("initialize", {
    adapterID: "r", linesStartAt1: true, columnsStartAt1: true, pathFormat: "path", supportsVariableType: true,
  });
  assert.ok(capabilities.supportsConfigurationDoneRequest);
  assert.ok(capabilities.supportsTerminateRequest);
  assert.equal(capabilities.supportsRestartRequest, false);
  if (!live) assert.deepEqual(readdirSync(state), []);
  async function detached() {
    if (live) {
      assert.ok((await inbox.next()).done, "expected the console to acknowledge detachment");
    } else {
      assert.deepEqual(await waitForClose(5000), [0, null]);
      assert.deepEqual(readdirSync(state), []);
    }
  }
  const launch = async (line, filters) => {
    await request("launch", { program, cwd: root });
    await event("initialized");
    if (filters) await request("setExceptionBreakpoints", { filters });
    if (line) {
      const { breakpoints } = await request("setBreakpoints", {
        source: { path: program }, breakpoints: [{ line }],
      });
      assert.equal(breakpoints[0].line, line);
    }
    await request("configurationDone");
  };
  const finish = async (exitCode) => {
    assert.equal((await event("exited")).exitCode, exitCode);
    await event("terminated");
    await detached();
  };
  const waitForStdout = async marker => {
    if (!output.stdout.includes(marker)) {
      await receive(m => m.event === "output" && output.stdout.includes(marker), marker);
    }
  };
  return { event, request, send, launch, finish, detached, output, program, root, capabilities, waitForStdout };
}

test("DAP steps through a real R script, inspects locals and watches, and flushes output", { timeout: 60000 }, async t => {
  const script = [
    "add <- function(p, q) {",
    "  result <- p + q",
    "  result",
    "}",
    "run <- function(x) {",
    "  y <- 2",
    "  z <- add(x, y)",
    "  print(z * 2)",
    "}",
    "run(3)",
    'message("message marker")',
    'cat("stderr marker\\n", file = stderr())',
    'cat("stdout marker\\n")',
    "",
  ].join("\n");
  const { event, request, launch, finish, output, program } = await debugScript(t, script);
  await launch(6);
  assert.equal((await event("breakpoint")).breakpoint.verified, true);
  async function stopped() {
    assert.equal((await event("stopped")).threadId, 1);
    const { stackFrames } = await request("stackTrace", { threadId: 1 });
    assert.equal(stackFrames[0].source.path, program);
    assert.ok(stackFrames.every(f => !f.source?.path || !f.source.path.startsWith("ark:")));
    return stackFrames[0];
  }
  let frame = await stopped();
  assert.equal(frame.line, 6);
  assert.equal((await request("threads")).threads[0].id, 1);
  const { scopes } = await request("scopes", { frameId: frame.id });
  const { variables } = await request("variables", { variablesReference: scopes[0].variablesReference });
  assert.equal(variables.find(v => v.name === "x").value, "3");
  await request("next", { threadId: 1 });
  frame = await stopped();
  assert.equal(frame.line, 7);
  const watch = await request("evaluate", { expression: "x + y", frameId: frame.id, context: "watch" });
  assert.equal(watch.result, "5");
  await request("stepIn", { threadId: 1 });
  assert.match((await stopped()).name, /add/);
  await request("stepOut", { threadId: 1 });
  assert.equal((await stopped()).line, 8);
  await request("continue", { threadId: 1 });
  await finish(0);
  assert.match(output.stdout, /10[\s\S]*stdout marker/);
  assert.match(output.stderr, /stderr marker/);
  assert.match(output.stdout + output.stderr, /message marker/);
});

test("DAP stops at browser() without a line breakpoint", { timeout: 45000 }, async t => {
  const { event, request, launch, finish, program, output } = await debugScript(t, [
    "caller <- function() {",
    "  marker <- 7",
    "  browser()",
    '  cat("marker =", marker, "\\n")',
    "}",
    "caller()",
    "",
  ].join("\n"));
  await launch();
  const { threadId } = await event("stopped");
  const { stackFrames } = await request("stackTrace", { threadId });
  const frame = stackFrames.find(f => f.source?.path === program && f.line === 3 && f.name.includes("caller"));
  assert.ok(frame);
  const { scopes } = await request("scopes", { frameId: frame.id });
  const { variables } = await request("variables", { variablesReference: scopes[0].variablesReference });
  assert.equal(variables.find(v => v.name === "marker")?.value, "7");
  await request("continue", { threadId });
  await finish(0);
  assert.match(output.stdout, /marker = 7/);
});

test("DAP counts only matching R hits and logs later matches without stopping", { timeout: 45000 }, async t => {
  const { event, request, finish, program, root, output, capabilities } = await debugScript(t, [
    "sumup <- function() {",
    "  x <- 0",
    "  for (i in 1:8) {",
    "    x <- x + i",
    "    invisible(x)",
    "  }",
    '  cat("sum =", x, "\\n")',
    "}",
    "sumup()",
    "",
  ].join("\n"));
  assert.ok(capabilities.supportsConditionalBreakpoints && capabilities.supportsHitConditionalBreakpoints && capabilities.supportsLogPoints);
  await request("launch", { program, cwd: root });
  await event("initialized");
  await request("setBreakpoints", {
    source: { path: program },
    breakpoints: [
      { line: 4, condition: "i %% 2 == 0", hitCondition: "3" },
      { line: 5, condition: "i %% 2 == 1", hitCondition: "2", logMessage: "odd {i}" },
    ],
  });
  await request("configurationDone");
  // The third and fourth even iterations suspend. A log point on the
  // second and later odd iterations prints its expression and runs on.
  for (const expected of ["6L", "8L"]) {
    const { threadId } = await event("stopped");
    const { stackFrames: [frame] } = await request("stackTrace", { threadId });
    assert.equal(frame.source.path, program);
    assert.equal(frame.line, 4);
    const { result } = await request("evaluate", { expression: "i", frameId: frame.id, context: "watch" });
    assert.equal(result, expected);
    await request("continue", { threadId });
  }
  await finish(0);
  assert.match(output.stdout, /sum = 36/);
  assert.deepEqual((output.stdout + output.stderr).match(/odd \d+/g), ["odd 3", "odd 5", "odd 7"]);
});

test("DAP resolves blank and multiline breakpoints and rejects a closing brace", { timeout: 45000 }, async t => {
  const { event, request, finish, program, root } = await debugScript(t, [
    "score <- function(x) {",
    "",
    "  total <- sum(",
    "    x,",
    "    1",
    "  )",
    "  round(total)",
    "}",
    "score(8)",
    "",
  ].join("\n"));
  await request("launch", { program, cwd: root });
  await event("initialized");
  const requested = [2, 4, 6, 8];
  const { breakpoints } = await request("setBreakpoints", {
    source: { path: program }, breakpoints: requested.map(line => ({ line })),
  });
  assert.deepEqual(breakpoints.map(b => b.line), requested);
  assert.ok(breakpoints.every(b => !b.verified));
  await request("configurationDone");

  // Ark verifies previously requested positions as it loads the script.
  // Reports from a common expression may arrive in any order.
  const reports = new Map();
  for (const _ of requested) {
    const { breakpoint } = await event("breakpoint");
    reports.set(breakpoint.id, breakpoint);
  }
  for (const { id, line } of breakpoints) {
    const report = reports.get(id);
    assert.ok(report, "missing breakpoint report for requested line " + line);
    if (line === 8) {
      assert.equal(report.verified, false);
      assert.match(report.message, /closing|brace/i);
    } else {
      assert.equal(report.verified, true);
      assert.equal(report.line, 3);
    }
  }
  const { threadId } = await event("stopped");
  const { stackFrames } = await request("stackTrace", { threadId });
  assert.equal(stackFrames[0].source.path, program);
  assert.equal(stackFrames[0].line, 3);
  await request("continue", { threadId });
  await finish(0);
});

test("DAP scopes, watches and one-off expressions follow the selected R frame", { timeout: 45000 }, async t => {
  const { event, request, launch, finish, program } = await debugScript(t, [
    "score <- function(x) {",
    "  x <- 2",
    "  print(x)",
    "}",
    "outer <- function(x) {",
    "  x <- 9",
    "  score(x + 1)",
    "}",
    "outer(8)",
    "",
  ].join("\n"));
  await launch(3);
  await event("stopped");
  const { stackFrames: [inner, outer] } = await request("stackTrace", { threadId: 1 });
  assert.match(inner.name, /score/);
  assert.match(outer.name, /outer/);
  assert.notEqual(inner.id, outer.id);
  for (const [frame, line, expected] of [[inner, 3, "2"], [outer, 7, "9"], [inner, 3, "2"]]) {
    assert.equal(frame.source.path, program);
    assert.equal(frame.line, line);
    const { scopes } = await request("scopes", { frameId: frame.id });
    const { variables } = await request("variables", { variablesReference: scopes[0].variablesReference });
    assert.equal(variables.find(v => v.name === "x")?.value, expected);
    for (const context of ["watch", "repl"]) {
      const { result } = await request("evaluate", { frameId: frame.id, expression: "x", context });
      assert.equal(result, expected);
    }
  }
  await request("continue", { threadId: 1 });
  await finish(0);
});

test("DAP warning and error stops carry the condition and the R caller", { timeout: 45000 }, async t => {
  const { event, request, launch, finish, program, capabilities, output } = await debugScript(t, [
    "score <- function(x) {",
    "  x <- 2",
    '  warning("low score")',
    '  cat("continued after warning\\n")',
    '  stop("score rejected")',
    "}",
    "score(8)",
    "",
  ].join("\n"));
  const filters = capabilities.exceptionBreakpointFilters.map(f => f.filter);
  for (const filter of ["error", "warning", "interrupt"]) assert.ok(filters.includes(filter));
  assert.equal(capabilities.supportsExceptionInfoRequest, false);
  await launch(undefined, ["warning", "error"]);
  for (const [line, description] of [[3, "low score"], [5, "score rejected"]]) {
    const stop = await event("stopped");
    assert.equal(stop.reason, "exception");
    assert.equal(stop.description, description);
    await request("exceptionInfo", { threadId: stop.threadId }, false);
    const { stackFrames } = await request("stackTrace", { threadId: stop.threadId });
    const caller = stackFrames.find(f => f.source?.path === program && f.line === line);
    assert.match(caller?.name, /score/);
    const { result } = await request("evaluate", { expression: "x", frameId: caller.id, context: "watch" });
    assert.equal(result, "2");
    await request("continue", { threadId: stop.threadId });
  }
  await finish(1);
  assert.match(output.stdout, /continued after warning/);
  assert.match(output.stderr, /score rejected/);
});

test("DAP pause interrupts a running R loop and keeps termination available", { timeout: 45000 }, async t => {
  const { event, request, launch, waitForStdout, finish, program, output } = await debugScript(t, [
    "bounded <- function() {",
    "  limit <- proc.time()[3] + 15",
    "  marker <- 7",
    '  cat("loop ready\\n")',
    "  while (proc.time()[3] < limit) {",
    "    invisible(marker)",
    "  }",
    '  cat("loop ended\\n")',
    "}",
    "bounded()",
    "",
  ].join("\n"));
  await launch();
  await waitForStdout("loop ready");
  // The running session has no stopped thread ID. Only the asynchronous
  // stopped event confirms that R has actually suspended execution.
  await request("pause", { singleThread: false });
  const stop = await event("stopped");
  assert.equal(stop.threadId, 1);
  const { stackFrames } = await request("stackTrace", { threadId: stop.threadId });
  const caller = stackFrames.find(f => f.source?.path === program && f.name.includes("bounded"));
  assert.ok(caller);
  const { result } = await request("evaluate", { frameId: caller.id, expression: "marker", context: "watch" });
  assert.equal(result, "7");
  await request("terminate");
  await finish(0);
  assert.doesNotMatch(output.stdout, /loop ended/);
});

for (const enabled of [false, true]) {
  test(`DAP interrupt filter ${enabled ? "pauses" : "propagates"} a real R interrupt`, {
    timeout: 45000,
    skip: process.platform !== "linux" && "Linux Ark signal handling",
  }, async t => {
    // Only the disposable test interpreter signals itself. No PID comes
    // from the host or an active console. Bound the loop even on failure.
    const { event, request, launch, finish, program, output } = await debugScript(t, [
      "bounded <- function() {",
      "  marker <- 7",
      "  pid <- Sys.getpid()",
      "  stopifnot(pid > 1L)",
      '  cat("sending interrupt\\n")',
      "  tools::pskill(pid, tools::SIGINT)",
      "  limit <- proc.time()[3] + 1",
      "  while (proc.time()[3] < limit) invisible(marker)",
      '  cat("continued after interrupt\\n")',
      "}",
      "bounded()",
      "",
    ].join("\n"));
    await launch(undefined, enabled ? ["interrupt"] : []);
    if (enabled) {
      // Ark can report this as a step without condition text.
      const stop = await event("stopped");
      const { stackFrames } = await request("stackTrace", { threadId: stop.threadId });
      const frame = stackFrames.find(f => f.source?.path === program && f.name.includes("bounded"));
      assert.ok(frame);
      const { result } = await request("evaluate", { frameId: frame.id, expression: "marker", context: "watch" });
      assert.equal(result, "7");
      await request("continue", { threadId: stop.threadId });
    }
    await finish(0);
    assert.match(output.stdout, /sending interrupt/);
    assert.equal(output.stdout.includes("continued after interrupt"), enabled);
  });
}

test("DAP rejects invalid targets and can terminate a paused script", { timeout: 45000 }, async t => {
  const { request, launch, event, finish, root, output } = await debugScript(t,
    'a <- 1\nb <- a + 2\ncat("should never execute")\n');
  const other = join(root, "not-r.txt");
  writeFileSync(other, 'stop("not an R file")');
  await request("launch", { program: other, cwd: root }, false);
  await request("attach", {}, false);
  await request("evaluate", { expression: "1 + 2", context: "watch" }, false);
  await launch(2);
  await event("stopped");
  await request("terminate");
  await finish(0);
  assert.doesNotMatch(output.stdout, /should never execute/);
});

// DAP is an exclusive dialogue on the private console pipes. Fragment
// requests inside a header to exercise streaming in both directions.
function debugConsole(t) {
  const root = mkdtempSync(join(tmpdir(), "openide-console-dap-"));
  const dir = join(root, "session");
  mkdirSync(dir, { mode: 0o700 });
  writeFileSync(join(dir, "session.R"), readFileSync(new URL("../session/session.R", import.meta.url)));
  const { proc, waitForClose } = startAdapter(t, root, ["--session", dir], {
    ...process.env, OPENIDE_REPLY_PREFIX: "tag:", OPENIDE_ARK_ATTACH: "",
  });
  const lines = createInterface({ input: proc.stdout })[Symbol.asyncIterator]();
  let id = 0;
  function write(data) {
    proc.stdin.write(JSON.stringify({ id, ...data }) + "\n");
  }
  async function read() {
    for (;;) {
      const { done, value } = await lines.next();
      assert.ok(!done, "unexpected console shutdown");
      if (!value) continue;
      assert.ok(value.startsWith("tag:"));
      const frame = JSON.parse(value.slice(4));
      assert.equal(frame.id, id);
      return frame;
    }
  }
  async function request(data) {
    ++id;
    write(data);
    const frame = await read();
    assert.equal(frame.ok, true, frame.error);
    return frame;
  }
  async function call(op, code) {
    return (await request({ op, code })).output;
  }
  function debug() {
    ++id;
    write({ op: "arkDebug" });
    async function* data() {
      for (;;) {
        const m = await read();
        if (!m.debug) {
          assert.equal(m.ok, true, "console debugger did not detach");
          return;
        }
        yield Buffer.from(m.debug, "base64");
      }
    }
    const inbox = messages(data());
    const send = msg => {
      const body = JSON.stringify(msg);
      const packet = Buffer.from(`Content-Length: ${Buffer.byteLength(body)}\r\n\r\n${body}`);
      for (const part of [packet.subarray(0, 3), packet.subarray(3)]) {
        write({ op: "arkDebugInput", debug: part.toString("base64") });
      }
    };
    return { send, inbox };
  }
  function eof(partial = "") {
    if (partial) write({ op: "arkDebugInput", debug: Buffer.from(partial).toString("base64") });
    write({ op: "arkDebugEnd" });
  }
  return { root, call, request, debug, waitForClose, eof };
}

test("ordinary paused watches do not invoke a masked namespace operator", { timeout: 45000 }, async t => {
  const live = debugConsole(t);
  await live.call("start");
  const d = await debugScript(t, [
    "hits <- 0",
    "outer <- function() {",
    "  ns <- get('::', envir = baseenv())",
    "  makeActiveBinding('::', function() { hits <<- hits + 1L; ns }, environment())",
    "  inner <- function() {",
    "    localValue <- 42",
    "    browser()",
    "  }",
    "  inner()",
    "}",
    "outer()",
  ].join("\n"), { live });
  await d.launch();
  const { threadId } = await d.event("stopped");
  const { stackFrames } = await d.request("stackTrace", { threadId });
  const frame = stackFrames.find(f => f.name.startsWith("inner("));
  assert.ok(frame);
  const evaluate = async expression => (await d.request("evaluate", {
    frameId: frame.id, expression, context: "watch",
  })).result;
  const before = Number(await evaluate("hits"));
  assert.ok(Number.isFinite(before));
  assert.match(await evaluate('"{if}"'), /[{]if[}]/);
  assert.equal(await evaluate("localValue # for later"), "42");
  assert.equal(Number(await evaluate("hits")), before);
  assert.equal(await evaluate("base::evalq(function(x) { x }, NULL, NULL)(localValue)"), "42");
  assert.equal(Number(await evaluate("hits")), before + 1);
  await d.request("continue", { threadId });
  await d.finish(0);
  await live.call("stop");
  assert.deepEqual(await live.waitForClose(5000), [0, null]);
});

test("DAP View pins local and overwritten tables to the next console reply", { timeout: 60000 }, async t => {
  const live = debugConsole(t);
  await live.call("start");
  const debug = async (code, livePreviewIDs = []) => {
    const script = await debugScript(t, code, { live });
    await script.launch();
    await script.finish(0);
    const r = await live.request({ op: "objects", afterDebug: true, livePreviewIDs });
    assert.equal(r.table.previewID, String(r.id));
    assert.ok(!r.table.refreshable);
    return r.table;
  };
  const rows = async (page, offset, livePreviewIDs = [page.previewID]) => {
    const r = await live.request({
      op: "table", name: page.name, previewID: page.previewID, offset, limit: 1, livePreviewIDs,
    });
    assert.equal(r.table.offset, offset);
    return r.table.rows[0];
  };

  const local = await debug([
    "demo <- data.frame(id=999L)",
    "see <- function() {",
    "  demo <- data.frame(id=1:220)",
    "  View(demo, 'Local rows')",
    "  demo$id <- 0L",
    "}",
    "see()",
  ].join("\n"));
  assert.equal(local.name, "Local rows");
  assert.deepEqual(local.rows[0], ["1"]);
  assert.deepEqual(await rows(local, 160), ["161"]);
  const global = await debug([
    "View(data.frame(wrong=1L))",
    "View(demo)",
    "rm(demo)",
    "calls <- 0L",
    "makeActiveBinding('demo',function(){calls <<- calls + 1L; stop('forced')}, .GlobalEnv)",
  ].join("\n"), [local.previewID]);
  const both = [local.previewID, global.previewID];
  assert.equal(global.name, "demo");
  assert.deepEqual(await rows(global, 0, both), ["999"]);
  assert.deepEqual(await rows(local, 217, both), ["218"]);
  const quiet = await live.request({ op: "objects", afterDebug: true, livePreviewIDs: both });
  assert.ok(!quiet.table && !quiet.widget);
  assert.equal(await live.call("execute", "cat(calls)"), "0");

  // Discover the optional package without loading it before the first View.
  if (await live.call("execute", 'cat(nzchar(system.file(package="data.table")))') === "TRUE") {
    for (const create of ["data.frame", "data.table::data.table", "data.frame"]) {
      const page = await debug([
        `numbers <- ${create}(id=1:200, group=rep(7L,200))`,
        "View(numbers)",
        "data.table::set(numbers, i=175L, j='group', value=99L)",
        "data.table::setnames(numbers,'id','other')",
      ].join("\n"));
      assert.deepEqual(await rows(page, 174), ["175", "7"]);
      assert.equal(page.columns[0].name, "id");
    }
  }
  await live.call("stop");
  assert.deepEqual(await live.waitForClose(5000), [0, null]);
});

test("DAP plot refresh collects pages once without re-running drawing code", { timeout: 90000 }, async t => {
  const live = debugConsole(t);
  await live.call("start");
  const debug = async code => {
    const script = await debugScript(t, code, { live });
    await script.launch();
    await script.finish(0);
    return live.request({ op: "objects", afterDebug: true });
  };
  const run = code => live.request({ op: "execute", code });
  const first = await run("marker <- 0L; plot(1:3)");
  const series = await debug("for (i in 1:28) plot(1:i)");
  assert.equal(series.plots.length, 25);
  assert.equal(new Set(series.plots).size, 25);
  assert.ok(!series.plots.includes(first.plots[0]));
  assert.equal(readFileSync(first.plots[0])[0], 0x89, "an older editor may still use this PNG");
  assert.equal((await live.request({ op: "objects", afterDebug: true })).plots.length, 0);
  assert.equal((await run("points(2, 1)")).plots.length, 1);

  const custom = [
    "plot(1:4)",
    "recordGraphics({ assign('marker', marker + 1L, envir=.GlobalEnv); points(2,1) }, list(), .GlobalEnv)",
  ].join("\n");
  const missed = await debug(custom);
  assert.equal(missed.debugPlotSkipped, true);
  assert.equal(missed.plots.length, 0);
  await run("par(mar=c(3,3,3,3)); points(2,2)");
  assert.equal((await run("cat(marker)")).output, "1");
  assert.equal((await run("plot(4:1)")).plots.length, 1);
  assert.equal((await run("cat(marker)")).output, "1");

  // Even an inactive screen device may contain a recorded expression.
  await debug(custom + "\npdf(tempfile())");
  await run("dev.off()");
  await run("points(1, 1)");
  assert.equal((await run("cat(marker)")).output, "2");
  assert.equal((await run("plot(1:2)")).plots.length, 1);
  assert.equal((await run("cat(marker)")).output, "2");

  // A subplot or overlay runs before.plot.new without clearing the page.
  for (const [layout, next] of [
    ["par(mfrow=c(1,2))", "plot(1:2)"],
    ["par(mfrow=c(1,1))", "par(new=TRUE); plot(1:3,axes=FALSE)"],
  ]) {
    await run("marker <- 0L");
    await debug([layout, custom].join("\n"));
    await run(next);
    assert.equal((await run("cat(marker)")).output, "1");
    await run("par(mfrow=c(1,1))");
    assert.equal((await run("plot(3:1)")).plots.length, 1);
    assert.equal((await run("cat(marker)")).output, "1");
  }

  // The user can close our device and reuse its slot for a different PNG.
  // Its display list still belongs to their file, even with recording on.
  const file = await debug([
    "dev.off()",
    "out <- tempfile(fileext = '.png')",
    "png(out)",
    "dev.control(displaylist = 'enable')",
    "plot(5:8)",
  ].join("\n"));
  assert.equal(file.plots.length, 0);
  assert.equal((await run("points(1, 6)")).plots.length, 0);
  await run("dev.off(); stopifnot(file.size(out) > 0)");
  assert.equal((await run("plot(1:4)")).plots.length, 1);
  await live.call("stop");
  assert.deepEqual(await live.waitForClose(5000), [0, null]);
});

test("DAP in an interactive Ark console retains its PID and drops old breakpoints", { timeout: 90000 }, async t => {
  const live = debugConsole(t);
  await live.call("start");
  const run = code => live.call("execute", code);
  const pid = await run("stopifnot(interactive()); secret_1 <- 41L; setwd(tempdir()); here <- getwd(); cat(Sys.getpid())");
  assert.match(pid, /^\d+$/);
  const code = [
    "compute <- function(x) {",
    "  localValue <- x + 1",
    "  cat(localValue)",
    "  localValue",
    "}",
    "answer <- compute(secret_1)",
  ].join("\n");
  const first = await debugScript(t, code, { live });
  await first.launch(3, ["warning"]);
  await first.event("stopped");
  const { stackFrames } = await first.request("stackTrace", { threadId: 1 });
  assert.equal(stackFrames[0].line, 3);
  const evaluate = (expression, expected = true) =>
    first.request("evaluate", { expression, frameId: stackFrames[0].id, context: "watch" }, expected);
  assert.equal((await evaluate('{fromBlock <- localValue + 1L; fromBlock}')).result, "43");
  assert.equal((await evaluate('if (fromBlock > 40) {fromBlock + 1L} else 1L')).result, "44");
  assert.match((await evaluate('/print {paste("}", "if", fromBlock)}')).result, /} if 43/);
  await evaluate("browser()", false);
  await evaluate("{preventPartial <- 1L; for (i in 1:2) i}", false);
  await evaluate("((base::browser))()", false);
  await evaluate("(function() browser())()", false);
  assert.equal((await evaluate('exists("preventPartial", inherits = FALSE)')).result, "FALSE");
  first.send({ type: "request", command: "evaluate", seq: 1001, arguments: {
    expression: "queuedValue <- localValue", frameId: stackFrames[0].id, context: "watch",
  } });
  const evaluated = await first.request("evaluate", { expression: "queuedValue", frameId: stackFrames[0].id, context: "watch" });
  assert.equal(evaluated.result, "42");
  await first.request("continue", { threadId: 1 });
  await first.finish(0);
  assert.equal(await run("stopifnot(getwd() == here, answer == 42); cat(Sys.getpid())"), pid);
  // Same bytes and path. A lingering breakpoint would interrupt execution.
  const again = await debugScript(t, code, { live });
  await again.launch();
  await again.finish(0);
  assert.match(again.output.stdout, /42/);
  const condition = await debugScript(t, "warning('no stale filter')", { live });
  await condition.launch();
  await condition.finish(0);
  for (const action of ["terminate", "disconnect", "eof", "partial", "running", "resume"]) {
    const step = action === "running" ? 'cat("ready"); Sys.sleep(120)' :
      action === "resume" ? "browser()\nSys.sleep(120)" : "browser()";
    const d = await debugScript(t, "finished <- FALSE\n" + step + "\nfinished <- TRUE", { live });
    await d.launch();
    if (action === "running") await d.waitForStdout("ready");
    else await d.event("stopped");
    if (action === "eof" || action === "partial") {
      live.eof(action === "partial" ? 'Content-Length: 8192\r\n\r\n{"type":"request","command":"evaluate"' : "");
      await d.detached();
    } else {
      if (action === "resume") await d.request("continue", { threadId: 1 });
      await d.request(action === "disconnect" ? "disconnect" : "terminate");
      await d.finish(0);
    }
    assert.equal(await run("stopifnot(!finished, getwd() == here); cat(Sys.getpid())"), pid);
  }
  const retry = await debugScript(t, [
    'tryCatch(readline("private prompt"), interrupt=function(i) cat("caught"))',
    'readline("second prompt")',
    'cat("past prompt")',
  ].join("\n"), { live });
  await retry.launch();
  await retry.finish(1);
  assert.match(retry.output.stdout, /caught/);
  assert.doesNotMatch(retry.output.stdout + retry.output.stderr, /private prompt|second prompt|past prompt/);
  assert.equal(retry.output.stderr.match(/Interactive input is not available/g)?.length, 1);
  assert.equal(await run("cat(Sys.getpid())"), pid);

  const error = await debugScript(t, "stop('user error')", { live });
  await error.launch();
  await error.finish(1);
  assert.equal(await run("stopifnot(secret_1 == 41, answer == 42); cat(Sys.getpid())"), pid);
  await live.call("stop");
  assert.deepEqual(await live.waitForClose(5000), [0, null]);
});

if (process.platform !== "win32") {
  test("Stop interrupts a paused console evaluation and releases the same R process", { timeout: 60000 }, async t => {
    const live = debugConsole(t);
    await live.call("start");
    const pid = await live.call("execute", "finished <- FALSE; cat(Sys.getpid())");
    const d = await debugScript(t, 'browser()\nfinished <- TRUE', { live });
    await d.launch();
    const { threadId } = await d.event("stopped");
    const { stackFrames } = await d.request("stackTrace", { threadId });
    // Stay in one call. A braced block can itself pause in the browser
    // before it writes the marker. Stop only after evaluation has begun.
    const marker = join(live.root, "evaluating");
    writeFileSync(marker, "");
    const watcher = watch(marker);
    try {
      const started = once(watcher, "change", { signal: AbortSignal.timeout(15000) });
      d.send({ type: "request", command: "evaluate", seq: 1001, arguments: {
        frameId: stackFrames[0].id, context: "repl",
        expression: 'Sys.sleep(120 * is.null(writeLines("ready", ' + JSON.stringify(marker) + ')))',
      } });
      await started;
    } finally {
      watcher.close();
    }
    // A second watch queued on the control socket would start as soon
    // as the first is interrupted and could change the user's workspace.
    for (const [seq, expression] of [[1002, "finished <- TRUE"], [1003, "Sys.sleep(120)"]]) {
      d.send({ type: "request", command: "evaluate", seq, arguments: { frameId: stackFrames[0].id, context: "watch", expression } });
    }
    await d.request("terminate");
    await d.finish(0);
    assert.equal(await live.call("execute", "stopifnot(!finished); cat(Sys.getpid())"), pid);
    await live.call("stop");
    assert.deepEqual(await live.waitForClose(5000), [0, null]);
  });
}

test("DAP interrupts unexpected R input without printing the prompt", { timeout: 45000 }, async t => {
  const { launch, finish, output } = await debugScript(t, 'readline("private prompt")\ncat("past input")\n');
  await launch();
  await finish(1);
  assert.match(output.stderr, /Interactive input is not available/);
  assert.doesNotMatch(output.stdout + output.stderr, /private prompt|past input/);
});

test("DAP preserves final stdout and reports R evaluation errors and nonzero exit status", { timeout: 45000 }, async t => {
  const { launch, finish, output } = await debugScript(t, 'cat("before error\\n")\nstop("bad data")\n');
  await launch();
  await finish(1);
  assert.match(output.stdout, /before error/);
  assert.match(output.stderr, /bad data/);
});

test("DAP reports an explicit R quit status even without an execute reply", { timeout: 45000 }, async t => {
  const { launch, finish } = await debugScript(t, 'quit(save = "no", status = 7)\n');
  await launch();
  await finish(7);
});

test("Negotiated DAP exceptionInfo follows the current Ark stop without interpreting the message", { timeout: 45000 }, async t => {
  const { event, request, launch, finish, capabilities, output } = await debugScript(t, [
    'stopifnot(!nzchar(Sys.getenv("OPENIDE_ARK_EXCEPTION_INFO")))',
    "probe <- function() {",
    '  warning("<simpleError>\\n同一条消息")',
    "  browser()",
    '  warning(structure(list(message="custom", call=NULL), class=c("pkg_warn", "warning", "condition")))',
    '  warning(structure(list(message="bad", call=NULL), class=c("fake>\\nerror", "warning", "condition")))',
    '  warning("")',
    '  cat("recovered\\n")',
    '  stop(structure(list(message="custom", call=NULL), class=c("pkg_error", "error", "condition")))',
    "}",
    "probe()",
    "",
  ].join("\n"), { conditionInfo: true });
  assert.equal(capabilities.supportsExceptionInfoRequest, true);
  await request("exceptionInfo", { threadId: 1 }, false);
  await launch(undefined, ["warning", "error"]);
  for (const [exceptionId, description] of [
    ["simpleWarning", "<simpleError>\n同一条消息"], [null, null],
    ["pkg_warn", "custom"], [null, "bad"], ["simpleWarning", ""], ["pkg_error", "custom"],
  ]) {
    const stop = await event("stopped");
    const { threadId } = stop;
    if (description === null) assert.notEqual(stop.reason, "exception");
    else assert.equal(stop.description, description);
    await request("exceptionInfo", { threadId: threadId + 1 }, false);
    if (exceptionId === null) {
      await request("exceptionInfo", { threadId }, false);
    } else {
      const info = { exceptionId, description, breakMode: "always" };
      assert.deepEqual(await request("exceptionInfo", { threadId }), info);
      assert.deepEqual(await request("exceptionInfo", { threadId }), info);
    }
    await request("continue", { threadId });
  }
  await finish(1);
  assert.match(output.stdout, /recovered/);
});
