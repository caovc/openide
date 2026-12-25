// Explicit integration check. This starts a real licensed, local SAS workspace.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, isAbsolute, join } from "node:path";

if (process.platform !== "win32") throw new Error("Windows with SAS Integration Technologies is required.");
const server = join(import.meta.dirname, "../../../.artifacts/integrations/sas/OpenIDE.Sas.exe");
// Keep the source ordinal in column 1 so the same cases can verify every
// returned ID in Ark and in a real SAS workspace. Use SAS single-quoted
// constants for macro-like text and punctuation, including apostrophes.
const { notes, steps, text } = JSON.parse(readFileSync(
  new URL("../../testdata/grid-filter-cases.json", import.meta.url), "utf8"
));
const cases = [...steps, ...text.map(({ name, filter, ids }) => ({ name, filters: [filter], ids }))];
const gridData = "data work.gridcases; length id 8 arm $ 1 note $ 80; " +
  "do id=1 to 120; arm=substr('ABC',mod(id-1,3)+1,1); note=' '; " +
  notes.map((note, i) => note === null ? "" : `if id=${i + 1} then note='${note.replaceAll("'", "''")}';`).join(" ") +
  " output; end; run;";
const scratch = mkdtempSync(join(tmpdir(), "openide-sas-"));
try {
  const input = [
    { op: "start" },
    { op: "execute", code: "data work.demo; set sashelp.class; label Age='Age in years'; " +
      "stamp=dhms(Age,12,34,56); format Age 8.2 stamp datetime20.; run; proc print data=work.demo(obs=1); run;" },
    { op: "inspect", name: "WORK.DEMO" },
    { op: "table", name: "WORK.DEMO", sortColumn: 1, descending: true, columnLimit: 1, query: "Alfred" },
    {
      op: "table", name: "WORK.DEMO", sortColumn: 2, sortKeys: [{ column: 1, descending: true }],
      columnLimit: 1, filters: [
        { column: 3, op: "ge", value: "14" },
        { column: 3, op: "le", value: "14" },
        { column: 1, op: "contains", value: "R" }
      ]
    },
    { op: "schema", name: "WORK.DEMO" },
    { op: "objects" },
    {
      op: "execute", html: true, code: "proc print data=work.demo(obs=2); run; " +
        "proc sgplot data=work.demo; scatter x=Height y=Weight; run;"
    },
    {
      op: "execute", html: true,
      code: `data _null_; do i=1 to 11000; putlog 'NOTE: ${"x".repeat(96)}'; end; run;\n` +
        "proc print data=work.openide_missing; run;"
    },
    { op: "execute", code: "proc print data=work.demo(obs=1); run;" },
    { op: "table", name: "WORK.DEMO", query: "Alfred", columnOffset: 2, columnLimit: 1 },
    {
      op: "columnValues", name: "WORK.DEMO", valueColumn: 6, valueSearch: "1960-01",
      filters: [{ column: 3, op: "between", value: "14", upper: "14" }]
    },
    {
      op: "columnValues", name: "WORK.DEMO", valueColumn: 1, valueSearch: "RE",
      filters: [
        { column: 1, op: "starts", value: "a" }, { column: 1, op: "ends", value: "D" },
        { column: 1, op: "not_contains", value: "Z" }, { column: 2, op: "not_in", values: ["F"] }
      ]
    },
    {
      op: "table", name: "WORK.DEMO", columnLimit: 1, filters: [
        { column: 6, op: "in", values: ["1960-01-15 12:34:56"] },
        { column: 1, op: "in", values: ["Alfred", "Alice"] }
      ]
    },
    { op: "execute", code: gridData },
    ...cases.map(({ filters }) => ({
      op: "table", name: "WORK.GRIDCASES", limit: 250, columnLimit: 1, sortColumn: 1, filters
    })),
    { op: "stop" }
  ].map((msg, id) => JSON.stringify({ ...msg, id }) + "\n").join("");
  const replies = execFileSync(server, ["--session", scratch], {
    input, encoding: "utf8", timeout: 90000, maxBuffer: 16 << 20
  }).trim().split("\n").map(row => JSON.parse(row));
  assert.equal(replies.length, 16 + cases.length);
  for (const [id, reply] of replies.entries()) {
    assert.equal(reply.id, id);
    assert.equal(reply.ok, id !== 8, reply.error);
  }
  for (const id of [0, 1, 6, 7, 8, 9]) {
    assert.ok(replies[id].libraries.some(lib => lib.name === "WORK" && lib.engine && lib.path));
    const samples = replies[id].objects.filter(o => o.name.startsWith("SASHELP."));
    assert.ok(samples.length <= 100 && samples.some(o => o.name === "SASHELP.CLASS"));
  }
  assert.ok(replies[1].objects.some(o => o.name === "WORK.DEMO" && o.table));
  assert.ok(replies[1].log?.length > 0);
  assert.match(replies[1].output, /Alfred/);
  assert.match(replies[2].output, /Name\s+character/i);
  assert.deepEqual(replies[3].table.rows, [["Alfred"]]);
  assert.equal(replies[3].table.total, 1);
  assert.deepEqual(replies[4].table.rows, [["Carol"], ["Henry"], ["Alfred"]]);
  assert.equal(replies[4].table.total, 3);
  const age = replies[5].schema[2];
  assert.match(age.name, /^age$/i);
  assert.equal(age.type, "numeric");
  assert.equal(age.label, "Age in years");
  assert.ok(Number.isInteger(age.length) && age.length > 0);
  assert.match(age.format, /8\.2/);
  assert.deepEqual(replies[3].table.columns, [replies[5].schema[0]]);
  assert.equal(replies[10].table.columnOffset, 2);
  assert.deepEqual(replies[10].table.columns, [age]);
  assert.equal(Number(replies[10].table.rows[0][0]), 14);
  assert.deepEqual(replies[11].values, ["1960-01-15 12:34:56"]);
  assert.equal(replies[11].moreValues, false);
  assert.deepEqual(replies[12].values, ["Alfred"]);
  assert.equal(replies[12].moreValues, false);
  assert.deepEqual(replies[13].table.rows, [["Alfred"]]);
  for (const [index, { name, ids }] of cases.entries()) {
    const { table } = replies[15 + index];
    assert.equal(table.total, ids.length, name);
    assert.deepEqual(table.rows.map(row => Number(row[0])), ids, name);
  }
  const report = replies[7];
  assert.match(report.output, /Alfred/);
  assert.ok(report.log.length > 0);
  assert.ok(isAbsolute(report.widget));
  assert.equal(dirname(dirname(report.widget)), scratch);
  assert.equal(basename(report.widget), "index.html");
  const html = readFileSync(report.widget, "utf8");
  assert.match(html, /Alfred/);
  assert.match(html, /data:image\/png;base64,|<svg\b/i);
  assert.ok(report.plots.length > 0);
  assert.equal(readFileSync(report.plots[0]).subarray(0, 8).toString("hex"), "89504e470d0a1a0a");
  assert.ok(replies[8].log.length >= 1_000_000 && replies[8].error.length > 0);
  for (const id of [1, 8, 9]) assert.equal(replies[id].widget, undefined);
  assert.match(replies[9].output, /Alfred/);
  assert.equal(readdirSync(scratch).filter(name => name.startsWith("report-")).length, 1);
  console.log("PASS Windows SAS Workspace COM, libraries, schema, paging, sorting, filters, ODS HTML5, PNG and failure recovery");
} finally {
  rmSync(scratch, { recursive: true, force: true });
}
