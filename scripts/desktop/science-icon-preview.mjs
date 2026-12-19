#!/usr/bin/env node
// Generate the Markdown guide's six-column SVG sheets from the same paths the
// desktop paints. No compiler, external renderer, icon downloads or npm modules.
//
//   node scripts/desktop/science-icon-preview.mjs
//   node scripts/desktop/science-icon-preview.mjs --check
//   node scripts/desktop/science-icon-preview.mjs --html .artifacts/science-icons.html
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const guide = "docs/development/openide-science-icons.md";
const directory = join(root, "docs/screenshots/science-icons");
const read = (file) => readFileSync(file, "utf8").replaceAll("\r\n", "\n");
const escape = (text) => text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");

// Accept only the path subset used by the compiled icons and R monogram. A
// syntactically valid Go expression in a coordinate is not a path literal.
function parseIcons(source) {
  const icons = new Map();
  const definition = /^var (\w+) = gfx\.Icon\{\n([\s\S]*?)^\}$/gm;
  const shape = /^\s*ViewBox:\s*24\.0,\s*Stroke:\s*2\.0,\s*Cap:\s*gfx\.CapRound,\s*Join:\s*gfx\.JoinRound,\s*Commands: \[\]gfx\.PathCommand\{\n([\s\S]+?)\n\s*\},\s*$/;
  const commands = { MoveTo: ["M", 2], LineTo: ["L", 2], CubicTo: ["C", 6], ClosePath: ["Z", 0] };
  const number = /^-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?$/;
  for (const [, name, body] of source.matchAll(definition)) {
    const match = shape.exec(body);
    if (!match || icons.has(name)) throw new Error(`icons.go: unsupported or duplicate icon ${name}`);
    const path = match[1].split("\n").map((line) => {
      const call = /^gfx\.(\w+)\(([^()]*)\),$/.exec(line.trim());
      if (!call || !Object.hasOwn(commands, call[1])) throw new Error(`icons.go: unknown command in ${name}`);
      const [letter, count] = commands[call[1]];
      const args = call[2] === "" ? [] : call[2].split(",").map((part) => part.trim());
      if (args.length !== count || !args.every((s) => number.test(s) && Number.isFinite(Number(s)))) {
        throw new Error(`icons.go: invalid ${call[1]} arguments in ${name}`);
      }
      return letter + args.map(Number).join(" ");
    });
    icons.set(name, path.join(" "));
  }
  if (!icons.size) throw new Error("icons.go: no compiled icons found");
  return icons;
}

function parseGuide(source, icons) {
  const groups = new Map();
  const seen = new Set();
  const lines = source.split("\n");
  let title, group;
  const divider = /^\|(?:\s*:?-{2,}:?\s*\|){4}$/;
  for (const [index, raw] of lines.entries()) {
    const line = raw.trim();
    const where = `${guide}:${index + 1}`;
    const heading = /^##\s+(.+)$/.exec(line);
    if (heading) {
      title = heading[1];
      group = undefined;
      continue;
    }
    const preview = /^!\[[^\]]*\]\(\.\.\/screenshots\/science-icons\/([a-z][a-z0-9_-]*)\.svg\)$/.exec(line);
    if (preview) {
      const key = preview[1];
      if (!title || group || groups.has(key)) throw new Error(`${where}: unexpected or duplicate group ${key}`);
      group = { title, rows: [] };
      groups.set(key, group);
      continue;
    }
    if (!line.startsWith("|") || divider.test(line) || divider.test(lines[index + 1]?.trim())) continue;
    if (!group && !/^\|\s*[A-Z][A-Z0-9_-]*-\d+\s*\|/.test(line)) continue;
    const cells = line.slice(1, -1).split("|").map((cell) => cell.trim());
    const [id, label, symbol, effect] = cells;
    const prefix = /^([A-Z][A-Z0-9_-]*)-\d+$/.exec(id)?.[1];
    const icon = /^`([A-Za-z]\w*)`$/.exec(symbol)?.[1];
    if (!line.endsWith("|") || cells.length !== 4 || !prefix || !label || !icon || !effect) {
      throw new Error(`${where}: expected four cells with ID, label, Go icon and description`);
    }
    if (!group || groups.get(prefix.toLowerCase()) !== group) throw new Error(`${where}: preview does not match ${id}`);
    if (seen.has(id)) throw new Error(`${where}: duplicate ID ${id}`);
    if (!icons.has(icon)) throw new Error(`${where}: unknown icon ${icon}`);
    seen.add(id);
    group.rows.push({ id, label: escape(label), icon, effect: escape(effect), path: icons.get(icon) });
  }
  if (!groups.size) throw new Error(`${guide}: no icon previews found`);
  for (const [key, section] of groups) {
    if (!section.rows.length) throw new Error(`${guide}: empty group ${key}`);
  }
  return groups;
}

// Mirror the light toolbar in the white preview cards. Map by action so
// neutral uses of the same glyph (for example Reset) keep their own color.
const tints = new Map([
  ...["RUN-02", "RUN-05", "RUN-06", "RUN-07", "RUN-25", "DBG-01", "DBG-02", "DBG-04", "FLOW-05", "FLOW-22"].map(id => [id, "#208a3c"]),
  ...["RUN-04", "DBG-03", "FLOW-06"].map(id => [id, "#e7000b"]),
  ...["RUN-23", "DBG-05"].map(id => [id, "#c27d04"]),
  ["RUN-03", "#3574f0"],
]);
const stroke = id => `fill="none" stroke="${tints.get(id) ?? "#203f66"}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`;
const font = "system-ui, -apple-system, 'PingFang SC', 'Microsoft YaHei', 'Noto Sans CJK SC', sans-serif";

// Only accept the three filled paths used by our 16px file glyphs. Never
// interpolate arbitrary source SVG markup into the standalone viewer.
const files = join(root, "desktop/internal/fileicons/svg/science");
function filePair(base) {
  return ["", "-dark"].map((suffix, index) => {
    const name = join(files, base + suffix + ".svg");
    const svg = read(name).trim().split("\n");
    const paths = svg.slice(1, -1);
    if (paths.length !== 3 || !paths.every(line => /^  <path fill="#[a-f0-9]{6}" d="[MLQCHVZ0-9. ]+"\/>$/i.test(line))) {
      throw new Error(`Unsupported file glyph: ${name}`);
    }
    return `<g transform="translate(${index * 32} 0)"><rect width="28" height="28" rx="5" fill="${index ? "#252932" : "#edf1f6"}"/><g transform="translate(4 4) scale(1.25)">${paths.join("")}</g></g>`;
  }).join("");
}

function sheet({ title, rows }, notice) {
  const columns = Math.min(6, rows.length), width = 136, height = 96, gap = 8, inset = 12;
  const extent = (size, count) => inset * 2 + count * (size + gap) - gap;
  const w = extent(width, columns), h = extent(height, Math.ceil(rows.length / columns));
  const cards = rows.map(({ id, label, icon, effect, path }, i) => {
    const x = inset + (i % columns) * (width + gap);
    const y = inset + Math.floor(i / columns) * (height + gap);
    const units = [...label.replace(/&\w+;/g, "x")].reduce((n, ch) => n + (ch.charCodeAt(0) < 128 ? 0.62 : 1), 0);
    const size = Math.min(14, Math.floor((width - 16) / units));
    return `  <g transform="translate(${x} ${y})" data-icon="${icon}">
    <title>${id} · ${label}</title>
    <desc>${effect}</desc>
    <rect x=".5" y=".5" width="${width - 1}" height="${height - 1}" rx="10" fill="#fff" stroke="#dce4ef"/>
    ${id.startsWith("FILE-") ? `<g transform="translate(${width / 2 - 30} 10)">${path}</g>` : `<path transform="translate(${width / 2 - 12} 12)" ${stroke(id)} d="${path}"/>`}
    <text x="${width / 2}" y="59" font-size="${size}" font-weight="600" fill="#1e293b">${label}</text>
    <text x="${width / 2}" y="80" font-family="ui-monospace, 'SFMono-Regular', Consolas, monospace" font-size="12" letter-spacing=".6" fill="#506580">${id}</text>
  </g>`;
  });
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" role="img" font-family="${font}" text-anchor="middle">
<!-- Generated by scripts/desktop/science-icon-preview.mjs
${notice}
-->
  <title>${escape(title)}</title>
  <rect width="100%" height="100%" rx="14" fill="#f3f6fa"/>
${cards.join("\n")}
</svg>
`;
}

// The viewer is self-contained. Guide text stays in escaped markup and the
// browser may only run this fixed filter, even when opened as a local file.
function html(groups, notice) {
  const filter = `const query = document.querySelector("input");
const ids = new Set(Array.from(document.querySelectorAll("code"), code => code.textContent.toLowerCase()));
function update() {
  const terms = query.value.trim().toLowerCase().split(/\\s+/);
  let total = 0;
  for (const section of document.querySelectorAll("section")) {
    const before = total;
    const title = section.querySelector("h2").textContent;
    for (const card of section.querySelectorAll("article")) {
      const id = card.querySelector("code").textContent.toLowerCase();
      const text = (title + " " + card.dataset.icon + " " + card.textContent).toLowerCase();
      card.hidden = !terms.every(term => ids.has(term) ? id === term : text.includes(term));
      if (!card.hidden) total++;
    }
    section.hidden = before === total;
  }
  document.querySelector("output").textContent = total + " 项";
}
query.addEventListener("input", update);
update();`;
  const hash = createHash("sha256").update(filter).digest("base64");
  const panels = Array.from(groups.values(), ({ title, rows }) => {
    const cards = rows.map(({ id, label, icon, effect, path }) => `<article data-icon="${icon}" title="${icon}">
  ${id.startsWith("FILE-") ? `<svg width="60" height="28" viewBox="0 0 60 28" aria-label="浅色和深色">${path}</svg>` : `<svg width="24" height="24" viewBox="0 0 24 24" aria-hidden="true"><path ${stroke(id)} d="${path}"/></svg>`}
  <strong>${label}</strong><code>${id}</code><small>${icon}</small><p>${effect}</p>
</article>`);
    return `<section><h2>${escape(title)}</h2><div>${cards.join("\n")}</div></section>`;
  });
  return `<!doctype html>
<html lang="zh-Hans">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-${hash}'; base-uri 'none'">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>OpenIDE 数据科学图标</title>
<!--
${notice}
-->
<style>
body{font:14px/1.5 ${font};color:#1e293b;background:#f3f6fa;margin:auto;max-width:1080px;padding:0 16px 32px}
header{position:sticky;top:0;display:flex;flex-wrap:wrap;gap:12px;align-items:center;padding:16px 0;background:#f3f6fa;border-bottom:1px solid #dce4ef}
h1{font-size:20px;margin:0}h2{font-size:16px;margin:24px 0 12px}
input{flex:1;min-width:180px;padding:9px 12px;border:1px solid #bccadc;border-radius:8px;font:inherit}
div{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,156px),1fr));gap:8px}
article{border:1px solid #dce4ef;border-radius:10px;padding:16px 12px;background:#fff;text-align:center;overflow-wrap:anywhere}
svg,strong,code{display:block;margin:auto}strong{margin:8px 0 4px}
small{display:block;font-size:11px;color:#5c6e84;margin-top:2px}code{user-select:all;-webkit-user-select:all}code,p,output{color:#506580}code{font-size:12px;letter-spacing:.6px}p{font-size:13px;margin:8px 0 0}
</style>
</head>
<body>
<header><h1>OpenIDE 数据科学图标</h1><input type="search" aria-label="搜索图标" placeholder="搜索功能、编号、图标名或说明，例如 RT-09"><output aria-live="polite"></output></header>
${panels.join("\n")}
<script>${filter}</script>
</body>
</html>
`;
}

function main() {
  const { values } = parseArgs({ options: { check: { type: "boolean" }, html: { type: "string" } } });
  const notice = read(join(root, "desktop/internal/icons/NOTICE")).trimEnd();
  if (!notice.includes("Lucide") || notice.includes("--")) throw new Error("Invalid Lucide NOTICE for an SVG comment");
  // The OpenIDE R monogram uses the same monochrome vector format.
  const icons = parseIcons(["icons.go", "r_console.go"].map((file) =>
    read(join(root, "desktop/internal/icons", file))).join("\n"));
  const fileNotice = read(join(files, "NOTICE")).trimEnd();
  if (!fileNotice.includes("OpenIDE") || fileNotice.includes("--")) throw new Error("Invalid OpenIDE file icon NOTICE");
  const glyphs = { RScript: "r-script", SasScript: "sas-script", RProject: "r-project", DataSet: "data-set", Notebook: "notebook" };
  for (const [name, base] of Object.entries(glyphs)) icons.set(name, filePair(base));
  const groups = parseGuide(read(join(root, guide)), icons);
  for (const [key, { rows }] of groups) {
    for (const { id, icon } of rows) {
      if ((key === "file") !== Object.hasOwn(glyphs, icon)) throw new Error(`${id}: wrong icon family for ${icon}`);
    }
  }
  const outputs = new Map();
  for (const [key, group] of groups) outputs.set(join(directory, key + ".svg"), sheet(group, key === "file" ? fileNotice : notice));
  if (values.html !== undefined) {
    if (!/\.html?$/i.test(values.html)) throw new Error("--html expects an HTML file path");
    outputs.set(resolve(values.html), html(groups, notice + "\n" + fileNotice));
  }
  if (values.check) {
    const stale = [];
    for (const [file, expected] of outputs) {
      if (!existsSync(file) || read(file) !== expected) stale.push(file);
    }
    if (existsSync(directory)) {
      for (const name of readdirSync(directory)) {
        if (name.endsWith(".svg") && !outputs.has(join(directory, name))) stale.push(join(directory, name));
      }
    }
    if (stale.length) throw new Error(`Outdated, missing or unused previews:\n${stale.join("\n")}`);
  } else {
    for (const [file, content] of outputs) {
      mkdirSync(dirname(file), { recursive: true });
      writeFileSync(file, content);
    }
  }
  const count = Array.from(groups.values()).reduce((total, section) => total + section.rows.length, 0);
  console.log(`${values.check ? "Checked" : "Generated"} ${groups.size} SVG sheets for ${count} entries.${values.html ? " HTML included." : ""}`);
}

try {
  main();
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
