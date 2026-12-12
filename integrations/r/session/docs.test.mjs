// Real Rscript sessions. A private library lets the last test install local
// documentation with render-time code without touching the user's packages.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const service = fileURLToPath(new URL("./session.R", import.meta.url));
const execute = code => ({ op: "execute", code });

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), "openide-docs-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const output = join(root, "output");
  const library = join(root, "library");
  const marker = join(root, "evaluated");
  mkdirSync(output);
  mkdirSync(library);
  function run(...requests) {
    const input = requests.concat({ op: "stop" }).map((req, i) => JSON.stringify({ id: i + 1, ...req }) + "\n").join("");
    const env = {
      ...process.env,
      R_LIBS: [process.env.R_LIBS, process.env.R_LIBS_USER].filter(Boolean).join(delimiter),
      R_LIBS_USER: library,
      OPENIDE_DOC_MARKER: marker,
      OPENIDE_REPLY_PREFIX: "docs:",
    };
    const result = spawnSync("Rscript", ["--vanilla", service, output], {
      cwd: root, env, input, encoding: "utf8", timeout: 30000, maxBuffer: 16 * 1024 * 1024,
    });
    assert.ifError(result.error);
    assert.equal(result.status, 0, result.stderr);
    const replies = result.stdout.split(/\r?\n/).filter(line => line.startsWith("docs:{"))
      .map(line => JSON.parse(line.slice(5)));
    assert.equal(replies.length, requests.length + 1, result.stderr);
    for (const [index, reply] of replies.entries()) assert.equal(reply.id, index + 1);
    assert.equal(replies.pop().ok, true);
    return replies;
  }
  return { root, marker, run };
}

function document(reply, kind) {
  assert.ok(reply.ok, reply.error);
  const page = reply.document;
  assert.equal(page?.kind, kind, reply.log);
  for (const key of ["title", "topic", "package", "description", "version"]) {
    assert.equal(typeof page[key], "string", key);
  }
  assert.ok(Array.isArray(page.sections));
  assert.ok(Array.isArray(page.links));
  for (const section of page.sections) {
    assert.match(section.kind, /^[a-z]+$/);
    assert.ok(section.title);
    assert.ok(Array.isArray(section.items));
    assert.ok(section.text || section.items.length);
  }
  return page;
}

test("Rd topics retain plain text and expose usage, arguments, examples and resolvable links", t => {
  const { run } = fixture(t);
  const [mean, shorthand, fit, operator, linked] = run(
    { op: "help", query: "base::mean" }, execute("?mean"),
    { op: "help", name: "stats", query: "lm" }, { op: "help", query: "base::::" },
    { op: "help", name: "stats", query: "weighted.mean" },
  );
  const page = document(mean, "topic");
  assert.deepEqual(shorthand.document, page);
  assert.equal(shorthand.help, mean.help);
  assert.match(mean.help, /mean\(x/);
  assert.equal(page.package, "base");
  assert.equal(page.topic, "mean");
  assert.ok(page.title && page.version && page.description);
  const section = kind => page.sections.find(section => section.kind === kind);
  assert.match(section("usage").text, /mean\(x,[\s\S]*trim = 0/);
  assert.ok(section("value").text);
  assert.match(section("examples").text, /mean\(x/);
  assert.match(section("seealso").text, /weighted\.mean/);
  assert.deepEqual(section("arguments").items.map(item => item.name), ["x", "trim", "na.rm", "..."]);
  assert.ok(section("arguments").items.every(item => item.text));
  const related = document(linked, "topic");
  assert.ok(page.links.some(link => link.package === related.package && link.topic === related.topic && link.title));
  assert.ok(document(fit, "topic").sections.some(section => section.kind === "details"));
  assert.equal(document(operator, "topic").topic, "::");
});

test("package and search pages keep the tab-separated index once, including an empty search", t => {
  const { run } = fixture(t);
  const [index, consoleIndex, hits, consoleHits, empty, consoleEmpty] = run(
    { op: "help", name: "base" }, execute("help(package=base)"),
    { op: "search", query: "mean" }, execute("??mean"),
    { op: "search", query: "openideMissingTopic76726" }, execute("??openideMissingTopic76726"),
  );
  const pkg = document(index, "package");
  assert.equal(pkg.package, "base");
  assert.ok(pkg.version && pkg.title && pkg.description);
  assert.deepEqual(consoleIndex.document, pkg);
  assert.equal(consoleIndex.help, index.help);
  for (const reply of [index, hits, consoleHits]) {
    assert.match(reply.help, /^base::mean\t/m);
    assert.ok(reply.help.split("\n").length <= 5000);
    assert.deepEqual(reply.document.links, []);
    assert.deepEqual(reply.document.sections, []);
  }
  for (const reply of [hits, consoleHits]) assert.equal(document(reply, "search").topic, "mean");
  for (const reply of [empty, consoleEmpty]) {
    assert.equal(document(reply, "search").topic, "openideMissingTopic76726");
    assert.equal(reply.help, "");
    assert.deepEqual(reply.document.links, []);
  }
});

test("an unqualified name in several packages lists each package and title", t => {
  const { run } = fixture(t);
  const [ambiguous, shorthand, graphics, baseTopic, split, triple, qualified, operator, missing] = run(
    { op: "help", query: "plot" },
    execute("?plot"),
    { op: "help", name: "graphics", query: "plot" },
    { op: "help", name: "base", query: "plot" },
    { op: "help", name: "stats", query: "median" },
    { op: "help", query: "stats:::median" },
    { op: "help", query: "stats::median" },
    { op: "help", query: "base:::::" },
    { op: "help", query: "openideMissingTopic76726" },
  );
  function choice(help, key) {
    const line = help.split("\n").find(entry => entry.startsWith(key + "\t"));
    assert.ok(line, help);
    assert.equal(line.split("\t").length, 2);
    const title = line.slice(key.length + 1).trim();
    assert.match(title, /\S\s+\S/);
    return title;
  }
  for (const reply of [ambiguous, shorthand]) {
    const page = document(reply, "search");
    assert.equal(page.topic, "plot");
    assert.equal(page.package, "");
    assert.deepEqual(page.sections, []);
    assert.deepEqual(page.links, []);
    assert.notEqual(choice(reply.help, "graphics::plot"), choice(reply.help, "base::plot"));
    for (const line of reply.help.split("\n")) {
      assert.match(line, /^[A-Za-z][A-Za-z0-9.]*::[^\t]+\t[^\t]+$/);
    }
    assert.doesNotMatch(reply.help, /y = NULL/);
  }
  assert.equal(shorthand.help, ambiguous.help);
  assert.deepEqual(shorthand.document, ambiguous.document);
  const graphicsPage = document(graphics, "topic");
  assert.equal(graphicsPage.package, "graphics");
  assert.equal(graphicsPage.topic, "plot");
  assert.match(graphics.help, /y = NULL/);
  const basePage = document(baseTopic, "topic");
  assert.equal(basePage.package, "base");
  assert.equal(basePage.topic, "plot");
  assert.notEqual(baseTopic.help, graphics.help);
  for (const reply of [split, triple, qualified]) {
    const page = document(reply, "topic");
    assert.equal(page.package, "stats");
    assert.equal(page.topic, "median");
    assert.match(reply.help, /median\(x/);
  }
  assert.equal(triple.help, split.help);
  assert.equal(qualified.help, split.help);
  assert.equal(document(operator, "topic").package, "base");
  assert.equal(operator.document.topic, ":::");
  assert.equal(missing.ok, false);
  assert.match(missing.error, /No documentation found/);
  assert.equal(missing.document, undefined);
});

test("documentation does not evaluate requests, load a package or run Rd render code and examples", t => {
  const { root, marker, run } = fixture(t);
  const source = join(root, "docFixture");
  mkdirSync(join(source, "man"), { recursive: true });
  mkdirSync(join(source, "R"));
  writeFileSync(join(source, "DESCRIPTION"), [
    "Package: docFixture", "Version: 1.2.3", "Title: Local Documentation",
    "Description: Private documentation fixture.", "License: MIT",
    "Author: Tester", "Maintainer: Tester <test@example.org>", "",
  ].join("\n"));
  writeFileSync(join(source, "NAMESPACE"), "export(fixture)\n");
  const mark = 'file.create(Sys.getenv("OPENIDE_DOC_MARKER"))';
  writeFileSync(join(source, "R", "fixture.R"), "fixture <- function() 1\n.onLoad <- function(...) " + mark + "\n");
  writeFileSync(join(source, "man", "fixture.Rd"), [
    "\\name{fixture}\\alias{fixture}\\title{A fixture}",
    "\\description{Static content. \\Sexpr[stage=render,results=text]{" + mark + "}}",
    "\\usage{fixture()}",
    "\\seealso{\\link[stats:lm]{linear models}}",
    "\\examples{" + mark + "}", "",
  ].join("\n"));
  const [install, pkg, help, injection, invalid, status] = run(
    execute('utils::install.packages("docFixture", repos=NULL, type="source", lib=Sys.getenv("R_LIBS_USER"), INSTALL_opts="--no-test-load")'),
    { op: "help", name: "docFixture" }, { op: "help", query: "docFixture::fixture" },
    { op: "help", query: "mean; " + mark }, { op: "help", name: "../docFixture" },
    execute('stopifnot(!isNamespaceLoaded("docFixture"))'),
  );
  assert.ok(install.ok, install.log);
  assert.equal(document(pkg, "package").version, "1.2.3");
  const page = document(help, "topic");
  assert.match(page.description, /Static content/);
  assert.ok(page.sections.find(section => section.kind === "examples").text.includes("file.create"));
  assert.ok(page.links.some(link => link.package === "stats" && link.topic === "lm" && link.title === "linear models"));
  assert.equal(injection.ok, false);
  assert.equal(invalid.ok, false);
  assert.ok(status.ok, status.error);
  assert.equal(existsSync(marker), false);
});
