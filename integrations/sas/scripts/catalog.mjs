// Build a compact, offline completion and hover index from SAS's Apache-2.0 reference.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const revision = "fe5e65e3c00cf8cbdf2656bbb7b8d6b46be7b4f0";
const sha256 = "b8d9775c75fe855d0cbeaa4137c3e5cbbadec1ac0a93bd17c5773a0cea889a59";
const reference = join(import.meta.dirname, "../obj/reference");
mkdirSync(reference, { recursive: true });
const stage = mkdtempSync(join(reference, ".extract-"));
const cache = join(reference, revision + ".tar.gz");

function unpack() {
  const archive = existsSync(cache) ? cache : join(stage, "source.tar.gz");
  if (archive !== cache) {
    const url = "https://codeload.github.com/sassoftware/vscode-sas-extension/tar.gz/" + revision;
    execFileSync("curl", ["-fsSL", "--max-time", "90", "--retry", "2", "-o", archive, url]);
  }
  if (createHash("sha256").update(readFileSync(archive)).digest("hex") !== sha256) {
    throw new Error("SAS language reference failed SHA-256 verification");
  }
  if (archive !== cache) renameSync(archive, cache);
  const root = "vscode-sas-extension-" + revision;
  execFileSync("tar", ["-xzf", cache, "-C", stage, root + "/LICENSE", root + "/server/pubsdata"]);
  copyFileSync(join(stage, root, "LICENSE"), join(reference, "SAS-LICENSE.txt"));
  return join(stage, root, "server/pubsdata");
}

function catalog(source) {
  const index = [];
  function add(name, kind, item, procedure = "") {
    if (!name || name === "refBlockName") return;
    const summary = item.description ?? "";
    const syntax = item.syntax?.help ?? item.help ?? "";
    const text = syntax.split("\n")[0].replaceAll("&lt;", "<").replaceAll("&gt;", ">").replaceAll("*", "").trim();
    index.push({ name, kind, procedure, summary, syntax: text });
  }
  for (const section of ["Functions", "Statements", "Procedures"]) {
    const folder = join(source, section, "en");
    for (const file of readdirSync(folder).filter(name => name.endsWith(".json")).sort()) {
      const entries = JSON.parse(readFileSync(join(folder, file), "utf8"));
      if (section === "Procedures") {
        const [heading, ...statements] = entries.statements;
        add(entries.name, 9, heading);
        for (const item of statements) add(item.name, 14, item, entries.name);
      } else {
        for (const item of entries) add(item.name, section === "Functions" ? 3 : 14, item);
      }
    }
  }
  for (const keyword of ["PROC", "QUIT", "THEN", "ELSE", "TO", "WHILE", "UNTIL"]) {
    add(keyword, 14, {});
  }
  return index;
}

try {
  writeFileSync(join(stage, "catalog.json"), JSON.stringify(catalog(unpack())));
  renameSync(join(stage, "catalog.json"), join(reference, "catalog.json"));
} finally {
  rmSync(stage, { recursive: true, force: true });
}
