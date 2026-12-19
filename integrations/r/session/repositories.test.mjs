// Exercise the real protocol and renv option lookup without contacting a
// remote repository or touching a user's library.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, realpathSync, rmSync } from "node:fs";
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
  options(pkgType = "source", repos = c(CRAN = "https://previous.invalid"),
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

// The real available.packages() reads different local indexes for the two
// formats. Simulate the host package type in this R child only, and replace
// the final installer so the test needs no platform binaries or compiler.
const platformSetup = String.raw`
local({
  platform <- .Platform
  platform$pkgType <- Sys.getenv("TEST_BINARY")
  unlockBinding(".Platform", baseenv())
  assign(".Platform", platform, envir = baseenv())
  lockBinding(".Platform", baseenv())
  options(pkgType = "both", repos = c(CRAN = "file:fixture"), openide.calls = list())
  catalog <- function(type, packages, versions) {
    path <- utils::contrib.url("fixture", type)
    dir.create(path, recursive = TRUE)
    write.dcf(data.frame(Package = packages, Version = versions), file.path(path, "PACKAGES"))
  }
  catalog(platform$pkgType, c("CommonPkg", "BinOnly", "UpgradePkg", "CurrentPkg"), c("1.0", "2.0", "1.2", "1.2"))
  catalog("source", c("CommonPkg", "SourceOnly", "UpgradePkg", "CurrentPkg"), c("1.1", "3.2", "2.1", "2.1"))
  installed <- function(pkg, version) {
    path <- file.path(Sys.getenv("R_LIBS_USER"), pkg)
    dir.create(path, showWarnings = FALSE)
    write.dcf(data.frame(Package = pkg, Version = version), file.path(path, "DESCRIPTION"))
  }
  installed("UpgradePkg", "1.0")
  installed("CurrentPkg", "1.2")
  replace <- function(key, value) {
    env <- asNamespace("utils")
    unlockBinding(key, env)
    on.exit(lockBinding(key, env))
    assign(key, value, envir = env)
  }
  replace("download.file", function(...) stop("network access is disabled"))
  replace("install.packages", function(pkgs, lib, repos, available, type = getOption("pkgType"), ...) {
    stopifnot(identical(lib, Sys.getenv("R_LIBS_USER")), type %in% c(platform$pkgType, "source"),
              all(available[pkgs, "Repository"] == utils::contrib.url(repos, type)))
    for (pkg in pkgs) {
      version <- available[pkg, "Version"]
      record <- paste(pkg, type, version)
      options(openide.calls = c(getOption("openide.calls"), list(record)))
      installed(pkg, version)
    }
  })
  source(Sys.getenv("TEST_SERVICE"), local = TRUE)
})
`;

const state = { op: "execute", code: 'cat(jsonlite::toJSON(list(repos=as.list(getOption("repos")), ' +
  'override=as.list(getOption("renv.config.repos.override")), lookups=getOption("openide.lookups"), ' +
  'calls=getOption("openide.calls")), auto_unbox=TRUE))' };

function run(t, renv, requests, binary = "", setup = "", timeout = 30000) {
  const root = mkdtempSync(join(tmpdir(), "openide-mirror-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const project = join(root, "project"), output = join(root, "output"), library = join(root, "library");
  for (const dir of [project, output, library]) mkdirSync(dir);
  const input = requests.concat({op: "stop"}).map((r, i) => JSON.stringify({id: i + 1, ...r}) + "\n").join("");
  const result = spawnSync("Rscript", ["--vanilla", "-e", setup || (binary ? platformSetup : bootstrap), output], {
    cwd: project, input, encoding: "utf8", timeout, maxBuffer: 8 * 1024 * 1024,
    env: {
      ...process.env, R_LIBS: [process.env.R_LIBS, process.env.R_LIBS_USER].filter(Boolean).join(delimiter),
      R_LIBS_USER: library, RENV_PATHS_ROOT: join(root, "cache"), TEST_RENV: renv ? "1" : "0",
      TEST_SERVICE: service, TEST_BINARY: binary, OPENIDE_REPLY_PREFIX: "repo-test:",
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
    "https://256.0.0.1", mirror + "界".repeat(700),
    ...["/.", "/..", "/a/../b", "/%2e", "/.%2E/path", "/a%2F%2e.%2fb", "/%23", "/%3f", "/%C2%85"].map(x => mirror + x)];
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
    mirror + "/a%2Fb%25%20%E9%95%9C%E5%83%8F", mirror.padEnd(2048,"x"), ...Array.from({length:6}, (_, i) => mirror + "/" + i)];
  const [reply, end] = run(t, false, [{op:"install", names:Array(100).fill("DemoAlpha"), repositories:urls}, state]);
  assert.ok(reply.ok, reply.error);
  const call = restored(end).calls[0];
  assert.deepEqual(Object.values(call.repos), urls);
  assert.deepEqual(call.packages, ["DemoAlpha"]);
});

for (const binary of ["win.binary", "mac.binary.big-sur-arm64"]) {
  test(binary + " preflights the actual installer type and falls back to source only when needed", t => {
    const [batch, upgrade, same, missing, , source, , binaryMissing, report] = run(t, false, [
      {op:"install", names:["CommonPkg", "SourceOnly", "BinOnly"]},
      {op:"update", name:"UpgradePkg"},
      {op:"update", name:"CurrentPkg"},
      {op:"install", names:["CommonPkg", "NoSuchPkg"]},
      {op:"execute", code:'options(pkgType="source")'},
      {op:"update", name:"CommonPkg"},
      {op:"execute", code:'options(pkgType="binary")'},
      {op:"install", name:"SourceOnly"},
      {op:"execute", code:'cat(jsonlite::toJSON(getOption("openide.calls"), auto_unbox=TRUE))'},
    ], binary);
    for (const reply of [batch, upgrade, same, source, report]) assert.ok(reply.ok, reply.error);
    for (const reply of [missing, binaryMissing]) assert.match(reply.error, /unavailable/);
    assert.deepEqual(JSON.parse(report.output), [
      "CommonPkg " + binary + " 1.0", "BinOnly " + binary + " 2.0", "SourceOnly source 3.2",
      "UpgradePkg " + binary + " 1.2", "CommonPkg source 1.1",
    ]);
  });
}

test("renv rejects local archives and project paths before resolving any package", t => {
  const setup = {op:"execute", code:[
    'file.create("DemoLocal", "Example.zip", "Example.tgz", "Example.tar.gz")',
    'dir.create("work"); setwd("work"); file.create("CurrentLocal")',
  ].join("\n")};
  const names = ["Example.zip", "Example.tgz", "Example.tar.gz", "Example.ZIP", "DemoLocal", "CurrentLocal"];
  const rejected = names.flatMap(name => [
    {op:"install", names:["DemoAlpha", name], repositories},
    {op:"update", name, repositories},
  ]);
  const [prepared, ...replies] = run(t, true, [setup, ...rejected, state]);
  assert.ok(prepared.ok, prepared.error);
  assert.deepEqual(restored(replies.pop()).calls, []);
  for (const reply of replies) assert.match(reply.error, /local package path/);
});

test("update checks read the selected mirrors once and restore the session repos", t => {
  const [checked, end] = run(t, false, [
    {op:"packages", checkUpdates:true, repositories},
    state,
  ]);
  assert.ok(checked.ok, checked.error);
  assert.deepEqual(checked.updates, []);
  assert.match(checked.packageIndexTime, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/);
  assert.equal(checked.packageIndexStale, undefined);
  assert.equal(checked.packageIndexError, undefined);
  const snapshot = restored(end);
  assert.equal(snapshot.lookups, 1);
  assert.deepEqual(snapshot.calls, []);
});

test("a loaded package blocks the entire selection and names every affected package", t => {
  const [result, end] = run(t, false, [
    {op:"install", names:["DemoAlpha", "jsonlite", "stats", "jsonlite"], repositories},
    state,
  ]);
  assert.match(result.error, /Restart R before changing a loaded package/);
  assert.match(result.error, /jsonlite, stats/);
  assert.match(result.error, /separate R session/);
  assert.doesNotMatch(result.error, /DemoAlpha/);
  const snapshot = restored(end);
  assert.deepEqual(snapshot.calls, []);
  assert.equal(snapshot.lookups, 0);
});

const upgradeOrigin = mirror + "/src/contrib";
const upgradeSetup = `
local({
  replace <- function(package, key, value) {
    env <- asNamespace(package)
    unlockBinding(key, env)
    on.exit(lockBinding(key, env))
    assign(key, value, envir = env)
  }
  options(pkgType = "source", repos = c(CRAN = "https://previous.invalid"),
          renv.config.repos.override = c(Primary = "https://previous-renv.invalid"),
          openide.calls = list(), openide.lookups = 0L)
  replace("utils", "download.file", function(...) stop("network access is disabled"))
  lib <- Sys.getenv("R_LIBS_USER")
  .libPaths(c(lib, .libPaths()))
  write_pkg <- function(pkg, version, destination = lib) {
    meta <- file.path(destination, pkg, "Meta")
    dir.create(meta, recursive = TRUE, showWarnings = FALSE)
    desc <- c(Package = pkg, Version = version, Title = "Upgrade test",
              Description = "Batch upgrade test.", License = "MIT", Built = paste("R", getRversion()))
    saveRDS(list(DESCRIPTION = desc, Built = list(R = getRversion())), file.path(meta, "package.rds"))
  }
  write_pkg("DemoAlpha", "1.0")
  write_pkg("MirrorFail", "1.0")
  write_pkg("StalePkg", "1.0")
  origin <- ${JSON.stringify(upgradeOrigin)}
  replace("utils", "download.file", function(url, destfile, ...) {
    stopifnot(startsWith(url, paste0(origin, "/")))
    pkg <- sub("_.*", "", basename(url))
    old <- setwd(dirname(destfile))
    on.exit(setwd(old))
    dir.create(pkg)
    write.dcf(data.frame(Package = getOption("demo.name", pkg), Version = getOption("demo.archive", "2.0")),
              file.path(pkg, "DESCRIPTION"))
    utils::tar(destfile, pkg, compression="gzip")
    0L
  })
  record <- function(pkgs, lib, repos) {
    options(openide.calls = c(getOption("openide.calls"), list(list(
      packages = as.list(unname(pkgs)), lib = lib, repos = as.list(repos)))))
    if ("MirrorFail" %in% pkgs) stop("simulated installer failure")
  }
  replace("utils", "available.packages", function(repos, ...) {
    options(openide.lookups = getOption("openide.lookups") + 1L)
    matrix(c("2.0", getOption("demo.target", "2.0"), "2.0", rep(origin, 3L),
             rep(getOption("demo.checksum", ""), 3L)), nrow = 3L,
           dimnames = list(c("DemoAlpha", "MirrorFail", "StalePkg"), c("Version", "Repository", "MD5sum")))
  })
  replace("utils", "install.packages", function(pkgs, lib, repos, available, ...) {
    if (is.null(repos)) {
      stopifnot(file.exists(pkgs), startsWith(pkgs, commandArgs(trailingOnly=TRUE)[1L]))
      pkg <- sub("_.*", "", basename(pkgs))
      record(pkg, lib, getOption("repos"))
      return(write_pkg(pkg, "2.0", lib))
    }
    stopifnot(identical(lib, Sys.getenv("R_LIBS_USER")), all(pkgs %in% rownames(available)))
    record(pkgs, lib, repos)
    for (pkg in pkgs) write_pkg(pkg, unname(available[pkg, "Version"]))
  })
  source(Sys.getenv("TEST_SERVICE"), local = TRUE)
})
`;

test("batch upgrade lists the library before writing, keeps one failure, and retries only that package", t => {
  const names = ["DemoAlpha", "MirrorFail"];
  const [badName, badRetry, plan, done, retry, switched, blocked, end] = run(t, false, [
    {op:"upgrade", names:["bad."], plan:true, repositories},
    {op:"upgrade", retryFailed:true, names:["DemoAlpha"], repositories},
    {op:"upgrade", names, plan:true, repositories},
    {op:"upgrade", names, repositories},
    {op:"upgrade", retryFailed:true, repositories},
    {op:"execute", code:'Sys.setenv(R_LIBS_USER=file.path(getwd(), "no-such-parent", "lib"))'},
    {op:"upgrade", names:["MirrorFail"], plan:true, repositories},
    state,
  ], "", upgradeSetup);
  assert.equal(badName.ok, false);
  assert.match(badName.error, /Invalid package name/);
  assert.equal(badName.upgrades, undefined);
  assert.equal(badRetry.ok, false);
  assert.match(badRetry.error, /failed the last upgrade/);
  assert.equal(badRetry.upgrades, undefined);

  assert.ok(plan.ok, plan.error);
  assert.deepEqual(plan.upgrades.map(item => item.name), names);
  for (const item of plan.upgrades) {
    assert.equal(item.version, "1.0");
    assert.equal(item.available, "2.0");
    assert.equal(item.repository, upgradeOrigin);
    assert.equal(item.library, plan.upgrades[0].library);
    assert.equal(item.status, "planned");
    assert.equal(item.error, undefined);
  }
  assert.equal(plan.packages.find(pkg => pkg.name === "DemoAlpha").version, "1.0");
  assert.equal(plan.packages.find(pkg => pkg.name === "StalePkg").version, "1.0");

  assert.ok(done.ok, done.error);
  assert.equal(done.error, undefined);
  assert.deepEqual(done.upgrades.map(item => item.status), ["upgraded", "failed"]);
  assert.equal(done.upgrades[0].error, undefined);
  assert.match(done.upgrades[1].error, /simulated installer failure/);
  for (const item of done.upgrades) {
    assert.equal(item.version, "1.0");
    assert.equal(item.available, "2.0");
    assert.equal(item.repository, upgradeOrigin);
    assert.equal(item.library, plan.upgrades[0].library);
  }
  assert.equal(done.packages.find(pkg => pkg.name === "DemoAlpha").version, "2.0");
  assert.equal(done.packages.find(pkg => pkg.name === "MirrorFail").version, "1.0");
  assert.equal(done.packages.find(pkg => pkg.name === "StalePkg").version, "1.0");

  assert.ok(retry.ok, retry.error);
  assert.deepEqual(retry.upgrades.map(item => item.name), ["MirrorFail"]);
  assert.equal(retry.upgrades[0].status, "failed");
  assert.match(retry.upgrades[0].error, /simulated installer failure/);
  assert.equal(retry.packages.find(pkg => pkg.name === "DemoAlpha").version, "2.0");
  assert.equal(retry.packages.find(pkg => pkg.name === "MirrorFail").version, "1.0");
  assert.equal(retry.packages.find(pkg => pkg.name === "StalePkg").version, "1.0");

  assert.ok(switched.ok, switched.error);
  assert.ok(blocked.ok, blocked.error);
  const refused = blocked.upgrades[0];
  assert.equal(refused.name, "MirrorFail");
  assert.equal(refused.version, "1.0");
  assert.equal(refused.available, "2.0");
  assert.equal(refused.repository, upgradeOrigin);
  assert.equal(refused.status, "read-only");
  assert.equal(refused.error, "Cannot write to " + refused.library);
  assert.match(refused.library, /no-such-parent\/lib$/);
  assert.equal(blocked.packages.find(pkg => pkg.name === "MirrorFail").version, "1.0");

  const snapshot = restored(end);
  assert.equal(snapshot.lookups, 4);
  assert.deepEqual(snapshot.calls.map(call => call.packages), [
    ["DemoAlpha"], ["MirrorFail"], ["MirrorFail"],
  ]);
  const selected = {CRAN: mirror, OpenIDE1: repositories[1], OpenIDE2: repositories[2]};
  for (const call of snapshot.calls) assert.deepEqual(call.repos, selected);
  assert.equal(realpathSync(plan.upgrades[0].library), realpathSync(snapshot.calls[0].lib));
});

test("reviewed upgrades recheck every target before writing and consume one approval", t => {
  const names = ["DemoAlpha", "MirrorFail"];
  const plan = { op: "upgrade", names, repositories, plan: true };
  const apply = (upgradePlan, options = {}) => ({ op: "upgrade", names, repositories, upgradePlan, ...options });
  const [first, , target, , second, selection, third, source, fourth, , library, untouched, before, fifth, done,
    replay, again, retry, after] = run(t, false, [
    plan, { op: "execute", code: 'options(demo.target = "3.0")' }, apply(1),
    { op: "execute", code: 'options(demo.target = "2.0")' }, plan, apply(2, { names: ["StalePkg"] }),
    plan, apply(3, { repositories: [mirror] }),
    plan, { op: "execute", code: 'saved <- Sys.getenv("R_LIBS_USER"); Sys.setenv(R_LIBS_USER=file.path(getwd(), "other"))' },
    apply(4), { op: "execute", code: 'stopifnot(!dir.exists("other")); Sys.setenv(R_LIBS_USER=saved)' },
    state, plan, apply(5), apply(5),
    { ...plan, names: ["MirrorFail"] },
    { op: "upgrade", retryFailed: true, repositories, upgradePlan: 6 }, state,
  ], "", upgradeSetup);
  assert.deepEqual([first, second, third, fourth, fifth, again].map(r => r.upgradePlan), [1, 2, 3, 4, 5, 6]);
  for (const reply of [target, selection, source, library, replay]) {
    assert.equal(reply.ok, false);
    assert.equal(reply.errorCode, "upgradePlanChanged", reply.error);
    assert.equal(reply.upgrades, undefined);
  }
  assert.ok(untouched.ok, untouched.error);
  assert.equal(restored(before).calls.length, 0);
  assert.ok(done.ok, done.error);
  assert.deepEqual(done.upgrades.map(row => row.status), ["upgraded", "failed"]);
  assert.ok(retry.ok, retry.error);
  assert.deepEqual(retry.upgrades.map(row => row.name), ["MirrorFail"]);
  assert.deepEqual(restored(after).calls.map(call => call.packages), [["DemoAlpha"], ["MirrorFail"], ["MirrorFail"]]);
});

test("reviewed upgrades reject different archive contents before calling an installer", t => {
  const plan = { op: "upgrade", names: ["DemoAlpha"], repositories, plan: true };
  const apply = upgradePlan => ({ op: "upgrade", names: plan.names, repositories, upgradePlan });
  const [, , version, , , name, end] = run(t, false, [
    plan, { op: "execute", code: 'options(demo.archive = "3.0")' }, apply(1),
    plan, { op: "execute", code: 'options(demo.archive = "2.0", demo.name = "Other")' }, apply(2), state,
  ], "", upgradeSetup);
  for (const reply of [version, name]) {
    assert.ok(reply.ok, reply.error);
    assert.equal(reply.upgrades[0].status, "failed");
    assert.match(reply.upgrades[0].error, /reviewed name and version/);
    assert.equal(reply.packages.find(pkg => pkg.name === "DemoAlpha").version, "1.0");
  }
  assert.deepEqual(restored(end).calls, []);
});

test("a foreign package origin never becomes ready and a changed archive checksum blocks installation", t => {
  const plan = { op: "upgrade", names: ["DemoAlpha"], plan: true };
  const [unsupported, , preview, result, end] = run(t, false, [
    plan, { op: "execute", code: 'options(demo.checksum = strrep("0", 32L))' },
    { ...plan, repositories }, { op: "upgrade", names: plan.names, repositories, upgradePlan: 2 }, state,
  ], "", upgradeSetup);
  assert.equal(unsupported.upgrades[0].status, "unsupported-source");
  assert.match(unsupported.upgrades[0].error, /package source/);
  assert.equal(preview.upgrades[0].status, "planned");
  assert.equal(result.upgrades[0].status, "failed");
  assert.match(result.upgrades[0].error, /no longer matches/);
  assert.deepEqual(restored(end).calls, []);
});

test("a missing relative upgrade library is bound to its reviewed parent before creation", t => {
  const plan = { op: "upgrade", names: ["DemoAlpha"], repositories, plan: true };
  const apply = upgradePlan => ({ op: "upgrade", names: plan.names, repositories, upgradePlan });
  const [setup, before, , changed, safe, second, result, end] = run(t, false, [
    { op: "execute", code: 'Sys.setenv(R_LIBS_USER="fresh"); dir.create("other")' }, plan,
    { op: "execute", code: 'setwd("other")' }, apply(1),
    { op: "execute", code: 'stopifnot(!dir.exists("fresh"), !dir.exists("../fresh")); setwd("..")' },
    plan, apply(2), state,
  ], "", upgradeSetup);
  for (const reply of [setup, before, safe, second, result]) assert.ok(reply.ok, reply.error);
  assert.equal(changed.errorCode, "upgradePlanChanged");
  assert.match(before.upgrades[0].library, /\/project\/fresh$/);
  assert.equal(result.upgrades[0].status, "upgraded", result.upgrades[0].error);
  const calls = restored(end).calls;
  assert.equal(calls.length, 1);
  assert.equal(realpathSync(calls[0].lib), realpathSync(before.upgrades[0].library));
});

// Exercise a real renv installer with two offline repositories. The old
// repository record and the override both offer 3.0. Only the approved
// repository has 2.0 and it keeps both archives even after its index changes.
test("renv upgrades install the reviewed archive despite a newer cached record and a different override", t => {
  const setup = String.raw`
    root <- normalizePath(getwd(), winslash = "/")
    user_library <- Sys.getenv("R_LIBS_USER")
    Sys.setenv(RENV_CONFIG_AUTOLOADER_ENABLED = "FALSE")
    options(renv.config.sandbox.enabled = FALSE, renv.config.auto.snapshot = FALSE,
            renv.config.consent = TRUE, renv.config.sysreqs.check = FALSE)
    pkg <- "DemoAlpha"
    repo <- function(name) file.path(root, name, "src", "contrib")
    archive <- function(name, version, pkg = "DemoAlpha", extra = character()) {
      path <- repo(name)
      dir.create(path, showWarnings = FALSE, recursive = TRUE)
      old <- setwd(path)
      on.exit(setwd(old))
      dir.create(file.path(pkg, "R"), showWarnings = FALSE, recursive = TRUE)
      writeLines(c(paste("Package:", pkg), paste("Version:", version), "Title: Local Test",
                   "Description: An offline test.", "License: MIT", "Author: Test",
                   "Maintainer: Test <test@example.org>", extra), file.path(pkg, "DESCRIPTION"))
      writeLines("export(answer)", file.path(pkg, "NAMESPACE"))
      writeLines("answer <- function() 42", file.path(pkg, "R", "answer.R"))
      utils::tar(paste0(pkg, "_", version, ".tar.gz"), pkg, compression = "gzip")
      write.dcf(data.frame(Package = pkg, Version = version), "PACKAGES")
    }
    index <- function(version) {
      write.dcf(data.frame(Package = c(pkg, "DepAlpha"), Version = c(version, "1.0")),
                file.path(repo("approved"), "PACKAGES"))
    }
    archive("approved", "2.0")
    archive("approved", "3.0")
    archive("approved", "1.0", "DepAlpha")
    index("3.0")
    archive("shadow", "3.0")
    url <- function(name) paste0(if (.Platform$OS.type == "windows") "file:///" else "file://", file.path(root, name))
    approved <- c(CRAN = url("approved"))
    shadow <- c(CRAN = url("shadow"))
    options(repos = approved, pkgType = "source")
    renv::load(project = root, quiet = TRUE)
    options(repos = approved, pkgType = "source")
    lib <- renv::paths$library(project = root)
    dir.create(file.path(lib, pkg, "Meta"), recursive = TRUE)
    desc <- c(Package = pkg, Version = "1.0", Title = "Upgrade test", Description = "Offline test.",
              License = "MIT", Built = paste("R", getRversion()))
    saveRDS(list(DESCRIPTION = desc, Built = list(R = getRversion())), file.path(lib, pkg, "Meta", "package.rds"))
    stopifnot(renv:::renv_available_packages_latest(pkg)$Version == "3.0")
    index("2.0")
    options(renv.config.repos.override = shadow)
  `;
  const check = String.raw`
    installed <- utils::packageDescription(pkg, lib.loc = lib)
    stopifnot(installed$Version == "2.0", identical(installed$RemoteRepos, approved[[1L]]),
              identical(getOption("repos"), approved), identical(getOption("renv.config.repos.override"), shadow),
              !dir.exists(file.path(user_library, pkg)))
    archive("approved", "4.0", extra = "Imports: DepAlpha")
    index("4.0")
  `;
  const noDependency = String.raw`
    stopifnot(!dir.exists(file.path(lib, "DepAlpha")), utils::packageVersion(pkg, lib.loc = lib) == "2.0")
    dir.create("another-library")
    .libPaths(c("another-library", .libPaths()))
  `;
  const plan = { op: "upgrade", names: ["DemoAlpha"], plan: true };
  const foreignLibrary = String.raw`
    Sys.setenv(RENV_PATHS_LIBRARY = file.path(dirname(root), "another-project"))
    external <- renv::paths$library(project = root)
    dir.create(external, recursive = TRUE)
    .libPaths(c(external, .libPaths()))
  `;
  const [prepared, before, result, checked, next, missing, untouched, refused, changed, external] = run(t, true, [
    { op: "execute", code: setup }, plan, { op: "upgrade", names: plan.names, upgradePlan: 1 },
    { op: "execute", code: check }, plan, { op: "upgrade", names: plan.names, upgradePlan: 2 },
    { op: "execute", code: noDependency }, plan, { op: "execute", code: foreignLibrary }, plan,
  ], "", 'options(repos=c(CRAN="file:offline")); source(Sys.getenv("TEST_SERVICE"), local=TRUE)', 90000);
  for (const reply of [prepared, before, result]) assert.ok(reply.ok, reply.error);
  assert.equal(before.upgrades[0].available, "2.0");
  assert.match(before.upgrades[0].repository, /\/approved\/src\/contrib$/);
  assert.equal(result.upgrades[0].status, "upgraded", result.upgrades[0].error);
  assert.equal(result.packages.find(pkg => pkg.name === "DemoAlpha").version, "2.0");
  assert.ok(checked.ok, checked.error);
  assert.equal(next.upgrades[0].available, "4.0");
  assert.equal(missing.upgrades[0].status, "failed");
  assert.match(missing.upgrades[0].error, /DepAlpha/);
  assert.ok(untouched.ok, untouched.error);
  assert.equal(refused.ok, false);
  assert.match(refused.error, /project library/);
  assert.ok(changed.ok, changed.error);
  assert.ok(external.ok, external.error);
  assert.equal(external.upgrades[0].status, "unsupported-renv");
  assert.equal(existsSync(join(external.upgrades[0].library, "DemoAlpha")), false);
});
