// Explicit integration check. This starts a real licensed, local SAS workspace.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

if (process.platform !== "win32") throw new Error("Windows with SAS Integration Technologies is required.");
const server = join(import.meta.dirname, "../../../.artifacts/integrations/sas/OpenIDE.Sas.exe");
const scratch = mkdtempSync(join(tmpdir(), "openide-sas-"));
try {
  const input = [
    { op: "start" },
    { op: "execute", code: "data work.demo; set sashelp.class; run; proc print data=work.demo(obs=1); run;" },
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
    { op: "stop" }
  ].map((msg, id) => JSON.stringify({ ...msg, id }) + "\n").join("");
  const replies = execFileSync(server, ["--session", scratch], {
    input, encoding: "utf8", timeout: 90000, maxBuffer: 16 << 20
  }).trim().split("\n").map(row => JSON.parse(row));
  assert.equal(replies.length, 6);
  for (const [id, reply] of replies.entries()) {
    assert.equal(reply.id, id);
    assert.ok(reply.ok, reply.error);
  }
  assert.ok(replies[1].objects.some(o => o.name === "WORK.DEMO" && o.table));
  assert.ok(replies[1].log?.length > 0);
  assert.match(replies[1].output, /Alfred/);
  assert.match(replies[2].output, /Name\s+character/i);
  assert.deepEqual(replies[3].table.rows, [["Alfred"]]);
  assert.equal(replies[3].table.total, 1);
  assert.deepEqual(replies[4].table.rows, [["Carol"], ["Henry"], ["Alfred"]]);
  assert.equal(replies[4].table.total, 3);
  console.log("PASS Windows SAS Workspace COM, listing, metadata, paging, sorting and filters");
} finally {
  rmSync(scratch, { recursive: true, force: true });
}
