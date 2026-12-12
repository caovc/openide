// Time real stdio round trips. Keep process startup and data generation out
// of the samples. This benchmark reports timings without enforcing a budget.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { fileURLToPath } from "node:url";

const service = fileURLToPath(new URL("./session.R", import.meta.url));
const root = mkdtempSync(join(tmpdir(), "openide-r-bench-"));
const prefix = "benchmark-";
const child = spawn("Rscript", ["--vanilla", service, root], {
  cwd: root, stdio: ["pipe", "pipe", "inherit"],
  env: { ...process.env, OPENIDE_REPLY_PREFIX: prefix },
  timeout: 120_000, killSignal: "SIGKILL",
});
const closed = once(child, "close").catch(error => [null, error.message]);
const output = createInterface({ input: child.stdout, crlfDelay: Infinity });
const lines = output[Symbol.asyncIterator]();
let id = 0;
async function request(message) {
  const start = performance.now();
  child.stdin.write(JSON.stringify({ id: ++id, ...message }) + "\n");
  while (true) {
    const line = await lines.next();
    assert.ok(!line.done, "R session closed unexpectedly");
    if (!line.value.startsWith(prefix)) continue;
    const reply = JSON.parse(line.value.slice(prefix.length));
    const elapsed = performance.now() - start;
    assert.equal(reply.id, id);
    assert.ok(reply.ok, reply.error);
    return { reply, elapsed };
  }
}

const count = 1_000_000;
const limit = 100;
const trials = 5;
const sort = { sortColumn: 2, sortKeys: [{ column: 3, descending: true }, { column: 1 }] };
const filter = { filters: [
  { column: 3, op: "ge", value: "500" },
  { column: 4, op: "eq", value: "active" },
] };
const results = [];
async function measure(phase, options, total, deep = false, samples = trials) {
  const times = [];
  let matched = total;
  for (let i = 0; i < samples; ++i) {
    const offset = deep ? total - (i + 1) * limit : 0;
    const { reply: { table }, elapsed } = await request({
      op: "table", name: "data", limit, offset, refresh: !deep, ...options,
    });
    times.push(elapsed);
    matched ??= table.total;
    assert.equal(table.total, matched);
    assert.equal(table.offset, offset);
    assert.equal(table.rows.length, limit);
    if (options.filters) {
      assert.ok(table.rows.every(row => Number(row[2]) >= 500 && row[3] === "active"));
    }
    if (options.sortColumn) {
      for (let r = 1; r < table.rows.length; ++r) {
        const a = table.rows[r - 1], b = table.rows[r];
        assert.ok(a[1] < b[1] || (a[1] === b[1] && Number(a[2]) >= Number(b[2])));
      }
    } else if (!options.filters) {
      assert.equal(Number(table.rows[0][0]), offset + 1);
    }
  }
  times.sort((a, b) => a - b);
  results.push({
    phase, rows: matched, samples,
    medianMs: Number(times[Math.floor(samples / 2)].toFixed(2)),
    minMs: Number(times[0].toFixed(2)), maxMs: Number(times.at(-1).toFixed(2)),
  });
  return matched;
}

try {
  const setup = await request({ op: "execute", code: [
    "set.seed(42)",
    "n <- 1000000L",
    "data <- data.frame(",
    "  id = seq_len(n),",
    '  desk = sample(sprintf("desk-%02d", 1:50), n, replace=TRUE),',
    "  amount = round(runif(n, 0, 1000), 2),",
    '  status = sample(c("active","paused","closed"), n, replace=TRUE),',
    '  day = as.Date("2020-01-01") + sample.int(1460, n, replace=TRUE),',
    "  quantity = sample.int(50000, n, replace=TRUE))",
    'cat(R.version.string, R.version$platform, "jsonlite", as.character(packageVersion("jsonlite")))',
  ].join("\n") });
  console.log(setup.reply.output);
  await measure("First screen", {}, count, false, 1);
  await measure("Deep page", {}, count, true);
  for (const [label, options] of [
    ["Sort", sort], ["Filter", filter], ["Filter + sort", { ...filter, ...sort }],
  ]) {
    const matches = await measure(label + " / rebuild", options, options.filters ? undefined : count);
    await measure(label + " / deep page", options, matches, true);
  }
  await request({ op: "stop" });
  child.stdin.end();
  assert.deepEqual(await closed, [0, null]);
  console.table(results);
} finally {
  output.close();
  if (child.exitCode === null && child.signalCode === null) child.kill("SIGKILL");
  rmSync(root, { recursive: true, force: true });
}
