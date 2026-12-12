// Integration tests: Rscript with jsonlite, renv and DT on its library path.
// A real child exercises script startup, the wire format and session state.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join, relative } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const service = fileURLToPath(new URL("./session.R", import.meta.url));

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), "openide-r-"));
  const sandbox = join(root, "sandbox");
  t.after(() => {
    // renv protects the directory containing its links to system packages.
    // Restore owner write permission on the temporary directories only.
    if (existsSync(sandbox)) {
      for (const entry of readdirSync(sandbox, { recursive: true, withFileTypes: true })) {
        if (entry.isDirectory()) chmodSync(join(entry.parentPath, entry.name), 0o700);
      }
    }
    rmSync(root, { recursive: true, force: true });
  });
  const project = join(root, "project");
  const output = join(root, "output");
  const library = join(root, "library");
  for (const dir of [project, output, library]) mkdirSync(dir);
  const env = {
    ...process.env,
    R_LIBS: [process.env.R_LIBS, process.env.R_LIBS_USER].filter(Boolean).join(delimiter),
    R_LIBS_USER: library,
    RENV_PATHS_ROOT: join(root, "cache"),
    RENV_PATHS_SANDBOX: sandbox,
    RENV_CONFIG_REPOS_OVERRIDE: pathToFileURL(join(root, "repo")).href,
  };
  const diagnostics = [];
  function run(...requests) {
    const input = requests.concat({ op: "stop" })
      .map((request, i) => JSON.stringify({ id: i + 1, ...request }) + "\n").join("");
    const result = spawnSync("Rscript", ["--vanilla", service, output], {
      cwd: project, env, input, encoding: "utf8", timeout: 30000, maxBuffer: 16 * 1024 * 1024,
    });
    assert.ifError(result.error);
    assert.equal(result.status, 0, result.stderr);
    const replies = [];
    for (const line of result.stdout.split(/\r?\n/)) {
      if (!line) continue;
      if (line.startsWith("{")) replies.push(JSON.parse(line));
      else diagnostics.push(line);
    }
    assert.equal(replies.length, requests.length + 1, result.stderr);
    for (const [index, reply] of replies.entries()) {
      assert.equal(reply.id, index + 1);
      assert.equal(typeof reply.ok, "boolean");
      if (!reply.ok) assert.ok(reply.error);
    }
    assert.equal(replies.pop().ok, true);
    return replies;
  }
  return { project, output, run, diagnostics };
}

function execute(code) {
  return { op: "execute", code };
}

test("console persists values, separates diagnostics, and survives parse and evaluation errors", t => {
  const { run } = fixture(t);
  const [start, first, parse, failure, inspect, final] = run(
    { op: "start" },
    execute('n <- 40; cat("你好\\n"); message("message"); warning("notice"); n + 2'),
    execute("n <- ("),
    execute('m <- n + 1; stop("execution error")'),
    { op: "inspect", name: "m" },
    execute("rm(list = ls()); 21 * 2"),
  );
  assert.deepEqual(start.objects, []);
  assert.match(first.output, /你好\n\[1\] 42/);
  assert.match(first.log, /message[\s\S]*notice/);
  assert.equal(parse.ok, false);
  assert.equal(failure.error, "execution error");
  assert.deepEqual(failure.objects.map(x => x.name), ["m", "n"]);
  assert.match(inspect.output, /41/);
  assert.deepEqual(final.objects, []);
  assert.match(final.output, /42/);
});

test("unterminated stdout after sink removal cannot swallow the current or next response", t => {
  const { run, diagnostics } = fixture(t);
  const [first, next] = run(execute('sink(); cat("progress")'), execute("21 * 2"));
  assert.deepEqual(diagnostics, ["progress"]);
  assert.equal(first.ok, true);
  assert.match(next.output, /42/);
});

test("table paging preserves typed sorting, hidden-column filters and null cells", t => {
  const { run } = fixture(t);
  const table = { op: "table", name: "dat" };
  const [view, sorted, filtered, outside, invalid, matrix, page, empty] = run(
    execute('dat <- data.frame(a = c(10, 2, NA), b = c("A.*", "a.*", "NA")); View(dat)'),
    { ...table, sortColumn: 1, limit: 2, offset: 1, columnOffset: 1 },
    { ...table, query: "A.*", columnLimit: 1, sortColumn: 1, descending: true },
    { ...table, offset: 100, columnOffset: 100 },
    { ...table, sortColumn: 3 },
    execute('View(matrix(1:6, 2, 3), "sample")'),
    { op: "table", name: "sample", previewID: "6", columnOffset: 2 },
    execute("View(data.frame(x = numeric()))"),
  );
  assert.equal(view.objects[0].table, true);
  assert.equal(view.table.previewID, undefined);
  assert.deepEqual(view.table.rows, [["10", "A.*"], ["2", "a.*"], [null, "NA"]]);
  assert.deepEqual(sorted.table.rows, [["A.*"], ["NA"]]);
  assert.equal(sorted.table.totalColumns, 2);
  assert.deepEqual(filtered.table.rows, [["10"], ["2"]]);
  assert.equal(filtered.table.total, 2);
  assert.deepEqual(outside.table.rows, []);
  assert.equal(outside.table.offset, outside.table.total);
  assert.equal(outside.table.columnOffset, outside.table.totalColumns);
  assert.equal(invalid.ok, false);
  assert.equal(matrix.table.name, "sample");
  assert.equal(matrix.table.previewID, String(matrix.id));
  assert.deepEqual(page.table.rows, [["5"], ["6"]]);
  assert.deepEqual(empty.table.rows, []);
  assert.deepEqual(empty.table.columns, [{ name: "x", type: "numeric" }]);
});

test("View pages keep the source of an expression or local variable with a global namesake", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x", offset: 100, limit: 1 };
  const [expr, exprPage, global, local, localPage, stale, sorted] = run(
    execute('x <- data.frame(v = 1:150); View(transform(x, v = v * 10), "x")'),
    { ...page, previewID: "1" },
    page,
    execute("(function(x) View(x))(data.frame(v = 301:450))"),
    { ...page, previewID: "4" },
    { ...page, previewID: "1" },
    { ...page, previewID: "4", sortColumn: 1, offset: 0, descending: true },
  );
  assert.deepEqual(expr.table.rows[0], ["10"]);
  assert.deepEqual(exprPage.table.rows, [["1010"]]);
  assert.equal(exprPage.table.previewID, String(expr.id));
  assert.deepEqual(global.table.rows, [["101"]]);
  assert.deepEqual(local.table.rows[0], ["301"]);
  assert.deepEqual(localPage.table.rows, [["401"]]);
  assert.equal(localPage.table.previewID, String(local.id));
  assert.equal(stale.ok, false);
  assert.match(stale.error, /expired/i);
  assert.deepEqual(sorted.table.rows, [["450"]]);
});

test("documentation indexes and search hits resolve to qualified help topics", t => {
  const { run } = fixture(t);
  const [index, search, help, shorthand, attached] = run(
    { op: "help", name: "base" },
    { op: "search", query: "mean" },
    { op: "help", query: "base::mean" },
    execute("?mean"),
    { op: "load", name: "tools" },
  );
  assert.match(index.help, /^base::mean\t/m);
  assert.match(search.help, /^base::mean\t/m);
  assert.match(help.help, /mean\(x/);
  assert.equal(shorthand.help, help.help);
  assert.ok(attached.packages.find(pkg => pkg.name === "tools").loaded);
});

test("PNG history, incremental drawing and htmlwidgets stay in session storage", t => {
  const { run, output } = fixture(t);
  const [plots, update, idle, widget, second] = run(
    execute("plot(1:4); plot(2:5)"),
    execute('lines(3:6, col = "red")'),
    execute("2 + 2"),
    execute("w <- DT::datatable(iris[1:4, ]); w"),
    { op: "widget", name: "w" },
  );
  assert.equal(plots.plots.length, 2);
  assert.equal(update.plots.length, 1);
  assert.deepEqual(idle.plots, []);
  for (const path of [...plots.plots, ...update.plots]) {
    assert.equal(dirname(path), output);
    assert.equal(readFileSync(path).subarray(0, 8).toString("hex"), "89504e470d0a1a0a");
  }
  assert.notDeepEqual(readFileSync(plots.plots[1]), readFileSync(update.plots[0]));
  assert.ok(widget.objects.find(obj => obj.name === "w").widget);
  assert.notEqual(widget.widget, second.widget);
  for (const path of [widget.widget, second.widget]) {
    assert.ok(!relative(output, path).startsWith(".."));
    const html = readFileSync(path, "utf8");
    assert.match(html, /html-widget/);
    const scripts = [...html.matchAll(/<script src="([^"]+)"/g)];
    assert.ok(scripts.length);
    for (const [, src] of scripts) assert.ok(existsSync(join(dirname(path), src)), src);
  }
});

test("a temporary source repository supports install, update and removal offline", t => {
  const { run, project } = fixture(t);
  const pkg = "sessionExample";
  function repository(version) {
    const dir = join(project, version, "src", "contrib", pkg);
    mkdirSync(join(dir, "R"), { recursive: true });
    mkdirSync(join(dir, "man"));
    writeFileSync(join(dir, "DESCRIPTION"), [
      "Package: " + pkg, "Version: " + version, "Title: Integration Test",
      "Description: Offline installation test.", "License: MIT",
      "Author: Tester", "Maintainer: Tester <test@example.org>", "",
    ].join("\n"));
    writeFileSync(join(dir, "NAMESPACE"), "export(answer)\n");
    writeFileSync(join(dir, "R", "answer.R"), "answer <- function() 42\n");
    writeFileSync(join(dir, "man", "answer.Rd"), "\\name{answer}\\alias{answer}\\title{Answer}\\description{A number.}\n");
    const url = JSON.stringify(pathToFileURL(join(project, version)).href);
    return execute([
      'local({ old <- setwd("' + version + '/src/contrib"); on.exit(setwd(old))',
      'utils::tar("' + pkg + "_" + version + '.tar.gz", "' + pkg + '", compression = "gzip")',
      "tools::write_PACKAGES() })",
      'options(pkgType = "source", repos = c(CRAN = ' + url + "))",
    ].join("\n"));
  }
  const [, install, , update, remove] = run(
    repository("1.0"), { op: "install", name: pkg },
    repository("1.1"), { op: "update", name: pkg },
    { op: "remove", name: pkg },
  );
  for (const reply of [install, update, remove]) assert.ok(reply.ok, reply.error);
  assert.equal(install.packages.find(p => p.name === pkg).version, "1.0");
  assert.equal(update.packages.find(p => p.name === pkg).version, "1.1");
  assert.ok(!remove.packages.some(p => p.name === pkg));
});

test("RStudio project uses renv across restarts with isolated library, snapshot and restore", t => {
  const { run, project } = fixture(t);
  const path = join(project, "project.Rproj");
  const source = "Version: 1.0\n\nRestoreWorkspace: Default\n\nEncoding: UTF-8\n";
  writeFileSync(path, source);
  const [start, init, snapshot, restore, status] = run(
    { op: "start" }, { op: "renvInit" }, { op: "renvSnapshot" },
    { op: "renvRestore" }, { op: "renvStatus" },
  );
  for (const reply of [start, init, snapshot, restore, status]) assert.ok(reply.ok, reply.error);
  assert.match(start.output, /project\.Rproj/);
  assert.match(init.output, /renv[/\\]library/);
  assert.ok(restore.packages.some(pkg => pkg.name === "renv"));
  const lock = JSON.parse(readFileSync(join(project, "renv.lock"), "utf8"));
  assert.ok(lock.Packages.renv.Version);
  const [reopened, settings] = run({ op: "start" }, execute('cat(getOption("encoding"))'));
  assert.match(reopened.output, /renv[/\\]library/);
  assert.match(reopened.output, /renv\.lock/);
  assert.equal(settings.output, "UTF-8");
  assert.equal(readFileSync(path, "utf8"), source);
});

test("renv never mutates a shared library placed ahead of the project library", t => {
  const { run, project } = fixture(t);
  const name = "sharedExample";
  const shared = join(project, "shared", name);
  mkdirSync(shared, { recursive: true });
  const marker = join(shared, "DESCRIPTION");
  const description = "Package: sharedExample\nVersion: 1.0\nTitle: Shared package\n";
  writeFileSync(marker, description);
  const [init, swap, ...mutations] = run(
    { op: "renvInit" },
    execute('.libPaths(c(normalizePath("shared"), .libPaths()))'),
    { op: "remove", name },
    { op: "install", name },
    { op: "update", name },
    { op: "renvSnapshot" },
    { op: "renvRestore" },
  );
  assert.ok(init.ok, init.error);
  assert.ok(swap.ok, swap.error);
  for (const reply of mutations) {
    assert.equal(reply.ok, false);
    assert.match(reply.error, /project library/);
  }
  assert.equal(readFileSync(marker, "utf8"), description);
});
