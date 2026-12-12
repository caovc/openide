// Exercise the real protocol and renv option lookup without contacting a
// repository, installing packages or touching a user's library.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const service = fileURLToPath(new URL("./session.R", import.meta.url));
const mirror = "https://mirror.example.invalid/CRAN";
const repositories = [mirror, "https://repo.example.invalid:9443/lab%20packages", "https://[2001:db8::2]/r"];
const old = { CRAN: "https://previous.invalid" };
const originalOverride = { Primary: "https://previous-renv.invalid" };

// Install the test doubles before reading any requests. If setup fails,
// the R child exits before an operation can reach a real installer.
const bootstrap = String.raw`
local({
  replace <- function(package, key, value) {
    env <- asNamespace(package)
    unlockBinding(key, env)
    on.exit(lockBinding(key, env))
    assign(key, value, envir = env)
  }
  options(repos = c(CRAN = "https://previous.invalid"),
          renv.config.repos.override = c(Primary = "https://previous-renv.invalid"),
          openide.calls = list(), openide.lookups = 0L)
  replace("utils", "download.file", function(...) stop("network access is disabled"))
  record <- function(method, packages, repos) {
    entry <- list(method = method, packages = as.list(unname(packages)),
                  repos = as.list(repos), current = as.list(getOption("repos")),
                  override = as.list(getOption("renv.config.repos.override")))
    options(openide.calls = c(getOption("openide.calls"), list(entry)))
    if ("MirrorFail" %in% packages) stop("simulated installer failure")
  }
  if (Sys.getenv("TEST_RENV") == "1") {
    root <- getwd()
    lib <- renv::paths$library(project = root)
    dir.create(lib, recursive = TRUE)
    .libPaths(c(lib, .libPaths()))
    replace("renv", "project", function(...) root)
    install <- function(packages, ..., library, project, prompt, lock = FALSE) {
      stopifnot(identical(project, root), identical(normalizePath(lib), library), !prompt, !lock)
      record("renv-install", packages, renv::config$repos.override())
    }
    update <- function(packages, ..., library, project, prompt, lock = FALSE) {
      stopifnot(identical(project, root), identical(normalizePath(lib), library), !prompt, !lock)
      record("renv-update", packages, renv::config$repos.override())
    }
    replace("renv", "install", install)
    replace("renv", "update", update)
  }
  replace("utils", "available.packages", function(repos, ...) {
    options(openide.lookups = getOption("openide.lookups") + 1L, openide.repos = repos)
    matrix("2.0", nrow = 3L, dimnames = list(c("DemoAlpha","DemoBeta","MirrorFail"), "Version"))
  })
  replace("utils", "packageVersion", function(pkg, lib.loc = NULL, ...) {
    package_version(if (is.null(lib.loc)) "1.0" else "2.0")
  })
  replace("utils", "install.packages", function(pkgs, lib, repos, available, ...) {
    stopifnot(identical(repos, getOption("openide.repos")), identical(lib, Sys.getenv("R_LIBS_USER")))
    record("utils-install", pkgs, repos)
  })
  replace("utils", "installed.packages", function(...) {
    matrix(character(), ncol = 3L, dimnames = list(NULL, c("Package","Version","Title")))
  })
  source(Sys.getenv("TEST_SERVICE"), local = TRUE)
})
`;

const state = { op: "execute", code: 'cat(jsonlite::toJSON(list(repos=as.list(getOption("repos")), ' +
  'override=as.list(getOption("renv.config.repos.override")), lookups=getOption("openide.lookups"), ' +
  'calls=getOption("openide.calls")), auto_unbox=TRUE))' };

function run(t, renv, requests) {
  const root = mkdtempSync(join(tmpdir(), "openide-mirror-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const project = join(root, "project"), output = join(root, "output"), library = join(root, "library");
  for (const dir of [project, output, library]) mkdirSync(dir);
  const input = requests.concat({op: "stop"}).map((r, i) => JSON.stringify({id: i + 1, ...r}) + "\n").join("");
  const result = spawnSync("Rscript", ["--vanilla", "-e", bootstrap, output], {
    cwd: project, input, encoding: "utf8", timeout: 30000, maxBuffer: 8 * 1024 * 1024,
    env: {
      ...process.env, R_LIBS: [process.env.R_LIBS, process.env.R_LIBS_USER].filter(Boolean).join(delimiter),
      R_LIBS_USER: library, RENV_PATHS_ROOT: join(root, "cache"), TEST_RENV: renv ? "1" : "0",
      TEST_SERVICE: service, OPENIDE_REPLY_PREFIX: "repo-test:",
    },
  });
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(existsSync(join(project, "renv.lock")), false);
  assert.equal(existsSync(join(project, "renv", "settings.json")), false);
  const replies = result.stdout.split(/\r?\n/).filter(x => x.startsWith("repo-test:")).map(x => JSON.parse(x.slice(10)));
  assert.equal(replies.length, requests.length + 1, result.stderr);
  assert.ok(replies.pop().ok);
  return replies;
}

function restored(reply) {
  assert.ok(reply.ok, reply.error);
  const snapshot = JSON.parse(reply.output);
  assert.deepEqual(snapshot.repos, old);
  assert.deepEqual(snapshot.override, originalOverride);
  return snapshot;
}

for (const renv of [false, true]) {
  test((renv ? "renv" : "ordinary") + " installs and updates scope mirrors to one call", t => {
    const [single, after, batch, update, failure, errorState, defaults, final] = run(t, renv, [
      {op:"install", name:"DemoAlpha", repositories:[mirror]}, state,
      {op:"install", names:["DemoBeta","DemoAlpha","DemoBeta"], repositories},
      {op:"update", name:"DemoBeta", repositories},
      {op:"install", name:"MirrorFail", repositories}, state,
      {op:"install", name:"DemoAlpha"}, state,
    ]);
    for (const reply of [single, batch, update, defaults]) assert.ok(reply.ok, reply.error);
    assert.match(failure.error, /simulated installer failure/);
    assert.equal(restored(after).calls.length, 1);
    assert.equal(restored(errorState).calls.length, 4);
    const {calls} = restored(final);
    assert.deepEqual(calls.map(x => x.packages), [
      ["DemoAlpha"], ["DemoBeta","DemoAlpha"], ["DemoBeta"], ["MirrorFail"], ["DemoAlpha"],
    ]);
    const method = renv ? "renv-install" : "utils-install";
    assert.deepEqual(calls.map(x => x.method), [method, method, renv ? "renv-update" : method, method, method]);
    for (const [i, call] of calls.slice(0, 4).entries()) {
      const selected = i === 0 ? {CRAN: mirror} : {CRAN: mirror, OpenIDE1: repositories[1], OpenIDE2: repositories[2]};
      assert.deepEqual(call.repos, selected);
      assert.deepEqual(call.current, selected);
      assert.deepEqual(call.override, selected);
    }
    assert.deepEqual(calls.at(-1).repos, renv ? originalOverride : old);
    assert.deepEqual(calls.at(-1).current, old);
  });
}

test("all package names and sources are validated before lookup or installation", t => {
  const install = {op:"install", name:"DemoAlpha"};
  const urls = ["", "http://example.invalid", "file:///tmp/repo", "https://", "https://u:p@example.invalid",
    "https://example.invalid?q", mirror + "#", mirror + "\n", mirror + "\\a", mirror + " ", mirror + "%0D",
    mirror + "%7f", mirror + "%5c", mirror + "%Q1", mirror + "%", "https://-bad.invalid", "https://host..invalid",
    "https://example.invalid:0", "https://example.invalid:65536", "https://bad:port", "https://[2001::3::1]",
    "https://256.0.0.1", mirror + "界".repeat(700)];
  const cases = [
    ...[null, "text", {}, [], [null], [1], [mirror, []], Array(13).fill(mirror),
      ...urls.map(url => [mirror, url])].map(repositories => ({...install, repositories})),
    ...[[], [null], {}, null, "DemoAlpha", ["DemoAlpha", 5], ["DemoAlpha", ""], ["DemoAlpha", "pkg/name"],
      ["DemoAlpha", "bad."], ["DemoAlpha", "stats"], Array(101).fill("DemoAlpha")].map(names => ({op:"install", names, repositories})),
    {...install, names:["DemoBeta"]}, {op:"update", names:["DemoAlpha"]},
    {op:"load", name:"stats", repositories}, {op:"remove", name:"DemoAlpha", repositories},
  ];
  const replies = run(t, false, [...cases, state, {op:"install", names:["DemoAlpha","Unavailable"]}, state]);
  const last = restored(replies.pop());
  assert.match(replies.pop().error, /unavailable/);
  assert.equal(last.lookups, 1);
  assert.deepEqual(last.calls, []);
  assert.equal(restored(replies.pop()).lookups, 0);
  for (const [i, reply] of replies.entries()) assert.equal(reply.ok, false, JSON.stringify(cases[i]));
});

test("ordered sources accept explicit ports, UTF-8, IPv4, IPv6 and the exact size limits", t => {
  const urls = [mirror, "https://127.0.0.1:65535", "https://[::1]:44/仓库", "https://[::ffff:127.0.0.1]/src",
    mirror.padEnd(2048,"x"), ...Array.from({length:7}, (_, i) => mirror + "/" + i)];
  const [reply, end] = run(t, false, [{op:"install", names:Array(100).fill("DemoAlpha"), repositories:urls}, state]);
  assert.ok(reply.ok, reply.error);
  const call = restored(end).calls[0];
  assert.deepEqual(Object.values(call.repos), urls);
  assert.deepEqual(call.packages, ["DemoAlpha"]);
});
