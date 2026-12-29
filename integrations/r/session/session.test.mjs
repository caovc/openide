// Integration tests: Rscript with jsonlite, renv and DT on its library path.
// A real child exercises script startup, the wire format and session state.
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { chmodSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, readlinkSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { crc32, deflateRawSync, inflateSync } from "node:zlib";
import { tmpdir } from "node:os";
import { basename, delimiter, dirname, join, relative } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const service = fileURLToPath(new URL("./session.R", import.meta.url));

function fixture(t, replyPrefix = "", { baseLibraries = false, env: extraEnv = {}, timeout = 30000 } = {}) {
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
    ...extraEnv,
    OPENIDE_REPLY_PREFIX: replyPrefix,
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
    // Retain jsonlite but hide optional site packages for fallback coverage.
    const entry = baseLibraries ? ["-e", 'invisible(loadNamespace("jsonlite")); ' +
      '.libPaths(.Library, include.site=FALSE); source(' + JSON.stringify(service) + ')'] : [service];
    const result = spawnSync("Rscript", ["--vanilla", ...entry, output], {
      cwd: project, env, input, encoding: "utf8", timeout, maxBuffer: 16 * 1024 * 1024,
    });
    assert.ifError(result.error);
    assert.equal(result.status, 0, result.stderr);
    const replies = [];
    for (const line of result.stdout.split(/\r?\n/)) {
      if (!line) continue;
      if (line.startsWith(replyPrefix + "{")) replies.push(JSON.parse(line.slice(replyPrefix.length)));
      else diagnostics.push(line);
    }
    assert.equal(replies.length, requests.length + 1, result.stderr);
    for (const [index, reply] of replies.entries()) {
      assert.equal(reply.id, index + 1);
      assert.equal(typeof reply.ok, "boolean");
      if (!reply.ok) assert.ok(reply.error || reply.interrupted === true);
    }
    assert.equal(replies.pop().ok, true);
    return replies;
  }
  function open(startup = "") {
    const entry = startup ? ["-e", startup + "; source(" + JSON.stringify(service) + ")"] : [service];
    const child = spawn("Rscript", ["--vanilla", ...entry, output], {
      cwd: project, env, stdio: ["pipe", "pipe", "pipe"],
    });
    let stderr = "";
    child.stderr.setEncoding("utf8");
    child.stderr.on("data", chunk => { stderr += chunk; });
    child.stdin.on("error", () => {});
    let buffer = "";
    const pending = [];
    const deadline = Date.now() + 30000;
    const fail = error => {
      for (const waiter of pending.splice(0)) waiter.reject(error);
    };
    child.on("error", fail);
    // close follows the last stdout chunk. exit can arrive before that chunk.
    child.on("close", () => {
      if (pending.length) fail(new Error(stderr || "R session closed"));
    });
    child.stdout.setEncoding("utf8");
    child.stdout.on("data", chunk => {
      buffer += chunk;
      for (;;) {
        const nl = buffer.indexOf("\n");
        if (nl < 0) break;
        const line = buffer.slice(0, nl).trim();
        buffer = buffer.slice(nl + 1);
        if (!line.startsWith("{")) continue;
        let reply;
        try { reply = JSON.parse(line); } catch { continue; }
        const waiter = pending.shift();
        if (waiter) waiter.resolve(reply);
      }
    });
    let nextID = 1;
    function send(request) {
      const id = nextID++;
      return new Promise((resolve, reject) => {
        const left = deadline - Date.now();
        if (left <= 0) {
          reject(new Error(`session deadline\n${stderr}`));
          return;
        }
        const timer = setTimeout(() => {
          // A timed-out request can still own stdin. Never wait indefinitely
          // for it to read the stop command during fixture cleanup.
          reject(new Error(`session reply timed out\n${stderr}`));
          child.kill("SIGKILL");
        }, left);
        pending.push({
          resolve: reply => { clearTimeout(timer); resolve(reply); },
          reject: error => { clearTimeout(timer); reject(error); },
        });
        child.stdin.write(JSON.stringify({ id, ...request }) + "\n");
      });
    }
    async function stop() {
      try { await send({ op: "stop" }); } catch {
        if (child.exitCode === null && child.signalCode === null) child.kill("SIGKILL");
      }
      try { child.stdin.end(); } catch { /* The process may already have closed the pipe. */ }
      if (child.exitCode === null && child.signalCode === null) {
        await new Promise(resolve => child.once("close", resolve));
      }
    }
    t.after(() => { child.kill("SIGKILL"); });
    return { send, stop, stderr: () => stderr };
  }
  return { project, output, run, diagnostics, open, env };
}

function pdfPagePoints(file) {
  const data = readFileSync(file);
  const box = text => {
    const match = text.match(/\/MediaBox\s*\[\s*(-?\d*\.?\d+)\s+(-?\d*\.?\d+)\s+(-?\d*\.?\d+)\s+(-?\d*\.?\d+)\s*\]/);
    return match ? [Number(match[3]), Number(match[4])] : null;
  };
  const direct = box(data.toString("latin1"));
  if (direct) return direct;
  let offset = 0;
  while (offset < data.length) {
    const start = data.indexOf("stream", offset);
    if (start < 0) break;
    let at = start + 6;
    if (data[at] === 0x0d && data[at + 1] === 0x0a) at += 2;
    else if (data[at] === 0x0a) at += 1;
    const end = data.indexOf("endstream", at);
    if (end < 0) break;
    try {
      const found = box(inflateSync(data.subarray(at, end)).toString("latin1"));
      if (found) return found;
    } catch { /* This stream is not deflate. */ }
    offset = end + 9;
  }
  throw new Error(`PDF page size missing in ${file}`);
}

function svgPagePoints(file) {
  const text = readFileSync(file, "utf8");
  const match = text.match(/\swidth="([\d.]+)pt"\s+height="([\d.]+)pt"/);
  if (!match) throw new Error(`SVG page size missing in ${file}`);
  return [Number(match[1]), Number(match[2])];
}

function assertPagePoints(actual, widthIn, heightIn) {
  const widthPt = widthIn * 72;
  const heightPt = heightIn * 72;
  assert.ok(Math.abs(actual[0] - widthPt) < 0.05 && Math.abs(actual[1] - heightPt) < 0.05,
    `${actual} is not ${widthIn} x ${heightIn} inches`);
}

function execute(code) {
  return { op: "execute", code };
}

// The file is in the private output folder. Native paths are never RPC fields.
const workspaceId = "entry123456789012345678901";
function workspaceRequest(op, extra = {}) {
  return { op: "workspace" + op, workspaceId, ...extra };
}

test("R workspace preview, keep existing and replace use a single staged image", t => {
  const { run, output } = fixture(t);
  const [init, made, saved, edited, preview, merged, verified, again, replaced, after] = run(
    { op: "start" },
    execute("model <- 9L; .hidden <- 'safe'; visits <- data.frame(id=1:3, note=c('甲','乙','丙')); set.seed(104)"),
    execute("save(model,.hidden,visits,file=" + JSON.stringify(join(output,"workspace-"+workspaceId+".RData")) + ")"),
    execute("rm(.hidden, visits); model <- -1L; extra <- TRUE"),
    workspaceRequest("Preview"), workspaceRequest("Apply"),
    execute("stopifnot(model == -1L, .hidden == 'safe', visits$note[2] == '乙', extra)"),
    workspaceRequest("Preview"), workspaceRequest("Apply", { workspaceReplace: true }),
    execute("stopifnot(model == 9L, .hidden == 'safe', identical(visits$id,1:3), extra)"));
  for (const reply of [init, made, saved, edited, preview, merged, verified, again, replaced, after]) {
    assert.ok(reply.ok, reply.error);
  }
  assert.equal(preview.objects, undefined);
  assert.equal(preview.workspace.count, 3);
  assert.deepEqual(preview.workspace.duplicates, ["model"]);
  assert.equal(preview.workspace.protected, 0);
  assert.deepEqual(preview.workspace.examples.sort(), [".hidden", "visits"]);
  assert.equal(merged.workspace.count, 2);
  assert.equal(merged.workspace.conflicts, 1);
  assert.deepEqual(merged.objects.map(o => o.name).sort(), [".hidden", "extra", "model", "visits"]);
  assert.equal(replaced.workspace.count, 3);
  assert.ok(existsSync(join(output, "workspace-" + workspaceId + ".RData")));
});

test("R workspace rejects lost previews, wrong tickets, untrusted fields and overwrites", t => {
  const { run, output } = fixture(t);
  const [cold, created, saved, overwrite, edit, wrong, preview, cancel, undone, fresh, mismatch, valid,
    second, stale, refused, badId, badField, later, final] = run(
    workspaceRequest("Save"), execute("x <- 2L"), execute("save(x,file=" + JSON.stringify(join(output,"workspace-"+workspaceId+".RData")) + ")"),
    workspaceRequest("Save"), execute("rm(x)"), workspaceRequest("Preview", { path: "out" }),
    workspaceRequest("Preview"), workspaceRequest("Cancel"), workspaceRequest("Apply"),
    workspaceRequest("Preview"), workspaceRequest("Apply", { workspaceId: "a".repeat(26) }),
    workspaceRequest("Apply"), workspaceRequest("Preview"), execute("x <- 4L"),
    workspaceRequest("Apply", { workspaceReplace: true }),
    workspaceRequest("Preview", { workspaceId: "../" + "x".repeat(23) }),
    workspaceRequest("Preview", { code: "stop('test')" }),
    workspaceRequest("Apply"), execute("stopifnot(x == 4L)"));
  for (const reply of [cold, overwrite, wrong, undone, mismatch, refused, badId, badField, later]) {
    assert.equal(reply.ok, false, JSON.stringify(reply).slice(0, 200));
  }
  for (const reply of [created, saved, edit, preview, cancel, fresh, valid, second, stale, final]) {
    assert.ok(reply.ok, reply.error);
  }
  assert.equal(valid.workspace.count, 1);
  writeFileSync(join(output, "workspace-" + workspaceId + ".RData"), "bad input");
  const [, broken, untouched] = run(execute("keep <- 3"), workspaceRequest("Preview"), execute("stopifnot(keep == 3)"));
  assert.equal(broken.ok, false);
  assert.ok(untouched.ok, untouched.error);
});

test("R workspace checks escaped object names before changing the active environment", t => {
  const { run, output } = fixture(t);
  const target = JSON.stringify(join(output, "workspace-" + workspaceId + ".RData"));
  const [made, rejected, unchanged] = run(
    execute("study <- 2L; local({ incoming <- new.env(parent=emptyenv()); incoming$study <- 31L; " +
      "for(i in 1:3200) assign(paste0('g',i,strrep(intToUtf8(1),930)), i, envir=incoming); " +
      "save(list=ls(incoming),envir=incoming,file=" + target + ") })"),
    workspaceRequest("Preview"), execute("stopifnot(study==2L,length(ls())==1L)"));
  assert.ok(made.ok, made.error);
  assert.equal(rejected.ok, false);
  assert.equal(rejected.errorCode, "workspaceNames");
  assert.ok(unchanged.ok, unchanged.error);
});

test("R workspace returns a confirmed receipt if the refreshed catalog exceeds the frame", t => {
  const { output, project } = fixture(t);
  writeFileSync(join(output, "session.R"), readFileSync(service));
  const script = String.raw`
    local({
      root <- Sys.getenv("OPENIDE_ARK_SESSION_DIR")
      svc <- new.env(parent=baseenv())
      source(file.path(root, "session.R"), local=svc)
      call <- function(id, op, ...) {
        jsonlite::write_json(list(id=id,op=op,...),file.path(root,"request.json"),auto_unbox=TRUE)
        getOption("openide.ark.dispatch")()
        jsonlite::read_json(file.path(root,"response.json"))
      }
      ticket <- strrep("w",26L)
      stopifnot(call(1L,"execute",code="study <- 2L")$ok)
      study <- 31L
      save(study,file=file.path(root,paste0("workspace-",ticket,".RData")))
      stopifnot(call(2L,"workspacePreview",workspaceId=ticket)$ok)
      service <- environment(getOption("openide.ark.dispatch"))
      old <- service$payload_limit
      stopifnot(old > 1000)
      service$payload_limit <- 210L
      result <- call(3L,"workspaceApply",workspaceId=ticket,workspaceReplace=TRUE)
      stopifnot(result$ok,isTRUE(result$workspace$catalogOmitted),result$workspace$count==1L,
                identical(result$workspace$id,ticket),identical(.GlobalEnv$study,31L),
                length(result$objects)==0L,is.null(result$consoleIndex))
      # A large catalog must also not mask later outputs or errors.
      service$payload_limit <- 600L
      nextStep <- call(4L,"execute",code="study <- study+1L; data <- as.list(1:100); cat(study)")
      stopifnot(nextStep$ok,trimws(nextStep$output)=="32",identical(nextStep$catalogStatus,"omitted"))
      failed <- call(5L,"execute",code="stop('original problem')")
      stopifnot(!failed$ok,failed$error=="original problem",identical(failed$catalogStatus,"omitted"))
      service$payload_limit <- old
      refreshed <- call(6L,"execute",code="rm(data)")
      stopifnot(refreshed$ok,length(refreshed$objects)==1L,refreshed$objects[[1L]]$name=="study",
                length(refreshed$consoleIndex$packages)>0L)
    },envir=new.env(parent=baseenv()))
  `;
  writeFileSync(join(project,"workspace.R"), script);
  const check = spawnSync("Rscript", ["--vanilla","workspace.R"], {
    cwd:project,encoding:"utf8",timeout:30000,env:{...process.env,OPENIDE_ARK_SESSION_DIR:output},
  });
  assert.ifError(check.error);
  assert.equal(check.status,0,check.stderr);
});

test("R workspace protects bindings, avoids running delayed promises, and reads base R gzip files", t => {
  const { run, output, project } = fixture(t);
  const path = JSON.stringify(join(output, "workspace-" + workspaceId + ".RData"));
  const [setup, preview, rejected, unchanged, preview2, keep, check, save] = run(
    execute("set.seed(1); a <- 1; b <- 2; c1 <- 3; save(a,b,c1,.Random.seed,file=" + path + "); " +
      "rm(a,b,c1); set.seed(502); before <- .Random.seed; " +
      "makeActiveBinding('a',function(x) { file.create('activated');stop('active') },.GlobalEnv); " +
      "b <- 22L; lockBinding('b',.GlobalEnv)"),
    workspaceRequest("Preview"), workspaceRequest("Apply", { workspaceReplace: true }),
    execute("stopifnot(!exists('c1', .GlobalEnv, inherits=FALSE), b==22L)"),
    workspaceRequest("Preview"), workspaceRequest("Apply"),
    execute("stopifnot(b==22L,c1==3,identical(before,.Random.seed))"),
    workspaceRequest("Save", { workspaceId: "g".repeat(26) }));
  for (const reply of [setup, preview, unchanged, preview2, keep, check]) assert.ok(reply.ok, reply.error);
  assert.equal(rejected.ok, false);
  assert.equal(save.ok, false);
  assert.equal(preview.workspace.count, 3);
  assert.equal(preview.workspace.protected, 2);
  assert.equal(keep.workspace.count, 1);
  assert.equal(existsSync(join(project, "activated")), false);
  const ticket = { workspaceId: "p".repeat(26) };
  const lazy = run(execute("delayedAssign('x',{ file.create('forced'); 42 })"),
    execute("save(x,eval.promises=FALSE,file=" + JSON.stringify(join(output,"workspace-"+ticket.workspaceId+".RData")) + ")"),
    execute("rm(x)"), workspaceRequest("Preview", ticket), workspaceRequest("Apply", ticket));
  for (const reply of lazy) assert.ok(reply.ok, reply.error);
  assert.equal(existsSync(join(project, "forced")), false);
});

// Reading a hidden column emits a marker, so tests can verify that a key
// was rebuilt without relying on elapsed time or exposing test-only RPCs.
function observedTable(expression) {
  return 'registerS3method("[[", "observed_table", function(x,i,...) { ' +
    'if(i>1L) cat("read ", i, "\\n", sep=""); NextMethod() }, envir=baseenv()); ' +
    'x <- ' + expression + '; class(x) <- c("observed_table","data.frame"); ';
}

test("Rscript reads the session in a directory with spaces instead of its ~+~ sibling", t => {
  const { project, output } = fixture(t);
  const script = join("OpenIDE R", "session.R");
  mkdirSync(join(project, "OpenIDE R"));
  mkdirSync(join(project, "OpenIDE~+~R"));
  writeFileSync(join(project, script), readFileSync(service));
  writeFileSync(join(project, "OpenIDE~+~R", "session.R"), '# OPENIDE-SESSION-BODY\nstop("wrong session")\n');
  const result = spawnSync("Rscript", ["--vanilla", script, output], {
    cwd: project, encoding: "utf8", timeout: 30000,
    env: { ...process.env, OPENIDE_REPLY_PREFIX: "" },
    input: JSON.stringify({ id: 1, ...execute('cat("ready")') }) + "\n",
  });
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(JSON.parse(result.stdout).output, "ready");
});

test("Rscript prefers its explicit directory to a stale Ark environment", t => {
  const { project, output } = fixture(t);
  const result = spawnSync("Rscript", ["--vanilla", service, output], {
    cwd: project, encoding: "utf8", timeout: 30000,
    env: { ...process.env, OPENIDE_ARK_SESSION_DIR: project, OPENIDE_REPLY_PREFIX: "" },
    input: JSON.stringify({ id: 1, streamConsole: true, mergeConsole: true,
      ...execute('stopifnot(!file.exists("../output/stream-1.txt")); cat(Sys.getenv("OPENIDE_ARK_SESSION_DIR", unset="cleared"))'),
    }) + "\n",
  });
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(JSON.parse(result.stdout).output, "cleared");
});

test("Ark publishes the active merged sink only during explicitly streamed execution", t => {
  const { project, output } = fixture(t);
  writeFileSync(join(output, "session.R"), readFileSync(service));
  const script = String.raw`
    local({
      dir <- Sys.getenv("OPENIDE_ARK_SESSION_DIR")
      base::source(file.path(dir, "session.R"), local = base::new.env(parent = base::baseenv()))
      execute <- function(id, code, merge = TRUE, stream = TRUE) {
        req <- list(id = id, op = "execute", code = paste(deparse(substitute(code)), collapse = "\n"))
        if (merge) req$mergeConsole <- TRUE
        if (stream) req$streamConsole <- TRUE
        jsonlite::write_json(req, file.path(dir, "request.json"), auto_unbox = TRUE)
        base::getOption("openide.ark.dispatch")()
        path <- file.path(dir, "response.json")
        stopifnot(validUTF8(rawToChar(readBin(path, "raw", n = file.size(path)))))
        jsonlite::read_json(path)
      }
      clean <- function() !length(list.files(dir, "^(stream-|console-|messages-)"))
      first <- execute(1, {
        cat("progress\n")
        message("进度")
        cat("partial")
        # Read via separate connections before execution can finish.
        name <- readChar("../output/stream-1.txt", 128L, useBytes = TRUE)
        stopifnot(grepl("^console-[0-9a-f]+$", name))
        bytes <- readBin(file.path("../output", name), "raw", 1024L)
        stopifnot(identical(gsub("\r\n", "\n", rawToChar(bytes)), "progress\n进度\npartial"))
        options(warn = 0)
        warning("deferred")
      })
      stopifnot(first$ok, first$log == "", startsWith(first$output, "progress"),
                grepl("deferred", first$output), clean())
      normal <- execute(2, stopifnot(!file.exists("../output/stream-2.txt")), stream = FALSE)
      separate <- execute(3, {
        stopifnot(!file.exists("../output/stream-3.txt"))
        message("separate diagnostics")
      }, merge = FALSE)
      stopifnot(normal$ok, separate$ok, grepl("separate diagnostics", separate$log), clean())
      interrupted <- execute(4, signalCondition(structure(list(), class = c("interrupt", "condition"))))
      stopifnot(isTRUE(interrupted$interrupted), clean())
      failed <- execute(5, stop("expected failure"))
      stopifnot(!failed$ok, failed$error == "expected failure", clean())
      marker <- file.path(dir, "stream-6.txt")
      sentinel <- file.path(dir, "sentinel")
      writeLines("unchanged", sentinel)
      if (.Platform$OS.type == "unix") stopifnot(file.symlink(sentinel, marker)) else file.copy(sentinel, marker)
      collision <- execute(6, cat("completed"))
      stopifnot(collision$ok, collision$output == "completed", collision$log == "",
                readLines(marker) == "unchanged", readLines(sentinel) == "unchanged")
      stopifnot(unlink(marker) == 0L)
      # Write exact bytes into the active sink, independent of libc's handling
      # of malformed text in cat(). The protocol must stay usable afterwards.
      malformed <- execute(7, {
        file <- readLines("../output/stream-7.txt", warn = FALSE)
        writeBin(c(charToRaw("前"), as.raw(c(0xf4, 0x90, 0x80, 0x80, 0xf8, 0x88, 0x80, 0x80, 0x80)),
                   charToRaw("🙂后")), file.path("../output", file))
      })
      stopifnot(malformed$ok, startsWith(malformed$output, "前"), endsWith(malformed$output, "🙂后"))
      boundary <- execute(8, {
        file <- readLines("../output/stream-8.txt", warn = FALSE)
        writeBin(c(charToRaw(strrep("a", 262140)), charToRaw("🙂"), as.raw(0x80)),
                 file.path("../output", file))
      })
      stopifnot(boundary$ok, endsWith(boundary$output, "🙂\n…"), clean())
    }, envir = new.env(parent = baseenv()))
  `;
  writeFileSync(join(project, "kernel.R"), script);
  const result = spawnSync("Rscript", ["--vanilla", "kernel.R"], {
    cwd: project, encoding: "utf8", timeout: 30000,
    env: { ...process.env, OPENIDE_ARK_SESSION_DIR: output },
  });
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stdout, "");
});

test("Ark askpass requests masked input without printing or retaining the result", t => {
  const { project, output } = fixture(t);
  writeFileSync(join(output, "session.R"), readFileSync(service));
  const script = String.raw`
    local({
      dir <- Sys.getenv("OPENIDE_ARK_SESSION_DIR")
      user <- function(prompt) "custom"
      handler <- switch(Sys.getenv("TEST_HANDLER"),
        ui = function(prompt) { .ps.ui.askForPassword(prompt) },
        call = function(prompt) { .ps.Call("ps_ui_ask_for_password", prompt) },
        user = user)
      options(askpass = handler)
      base::source(file.path(dir, "session.R"), local = base::new.env(parent = base::baseenv()))
      if (identical(handler, user)) {
        stopifnot(identical(getOption("askpass"), user))
      } else {
        # The stand-in exists only inside this Rscript child. Make the
        # expression visible again, as a caller wrapping askpass() can do.
        marker <- paste0("test-", basename(tempfile()))
        unlockBinding("readline", baseenv())
        assign("readline", function(prompt) {
          stopifnot(startsWith(prompt, "[openide:password:isolated]"))
          if (endsWith(prompt, "]empty")) return("~~")
          if (endsWith(prompt, "]cancel")) return("")
          stopifnot(endsWith(prompt, "]密码 please"))
          paste0("~  ", marker, " 中 ~")
        }, envir = baseenv())
        lockBinding("readline", baseenv())
        stopifnot(!nzchar(Sys.getenv("OPENIDE_ARK_PASSWORD_TOKEN")))
        submit <- function(id, code = "", op = "execute", name = "") {
          req <- list(id = id, op = op, name = name, code = code, mergeConsole = TRUE,
                      streamConsole = TRUE, interactiveInput = TRUE)
          jsonlite::write_json(req, file.path(dir, "request.json"), auto_unbox = TRUE)
          base::getOption("openide.ark.dispatch")()
          raw <- readLines(file.path(dir, "response.json"), warn = FALSE)
          stopifnot(!grepl(marker, raw, fixed = TRUE))
          jsonlite::parse_json(raw, simplifyVector = FALSE)
        }
        # Every request uses only the public dispatch protocol. Saving must
        # stop before it creates an artifact, and loading cannot replace a
        # protected binding even if it is unlocked in R.
        ticket <- strrep("t", 26L)
        target <- file.path(dir, paste0("workspace-", ticket, ".RData"))
        image <- function(id, op, ...) dispatch(id, op, workspaceId = ticket, ...)
        dispatch <- function(id, op, ...) {
          request <- list(id = id, op = op, ...)
          jsonlite::write_json(request, file.path(dir, "request.json"), auto_unbox = TRUE)
          base::getOption("openide.ark.dispatch")()
          raw <- readLines(file.path(dir, "response.json"), warn = FALSE)
          stopifnot(!grepl(marker, raw, fixed = TRUE))
          jsonlite::parse_json(raw, simplifyVector = FALSE)
        }
        # A helper might hide a secret in an existing object. The name
        # list used for redacting the catalog is deliberately insufficient
        # for a full workspace export, even after the helper is removed.
        clean <- submit(31, 'creds <- list(password=""); other <- new.env(); old <- rep("",5); getOption("askpass")("empty")')
        canceled <- submit(32, 'getOption("askpass")("cancel")')
        stopifnot(clean$ok, is.null(clean$workspaceBlocked), !canceled$ok, is.null(canceled$workspaceBlocked))
        setup <- paste('renew <- function() {',
                       '  answer <- getOption("askpass")("密码 please")',
                       '  creds$password <<- answer',
                       '  other$password <- answer',
                       '  old[5] <<- answer',
                       '  stop("interrupted helper")',
                       '}', sep = "\n")
        stopifnot(submit(33, setup)$ok)
        trapped <- submit(34, 'renew()')
        stopifnot(!trapped$ok, trapped$error == "interrupted helper", isTRUE(trapped$workspaceBlocked),
                  identical(.GlobalEnv$creds$password, paste0("  ", marker, " 中 ")),
                  identical(.GlobalEnv$old[5L], .GlobalEnv$creds$password),
                  identical(.GlobalEnv$other$password, .GlobalEnv$creds$password))
        # Browsing an existing environment after askpass must reveal
        # neither a field name nor a value, even via a direct request.
        fields <- dispatch(39, "children", name = "other")
        search <- dispatch(40, "objectFind", name = "other", query = "password")
        stopifnot(fields$ok, length(fields$children) == 0L, search$ok,
                  search$objectFind$childCount == 0L, search$objectFind$matched == 0L,
                  length(search$objectFind$matches) == 0L)
        refused <- image(35, "workspaceSave")
        stopifnot(!refused$ok, identical(refused$errorCode, "workspacePrivate"))
        cleared <- submit(36, 'rm(creds, other, old, renew); harmless <- 1L')
        stopifnot(cleared$ok, isTRUE(cleared$workspaceBlocked),
                  identical(image(37, "workspaceSave")$errorCode, "workspacePrivate"),
                  submit(38, 'rm(harmless)')$ok, !file.exists(target))
        code <- paste('invisible(42L)', 'paste0(getOption("askpass")("密码\\nplease"))',
                      'stopifnot(identical(.Last.value, 42L))', '43L', sep = "; ")
        result <- submit(1, code)
        stopifnot(result$ok, result$log == "", identical(trimws(result$output), "[1] 43"))
        stored <- submit(2, 'token <- "old"; token <- getOption("askpass")("密码 please")')
        stopifnot(stored$ok, identical(get("token", envir = .GlobalEnv), paste0("  ", marker, " 中 ")))
        blocked <- image(21L, "workspaceSave")
        stopifnot(!blocked$ok, identical(blocked$errorCode, "workspacePrivate"), !file.exists(target))
        token <- "not private"
        save(token, file = target)
        preview <- image(22L, "workspacePreview")
        stopifnot(preview$ok, preview$workspace$protected == 1L,
                  !image(23L, "workspaceApply", workspaceReplace = TRUE)$ok,
                  identical(get("token", envir = .GlobalEnv), paste0("  ", marker, " 中 ")))
        unlink(target)
        failed <- submit(3, '{ assign("other", getOption("askpass")("密码 please")); stop("abort") }')
        stopifnot(!failed$ok, failed$error == "abort")
        objects <- submit(4, op = "objects")$objects
        stopifnot(length(objects) == 2L, all(vapply(objects, function(x) x$binding == "private", logical(1L))),
                  !submit(5, op = "inspect", name = "token")$ok,
                  submit(6, 'stopifnot(identical(getOption("askpass")("empty"), ""))')$ok,
                  !submit(7, 'getOption("askpass")("cancel")')$ok)
        setup <- paste('existing <- "old"; otherKey <- 7L; key <- "otherKey"; ordinary <- "public"',
                       'reads <- 0L; makeActiveBinding("live", function() { reads <<- reads + 1L }, .GlobalEnv)',
                       'delayedAssign("later", { reads <- reads + 1L; "lazy" })',
                       'refresh <- function() existing <<- getOption("askpass")("密码 please")',
                       sep = "; ")
        stopifnot(submit(8, setup)$ok, submit(9, "refresh()")$ok,
                  submit(10, 'assign(key, getOption("askpass")("密码 please"))')$ok)
        renewal <- paste('creds <- c(user="A", password="")',
                         'renew <- function() creds["password"] <<- getOption("askpass")("密码 please")',
                         'renew()', sep = "; ")
        stopifnot(submit(11, renewal)$ok)
        listed <- submit(12, op = "objects")$objects
        names(listed) <- vapply(listed, function(x) x$name, character(1L))
        stopifnot(identical(listed$existing$binding, "private"), identical(listed$otherKey$binding, "private"),
                  identical(listed$creds$binding, "private"), identical(listed$ordinary$summary, '"public"'),
                  identical(listed$key$summary, '"otherKey"'), identical(listed$live$binding, "active"),
                  identical(listed$later$binding, "lazy"), identical(listed$reads$summary, "0"),
                  is.null(environment(getOption("askpass"))$password_before))
      }
    }, envir = new.env(parent = baseenv()))
  `;
  writeFileSync(join(project, "kernel.R"), script);
  for (const handler of ["ui", "call", "user"]) {
    const result = spawnSync("Rscript", ["--vanilla", "kernel.R"], {
      cwd: project, encoding: "utf8", timeout: 30000,
      env: { ...process.env, OPENIDE_ARK_SESSION_DIR: output, OPENIDE_ARK_PASSWORD_TOKEN: "isolated", TEST_HANDLER: handler },
    });
    assert.ifError(result.error);
    assert.equal(result.status, 0, result.stderr);
    assert.equal(result.stdout, "");
  }
});

test("Ark sends only Shiny loopback origins to the system browser and respects user settings", t => {
  const { project, output } = fixture(t);
  writeFileSync(join(output, "session.R"), readFileSync(service));
  const script = String.raw`
    # Isolate the browser boundary in this disposable R process. No operating
    # system opener or web server runs, even if a negative case regresses.
    utils::assignInNamespace("browseURL", function(url, browser) list(url, browser), ns = "utils")
    .ps.Call <- function(command, url) paste("delegated", url)
    user <- function(url) paste("user", url)
    explicit <- Sys.getenv("EXPLICIT") == "yes"
    if (explicit) {
      options(browser = user, shiny.launch.browser = FALSE)
    } else {
      options(browser = function(url) { .ps.Call("ps_browse_url", as.character(url)) },
              shiny.launch.browser = function(url) { .ps.ui.showUrl(url) })
    }
    base::source(file.path(Sys.getenv("OPENIDE_ARK_SESSION_DIR"), "session.R"),
                 local = base::new.env(parent = base::baseenv()))
    if (explicit) {
      stopifnot(identical(getOption("browser"), user), identical(getOption("shiny.launch.browser"), FALSE))
    } else {
      stopifnot(identical(getOption("shiny.launch.browser"), TRUE))
      open <- getOption("browser")
      expected <- if (.Platform$OS.type == "windows") NULL else if (Sys.info()[["sysname"]] == "Darwin") {
        "/usr/bin/open"
      } else "xdg-open"
      for (url in c("http://127.0.0.1:8000", "http://localhost:1/", "http://[::1]:65535")) {
        stopifnot(identical(open(url), list(url, expected)))
      }
      for (url in c("http://127.0.0.1:0", "http://localhost:65536", "http://localhost.example:80",
                    "http://127.0.0.1:80@other", "http://localhost:1/path", "http://localhost:1?x=y",
                    "http://127.0.0.1:8080\n", "file:///tmp/app")) {
        stopifnot(identical(open(url), paste("delegated", url)))
      }
    }
  `;
  writeFileSync(join(project, "kernel.R"), script);
  for (const setting of ["yes", "no"]) {
    const result = spawnSync("Rscript", ["--vanilla", "kernel.R"], {
      cwd: project, encoding: "utf8", timeout: 30000,
      env: { ...process.env, OPENIDE_ARK_SESSION_DIR: output, EXPLICIT: setting },
    });
    assert.ifError(result.error);
    assert.equal(result.status, 0, result.stderr);
  }
});

// Exercise exactly what the Ark adapter sources and invokes, without requiring
// an installed kernel or a separate Jupyter client for this transport test.
test("Ark dispatch preserves the workspace, previews and host streams across file requests", t => {
  const { project, output } = fixture(t);
  writeFileSync(join(output, "session.R"), readFileSync(service));
  const requests = [
    { op: "start" },
    { ...execute('x <- data.frame(n=1:6); cat("甲"); message("乙"); cat("丙"); View(identity(x),"例")'),
      interruptible: true, mergeConsole: true },
    { op: "schema", name: "例", previewID: "2", stableOnly: true },
    { op: "table", name: "例", previewID: "2", stableOnly: true, offset: 2, limit: 2 },
    execute('stop("expected error")'),
    execute('signalCondition(structure(list(), class=c("interrupt","condition")))'),
    execute('setwd(tempdir()); cat(sum(x$n)); message("diagnostic")'),
    { op: "stop" },
  ];
  for (const [i, req] of requests.entries()) {
    writeFileSync(join(output, `frame-${i + 1}`), JSON.stringify({ id: i + 1, ...req }));
  }
  const script = `local({
    dir <- Sys.getenv("OPENIDE_ARK_SESSION_DIR")
    base::source(file.path(dir, "session.R"), local = base::new.env(parent = base::baseenv()))
    stopifnot(is.na(Sys.getenv("OPENIDE_ARK_SESSION_DIR", unset = NA_character_)))
    input <- file.path(dir, "request.json")
    output <- file.path(dir, "response.json")
    host <- file(file.path(dir, "host.txt"), open = "wt")
    sink(host)
    sink(host, type = "message")
    sentinel <- file.path(dir, "sentinel")
    writeLines("untouched", sentinel)
    if (.Platform$OS.type == "unix") stopifnot(file.symlink(sentinel, output))
    for (i in seq_len(${requests.length})) {
      stopifnot(file.copy(file.path(dir, paste0("frame-", i)), input, overwrite = TRUE))
      stopifnot(!withVisible(base::getOption("openide.ark.dispatch")())$visible)
      stopifnot(file.copy(output, file.path(dir, paste0("reply-", i))))
    }
    if (.Platform$OS.type == "unix") {
      unlink(input)
      stopifnot(file.symlink(file.path(dir, "frame-1"), input))
      failure <- tryCatch(base::getOption("openide.ark.dispatch")(), error = identity)
      stopifnot(inherits(failure, "error"), !file.exists(output))
    }
    writeLines("output")
    message("message")
    sink(type = "message")
    sink()
    close(host)
  }, envir = new.env(parent = baseenv()))`;
  writeFileSync(join(project, "kernel.R"), script);
  const result = spawnSync("Rscript", ["--vanilla", "kernel.R"], {
    cwd: project, encoding: "utf8", timeout: 30000,
    env: { ...process.env, OPENIDE_ARK_SESSION_DIR: output, OPENIDE_REPLY_PREFIX: "unexpected:" },
  });
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stdout, "");
  assert.equal(readFileSync(join(output, "host.txt"), "utf8").replaceAll("\r\n", "\n"), "output\nmessage\n");
  assert.equal(readFileSync(join(output, "sentinel"), "utf8").trim(), "untouched");
  assert.ok(!readdirSync(output).some(name => name.startsWith("response-")));
  const replies = requests.map((_, i) => JSON.parse(readFileSync(join(output, `reply-${i + 1}`), "utf8")));
  const [start, view, schema, page, error, interrupt, recovered, stop] = replies;
  for (const [i, reply] of replies.entries()) assert.equal(reply.id, i + 1);
  for (const reply of [start, view, schema, page, recovered, stop]) assert.ok(reply.ok, reply.error);
  assert.ok(start.consoleIndex.packages.length > 0);
  assert.equal(view.output.replaceAll("\r\n", "\n"), "甲乙\n丙");
  assert.equal(view.log, "");
  assert.equal(view.table.previewID, "2");
  assert.deepEqual(schema.schema, [{ name: "n", type: "integer" }]);
  assert.deepEqual(page.table.rows, [["3"], ["4"]]);
  assert.equal(error.error, "expected error");
  assert.equal(interrupt.interrupted, true);
  assert.equal(recovered.output, "21");
  assert.equal(recovered.log.trim(), "diagnostic");
});

test("only explicit start welcomes the user with this R interpreter and project", t => {
  const { run, project, diagnostics } = fixture(t, "welcome-test:");
  writeFileSync(join(project, "analysis.Rproj"), "Version: 1.0\n");
  const [metadata, objects, start, masked, repeated, next] = run(
    execute('cat(jsonlite::toJSON(unclass(R.version), auto_unbox = TRUE))'),
    { op: "objects" },
    { op: "start" },
    execute('R.version <- list(platform = "masked"); R.version.string <- "masked"; ' +
      'cat <- gettext <- welcome <- function(...) stop("masked")'),
    { op: "start" },
    execute('base::cat("next command")'),
  );
  for (const reply of [metadata, objects, start, masked, repeated, next]) assert.ok(reply.ok, reply.error);
  const version = JSON.parse(metadata.output);
  const banner = start.output.replaceAll("\r\n", "\n");
  const nickname = version.nickname ? ` -- "${version.nickname}"` : "";
  assert.ok(banner.startsWith(`${version["version.string"]}${nickname}\n` +
    `Copyright (C) ${version.year} The R Foundation for Statistical Computing\n` +
    `Platform: ${version.platform}\n\n`), banner);
  for (const command of ["license()", "contributors()", "citation()", "demo()", "help()", "help.start()", "q()"]) {
    assert.ok(banner.includes(command), command);
  }
  assert.match(banner, /\nProject: .*analysis\.Rproj\nLibrary: [^\n]+\n$/);
  assert.deepEqual(start.objects, []);
  assert.equal(start.log, "");
  assert.equal(objects.output, "");
  assert.equal(masked.output, "");
  assert.equal(repeated.output, start.output);
  assert.deepEqual(repeated.objects, masked.objects);
  assert.equal(next.output, "next command");
  assert.deepEqual(diagnostics, []);
});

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

test("mergeConsole keeps stdout, messages and warnings in order without changing other callers", t => {
  const { run, diagnostics, output } = fixture(t, "merged-reply:");
  const gui = code => ({ ...execute(code), mergeConsole: true });
  const [first, split, fail, interrupted, again, bad, clear] = run(
    gui('x <- 40; cat("a"); message("乙"); cat("c\\n"); warning("notice", call.=FALSE); x + 2'),
    execute('cat("a"); message("separate"); warning("log only", call.=FALSE); cat("b")'),
    gui('message("before"); cat("failure"); stop("boom")'),
    gui('cat("partial"); message("message"); signalCondition(structure(list(), class=c("interrupt","condition")))'),
    gui('message("after"); x + 1'),
    { ...execute("injected <- TRUE"), mergeConsole: "yes" },
    { op: "clearObjects", expectedObjects: ["x"], mergeConsole: true },
  );
  for (const reply of [first, split, again, clear]) assert.ok(reply.ok, reply.error);
  assert.match(first.output, /^a乙\r?\nc\r?\n.*notice\r?\n\[1\] 42\r?\n$/);
  assert.equal(first.log, "");
  assert.equal(split.output, "ab");
  assert.match(split.log, /separate[\s\S]*log only/);
  assert.equal(fail.ok, false);
  assert.equal(fail.error, "boom");
  assert.match(fail.output, /^before\r?\nfailure$/);
  assert.equal(fail.log, "");
  assert.equal(interrupted.ok, false);
  assert.equal(interrupted.interrupted, true);
  assert.match(interrupted.output, /^partialmessage\r?\n$/);
  assert.match(again.output, /^after\r?\n\[1\] 41\r?\n$/);
  assert.equal(bad.ok, false);
  assert.deepEqual(clear.objects, []);
  assert.deepEqual(diagnostics, []);
  assert.ok(!readdirSync(output).some(name => /^(console|messages)-/.test(name)));
});

test("mergeConsole respects suppressed, deferred and escalated R warning settings", t => {
  const { run } = fixture(t);
  const gui = code => ({ ...execute(code), mergeConsole: true });
  const [deferred, after, handled, hidden, escalated, next] = run(
    gui('options(warn=0); warning("deferred", call.=FALSE); suppressWarnings(warning("muted")); cat("tail\\n")'),
    gui('cat(getOption("warn")); message("next")'),
    gui('withCallingHandlers(warning("custom"), warning=function(w) invokeRestart("muffleWarning")); cat("ok")'),
    gui('options(warn=-1); warning("hidden"); cat("quiet")'),
    gui('options(warn=2); message("before"); warning("escalated")'),
    gui('cat(getOption("warn")); options(warn=1); message("restored")'),
  );
  for (const reply of [deferred, after, handled, hidden, next]) assert.ok(reply.ok, reply.error);
  assert.match(deferred.output, /^tail\r?\n[\s\S]*deferred/);
  assert.equal(deferred.output.split("deferred").length, 2);
  assert.doesNotMatch(deferred.output, /muted/);
  assert.match(after.output, /^0next\r?\n$/);
  assert.equal(handled.output, "ok");
  assert.equal(hidden.output, "quiet");
  assert.equal(escalated.ok, false);
  assert.match(escalated.error, /escalated/);
  assert.match(escalated.output, /^before\r?\n$/);
  assert.match(next.output, /^2restored\r?\n$/);
});

test("mergeConsole respects user sinks and recovers after a stream bypasses capture", t => {
  const { run, project, diagnostics } = fixture(t, "sink-reply:");
  const gui = code => ({ ...execute(code), mergeConsole: true });
  const [redirected, messages, escaped, next, large, final] = run(
    gui('sink("saved.txt"); cat("redirected"); message("visible"); sink(); cat("back")'),
    gui('options(warn=0); dest <- file("messages.txt", "wt"); sink(dest, type="message"); message("moved"); warning("delayed"); cat("shown")'),
    gui('close(dest); sink(); cat("unframed"); message("still captured")'),
    gui('cat("restored"); message("!"); 42'),
    gui('cat(strrep("a", 262140)); message("abcdefgh")'),
    execute('cat("out"); message("log")'),
  );
  for (const reply of [redirected, messages, escaped, next, large, final]) assert.ok(reply.ok, reply.error);
  assert.equal(readFileSync(join(project, "saved.txt"), "utf8"), "redirected");
  assert.match(readFileSync(join(project, "messages.txt"), "utf8"), /moved[\s\S]*delayed/);
  assert.equal(messages.output, "shown");
  assert.match(redirected.output, /^visible\r?\nback$/);
  assert.deepEqual(diagnostics, ["unframed"]);
  assert.match(escaped.output, /^still captured\r?\n$/);
  assert.match(next.output, /^restored!\r?\n\[1\] 42\r?\n$/);
  assert.equal(large.output, "a".repeat(262140) + "abcd\n…");
  assert.equal(large.log, "");
  assert.equal(final.output, "out");
  assert.match(final.log, /^log\r?\n$/);
});

test("console truncation keeps complete UTF-8 characters and later replies", t => {
  const { run } = fixture(t);
  const gui = code => ({ ...execute(code), mergeConsole: true });
  const [exact, chinese, emoji, split, next] = run(
    gui('cat(strrep("a", 262140), "🙂", sep="")'),
    gui('cat(strrep("a", 262142), "汉字", sep="")'),
    gui('cat(strrep("a", 262141), "🙂", sep="")'),
    execute('cat(strrep("a", 262143), "é", sep=""); message(strrep("b", 262140), "中🙂")'),
    gui('cat("下一条")'),
  );
  for (const reply of [exact, chinese, emoji, split, next]) assert.ok(reply.ok, reply.error);
  // Check the suffix first so a broken boundary never dumps 256 KiB into CI.
  for (const [text, size, suffix, fill = "a"] of [
    [exact.output, 262140, "🙂"],
    [chinese.output, 262142, "\n…"],
    [emoji.output, 262141, "\n…"],
    [split.output, 262143, "\n…"],
    [split.log, 262140, "中\n…", "b"],
  ]) {
    assert.equal(text.slice(size), suffix);
    assert.ok(text.startsWith(fill.repeat(size)));
  }
  assert.equal(next.output, "下一条");
});

test("mergeConsole includes project initialization warnings before the R welcome", t => {
  const { run, project } = fixture(t, "", { baseLibraries: true });
  writeFileSync(join(project, "renv.lock"), "{}");
  const [start, next] = run({ op: "start", mergeConsole: true }, { ...execute("1 + 1"), mergeConsole: true });
  assert.ok(start.ok, start.error);
  assert.match(start.output, /This project uses renv[\s\S]*R version[\s\S]*Project: [\s\S]*Library: /);
  assert.equal(start.log, "");
  assert.match(next.output, /^\[1\] 2\r?\n$/);
});

test("unterminated stdout after sink removal cannot swallow the current or next response", t => {
  const { run, diagnostics } = fixture(t);
  const [first, next] = run(execute('sink(); cat("progress")'), execute("21 * 2"));
  assert.deepEqual(diagnostics, ["progress"]);
  assert.equal(first.ok, true);
  assert.match(next.output, /42/);
});

test("the frame limit includes the reply prefix and terminator even for escaped table text", t => {
  const { run } = fixture(t, "p".repeat(2048));
  const table = { op: "table", name: "x", sortColumn: 2 };
  const [, rejected, rebuilt, next] = run(
    execute(observedTable('data.frame(id=1, k=1, v=strrep("\\n", 8 * 1024^2 - 800))')),
    table,
    { ...table, columnLimit: 1 },
    execute("42"),
  );
  assert.equal(rejected.ok, false);
  assert.match(rejected.error, /16 MiB/);
  assert.equal(rebuilt.output, "read 2\n");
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
  assert.equal(filtered.table.queryVersion, 1);
  assert.equal(filtered.table.sourceTotal, 3);
  assert.equal(page.table.sourceTotal, 2);
  assert.equal(empty.table.sourceTotal, 0);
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

test("table and View resolve metadata by position before slicing duplicate and typed columns", t => {
  const { run } = fixture(t);
  const [first, second, preview, empty, matrix] = run(
    execute(`
      dat <- data.frame(id=2:1, group=factor(c("A","B")), day=as.Date("2026-01-01")+0:1,
                        seen=as.POSIXct("2026-01-01 00:00:00", tz="UTC")+0:1,
                        rank=ordered(c("low","high")), code=c("A","B"))
      names(dat)[1:2] <- c("dup", "dup")
      attr(dat[[1]], "label") <- c(en="  Study\\r\\nID  ")
      attr(dat[[1]], "format.sas") <- " BEST8. "
      attr(dat[[1]], "format.spss") <- "F8.0"
      attr(dat[[2]], "label") <- "组别"
      attr(dat[[3]], "format.sas") <- "YYMMDD10."
      attr(dat[[4]], "format.sas") <- "DATETIME20."
      attr(dat[[5]], "format.spss") <- "F1.0"
      attr(dat[[6]], "format.stata") <- "%9s"
      View(dat)`),
    { op: "table", name: "dat", columnOffset: 1, columnLimit: 2, sortColumn: 1, limit: 1 },
    execute('View(identity(dat), "saved")'),
    { op: "table", name: "saved", previewID: "3", offset: 2 },
    execute('m <- matrix(1:4, 2, dimnames=list(NULL, c("dup","dup"))); attr(m,"label") <- "dataset"; View(m)'),
  );
  const expected = [
    { name: "dup", type: "integer", label: "Study ID", format: "BEST8.", ambiguous: true },
    { name: "dup", type: "factor", storage: "integer", label: "组别", ambiguous: true },
    { name: "day", type: "Date", storage: "double", format: "YYMMDD10." },
    { name: "seen", type: "POSIXct", storage: "double", timeZone: "UTC", format: "DATETIME20." },
    { name: "rank", type: "ordered", storage: "integer", format: "F1.0" },
    { name: "code", type: "character", format: "%9s" },
  ];
  for (const reply of [first, preview, empty]) {
    assert.equal(reply.ok, true, reply.error);
    assert.deepEqual(reply.table.columns, expected);
  }
  assert.deepEqual(empty.table.rows, []);
  assert.deepEqual(second.table.columns, expected.slice(1, 3));
  assert.deepEqual(second.table.rows, [["B", "2026-01-02"]]);
  assert.deepEqual(matrix.table.columns, Array(2).fill({ name: "dup", type: "integer", ambiguous: true }));
});

test("named View results warn about later statements without resolving the binding again", t => {
  const { run } = fixture(t);
  const [normal, changed, removed, block, snapshot] = run(
    execute("d <- data.frame(id=1:2); View(d)"),
    execute("View(d); d$id <- 2:3"),
    execute("View(d); rm(d); stop('removed')"),
    execute("{ d <- data.frame(id=4:5); View(d); d$id <- 5:6 }"),
    execute("View(head(d)); rm(d)"),
  );
  assert.equal(normal.table.stale, undefined);
  assert.equal(changed.table.stale, true);
  assert.deepEqual(changed.table.rows, [["1"], ["2"]]);
  assert.equal(removed.ok, false);
  assert.equal(removed.table.stale, true);
  assert.equal(block.table.stale, true);
  assert.equal(snapshot.table.stale, undefined);
  assert.ok(snapshot.table.previewID);
});

test("a later View must publish the named page before it can be current", t => {
  const { run } = fixture(t);
  const [changed, renamed, removed, replaced, snapshot, nested, shadowed] = run(
    execute("d <- data.frame(id=1:2); View(d); d$id <- 2:3; View(1L)"),
    execute("View(d); names(d) <- 'key'; View(1:2)"),
    execute("View(d); rm(d); View(FALSE)"),
    execute("d <- data.frame(id=4:5); View(d); d$id <- 5:6; View(d)"),
    execute("View(head(d)); rm(d); View(1L)"),
    execute("d <- data.frame(id=7:8); View({ View(d); d$id <- 8:9; 1L })"),
    execute("View(d); rm(d); View <- function(...) invisible(NULL); View(0)"),
  );
  for (const result of [changed, renamed, removed, nested, shadowed]) {
    assert.equal(result.ok, true);
    assert.equal(result.table.name, "d");
    assert.equal(result.table.stale, true);
  }
  assert.deepEqual(changed.table.rows, [["1"], ["2"]]);
  assert.equal(renamed.table.columns[0].name, "id");
  assert.equal(removed.table.columns[0].name, "key");
  assert.equal(replaced.table.stale, undefined);
  assert.deepEqual(replaced.table.rows, [["5"], ["6"]]);
  assert.equal(snapshot.table.stale, undefined);
  assert.ok(snapshot.table.previewID);
  assert.deepEqual(snapshot.table.rows, replaced.table.rows);
  assert.deepEqual(nested.table.rows, [["7"], ["8"]]);
});

test("a wrapper around the View hook cannot confirm an earlier page or trigger an extra getter read", t => {
  const { run } = fixture(t);
  const [masked, replaced, active, count] = run(
    execute(`d <- data.frame(id=1:2)
      original <- View
      View <- function(x) {
        evalq(original(d), .GlobalEnv)
        d$id <<- 3:4
        rm(View, envir=.GlobalEnv)
      }
      View(d)`),
    execute(`h <- as.environment("tools:openide")
      h$View <- function(x) {
        evalq(original(d), .GlobalEnv)
        d$id <<- 5:6
      }
      View(d)`),
    execute(`rm("View", envir=h)
      hits <- 0L
      makeActiveBinding("View", function() { hits <<- hits + 1L; original }, h)
      View(d)`),
    execute("cat(hits)"),
  );
  for (const result of [masked, replaced, active]) {
    assert.equal(result.ok, true);
    assert.equal(result.table.name, "d");
    assert.equal(result.table.stale, true);
  }
  assert.deepEqual(masked.table.rows, [["1"], ["2"]]);
  assert.deepEqual(replaced.table.rows, [["3"], ["4"]]);
  assert.deepEqual(active.table.rows, [["5"], ["6"]]);
  assert.equal(count.output.trim(), "1");
});

test("View pins a self-replacing delayed assignment before forcing it", t => {
  for (const baseLibraries of [false, true]) {
    const { run } = fixture(t, "", { baseLibraries });
    const [view, current, pinned, named] = run(
      execute(`hits <- 0L
        delayedAssign("d", {
          hits <<- hits + 1L
          rm(d, envir=.GlobalEnv)
          assign("d", data.frame(id=31:32), envir=.GlobalEnv)
          data.frame(id=1:2)
        })
        View(d)`),
      execute("cat(hits, d$id)"),
      { op: "table", name: "d", previewID: "1", offset: 1 },
      execute("View(d)"),
    );
    for (const result of [view, current, pinned, named]) assert.equal(result.ok, true, result.error);
    assert.equal(view.table.previewID, "1");
    assert.equal(view.table.refreshable, undefined);
    assert.equal(view.table.stale, undefined);
    assert.deepEqual(view.table.rows, [["1"], ["2"]]);
    assert.equal(current.output.trim(), "1 31 32");
    assert.deepEqual(pinned.table.rows, [["2"]]);
    assert.equal(named.table.previewID, undefined);
    assert.equal(named.table.stale, undefined);
    assert.deepEqual(named.table.rows, [["31"], ["32"]]);
  }
});

test("View detects a registered display method changing its named source", t => {
  const { run } = fixture(t);
  const [stable, changed, current, active, count] = run(
    execute(`d <- structure(data.frame(id=7:8), class=c("viewProbe", "data.frame"))
      View(d)`),
    execute(`registerS3method("[[", "viewProbe", function(x, i, ...) {
        assign("d", data.frame(id=11:12), envir=.GlobalEnv)
        NextMethod()
      }, envir=asNamespace("base"))
      View(d)`),
    execute("cat(d$id)"),
    execute(`hits <- 0L
      d <- structure(data.frame(id=21:22), class=c("viewProbe", "data.frame"))
      registerS3method("[[", "viewProbe", function(x, i, ...) {
        rm(d, envir=.GlobalEnv)
        makeActiveBinding("d", function() { hits <<- hits + 1L; data.frame(id=31:32) }, .GlobalEnv)
        NextMethod()
      }, envir=asNamespace("base"))
      View(d)`),
    execute("cat(hits)"),
  );
  for (const result of [stable, changed, current, active, count]) assert.equal(result.ok, true, result.error);
  assert.equal(stable.table.stale, undefined);
  assert.equal(changed.table.stale, true);
  assert.deepEqual(changed.table.rows, [["7"], ["8"]]);
  assert.equal(current.output.trim(), "11 12");
  assert.equal(active.table.stale, true);
  assert.deepEqual(active.table.rows, [["21"], ["22"]]);
  assert.equal(count.output.trim(), "0");
});

test("guarded refresh detects a numeric to character change behind the same R class", t => {
  const { run } = fixture(t);
  const req = { op: "table", name: "x", refresh: true, filters: [{ column: 1, op: "ge", value: "10" }],
    columnGuards: [{ column: 1, name: "score", type: "ts", storage: "double" }] };
  const [view, initial, , changed] = run(
    execute("x <- data.frame(score=1:3); x$score <- ts(c(2,10,20)); View(x)"), req,
    execute('x$score <- ts(c("2","10","20"))'), req,
  );
  assert.equal(view.table.columns[0].storage, "double");
  assert.deepEqual(initial.table.rows, [["10"], ["20"]]);
  assert.deepEqual(changed.table.rejectedColumns, [1]);
  assert.equal(changed.table.columns[0].storage, "character");
});

test("refreshTable reads stable named pages and preserves the independent View preview", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      demo <- data.frame(id=3:1, group=factor(c("A","A","B")), score=c(6,8,4))
      View(demo)
    `));
    assert.equal(setup.ok, true, setup.error);
    assert.equal(setup.table.refreshable, true);
    const preview = await send(execute("View(head(demo,1))"));
    assert.ok(preview.table.previewID);
    assert.equal(preview.table.refreshable, undefined);
    const req = { op: "refreshTable", stableOnly: true, name: "demo",
      sortColumn: 1, filters: [{column: 3, op: "ge", value: "6"}],
      columnGuards: [{column: 1, name: "id", type: "integer"}, {column: 3, name: "score", type: "numeric"}] };
    const page = await send(req);
    assert.equal(page.ok, true, page.error);
    assert.deepEqual(page.table.rows, [["2","A","8"],["3","A","6"]]);
    assert.equal(page.table.refreshable, true);
    const pinned = await send({ op:"table", name:preview.table.name, previewID:preview.table.previewID });
    assert.deepEqual(pinned.table.rows, preview.table.rows);
    for (const invalid of [{stableOnly:false},{previewID:preview.table.previewID},{objectPath:[1]},
      {environment:"package:base"},{exportWindow:true},{code:"stop()"}]) {
      const denied = await send({...req,...invalid});
      assert.equal(denied.ok, false, JSON.stringify(invalid));
      assert.equal(denied.table, undefined);
    }
    assert.ok((await send(execute("demo <- demo[c(3,2,1)]"))).ok);
    const moved = await send(req);
    assert.equal(moved.ok,true,moved.error);
    assert.deepEqual(moved.table.rows, [["8","A","2"],["6","A","3"]]);
    assert.deepEqual(moved.table.remappedColumns.map(item => [item.column,item.to]),[[1,3],[3,1]]);
    assert.ok((await send(execute("demo$score <- NULL"))).ok);
    const removed = await send(req);
    assert.equal(removed.ok,true,removed.error);
    assert.ok(removed.table.rejectedColumns.length > 0);
    assert.equal(removed.table.total,3);
    assert.ok((await send(execute("rm(demo)"))).ok);
    assert.equal((await send(req)).ok,false);
  } finally {
    await stop();
  }
});

test("refreshTable rejects active, delayed and classed reads before invoking any getter", t => {
  const { run } = fixture(t);
  const names = ["live","late","framed","flagged","boxed","timed","axis"];
  const [setup,...replies] = run(
    execute(`
      hits <- 0L
      touched <- function(...) { hits <<- hits+1L; stop("touched") }
      makeActiveBinding("live", touched, .GlobalEnv)
      delayedAssign("late", touched())
      framed <- data.frame(id=1:2)
      class(framed) <- c("probe","data.frame")
      flagged <- data.frame(id=1:2)
      class(flagged[[1]]) <- "probe"
      boxed <- data.frame(id=1:2)
      boxed$list <- I(list(1,2))
      timed <- data.frame(id=as.Date("2024-01-01"))
      attr(timed[[1]],"class") <- c("probe","Date")
      axis <- matrix(1:4,nrow=2)
      attr(axis,"dimnames") <- structure(list(NULL,c("a","b")),class="probe")
      registerS3method("[[","probe",touched,envir=baseenv())
      registerS3method("[","probe",touched,envir=baseenv())
      registerS3method("length","probe",touched,envir=baseenv())
      registerS3method("format","probe",touched,envir=baseenv())
    `),
    ...names.map(name => ({ op:"refreshTable", name, stableOnly:true })),
    execute("cat(hits)"),
  );
  assert.equal(setup.ok, true, setup.error);
  const state = replies.pop();
  assert.ok(state.ok,state.error);
  assert.equal(state.output,"0");
  for (const reply of replies) {
    assert.equal(reply.ok,false);
    assert.equal(reply.table,undefined);
  }
});

test("refreshTable refuses new S3 hooks on standard classes without blocking plain tables", t => {
  const { run } = fixture(t);
  const read = name => ({ op:"refreshTable", name, stableOnly:true });
  const [setup, initial, hooked, guarded, standard, matrix, hits] = run(
    execute(`
      hits <- 0L
      ordinary <- data.frame(x=3:4)
      calendar <- data.frame(x=as.Date(c("2024-01-01","2024-01-02")))
      numbers <- matrix(1:4,ncol=2)
    `),
    read("calendar"),
    execute(`registerS3method("is.na","Date",function(...) {
      hits <<- hits + 1L
      stop("custom missing-value getter")
    },envir=baseenv())`),
    read("calendar"), read("ordinary"), read("numbers"), execute("cat(hits)"),
  );
  for (const r of [setup, initial, hooked, standard, matrix, hits]) assert.ok(r.ok,r.error);
  assert.deepEqual(initial.table.rows,[["2024-01-01"],["2024-01-02"]]);
  assert.equal(guarded.ok,false);
  assert.equal(guarded.table,undefined);
  assert.deepEqual(standard.table.rows,[["3"],["4"]]);
  assert.deepEqual(matrix.table.rows,[["1","3"],["2","4"]]);
  assert.equal(hits.output,"0");
});

test("refreshTable grants permission only after checking for active top-level task callbacks", t => {
  const { run } = fixture(t);
  const [created, installed, listed, visible, removed, restored] = run(
    execute("x <- data.frame(a=1:3)"),
    execute("callback <- addTaskCallback(function(...) TRUE, name='auto-test')"),
    { op:"objects" },
    { op:"table", name:"x" },
    execute("removeTaskCallback('auto-test')"),
    { op:"table", name:"x" },
  );
  for (const r of [created, installed, listed, visible, removed, restored]) assert.ok(r.ok,r.error);
  assert.equal(created.allowAutoRefresh,true);
  for (const r of [installed, listed, visible]) assert.equal(r.allowAutoRefresh,undefined);
  assert.equal(visible.table.refreshable,undefined);
  assert.equal(removed.allowAutoRefresh,true);
  assert.equal(restored.table.refreshable,true);
});

test("refreshTable checks factor levels and intermediate calendar classes before sorting or filtering", t => {
  const { run } = fixture(t);
  const ge = { filters:[{column:1, op:"ge", value:"2024-01-01"}] };
  for (const [source, generic, type, options] of [
    ["factor(c('b','a'))","levels","factor",{sortColumn:1}],
    ["as.Date(c('2024-01-01','2024-06-01'))","anyNA","POSIXct",ge],
    ["as.POSIXct('2024-06-01',tz='UTC')","as.POSIXlt","POSIXlt",{}],
  ]) {
    const [setup, page, state] = run(
      execute(`x <- data.frame(value=${source})
        hits <- 0L
        registerS3method("${generic}","${type}", function(...) {
          hits <<- hits + 1L
          stop("unexpected method")
        }, envir=baseenv())`),
      { op:"refreshTable",name:"x",stableOnly:true,...options },
      execute("cat(hits)"),
    );
    assert.ok(setup.ok,setup.error);
    assert.equal(page.ok,false,generic);
    assert.equal(page.table,undefined);
    assert.equal(state.output,"0",generic);
  }
});

test("guarded refresh checks the full schema before using old sort and filter ordinals", t => {
  const { run } = fixture(t);
  const id = { column: 1, name: "id", type: "integer" };
  const score = { column: 3, name: "score", type: "numeric" };
  const req = { op: "table", name: "x", refresh: true, columnLimit: 1, columnOffset: 1,
    sortColumn: 1, descending: true, filters: [{ column: 3, op: "ge", value: "10" }],
    query: "keep", columnGuards: [id, score] };
  const [, initial, incomplete, , reordered, , deleted, , duplicate, , changed, , ambiguous, , format] = run(
    execute('x <- data.frame(id=1:4, text=c("keep", "skip", "keep 2", "keep 3"), score=c(0,30,10,20))'),
    req, { ...req, columnGuards: [id] },
    execute("old <- x; x <- x[c(1,3,2)]"), { ...req, offset: 1 },
    execute("x <- old[1:2]"), { ...req, columnOffset: 2 },
    execute('x <- old; x$another <- 1; names(x)[4] <- "score"'), req,
    execute("x <- old; x$score <- as.integer(x$score)"), req,
    execute('x <- old; names(x)[1] <- ""'), req,
    execute('x <- old; attr(x$score,"format.sas") <- "DATE9."'), req,
  );
  assert.equal(initial.table.rejectedColumns, undefined);
  assert.deepEqual(initial.table.rows, [["keep 3"], ["keep 2"]]);
  assert.equal(incomplete.ok, false);
  assert.ok(reordered.ok, reordered.error);
  assert.equal(reordered.table.rejectedColumns, undefined);
  assert.equal(reordered.table.columns[0].name, "score");
  assert.deepEqual(reordered.table.remappedColumns, [{ column: 3, to: 2, name: "score" }]);
  assert.equal(reordered.table.offset, 1);
  assert.equal(reordered.table.columnOffset, 1);
  assert.equal(reordered.table.total, 2);
  assert.deepEqual(reordered.table.rows, [["10"]]);
  for (const reply of [deleted, duplicate, changed, ambiguous, format]) {
    assert.ok(reply.ok, reply.error);
    assert.deepEqual(reply.table.rejectedColumns, [reply === ambiguous ? 1 : 3]);
    assert.equal(reply.table.offset, 0);
    assert.equal(reply.table.columnOffset, 0);
    assert.equal(reply.table.remappedColumns, undefined);
    assert.deepEqual(reply.table.rows, [["1"], ["3"], ["4"]]);
  }
  assert.equal(ambiguous.table.columns[0].ambiguous, true);
});

test("guarded refresh follows a uniquely identified column and clears every rule when one column cannot", t => {
  const { run } = fixture(t);
  const id = { column: 1, name: "id", type: "integer" };
  const group = { column: 2, name: "group", type: "character", paused: true };
  const amount = { column: 3, name: "净 额", type: "numeric" };
  const req = {
    op: "table", name: "x", refresh: true, columnLimit: 1,
    sortColumn: 1, descending: true,
    filters: [{ column: 3, op: "ge", value: "10" }],
    query: "A",
    columnGuards: [id, group, amount],
  };
  const pair = {
    op: "table", name: "pair", refresh: true, columnLimit: 1,
    sortColumn: 1, descending: true,
    sortKeys: [{ column: 2, descending: true }],
    columnGuards: [id, { column: 2, name: "score", type: "numeric" }],
  };
  const grid = {
    op: "table", name: "m", refresh: true, columnLimit: 1,
    sortColumn: 1, descending: true,
    filters: [{ column: 3, op: "ge", value: "6" }],
    columnGuards: [
      { column: 1, name: "id", type: "double" },
      { column: 3, name: "score", type: "double" },
    ],
  };
  const [, placed, , edited, , moved, , dropped, , formatted, , beforePair, , swapped, , , matrix] = run(
    execute('x <- data.frame(id=1:4, group=c("A","B","A","A")); x[["净 额"]] <- c(0,30,20,10); old <- x'),
    req,
    execute('x[["净 额"]][1] <- 1'),
    req,
    execute("x <- old[c(3,1,2)]"),
    req,
    execute('x <- old[c("净 额","group")]'),
    req,
    execute('x <- old[c(3,1,2)]; column <- x[["净 额"]]; attr(column,"format.sas") <- "DATE9."; x[["净 额"]] <- column'),
    req,
    execute("pair <- data.frame(id=1:2, score=c(20,10))"),
    pair,
    execute("pair <- pair[c(2,1)]"),
    pair,
    execute('m <- matrix(c(1,2, 0,0, 9,6), 2, dimnames=list(NULL, c("id","mid","score")))'),
    execute("m <- m[, c(3,1,2)]"),
    grid,
  );
  for (const reply of [placed, edited, moved, dropped, formatted, beforePair, swapped, matrix]) {
    assert.ok(reply.ok, reply.error);
  }
  assert.equal(placed.table.columns[0].name, "id");
  assert.deepEqual(placed.table.rows, [["4"], ["3"]]);
  assert.equal(placed.table.total, 2);
  assert.equal(placed.table.remappedColumns, undefined);
  assert.deepEqual(edited.table.rows, [["4"], ["3"]]);
  assert.equal(edited.table.remappedColumns, undefined);
  assert.equal(edited.table.rejectedColumns, undefined);
  assert.equal(moved.table.columns[0].name, "净 额");
  assert.deepEqual(moved.table.rows, [["10"], ["20"]]);
  assert.equal(moved.table.total, 2);
  assert.equal(moved.table.rejectedColumns, undefined);
  assert.deepEqual(moved.table.remappedColumns, [
    { column: 1, to: 2, name: "id" },
    { column: 2, to: 3, name: "group" },
    { column: 3, to: 1, name: "净 额" },
  ]);
  assert.equal(dropped.table.total, 3);
  assert.deepEqual(dropped.table.rejectedColumns, [1]);
  assert.equal(dropped.table.remappedColumns, undefined);
  assert.deepEqual(dropped.table.rows, [["0"], ["20"], ["10"]]);
  assert.equal(formatted.table.total, 3);
  assert.deepEqual(formatted.table.rejectedColumns, [3]);
  assert.equal(formatted.table.remappedColumns, undefined);
  assert.deepEqual(formatted.table.rows, [["0"], ["20"], ["10"]]);
  assert.deepEqual(beforePair.table.rows, [["2"], ["1"]]);
  assert.equal(beforePair.table.remappedColumns, undefined);
  assert.equal(swapped.table.columns[0].name, "score");
  assert.deepEqual(swapped.table.rows, [["10"], ["20"]]);
  assert.deepEqual(swapped.table.remappedColumns, [
    { column: 1, to: 2, name: "id" },
    { column: 2, to: 1, name: "score" },
  ]);
  assert.equal(matrix.table.columns[0].name, "score");
  assert.equal(matrix.table.total, 2);
  assert.deepEqual(matrix.table.rows, [["6"], ["9"]]);
  assert.deepEqual(matrix.table.remappedColumns, [
    { column: 1, to: 2, name: "id" },
    { column: 3, to: 1, name: "score" },
  ]);
});

test("paused columns are guarded on refresh without filtering or hiding active rules", t => {
  const { run } = fixture(t);
  const guard = { column: 2, name: "group", type: "character", paused: true };
  const req = { op: "table", name: "x", columnLimit: 1, refresh: true, columnGuards: [guard] };
  const [, unchanged, malformed, , changed] = run(
    execute('x <- data.frame(id=1:3, group=c("A","B","C"))'), req,
    { ...req, filters: [{ column: 2, op: "eq", value: "A" }] },
    execute('names(x)[2] <- "other"'), req,
  );
  assert.equal(unchanged.table.total, 3);
  assert.equal(unchanged.table.sourceTotal, 3);
  assert.equal(unchanged.table.rejectedColumns, undefined);
  assert.equal(malformed.ok, false);
  assert.deepEqual(changed.table.rejectedColumns, [2]);
  assert.deepEqual(changed.table.rows, [["1"], ["2"], ["3"]]);
});

test("column metadata ignores value labels and malformed attributes and bounds header text", t => {
  const { run } = fixture(t);
  const [result] = run(execute(`
    x <- as.data.frame(matrix(1:10, nrow=1))
    attr(x[[1]], "labels") <- c(Good=1L)
    attr(x[[2]], "label") <- NA_character_
    attr(x[[3]], "label") <- "  \\t\\n"
    attr(x[[4]], "label") <- list("x")
    attr(x[[5]], "label") <- c("x", "y")
    attr(x[[6]], "label") <- 1000
    attr(x[[7]], "label") <- structure("bad", class="trap")
    registerS3method("as.character", "trap", function(...) stop("unexpected conversion"), envir=baseenv())
    attr(x[[8]], "format.sas") <- NA_character_
    attr(x[[8]], "format.spss") <- 3L
    attr(x[[8]], "format.stata") <- ""
    attr(x[[9]], "label") <- strrep("汉", 10000)
    attr(x[[9]], "format.sas") <- strrep("Z", 10000)
    attr(x[[10]], "labels") <- c(Ten=10L)
    attr(x[[10]], "label") <- "  Subject\\tname  "
    View(x)`));
  assert.equal(result.ok, true, result.error);
  const columns = result.table.columns;
  for (let i = 0; i < 8; i++) assert.deepEqual(columns[i], { name: "V" + (i + 1), type: "integer" });
  assert.equal(columns[8].label, "汉".repeat(255) + "…");
  assert.equal(columns[8].format, "Z".repeat(127) + "…");
  assert.equal(columns[9].label, "Subject name");
});

test("table pins use the selected row order and field identities in one request", t => {
  const { run } = fixture(t);
  const field = { name: "score", type: "integer", ambiguous: true, label: "baseline" };
  const pins = [
    { column: 4, field: { name: "arm", type: "factor", storage: "integer" } },
    { column: 1, field },
    { column: 2, field: { name: "city", type: "character" } },
  ];
  const req = { op: "table", name: "visits", columnOffset: 1, columnLimit: 1,
    filters: [{ column: 3, op: "ge", value: "5" }], sortColumn: 3, descending: true, pinColumns: pins };
  const [setup, page, single, auto, change, changed, duplicate, excess, bad, healthy] = run(
    execute('visits <- data.frame(score=1:4, city=c("Paris","Oslo","Lyon","Riga"), post=c(3L,6L,7L,5L), arm=factor(c("B",NA,"A","B"))); names(visits)[3] <- "score"; attr(visits[[1]],"label") <- "baseline"'),
    req, { ...req, offset: 1, limit: 1 }, { ...req, op: "refreshTable", stableOnly: true },
    execute('visits[[1]] <- 11:14; attr(visits[[1]],"label") <- "changed"; visits$arm <- factor(rep("C",4))'),
    req, { ...req, pinColumns: [pins[0], pins[0]] },
    { ...req, pinColumns: Array.from({length:33}, (_,i) => ({column:i+1,field})) },
    { ...req, pinColumns: [{column:-2,field}] }, { op: "table", name: "visits" },
  );
  for (const r of [setup,page,single,auto,change,changed,healthy]) assert.ok(r.ok,r.error);
  for (const r of [page,auto]) {
    assert.equal(r.table.pinVersion,1);
    assert.deepEqual(r.table.rows,[["Lyon"],["Oslo"],["Riga"]]);
    assert.deepEqual(r.table.sourceRows,[3,2,4]);
    assert.deepEqual(r.table.pinColumns,[
      {...pins[0],values:["A",null,"B"]}, {...pins[1],values:["3","2","4"]},
    ]);
  }
  assert.deepEqual(single.table.pinColumns.map(p => p.values),[[null],["2"]]);
  assert.deepEqual(changed.table.pinColumns,[{...pins[0],values:["C","C","C"]}]);
  for (const r of [duplicate,excess,bad]) assert.equal(r.ok,false);
  assert.equal(healthy.table.pinColumns,undefined);
});

test("table pins never bypass an extractor that masks a column", t => {
  const { run } = fixture(t);
  const first = { op: "table", name: "account", columnLimit: 1 };
  const next = { ...first, columnOffset: 1,
    pinColumns: [{ column: 1, field: { name: "account", type: "integer" } }] };
  const [setup, shown, page, matrix, matrixPage, hits] = run(
    execute([
      'hits <- 0L',
      'account <- structure(data.frame(account = 1:3, state = c("a", "b", "c")), class = c("masked", "data.frame"))',
      'registerS3method("[[", "masked", function(x, i, ...) {',
      '  v <- .subset2(x, i)',
      '  if (i == 1L) { hits <<- hits + 1L; v <- v + 100L }',
      '  v',
      '}, envir = baseenv())',
      'block <- structure(matrix(1:6, nrow = 3, dimnames = list(NULL, c("account", "state"))),',
      '                   class = c("maskedMatrix", "matrix", "array"))',
      'registerS3method("[", "maskedMatrix", function(x, i, j, ...) {',
      '  v <- .subset(x, i, j)',
      '  if (j == 1L) { hits <<- hits + 1L; v <- v + 100L }',
      '  v',
      '}, envir = baseenv())',
    ].join("\n")),
    first, next, { ...first, name: "block" }, { ...next, name: "block" }, execute("cat(hits)"),
  );
  for (const reply of [setup, shown, page, matrix, matrixPage, hits]) assert.ok(reply.ok, reply.error);
  for (const reply of [shown, matrix]) assert.deepEqual(reply.table.rows, [["101"], ["102"], ["103"]]);
  assert.deepEqual(page.table.rows, [["a"], ["b"], ["c"]]);
  assert.deepEqual(matrixPage.table.rows, [["4"], ["5"], ["6"]]);
  assert.equal(hits.output.trim(), "2", "only the two explicit reads should call column 1's getter");
  assert.equal(page.table.pinColumns, undefined);
  assert.equal(matrixPage.table.pinColumns, undefined);
});

test("table pins reject a replaced data.frame extractor without forcing a hidden binding", t => {
  const { run } = fixture(t);
  const next = { op: "table", name: "x", columnOffset: 1, columnLimit: 1,
    pinColumns: [{ column: 1, field: { name: "account", type: "integer" } }] };
  const [setup, original, delayed, hidden, registered, replaced, refresh, hits] = run(
    execute('hits <- 0L; x <- data.frame(account = 1:3, state = 4:6)'),
    next,
    execute('delayedAssign("[[.data.frame", { hits <<- hits + 1L; stop("forced getter") }, assign.env = .GlobalEnv)'),
    next,
    execute([
      'rm(list = "[[.data.frame", envir = .GlobalEnv)',
      'registerS3method("[[", "data.frame", function(x, i, ...) {',
      '  v <- .subset2(x, i)',
      '  if (identical(names(x), c("account", "state")) && identical(i, 1L)) {',
      '    hits <<- hits + 1L',
      '    v <- v + 100L',
      '  }',
      '  v',
      '}, envir = baseenv())',
    ].join("\n")),
    next, { ...next, op: "refreshTable", stableOnly: true }, execute("cat(hits)"),
  );
  for (const reply of [setup, original, delayed, hidden, registered, replaced, hits]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(original.table.pinColumns[0].values, ["1", "2", "3"]);
  for (const reply of [hidden, replaced]) {
    assert.deepEqual(reply.table.rows, [["4"], ["5"], ["6"]]);
    assert.equal(reply.table.pinColumns, undefined);
  }
  assert.equal(refresh.ok, false);
  assert.equal(hits.output.trim(), "0");
});

test("table pins skip unsafe getters and preserve independent cell and byte limits", t => {
  const { run } = fixture(t);
  const pin = (column, name, type="integer", extra={}) => ({column,field:{name,type,...extra}});
  const [setup, safe, hits, matrix, empty, large, capped, full, escaped] = run(
    execute([
      'x <- data.frame(id=1:3, custom=4:6, day=as.Date("2024-01-01")+0:2)',
      'hits <- 0L; class(x$custom) <- "probe"',
      'registerS3method("[","probe",function(...) { hits <<- hits+1L; stop("pin called getter") }, envir=baseenv())',
      'm <- matrix(1:9,ncol=3); colnames(m) <- c("a","b","c")',
      'wide <- as.data.frame(matrix(1L,nrow=1000,ncol=26))',
      'big <- data.frame(id=1L, plain=strrep("x",1048576L), escaped=strrep(intToUtf8(1L),200000L), short="ok")',
    ].join("\n")),
    {op:"table",name:"x",columnLimit:1,pinColumns:[pin(2,"custom","probe",{storage:"integer"}),pin(3,"day","Date",{storage:"double"})]},
    execute("cat(hits)"),
    {op:"table",name:"m",columnLimit:1,pinColumns:[pin(3,"c")]},
    {op:"table",name:"m",columnLimit:1,offset:3,pinColumns:[pin(3,"c")]},
    {op:"table",name:"big",columnLimit:1,pinColumns:[pin(2,"plain","character"),pin(4,"short","character")]},
    {op:"table",name:"wide",columnLimit:24,limit:1000,pinColumns:[pin(26,"V26"),pin(25,"V25")]},
    {op:"table",name:"wide",columnLimit:25,limit:1000,pinColumns:[pin(26,"V26")]},
    {op:"table",name:"big",columnLimit:1,pinColumns:[pin(3,"escaped","character")]},
  );
  for (const r of [setup,safe,hits,matrix,empty,large,capped,full,escaped]) assert.ok(r.ok,r.error);
  assert.equal(hits.output.trim(),"0");
  assert.deepEqual(safe.table.pinColumns.map(p=>p.values),[["2024-01-01","2024-01-02","2024-01-03"]]);
  assert.deepEqual(matrix.table.pinColumns[0].values,["7","8","9"]);
  assert.deepEqual(empty.table.pinColumns[0].values,[]);
  assert.deepEqual(large.table.pinColumns.map(p=>p.values),[["ok"]]);
  assert.deepEqual(capped.table.pinColumns.map(p=>p.column),[26]);
  assert.equal(full.table.pinColumns,undefined);
  assert.equal(escaped.table.pinColumns,undefined);
});

test("table pins cannot make an otherwise valid full frame unreadable", t => {
  const { run } = fixture(t);
  // The total raw payload fits 8 MiB. Escape expansion pushes the full
  // response over the frame budget but leaves the primary field usable.
  const [setup, page] = run(
    execute('x <- data.frame(main=strrep(intToUtf8(34L),8200000L), extra=strrep(intToUtf8(1L),165000L))'),
    { op: "table", name: "x", columnLimit: 1,
      pinColumns: [{ column: 2, field: { name: "extra", type: "character" } }] },
  );
  assert.ok(setup.ok, setup.error);
  assert.ok(page.ok, page.error);
  assert.equal(page.table.rows[0][0].length, 8200000);
  assert.equal(page.table.pinColumns, undefined);
});

test("schema matches headers across a wide frame, unnamed matrices and empty tables", t => {
  const { run } = fixture(t);
  const schema = name => ({ op: "schema", name, stableOnly: true });
  const [view, all, tail, matrix, matrixSchema, listMatrix, listSchema, empty] = run(
    execute([
      "x <- as.data.frame(matrix(1:560, nrow=2))",
      'x[[260]] <- factor(c("a","b")); x[[261]] <- I(list(1:3, NULL))',
      'attr(x[[259]], "label") <- "优先标签"; attr(x[[259]], "format.sas") <- "BEST."',
      'attr(x, "variable.labels") <- paste("Column", seq_len(ncol(x)))',
      'names(x)[c(1,257,258,259,280)] <- c("dup","",NA,"字段","dup")',
      'empty <- data.frame()',
      'View(x)',
    ].join("\n")),
    schema("x"), { op: "table", name: "x", columnOffset: 256 },
    execute("m <- matrix(integer(), 0, 4); View(m)"), schema("m"),
    execute('l <- matrix(list(1:3, NULL), 1, 2, dimnames=list(NULL, c("dup", "dup"))); View(l)'),
    schema("l"), schema("empty"),
  );
  for (const reply of [view, all, tail, matrix, matrixSchema, listMatrix, listSchema, empty]) {
    assert.ok(reply.ok, reply.error);
  }
  assert.equal(all.table, undefined);
  assert.equal(all.schema.length, 280);
  assert.deepEqual(all.schema.slice(0, 30), view.table.columns);
  assert.deepEqual(all.schema.slice(256), tail.table.columns);
  assert.ok(all.schema[0].ambiguous && all.schema[279].ambiguous);
  assert.deepEqual(all.schema.slice(256, 261), [
    { name: "V257", type: "integer", ambiguous: true, label: "Column 257" },
    { name: "V258", type: "integer", ambiguous: true, label: "Column 258" },
    { name: "字段", type: "integer", label: "优先标签", format: "BEST." },
    { name: "V260", type: "factor", storage: "integer", label: "Column 260" },
    { name: "V261", type: "list", storage: "list", nested: true, label: "Column 261" },
  ]);
  assert.deepEqual(matrixSchema.schema, matrix.table.columns);
  assert.deepEqual(matrixSchema.schema[3], { name: "V4", type: "integer", ambiguous: true });
  assert.deepEqual(listSchema.schema, listMatrix.table.columns);
  assert.ok(listSchema.schema.every(column => column.nested && column.ambiguous));
  assert.deepEqual(empty.schema, []);
});

test("schema inspects hidden column classes without dispatching methods on their metadata", t => {
  const { run } = fixture(t);
  const [view, schema] = run(
    execute(`
      z <- as.data.frame(matrix(1:96, nrow=3))
      attr(z[[31]], "class") <- structure("abc", class="guarded")
      attr(z[[32]], "class") <- structure(c("AsIs", "def"), class="guarded")
      attr(z[[31]], "label") <- structure("hidden", class="guarded")
      for (generic in c("[", "[[", "Ops", "length", "as.character")) {
        registerS3method(generic, "guarded", function(...) stop("attempted metadata callback"), envir=baseenv())
      }
      View(z)`),
    { op: "schema", name: "z", stableOnly: true },
  );
  assert.ok(view.ok, view.error);
  assert.equal(view.table.columns.length, 30);
  assert.ok(schema.ok, schema.error);
  assert.deepEqual(schema.schema.slice(30), [
    { name: "V31", type: "abc", storage: "integer" },
    { name: "V32", type: "def", storage: "integer" },
  ]);
});

test("schema does not read cells or disturb a cached sort or pinned object path", t => {
  const { run } = fixture(t);
  const schema = { op: "schema", name: "x", stableOnly: true };
  const sorted = { op: "table", name: "x", sortColumn: 2, columnLimit: 1, limit: 1 };
  const pinned = { ...schema, name: "branch[[1]]", previewID: "2" };
  const [setup, preview, changed, first, named, saved, expired, wrong, next, page, guarded, matrix] = run(
    execute(observedTable("data.frame(id=1:3, key=3:1)") + "branch <- list(data.frame(old=1:3))"),
    { op: "table", name: "branch", objectPath: [1] },
    execute([
      "branch <- list(data.frame(new=4:6))",
      'registerS3method("[", "guarded", function(...) stop("read cells"), envir=baseenv())',
      'registerS3method("dimnames", "guarded", function(...) stop("read dimnames"), envir=baseenv())',
      'mat <- structure(matrix(1:6, 2), class="guarded")',
      'guard <- data.frame(id=1:3); guard$id <- structure(1:3, class="guarded")',
    ].join("\n")),
    sorted, schema, pinned, { ...schema, previewID: "expired" }, { ...pinned, name: "branch" },
    { ...sorted, offset: 1 }, { ...pinned, op: "table", offset: 2 },
    { ...schema, name: "guard" }, { ...schema, name: "mat" },
  );
  for (const reply of [setup, preview, changed, first, named, saved, next, page, guarded, matrix]) {
    assert.ok(reply.ok, reply.error);
  }
  assert.match(first.output, /read 2/);
  assert.equal(named.output, "");
  assert.deepEqual(named.schema.map(c => c.name), ["id", "key"]);
  assert.deepEqual(saved.schema, preview.table.columns);
  assert.match(expired.error, /expired/);
  assert.match(wrong.error, /expired/);
  assert.equal(next.output, "");
  assert.deepEqual(next.table.rows, [["2"]]);
  assert.deepEqual(page.table.rows, [["3"]]);
  assert.equal(guarded.schema[0].type, "guarded");
  assert.equal(matrix.schema.length, 3);
});

test("schema rejects unsafe bindings without resolving them and respects a pinned View", t => {
  const { run } = fixture(t);
  const request = { op: "schema", name: "live", stableOnly: true };
  const [view, live, promise, unsafe, unpinned, pinned, count] = run(
    execute('reads <- 0L; makeActiveBinding("live", function() { reads <<- reads+1L; data.frame(id=1:3) }, .GlobalEnv); ' +
      'delayedAssign("deferred", { reads <- reads+1L; data.frame(other=1:3) }); View(live)'),
    request, { ...request, name: "deferred" }, { ...request, stableOnly: false },
    { ...request, objectPath: [1] }, { ...request, previewID: "1" }, execute("print(reads)"),
  );
  assert.ok(view.ok, view.error);
  for (const reply of [live, promise, unsafe, unpinned]) {
    assert.equal(reply.ok, false);
    assert.equal(reply.schema, undefined);
  }
  assert.deepEqual(pinned.schema, view.table.columns);
  assert.match(count.output, /\[1\] 1\b/);
});

test("schema enforces column count and escaped payload limits without losing the preview", t => {
  const { run } = fixture(t);
  const schema = name => ({ op: "schema", name, stableOnly: true });
  const [view, limit, width, escaped, saved] = run(
    execute([
      "x <- matrix(integer(), 0, 4096); wide <- matrix(integer(), 0, 4097)",
      'big <- x; colnames(big) <- rep(strrep(intToUtf8(34L), 600L), 4096L)',
      'View(data.frame(id=1:3), "saved")',
    ].join("\n")),
    schema("x"), schema("wide"), schema("big"), { ...schema("saved"), previewID: "1" },
  );
  assert.ok(limit.ok, limit.error);
  assert.equal(limit.schema.length, 4096);
  assert.equal(limit.schema[4095].name, "V4096");
  assert.match(width.error, /4096 columns/);
  assert.match(escaped.error, /4 MiB/);
  assert.equal(width.schema, undefined);
  assert.equal(escaped.schema, undefined);
  assert.deepEqual(saved.schema, view.table.columns);
});

test("haven read_sas and labelled vectors retain imported formats, classes and raw cells", t => {
  const { run } = fixture(t);
  const [result, page, schema] = run(execute(`
    if (!requireNamespace("haven", quietly=TRUE)) {
      cat("no haven")
    } else {
      dat <- haven::read_sas(system.file("examples", "iris.sas7bdat", package="haven"), n_max=2L)
      attr(dat[[1]], "label") <- "萼片长度"
      dat$code <- haven::labelled(c(1,NA), c(Yes=1), label="同意")
      dat$other <- haven::labelled(c("a","b"), c(Alpha="a"))
      dat$stage <- haven::labelled_spss(c(1,2), c(Done=2), na_values=1, label="阶段")
      View(dat)
    }`), { op: "table", name: "dat", columnOffset: 4, offset: 1 },
    { op: "schema", name: "dat", stableOnly: true });
  assert.equal(result.ok, true, result.error);
  if (result.output === "no haven") return t.skip("optional haven package unavailable");
  const columns = result.table.columns;
  assert.deepEqual(schema.schema, columns);
  assert.deepEqual(columns[0], { name: "Sepal_Length", type: "numeric", format: "BEST", label: "萼片长度" });
  assert.deepEqual(columns.slice(4), [
    { name: "Species", type: "character", format: "$" },
    { name: "code", type: "haven_labelled", storage: "double", label: "同意" },
    { name: "other", type: "haven_labelled", storage: "character" },
    { name: "stage", type: "haven_labelled_spss", storage: "double", label: "阶段" },
  ]);
  assert.deepEqual(page.table.columns, columns.slice(4));
  assert.deepEqual(page.table.rows, [["setosa", null, "b", "2"]]);
});

test("haven value labels follow stored codes after sorting, filtering and column paging", t => {
  const { run } = fixture(t);
  const read = { op: "table", name: "survey" };
  const [setup, page, filtered, values, schema, exported, empty] = run(execute(`
    if (!requireNamespace("haven", quietly=TRUE)) {
      cat("no haven")
    } else {
      survey <- data.frame(
        id=1:4,
        code=haven::labelled(c(1, 1+2^-52, 3, NA), c(Yes=1, Close=1+2^-52), label="同意"),
        stage=haven::labelled_spss(c(1, 2, 8, NA), c(Skip=1, Done=2), na_values=1, na_range=c(7,9)),
        status=haven::labelled_spss(c("", "Y", "NA", NA), c(Blank="", Yes="Y", Text="NA", Absent=NA_character_), na_values=""),
        tagged=haven::labelled(c(haven::tagged_na("a"), NA, haven::tagged_na("b"), 1),
          c(Hidden=haven::tagged_na("a"), Missing=NA_real_, Other=haven::tagged_na("b"))))
      View(survey)
    }`),
    { ...read, sortColumn: 1, descending: true, columnOffset: 1, columnLimit: 2, offset: 1, limit: 2 },
    { ...read, filters: [{ column: 3, op: "missing" }] },
    { op: "columnValues", name: read.name, valueColumn: 3 },
    { op: "schema", name: read.name, stableOnly: true },
    { ...read, stableOnly: true, exportWindow: true },
    { ...read, offset: 4, columnOffset: 1, columnLimit: 1 });
  assert.equal(setup.ok, true, setup.error);
  if (setup.output === "no haven") return t.skip("optional haven package unavailable");
  for (const reply of [page, filtered, values, schema, exported, empty]) assert.equal(reply.ok, true, reply.error);
  const code = { column: 2, entries: [{ code: "1", label: "Yes" }, { code: "1.0000000000000002", label: "Close" }] };
  const stage = { column: 3, entries: [{ code: "1", label: "Skip" }, { code: "2", label: "Done" }],
    missingValues: ["1"], missingRange: ["7", "9"] };
  const labels = setup.table.valueLabels;
  assert.deepEqual(labels[0], { ...code, codes: [1, 2, 0, 0] });
  assert.deepEqual(labels[1], { ...stage, codes: [1, 2, 0, 0], userMissing: [{ row: 1, code: "1" }, { row: 3, code: "8" }] });
  assert.deepEqual(labels[2], { column: 4, entries: [
    { code: "", label: "Blank" }, { code: "Y", label: "Yes" }, { code: "NA", label: "Text" },
    { code: "NA", label: "Absent", missing: true }],
    codes: [1, 2, 3, 4], missingValues: [""], userMissing: [{ row: 1, code: "" }] });
  assert.deepEqual(labels[3], { column: 5, entries: [
    { code: "NA(a)", label: "Hidden", missing: true }, { code: "NA", label: "Missing", missing: true },
    { code: "NA(b)", label: "Other", missing: true }], codes: [1, 2, 3, 0] });
  assert.deepEqual(page.table.sourceRows, [3, 2]);
  assert.deepEqual(page.table.valueLabels, [
    { ...code, codes: [0, 2] }, { ...stage, codes: [0, 2], userMissing: [{ row: 1, code: "8" }] }]);
  assert.deepEqual(filtered.table.sourceRows, [1, 3, 4]);
  assert.deepEqual(filtered.table.valueLabels[1], {
    ...stage, codes: [1, 0, 0], userMissing: [{ row: 1, code: "1" }, { row: 2, code: "8" }] });
  assert.deepEqual(filtered.table.rows.map(row => row[2]), [null, null, null]);
  assert.deepEqual(values.values, ["2"]);
  assert.deepEqual(schema.schema, setup.table.columns);
  assert.deepEqual(exported.table.rows, setup.table.rows);
  assert.equal(exported.table.valueLabels, undefined);
  assert.deepEqual(empty.table.valueLabels, [{ ...code, codes: [] }]);
});

test("haven value label dictionaries bound optional metadata and reject conversion methods", t => {
  const { run } = fixture(t);
  const [setup, reply, wide] = run(execute(`
    # Exercise the protocol with only base R classes and attributes.
    d <- data.frame(ordinary=1:2, good=1:2, long=1:2, trap=1:2, massive=1:2)
    for (i in 2:5) class(d[[i]]) <- "haven_labelled"
    attr(d[[1]], "labels") <- c(Keep=1L)
    attr(d[[2]], "labels") <- c(One=1L, Two=2L)
    attr(d[[3]], "labels") <- setNames(1:2, c(strrep("汉", 200L), "Second"))
    attr(d[[4]], "labels") <- structure(c(Fail=1L), class="trap")
    attr(d[[5]], "labels") <- setNames(1:10000, paste0("entry_", 1:10000))
    trap <- function(...) { cat("unexpected conversion"); stop("not a label") }
    for (method in c("length", "[", "names", "as.character")) registerS3method(method, "trap", trap, envir=baseenv())
    wide <- as.data.frame(matrix(1L, nrow=1, ncol=12))
    values <- setNames(1:256, paste0(strrep("x", 390L), 1:256))
    for (i in seq_along(wide)) {
      class(wide[[i]]) <- "haven_labelled"
      attr(wide[[i]], "labels") <- values
    }`), { op: "table", name: "d" }, { op: "table", name: "wide" });
  for (const result of [setup, reply, wide]) {
    assert.equal(result.ok, true, result.error);
    assert.doesNotMatch(result.output || "", /unexpected conversion/);
  }
  const fields = reply.table.valueLabels;
  assert.deepEqual(fields.map(field => field.column), [2, 3, 4, 5]);
  assert.deepEqual(fields[0].codes, [1, 2]);
  assert.deepEqual(fields[1], { column: 3, truncated: true, entries: [{ code: "2", label: "Second" }], codes: [0, 1] });
  assert.deepEqual(fields[2], { column: 4, truncated: true });
  assert.equal(fields[3].entries.length, 256);
  assert.equal(fields[3].truncated, true);
  assert.deepEqual(wide.table.rows, [Array(12).fill("1")]);
  assert.ok(Buffer.byteLength(JSON.stringify(wide.table.valueLabels)) <= 512 * 1024);
  assert.equal(wide.table.valueLabels[0].entries.length, 256);
  assert.deepEqual(wide.table.valueLabels.at(-1), { column: 12, truncated: true });
});

test("haven value labels yield to escaped cell text at the session frame limit", t => {
  const { run } = fixture(t);
  const [setup, reply] = run(execute(`
    coded <- as.data.frame(matrix(1L, nrow=1, ncol=4))
    values <- setNames(1:256, paste0(strrep("x", 390L), 1:256))
    for (i in 1:4) {
      class(coded[[i]]) <- "haven_labelled"
      attr(coded[[i]], "labels") <- values
    }
    coded$txt <- strrep('"', 8240000L)`), { op: "table", name: "coded" });
  assert.equal(setup.ok, true, setup.error);
  assert.equal(reply.ok, true, reply.error);
  assert.equal(reply.table.valueLabels, undefined);
  assert.equal(reply.table.rows[0][4].length, 8240000);
});

test("explicit row names follow original positions and variable.labels fills gaps by column position", t => {
  const { run } = fixture(t);
  const [setup, sorted, single, short, long, partial, compact, auto, matrix, page] = run(
    execute('x <- data.frame(a=c(30,10,20), b=c("Z","D","T"), c=1:3, row.names=c("甲","乙","丙")); ' +
      'attr(x[[1]],"label") <- "Primary"; attr(x[[2]], "label") <- " "; ' +
      'names(x) <- c("dup","dup","c"); attr(x,"variable.labels") <- c(a="Ignore",b="分类",c="标号"); View(x)'),
    { op: "table", name: "x", columnOffset: 1, sortColumn: 1, filters: [{ column: 1, op: "ge", value: "20" }] },
    { op: "table", name: "x", sortColumn: 1, limit: 1 },
    execute('attr(x, "variable.labels") <- c("old id", "old group"); View(x)'),
    execute('attr(x, "variable.labels") <- list("old id", "old group", "old code", "extra"); View(x)'),
    { op: "table", name: "x", columnOffset: 1, columnLimit: 1 },
    execute("View(data.frame(x=1:3,row.names=1:3))"),
    execute("View(data.frame(id=seq_len(1000000L)))"),
    execute('m <- matrix(3:1, dimnames=list(c("",NA,"row three"),NULL)); View(m)'),
    { op: "table", name: "m", sortColumn: 1, offset: 1 },
  );
  assert.deepEqual(setup.table.rowNames, ["甲", "乙", "丙"]);
  assert.deepEqual(setup.table.columns.map(col => col.label), ["Primary", "分类", "标号"]);
  assert.deepEqual(sorted.table.rowNames, ["丙", "甲"]);
  assert.deepEqual(sorted.table.columns.map(col => col.label), ["分类", "标号"]);
  assert.deepEqual(single.table.rowNames, ["乙"]);
  for (const reply of [short, long]) {
    assert.deepEqual(reply.table.columns.map(col => col.name), ["dup", "dup", "c"]);
    assert.deepEqual(reply.table.columns.map(col => col.label), ["Primary", undefined, undefined]);
  }
  assert.deepEqual(partial.table.columns, [{ name: "dup", type: "character", ambiguous: true }]);
  assert.deepEqual(compact.table.rowNames, ["1", "2", "3"]);
  assert.equal(auto.table.rowNames, undefined);
  assert.deepEqual(matrix.table.rowNames, ["", "", "row three"]);
  assert.deepEqual(page.table.rowNames, ["", ""]);
  assert.deepEqual(page.table.sourceRows, [2, 1]);
});

test("temporal previews read only ordinary storage without method dispatch", t => {
  const { run } = fixture(t);
  const [reply] = run(execute(`local({
    # Exercise the private R functions directly, without installing exports.
    bridge <- environment(View)
    kind <- bridge$temporal_kind
    render <- bridge$temporal_text
    day <- structure(c(0L,-1L,NA_integer_), class="Date")
    stamp <- structure(c(0,86400,NA_real_), class=c("POSIXct","POSIXt"), tzone=c("UTC","UTC","UTC"))
    clock <- structure(c(0.000000001,-90061.25,NA_real_), class=c("hms","difftime"), units="secs")
    delta <- structure(c(1.25,0,NA_real_), class="difftime", units="hours")
    touched <- FALSE
    trap <- function(...) { touched <<- TRUE; stop("temporal getter ran") }
    for (cls in c("Date", "POSIXct", "hms", "difftime", "probe")) {
      for (method in c("[", "[[", "length", "format", "as.character", "as.double", "is.na", "as.POSIXlt")) {
        registerS3method(method, cls, trap, envir=baseenv())
      }
    }
    packages <- loadedNamespaces()
    rows <- c(2L,1L,3L,2L)
    stopifnot(identical(kind(day), "Date"), identical(kind(stamp), "POSIXct"),
              identical(kind(clock), "hms"), identical(kind(delta), "difftime"),
              identical(render(day, rows), c("1969-12-31","1970-01-01",NA,"1969-12-31")),
              identical(render(stamp, 1:3), c("1970-01-01 00:00:00","1970-01-02 00:00:00",NA)),
              identical(render(clock, 1:3), c("00:00:00.000000001","-25:01:01.25",NA)),
              identical(render(delta, 1:3), c("1.25 hours","0 hours",NA)),
              identical(render(day, integer()), character()))
    attr(stamp, "class") <- c("AsIs", "POSIXct", "POSIXt")
    attr(stamp, "tzone") <- "Etc/GMT+5"
    stopifnot(identical(render(stamp, 1L), "1969-12-31 19:00:00"))
    attr(stamp, "tzone") <- structure("UTC", class="probe")
    attr(clock, "units") <- "hours"
    attr(delta, "units") <- structure("hours", class="probe")
    for (x in list(stamp, clock, delta, structure("x", class="Date"),
                   structure(0, class=c("probe", "Date")), structure(0, class="Date", dim=c(1L,1L)))) {
      stopifnot(is.null(kind(x)), is.null(render(x, 1L)))
    }
    stopifnot(!touched, setequal(packages, loadedNamespaces()))
  })`));
  assert.equal(reply.ok, true, reply.error);
});

test("tableDrill follows absolute source positions and duplicate list fields without consuming View", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      parent <- data.frame(id=c(2, 1, 3))
      first <- data.frame(n=1:120)
      first$visits <- I(lapply(1:120, function(i) list(name=paste0("v",i), data=data.frame(day=i, amt=i+1))))
      second <- data.frame(n=c(9,8,7), group=ordered(c("首",NA,"末")))
      parent$a <- I(list(first, first, first))
      parent$b <- I(list(second, list(a=first, a=second, m=matrix(1:6, nrow=2)), list()))
      names(parent) <- c("id","details","details")
      View(parent[1, ,drop=FALSE])`));
    assert.equal(setup.ok, true, setup.error);
    assert.equal(setup.table.drillToken, undefined);
    const read = { op: "table", name: "parent", sortColumn: 1, columnOffset: 2, columnLimit: 1, limit: 1 };
    const page = await send(read);
    assert.equal(page.ok, true, page.error);
    const token = page.table.drillToken;
    assert.ok(token);
    assert.deepEqual(page.table.sourceRows, [2]);
    assert.equal(page.table.cellDetails[0].drillKind, "list");
    const next = await send({ ...read, offset: 1 });
    assert.equal(next.table.drillToken, token);
    const cell = { row: 2, column: 3 };
    const query = { op: "tableDrill", name: "parent", drillToken: token, stableOnly: true, mergeConsole: true };
    const drill = async (path, options) => {
      const response = await send({ ...query, drillPath: [cell, ...path], ...options });
      assert.equal(response.ok, true, response.error);
      assert.equal(response.table, undefined);
      assert.equal(response.drill.token, token);
      assert.deepEqual(response.drill.path, [cell, ...path]);
      return response.drill;
    };
    const fields = await drill([]);
    assert.deepEqual(fields.items.map(f => [f.index, f.name, f.kind]), [[1, "a", "data.frame"], [2, "a", "data.frame"], [3, "m", "matrix"]]);
    const subset = await drill([], { offset: 1, limit: 1 });
    assert.deepEqual(subset.items, [fields.items[1]]);
    const first = await drill([{ index: 1 }], { offset: 118, limit: 2, columnOffset: 1, columnLimit: 1 });
    assert.equal(first.table.total, 120);
    assert.deepEqual(first.table.sourceRows, [119, 120]);
    assert.deepEqual(first.table.cellDetails[0], { row: 1, column: 1, drillKind: "list" });
    const leaf = await drill([{ index: 1 }, { row: 119, column: 2 }, { index: 2 }]);
    assert.deepEqual(leaf.table.rows, [["119", "120"]]);
    const second = await drill([{ index: 2 }]);
    assert.deepEqual(second.table.rows, [["9","首"], ["8",null], ["7","末"]]);
    assert.equal(second.table.columns[1].type, "ordered");
    const matrix = await drill([{ index: 3 }], { columnOffset: 1, columnLimit: 2 });
    assert.deepEqual(matrix.table.rows, [["3", "5"], ["4", "6"]]);
    const pinned = await send({ op: "table", name: setup.table.name, previewID: setup.table.previewID });
    assert.equal(pinned.ok, true, pinned.error);
    assert.deepEqual(pinned.table.rows, setup.table.rows);
    for (const invalid of [{ drillToken: "wrong" }, { name: "first" }, { code: "stop()" }, { objectPath: [1] },
      { drillPath: [cell, { index: 0 }] }, { drillPath: [{ row: 0, column: 3 }] }, { drillPath: [cell, { index: 1, row: 1 }] },
      { drillPath: Array(9).fill(cell) }, { limit: 101 }, { offset: 1000 }]) {
      const denied = await send({ ...query, drillPath: [cell], ...invalid });
      assert.equal(denied.ok, false, JSON.stringify(invalid));
      assert.equal(denied.drill, undefined);
    }
    const replaced = await send(execute("parent[[3]][[2]] <- list(a=second,a=first)"));
    assert.equal(replaced.ok, true, replaced.error);
    const obsolete = await send({ ...query, drillPath: [cell, { index: 1 }] });
    assert.equal(obsolete.ok, false);
    assert.match(obsolete.error, /expired/);
    const fresh = await send(read);
    assert.notEqual(fresh.table.drillToken, token);
    await send(execute("rm(parent)"));
    const deleted = await send({ ...query, drillToken: fresh.table.drillToken, drillPath: [cell] });
    assert.equal(deleted.ok, false);
    assert.equal(deleted.drill, undefined);
  } finally {
    await stop();
  }
});

test("tableDrill displays dates and times without running registered methods", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      days <- data.frame(day=as.Date(c("2024-02-29","2024-03-01",NA)))
      days$stamp <- structure(c(0,18000,NA_real_), class=c("POSIXct","POSIXt"), tzone="Etc/GMT+5")
      days$clock <- structure(c(-90061.25,0.000000001,NA_real_), class=c("hms","difftime"), units="secs")
      days$wait <- as.difftime(c(1.25,0,NA_real_), units="hours")
      details <- list(day=days$day[1], stamp=days$stamp[2], wait=days$wait[3], clocks=days$clock)
      unsupported <- days
      class(unsupported$day) <- c("probe","Date")
      parent <- data.frame(id=1:3)
      parent$history <- I(list(days, details, unsupported))
      rm(days, details, unsupported)
      touched <- FALSE
      trap <- function(...) { touched <<- TRUE; stop("nested getter ran") }
      for (cls in c("Date", "POSIXct", "hms", "difftime", "probe")) {
        for (method in c("[", "[[", "length", "format", "as.character", "as.double", "is.na", "as.POSIXlt")) {
          registerS3method(method, cls, trap, envir=baseenv())
        }
      }
      View(parent)`));
    assert.equal(setup.ok, true, setup.error);
    const drill = (row, extra) => send({
      op: "tableDrill", name: "parent", drillToken: setup.table.drillToken, drillPath: [{ row, column: 2 }], ...extra,
    });
    const first = await drill(1, { limit: 1 });
    assert.equal(first.ok, true, first.error);
    assert.deepEqual(first.drill.table.columns.map(c => c.type), ["Date", "POSIXct", "hms", "difftime"]);
    assert.deepEqual(first.drill.table.rows[0], ["2024-02-29", "1969-12-31 19:00:00", "-25:01:01.25", "1.25 hours"]);
    const next = await drill(1, { offset: 1, columnOffset: 1 });
    assert.deepEqual(next.drill.table.rows, [["1970-01-01 00:00:00", "00:00:00.000000001", "0 hours"], [null, null, null]]);
    const fields = await drill(2);
    assert.deepEqual(fields.drill.items.map(i => i.preview), ["2024-02-29", "1970-01-01 00:00:00", "NA", "hms [3]"]);
    assert.match(setup.table.cellDetails.find(c => c.row === 1).text, /2024-02-29/);
    assert.equal((await drill(3)).ok, false);
    assert.equal((await send(execute("cat(touched)"))).output, "FALSE");
  } finally {
    await stop();
  }
});

test("tableDrill carries source labels and formats by absolute field number", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      visit <- data.frame(day=1:2, due=as.Date(c("2024-01-01",NA)), value=c(4,5), group=c("A","B"))
      names(visit) <- c("day", "due", "repeat", "repeat")
      attr(visit, "variable.labels") <- list("Day", "旧日期", "Dose", "Group")
      attr(visit[[2]], "label") <- "给药日期"
      attr(visit[[2]], "format.sas") <- "DATE9."
      attr(visit[[4]], "label") <- structure("ignored", class="probe")
      stale <- visit
      attr(stale, "variable.labels") <- "does not match"
      guarded <- visit
      attr(guarded, "variable.labels") <- structure(rep("unsafe",4), class="probe")
      m <- matrix(1:4, nrow=2)
      attr(m, "label") <- "not a field label"
      parent <- data.frame(id=1:4)
      parent$history <- I(list(visit, stale, guarded, m))
      rm(visit, stale, guarded, m)
      touched <- FALSE
      trap <- function(...) { touched <<- TRUE; stop("column metadata getter ran") }
      for (method in c("length", "[[", "[", "dim", "as.character")) registerS3method(method, "probe", trap, envir=baseenv())
      View(parent)`));
    assert.equal(setup.ok, true, setup.error);
    const fields = async (row, extra) => {
      const reply = await send({
        op: "tableDrill", name: "parent", drillToken: setup.table.drillToken, drillPath: [{ row, column: 2 }], ...extra,
      });
      assert.equal(reply.ok, true, reply.error);
      return reply.drill.table.columns;
    };
    const next = await fields(1, { columnOffset: 1, columnLimit: 3 });
    assert.deepEqual(next.map(c => c.name), ["due", "repeat", "repeat"]);
    assert.deepEqual(next.map(c => c.label), ["给药日期", "Dose", "Group"]);
    assert.equal(next[0].format, "DATE9.");
    assert.equal(next[0].type, "Date");
    for (const row of [2, 3]) {
      assert.deepEqual((await fields(row)).map(c => c.label), [undefined, "给药日期", undefined, undefined]);
    }
    assert.deepEqual((await fields(4)).map(c => c.label), [undefined, undefined]);
    assert.equal((await send(execute("cat(touched)"))).output, "FALSE");
  } finally {
    await stop();
  }
});

test("tableDrill refuses custom getters and opaque list items", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      touched <- FALSE
      trap <- function(...) { touched <<- TRUE; stop("unexpected getter") }
      opaque <- structure(list(a=data.frame(x=1:3)), class="trap")
      bad <- data.frame(x=1:3)
      class(bad$x) <- "trap"
      parent <- data.frame(id=1L)
      parent$nested <- I(list(list(opaque, bad, new.env(), data.frame(ok=1L))))
      rm(opaque, bad)
      for (method in c("[[", "[", "length", "as.character")) registerS3method(method, "trap", trap, envir=baseenv())
      View(parent)`));
    assert.equal(setup.ok, true, setup.error);
    const cell = { row: 1, column: 2 };
    const query = { op: "tableDrill", name: "parent", drillToken: setup.table.drillToken, drillPath: [cell] };
    const fields = await send(query);
    assert.equal(fields.ok, true, fields.error);
    assert.equal(fields.drill.items[0].kind, undefined);
    assert.equal(fields.drill.items[2].kind, undefined);
    for (const index of [1, 2, 3]) {
      const result = await send({ ...query, drillPath: [cell, { index }] });
      assert.equal(result.ok, false);
      assert.doesNotMatch(result.error, /unexpected getter/);
    }
    const good = await send({ ...query, drillPath: [cell, { index: 4 }] });
    assert.deepEqual(good.drill.table.rows, [["1"]]);
    await send(execute("rm(parent); makeActiveBinding('parent', trap, .GlobalEnv)"));
    assert.equal((await send(query)).ok, false);
    const state = await send(execute("cat(touched)"));
    assert.equal(state.output, "FALSE");
  } finally {
    await stop();
  }
});

test("tableDrill reads positional cells without invoking names and dimnames methods", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      touched <- FALSE
      trap <- function(...) { touched <<- TRUE; stop("metadata getter ran") }
      nested <- data.frame(id=1:3)
      x <- list(NA_real_, NaN, Inf, -Inf)
      attr(x, "names") <- structure(c("a","b","c","d"), class="probe")
      m <- matrix(c(NA_real_,NaN), ncol=1)
      attr(m, "dimnames") <- structure(list(NULL,"ignored"), class="probe")
      nested$part <- I(list(x, m, as.data.frame(matrix(strrep("x",660L),nrow=100L,ncol=16L))))
      rm(x, m)
      registerS3method("length", "probe", trap, envir=baseenv())
      registerS3method("[[", "probe", trap, envir=baseenv())
      View(nested)`));
    assert.equal(setup.ok, true, setup.error);
    assert.doesNotMatch(setup.table.rows[0][1], /unavailable/);
    const drill = (row, extra) => send({
      op: "tableDrill", name: "nested", drillToken: setup.table.drillToken, drillPath: [{ row, column: 2 }], ...extra,
    });
    const directory = await drill(1);
    assert.equal(directory.ok, true, directory.error);
    assert.deepEqual(directory.drill.items.map(i => i.preview), ["NA", "NaN", "Inf", "-Inf"]);
    const matrix = await drill(2);
    assert.equal(matrix.ok, true, matrix.error);
    assert.deepEqual(matrix.drill.table.rows, [[null], ["NaN"]]);
    const tooLarge = await drill(3, { limit: 100, columnLimit: 16 });
    assert.equal(tooLarge.ok, false);
    assert.match(tooLarge.error, /oversized/);
    const small = await drill(3, { limit: 1, columnLimit: 1 });
    assert.equal(small.drill.table.rows[0][0].length, 660);
    const state = await send(execute("cat(touched)"));
    assert.equal(state.output, "FALSE");
  } finally {
    await stop();
  }
});

test("tableDrill budgets row names and cells in transmitted UTF-8 bytes", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      latin <- iconv(strrep("é", 300000L), from="UTF-8", to="latin1")
      stopifnot(nchar(latin, "bytes") == 300000L, nchar(enc2utf8(latin), "bytes") == 600000L)
      parent <- data.frame(id=1:3)
      parent$data <- I(list(matrix(1:2, dimnames=list(c(latin,latin),NULL)),
                            matrix(rep(latin,2)), matrix(latin, dimnames=list(latin,NULL))))
      rm(latin)
      View(parent)`));
    assert.equal(setup.ok, true, setup.error);
    const drill = (row, limit) => send({
      op: "tableDrill", name: "parent", drillToken: setup.table.drillToken, drillPath: [{ row, column: 2 }], limit,
    });
    for (const row of [1, 2, 3]) {
      const tooLarge = await drill(row, 2);
      assert.equal(tooLarge.ok, false);
      assert.match(tooLarge.error, /oversized/);
    }
    // A smaller page counts only the names and values being returned.
    assert.equal((await drill(1, 1)).drill.table.rowNames[0].length, 300000);
    assert.equal((await drill(2, 1)).drill.table.rows[0][0].length, 300000);
  } finally {
    await stop();
  }
});

test("tableDrill keeps child row names separate from absolute positions", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      parent <- data.frame(id=1:6)
      m <- matrix(1:12, ncol=2, dimnames=list(c("x", "x", "", NA_character_, " ", "末行"), NULL))
      df <- data.frame(day=1:4, row.names=paste0("周", 1:4))
      guarded <- data.frame(day=1:4)
      attr(guarded, "row.names") <- structure(11:14, class="probe")
      parent$part <- I(list(m, df, data.frame(day=1:4), data.frame(day=1:4, row.names=1:4),
                            guarded, matrix(1, dimnames=list(strrep("a", 1024L*1024L+1L), NULL))))
      touched <- FALSE
      trap <- function(...) { touched <<- TRUE; stop("row name getter ran") }
      for (method in c("length","[","[[","as.character")) registerS3method(method, "probe", trap, envir=baseenv())
      View(parent)`));
    assert.equal(setup.ok, true, setup.error);
    const drill = (row, extra) => send({
      op: "tableDrill", name: "parent", drillToken: setup.table.drillToken, drillPath: [{ row, column: 2 }], ...extra,
    });
    const matrix = await drill(1, { columnOffset: 1, columnLimit: 1 });
    assert.equal(matrix.ok, true, matrix.error);
    assert.deepEqual(matrix.drill.table.rowNames, ["x", "x", "", "", " ", "末行"]);
    assert.deepEqual(matrix.drill.table.rows[5], ["12"]);
    const frame = await drill(2, { offset: 2, limit: 2 });
    assert.deepEqual(frame.drill.table.rowNames, ["周3", "周4"]);
    assert.deepEqual(frame.drill.table.sourceRows, [3, 4]);
    assert.equal((await drill(2, { offset: 4 })).drill.table.rowNames, undefined);
    assert.equal((await drill(3)).drill.table.rowNames, undefined);
    assert.deepEqual((await drill(4, { offset: 2 })).drill.table.rowNames, ["3", "4"]);
    const guarded = await drill(5);
    assert.equal(guarded.ok, true, guarded.error);
    assert.deepEqual(guarded.drill.table.rows[3], ["4"]);
    const tooLarge = await drill(6);
    assert.equal(tooLarge.ok, false);
    assert.match(tooLarge.error, /oversized/);
    assert.equal((await send(execute("cat(touched)"))).output, "FALSE");
  } finally {
    await stop();
  }
});

test("tableDrill reads saved haven codes without loading packages or invoking custom getters", async t => {
  const { open } = fixture(t);
  const { send, stop } = open("invisible(loadNamespace('jsonlite')); .libPaths(.Library, include.site=FALSE)");
  try {
    const setup = await send(execute(`
      code <- function(x, label) structure(x, class=c("haven_labelled", "vctrs_vctr", typeof(x)),
                                           label=label, labels=c(Yes=1, No=2))
      child <- data.frame(id=1:3)
      child$number <- code(c(1,2,NA_real_), "Result")
      attr(child$number, "format.sas") <- "YN."
      child$subject <- code(c("001","",NA_character_), "Study ID")
      child$count <- code(c(1L,NA_integer_,2L), "Count")
      bad <- child
      class(bad$count) <- c("probe", class(bad$count))
      parent <- data.frame(id=1:3)
      parent$data <- I(list(child, bad, list(code(1,"Yes"), code("001","ID"), child$count)))
      rm(child, bad)
      touched <- FALSE
      trap <- function(...) { touched <<- TRUE; stop("labelled getter ran") }
      for (cls in c("haven_labelled", "vctrs_vctr", "probe")) {
        for (method in c("[", "[[", "length", "as.character", "is.na")) registerS3method(method, cls, trap, envir=baseenv())
      }
      View(parent)`));
    assert.equal(setup.ok, true, setup.error);
    const drill = row => send({
      op: "tableDrill", name: "parent", drillToken: setup.table.drillToken, drillPath: [{ row, column: 2 }], columnOffset: 1,
    });
    const valid = await drill(1);
    assert.equal(valid.ok, true, valid.error);
    const page = valid.drill.table;
    assert.deepEqual(page.rows, [["1", "001", "1"], ["2", "", null], [null, null, "2"]]);
    assert.deepEqual(page.columns.map(c => c.storage), ["double", "character", "integer"]);
    assert.deepEqual(page.columns.map(c => c.label), ["Result", "Study ID", "Count"]);
    assert.equal(page.columns[0].type, "haven_labelled");
    assert.equal(page.columns[0].format, "YN.");
    assert.equal((await drill(2)).ok, false);
    const list = await send({op:"tableDrill", name:"parent", drillToken:setup.table.drillToken, drillPath:[{row:3,column:2}]});
    assert.deepEqual(list.drill.items.map(i => i.preview), ["1", '"001"', "haven_labelled [3]"]);
    const state = await send(execute('cat(touched, isNamespaceLoaded("haven"), isNamespaceLoaded("vctrs"))'));
    assert.equal(state.output, "FALSE FALSE FALSE");
  } finally {
    await stop();
  }
});

test("tableDrill restricts root reads to columns matching their displayed source without re-running getters", async t => {
  const { send, stop } = fixture(t).open();
  try {
    const setup = await send(execute(`
      fields <- data.frame(id=c(2L,1L))
      fields$data <- list(data.frame(day=1L), data.frame(day=2L))
      fields$masked <- fields$data
      fields$extra <- fields$data
      class(fields) <- c("tbl_df","tbl","data.frame")
      options(calls=0L)
      registerS3method("[[", "tbl_df", function(x, i, ...) {
        if (i > 1L) options(calls=getOption("calls")+1L)
        if (i == 3L || (i == 2L && getOption("calls") > 3L)) return(rev(.subset2(x, i)))
        .subset2(x, i)
      }, envir=baseenv())`));
    assert.ok(setup.ok, setup.error);
    const read = { op: "table", name: "fields", sortColumn: 1, columnOffset: 1, columnLimit: 2 };
    const page = await send(read);
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows, [2, 1]);
    const token = page.table.drillToken;
    assert.ok(token);
    const drill = column => send({ op:"tableDrill", name: "fields", drillToken: token, drillPath: [{row:2, column}] });
    assert.equal(page.table.cellDetails[0].drillKind, "data.frame");
    assert.equal(page.table.cellDetails[1].drillKind, "unverified");
    assert.deepEqual((await drill(2)).drill.table.rows, [["2"]]);
    for (const i of [3, 4]) assert.match((await drill(i)).error, /not verified/);
    const extra = await send({ ...read, columnOffset: 3, columnLimit: 1 });
    assert.equal(extra.table.drillToken, token);
    for (const i of [2, 4]) assert.deepEqual((await drill(i)).drill.table.rows, [["2"]]);
    const changed = await send({ ...read, columnLimit: 1 });
    assert.equal(changed.table.drillToken, token);
    assert.equal(changed.table.cellDetails[0].drillKind, "unverified");
    assert.match((await drill(2)).error, /not verified/);
    assert.equal((await drill(4)).ok, true);
    assert.equal((await send(execute('cat(getOption("calls"))'))).output, "4");
  } finally {
    await stop();
  }
});

test("tableDrill opens standard tibbles at the root and in list cells by position", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const root = await send(execute(`
      child <- data.frame(day=1:3)
      child$observations <- list(NULL, matrix(4:5, nrow=1), NULL)
      class(child) <- c("tbl_df","tbl","data.frame")
      View(child)`));
    assert.equal(root.ok, true, root.error);
    assert.ok(root.table.drillToken);
    const direct = await send({
      op: "tableDrill", name: "child", drillToken: root.table.drillToken, drillPath: [{row:2, column:2}],
    });
    assert.deepEqual(direct.drill.table.rows, [["4", "5"]]);
    const setup = await send(execute(`
      custom <- child
      class(custom) <- c("probe", class(custom))
      parent <- data.frame(id=1:2)
      parent$data <- I(list(child, custom))
      rm(child, custom)
      touched <- FALSE
      trap <- function(...) { touched <<- TRUE; stop("tibble getter ran") }
      for (method in c("[", "[[", "length", "names", "dim")) registerS3method(method, "tbl_df", trap, envir=baseenv())
      View(parent)`));
    assert.equal(setup.ok, true, setup.error);
    assert.equal(setup.table.cellDetails[1].drillKind, "unverified");
    const drill = (row, ...steps) => send({
      op: "tableDrill", name: "parent", drillToken: setup.table.drillToken, drillPath: [{row, column:2}, ...steps], limit: 2,
    });
    const frame = await drill(1);
    assert.equal(frame.ok, true, frame.error);
    assert.deepEqual(frame.drill.table.sourceRows, [1, 2]);
    assert.equal(frame.drill.table.rows[1][0], "2");
    const matrix = await drill(1, {row:2, column:2});
    assert.deepEqual(matrix.drill.table.rows, [["4", "5"]]);
    assert.equal((await drill(2)).ok, false);
    assert.equal((await send(execute("cat(touched, isNamespaceLoaded('tibble'))"))).output, "FALSE FALSE");
  } finally {
    await stop();
  }
});

test("tableDrill detects same-shape replacements and active bindings between read operations", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    // Both changes happen during unrelated reads. No execute request or
    // explicit refresh clears the snapshot on behalf of the drill guard.
    const setup = await send(execute(`
      touched <- FALSE
      parent <- data.frame(id=1L)
      parent$nested <- I(list(data.frame(score=1L)))
      swap <- revoke <- data.frame(v=1:2)
      class(swap) <- c("swap","data.frame")
      class(revoke) <- c("revoke","data.frame")
      registerS3method("[[","swap",function(x,i,...) {
        replacement <- data.frame(id=1L)
        replacement$nested <- I(list(data.frame(score=9L)))
        assign("parent",replacement,envir=.GlobalEnv)
        .subset2(x,i)
      },envir=baseenv())
      registerS3method("[[","revoke",function(x,i,...) {
        rm(list="parent",envir=.GlobalEnv)
        makeActiveBinding("parent",function(...) { touched <<- TRUE; stop("unexpected getter") },.GlobalEnv)
        .subset2(x,i)
      },envir=baseenv())`));
    assert.equal(setup.ok, true, setup.error);
    const page = { op: "table", name: "parent", stableOnly: true };
    const drill = token => send({ op: "tableDrill", name: "parent", drillToken: token, drillPath: [{ row: 1, column: 2 }] });
    const before = await send(page);
    const token = before.table.drillToken;
    assert.deepEqual((await drill(token)).drill.table.rows, [["1"]]);
    assert.equal((await send({ op: "columnValues", name: "swap", valueColumn: 1 })).ok, true);
    const replaced = await drill(token);
    assert.equal(replaced.ok, false);
    assert.match(replaced.error, /expired/);
    const after = await send(page);
    assert.notEqual(after.table.drillToken, token);
    assert.deepEqual((await drill(after.table.drillToken)).drill.table.rows, [["9"]]);
    assert.equal((await send({ op: "columnValues", name: "revoke", valueColumn: 1 })).ok, true);
    const revoked = await drill(after.table.drillToken);
    assert.equal(revoked.ok, false);
    assert.match(revoked.error, /expired/);
    const state = await send(execute("cat(touched)"));
    assert.equal(state.output, "FALSE");
  } finally {
    await stop();
  }
});

test("tableDrill cannot bind to the result of a self-replacing active getter", t => {
  const { run } = fixture(t);
  const [setup, direct, reread] = run(
    execute(`makeActiveBinding("live", function() {
      value <- data.frame(id=1L)
      value$nested <- I(list(data.frame(score=9L)))
      rm(list="live",envir=.GlobalEnv)
      assign("live",value,envir=.GlobalEnv)
      value
    },.GlobalEnv)`),
    { op: "table", name: "live" }, { op: "table", name: "live", stableOnly: true },
  );
  for (const reply of [setup, direct, reread]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(direct.table.rows, reread.table.rows);
  assert.equal(direct.table.drillToken, undefined);
  assert.equal(direct.table.cellDetails[0].drillKind, undefined);
  assert.ok(reread.table.drillToken);
  assert.equal(reread.table.cellDetails[0].drillKind, "data.frame");
});

test("nested frames, matrices, lists and POSIXlt keep one cell per row and page-local structural details", t => {
  const { run } = fixture(t);
  const request = { op: "table", name: "x" };
  const [view, next, choices, filter, byList, empty] = run(
    execute('x <- data.frame(id=3:1, row.names=c("r3","r2","r1")); ' +
      'x$pair <- data.frame(group=c("A","B","C"), score=11:13); ' +
      'x$mat <- I(matrix(1:6,3,dimnames=list(NULL,c("lo","hi")))); ' +
      'x$items <- I(list(list(name="Cleo", visits=1:20), data.frame(day=11:20, amount=21:30), matrix(1:9,3))); ' +
      'x$when <- as.POSIXlt(as.POSIXct("2026-02-01",tz="UTC")+0:2); x$plain <- I(letters[1:3]); ' +
      'x$cube <- I(array(1:12, c(3,2,2))); View(x)'),
    { ...request, sortColumn: 1, offset: 1, limit: 1, columnOffset: 2, columnLimit: 2 },
    { op: "columnValues", name: "x", valueColumn: 2, valueSearch: "b" },
    { ...request, filters: [{ column: 4, op: "contains", value: "Cleo" }] },
    { ...request, sortColumn: 2, descending: true, columnLimit: 1 },
    { ...request, offset: 3 },
  );
  for (const result of [view, next, choices, filter, byList, empty]) assert.ok(result.ok, result.error);
  assert.deepEqual(view.table.columns.map(col => !!col.nested), [false, true, true, true, false, false, true]);
  assert.equal(view.table.columns[2].type, "matrix");
  assert.equal(view.table.columns[6].type, "array");
  assert.match(view.table.rows[0][6], /^array \[1 × 2 × 2\]/);
  assert.match(view.table.cellDetails.find(v => v.column === 7 && v.row === 1).text, /^array \[1 × 2 × 2\].*10/s);
  assert.equal(view.table.columns[4].type, "POSIXlt");
  assert.equal(view.table.rows[0][4], "2026-02-01 00:00:00");
  assert.equal(view.table.rows[0][5], "a");
  assert.match(view.table.rows[0][1], /group.*A.*score.*11/);
  assert.match(view.table.rows[0][2], /1.*4/);
  assert.match(view.table.rows[0][3], /Cleo/);
  assert.deepEqual(next.table.rowNames, ["r2"]);
  assert.deepEqual(next.table.rows[0], view.table.rows[1].slice(2, 4));
  assert.deepEqual(next.table.cellDetails.map(({ row, column }) => [row, column]), [[1, 1], [1, 2]]);
  assert.match(next.table.cellDetails[0].text, /lo.*2[\s\S]*hi.*5/);
  assert.match(next.table.cellDetails[1].text, /data\.frame \[10 × 2\]\n.*day.*11.*amount.*21.*…/s);
  assert.deepEqual(choices.values, [view.table.rows[1][1]]);
  assert.deepEqual(filter.table.rowNames, ["r3"]);
  assert.deepEqual(byList.table.rows, [["1"], ["2"], ["3"]]);
  assert.deepEqual(empty.table.rows, []);
  assert.equal(empty.table.cellDetails, undefined);
});

test("complex previews distinguish NULL, NA and NaN without invoking custom methods or environment bindings", t => {
  const { run } = fixture(t);
  const [result, values, missing, check] = run(
    execute('hits <- 0L; trap <- function(...) {hits <<- hits + 1L; stop("method called")}; ' +
      'box <- new.env(); makeActiveBinding("secret", trap, box); delayedAssign("lazy", trap(), assign.env=box); ' +
      'x <- data.frame(id=1:7); x$payload <- I(list(NULL, NA_real_, NaN, "NA", box, ' +
      'structure(list(safe="hello"),class="unsafe"), structure(1:5,class="unsafe"))); ' +
      'for (fn in c("print","length","names","as.character","[","[[","format")) ' +
      'registerS3method(fn, "unsafe", trap, envir=baseenv()); ' +
      'registerS3method("str", "unsafe", trap, envir=asNamespace("utils")); View(x)'),
    { op: "columnValues", name: "x", valueColumn: 2 },
    { op: "table", name: "x", filters: [{ column: 2, op: "missing" }], columnLimit: 1 },
    execute("hits"),
  );
  for (const answer of [result, values, missing, check]) assert.ok(answer.ok, answer.error);
  const texts = result.table.rows.map(row => row[1]);
  assert.deepEqual(texts.slice(0, 4), ["NULL", null, "NaN", '"NA"']);
  assert.match(texts[4], /environment/);
  assert.match(texts[5], /safe.*hello/);
  assert.deepEqual(values.values, texts.slice(3));
  assert.deepEqual(missing.table.rows, [["1"], ["2"], ["3"]]);
  assert.doesNotMatch(JSON.stringify(result.table), /secret|lazy/);
  assert.match(check.output, /\[1\] 0/);
});

test("structural previews are optional and bounded separately from ordinary cells", t => {
  const { run } = fixture(t);
  const [, page] = run(execute('x <- data.frame(id=1:1000); ' +
    'x$large <- I(rep(list(list(a=rep(strrep("汉",1000),20), b=1:1000000)),1000))'),
    { op: "table", name: "x", limit: 1000 });
  assert.ok(page.ok, page.error);
  assert.equal(page.table.rows.length, 1000);
  assert.ok(page.table.cellDetails.length > 0 && page.table.cellDetails.length < 1000);
  assert.ok(Buffer.byteLength(JSON.stringify(page.table.cellDetails)) <= 512 * 1024);
  assert.match(page.table.cellDetails[0].text, /…/);
  assert.ok(page.table.rows.every(row => row[1].length <= 200));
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

test("desktop View tabs pin independent same-title expressions and nested table queries", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x", limit: 1, offset: 2 };
  const pins = ["1", "2", "3", "4"];
  const query = { op: "queryCode", filters: [{ column: 1, op: "ge", value: "2" }], livePreviewIDs: pins };
  const [expr, local, first, second, , page1, page2, page3, page4, code1, code2, wrong, expired, stillLive, empty] = run(
    { ...execute('x <- data.frame(v = 1:8); box <- list(x, transform(x, v = 20 + v)); View(x * 10, "x")'), livePreviewIDs: [] },
    { ...execute('(function(x) View(x))(data.frame(v = 301:308))'), livePreviewIDs: ["1"] },
    { op: "table", name: "box", objectPath: [1], livePreviewIDs: ["1", "2"] },
    { op: "table", name: "box", objectPath: [2], livePreviewIDs: ["1", "2", "3"] },
    { ...execute("x$v <- 999; box[[1]]$v <- 0"), livePreviewIDs: pins },
    { ...page, previewID: "1", livePreviewIDs: pins, sortColumn: 1, descending: true },
    { ...page, previewID: "2", livePreviewIDs: pins },
    { ...page, previewID: "3", name: "box[[1]]", livePreviewIDs: pins },
    { ...page, previewID: "4", name: "box[[2]]", livePreviewIDs: pins },
    { ...query, name: "box[[1]]", previewID: "3" },
    { ...query, name: "box[[2]]", previewID: "4" },
    { ...page, name: "wrong", previewID: "2", livePreviewIDs: pins },
    { ...page, previewID: "1", livePreviewIDs: ["2"] },
    { ...page, previewID: "2", livePreviewIDs: ["2"] },
    { ...page, previewID: "2", livePreviewIDs: [] },
  );
  for (const result of [expr, local, first, second, page1, page2, page3, page4, code1, code2, stillLive]) {
    assert.equal(result.ok, true, result.error);
  }
  assert.deepEqual([expr, local, first, second].map(r => r.table.previewID), pins);
  assert.deepEqual([page1, page2, page3, page4, stillLive].map(r => r.table.rows[0][0]), ["60", "303", "3", "23", "303"]);
  assert.match(code1.queryCode, /box\[\[1L\]\]/);
  assert.match(code2.queryCode, /box\[\[2L\]\]/);
  for (const result of [wrong, expired, empty]) assert.match(result.error, /expired/i);
});

test("desktop View tabs keep a pageable caption for missing and null titles", t => {
  const { run } = fixture(t);
  for (const title of ["NA_character_", "NULL"]) {
    const name = "data.frame(v = 1:201)";
    const [first, next] = run(
      { ...execute("View(" + name + ", " + title + ")"), livePreviewIDs: [] },
      { op: "table", name, previewID: "1", offset: 100, limit: 1, livePreviewIDs: ["1"] },
    );
    assert.equal(first.table.name, name);
    assert.deepEqual(next.table.rows, [["101"]]);
  }
});

test("desktop View tabs reject malformed acknowledgements before changing retained pages", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "safe", previewID: "1", limit: 1 };
  const ids = Array.from({ length: 9 }, (_, i) => String(i + 1));
  const bad = [null, "1", { id: "1" }, [1], ["1", "1"], ["-1"], ["01"], ["1\n"], [...ids, "10"]];
  const [first, ...rest] = run(
    { ...execute('View(data.frame(v = 42), "safe")'), livePreviewIDs: [] },
    ...bad.map(livePreviewIDs => ({ ...page, livePreviewIDs })),
    { ...page, livePreviewIDs: ids },
  );
  assert.equal(first.ok, true, first.error);
  const last = rest.pop();
  for (const result of rest) assert.match(result.error, /Invalid live table preview IDs/);
  assert.deepEqual(last.table.rows, [["42"]]);
});

test("only a new, visible temporary table replaces the pinned View page", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "slice", previewID: "1", offset: 100 };
  const [first, named, oldPage, failed, afterFailure, lastNamed, stillPinned, next, newPage, stale] = run(
    execute('df <- data.frame(i = 1:102); View(df[1:101,,drop=FALSE], "slice")'),
    execute("View(df)"),
    page,
    execute('View(data.frame(x = strrep("a", 9 * 1024^2)))'),
    page,
    execute('View(data.frame(x = 0)); View(df)'),
    page,
    execute('View(data.frame(x = 1)); View(data.frame(x = 101:201), "slice")'),
    { ...page, previewID: "8" },
    page,
  );
  assert.equal(first.table.previewID, "1");
  assert.equal(named.table.name, "df");
  assert.equal(lastNamed.table.name, "df");
  assert.match(failed.error, /8 MiB/);
  for (const response of [oldPage, afterFailure, stillPinned]) {
    assert.deepEqual(response.table?.rows, [["101"]]);
  }
  assert.equal(next.table.previewID, "8");
  assert.deepEqual(newPage.table.rows, [["201"]]);
  assert.match(stale.error, /expired/i);
});

test("four stable sort keys use absolute columns, independent directions and missing values last", t => {
  const { run } = fixture(t);
  const sorted = {
    op: "table", name: "x", columnLimit: 1, sortColumn: 2,
    sortKeys: [{ column: 3, descending: true }, { column: 4 }, { column: 5, descending: true }],
  };
  const [, all, page, subset] = run(
    execute('x <- data.frame(id=1:8, group=c("a","a","b","a","b","a","a",NA), ' +
      'score=c(2,10,2,10,NA,10,10,99), tag=c("Z","B","q","A","r","A","A","x"), n=c(1,2,1,2,2,3,2,1))'),
    sorted,
    { ...sorted, offset: 1, limit: 3 },
    { ...sorted, filters: [{ column: 3, op: "ge", value: "10" }], query: "a" },
  );
  assert.deepEqual(all.table.rows.flat(), ["6", "4", "7", "2", "1", "3", "5", "8"]);
  assert.deepEqual(page.table.rows, all.table.rows.slice(1, 4));
  assert.deepEqual(subset.table.rows.flat(), ["6", "4", "7", "2"]);
  assert.equal(subset.table.total, 4);
});

test("table numeric values round-trip through the picker, copied filters and statistics", t => {
  const { run } = fixture(t);
  const setup = execute([
    'options(OutDec = ",")',
    'x <- data.frame(id = 1:4, v = c(1, 1.000000000000001, 1.25, NA_real_))',
    'tiny <- data.frame(v = c(0.00001231, 0.00001235))',
    'large <- data.frame(v = c(1e308, 1e308))',
  ].join("\n"));
  const sel = { name: "x", filters: [{ column: 2, op: "eq", value: "1.000000000000001" }] };
  const [made, page, picker, filtered, copy, profile, range, large] = run(
    setup,
    { op: "table", name: "x" }, { op: "columnValues", name: "x", valueColumn: 2 },
    { op: "table", ...sel }, { op: "queryCode", ...sel },
    { op: "columnProfile", name: "tiny", profileColumn: 1 },
    { op: "columnRange", name: "tiny", rangeColumn: 1 },
    { op: "columnProfile", name: "large", profileColumn: 1 },
  );
  for (const reply of [made, page, picker, filtered, copy, profile, range, large]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(page.table.rows.map(row => row[1] === null ? null : Number(row[1])), [1, 1.000000000000001, 1.25, null]);
  assert.equal(page.table.rows[2][1], "1.25");
  assert.deepEqual(picker.values, page.table.rows.slice(0, 3).map(row => row[1]));
  assert.deepEqual(filtered.table.rows.map(row => row[0]), ["2"]);
  assert.equal(profile.columnProfile.minimum, 0.00001231);
  assert.equal(profile.columnProfile.maximum, 0.00001235);
  assert.equal(range.columnRange.minimum, 0.00001231);
  assert.equal(large.columnProfile.mean, 1e308);
  const membership = {name: "x", filters: [{column: 2, op: "in", values: [picker.values[1]]}]};
  const search = {name: "x", query: picker.values[1]};
  const [, picked, pickedCode, searched, searchCode] = run(setup, { op: "table", ...membership },
    { op: "queryCode", ...membership }, { op: "table", ...search }, { op: "queryCode", ...search });
  assert.deepEqual(picked.table.rows, filtered.table.rows);
  assert.deepEqual(searched.table.rows, filtered.table.rows);
  const [, ...replays] = run(setup, ...[copy, pickedCode, searchCode].map(
    r => execute("cat((" + r.queryCode + ")$id)")));
  for (const replay of replays) {
    assert.ok(replay.ok, replay.error);
    assert.equal(replay.output, "2");
  }
});

test("an NA factor level never creates phantom rows, in any filter order", t => {
  const { run } = fixture(t);
  const setup = execute('x <- data.frame(k = addNA(factor(c("A", NA, "B"))), id = 1:3, row.names = c("a","b","c"))');
  const gt = { column: 2, op: "gt", value: "0" };
  const eq = { column: 1, op: "eq", value: "A" };
  const missing = { name: "x", filters: [gt, {column: 1, op: "missing"}] };
  const [, first, second, absent, choices, stats, copied] = run(setup,
    { op: "table", name: "x", filters: [gt, eq] }, { op: "table", name: "x", filters: [eq, gt] },
    { op: "table", ...missing }, { op: "columnValues", name: "x", valueColumn: 1 },
    { op: "columnProfile", name: "x", profileColumn: 2, filters: [gt, eq] }, { op: "queryCode", ...missing });
  for (const reply of [first, second, absent, choices, stats, copied]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(first.table.rows, [["A","1"]]);
  assert.deepEqual(second.table.rows, first.table.rows);
  assert.deepEqual(absent.table.rows, [[null,"2"]]);
  assert.deepEqual(absent.table.rowNames, ["b"]);
  assert.deepEqual(choices.values, ["A", "B"]);
  assert.equal(stats.columnProfile.rows, 1);
  const [, replay] = run(setup, execute("cat((" + copied.queryCode + ")$id)"));
  assert.ok(replay.ok, replay.error);
  assert.equal(replay.output, "2");
});

test("duplicate keys separate interleaved NA and NaN and reject nested filtered keys", t => {
  const { run } = fixture(t);
  const [, all, pairs, nested, frame] = run(
    execute([
      'x <- data.frame(k = rep(c(NA_real_, NaN), 4), b = rep(c(1,1,2,2), 2))',
      'y <- data.frame(id = 1:2)',
      'y$m <- I(matrix(c(3, 3, 4, 5), 2))',
      'y$f <- I(data.frame(a = c(3, 3), b = c(4, 5)))',
    ].join("\n")),
    { op: "duplicateGroups", name: "x", keyColumns: [1] },
    { op: "duplicateGroups", name: "x" },
    ...[2, 3].map(j => ({ op: "duplicateGroups", name: "y", keyColumns: [j],
      filters: [{ column: 1, op: "gt", value: "0" }] })),
  );
  for (const reply of [all, pairs, nested, frame]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(all.duplicateGroups.duplicates.map(g => g.rows), [[1,3,5,7], [2,4,6,8]]);
  assert.deepEqual(pairs.duplicateGroups.duplicates.map(g => g.rows), [[1,5], [2,6], [3,7], [4,8]]);
  assert.equal(nested.duplicateGroups.nested, true);
  assert.equal(frame.duplicateGroups.nested, true);
});

test("typed filters combine with AND, exclude missing values and accept literal substrings", t => {
  const { run } = fixture(t);
  const request = { op: "table", name: "x", columnLimit: 1 };
  const cases = [
    [2, "eq", " 2e0 ", [1]], [2, "ne", "2", [2, 3, 6, 7, 8]],
    [2, "gt", "2", [2, 6, 8]], [2, "ge", "2", [1, 2, 6, 8]],
    [2, "lt", "+2.", [3, 7]], [2, "le", "2", [1, 3, 7]],
    [2, "contains", "2", [1, 6]], [2, "missing", undefined, [4, 5]],
    [2, "present", undefined, [1, 2, 3, 6, 7, 8]],
    [3, "contains", "a.*", [3]], [3, "eq", "alpha", [2]],
    [3, "lt", "B", [1, 3, 4, 7]], [3, "eq", "", [4]],
    [3, "contains", undefined, [1, 2, 3, 4, 6, 7, 8]], [3, "missing", "", [5]],
    [3, "eq", "🙂".repeat(256), []],
  ];
  const [, range, ...answers] = run(
    execute('x <- data.frame(id=1:8, n=c(2,10,-1,NA,NaN,2.5,0,Inf), ' +
      'label=c("Alpha","alpha","A.*","",NA,"B2","2","NaN"))'),
    { ...request, filters: [
      { column: 2, op: "ge", value: "2" },
      { column: 2, op: "lt", value: "10" },
      { column: 3, op: "contains", value: "b" },
    ] },
    ...cases.map(([column, op, value]) => ({ ...request, filters: [{ column, op, value }] })),
  );
  assert.deepEqual(range.table.rows, [["6"]]);
  answers.forEach((reply, i) => {
    assert.ok(reply.ok, reply.error);
    assert.deepEqual(reply.table.rows.flat().map(Number), cases[i][3], JSON.stringify(cases[i]));
  });
});

test("OR groups are parenthesized before a later AND", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "demo", columnLimit: 1, limit: 120 };
  const orGroup = [
    { column: 2, op: "eq", value: "A", group: 1 },
    { column: 3, op: "missing", group: 1, or: true },
  ];
  const withID = [...orGroup, { column: 1, op: "le", value: "12" }];
  const flatOr = [
    { column: 2, op: "eq", value: "A" },
    { column: 3, op: "missing", or: true },
    { column: 1, op: "le", value: "12" },
  ];
  const inside = [
    { column: 2, op: "eq", value: "A", group: 1 },
    { column: 3, op: "missing", group: 1, or: true },
    { column: 1, op: "le", value: "12", group: 1, or: true },
  ];
  const [, grouped, narrowed, ungrouped, widened, rejected] = run(
    execute('demo <- data.frame(id=1:120, group=rep(c("A","B","C"), 40), "净 额"=rep(c(10, NA, 30, 10), 30), check.names=FALSE, stringsAsFactors=FALSE)'),
    { ...page, filters: orGroup },
    { ...page, filters: withID },
    { ...page, filters: flatOr },
    { ...page, filters: inside },
    { ...page, filters: [
      { column: 2, op: "eq", value: "A", group: 1 },
      { column: 1, op: "le", value: "12" },
      { column: 3, op: "missing", group: 1, or: true },
    ] },
  );
  assert.equal(grouped.table.total, 60);
  assert.equal(narrowed.table.total, 6);
  assert.deepEqual(narrowed.table.rows.flat().map(Number), [1, 2, 4, 6, 7, 10]);
  assert.equal(ungrouped.table.total, 42);
  assert.equal(widened.table.total, 66);
  assert.equal(rejected.ok, false);
});

test("columnValues scans matching rows, preserves full text and leaves previews and sort indices alone", t => {
  const { run } = fixture(t);
  const options = { op: "columnValues", name: "x", valueColumn: 3 };
  const sorted = { op: "table", name: "x", columnLimit: 1, sortColumn: 2, limit: 1 };
  const [setup, first, values, search, none, preview, expired, second, set, backup] = run(
    execute(observedTable('data.frame(id=1:8, key=8:1, text=c("X","",NA,"a.*","A.*","X","a.*","b"))') +
      'View(data.frame(id=1:2, key=1:2, text=c("saved",NA)), "x")'),
    sorted, options,
    { ...options, valueSearch: "A.*", query: "a", filters: [{ column: 1, op: "between", value: "4", upper: "5" }] },
    { ...options, valueSearch: "absent" },
    { ...options, previewID: "1" },
    { ...options, previewID: "expired" },
    { ...sorted, offset: 1 },
    { ...sorted, limit: 8, filters: [{ column: 3, op: "in", values: ["", "a.*"] }] },
    { ...sorted, previewID: "1" },
  );
  assert.ok(setup.ok, setup.error);
  assert.equal(first.output, "read 2\n");
  assert.deepEqual(values.values, ["X", "", "a.*", "A.*", "b"]);
  assert.equal(values.moreValues, false);
  assert.deepEqual(search.values, ["a.*", "A.*"]);
  assert.deepEqual(none.values, []);
  assert.deepEqual(preview.values, ["saved"]);
  assert.match(expired.error, /expired/);
  assert.equal(second.output, "");
  assert.deepEqual(second.table.rows, [["7"]]);
  assert.deepEqual(set.table.rows, [["7"], ["4"], ["2"]]);
  assert.deepEqual(backup.table.rows, [["1"]]);
});

test("columnValues caps distinct valid choices, scans beyond one block and never truncates a value", t => {
  const { run } = fixture(t);
  const options = { op: "columnValues", name: "x", valueColumn: 1 };
  const [setup, ids, invalid, exact, last, number, selection, matrix] = run(
    execute(`
      x <- data.frame(id=1:10000, text=c("bad\\nline", strrep("🙂",257), strrep("🙂",256),
                       rep("same",9996), "tail"), n=rep(c(NA,NaN,Inf,3.5), 2500))
      m <- matrix(c(1,2,1,3),nrow=2)`),
    options, { ...options, valueColumn: 2 },
    { ...options, filters: [{ column: 1, op: "le", value: "100" }] },
    { ...options, valueColumn: 2, valueSearch: "TAil" },
    { ...options, valueColumn: 3 },
    { ...options, filters: [{ column: 2, op: "in", values: ["tail", "🙂".repeat(256)] }] },
    { ...options, name: "m", valueColumn: 2 });
  assert.ok(setup.ok, setup.error);
  assert.equal(ids.values.length, 100);
  assert.equal(ids.moreValues, true);
  assert.deepEqual(invalid.values, ["🙂".repeat(256), "same", "tail"]);
  assert.equal(invalid.moreValues, true);
  assert.deepEqual(exact.values, ids.values);
  assert.equal(exact.moreValues, false);
  assert.deepEqual(last.values, ["tail"]);
  assert.equal(last.moreValues, false);
  assert.deepEqual(number.values, ["Inf", "3.5"]);
  assert.deepEqual(selection.values, ["3", "10000"]);
  assert.deepEqual(matrix.values, ["1", "3"]);
});

test("set, literal and closed interval filters handle missing values and typed cells consistently", t => {
  const { run } = fixture(t);
  const request = { op: "table", name: "x", columnLimit: 1 };
  const cases = [
    [{ column: 2, op: "not_in", values: ["alpha", ""] }, [1, 3, 6]],
    [{ column: 2, op: "starts", value: "AL" }, [1, 2, 3]],
    [{ column: 2, op: "ends", value: ".*" }, [3, 6]],
    [{ column: 2, op: "not_contains", value: "a.*" }, [1, 2, 4]],
    [{ column: 2, op: "between", value: "ALPHA", upper: "Alpha" }, [1, 3]],
    [{ column: 3, op: "between", value: "2e0", upper: "10" }, [1, 2]],
    [{ column: 3, op: "not_in", values: ["2", "Inf"] }, [2, 3]],
    [{ column: 4, op: "between", value: "2026-04-02", upper: "2026-04-03" }, [2, 3]],
    [{ column: 5, op: "in", values: ["2026-04-01 00:00:00"] }, [1]],
    [{ column: 6, op: "in", values: ["FALSE"] }, [2, 5]],
    [{ column: 7, op: "eq", value: "01:00:00.5" }, [3]],
    [{ column: 7, op: "in", values: ["01:00:00.5"] }, [3]],
    [{ column: 7, op: "between", value: "00:01:00", upper: "02:00:00" }, [2, 3]],
    [{ column: 8, op: "between", value: "2", upper: "3" }, [2, 3]],
  ];
  const [, day, time, flag, clock, ...answers] = run(
    execute(`x <- data.frame(id=1:6, f=factor(c("Alpha","alpha","ALpha.*","",NA,"a.*")),
      n=c(2,10,-1,NA,NaN,Inf), day=as.Date("2026-04-01")+0:5,
      seen=as.POSIXct("2026-04-01",tz="UTC")+0:5, flag=rep(c(TRUE,FALSE,NA),2))
      x$clock <- structure(c(0,60,3600.5,NA,59,86399), units="secs", class=c("hms","difftime"))
      x$raw <- structure(1:6, format.sas="DATE9.")`),
    ...[4,5,6,7].map(valueColumn => ({ op: "columnValues", name: "x", valueColumn })),
    ...cases.map(([filter]) => ({ ...request, filters: [filter] })),
  );
  assert.equal(day.values[0], "2026-04-01");
  assert.equal(time.values[0], "2026-04-01 00:00:00");
  assert.deepEqual(flag.values, ["TRUE", "FALSE"]);
  assert.deepEqual(clock.values, ["00:00:00", "00:01:00", "01:00:00.5", "00:00:59", "23:59:59"]);
  for (const [i, answer] of answers.entries()) {
    assert.ok(answer.ok, answer.error);
    assert.deepEqual(answer.table.rows.flat().map(Number), cases[i][1], JSON.stringify(cases[i][0]));
  }
});

test("hms range comparisons use signed seconds even across midnight and three-digit hours", t => {
  const { run } = fixture(t);
  const between = (value, upper) => ({ op: "table", name: "x", columnLimit: 1,
    filters: [{ column: 2, op: "between", value, upper }] });
  const [, day, negative, multi, values, invalid] = run(
    execute('x <- data.frame(id=1:7); x$elapsed <- structure(c(0,86399,86400,360000,-1,-7200,-360000), ' +
      'class=c("hms","difftime"), units="secs")'),
    between("00:00:00", "23:59:59"), between("-100:00:00", "-02:00:00"),
    between("24:00:00", "100:00:00"), { op: "columnValues", name: "x", valueColumn: 2 },
    between("00:00:00", "23:60:00"));
  assert.deepEqual(day.table.rows, [["1"], ["2"]]);
  assert.deepEqual(negative.table.rows, [["6"], ["7"]]);
  assert.deepEqual(multi.table.rows, [["3"], ["4"]]);
  assert.deepEqual(values.values, ["00:00:00","23:59:59","24:00:00","100:00:00","-00:00:01","-02:00:00","-100:00:00"]);
  assert.equal(invalid.ok, false);
});

test("hms keeps NaN and infinities distinct while missing filters follow is.na", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x" };
  const [, full, missing, values] = run(
    execute('x <- data.frame(label=c("NaN", "", NA, "NA", "0")); ' +
      'x$time <- structure(c(NaN,NA,Inf,-Inf,0), class=c("hms","difftime"), units="secs")'),
    page, { ...page, filters: [{ column: 2, op: "missing" }] },
    { op: "columnValues", name: "x", valueColumn: 2 });
  assert.deepEqual(full.table.rows, [["NaN", "NaN"], ["", null], [null, "Inf"], ["NA", "-Inf"], ["0", "00:00:00"]]);
  assert.deepEqual(missing.table.rows, [["NaN", "NaN"], ["", null]]);
  assert.deepEqual(values.values, ["Inf", "-Inf", "00:00:00"]);
});

test("columnValues validates positions and both requests reject malformed sets and ranges", t => {
  const { run } = fixture(t);
  const options = { op: "columnValues", name: "x", valueColumn: 1 };
  const invalid = [
    { valueColumn: 0 }, { valueColumn: 2 }, { valueColumn: 1.5 }, { valueSearch: "bad\n" },
    { valueSearch: "🙂".repeat(257) },
    ...["table", "columnValues"].flatMap(op => [
      ...[undefined, [], "a", [null], [7], ["\t"], ["🙂".repeat(257)], Array(101).fill("x")].map(
        values => ({ op, filters: [{ column: 1, op: "in", values }] })),
      ...[{}, { value: "1" }, { upper: "2" }, { value: "1", upper: "2\n" }].map(
        patch => ({ op, filters: [{ column: 1, op: "between", ...patch }] })),
    ]),
  ];
  const [, ...answers] = run(execute("x <- data.frame(id=1:2)"),
    ...invalid.map(patch => ({ ...options, ...patch })), options);
  assert.deepEqual(answers.pop().values, ["1", "2"]);
  answers.forEach((answer, i) => assert.equal(answer.ok, false, JSON.stringify(invalid[i])));
});

test("malformed table options fail one request and leave later matrix pages usable", t => {
  const { run } = fixture(t);
  const table = { op: "table", name: "m", sortColumn: 1 };
  const filter = { column: 2, op: "ge", value: "2" };
  const invalid = [
    { sortColumn: 0, sortKeys: [{ column: 2 }] },
    { sortKeys: [{ column: 1 }] }, { sortKeys: [{ column: 2 }, { column: 2 }] },
    { sortKeys: [{ column: 2, descending: 1 }] }, { sortKeys: [{ column: 6 }] },
    { sortKeys: [2, 3, 4, 5].map(column => ({ column })) },
    { filters: filter }, { filters: Array(9).fill(filter) },
    ...[{ column: 0 }, { column: 6 }, { column: 1.1 }, { op: "GE" }, { op: "regex" },
      { value: 2 }, { value: "Inf" }, { value: "NaN" }, { value: "0x01" }, { value: "1e500" },
      { value: "1\n" }, { op: "contains", value: "🙂".repeat(257) }].map(
      patch => ({ filters: [{ ...filter, ...patch }] })),
  ];
  const [, ...answers] = run(
    execute("m <- matrix(1:10, nrow = 2)"),
    ...invalid.map(options => ({ ...table, ...options })),
    { ...table, descending: true, filters: Array(8).fill(filter), columnLimit: 1 },
  );
  assert.deepEqual(answers.pop().table.rows, [["2"], ["1"]]);
  answers.forEach((reply, i) => assert.equal(reply.ok, false, JSON.stringify(invalid[i])));
});

test("same-size replacement by a read operation invalidates a cached table order", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x", stableOnly: true, sortColumn: 1 };
  const [setup, first, touch, changed, next] = run(
    execute('x <- data.frame(v=c(2L,1L)); y <- data.frame(z=1:2); ' +
      'class(y) <- c("observed", "data.frame"); ' +
      'registerS3method("[[", "observed", function(x,i,...) { ' +
      'assign("x", data.frame(v=c(1L,2L)), envir=.GlobalEnv); .subset2(x,i) }, envir=baseenv())'),
    page, { op: "columnValues", name: "y", valueColumn: 1 }, page, { ...page, offset: 1 },
  );
  for (const reply of [setup, first, touch, changed, next]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(first.table.rows, [["1"], ["2"]]);
  assert.deepEqual(changed.table.rows, first.table.rows);
  assert.deepEqual(next.table.rows, [["2"]]);
});

test("large result pages reuse a sorted index up to the export limit", t => {
  const { run } = fixture(t, "", { timeout: 60000 });
  const page = { op: "table", name: "x", stableOnly: true, sortColumn: 2, columnLimit: 1, limit: 1 };
  const [setup, first, next] = run(
    execute(observedTable("data.frame(id=seq_len(10000000L),k=10000000L:1L)")),
    page, { ...page, offset: 9999999 },
  );
  for (const reply of [setup, first, next]) assert.ok(reply.ok, reply.error);
  assert.equal(first.output, "read 2\n");
  assert.deepEqual(first.table.rows, [["10000000"]]);
  assert.deepEqual(next.table.rows, [["1"]]);
  assert.equal(next.output, "");
});

test("polling a background job preserves the foreground sort index", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  writeFileSync(join(project, "empty.R"), "invisible(TRUE)\n");
  const session = open();
  const send = request => session.send(request);
  try {
    const setup = await send(execute(observedTable("data.frame(id=1:3, k=3:1)")));
    assert.ok(setup.ok, setup.error);
    const started = await send({ op: "jobStart", path: "empty.R" });
    assert.ok(started.ok, started.error);
    const page = { op: "table", name: "x", stableOnly: true, sortColumn: 2, columnLimit: 1, limit: 1 };
    const first = await send(page);
    assert.ok(first.ok, first.error);
    assert.equal(first.output, "read 2\n");
    const status = await send({ op: "jobStatus", job: started.job.id });
    assert.ok(status.ok, status.error);
    const next = await send({ ...page, offset: 1 });
    assert.ok(next.ok, next.error);
    assert.deepEqual(next.table.rows, [["2"]]);
    assert.equal(next.output, "");
    assert.equal((await settleJob(send, status.job)).state, "finished");
  } finally {
    await session.stop();
  }
});

test("a task callback can change an S3 sort key without replacing the table", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x", stableOnly: true, sortColumn: 2, limit: 1 };
  const [setup, first, touch, changed] = run(
    execute([
      'x <- data.frame(id=1:3,k=1:3); class(x) <- c("external_key","data.frame")',
      'sortkey <- 1:3; y <- x; class(y) <- c("trigger","data.frame")',
      'registerS3method("[[", "external_key", function(x,i,...) {',
      '  if(i==2L) get("sortkey",.GlobalEnv) else .subset2(x,i)',
      '}, envir=baseenv())',
      'registerS3method("[[", "trigger", function(x,i,...) {',
      '  assign("sortkey",3:1,envir=.GlobalEnv); .subset2(x,i)',
      '}, envir=baseenv())',
      'invisible(addTaskCallback(function(...) TRUE))',
    ].join("\n")),
    page, { op: "columnValues", name: "y", valueColumn: 1 }, page,
  );
  for (const reply of [setup, first, touch, changed]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(first.table.rows, [["1", "1"]]);
  assert.deepEqual(changed.table.rows, [["3", "1"]]);
});

test("only consecutive stable export windows share the same table revision", t => {
  const { run } = fixture(t);
  const window = { op: "table", name: "x", stableOnly: true, exportWindow: true, columnLimit: 1 };
  const [setup, first, other, changedByRead, changed, next, normal, again, unsafe, read] = run(
    execute([
      'x <- data.frame(id=c("alice","bob"), mid=0L, result=c("A","B"))',
      'y <- x; class(y) <- c("trigger","data.frame")',
      'registerS3method("[[", "trigger", function(x,i,...) {',
      '  assign("x",data.frame(id=c("bob","alice"),mid=0L,result=c("B","A")),envir=.GlobalEnv)',
      '  .subset2(x,i)',
      '}, envir=baseenv())',
      'reads <- 0L; makeActiveBinding("active",function(){ reads <<- reads+1L; x },.GlobalEnv)',
    ].join("\n")),
    window, { ...window, columnOffset: 1 },
    { op: "columnValues", name: "y", valueColumn: 1 },
    { ...window, columnOffset: 2 }, { ...window, offset: 1 },
    { ...window, exportWindow: false }, window,
    { ...window, name: "active", stableOnly: false }, execute("cat(reads)"),
  );
  for (const r of [setup, first, other, changedByRead, changed, next, normal, again, read]) assert.ok(r.ok, r.error);
  assert.ok(first.table.exportRevision);
  assert.equal(first.table.exportRevision, other.table.exportRevision);
  assert.notEqual(changed.table.exportRevision, first.table.exportRevision);
  assert.equal(changed.table.exportRevision, next.table.exportRevision);
  assert.equal(normal.table.exportRevision, undefined);
  assert.notEqual(again.table.exportRevision, next.table.exportRevision);
  assert.equal(unsafe.ok, false);
  assert.equal(read.output, "0");
});

test("an export captures external S3 columns once even if its sort key changes between windows", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x", sortColumn: 2, stableOnly: true,
    exportWindow: true, limit: 2, columnLimit: 3 };
  const [setup, first, second, fresh] = run(
    execute([
      'x <- data.frame(id=1:4,k=1:4,val=1:4); class(x) <- c("dynamic","data.frame")',
      'sortkey <- 1:4; value <- 11:14',
      'registerS3method("[[", "dynamic", function(x,i,...) {',
      '  if(i==2L) return(get("sortkey",.GlobalEnv))',
      '  if(i==3L) {',
      '    out <- get("value",.GlobalEnv)',
      '    assign("sortkey",4:1,.GlobalEnv); assign("value",14:11,.GlobalEnv); return(out)',
      '  }',
      '  .subset2(x,i)',
      '}, envir=baseenv())',
      'invisible(addTaskCallback(function(...) TRUE))',
    ].join("\n")),
    { ...page, exportStart: true }, { ...page, offset: 2 }, { ...page, exportStart: true },
  );
  for (const r of [setup, first, second, fresh]) assert.ok(r.ok, r.error);
  assert.deepEqual(first.table.sourceRows, [1,2]);
  assert.deepEqual(second.table.sourceRows, [3,4]);
  assert.deepEqual(second.table.rows, [["3","3","13"],["4","4","14"]]);
  assert.equal(first.table.exportRevision, second.table.exportRevision);
  assert.notEqual(first.table.exportRevision, fresh.table.exportRevision);
  assert.deepEqual(fresh.table.sourceRows, [4,3]);
});

test("export revisions preserve table labels and keep dynamic column values aligned", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x", stableOnly: true, exportWindow: true, limit: 2 };
  const [setup, first, second, labeled] = run(
    execute([
      'x <- data.frame(id=1:4,k=1:4); class(x$k) <- "dynamic_column"; sortkey <- 11:14',
      'registerS3method("[", "dynamic_column", function(x,i,...) {',
      '  key <- get("sortkey",.GlobalEnv); assign("sortkey",14:11,.GlobalEnv); key[i]',
      '}, envir=baseenv())',
      'y <- data.frame(id=1:2,val=4:5); class(y) <- c("tbl_df","tbl","data.frame")',
      'attr(y, "variable.labels") <- c("Identifier","指标")',
      'invisible(addTaskCallback(function(...) TRUE))',
    ].join("\n")),
    { ...page, exportStart: true }, { ...page, offset: 2 }, { ...page, name: "y", exportStart: true },
  );
  for (const r of [setup, first, second, labeled]) assert.ok(r.ok, r.error);
  assert.deepEqual(first.table.rows, [["1","11"],["2","12"]]);
  assert.deepEqual(second.table.rows, [["3","13"],["4","14"]]);
  assert.equal(first.table.exportRevision, second.table.exportRevision);
  assert.deepEqual(labeled.table.columns.map(c => c.label), ["Identifier", "指标"]);
});

test("a stateful S3 column without task callbacks stays fixed across export windows", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x", stableOnly: true, exportWindow: true, limit: 2,
    columnOffset: 1, columnLimit: 1 };
  const [setup, first, middle, last] = run(
    execute([
      'stopifnot(!length(getTaskCallbackNames()))',
      'x <- data.frame(id=1:6, source=1:6); class(x$source) <- "localstep"',
      'registerS3method("[", "localstep", local({',
      '  calls <- 0L',
      '  function(x, i, ...) { calls <<- calls + 1L; unclass(x)[i] + 100L * calls }',
      '}), envir=baseenv())',
    ].join("\n")),
    { ...page, exportStart: true }, { ...page, offset: 2 }, { ...page, offset: 4 },
  );
  for (const r of [setup, first, middle, last]) assert.ok(r.ok, r.error);
  assert.equal(first.table.exportRevision, middle.table.exportRevision);
  assert.equal(first.table.exportRevision, last.table.exportRevision);
  assert.deepEqual([first, middle, last].flatMap(r => r.table.rows.flat()),
    ["101", "102", "103", "104", "105", "106"]);
});

test("retrying a large export retains its first S3 sort order until explicit release", t => {
  const {run} = fixture(t);
  const page = {op:"table", name:"x", sortColumn:2, limit:50,
    stableOnly:true, exportWindow:true, columnLimit:3};
  const [setup, first, large, retry, end, released, fresh] = run(
    execute([
      'x <- data.frame(id=1:100,k=1:100,dc=rep(c("",strrep("a",180000L)),each=50L))',
      'class(x$k) <- "external_key"; sortkey <- 1:100',
      'registerS3method("xtfrm","external_key",function(x) {',
      '  k <- get("sortkey",.GlobalEnv); assign("sortkey",c(1:50,100:51),.GlobalEnv); k',
      '},envir=baseenv())',
      'invisible(addTaskCallback(function(...) TRUE))',
    ].join("\n")),
    {...page,exportStart:true}, {...page,offset:50},
    {...page,offset:50,limit:25,columnLimit:1}, {...page,offset:75,limit:25,columnLimit:1},
    {op:"releaseTableExport"}, {...page,offset:50,limit:1,columnLimit:1},
  );
  for (const r of [setup,first,retry,end,released,fresh]) assert.ok(r.ok,r.error);
  assert.equal(large.ok, false);
  assert.match(large.error, /8 MiB/);
  assert.equal(retry.table.exportRevision,first.table.exportRevision);
  assert.equal(end.table.exportRevision,first.table.exportRevision);
  assert.deepEqual([first,retry,end].flatMap(r => r.table.sourceRows),Array.from({length:100},(_,i) => i+1));
  assert.notEqual(fresh.table.exportRevision, first.table.exportRevision);
  assert.deepEqual(fresh.table.sourceRows,[100]);
});

test("page changes reuse the index, while refresh, other operations and preview changes invalidate it", t => {
  const { run } = fixture(t);
  const table = { op: "table", name: "x", sortColumn: 2, columnLimit: 1, limit: 1,
    filters: [{ column: 3, op: "present" }] };
  const [view, first, next, refresh, , reset, preview, global, , changed] = run(
    execute(observedTable("data.frame(id=1:3,k=3:1,p=1)") +
      'View(data.frame(id=1:3,k=1:3,p=1),"x")'),
    table,
    { ...table, offset: 1, limit: 2 },
    { ...table, refresh: true },
    { op: "objects" },
    table,
    { ...table, previewID: "1" },
    table,
    execute("x$k <- 1:3"),
    table,
  );
  assert.ok(view.ok, view.error);
  for (const reply of [first, refresh, reset, global, changed]) {
    assert.ok(reply.ok, reply.error);
    assert.match(reply.output, /read 2/);
    assert.match(reply.output, /read 3/);
  }
  assert.equal(next.output, "");
  assert.deepEqual(next.table.rows, [["2"], ["1"]]);
  assert.deepEqual(preview.table.rows, [["1"]]);
  assert.deepEqual(global.table.rows, [["3"]]);
  assert.deepEqual(changed.table.rows, [["1"]]);
});

test("View pins active bindings before a getter can change or replace the named source", t => {
  const { run } = fixture(t);
  const pinned = { op: "table", name: "live", previewID: "1", stableOnly: true, limit: 1 };
  const [view, middle, end, first, count, fresh, pinnedAgain, replaced, back, current, reads] = run(
    execute('reads <- 0L; makeActiveBinding("live", function() { reads <<- reads + 1L; ' +
      'data.frame(id=1:301, generation=reads) }, .GlobalEnv); View(live)'),
    { ...pinned, offset: 150 }, { ...pinned, offset: 300 }, pinned,
    execute("print(reads)"),
    { op: "table", name: "live", limit: 1 },
    { ...pinned, offset: 150 },
    execute('replaced <- 0L; makeActiveBinding("changing", function() { replaced <<- replaced + 1L; ' +
      'rm("changing", envir=.GlobalEnv); assign("changing", data.frame(id=501:801), envir=.GlobalEnv); ' +
      'data.frame(id=1:301) }, .GlobalEnv); View(changing)'),
    { ...pinned, name: "changing", previewID: "8", offset: 150 },
    { op: "table", name: "changing", offset: 150, limit: 1, stableOnly: true },
    execute("print(replaced)"),
  );
  for (const reply of [view, middle, end, first, pinnedAgain]) {
    assert.ok(reply.ok, reply.error);
    assert.equal(reply.table.previewID, String(view.id));
  }
  assert.equal(view.table.name, "live");
  assert.deepEqual(middle.table.rows, [["151", "1"]]);
  assert.deepEqual(end.table.rows, [["301", "1"]]);
  assert.deepEqual(first.table.rows, [["1", "1"]]);
  assert.match(count.output, /\[1\] 1\b/);
  assert.deepEqual(fresh.table.rows, [["1", "2"]]);
  assert.deepEqual(pinnedAgain.table.rows, middle.table.rows);
  assert.equal(replaced.table.previewID, String(replaced.id));
  assert.deepEqual(back.table.rows, [["151"]]);
  assert.deepEqual(current.table.rows, [["651"]]);
  assert.match(reads.output, /\[1\] 1\b/);
});

for (const baseLibraries of [false, true]) {
  test("stable table pages reject active and delayed bindings without evaluation" +
    (baseLibraries ? " with only base libraries" : ""), t => {
    const { run } = fixture(t, "", { baseLibraries });
    const request = { op: "table", stableOnly: true, offset: 1, limit: 1 };
    const [setup, active, lazy, malformed, ordinary, count] = run(
      execute('reads <- 0L; ordinary <- data.frame(id=1:3); ' +
        'makeActiveBinding("live", function() { reads <<- reads+1L; ordinary }, .GlobalEnv); ' +
        'delayedAssign("deferred", { reads <- reads+1L; ordinary })'),
      { ...request, name: "live" }, { ...request, name: "deferred" },
      { ...request, name: "live", stableOnly: "true" }, { ...request, name: "ordinary" },
      execute("print(reads)"),
    );
    assert.ok(setup.ok, setup.error);
    for (const reply of [active, lazy]) {
      assert.equal(reply.ok, false);
      assert.match(reply.error, /Evaluate this binding first/);
      assert.equal(reply.table, undefined);
    }
    assert.match(malformed.error, /boolean/);
    assert.deepEqual(ordinary.table.rows, [["2"]]);
    assert.match(count.output, /\[1\] 0\b/);
  });
}

test("active bindings can change data between page requests without changing shape", t => {
  const { run } = fixture(t);
  const request = { op: "table", name: "live", sortColumn: 2, columnLimit: 1 };
  const [setup, first, second] = run(
    execute('makeActiveBinding("live", local({ i <- 0L; function() { ' +
      'i <<- i + 1L; data.frame(id=1:2, k=if (i %% 2L) 2:1 else 1:2) } }), .GlobalEnv)'),
    request, request,
  );
  assert.ok(setup.ok, setup.error);
  assert.deepEqual(first.table.rows, [["2"], ["1"]]);
  assert.deepEqual(second.table.rows, [["1"], ["2"]]);
});

test("plain and failed reads of an active binding cannot leave another table's stale index", t => {
  const { run } = fixture(t);
  const filtered = { op: "table", name: "x", filters: [{ column: 1, op: "eq", value: "1" }] };
  const [setup, before, live, afterLive, failed, afterFailure] = run(
    execute('x <- data.frame(a = 1:3); ' +
      'makeActiveBinding("live", function() { x <<- data.frame(a = 3:1); data.frame(b = 1:2) }, .GlobalEnv); ' +
      'makeActiveBinding("broken", function() { x <<- data.frame(a = 1:3); stop("read failed") }, .GlobalEnv)'),
    filtered, { op: "table", name: "live" }, filtered, { op: "table", name: "broken" }, filtered,
  );
  assert.ok(setup.ok, setup.error);
  assert.deepEqual(live.table.rows, [["1"], ["2"]]);
  assert.equal(failed.error, "read failed");
  for (const reply of [before, afterLive, afterFailure]) {
    assert.deepEqual(reply.table.rows, [["1"]]);
  }
});

test("only consecutive successful pages with the same rules may reuse a hidden sort key", t => {
  const { run } = fixture(t);
  const page = { op: "table", name: "x", sortColumn: 2, columnLimit: 1, limit: 1 };
  const transitions = [
    [{ op: "table", name: "x", columnLimit: 1 }, true],
    [{ op: "table", name: "y" }, true],
    [{ ...page, previewID: "expired" }, false],
    [{ ...page, refresh: "yes" }, false],
    [{ ...page, sortColumn: 300 }, false],
    [{ ...page, columnLimit: 251, limit: 100 }, false],
    [{ op: "table", name: "missing" }, false],
  ];
  const [setup, first, ...answers] = run(
    execute(observedTable("as.data.frame(matrix(1:25100, nrow=100))") + "y <- data.frame(b=1:2)"),
    page,
    ...transitions.flatMap(([interruption]) => [interruption, page, { ...page, offset: 1 }]),
  );
  assert.ok(setup.ok, setup.error);
  assert.equal(first.output, "read 2\n");
  transitions.forEach(([interruption, ok], i) => {
    const [transition, rebuilt, cached] = answers.slice(3 * i, 3 * i + 3);
    assert.equal(transition.ok, ok, JSON.stringify(interruption));
    assert.equal(rebuilt.output, "read 2\n", JSON.stringify(interruption));
    assert.equal(cached.output, "");
    assert.deepEqual(cached.table.rows, [["2"]]);
  });
});

test("wide pages retain row order and enforce the cell budget before serialization", t => {
  const { run } = fixture(t);
  const request = { op: "table", name: "wide", columnLimit: 250 };
  const [, max, oversized, edge] = run(
    execute("wide <- matrix(1:25100, nrow=100)"),
    request, { ...request, columnLimit: 251 }, { ...request, columnOffset: 251, limit: 2 },
  );
  assert.equal(max.table.rows.length, 100);
  assert.equal(max.table.rows[0].length, 250);
  assert.equal(max.table.rows[99][249], "25000");
  assert.equal(oversized.ok, false);
  assert.deepEqual(edge.table.rows, [[], []]);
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

test("htmlwidget batches retain earlier View and visible values only within a request", t => {
  const { run, output } = fixture(t);
  const [three, pair, failed, one, idle, long] = run(
    execute('make <- function(i) DT::datatable(data.frame(key = paste0("batch-", i, "-end"))); a <- make(1); View(a); make(2); View(make(3))'),
    execute("View(a); a"),
    execute('View(a); View(make(2)); stop("failed after View")'),
    { op: "widget", name: "a" },
    execute("invisible(a)"),
    // Keep a real htmlwidgets save path without copying 28 DT dependency trees.
    execute('for (i in 1:28) View(htmlwidgets::createWidget("openide", list(key=paste0("batch-", i, "-end")), package="htmlwidgets"))'),
  );
  const seen = new Set();
  function check(reply, ids) {
    if (ids.length <= 1) assert.equal(reply.previousWidgets, undefined);
    else assert.ok(Array.isArray(reply.previousWidgets));
    const paths = [...(reply.previousWidgets ?? []), ...(reply.widget ? [reply.widget] : [])];
    assert.equal(paths.length, ids.length);
    paths.forEach((path, i) => {
      assert.ok(!relative(output, path).startsWith(".."));
      assert.equal(seen.has(path), false);
      seen.add(path);
      assert.ok(readFileSync(path, "utf8").includes("batch-" + ids[i] + "-end"));
    });
  }
  check(three, [1, 2, 3]);
  check(pair, [1, 1]);
  assert.equal(failed.ok, false);
  assert.match(failed.error, /failed after View/);
  check(failed, [1, 2]);
  check(one, [1]);
  check(idle, []);
  check(long, Array.from({ length: 25 }, (_, i) => i + 4));
});

test("PNG history, incremental drawing and htmlwidgets stay in session storage", t => {
  const { run, output } = fixture(t);
  const [plots, update, idle, widget, second] = run(
    execute("par(las = 1); plot(1:4); plot(2:5)"),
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
  const [first, install, next, listed, update, current, remove] = run(
    repository("1.0"), { op: "install", name: pkg },
    repository("1.1"), { op: "packages", checkUpdates: true },
    { op: "update", name: pkg }, { op: "packages", checkUpdates: true },
    { op: "remove", name: pkg },
  );
  for (const reply of [first, install, next, listed, update, current, remove]) assert.ok(reply.ok, reply.error);
  assert.equal(install.packages.find(p => p.name === pkg).version, "1.0");
  assert.deepEqual(listed.updates, [{ name: pkg, version: "1.0", available: "1.1", loaded: false }]);
  assert.equal(update.packages.find(p => p.name === pkg).version, "1.1");
  assert.deepEqual(current.updates, []);
  assert.ok(!remove.packages.some(p => p.name === pkg));
});

test("package index reports newer installed packages and reuses that index time offline", t => {
  const { run } = fixture(t);
  const absent = 'options(repos = c(CRAN = paste0("file://", normalizePath(getwd(), winslash = "/"), "/absent")))';
  const [configured, offline, plain, ignored, invalid, badMirror] = run(
    execute(absent),
    { op: "packages", checkUpdates: true },
    { op: "packages" },
    { op: "packages", repositories: ["http://example.invalid"] },
    { op: "packages", checkUpdates: "yes" },
    { op: "packages", checkUpdates: true, repositories: ["http://example.invalid"] },
  );
  assert.ok(configured.ok, configured.error);
  assert.ok(offline.ok, offline.error);
  assert.match(offline.packageIndexError, /Cannot read the package index/);
  assert.equal(offline.packageIndexTime, undefined);
  assert.equal(offline.packageIndexStale, undefined);
  assert.equal(offline.updates, undefined);
  assert.ok(Array.isArray(offline.packages));
  assert.equal(plain.updates, undefined);
  assert.equal(plain.packageIndexError, undefined);
  assert.ok(ignored.ok, ignored.error);
  assert.equal(ignored.updates, undefined);
  assert.equal(ignored.packageIndexError, undefined);
  assert.match(invalid.error, /Expected a boolean/);
  assert.match(badMirror.error, /HTTPS package repositories/);

  const stamp = "2023-11-14T22:13:20Z";
  const repo = 'paste0("file://", normalizePath(file.path(getwd(), "repo"), winslash = "/"))';
  const useRepo = 'options(pkgType = "source", repos = c(CRAN = ' + repo + "))";
  const setup = [
    "write_pkg <- function(name, version) {",
    '  meta <- file.path(Sys.getenv("R_LIBS_USER"), name, "Meta")',
    "  dir.create(meta, recursive = TRUE, showWarnings = FALSE)",
    "  desc <- c(Package = name, Version = version, Title = \"Index test\",",
    // installed.packages() rejects corrupt metadata when either Built field is missing.
    '            Description = "Offline index.", License = "MIT", Built = paste("R", getRversion()))',
    '  saveRDS(list(DESCRIPTION = desc, Built = list(R = getRversion())), file.path(meta, "package.rds"))',
    "}",
    'write_pkg("sessionExample", "1.0")',
    'write_pkg("sessionCurrent", "1.1")',
    'repo <- file.path(getwd(), "repo", "src", "contrib")',
    "dir.create(repo, recursive = TRUE, showWarnings = FALSE)",
    'index <- file.path(repo, "PACKAGES")',
    'writeLines(c("Package: sessionExample", "Version: 1.1", "",',
    '  "Package: sessionCurrent", "Version: 1.1", "",',
    '  "Package: sessionAbsent", "Version: 9.9", ""), index)',
    'Sys.setFileTime(index, as.POSIXct("2023-11-14 22:13:20", tz = "UTC"))',
    useRepo,
  ].join("\n");
  const bump = [
    'meta <- file.path(Sys.getenv("R_LIBS_USER"), "sessionExample", "Meta", "package.rds")',
    "record <- readRDS(meta)",
    'record$DESCRIPTION["Version"] <- "1.1"',
    "saveRDS(record, meta)",
  ].join("\n");
  const [prepared, idle, listed, , stale, , current, , recovered] = run(
    execute(setup),
    { op: "packages" },
    { op: "packages", checkUpdates: true },
    execute(absent),
    { op: "packages", checkUpdates: true },
    execute(bump),
    { op: "packages", checkUpdates: true },
    execute(useRepo),
    { op: "packages", checkUpdates: true },
  );
  for (const reply of [prepared, idle, listed, stale, current, recovered]) assert.ok(reply.ok, reply.error);
  assert.equal(idle.updates, undefined);
  assert.equal(idle.packageIndexTime, undefined);
  assert.equal(idle.packages.find(pkg => pkg.name === "sessionExample").version, "1.0");
  const newer = { name: "sessionExample", version: "1.0", available: "1.1", loaded: false };
  assert.deepEqual(listed.updates, [newer]);
  assert.equal(listed.packageIndexTime, stamp);
  assert.equal(listed.packageIndexStale, undefined);
  assert.equal(listed.packageIndexError, undefined);
  assert.equal(listed.packages.find(pkg => pkg.name === "sessionCurrent").version, "1.1");
  assert.ok(!listed.updates.some(pkg => pkg.name === "sessionCurrent" || pkg.name === "sessionAbsent"));
  assert.equal(stale.packageIndexTime, stamp);
  assert.equal(stale.packageIndexStale, true);
  assert.match(stale.packageIndexError, /Cannot read the package index/);
  assert.deepEqual(stale.updates, [newer]);
  assert.equal(stale.packages.find(pkg => pkg.name === "sessionExample").version, "1.0");
  assert.deepEqual(current.updates, []);
  assert.equal(current.packageIndexStale, true);
  assert.equal(current.packageIndexTime, stamp);
  assert.equal(current.packages.find(pkg => pkg.name === "sessionExample").version, "1.1");
  assert.deepEqual(recovered.updates, []);
  assert.equal(recovered.packageIndexStale, undefined);
  assert.equal(recovered.packageIndexError, undefined);
  assert.equal(recovered.packageIndexTime, stamp);
});

test("package index accepts local file URLs and isolates corrupt serialized mirrors", t => {
  const { run, project } = fixture(t);
  const encoded = pathToFileURL(join(project, "repo with space")).href;
  const setup = [
    'catalog <- function(folder) {',
    '  dir.create(file.path(folder, "src", "contrib"), recursive = TRUE)',
    '  file.path(folder, "src", "contrib", "PACKAGES.rds")',
    '}',
    'good <- catalog("repo with space")',
    'broken <- catalog("broken")',
    'saveRDS(matrix(c("jsonlite", "9999.2"), nrow = 1L, dimnames = list(NULL, c("Package", "Version"))), good)',
    'writeLines("invalid index", broken)',
    'Sys.setFileTime(good, as.POSIXct("2023-11-14 22:13:20", tz = "UTC"))',
    'Sys.setFileTime(broken, as.POSIXct("2024-11-14 22:13:20", tz = "UTC"))',
    'local_repo <- function(path) paste0("file:", normalizePath(path, winslash = "/"))',
    'bad <- local_repo("broken")',
    'good <- local_repo("repo with space")',
    'options(pkgType = "source", repos = c(CRAN = good))',
  ].join("\n");
  const check = { op: "packages", checkUpdates: true };
  const [start, short, escaped, standard, mixed, partial, down, offline] = run(
    execute(setup), check,
    execute("options(repos = c(CRAN = " + JSON.stringify(encoded) + "))"), check,
    execute("options(repos = c(CRAN = bad, other = good))"), check,
    execute("options(repos = c(CRAN = bad))"), check,
  );
  for (const response of [start, escaped, mixed, down]) assert.ok(response.ok, response.error);
  for (const response of [short, standard, partial]) {
    assert.ok(response.ok, response.error);
    assert.equal(response.packageIndexError, undefined);
    assert.equal(response.packageIndexStale, undefined);
    assert.equal(response.packageIndexTime, "2023-11-14T22:13:20Z");
    assert.deepEqual(response.updates.map(pkg => [pkg.name, pkg.available]), [["jsonlite", "9999.2"]]);
  }
  assert.ok(offline.ok, offline.error);
  assert.match(offline.packageIndexError, /Cannot read the package index/);
  assert.equal(offline.packageIndexStale, true);
  assert.equal(offline.packageIndexTime, partial.packageIndexTime);
  assert.deepEqual(offline.updates, partial.updates);
});

test("package index keeps the last update list on HTTP failure and accepts a working mirror", async t => {
  // Use an actual local failure response: available.packages() usually returns
  // an empty matrix and warns instead of throwing when downloads fail.
  const { createServer } = await import("node:http");
  let requests = 0;
  let serving = false;
  const mirror = createServer((request, response) => {
    requests++;
    if (serving && request.url === "/src/contrib/PACKAGES") {
      response.writeHead(200, { "Content-Type": "text/plain", Connection: "close" });
      response.end("Package: jsonlite\nVersion: 1234.5\n\n");
      return;
    }
    response.writeHead(503, { Connection: "close" });
    response.end();
  });
  await new Promise((resolve, reject) => {
    mirror.once("error", reject);
    mirror.listen(0, "127.0.0.1", resolve);
  });
  t.after(() => mirror.close());
  const { open } = fixture(t, "", { env: { NO_PROXY: "127.0.0.1", no_proxy: "127.0.0.1" } });
  const { send, stop } = open();
  try {
    const setup = await send(execute([
      'folder <- file.path(getwd(), "repo", "src", "contrib")',
      'dir.create(folder, recursive = TRUE)',
      'index <- file.path(folder, "PACKAGES.rds")',
      'saveRDS(matrix(c("jsonlite", "9999.1"), nrow = 1, dimnames = list(NULL, c("Package", "Version"))), index)',
      'Sys.setFileTime(index, as.POSIXct("2023-11-14 22:13:20", tz = "UTC"))',
      'repo <- paste0("file://", normalizePath(file.path(getwd(), "repo"), winslash = "/"))',
      'down <- "http://127.0.0.1:' + mirror.address().port + '"',
      'options(repos = c(CRAN = repo), pkgType = "source", timeout = 3L)',
    ].join("\n")));
    assert.ok(setup.ok, setup.error);
    const check = () => send({ op: "packages", checkUpdates: true });
    const local = await check();
    assert.ok(local.ok, local.error);
    assert.equal(local.packageIndexError, undefined);
    assert.equal(local.packageIndexTime, "2023-11-14T22:13:20Z");
    const jsonlite = local.packages.find(pkg => pkg.name === "jsonlite");
    // The protocol uses jsonlite without attaching its exports. The update list
    // must preserve that distinction when the repository later goes offline.
    assert.equal(jsonlite.loaded, false);
    assert.equal(jsonlite.namespaceOnly, true);
    assert.deepEqual(local.updates, [{ name: "jsonlite", version: jsonlite.version, available: "9999.1", loaded: false, namespaceOnly: true }]);
    assert.equal(requests, 0);
    assert.ok((await send(execute("options(repos = c(CRAN = down))"))).ok);
    const offline = await check();
    assert.ok(requests > 0);
    assert.ok(offline.ok, offline.error);
    assert.match(offline.packageIndexError, /Cannot read the package index/);
    assert.equal(offline.packageIndexStale, true);
    assert.equal(offline.packageIndexTime, local.packageIndexTime);
    assert.deepEqual(offline.updates, local.updates);
    const install = { op: "install", name: "sessionMissing" };
    const unavailable = await send(install);
    assert.equal(unavailable.ok, false);
    assert.match(unavailable.error, /Cannot read the package index/);
    assert.doesNotMatch(JSON.stringify([offline, unavailable]), /http:\/\/127\.0\.0\.1:/);
    assert.ok((await send(execute('options(repos = c(CRAN = down, absent = paste0(repo, "/absent"), other = repo))'))).ok);
    const partial = await check();
    assert.ok(partial.ok, partial.error);
    assert.equal(partial.packageIndexError, undefined);
    assert.equal(partial.packageIndexStale, undefined);
    assert.equal(partial.packageIndexTime, local.packageIndexTime);
    assert.deepEqual(partial.updates, local.updates);
    const absent = await send(install);
    assert.equal(absent.ok, false);
    assert.match(absent.error, /Package unavailable in the selected repositories/);
    // A readable repository may genuinely have no packages.
    assert.ok((await send(execute('options(repos = c(CRAN = repo)); saveRDS(readRDS(index)[FALSE, , drop = FALSE], index)'))).ok);
    const empty = await check();
    assert.ok(empty.ok, empty.error);
    assert.equal(empty.packageIndexError, undefined);
    assert.equal(empty.packageIndexStale, undefined);
    assert.deepEqual(empty.updates, []);

    // An explicit refresh must reach the same URL again while R's normal
    // repository cache is still fresh. A plain package list stays local.
    assert.ok((await send(execute("options(repos = c(CRAN = down))"))).ok);
    serving = true;
    const online = await check();
    assert.ok(online.ok, online.error);
    assert.equal(online.packageIndexError, undefined);
    assert.ok(online.packageIndexTime);
    assert.deepEqual(online.updates.map(pkg => [pkg.name, pkg.available]), [["jsonlite", "1234.5"]]);
    serving = false;
    const served = requests;
    assert.ok((await send({ op: "packages" })).ok);
    assert.equal(requests, served);
    const stale = await check();
    assert.ok(requests > served);
    assert.equal(stale.packageIndexStale, true);
    assert.match(stale.packageIndexError, /Cannot read the package index/);
    assert.equal(stale.packageIndexTime, online.packageIndexTime);
    assert.deepEqual(stale.updates, online.updates);
  } finally {
    await stop();
  }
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

test("renv profile from the parent environment is ignored without a project file", t => {
  const { run } = fixture(t, "", { env: { RENV_PROFILE: "other" } });
  const [shown] = run(execute('cat(Sys.getenv("RENV_PROFILE"))'));
  assert.equal(shown.ok, true, shown.error);
  assert.equal(shown.output.trim(), "");
});

test("renv profile selects its own library and lockfile", { timeout: 90000 }, t => {
  const { run, project } = fixture(t, "", { env: { RENV_PROFILE: "other" } });
  mkdirSync(join(project, "renv", "library"), { recursive: true });
  const profile = join(project, "renv", "profile");
  const marker = join(project, "renv", "library", "KEEP");
  const rootLock = join(project, "renv.lock");
  const profileLock = join(project, "renv", "profiles", "dev", "renv.lock");
  writeFileSync(profile, "dev\n");
  writeFileSync(marker, "stay\n");
  writeFileSync(join(project, ".Rprofile"), 'writeLines("ran", "profile-ran.txt")\n');

  const [init, snap] = run({ op: "renvInit" }, { op: "renvSnapshot" });
  assert.equal(init.ok, true, init.error);
  assert.equal(snap.ok, true, snap.error);
  assert.match(init.output, /[/\\]renv[/\\]profiles[/\\]dev[/\\]/);
  assert.match(snap.output, /[/\\]profiles[/\\]dev[/\\]renv\.lock/);
  assert.equal(init.output.includes("profiles/other") || init.output.includes("profiles\\other"), false);
  assert.equal(snap.output.includes("profiles/other") || snap.output.includes("profiles\\other"), false);
  assert.equal(existsSync(rootLock), false);
  assert.equal(existsSync(join(project, "renv", "library", "macos")), false);
  assert.equal(readFileSync(marker, "utf8"), "stay\n");
  assert.equal(readFileSync(profile, "utf8").trim(), "dev");
  assert.equal(existsSync(join(project, "profile-ran.txt")), false);
  const lock = JSON.parse(readFileSync(profileLock, "utf8"));
  assert.equal(typeof lock.Packages.renv.Version, "string");

  const [again, moved] = run(
    { op: "start" },
    execute('setwd(tempdir()); cat(Sys.getenv("RENV_PROFILE"), renv::paths$lockfile(), .libPaths()[[1L]], sep = "\\n")'),
  );
  assert.equal(again.ok, true, again.error);
  assert.match(again.output, /[/\\]renv[/\\]profiles[/\\]dev[/\\]/);
  assert.equal(again.output.includes("profiles/other") || again.output.includes("profiles\\other"), false);
  assert.equal(moved.ok, true, moved.error);
  const shown = moved.output.replaceAll("\r\n", "\n").replaceAll("\\", "/").trim().split("\n");
  const folder = basename(dirname(project));
  assert.equal(shown[0], "dev", moved.output);
  assert.match(shown[1], new RegExp(`${folder}/project/renv/profiles/dev/renv\\.lock$`), moved.output);
  assert.match(shown[2], new RegExp(`${folder}/project/renv/profiles/dev/`), moved.output);
  assert.equal(shown.some(line => line.includes("/profiles/other/")), false, moved.output);
  assert.equal(existsSync(rootLock), false);
  assert.equal(readFileSync(marker, "utf8"), "stay\n");
  assert.equal(existsSync(join(project, "profile-ran.txt")), false);
});

test("renv profile that leaves the project is refused", t => {
  const { run, project } = fixture(t);
  const outside = join(dirname(project), "outside-renv");
  const secret = join(dirname(project), "secret-profile");
  const profile = join(project, "renv", "profile");
  const activate = join(project, "renv", "activate.R");
  mkdirSync(join(project, "renv"));
  writeFileSync(secret, "dev\n");
  writeFileSync(join(project, ".Rprofile"), 'writeLines("ran", "profile-ran.txt")\n');
  const untouched = () => {
    assert.equal(existsSync(outside), false);
    assert.equal(existsSync(join(project, "renv.lock")), false);
    assert.equal(existsSync(join(project, "renv", "profiles")), false);
    assert.equal(existsSync(join(project, "renv", "library")), false);
    assert.equal(existsSync(join(project, "profile-ran.txt")), false);
    assert.equal(readFileSync(secret, "utf8"), "dev\n");
  };
  const refuse = (setup) => {
    setup();
    const [rejected, again] = run({ op: "renvInit" }, { op: "projectFile" });
    assert.equal(rejected.ok, false, rejected.error);
    assert.match(rejected.error, /The renv profile must/);
    assert.equal(again.ok, true, again.error);
    assert.equal(again.project.runsProjectScripts, false);
    untouched();
  };
  refuse(() => writeFileSync(profile, "../outside\n"));
  assert.equal(readFileSync(profile, "utf8"), "../outside\n");
  refuse(() => writeFileSync(profile, "dev\n../outside\n"));
  assert.equal(readFileSync(profile, "utf8"), "dev\n../outside\n");
  refuse(() => writeFileSync(profile, `${"a".repeat(33)}\n`));
  refuse(() => {
    rmSync(profile, { force: true });
    symlinkSync(secret, profile);
  });
  assert.equal(readFileSync(profile, "utf8"), "dev\n");
  refuse(() => {
    rmSync(profile, { force: true });
    mkdirSync(profile);
  });

  rmSync(profile, { recursive: true, force: true });
  writeFileSync(activate, "# stay\n");
  writeFileSync(profile, "../outside\n");
  const [started] = run({ op: "projectFile" });
  assert.equal(started.ok, true, started.error);
  assert.match(started.log, /The renv profile must/);
  assert.equal(started.project.runsProjectScripts, false);
  assert.equal(readFileSync(activate, "utf8"), "# stay\n");
  assert.equal(readFileSync(profile, "utf8"), "../outside\n");
  untouched();
});

test("renv profile rejects embedded and trailing NUL bytes without disclosing its contents", t => {
  const { run, project, diagnostics } = fixture(t);
  const renv = join(project, "renv");
  const profile = join(renv, "profile");
  mkdirSync(renv);
  writeFileSync(join(renv, "activate.R"), "# stay\n");
  for (const bytes of [Buffer.from("private-name\0private-tail\n"), Buffer.from("private-name\0\r\n")]) {
    writeFileSync(profile, bytes);
    const [started, libraries, init, state] = run(
      { op: "start", mergeConsole: true }, { op: "renvLibraries" }, { op: "renvInit" },
      execute('cat(Sys.getenv("RENV_PROFILE"))'),
    );
    const wire = JSON.stringify([started, libraries, init, state, diagnostics]);
    assert.equal(wire.includes("private-name"), false);
    assert.equal(wire.includes("private-tail"), false);
    assert.ok(started.ok, started.error);
    assert.match(started.output, /The renv profile must name one profile/);
    for (const rejected of [libraries, init]) {
      assert.equal(rejected.ok, false);
      assert.match(rejected.error, /The renv profile must name one profile/);
    }
    assert.ok(state.ok, state.error);
    assert.equal(state.output.trim(), "");
    assert.equal(existsSync(join(renv, "profiles")), false);
    assert.equal(existsSync(join(renv, "library")), false);
    assert.deepEqual(readFileSync(profile), bytes);
  }
});

test("renv external libraries are recorded without loading packages or creating missing paths", { timeout: 180000 }, t => {
  const { run, project, env } = fixture(t, "", { env: { RENV_PROFILE: "other" } });
  const root = dirname(project);
  const ext = join(root, "extlib");
  const link = join(root, "extlink");
  const missingAbs = join(root, "missing-lib");
  const evil = join(root, "evil-lib");
  const pkg = join(ext, "secretpkg");
  const settings = join(project, "renv", "settings.json");
  const ran = join(project, "external-ran.txt");
  const profileRan = join(project, "profile-ran.txt");
  mkdirSync(join(pkg, "R"), { recursive: true });
  writeFileSync(join(pkg, "DESCRIPTION"), [
    "Package: secretpkg",
    "Version: 0.0.1",
    "Title: secret-title",
    "Description: Stub external library package.",
    "License: MIT",
  ].join("\n") + "\n");
  writeFileSync(join(pkg, "NAMESPACE"), "export()\n");
  writeFileSync(join(pkg, "R", "zzz.R"), [
    ".onLoad <- function(libname, pkgname) {",
    `  writeLines("ran", ${JSON.stringify(ran)})`,
    "}",
    "",
  ].join("\n"));
  symlinkSync(ext, link);
  writeFileSync(join(project, ".Rprofile"), 'writeLines("ran", "profile-ran.txt")\n');
  const absentSecrets = () => {
    assert.equal(existsSync(ran), false);
    assert.equal(existsSync(profileRan), false);
    assert.equal(existsSync(missingAbs), false);
    assert.equal(existsSync(evil), false);
    assert.equal(existsSync(join(project, "missing-ext")), false);
    assert.equal(existsSync(join(project, "renv", "profiles", "other")), false);
  };

  const [absent] = run({ op: "renvLibraries" });
  assert.equal(absent.ok, true, absent.error);
  assert.equal(absent.output, "");
  assert.deepEqual(absent.renvLibraries, {
    path: "renv/settings.json", found: false, libraries: [],
  });
  absentSecrets();

  const body = JSON.stringify({
    "external.libraries": [ext, link, missingAbs, "missing-ext", null, { secret: "secret-entry" }],
    note: "secret-settings-value",
  }) + "\n";
  mkdirSync(join(project, "renv"), { recursive: true });
  writeFileSync(settings, body);
  const [rejected, badPath, badEnv, listed, moved, still, checked] = run(
    {
      op: "renvLibraries",
      code: `writeLines("ran", ${JSON.stringify(ran)}); secret_object <- "secret-code"`,
      run: true,
      libraries: [evil],
    },
    { op: "renvLibraries", objectPath: [1] },
    { op: "renvLibraries", environment: "package:base" },
    { op: "renvLibraries" },
    execute("setwd(tempdir()); cat('moved')"),
    { op: "renvLibraries" },
    execute(
      "norm <- normalizePath(.libPaths(), winslash='/', mustWork=FALSE); " +
      `hit <- normalizePath(${JSON.stringify(ext)}, winslash='/', mustWork=TRUE); ` +
      `miss <- normalizePath(${JSON.stringify(missingAbs)}, winslash='/', mustWork=FALSE); ` +
      `rel <- file.path(${JSON.stringify(project)}, "missing-ext"); ` +
      "cat(match(hit, norm), miss %in% norm, dir.exists(rel), " +
      '"secretpkg" %in% loadedNamespaces(), exists("secret_object", inherits=FALSE), sep="|")',
    ),
  );
  assert.equal(rejected.ok, false, rejected.error);
  assert.match(rejected.error, /not loaded from submitted code/);
  assert.equal(rejected.renvLibraries, undefined);
  assert.match(badPath.error, /object path/);
  assert.equal(badPath.renvLibraries, undefined);
  assert.match(badEnv.error, /package environment/);
  assert.equal(badEnv.renvLibraries, undefined);
  assert.equal(listed.ok, true, listed.error);
  assert.deepEqual(listed.renvLibraries, {
    path: "renv/settings.json",
    found: true,
    libraries: [
      { path: ext, status: "applied" },
      { path: link, status: "link" },
      { path: missingAbs, status: "missing" },
      { path: "missing-ext", status: "missing" },
      { status: "rejected" },
      { status: "rejected" },
    ],
  });
  assert.equal(moved.ok, true, moved.error);
  assert.equal(moved.output, "moved");
  assert.equal(still.ok, true, still.error);
  assert.deepEqual(still.renvLibraries, listed.renvLibraries);
  assert.equal(checked.ok, true, checked.error);
  assert.equal(checked.output.replaceAll("\r\n", "\n").trim(), "2|FALSE|FALSE|FALSE|FALSE", checked.output);
  assert.equal(readFileSync(settings, "utf8"), body);
  absentSecrets();
  const leaked = JSON.stringify([rejected, badPath, badEnv, listed, moved, still, checked]);
  for (const secret of ["secret-settings-value", "secret-title", "secret-entry", "secret-code", "external-ran"]) {
    assert.equal(leaked.includes(secret), false, secret);
  }

  const rootBody = JSON.stringify({
    "external.libraries": [join(root, "missing-root")],
    note: "secret-root-settings",
  }) + "\n";
  const profileBody = JSON.stringify({
    "external.libraries": [ext, "missing-profile"],
  }) + "\n";
  const profileSettings = join(project, "renv", "profiles", "dev", "renv", "settings.json");
  mkdirSync(dirname(profileSettings), { recursive: true });
  writeFileSync(join(project, "renv", "profile"), "dev\n");
  writeFileSync(settings, rootBody);
  writeFileSync(profileSettings, profileBody);
  const [profileReport, profileMoved, profileStill, profileChecked] = run(
    { op: "renvLibraries" },
    execute("setwd(tempdir()); cat('moved')"),
    { op: "renvLibraries" },
    // Keep the probe local. Global bindings are intentionally returned in
    // the object catalog, including the text of a one-element character value.
    execute(
      "local({ norm <- normalizePath(.libPaths(), winslash='/', mustWork=FALSE); " +
      `hit <- normalizePath(${JSON.stringify(ext)}, winslash='/', mustWork=TRUE); ` +
      `rootMiss <- normalizePath(${JSON.stringify(join(root, "missing-root"))}, winslash='/', mustWork=FALSE); ` +
      "cat(match(hit, norm), rootMiss %in% norm, " +
      '"secretpkg" %in% loadedNamespaces(), sep="|") })',
    ),
  );
  assert.equal(profileReport.ok, true, profileReport.error);
  assert.deepEqual(profileReport.renvLibraries, {
    path: "renv/profiles/dev/renv/settings.json",
    found: true,
    libraries: [
      { path: ext, status: "applied" },
      { path: "missing-profile", status: "missing" },
    ],
  });
  assert.equal(profileMoved.output, "moved");
  assert.deepEqual(profileStill.renvLibraries, profileReport.renvLibraries);
  assert.equal(profileChecked.output.replaceAll("\r\n", "\n").trim(), "2|FALSE|FALSE", profileChecked.output);
  assert.equal(readFileSync(settings, "utf8"), rootBody);
  assert.equal(readFileSync(profileSettings, "utf8"), profileBody);
  assert.equal(readFileSync(join(project, "renv", "profile"), "utf8"), "dev\n");
  assert.equal(existsSync(join(root, "missing-root")), false);
  assert.equal(existsSync(join(project, "missing-profile")), false);
  assert.equal(existsSync(join(project, "renv", "profiles", "other")), false);
  absentSecrets();
  const profileLeaked = JSON.stringify([profileReport, profileMoved, profileStill, profileChecked]);
  assert.equal(profileLeaked.includes("secret-root-settings"), false);
  assert.equal(profileLeaked.includes("missing-root"), false);
  assert.equal(profileLeaked.includes(join(root, "missing-root")), false);

  const outside = join(root, "outside-settings.json");
  const secretDir = join(root, "secret-link-dir");
  const ignoreFile = join(project, "renv", ".gitignore");
  const projectLibrary = join(project, "renv", "library");
  const outsideBody = JSON.stringify({
    "external.libraries": [secretDir],
    "vcs.manage.ignores": true,
    note: "secret-link-settings",
  }) + "\n";
  const startupLibraries = () => {
    const result = spawnSync("Rscript", ["--vanilla", "-e",
      "cat(paste(normalizePath(.libPaths(), winslash='/'), collapse='\n'))"],
      { cwd: project, env, encoding: "utf8", timeout: 30000 });
    assert.equal(result.status, 0, result.stderr);
    return result.stdout.replaceAll("\r\n", "\n").replace(/\n$/, "");
  };
  const showLibs = execute("cat(paste(normalizePath(.libPaths(), winslash='/'), collapse='\n'))");
  const assertLibrariesUnchanged = (reply, before) => {
    assert.equal(reply.ok, true, reply.error);
    assert.equal(reply.output.replaceAll("\r\n", "\n").replace(/\n$/, ""), before, reply.output);
    assert.equal(existsSync(projectLibrary), false);
    assert.equal(existsSync(ignoreFile), false);
    assert.equal(existsSync(secretDir), false);
  };
  writeFileSync(outside, outsideBody);
  rmSync(join(project, "renv", "profile"));
  rmSync(projectLibrary, { recursive: true, force: true });
  rmSync(ignoreFile, { force: true });
  rmSync(settings);
  symlinkSync(outside, settings);
  const beforeLink = startupLibraries();
  const [linked, linkedLibs] = run({ op: "renvLibraries" }, showLibs);
  assert.equal(linked.ok, true, linked.error);
  assert.equal(linked.renvLibraries.path, "renv/settings.json");
  assert.equal(linked.renvLibraries.found, true);
  assert.equal(linked.renvLibraries.problem, "not_file");
  assert.deepEqual(linked.renvLibraries.libraries, []);
  assert.equal(readFileSync(outside, "utf8"), outsideBody);
  assert.equal(existsSync(ran), false);
  assertLibrariesUnchanged(linkedLibs, beforeLink);
  const linkedText = JSON.stringify([linked, linkedLibs]);
  assert.equal(linkedText.includes("secret-link-settings"), false);
  assert.equal(linkedText.includes("secret-link-dir"), false);
  assert.equal(linkedText.includes("vcs.manage.ignores"), false);

  // The desktop sends a start handshake before the first library request.
  // That path must perform the same checks as a direct renvLibraries call.
  const [linkedStart, afterStart, startLibs] = run({ op: "start" }, { op: "renvLibraries" }, showLibs);
  assert.equal(linkedStart.ok, true, linkedStart.error);
  assert.deepEqual(afterStart.renvLibraries, linked.renvLibraries);
  assertLibrariesUnchanged(startLibs, beforeLink);
  assert.equal(JSON.stringify([linkedStart, afterStart]).includes("secret-link-dir"), false);

  rmSync(settings);
  // A path as the entire body is malformed JSON, never an instruction to
  // read a second file as the configuration.
  writeFileSync(settings, outside);
  const [indirect, indirectLibs] = run({ op: "renvLibraries" }, showLibs);
  assert.equal(indirect.renvLibraries.problem, "malformed");
  assert.deepEqual(indirect.renvLibraries.libraries, []);
  assertLibrariesUnchanged(indirectLibs, beforeLink);
  assert.equal(JSON.stringify(indirect).includes("secret-link-dir"), false);

  writeFileSync(settings, "{\n");
  const beforeBroken = startupLibraries();
  const [broken, brokenLibs] = run({ op: "renvLibraries" }, showLibs);
  assert.equal(broken.ok, true, broken.error);
  assert.equal(broken.renvLibraries.problem, "malformed");
  assert.deepEqual(broken.renvLibraries.libraries, []);
  assert.equal(broken.renvLibraries.path, "renv/settings.json");
  assert.equal(broken.renvLibraries.found, true);
  assert.equal(existsSync(ran), false);
  assertLibrariesUnchanged(brokenLibs, beforeBroken);

  writeFileSync(settings, Buffer.alloc(256 * 1024 + 1, 0x41));
  const beforeHuge = startupLibraries();
  const [huge, hugeLibs] = run({ op: "renvLibraries" }, showLibs);
  assert.equal(huge.ok, true, huge.error);
  assert.equal(huge.renvLibraries.problem, "too_large");
  assert.deepEqual(huge.renvLibraries.libraries, []);
  assert.equal(huge.renvLibraries.path, "renv/settings.json");
  assert.equal(JSON.stringify(huge.renvLibraries).includes("AAAA"), false);
  assert.equal(existsSync(ran), false);
  assertLibrariesUnchanged(hugeLibs, beforeHuge);
  absentSecrets();
});

test("variable tree reads bounded positional pages and pins a nested table for subsequent paging", t => {
  const { run } = fixture(t);
  const name = "数据\n']]; stop('oops') #";
  const children = { op: "children", name };
  const table = { op: "table", name, objectPath: [2, 1], limit: 1 };
  const [setup, first, second, nested, fields, inspect, preview, , pinned] = run(
    execute('assign(' + JSON.stringify(name) + ', structure(list(NULL, list(df=data.frame(a=2:1, b=factor(c("x","y")))), 17), names=c("","dup","dup")))'),
    { ...children, limit: 2 }, { ...children, offset: 2 }, { ...children, objectPath: [2] },
    { ...children, objectPath: [2, 1] }, { ...children, op: "inspect", objectPath: [3] },
    table, execute("rm(list=ls())"),
    { ...table, name: name + "[[2]][[1]]", previewID: "7", offset: 1 },
  );
  assert.equal(setup.objects[0].childCount, 3);
  assert.equal(first.objects, undefined);
  assert.deepEqual(first.children.map(x => x.name), ["[[1]]", "dup"]);
  assert.equal(first.children[0].type, "NULL");
  assert.equal(first.children[1].childCount, 1);
  assert.equal(second.children[0].name, "dup");
  assert.equal(second.children[0].summary, "17");
  assert.equal(nested.children[0].table, true);
  assert.equal(nested.children[0].summary, "2 × 2");
  assert.equal(nested.children[0].childCount, 2);
  assert.deepEqual(fields.children.map(x => [x.name, x.type, x.summary]), [["a", "integer", "2, 1"], ["b", "factor", "x, y"]]);
  assert.match(inspect.output, /17/);
  assert.equal(preview.table.previewID, "7");
  assert.deepEqual(preview.table.rows, [["2", "x"]]);
  assert.deepEqual(pinned.table.rows, [["1", "y"]]);
});

test("variable tree browses stored S4 slots by exact key and preserves nested table targets", t => {
  const { run } = fixture(t);
  const slot = '净额 "当前"';
  const key = "@" + slot;
  const table = { name: "box", objectPath: [1, 2, 2], objectMembers: ["", key, ""] };
  const query = { op: "queryCode", filters: [{ column: 1, op: "ge", value: "2" }] };
  const target = { name: "box", objectPath: [1] };
  const find = { op: "objectFind", name: "box", recursive: true };
  const [setup, slots, page, direct, deep, inSlot, inspected, opened, translated, pinnedCode,
    changed, pinned, rejected, ...bad] = run(
    execute(`
      hits <- 0L
      trap <- function(...) { hits <<- hits + 1L; stop("unexpected dispatch") }
      key <- ${JSON.stringify(slot)}
      methods::setClass("StoredFields", slots=setNames(c("ANY", "list", "ANY"), c("nothing", key, "tail")))
      fields <- structure(list(data.frame(id=99L), data.frame(id=2:1)), names=c("twins", "twins"))
      x <- methods::new("StoredFields", nothing=NULL, tail=42L)
      methods::slot(x, key) <- fields
      box <- list(branch=x)
      for (g in c("length", "names", "dim", "[[", "$", "format", "as.character"))
        registerS3method(g, "StoredFields", trap, envir=baseenv())
    `),
    { op: "children", ...target },
    { op: "children", ...target, offset: 1, limit: 1 },
    { op: "objectFind", ...target, query: "净额" },
    { ...find, query: "twins" },
    { ...find, query: "twins", objectPath: [1, 2], objectMembers: ["", key] },
    { op: "inspect", name: "box", objectPath: [1, 3], objectMembers: ["", "@tail"] },
    { op: "table", ...table, limit: 1 }, { ...table, ...query },
    { ...query, name: "box[[1]]" + key + "[[2]]", previewID: "8" },
    execute('box <- list(list(nothing=NULL, other=fields, tail=43L)); cat(hits)'),
    { op: "table", name: "box[[1]]" + key + "[[2]]", previewID: "8", offset: 1 },
    { op: "table", ...table },
    ...[[], [""], ["", "@tail"], ["", "malformed", ""], [0, key, ""], ["", "@", ""]].map(
      objectMembers => ({ op: "table", ...table, objectMembers })),
  );
  for (const result of [setup, slots, page, direct, deep, inSlot, inspected, opened, translated, pinnedCode, changed, pinned]) {
    assert.ok(result.ok, result.error);
  }
  assert.deepEqual(slots.children.map(item => [item.name, item.member, item.type]), [
    ["@nothing", "@nothing", "NULL"], [key, key, "list"], ["@tail", "@tail", "integer"],
  ]);
  assert.deepEqual(page.children, slots.children.slice(1, 2));
  assert.equal(direct.objectFind.matches[0].position, 2);
  assert.equal(direct.objectFind.matches[0].member, key);
  assert.deepEqual(deep.objectFind.paths, [1, 2].map(index => ({
    path: [1, 2, index], ancestors: ["branch", key], members: table.objectMembers,
  })));
  assert.deepEqual(inSlot.objectFind.paths, deep.objectFind.paths.map(path => ({ ...path, ancestors: [] })));
  assert.match(inspected.output, /42/);
  assert.deepEqual(opened.table.rows, [["2"]]);
  assert.equal(opened.table.name, "box[[1]]" + key + "[[2]]");
  assert.equal(translated.queryCode, pinnedCode.queryCode);
  assert.ok(translated.queryCode.includes('methods::slot(box[[1L]], ' + JSON.stringify(slot) + ')[[2L]]'), translated.queryCode);
  assert.equal(changed.output.trim(), "0");
  assert.deepEqual(pinned.table.rows, [["1"]]);
  assert.match(rejected.error, /Object changed/);
  for (const invalid of bad) assert.equal(invalid.ok, false);
});

test("variable tree rejects an absent or reordered S4 slot key before accessing any value", t => {
  const { run } = fixture(t);
  const field = { op: "inspect", name: "record", objectPath: [1] };
  const [setup, noKey, wrong, mismatch, first, found, changed, stale] = run(
    execute(`
      methods::setClass("ForwardFields", slots=c(alpha="integer", beta="integer"))
      methods::setClass("ReversedFields", slots=c(beta="integer", alpha="integer"))
      record <- methods::new("ForwardFields", alpha=13L, beta=42L)
    `),
    field, { ...field, objectMembers: ["@beta"] }, { ...field, objectMembers: ["@class"] },
    { ...field, objectMembers: ["@alpha"] },
    { op: "objectFind", name: "record", query: "42", recursive: true },
    execute('record <- methods::new("ReversedFields", alpha=13L, beta=42L)'),
    { ...field, objectMembers: ["@alpha"] },
  );
  for (const result of [setup, first, found, changed]) assert.ok(result.ok, result.error);
  assert.match(first.output, /13/);
  assert.deepEqual(found.objectFind.paths, [{ path: [2], members: ["@beta"], ancestors: [] }]);
  assert.equal(found.objectFind.matches[0].member, "@beta");
  for (const result of [noKey, wrong, mismatch, stale]) {
    assert.equal(result.ok, false);
    assert.match(result.error, /Object changed/);
    assert.equal(result.output, "");
  }
});

test("variable tree browses anonymous environments without touching parents, active bindings or promises", t => {
  const { run } = fixture(t);
  const name = "counter";
  const page = { op: "children", name };
  const find = { op: "objectFind", name };
  const path = { name, objectPath: [2], objectMembers: ['$data "明细"'] };
  const table = { ...path, objectPath: [2, 1, 2], objectMembers: [...path.objectMembers, "@rows", ""] };
  const [setup, rows, single, hit, summary, active, promise, denied, inner, nested, opened, query, changed,
    stale, pinned, global, pkg, ns, scope, safe] = run(
    execute(`
      visits <- 0L
      trap <- function(...) { visits <<- visits + 1L; stop("unexpected dispatch") }
      parent <- list2env(list(inherited="hidden parent"))
      counter <- new.env(parent=parent)
      counter$.__enclos_env__ <- list(private="R6 private marker")
      makeActiveBinding("active", trap, counter)
      delayedAssign("promise", trap(), assign.env=counter)
      methods::setClass("EnvBox", slots=c(rows="list"))
      cells <- list(twin=1L, twin=data.frame(amount=42:41))
      assign('data "明细"', methods::new("EnvBox", rows=cells), envir=counter)
      counter$self <- counter
      counter$z <- 123L
      class(counter) <- c("Bounded", "R6")
      global <- .GlobalEnv
      pkg <- as.environment("package:stats")
      ns <- getNamespace("stats")
      wrapper <- list(instance=counter)
      for (g in c("length", "names", "dim", "[[", "$", "format", "as.character"))
        registerS3method(g, "Bounded", trap, envir=baseenv())
    `),
    page, { ...page, limit: 1, offset: 1 },
    { ...find, query: "明细" }, { ...find, query: "123" },
    { op: "inspect", name, objectPath: [1], objectMembers: ["$active"] },
    { ...page, objectPath: [3], objectMembers: ["$promise"] },
    { ...find, recursive: true, query: "twin" },
    { op: "children", ...path }, { ...find, ...path, recursive: true, query: "twin" },
    { ...table, op: "table", limit: 1 }, { ...table, op: "queryCode" },
    execute('assign("a", 1L, envir=counter)'),
    { ...table, op: "table" },
    { op: "table", name: 'counter$data "明细"@rows[[2]]', previewID: "11", offset: 1, limit: 1 },
    ...["global", "pkg", "ns"].map(name => ({ op: "children", name })),
    { op: "objectFind", name: "wrapper", recursive: true, query: "twin" },
    execute("cat(visits)"),
  );
  for (const result of [setup, rows, single, hit, summary, inner, nested, opened, query, changed, pinned, global, pkg, ns, scope, safe]) {
    assert.ok(result.ok, result.error);
  }
  const root = setup.objects.find(item => item.name === name);
  assert.equal(root.kind, "r6");
  assert.equal(root.childCount, 5);
  assert.ok(!root.searchDescendants);
  assert.deepEqual(rows.children.map(x => x.member), ["$active", '$data "明细"', "$promise", "$self", "$z"]);
  assert.deepEqual(single.children, rows.children.slice(1, 2));
  assert.equal(rows.children[0].binding, "active");
  assert.equal(rows.children[2].binding, "lazy");
  assert.equal(rows.children[3].kind, "r6");
  assert.equal(hit.objectFind.matches[0].position, 2);
  assert.equal(summary.objectFind.matches[0].member, "$z");
  for (const blocked of [active, promise, denied, stale]) assert.equal(blocked.ok, false);
  assert.equal(inner.children[0].member, "@rows");
  assert.deepEqual(nested.objectFind.paths[1].members, table.objectMembers);
  assert.deepEqual(opened.table.rows, [["42"]]);
  assert.ok(query.queryCode.includes('methods::slot(base::get(' + JSON.stringify('data "明细"') +
    ', envir = counter, inherits = FALSE), "rows")[[2L]]'), query.queryCode);
  assert.deepEqual(pinned.table.rows, [["41"]]);
  for (const opaque of [global, pkg, ns]) assert.deepEqual(opaque.children, []);
  assert.equal(scope.objectFind.matched, 0);
  assert.equal(safe.output.trim(), "0");
});

test("variable tree pages public environment fields with stable ordering and exact keys", t => {
  const { run } = fixture(t);
  const name = "cache";
  const [setup, last, direct, frame, wrong, ordinary, checked] = run(
    execute(`
      cache <- list2env(setNames(as.list(100:1), sprintf("row%03d", 100:1)))
      cache$y <- data.frame(id=9L)
      cache$.hidden <- "private"
      registerS3method("length", "environment", function(...) stop("no dispatch"), envir=baseenv())
    `),
    { op: "children", name, offset: 99, limit: 2 },
    { op: "objectFind", name, query: "data.frame" },
    { op: "table", name, objectPath: [101], objectMembers: ["$y"] },
    { op: "table", name, objectPath: [101], objectMembers: ["@y"] },
    { op: "table", name, objectPath: [101] },
    { op: "children", name, objectPath: [102], objectMembers: ["$.hidden"] },
  );
  assert.ok(setup.ok, setup.error);
  assert.equal(setup.objects.find(item => item.name === name).childCount, 101);
  assert.deepEqual(last.children.map(item => item.name), ["$row100", "$y"]);
  assert.equal(direct.objectFind.matches[0].position, 101);
  assert.deepEqual(frame.table.rows, [["9"]]);
  for (const refused of [wrong, ordinary, checked]) assert.equal(refused.ok, false);
});

test("variable tree keeps frame siblings readable and counts cyclic environment aliases per request", t => {
  const { run } = fixture(t);
  const visit = { op: "children", name: "frame" };
  const [setup, page, read, search, changed, refreshed, final] = run(
    execute(`
      visits <- 0L
      trap <- function(...) { visits <<- visits + 1L; stop("unexpected read") }
      f <- function(absent, later=trap()) { loaded <- 41L; environment() }
      frame <- f()
      cyclic <- new.env(parent=emptyenv())
      for (i in 1:500) assign(paste0("alias", i), cyclic, envir=cyclic)
      makeActiveBinding("active", trap, cyclic)
    `),
    visit,
    { op: "objectFind", name: "frame", query: "41" },
    { op: "objectFind", name: "cyclic", query: "[501]", limit: 1 },
    execute("cyclic$extra <- 1L"),
    { op: "children", name: "cyclic", limit: 2 }, execute("cat(visits)"),
  );
  for (const result of [setup, page, read, search, changed, refreshed, final]) assert.ok(result.ok, result.error);
  const fields = Object.fromEntries(page.children.map(item => [item.member, item]));
  assert.ok(["lazy", "unavailable"].includes(fields.$absent.binding));
  assert.equal(fields.$later.binding, "lazy");
  assert.equal(fields.$loaded.summary, "41");
  assert.equal(read.objectFind.matches[0].member, "$loaded");
  assert.equal(search.objectFind.matched, 500);
  assert.equal(search.objectFind.matches[0].childCount, 501);
  assert.equal(refreshed.children[1].childCount, 502);
  assert.equal(final.output.trim(), "0");
});

test("variable tree lists public R6 fields and methods without invoking active or private members", t => {
  const { run } = fixture(t);
  const [setup, page, found, final] = run(
    execute(`
      visits <- 0L
      if (requireNamespace("R6", quietly=TRUE)) {
        Box <- R6::R6Class("FieldsFixture",
          public=list(sample=data.frame(id=42L), read=function() self$sample),
          private=list(secret="private sentinel"),
          active=list(computed=function() { visits <<- visits + 1L; 123L }))
        instance <- Box$new()
      } else cat("no R6")
    `),
    { op: "children", name: "instance" },
    { op: "objectFind", name: "instance", query: "sentinel" },
    execute("cat(visits)"),
  );
  assert.ok(setup.ok, setup.error);
  if (setup.output?.includes("no R6")) return t.skip("R6 is optional");
  for (const result of [page, found, final]) assert.ok(result.ok, result.error);
  const members = Object.fromEntries(page.children.map(item => [item.member, item]));
  assert.equal(members.$computed.binding, "active");
  assert.equal(members.$sample.table, true);
  assert.equal(members.$read.type, "function");
  assert.doesNotMatch(JSON.stringify(page.children), /sentinel|enclos_env|secret/);
  assert.equal(found.objectFind.matched, 0);
  assert.equal(final.output.trim(), "0");
});

test("variable tree preserves the first class and reports compact kinds for S3, R6 and S4 objects", t => {
  const { run } = fixture(t);
  const [setup, expanded, checked] = run(
    execute(`
      hits <- 0L
      trap <- function(...) { hits <<- hits + 1L; stop("unexpected inspection") }
      box <- new.env(parent=emptyenv())
      makeActiveBinding("secret", trap, box)
      delayedAssign("delayed", trap(), assign.env=box)
      class(box) <- "custom"
      counter <- new.env(parent=emptyenv())
      class(counter) <- c("Counter", "R6")
      methods::setClass("SummaryFixture", slots=c(value="numeric"))
      sample_s4 <- methods::new("SummaryFixture", value=42)
      for (generic in c("length", "names", "dim", "is.matrix", "is.array", "[", "[[", "$", "as.character", "print"))
        registerS3method(generic, "custom", trap, envir=baseenv())
      registerS3method("as.character", "Date", trap, envir=baseenv())
      date_root <- structure(c(-1, 0, 1, NA_real_), class="Date")
      child <- function(x) structure(x, class="custom")
      matrix_root <- child(matrix(1:6, 3))
      attr(matrix_root, "dim") <- child(c(3L, 2L))
      named_root <- child(list(1,2))
      attr(named_root, "names") <- child(c("first","second"))
      varied <- list(
        fit=structure(list(), class=c("survey", "glm", "lm")),
        nonlinear=structure(list(), class=c("fit", "nls")),
        plot=structure(list(), class=c("chart", "ggplot2::ggplot", "ggplot")),
        recorded=structure(list(), class=c("saved", "recordedplot")),
        test=structure(list(), class=c("result", "htest")),
        formula=structure(y~x, class=c("equation", "formula")),
        series=structure(1:3, class=c("sequence", "ts")),
        index=structure(1:3, class=c("prices", "xts", "zoo")),
        dates=structure(1:3, class=c("irregular", "zoo")),
        rank=ordered(c("first", "second")), labelled=structure(1, class="labelled"),
        grade=structure(1:2, levels=c("low", "high"), class=c("grade", "ordered", "factor")),
        day=structure(1, class=c("day", "Date")),
        frame=structure(data.frame(id=1), class=c("sample", "data.frame")),
        widget=structure(list(), class=c("chart", "htmlwidget")),
        matrix=child(matrix(1:4,2)), array=child(array(1:8,c(2,2,2))),
        n=child(3), i=child(1L), text=child("A"), flag=child(TRUE),
        bytes=child(as.raw(1)), z=child(1i), items=child(list(1)),
        code=child(expression(trap())), f=child(function(arg=trap()) arg),
        s4=sample_s4, env=box, r6=counter, plain=1, known=structure(list(), class="lm")
      )`),
    { op: "children", name: "varied" }, execute("print(hits)"),
  );
  assert.ok(setup.ok, setup.error);
  assert.ok(expanded.ok, expanded.error);
  const roots = Object.fromEntries(setup.objects.map(obj => [obj.name, obj]));
  assert.deepEqual([roots.box.type, roots.box.kind], ["custom", "environment"]);
  assert.deepEqual([roots.counter.type, roots.counter.kind], ["Counter", "r6"]);
  assert.deepEqual([roots.sample_s4.type, roots.sample_s4.kind], ["SummaryFixture", "s4"]);
  assert.equal(roots.sample_s4.childCount, 1);
  assert.equal(roots.sample_s4.searchDescendants, true);
  assert.deepEqual([roots.matrix_root.kind, roots.matrix_root.summary, roots.matrix_root.childCount], ["matrix", "3 × 2", 0]);
  assert.equal(roots.named_root.childCount, 2);
  assert.equal(roots.date_root.summary, "1969-12-31, 1970-01-01, 1970-01-02, NA");
  const nodes = Object.fromEntries(expanded.children.map(obj => [obj.name, obj]));
  assert.equal(nodes.fit.type, "survey");
  assert.equal(nodes.rank.type, "ordered");
  assert.equal(nodes.rank.kind, undefined);
  assert.equal(nodes.labelled.type, "labelled");
  assert.equal(nodes.labelled.kind, undefined);
  assert.equal(nodes.frame.table, true);
  assert.equal(nodes.widget.widget, true);
  assert.equal(nodes.matrix.table, true);
  assert.deepEqual(Object.fromEntries(expanded.children.filter(obj => obj.kind).map(obj => [obj.name, obj.kind])), {
    fit: "glm", nonlinear: "nls", plot: "ggplot", recorded: "recordedplot", test: "htest",
    formula: "formula", series: "ts", index: "xts", dates: "zoo", grade: "ordered", day: "Date",
    matrix: "matrix", array: "array", n: "numeric", i: "integer", text: "character", flag: "logical",
    bytes: "raw", z: "complex", items: "list", code: "expression", f: "function", s4: "s4",
    env: "environment", r6: "r6",
  });
  assert.doesNotMatch(JSON.stringify(expanded.children), /secret|delayed|ggplot2::ggplot/);
  assert.match(checked.output, /^\[1\] 0\n$/);
});

test("variable tree batches mixed catalogs without changing optional fields or forcing bindings", t => {
  const { run } = fixture(t);
  const [small, large, refreshed, pkg, check] = run(
    execute('hits <- 0L; makeActiveBinding("active", function() {hits <<- hits+1L; 0}, .GlobalEnv); ' +
      'delayedAssign("later", {hits <<- hits+1L; 1L}); .hidden <- NULL; ' +
      'd <- head(iris); f <- function(x, y = 42) x; fac <- factor(c("x", NA)); ' +
      'm <- matrix(1:12, ncol=4); custom <- structure(list("甲"=1:3), class="nested"); ' +
      'assign("非 标准名", c(1,NA), envir=.GlobalEnv)'),
    execute('invisible(list2env(setNames(as.list(seq_len(512)), sprintf("padding%03d",1:512)), .GlobalEnv))'),
    { op: "objects" },
    { op: "environment", environment: "package:base" },
    execute('stopifnot(hits==0L); cat("still here")'),
  );
  for (const reply of [small, large, refreshed, pkg, check]) assert.equal(reply.ok, true, reply.error);
  assert.equal(large.objects.length, 512 + small.objects.length);
  assert.deepEqual(large.objects.filter(x => !x.name.startsWith("padding")), small.objects);
  assert.deepEqual(refreshed.objects, large.objects);
  assert.equal(large.objects.find(x => x.name === "active").binding, "active");
  assert.equal(large.objects.find(x => x.name === "later").binding, "lazy");
  assert.equal(large.objects.find(x => x.name === "m").columns, 4);
  assert.ok(pkg.environmentObjects.length > 512);
  assert.ok(pkg.environmentObjects.every(x => x.builtin === true && !("_row" in x)));
  assert.equal(check.output.trim(), "still here");
});

test("variable tree avoids active bindings, promises and class methods during automatic inspection", t => {
  const { run } = fixture(t);
  const [setup, children, active, lazy, checked] = run(
    execute('hits <- 0L; makeActiveBinding("active", function() {hits <<- hits + 1L; list(1)}, .GlobalEnv); ' +
      'delayedAssign("later", {hits <<- hits + 1L; list(1)}); ' +
      'for (generic in c("names","length","dim","is.matrix","is.array","[[","[","as.character")) ' +
      'registerS3method(generic, "side_effect", function(...) { hits <<- hits+1L; stop("method called") }, envir=baseenv()); ' +
      'custom <- structure(list(field=structure(1:3, class="side_effect")),class="side_effect")'),
    { op: "children", name: "custom" }, { op: "children", name: "active" },
    { op: "children", name: "later" }, execute("print(hits)"),
  );
  assert.equal(setup.objects.find(x => x.name === "active").binding, "active");
  assert.equal(setup.objects.find(x => x.name === "later").binding, "lazy");
  assert.equal(children.children[0].summary, "1, 2, 3");
  assert.equal(active.ok, false);
  assert.equal(lazy.ok, false);
  assert.match(checked.output, /^\[1\] 0\n$/);
});

test("variable tree falls back to the same positions for unreadable page and search labels", t => {
  const { run } = fixture(t);
  const [setup, page, invalid, suffix, pastEnd] = run(
    execute([
      'bad <- rawToChar(as.raw(c(0x74,0x61,0x80,0x69,0x6c)))',
      'Encoding(bad) <- "bytes"',
      'items <- setNames(11:14, c("甲",bad,paste0(strrep("佳",280),"tail"),NA_character_))',
      'rm(bad)',
    ].join("\n")),
    { op: "children", name: "items", offset: 1, limit: 3 },
    { op: "objectFind", name: "items", query: "[[2]]" },
    { op: "objectFind", name: "items", query: "tail" },
    { op: "children", name: "items", offset: 50 },
  );
  for (const reply of [setup, page, invalid, suffix, pastEnd]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(page.children.map(item => item.name), ["[[2]]", "佳".repeat(255) + "…", "[[4]]"]);
  assert.deepEqual(invalid.objectFind.matches, [{ ...page.children[0], position: 2 }]);
  assert.deepEqual(suffix.objectFind.matches, [{ ...page.children[1], position: 3 }]);
  assert.deepEqual(pastEnd.children, []);
});

test("variable tree rejects malformed and stale paths and bounds work on a large list", t => {
  const { run } = fixture(t);
  const children = { op: "children", name: "x" };
  const invalid = [0, "x", [-1], [null], [1.5], [0], { "1": 1 }, [100001], [1,1], Array(17).fill(1)];
  const [setup, ...results] = run(
    execute("x <- as.list(seq_len(100000))"), ...invalid.map(objectPath => ({ ...children, objectPath })),
    { ...children, limit: 101 }, { ...children, offset: 99998 }, { ...children, offset: 100000 },
    children,
  );
  assert.equal(setup.objects[0].childCount, 100000);
  assert.equal(results.pop().children.length, 50);
  assert.deepEqual(results.pop().children, []);
  assert.deepEqual(results.pop().children.map(x => x.name), ["[[99999]]", "[[100000]]"]);
  for (const result of results) assert.equal(result.ok, false);
});

test("variable tree expands familiar typed vectors with the same visible, searchable scalar values", t => {
  const { run } = fixture(t);
  const cases = [
    ["group", "factor", ["西", "NA", "东"], "东", 3],
    ["rank", "ordered", ["A", "B", "A"], "ORDERED", 1],
    ["day", "Date", ["1970-01-01", "1969-12-31", "NA"], "1969-", 2],
    ["stamp", "POSIXct", ["1970-01-01 00:00:00", "1970-01-02 00:00:00", "NA"], "02 00:", 2],
    ["clock", "hms", ["00:00:00.000000001", "-25:01:01.25", "NA"], "-25:", 2],
    ["delta", "difftime", ["1.25 hours", "0 hours", "NA"], "1.25", 1],
    ["coded", "haven_labelled", ["12", "30", "NA"], "30", 2],
    ["answer", "haven_labelled", ['"甲"', '"乙"', "NA"], '"乙"', 2],
  ];
  const [setup, fields, ...responses] = run(
    execute([
      "hits <- 0L",
      'trap <- function(...) { hits <<- hits + 1L; stop("unexpected method") }',
      "items <- list(",
      '  group = factor(c("西", NA, "东"), levels=c("东","西")),',
      '  rank = ordered(c("A", "B", "A")),',
      '  day = structure(c(0L,-1L,NA_integer_), class="Date"),',
      '  stamp = structure(c(0,86400,NA_real_), class=c("POSIXct","POSIXt"), tzone="UTC"),',
      '  clock = structure(c(1e-9,-90061.25,NA_real_), class=c("hms","difftime"), units="secs"),',
      '  delta = structure(c(1.25,0,NA_real_), class="difftime", units="hours"),',
      '  coded = structure(c(12,30,NA_real_), class=c("haven_labelled","vctrs_vctr","double"), labels=c(A=12,B=30)),',
      '  answer = structure(c("甲","乙",NA_character_), class=c("haven_labelled","vctrs_vctr","character"))',
      ")",
      'for (i in seq_along(items)) attr(items[[i]], "names") <- c("first","same","same")',
      'unusual <- structure(1:3, class = c("unusual", "factor"), levels = c("a", "b", "c"))',
      'broken <- structure(c(0L,-1L,99L), levels=c("A","B"), class="factor")',
      'for (cls in c("factor","ordered","Date","POSIXct","difftime","hms","haven_labelled","unusual"))',
      '  for (generic in c("length","names","dim","[","[[","format","as.character","is.na","print"))',
      '    registerS3method(generic, cls, trap, envir = baseenv())',
    ].join("\n")),
    { op: "children", name: "items" },
    ...cases.flatMap(([, , , query], i) => [
      { op: "children", name: "items", objectPath: [i + 1] },
      { op: "objectFind", name: "items", objectPath: [i + 1], query, limit: 1 },
    ]),
    { op: "children", name: "broken" },
    { op: "objectFind", name: "items", query: "same", recursive: true },
    execute("cat(hits)"),
  );
  for (const response of [setup, fields, ...responses]) assert.ok(response.ok, response.error);
  assert.equal(setup.objects.find(o => o.name === "unusual").childCount, 0);
  for (const [i, [name, type, values, query, position]] of cases.entries()) {
    const column = fields.children[i];
    assert.equal(column.name, name);
    assert.equal(column.childCount, 3, name);
    assert.equal(column.summary, values.join(", "), name);
    const page = responses.shift().children;
    assert.deepEqual(page.map(item => item.name), ["first", "same", "same"]);
    assert.deepEqual(page.map(item => item.summary), values, name);
    assert.ok(page.every(item => item.type === type && !item.childCount), name);
    const search = responses.shift().objectFind;
    assert.deepEqual(search.matches, [{ ...page[position - 1], position }], query);
  }
  const [broken, recursive, state] = responses;
  assert.deepEqual(broken.children.map(x => x.summary), ["NA", "NA", "NA"]);
  assert.equal(recursive.objectFind.matched, 0);
  assert.equal(state.output.trim(), "0");
});

test("variable tree keeps exact integer64 scalars private until the namespace is available", t => {
  const { run } = fixture(t);
  const [before, none, after, page, search] = run(
    execute('ids <- structure(c(0, -0, 1), class = "integer64")'),
    { op: "children", name: "ids" },
    execute([
      'stopifnot(!isNamespaceLoaded("bit64"))',
      'if (!requireNamespace("bit64", quietly = TRUE)) cat("unavailable") else {',
      '  ids <- bit64::as.integer64(c("-1","9007199254740993",NA))',
      '  for (verb in c("length", "[", "[[", "format", "as.character"))',
      '    registerS3method(verb, "integer64", function(...) stop("method called"), envir=baseenv())',
      '}',
    ].join("\n")),
    { op: "children", name: "ids" },
    { op: "objectFind", name: "ids", query: "9007199254740993" },
  );
  for (const response of [before, none, after, page, search]) assert.ok(response.ok, response.error);
  assert.equal(before.objects.find(o => o.name === "ids").childCount, 0);
  assert.deepEqual(none.children, []);
  if (after.output.includes("unavailable")) return t.skip("requires bit64");
  assert.equal(after.objects.find(o => o.name === "ids").childCount, 3);
  assert.deepEqual(page.children.map(item => item.summary), ["-1", "9007199254740993", "NA"]);
  assert.deepEqual(search.objectFind.matches, [{ ...page.children[1], position: 2 }]);
});

test("object search matches the actual scalar previews of atomic vectors across batches", t => {
  const { run } = fixture(t);
  const cases = [
    ["numbers", "numeric"], ["numbers", "na"], ["numbers", "inf"], ["numbers", "E-"],
    ["words", "TIGER"], ["words", "\\n"], ["words", '"'], ["words", "NA"],
    ["words", "after-cut"], ["words", "患"], ["flags", "tRuE"], ["flags", "NA"],
    ["values", "i"], ["values", "e-"], ["bytes", "FF"], ["bytes", "raw"],
  ];
  const [setup, ...responses] = run(
    execute([
      "numbers <- c(0, 1.23, Inf, -Inf, NA, NaN, 1e-15, .Machine$double.xmax)",
      'words <- c("Tiger", "两只老虎", "a\\nb", NA, "患者", paste0(strrep("字", 60), "after-cut"))',
      'names(words) <- c("first", "TIGER", "", "患者", NA, "last")',
      "flags <- c(TRUE, FALSE, NA)",
      "values <- c(2+3i, NA_complex_, 1e-8-2i, complex(real = Inf, imaginary = -Inf))",
      "bytes <- as.raw(c(0, 17, 127, 255))",
      "ids <- seq_len(100001L)",
      'names(ids) <- rep("", length(ids))',
      'names(ids)[c(2, 1024, 1025, 2049, 100001)] <- "99997"',
    ].join("\n")),
    ...cases.flatMap(([name, query]) => [
      { op: "children", name },
      { op: "objectFind", name, query },
    ]),
    { op: "objectFind", name: "ids", query: "99997", limit: 3, offset: 2 },
    { op: "objectFind", name: "ids", query: "Integer", limit: 1, offset: 99999 },
  );
  assert.ok(setup.ok, setup.error);
  for (const [name, query] of cases) {
    const page = responses.shift();
    const reply = responses.shift();
    assert.ok(page.ok, page.error);
    assert.ok(reply.ok, reply.error);
    const expected = page.children.map((row, i) => ({ ...row, position: i + 1 })).filter(row =>
      [row.name, row.type, row.summary].some(s => s.toLowerCase().includes(query.toLowerCase())));
    assert.deepEqual(reply.objectFind.matches, expected, name + " " + query);
  }
  const [tail, last] = responses;
  assert.equal(tail.objectFind.truncated, true);
  assert.equal(tail.objectFind.matched, 5);
  assert.deepEqual(tail.objectFind.matches.map(row => row.position), [1025, 2049, 99997]);
  assert.equal(tail.objectFind.matches.at(-1).summary, "99997");
  assert.equal(last.objectFind.matched, 100000);
  assert.equal(last.objectFind.matches[0].position, 100000);
  assert.equal(last.objectFind.more, undefined);
});

test("object search finds a named child past the loaded page without running methods", { timeout: 60000 }, t => {
  const { run } = fixture(t, "", { timeout: 60000 });
  const [setup, page, named, early, late, missed, active, lazy, coded, badQuery, blank,
    nested, beyond, counted, irisBefore, irisFind, irisAfter, state] = run(
    execute([
      "hits <- 0L",
      'trap <- function(...) { hits <<- hits + 1L; stop("method called") }',
      'for (generic in c("length", "names", "dim", "is.matrix", "is.array", "[", "[[", "$", "as.character", "print", "is.na"))',
      "  registerS3method(generic, \"bomb\", trap, envir = baseenv())",
      "items <- rep(list(0L), 120L)",
      'items[[51L]] <- structure(1:3, class = "bomb")',
      'items[[2L]] <- "early"',
      'items[[120L]] <- data.frame(id = 1:2, group = c("A", "B"), stringsAsFactors = FALSE)',
      'names(items) <- c("item", "tail-early", rep("item", 117L), "净额-tail")',
      'class(items) <- "bomb"',
      "wide <- vector(\"list\", 100001L)",
      'names(wide) <- c(rep("x", 100000L), "tail-beyond")',
      'makeActiveBinding("active", function() { hits <<- hits + 1L; list(a = 1) }, .GlobalEnv)',
      'delayedAssign("later", { hits <<- hits + 1L; list(a = 1) })',
      'root <- normalizePath(getwd(), winslash = "/", mustWork = TRUE)',
      "setwd(tempdir())",
      'stopifnot(!identical(root, normalizePath(getwd(), winslash = "/", mustWork = TRUE)))',
    ].join("\n")),
    { op: "children", name: "items", limit: 50 },
    { op: "objectFind", name: "items", query: "净额" },
    { op: "objectFind", name: "items", query: "TAIL", limit: 1 },
    { op: "objectFind", name: "items", query: "TAIL", limit: 1, offset: 1 },
    { op: "objectFind", name: "items", query: "missing-name" },
    { op: "objectFind", name: "active", query: "a" },
    { op: "objectFind", name: "later", query: "a" },
    { op: "objectFind", name: "items", query: "净额", code: "injected <- TRUE" },
    { op: "objectFind", name: "items", query: 1 },
    { op: "objectFind", name: "items", query: "" },
    { op: "objectFind", name: "items", objectPath: [120], query: "group" },
    { op: "objectFind", name: "wide", query: "tail-beyond" },
    { op: "objectFind", name: "wide", query: "x", limit: 1 },
    { op: "environment", environment: "package:datasets" },
    { op: "objectFind", environment: "package:datasets", name: "iris", query: "Sepal" },
    { op: "environment", environment: "package:datasets" },
    execute('cat(hits, exists("injected", inherits = FALSE), attr(items, "names")[[120L]], sep = "|")'),
  );
  assert.ok(setup.ok, setup.error);
  assert.equal(page.ok, true, page.error);
  assert.equal(page.output, "");
  assert.equal(page.children.length, 50);
  assert.equal(page.children[1].name, "tail-early");
  assert.equal(page.children.some(item => item.name === "净额-tail"), false);
  assert.equal(page.objectFind, undefined);
  assert.equal(named.output, "");
  assert.equal(named.children, undefined);
  assert.equal(named.table, undefined);
  assert.equal(named.objectFind.childCount, 120);
  assert.equal(named.objectFind.matched, 1);
  assert.equal(named.objectFind.truncated, undefined);
  assert.equal(named.objectFind.more, undefined);
  assert.equal(named.objectFind.matches.length, 1);
  const tail = named.objectFind.matches[0];
  assert.equal(tail.position, 120);
  assert.equal(tail.name, "净额-tail");
  assert.equal(tail.table, true);
  assert.equal(tail.summary, "2 × 2");
  assert.equal(tail.rows, 2);
  assert.equal(tail.columns, 2);
  assert.equal(early.objectFind.matched, 2);
  assert.equal(early.objectFind.more, true);
  assert.equal(early.objectFind.matches.length, 1);
  assert.equal(early.objectFind.matches[0].position, 2);
  assert.equal(early.objectFind.matches[0].name, "tail-early");
  assert.equal(late.objectFind.more, undefined);
  assert.equal(late.objectFind.matches.length, 1);
  assert.equal(late.objectFind.matches[0].position, 120);
  assert.equal(late.objectFind.matches[0].name, "净额-tail");
  assert.equal(late.objectFind.matches[0].summary, "2 × 2");
  assert.equal(missed.objectFind.matched, 0);
  assert.deepEqual(missed.objectFind.matches, []);
  for (const reply of [active, lazy]) {
    assert.equal(reply.ok, false, reply.error);
    assert.match(reply.error, /Evaluate this binding first/);
    assert.equal(reply.objectFind, undefined);
  }
  assert.equal(coded.ok, false);
  assert.match(coded.error, /does not run code/);
  assert.equal(coded.objectFind, undefined);
  assert.match(badQuery.error, /Expected a string/);
  assert.match(blank.error, /Invalid object search/);
  assert.equal(nested.objectFind.matched, 1);
  assert.equal(nested.objectFind.matches[0].position, 2);
  assert.equal(nested.objectFind.matches[0].name, "group");
  assert.equal(beyond.objectFind.childCount, 100001);
  assert.equal(beyond.objectFind.truncated, true);
  assert.equal(beyond.objectFind.matched, 0);
  assert.deepEqual(beyond.objectFind.matches, []);
  assert.equal(counted.objectFind.childCount, 100001);
  assert.equal(counted.objectFind.truncated, true);
  assert.equal(counted.objectFind.matched, 100000);
  assert.equal(counted.objectFind.more, true);
  assert.equal(counted.objectFind.matches.length, 1);
  assert.equal(counted.objectFind.matches[0].position, 1);
  assert.equal(counted.objectFind.matches[0].name, "x");
  const before = irisBefore.environmentObjects.find(item => item.name === "iris");
  const after = irisAfter.environmentObjects.find(item => item.name === "iris");
  assert.equal(before.binding, "lazy");
  assert.equal(irisFind.ok, false);
  assert.match(irisFind.error, /Evaluate this binding first/);
  assert.doesNotMatch(irisFind.error, /setosa/);
  assert.equal(after.binding, "lazy");
  assert.equal(after.type, before.type);
  assert.equal(state.output.replaceAll("\r\n", "\n").trim(), "0|FALSE|净额-tail");
});

test("object search matches a child type and summary past the loaded page without running methods", { timeout: 60000 }, t => {
  const { run } = fixture(t, "", { timeout: 60000 });
  const [setup, page, byType, bySummary, byValue, integers, integerNext, bombType, missed, state] = run(
    execute([
      "hits <- 0L",
      'trap <- function(...) { hits <<- hits + 1L; stop("method called") }',
      'for (generic in c("length", "names", "dim", "is.matrix", "is.array", "[", "[[", "$", "as.character", "print", "is.na", "format"))',
      "  registerS3method(generic, \"bomb\", trap, envir = baseenv())",
      "items <- rep(list(0L), 80L)",
      'items[[51L]] <- structure(1:3, class = "bomb")',
      'items[[70L]] <- "Zebra"',
      'items[[80L]] <- data.frame(id = 1:2, group = c("A", "B"), stringsAsFactors = FALSE)',
      'names(items) <- rep("item", 80L)',
      'names(items)[70L] <- "other"',
      'names(items)[80L] <- "keep"',
      'class(items) <- "bomb"',
    ].join("\n")),
    { op: "children", name: "items", limit: 50 },
    { op: "objectFind", name: "items", query: "DATA.FRAME" },
    { op: "objectFind", name: "items", query: "2 \u00d7 2" },
    { op: "objectFind", name: "items", query: "ZEBRA" },
    { op: "objectFind", name: "items", query: "integer", limit: 1 },
    { op: "objectFind", name: "items", query: "integer", limit: 1, offset: 1 },
    { op: "objectFind", name: "items", query: "bomb", limit: 1 },
    { op: "objectFind", name: "items", query: "missing-type" },
    execute("print(hits)"),
  );
  assert.ok(setup.ok, setup.error);
  assert.equal(page.ok, true, page.error);
  assert.equal(page.children.length, 50);
  assert.equal(page.children.some(item => item.name === "keep"), false);
  assert.equal(byType.objectFind.matched, 1);
  assert.equal(byType.objectFind.more, undefined);
  assert.equal(byType.objectFind.matches.length, 1);
  const frame = byType.objectFind.matches[0];
  assert.equal(frame.position, 80);
  assert.equal(frame.name, "keep");
  assert.equal(frame.type, "data.frame");
  assert.equal(frame.table, true);
  assert.equal(frame.summary, "2 \u00d7 2");
  assert.equal(frame.rows, 2);
  assert.equal(frame.columns, 2);
  assert.equal(bySummary.objectFind.matched, 1);
  assert.equal(bySummary.objectFind.matches[0].position, 80);
  assert.equal(bySummary.objectFind.matches[0].name, "keep");
  assert.equal(byValue.objectFind.matched, 1);
  assert.equal(byValue.objectFind.matches[0].position, 70);
  assert.equal(byValue.objectFind.matches[0].name, "other");
  assert.equal(byValue.objectFind.matches[0].type, "character");
  assert.equal(integers.objectFind.matched, 77);
  assert.equal(integers.objectFind.more, true);
  assert.equal(integers.objectFind.matches.length, 1);
  assert.equal(integers.objectFind.matches[0].position, 1);
  assert.equal(integers.objectFind.matches[0].type, "integer");
  assert.equal(integerNext.objectFind.more, true);
  assert.equal(integerNext.objectFind.matches[0].position, 2);
  assert.equal(bombType.objectFind.matched, 1);
  assert.equal(bombType.objectFind.matches[0].position, 51);
  assert.equal(bombType.objectFind.matches[0].type, "bomb");
  assert.equal(bombType.objectFind.matches[0].summary, "1, 2, 3");
  assert.equal(missed.objectFind.matched, 0);
  assert.deepEqual(missed.objectFind.matches, []);
  assert.equal(state.output.replaceAll("\r\n", "\n").trim(), "[1] 0");
});

test("recursive object search returns absolute paths without forcing a binding or dispatching a method", t => {
  const { run } = fixture(t);
  const root = "odd ` root";
  const find = { op: "objectFind", name: root, query: "needle", recursive: true };
  const [setup, direct, all, nested, summary, date, getter, promised, badFlag, tooMany, code, safe] = run(
    execute([
      "hits <- 0L",
      'trap <- function(...) { hits <<- hits + 1L; stop("method called") }',
      'for (generic in c("length", "names", "dim", "is.matrix", "is.array", "[", "[[", "$", "as.character", "print", "is.na", "format"))',
      '  registerS3method(generic, "bomb", trap, envir = baseenv())',
      'registerS3method("as.character", "Date", trap, envir = baseenv())',
      'registerS3method("format", "Date", trap, envir = baseenv())',
      'makeActiveBinding("active", trap, .GlobalEnv)',
      'delayedAssign("later", trap())',
      'assign(' + JSON.stringify(root) + ', local({',
      '  hidden <- new.env(parent = emptyenv())',
      '  makeActiveBinding("needle", trap, hidden)',
      '  delayedAssign("needle2", trap(), assign.env = hidden)',
      '  frame <- data.frame(a = 1:2, b = c("Zebra", "Moon"), stringsAsFactors = FALSE)',
      '  names(frame) <- c("needle", "needle")',
      '  branch <- structure(list(NULL, frame, structure(0, class = "Date")), class = "bomb")',
      '  names(branch) <- c("", "net sales", "date")',
      '  structure(list(list(needle = 1L), branch, hidden, list(quote(needle))),',
      '            names = c("group", "group", "env", "calls"), class = "bomb")',
      '}), envir = .GlobalEnv)',
    ].join("\n")),
    { ...find, recursive: false }, find, { ...find, objectPath: [2] },
    { ...find, query: "zEbRa" }, { ...find, query: "1970-01-01" },
    { ...find, name: "active" }, { ...find, name: "later" }, { ...find, recursive: 1 },
    { ...find, limit: 51 }, { ...find, code: "trap()" }, execute("cat(hits)"),
  );
  for (const result of [setup, direct, all, nested, summary, date, safe]) assert.ok(result.ok, result.error);
  assert.equal(direct.objectFind.matched, 0);
  assert.equal(direct.objectFind.paths, undefined);
  assert.equal(all.objectFind.recursive, true);
  assert.equal(all.objectFind.childCount, 4);
  assert.equal(all.objectFind.matched, 3);
  assert.equal(all.objectFind.scanned, 11);
  assert.deepEqual(all.objectFind.paths, [
    { path: [1, 1], ancestors: ["group"] },
    { path: [2, 2, 1], ancestors: ["group", "net sales"] },
    { path: [2, 2, 2], ancestors: ["group", "net sales"] },
  ]);
  assert.deepEqual(all.objectFind.matches.map(x => x.position), [1, 1, 2]);
  assert.deepEqual(nested.objectFind.paths, [
    { path: [2, 2, 1], ancestors: ["net sales"] },
    { path: [2, 2, 2], ancestors: ["net sales"] },
  ]);
  assert.deepEqual(summary.objectFind.paths.map(x => x.path), [[2, 2, 2]]);
  assert.deepEqual(date.objectFind.paths.map(x => x.path), [[2, 3]]);
  for (const result of [getter, promised, badFlag, tooMany, code]) {
    assert.equal(result.ok, false);
    assert.equal(result.objectFind, undefined);
  }
  assert.match(getter.error, /binding/);
  assert.match(promised.error, /binding/);
  assert.match(code.error, /does not run code/);
  assert.equal(safe.output.trim(), "0");
});

test("recursive object search pages inside one total node budget and reports depth separately", { timeout: 60000 }, t => {
  const { run } = fixture(t, "", { timeout: 60000 });
  const find = { op: "objectFind", name: "wide", query: "hit", recursive: true };
  const [setup, first, last, deep, vector] = run(
    execute([
      'wide <- list(hit = setNames(vector("list", 100000L), rep("hit", 100000L)), hit = list(hit = 3))',
      'deep <- list(needle = TRUE)',
      'for (level in 1:16) deep <- list(branch = deep)',
      'frame <- data.frame(id = 1:10000000)',
    ].join("\n")), find, { ...find, offset: 99950 },
    { ...find, name: "deep", query: "needle" }, { ...find, name: "frame", query: "id" },
  );
  for (const result of [setup, first, last, deep, vector]) assert.ok(result.ok, result.error);
  for (const result of [first, last]) {
    assert.equal(result.objectFind.scanned, 100000);
    assert.equal(result.objectFind.matched, 100000);
    assert.equal(result.objectFind.truncated, true);
    assert.equal(result.objectFind.matches.length, 50);
    assert.equal(result.objectFind.paths.length, 50);
  }
  assert.deepEqual(first.objectFind.paths[0], { path: [1], ancestors: [] });
  assert.equal(first.objectFind.more, true);
  assert.equal(last.objectFind.more, undefined);
  assert.deepEqual(last.objectFind.paths.at(-1), { path: [1, 99999], ancestors: ["hit"] });
  assert.equal(deep.objectFind.scanned, 16);
  assert.equal(deep.objectFind.depthLimited, true);
  assert.equal(deep.objectFind.truncated, undefined);
  assert.equal(deep.objectFind.matched, 0);
  assert.equal(vector.objectFind.scanned, 1);
  assert.deepEqual(vector.objectFind.paths, [{ path: [1], ancestors: [] }]);
});

test("recursive object search preserves direct type and summary matching on scalar lists", t => {
  const { run } = fixture(t);
  const queries = ["numeric", "integer", "logical", "TRUE", "nA", "inf", "3.14", "NA", "257", "[[258]]"];
  const find = { op: "objectFind", name: "values" };
  const [setup, ...results] = run(
    execute([
      "values <- vector('list', 258L)",
      "values[1:9] <- list(NA_integer_, 3.14, NA_real_, Inf, -Inf, FALSE, TRUE, NaN, NA)",
      "values[[257]] <- 257L",
      "values[[258]] <- 258L",
    ].join("\n")),
    ...queries.flatMap(query => [{ ...find, query }, { ...find, query, recursive: true }]),
  );
  assert.ok(setup.ok, setup.error);
  for (let i = 0; i < results.length; i += 2) {
    const [direct, recursive] = results.slice(i, i + 2);
    assert.ok(direct.ok, direct.error);
    assert.ok(recursive.ok, recursive.error);
    assert.ok(direct.objectFind.matched > 0);
    assert.equal(recursive.objectFind.matched, direct.objectFind.matched);
    assert.deepEqual(recursive.objectFind.matches, direct.objectFind.matches);
  }
});

test("recursive object search follows a fitted model independently of its icon", t => {
  const { run } = fixture(t);
  const [setup, result] = run(
    execute("model <- stats::lm(mpg ~ wt, data = datasets::mtcars); vector <- 1:3"),
    { op: "objectFind", name: "model", query: "qraux", recursive: true },
  );
  assert.ok(setup.ok, setup.error);
  const model = setup.objects.find(x => x.name === "model");
  assert.equal(model.type, "lm");
  assert.equal(model.searchDescendants, true);
  assert.equal(setup.objects.find(x => x.name === "vector").searchDescendants, undefined);
  assert.ok(result.ok, result.error);
  const index = result.objectFind.matches.findIndex(match => match.name === "qraux");
  assert.ok(index >= 0);
  assert.deepEqual(result.objectFind.paths[index].ancestors, ["qr"]);
});

test("global snapshots separate system bindings and keep their table pages pinned", t => {
  const { run } = fixture(t);
  const [start, refresh, random, shown, updated, second, loaded, cleared, end] = run(
    { op: "start" }, { op: "objects" },
    execute("set.seed(42); x <- data.frame(i=1:150)"),
    { op: "table", name: ".Last.value", limit: 1 },
    execute("x <- data.frame(i=-1:-150)"),
    { op: "table", name: ".Last.value", previewID: "4", offset: 100, limit: 1 },
    { op: "load", name: "splines" }, { op: "clearObjects", expectedObjects: ["x"] },
    execute('stopifnot(exists(".Random.seed", inherits=FALSE)); print(42)'),
  );
  for (const reply of [start, refresh, random, updated, loaded, cleared, end]) {
    assert.ok(reply.ok, reply.error);
    assert.ok(reply.environments.includes("package:base"));
    assert.ok(reply.environments.includes("package:stats"));
    assert.ok(reply.environments.every(x => x.startsWith("package:")));
    assert.ok(reply.builtinObjects.every(x => x.builtin));
    assert.ok(reply.objects.every(x => !x.builtin && ![".Last.value", ".Random.seed"].includes(x.name)));
  }
  assert.deepEqual(start.builtinObjects, []);
  assert.deepEqual(refresh.builtinObjects, []);
  assert.deepEqual(random.builtinObjects.map(x => x.name).sort(), [".Last.value", ".Random.seed"]);
  assert.deepEqual(random.objects.map(x => x.name), ["x"]);
  assert.equal(shown.table.previewID, "4");
  assert.deepEqual(second.table.rows, [["101"]]);
  assert.ok(loaded.environments.includes("package:splines"));
  assert.deepEqual(cleared.objects, []);
  assert.deepEqual(cleared.builtinObjects, updated.builtinObjects);
  assert.match(end.output, /\[1\] 42/);
});

test("package variables are isolated, explicitly resolved and read from one table snapshot", t => {
  const { run } = fixture(t);
  const environment = "package:datasets";
  const source = { environment, name: "iris" };
  const pinned = { op: "table", name: "package:datasets::iris", previewID: "8", offset: 100, limit: 1 };
  const [setup, before, refused, resolved, after, columns, inspected, first, changed, next, foreign,
    wrongName, unqualified, choices, global, base, schema, wrongSchema] = run(
    execute('iris <- data.frame(x = -1:-150); marker <- 1'),
    { op: "environment", environment }, { op: "table", ...source },
    { op: "resolveObject", ...source }, { op: "environment", environment },
    { op: "children", ...source }, { op: "inspect", ...source, objectPath: [1] },
    { op: "table", ...source, limit: 1 },
    execute('iris <- data.frame(x = -201:-350)'), pinned,
    { ...pinned, environment: "package:stats" }, { ...pinned, name: "iris" },
    { op: "table", name: "iris", limit: 1 },
    { ...pinned, op: "columnValues", valueColumn: 5 },
    { op: "objects" }, { op: "environment", environment: "package:base" },
    { ...pinned, op: "schema", stableOnly: true, environment },
    { ...pinned, op: "schema", stableOnly: true, environment: "package:stats" },
  );
  for (const reply of [before, resolved, after, columns, inspected, first]) {
    assert.ok(reply.ok, reply.error);
    assert.equal(reply.environment, environment);
  }
  assert.equal(before.objects, undefined);
  assert.equal(before.consoleIndex, undefined);
  assert.ok(before.environmentObjects.every(x => x.builtin));
  assert.equal(before.environmentObjects.find(x => x.name === "iris").binding, "lazy");
  assert.equal(refused.ok, false);
  assert.deepEqual(resolved.objects, setup.objects);
  assert.equal(resolved.resolvedObject.builtin, true);
  assert.equal(resolved.resolvedObject.table, true);
  assert.equal(resolved.resolvedObject.rows, 150);
  assert.equal(after.environmentObjects.find(x => x.name === "iris").type, "data.frame");
  assert.ok(columns.children.every(x => x.builtin));
  assert.equal(columns.children[0].name, "Sepal.Length");
  assert.match(inspected.output, /5\.1/);
  assert.equal(first.table.name, pinned.name);
  assert.equal(first.table.previewID, pinned.previewID);
  assert.equal(first.table.rows[0][0], "5.1");
  assert.equal(next.table.rows[0][0], "6.3");
  assert.equal(foreign.ok, false);
  assert.equal(wrongName.ok, false);
  assert.deepEqual(unqualified.table.rows, [["-201"]]);
  assert.deepEqual(choices.values, ["setosa", "versicolor", "virginica"]);
  assert.equal(schema.environment, environment);
  assert.deepEqual(schema.schema, first.table.columns);
  assert.match(wrongSchema.error, /expired/);
  assert.deepEqual(global.objects, changed.objects);
  assert.ok(base.environmentObjects.some(x => x.name === "c" && x.builtin));
  assert.equal(base.objects, undefined);
});

test("only an explicit package resolution may force a lazy object and refresh global completions", t => {
  const { run } = fixture(t);
  const source = { environment: "package:datasets", name: "iris" };
  const [setup, listed, children, inspect, widget, table, resolved, expanded, opened, checked, page] = run(
    execute('hits <- 0L; pkg <- as.environment("package:datasets"); unlockBinding("iris", pkg); ' +
      'delayedAssign("iris", {hits <<- hits+1L; created <<- list(field=123); ' +
      'list(d=data.frame(i=1:125))}, assign.env=pkg); lockBinding("iris", pkg)'),
    ...["environment", "children", "inspect", "widget", "table"].map(op => ({op, ...source})),
    {op: "resolveObject", ...source}, {op: "children", ...source},
    {op: "table", ...source, objectPath: [1]}, execute('print(hits)'),
    {op: "table", name: "package:datasets::iris[[1]]", previewID: "9", offset: 120},
  );
  assert.ok(setup.ok, setup.error);
  assert.equal(listed.environmentObjects.find(x => x.name === "iris").binding, "lazy");
  for (const result of [children, inspect, widget, table]) assert.equal(result.ok, false);
  assert.equal(resolved.resolvedObject.childCount, 1);
  assert.ok(resolved.objects.some(x => x.name === "created"));
  assert.deepEqual(resolved.consoleIndex.members.find(x => x.name === "created").fields, ["field"]);
  assert.ok(expanded.children[0].table && expanded.children[0].builtin);
  assert.equal(opened.table.name, "package:datasets::iris[[1]]");
  assert.equal(opened.table.previewID, "9");
  assert.equal(page.table.rows[0][0], "121");
  assert.equal(checked.output, "[1] 1\n");
});

test("package rows distinguish namespace-only, attached, detached and unloaded", t => {
  const { run } = fixture(t);
  const replies = run(
    execute("invisible(splines::ns)"),
    { op: "packages" },
    execute("library(splines)"),
    { op: "packages" },
    execute("detach('package:splines')"),
    { op: "packages" },
    execute("unloadNamespace('splines')"),
    { op: "packages" },
  );
  for (const reply of replies) assert.ok(reply.ok, reply.error);
  for (const [i, [attached, namespace]] of [[false,true], [true,true], [false,true], [false,false]].entries()) {
    const snapshot = replies[2 * i];
    assert.equal(snapshot.environments.includes("package:splines"), attached);
    assert.equal(snapshot.namespaces.includes("splines"), namespace);
    const pkg = replies[2 * i + 1].packages.find(item => item.name === "splines");
    assert.equal(pkg.loaded, attached);
    assert.equal(pkg.namespaceOnly, namespace && !attached);
  }
});

test("a matching environment name cannot claim package completion or a successful attachment", t => {
  const { run } = fixture(t);
  const [shadow, blocked, detach, attach] = run(
    execute("invisible(loadNamespace('splines')); attach(list(fake=1), name='package:splines')"),
    { op: "load", name: "splines" },
    execute("stopifnot(!exists('ns',mode='function'));detach('package:splines')"),
    { op: "load", name: "splines" },
  );
  assert.ok(shadow.ok, shadow.error);
  assert.equal(shadow.consoleIndex.packages.find(p => p.name === "splines").attached, false);
  assert.equal(blocked.ok, false);
  assert.match(blocked.error, /environment already uses package:splines/);
  assert.equal(blocked.packages.find(p => p.name === "splines").namespaceOnly, true);
  assert.ok(detach.ok, detach.error);
  assert.ok(attach.ok, attach.error);
  assert.equal(attach.consoleIndex.packages.find(p => p.name === "splines").attached, true);
  assert.ok(attach.packages.find(p => p.name === "splines").loaded);
});

test("package status follows real attachments in the environment picker", t => {
  const { run } = fixture(t);
  const replies = run(
    execute("attach(list(other = 1), name = 'package:splines')"),
    { op: "packages" },
    execute("detach('package:splines'); library(splines)"),
    { op: "packages" },
    execute("detach('package:splines')"),
    { op: "packages" },
  );
  for (const reply of replies) assert.ok(reply.ok, reply.error);
  for (const [i, loaded] of [false, true, false].entries()) {
    assert.equal(replies[2 * i].environments.includes("package:splines"), loaded);
    assert.equal(replies[2 * i + 1].packages.find(pkg => pkg.name === "splines").loaded, loaded);
  }
});

test("environment requests reject fake packages, hidden namespace names and global fallbacks", t => {
  const { run } = fixture(t);
  const invalid = [
    ...[".GlobalEnv", "tools:openide", "base", "package:stats ", "package:jsonlite",
      "package:unattached", "package:stats", "package:splines", "", null, [1]].map(environment => ({op: "environment", environment})),
    {op: "environment"}, {op: "resolveObject", name: "shadow"},
    {op: "resolveObject", environment: "package:utils", name: "shadow"},
    ...["children", "inspect", "widget", "table", "columnValues"].map(op => ({
      op, environment: "package:datasets", name: "shadow", valueColumn: 1,
    })),
  ];
  const [setup, ...results] = run(
    execute('shadow <- data.frame(value=1); hits <- 0L; ' +
      'attach(NULL, name="package:stats"); attach(NULL, name="package:unattached"); ' +
      'fake <- attach(NULL, name="package:jsonlite"); ' +
      'makeActiveBinding("shadow",function() {hits <<- hits+1L; shadow},fake); lockEnvironment(fake)'),
    ...invalid,
    execute('detach("package:stats"); stopifnot(!isNamespaceLoaded("splines")); print(hits)'),
    {op: "resolveObject", environment: "package:stats", name: ".__NAMESPACE__."},
  );
  assert.ok(setup.ok, setup.error);
  for (const label of ["package:stats", "package:unattached", "package:jsonlite"]) assert.ok(!setup.environments.includes(label));
  assert.equal(results.pop().ok, false);
  const restored = results.pop();
  assert.equal(restored.output, "[1] 0\n");
  assert.ok(restored.environments.includes("package:stats"));
  for (const result of results) assert.equal(result.ok, false);
});

test("removeObjects is limited to the confirmed global subset and never forces a binding", t => {
  const { run } = fixture(t);
  const expectedObjects = ["active", "later", "locked", "keep", ".hidden", "主 题"];
  const op = { op: "removeObjects", expectedObjects };
  const remove = { ...op, names: ["active", "later", "主 题"] };
  const invalid = [
    ...[undefined, [], {}, "keep", [1], [null], [""], ["keep", "keep"], ["keep", "unknown"],
      ["keep", "locked"], ["mean"], [".Random.seed"]].map(names => ({ ...op, names })),
    { ...remove, environment: "package:stats" }, { ...remove, expectedObjects: expectedObjects.slice(1) },
    { ...remove, expectedObjects: undefined }, { ...remove, code: "stop('unexpected')" },
    { ...remove, op: "clearObjects" },
  ];
  const [setup, ...results] = run(
    execute('makeActiveBinding("active", function() stop("active forced"), .GlobalEnv); ' +
      'delayedAssign("later", stop("lazy forced")); locked <- 5; lockBinding("locked", .GlobalEnv); ' +
      'keep <- 42; .hidden <- 7; assign("主 题", 123)'),
    ...invalid, remove, remove, { op: "objects" },
    execute("stopifnot(keep == 42, .hidden == 7, locked == 5); print(keep)"),
  );
  assert.ok(setup.ok, setup.error);
  const last = results.pop(), refreshed = results.pop(), stale = results.pop(), removed = results.pop();
  for (const reply of results) {
    assert.equal(reply.ok, false, JSON.stringify(reply));
    assert.deepEqual(reply.objects, setup.objects);
  }
  assert.ok(removed.ok, removed.error);
  assert.deepEqual(removed.objects.map(x => x.name).sort(), [".hidden", "keep", "locked"]);
  assert.equal(stale.ok, false);
  assert.deepEqual(refreshed.objects, removed.objects);
  assert.ok(last.ok, last.error);
  assert.match(last.output, /42/);
});

test("clearObjects validates the entire unlocked global snapshot before removing any bindings", t => {
  const { run } = fixture(t);
  const expectedObjects = ["active", ".hidden", "later", "主 题", "locked"];
  const clear = {op: "clearObjects", expectedObjects};
  const invalid = [undefined, [], {}, "locked", [1], [null], [""], expectedObjects.slice(1),
    expectedObjects.concat("active"), expectedObjects.concat(".Last.value")];
  const [setup, locked, unlocked, ...results] = run(
    execute('set.seed(1); .hidden <- 1; assign("主 题", 2); locked <- 3; ' +
      'makeActiveBinding("active", function() stop("active forced"), .GlobalEnv); ' +
      'delayedAssign("later", stop("lazy forced")); lockBinding("locked", .GlobalEnv)'),
    clear, execute('unlockBinding("locked", .GlobalEnv)'),
    ...invalid.map(expectedObjects => ({...clear, expectedObjects})),
    {...clear, environment: "package:base"}, {...clear, environment: null}, {...clear, name:"locked"},
    clear, {op:"objects"}, execute("print(6 * 7)"),
  );
  assert.ok(setup.ok, setup.error);
  assert.equal(locked.ok, false);
  assert.match(locked.error, /locked/);
  assert.deepEqual(locked.objects, setup.objects);
  assert.ok(unlocked.ok, unlocked.error);
  const end = results.pop(), refreshed = results.pop(), cleared = results.pop();
  for (const reply of results) {
    assert.equal(reply.ok, false);
    assert.deepEqual(reply.objects, unlocked.objects);
  }
  assert.ok(cleared.ok, cleared.error);
  assert.deepEqual(cleared.objects, []);
  assert.deepEqual(refreshed.objects, []);
  assert.deepEqual(cleared.builtinObjects, unlocked.builtinObjects);
  assert.deepEqual(cleared.consoleIndex.members, []);
  assert.equal(end.output, "[1] 42\n");
});

test("jsonlite-only browsing preserves lazy global and package bindings", t => {
  const { run } = fixture(t, "", {baseLibraries:true});
  const source = {environment:"package:datasets", name:"iris"};
  const [created, refreshed, list, resolved, fields, opened, checked] = run(
    execute('hits <- 0L; x <- data.frame(a=1); delayedAssign("lazy", {hits <<- hits + 1; 2})'),
    {op:"objects"}, {op:"environment", ...source}, {op:"resolveObject", ...source},
    {op:"children", ...source}, {op:"table", ...source, limit:1}, execute("print(hits)"),
  );
  assert.ok(created.ok, created.error);
  assert.equal(refreshed.objects.find(x => x.name === "x").table, true);
  assert.equal(refreshed.objects.find(x => x.name === "lazy").binding, "lazy");
  assert.equal(list.environmentObjects.find(x => x.name === "iris").binding, "lazy");
  assert.equal(resolved.resolvedObject.rows, 150);
  assert.equal(fields.children.length, 5);
  assert.equal(opened.table.rows[0][0], "5.1");
  assert.equal(checked.output, "[1] 0\n");
});

test("vector export keeps bounded native plot snapshots and rejects callback or raster content", t => {
  const { run, output } = fixture(t);
  const [plots, invalid, forged, large, raster, custom, grid, idle] = run(
    execute('for (i in 1:26) plot(1:3, type="l", main=as.character(i))'),
    { op: "exportPlot", name: "../plot-invalid.png", format: "svg" },
    { op: "exportPlot", name: "current.png", format: "pdf", code: "injected <- TRUE" },
    execute('plot(seq_len(180000), type="l")'),
    execute('plot(1:5); rasterImage(matrix("red", 2, 2), 1, 1, 2, 2)'),
    execute('plot(1:3); recordGraphics(points(2,2), list(), .GlobalEnv)'),
    execute('grid::grid.newpage(); grid::grid.text("grid")'),
    execute('stopifnot(!exists("injected")); cat("still alive")'),
  );
  assert.equal(plots.plots.length, 26);
  assert.equal(Object.keys(plots.vectorPlots).length, 25);
  assert.deepEqual(plots.vectorPlotReasons, {});
  assert.equal(plots.vectorPlots[basename(plots.plots[0])], undefined);
  assert.ok(plots.vectorPlots[basename(plots.plots.at(-1))].includes("pdf"));
  assert.equal(invalid.ok, false);
  assert.equal(forged.ok, false);
  for (const [reply, reason] of [[large, "size"], [raster, "raster"], [custom, "unsupported"], [grid, "unsupported"]]) {
    assert.ok(reply.ok, reply.error);
    const key = basename(reply.plots.at(-1));
    assert.equal(reply.vectorPlots[key], undefined);
    assert.equal(reply.vectorPlotReasons[key], reason);
  }
  assert.equal(idle.output, "still alive");
  assert.deepEqual(idle.vectorPlots, grid.vectorPlots);
  assert.equal(readdirSync(output).some(file => /\.(pdf|svg)$/.test(file)), false);
});

test("base vector export survives grid pages without duplicating or replaying them", { timeout: 40000 }, async t => {
  const { open, project } = fixture(t);
  const session = open();
  const draw = async code => {
    const reply = await session.send(execute(code));
    assert.ok(reply.ok, reply.error);
    assert.equal(reply.plots.length, 1, "one drawing must add one history entry");
    return [reply, basename(reply.plots[0])];
  };
  try {
    const [base, first] = await draw("plot(1:4)");
    assert.ok(base.vectorPlots[first].includes("pdf"));
    const [grid, second] = await draw(`
      drawDetails.tracked <- function(x, recording) {
        cat("draw", file = "grid-hits", append = TRUE)
        grid::grid.text("grid")
      }
      grid::grid.newpage()
      grid::grid.draw(grid::grob(cl = "tracked"))`);
    assert.equal(grid.vectorPlotReasons[second], "unsupported");
    assert.ok(grid.vectorPlots[first].includes("pdf"));
    const [page, third] = await draw("plot(5:8, type = 'l')");
    const hits = readFileSync(join(project, "grid-hits"), "utf8");
    assert.ok(hits.length > 0);
    assert.ok(page.vectorPlots[third].includes("pdf"));
    for (const format of page.vectorPlots[third]) {
      const exported = await session.send({ op: "exportPlot", name: third, format });
      assert.ok(exported.ok, exported.error);
      assert.ok(readFileSync(exported.plotExport).length > 100);
    }
    assert.equal(readFileSync(join(project, "grid-hits"), "utf8"), hits);
    const [mixed, fourth] = await draw('plot(2:5); grid::grid.text("overlay")');
    assert.equal(mixed.vectorPlotReasons[fourth], "unsupported");
    const rejected = await session.send({ op: "exportPlot", name: fourth, format: "pdf" });
    assert.equal(rejected.ok, false);
  } finally {
    await session.stop();
  }
});

test("a base plot following ggplot2 exports without replaying the gtable", { timeout: 40000 }, async t => {
  const session = fixture(t).open();
  try {
    const available = await session.send(execute('cat(requireNamespace("ggplot2", quietly = TRUE))'));
    assert.ok(available.ok, available.error);
    if (available.output.trim() !== "TRUE") return t.skip("requires ggplot2");
    const gg = await session.send(execute('print(ggplot2::ggplot(mtcars, ggplot2::aes(wt, mpg)) + ggplot2::geom_point())'));
    assert.ok(gg.ok, gg.error);
    assert.equal(gg.plots.length, 1);
    const ggName = basename(gg.plots[0]);
    if (gg.vectorPlots[ggName]) assertGGPlotFormats(gg, ggName);
    else assert.equal(gg.vectorPlotReasons[ggName], "unsupported");
    const page = await session.send(execute("plot(1:3, type = 'l')"));
    assert.ok(page.ok, page.error);
    assert.equal(page.plots.length, 1);
    const name = basename(page.plots[0]);
    assert.ok(page.vectorPlots[name].includes("pdf"));
    const exported = await session.send({ op: "exportPlot", name, format: "pdf", width: 4, height: 3 });
    assert.ok(exported.ok, exported.error);
    assertPagePoints(pdfPagePoints(exported.plotExport), 4, 3);
  } finally {
    await session.stop();
  }
});

function assertGGPlotFormats(reply, name) {
  const pdf = reply.wholePointPDFs.includes(name);
  assert.deepEqual(reply.vectorPlots[name], pdf ? ["svg", "pdf"] : ["svg"]);
  return pdf;
}

test("ggplot PDF uses the cached SVG and checks its converter again on export", { timeout: 60000 }, async t => {
  const { open, project } = fixture(t);
  const session = open();
  try {
    if (!await hasGGPlotCapture(session)) return t.skip("requires ggplot2, Cairo and png");
    const canConvert = await session.send(execute('cat(length(find.package("rsvg", quiet = TRUE)) == 1L)'));
    assert.ok(canConvert.ok, canConvert.error);
    const draw = await session.send(execute(`
      library(ggplot2)
      set.seed(21)
      g <- ggplot(mtcars, aes(wt, mpg)) + geom_point(alpha = 0.25, size = 4) +
        theme_void() + theme(plot.background = element_rect(fill = "transparent", colour = NA))
      print(g)
      rng <- .Random.seed
      attached <- search()
      current <- dev.cur()`));
    assert.ok(draw.ok, draw.error);
    const name = basename(draw.plots[0]);
    const png = readFileSync(draw.plots[0]);
    const request = { op: "exportPlot", name, format: "pdf" };
    const available = canConvert.output.trim() === "TRUE";
    assert.equal(assertGGPlotFormats(draw, name), available);
    if (!available) {
      assert.equal((await session.send(request)).ok, false);
      assert.ok((await session.send({ ...request, format: "svg" })).ok);
      return;
    }

    const hook = await session.send(execute(`
      stopifnot(!"rsvg" %in% loadedNamespaces())
      ev <- packageEvent("rsvg", "onLoad")
      old <- getHook(ev)
      setHook(ev, function(...) cat("ran", file = "hook"))`));
    assert.ok(hook.ok, hook.error);
    assert.equal(assertGGPlotFormats(hook, name), false);
    assert.equal((await session.send(request)).ok, false);
    assert.ok((await session.send({ ...request, format: "svg" })).ok);
    assert.equal(existsSync(join(project, "hook")), false);

    const shadow = await session.send(execute(`
      setHook(ev, old, action = "replace")
      libs <- .libPaths()
      dir.create("project-lib")
      stopifnot(file.copy(find.package("rsvg"), "project-lib", recursive = TRUE))
      .libPaths(c("project-lib", libs))`));
    assert.ok(shadow.ok, shadow.error);
    assert.equal(assertGGPlotFormats(shadow, name), false);
    assert.equal((await session.send(request)).ok, false);

    const ready = await session.send(execute(`
      .libPaths(libs)
      stopifnot(!"rsvg" %in% loadedNamespaces())
      # Any attempt to print the chart again is an error.
      print.ggplot <- function(...) stop("unexpected redraw")
      rm(g)`));
    assert.ok(ready.ok, ready.error);
    assert.equal(assertGGPlotFormats(ready, name), true);
    for (const [size, expected] of [[{}, [648, 432]], [{width: 8.27, height: 11.69}, [595, 842]]]) {
      const exported = await session.send({ ...request, ...size });
      assert.ok(exported.ok, exported.error);
      assert.deepEqual(pdfPagePoints(exported.plotExport), expected);
      const data = readFileSync(exported.plotExport, "latin1");
      assert.match(data, /^%PDF-/);
      assert.doesNotMatch(data, /\/Subtype\s*\/Image\b/);
    }
    assert.deepEqual(readFileSync(draw.plots[0]), png);
    const unchanged = await session.send(execute(`
      stopifnot("rsvg" %in% loadedNamespaces(), identical(.Random.seed, rng),
                identical(attached, search()), identical(current, dev.cur()))`));
    assert.ok(unchanged.ok, unchanged.error);
  } finally {
    await session.stop();
  }
});

async function hasGGPlotCapture(session) {
  const available = await session.send(execute(`
    cat(isTRUE(capabilities("cairo")) && all(vapply(c("ggplot2", "Cairo", "png"),
      function(pkg) length(find.package(pkg, quiet = TRUE)) > 0L, logical(1L))))`));
  assert.ok(available.ok, available.error);
  return available.output.trim() === "TRUE";
}

test("ggplot SVG keeps native pixels, transparency and earlier pages without replaying a grob", { timeout: 60000 }, async t => {
  const { open, project } = fixture(t);
  const session = open();
  try {
    if (!await hasGGPlotCapture(session)) return t.skip("requires ggplot2, Cairo and png");
    const draw = await session.send(execute(`
      library(ggplot2)
      library(grid)
      g <- ggplot(mtcars, aes(wt, mpg)) + geom_point(alpha = 0.25, size = 4) +
        theme_void() + theme(plot.background = element_rect(fill = "transparent", colour = NA))
      set.seed(77)
      rng <- .Random.seed
      attached <- search()
      print(g)
      stopifnot(identical(rng, .Random.seed), identical(attached, search()),
                isTRUE(all.equal(dev.size("in"), c(9, 6))))`));
    assert.ok(draw.ok, draw.error);
    assert.equal(draw.plots.length, 1);
    const name = basename(draw.plots[0]);
    const png = readFileSync(draw.plots[0]);
    assert.deepEqual([png.readUInt32BE(16), png.readUInt32BE(20)], [1080, 720]);
    const pdf = assertGGPlotFormats(draw, name);
    const request = { op: "exportPlot", name, format: "svg", width: 8.27, height: 11.69 };
    const vector = await session.send(request);
    assert.ok(vector.ok, vector.error);
    const svg = readFileSync(vector.plotExport, "utf8");
    assertPagePoints(svgPagePoints(vector.plotExport), 8.27, 11.69);
    assert.ok(svg.includes("<path ") && !svg.includes("<image "));
    assert.match(svg, /opacity[=:"\s]+0\.25/);
    assert.equal((await session.send({ ...request, format: "pdf" })).ok, pdf);
    const mixed = await session.send(execute('grid::grid.text("new layer")'));
    assert.ok(mixed.ok, mixed.error);
    assert.equal(mixed.vectorPlots[basename(mixed.plots[0])], undefined);
    const custom = await session.send(execute(`
      drawDetails.tracked <- function(x, recording) {
        cat("x", file = "calls", append = TRUE)
        grid::grid.text("custom")
      }
      print(g + annotation_custom(grob(cl = "tracked")))`));
    assert.ok(custom.ok, custom.error);
    const customName = basename(custom.plots[0]);
    assert.equal(custom.vectorPlotReasons[customName], "unsupported");
    const callback = join(project, "calls");
    const hits = readFileSync(callback, "utf8");
    assert.ok(hits.length > 0 && hits.length <= 2);
    assert.equal((await session.send({ ...request, name: customName })).ok, false);
    const earlier = await session.send(request);
    assert.ok(earlier.ok, earlier.error);
    assert.equal(readFileSync(earlier.plotExport, "utf8"), svg);
    assert.deepEqual(readFileSync(draw.plots[0]), png);
    assert.equal(readFileSync(callback, "utf8"), hits);
    const raster = await session.send(execute('print(g + annotation_raster(matrix("red", 2, 3), 2, 4, 10, 30))'));
    assert.ok(raster.ok, raster.error);
    assert.equal(raster.vectorPlots[basename(raster.plots[0])], undefined);
    assert.ok(readFileSync(raster.plots[0]).length > 100);
  } finally {
    await session.stop();
  }
});

test("ggplot capture leaves existing devices, load hooks and new project libraries alone", { timeout: 60000 }, async t => {
  const { open, project } = fixture(t);
  const session = open();
  try {
    if (!await hasGGPlotCapture(session)) return t.skip("requires ggplot2, Cairo and png");
    const plot = async code => {
      const reply = await session.send(execute(code));
      assert.ok(reply.ok, reply.error);
      assert.equal(reply.plots.length, 1);
      assert.ok(readFileSync(reply.plots[0]).length > 100);
      assert.equal(reply.vectorPlots[basename(reply.plots[0])], undefined);
    };
    const base = await session.send(execute(`
      library(ggplot2)
      g <- ggplot(mtcars, aes(wt, mpg)) + geom_point()
      plot(1:4)
      original <- dev.cur()
      stopifnot(!"Cairo" %in% loadedNamespaces())`));
    assert.ok(base.ok, base.error);
    await plot('print(g); stopifnot(identical(original, dev.cur()))');
    await plot(`
      invisible(dev.off())
      hook <- packageEvent("Cairo", "onLoad")
      old <- getHook(hook)
      setHook(hook, function(...) cat("hook", file = "loaded"))
      print(g)
      stopifnot(!"Cairo" %in% loadedNamespaces())`);
    assert.equal(existsSync(join(project, "loaded")), false);
    await plot(`
      invisible(dev.off())
      setHook(hook, old, action = "replace")
      dir.create("project-lib")
      stopifnot(file.copy(find.package("Cairo"), "project-lib", recursive = TRUE))
      .libPaths(c("project-lib", .libPaths()))
      print(g)
      stopifnot(!"Cairo" %in% loadedNamespaces())`);
  } finally {
    await session.stop();
  }
});

test("ggplot capture rejects load hooks registered before the dispatcher starts", { timeout: 40000 }, async t => {
  const { open, project } = fixture(t);
  const session = open('setHook(packageEvent("png", "onLoad"), function(...) cat("hook", file = "loaded"))');
  try {
    if (!await hasGGPlotCapture(session)) return t.skip("requires ggplot2, Cairo and png");
    const page = await session.send(execute(`
      library(ggplot2)
      print(ggplot(mtcars, aes(wt, mpg)) + geom_point())
      stopifnot(!any(c("png", "Cairo") %in% loadedNamespaces()))`));
    assert.ok(page.ok, page.error);
    assert.equal(page.plots.length, 1);
    assert.ok(readFileSync(page.plots[0]).length > 100);
    assert.equal(page.vectorPlots[basename(page.plots[0])], undefined);
    assert.equal(existsSync(join(project, "loaded")), false);
  } finally {
    await session.stop();
  }
});

test("vector export request carries the chosen page size in inches", { timeout: 40000 }, async t => {
  const { open } = fixture(t);
  const session = open();
  try {
    const plotted = await session.send(execute(`draws <- 0
draw <- function() { draws <<- draws + 1; plot(1:4, type = "l") }
draw()`));
    assert.ok(plotted.ok, plotted.error);
    assert.equal(plotted.plots.length, 1);
    const name = basename(plotted.plots[0]);
    const formats = plotted.vectorPlots[name];
    assert.ok(Array.isArray(formats) && formats.includes("pdf"), JSON.stringify(plotted.vectorPlots));
    const pdf = await session.send({ op: "exportPlot", name, format: "pdf", width: 4, height: 3 });
    assert.ok(pdf.ok, pdf.error);
    assertPagePoints(pdfPagePoints(pdf.plotExport), 4, 3);
    if (formats.includes("svg")) {
      const svg = await session.send({ op: "exportPlot", name, format: "svg", width: 8.5, height: 11 });
      assert.ok(svg.ok, svg.error);
      assertPagePoints(svgPagePoints(svg.plotExport), 8.5, 11);
    }
    const recorded = await session.send({ op: "exportPlot", name, format: "pdf" });
    assert.ok(recorded.ok, recorded.error);
    assertPagePoints(pdfPagePoints(recorded.plotExport), 9, 6);
    const half = await session.send({ op: "exportPlot", name, format: "pdf", width: 4 });
    assert.equal(half.ok, false);
    const tiny = await session.send({ op: "exportPlot", name, format: "pdf", width: 0.001, height: 3 });
    assert.equal(tiny.ok, false);
    const counted = await session.send(execute("cat(draws)"));
    assert.equal(String(counted.output).trim(), "1");
  } finally {
    await session.stop();
  }
});

test("SVG export preserves fractional page dimensions and native vector geometry", { timeout: 40000 }, async t => {
  const { open, output } = fixture(t);
  const session = open();
  try {
    const plotted = await session.send(execute('options(OutDec = ","); plot(rep(0:1, 3000), type = "l")'));
    assert.ok(plotted.ok, plotted.error);
    const name = basename(plotted.plots[0]);
    if (!plotted.vectorPlots[name].includes("svg")) return t.skip("R has no Cairo SVG device");
    const width = 8.27, height = 11.69;
    const svg = await session.send({ op: "exportPlot", name, format: "svg", width, height });
    assert.ok(svg.ok, svg.error);
    assertPagePoints(svgPagePoints(svg.plotExport), width, height);
    const text = readFileSync(svg.plotExport, "utf8");
    const root = text.match(/<svg\s[^>]*>/)?.[0] ?? "";
    const box = root.match(/\sviewBox="0 0 ([\d.]+) ([\d.]+)"/);
    assert.ok(box, root);
    // Cairo may round the drawing surface to integer points. Its coordinates
    // must remain in that space even when the physical page uses fractions.
    assert.ok(Math.abs(Number(box[1]) - width * 72) < 1 && Math.abs(Number(box[2]) - height * 72) < 1, root);
    assert.ok(text.includes("<path ") && !text.includes("<image ") && text.trimEnd().endsWith("</svg>"));
    assert.deepEqual(readdirSync(output).filter(file => file.endsWith(".svg")), [basename(svg.plotExport)]);
  } finally {
    await session.stop();
  }
});

test("plot source returns the recorded line only while the document version still matches", { timeout: 40000 }, async t => {
  const { project, open } = fixture(t);
  const secret = "秘密标记";
  writeFileSync(join(project, "analysis.R"), `# ${secret}\ndraws <- 999\nplot(1:4)\n`);
  writeFileSync(join(dirname(project), "secret.R"), `${secret}\n`);
  const session = open();
  const replies = [];
  const send = async request => {
    const reply = await session.send(request);
    replies.push(reply);
    return reply;
  };
  try {
    const plotted = await send({
      ...execute('draws <- 1; plot(1:4, type = "l"); plot(2:5, type = "l")'),
      plotSource: { path: "analysis.R", line: 2, version: "v1" },
    });
    assert.ok(plotted.ok, plotted.error);
    assert.equal(plotted.plots.length, 2);
    const names = plotted.plots.map(file => basename(file));
    const png = readFileSync(plotted.plots[0]);
    const located = [];
    for (const name of names) {
      const reply = await send({ op: "plotSource", name, version: "v1" });
      assert.ok(reply.ok, reply.error);
      located.push(reply.plotSource);
    }
    assert.deepEqual(located, names.map(() => ({ found: true, stale: false, path: "analysis.R", line: 2, version: "v1" })));
    const stale = await send({ op: "plotSource", name: names[0], version: "v2" });
    assert.ok(stale.ok, stale.error);
    assert.deepEqual(stale.plotSource, { found: true, stale: true, path: "analysis.R" });
    const injected = await send({ op: "plotSource", name: names[0], version: "v1", code: "injected <- TRUE" });
    assert.equal(injected.ok, false);
    assert.match(injected.error, /does not rerun drawing code/);
    const rewritten = await send(execute('writeLines("新秘密\\n", "analysis.R")'));
    assert.ok(rewritten.ok, rewritten.error);
    const reread = await send({ op: "plotSource", name: names[0], version: "v1" });
    assert.deepEqual(reread.plotSource, { found: true, stale: false, path: "analysis.R", line: 2, version: "v1" });
    const removed = await send(execute('file.remove("analysis.R")'));
    assert.ok(removed.ok, removed.error);
    const missing = await send({ op: "plotSource", name: names[0], version: "v1" });
    assert.ok(missing.ok, missing.error);
    assert.deepEqual(missing.plotSource, { found: false });
    assert.deepEqual(readFileSync(plotted.plots[0]), png);
    const outside = await send({
      ...execute('outside <- 1; plot(1:3, type = "l")'),
      plotSource: { path: "../secret.R", line: 1, version: "v1" },
    });
    assert.ok(outside.ok, outside.error);
    assert.equal(outside.plots.length, 1);
    const hidden = await send({ op: "plotSource", name: basename(outside.plots[0]), version: "v1" });
    assert.deepEqual(hidden.plotSource, { found: false });
    const escaped = await send({ op: "plotSource", name: "../secret.R", version: "v1" });
    assert.equal(escaped.ok, false);
    assert.match(escaped.error, /Unknown plot/);
    const malformed = await send({
      ...execute("ran <- 1; plot(1:2, type = 'l')"),
      plotSource: { path: "analysis.R", line: "bad", version: "v1" },
    });
    assert.equal(malformed.ok, false);
    assert.match(malformed.error, /Invalid plot source/);
    assert.equal(malformed.plots.length, 0);
    const state = await send(execute('cat(draws, exists("injected"), exists("ran"), exists("outside"), sep = "|")'));
    assert.equal(state.output, "1|FALSE|FALSE|TRUE");
    assert.equal(readFileSync(plotted.plots[0]).subarray(0, 8).toString("hex"), "89504e470d0a1a0a");
    assert.doesNotMatch(JSON.stringify(replies), /秘密标记|新秘密|draws <- 999/);
  } finally {
    await session.stop();
  }
});

test("numeric and duration intervals validate offscreen bounds before returning an empty page", t => {
  const { run } = fixture(t);
  const page = (column, value, upper) => ({
    op: "table", name: "ranges", columnLimit: 1, filters: [{ column, op: "between", value, upper }],
  });
  const [setup, inclusive, equal, negative, duration, ...invalid] = run(
    execute(`ranges <- data.frame(id=1:5, amount=c(2,10,100,-1,NA))
      ranges$elapsed <- structure(c(2,10,100,-1,NA), units="secs", class=c("hms", "difftime"))
      empty <- ranges[0L,]`),
    page(2, "2e0", "10"), page(2, "1e+2", "100"), page(2, "-2", "1"),
    page(3, "-00:00:01", "00:00:10"),
    page(2, "15", "14"), page(3, "00:00:10", "-00:00:01"),
    page(2, "2", undefined), page(2, "2", "Inf"), page(2, "bad", "2"),
    { ...page(2, "15", "14"), op: "columnValues", valueColumn: 1 },
    { ...page(2, "15", "14"), filters: [{ column: 1, op: "lt", value: "0" }, ...page(2, "15", "14").filters] },
    { ...page(2, "15", "14"), op: "queryCode" },
    { ...page(2, "15", "14"), op: "columnValues", name: "empty", valueColumn: 1 },
    { ...page(3, "00:00:02", "00:00:01"), op: "columnValues", name: "empty", valueColumn: 1 },
  );
  for (const reply of [setup, inclusive, equal, negative, duration]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(inclusive.table.sourceRows, [1, 2]);
  assert.deepEqual(equal.table.sourceRows, [3]);
  assert.deepEqual(negative.table.sourceRows, [4]);
  assert.deepEqual(duration.table.sourceRows, [1, 2, 4]);
  for (const [i, reply] of invalid.entries()) {
    assert.equal(reply.ok, false, `invalid case ${i} accepted`);
    assert.equal(reply.table, undefined);
    if (i < 2 || i >= 5) assert.match(reply.error, /reversed/i);
  }
});

test("three-part POSIXct zones agree in the grid, value picker, filters and copied wide searches", t => {
  const { run, project, env } = fixture(t, "", { env: { TZ: "UTC" } });
  const setup = [
    'stamp <- as.POSIXct("2024-03-10 06:59:59", tz="UTC") + c(0,1,NA_real_)',
    'events <- data.frame(id=1:3, local=stamp, utc=stamp)',
    'attr(events$local,"tzone") <- c("America/New_York","EST","EDT")',
    'wide <- cbind(events, as.data.frame(matrix(0, nrow=3, ncol=6)))',
    'ambient <- wide',
    'attr(ambient$utc,"tzone") <- NULL',
  ].join("\n");
  const wall = "2024-03-10 03:00:00";
  const conditions = { filters: [{ column: 2, op: "eq", value: wall }] };
  const [ready, page, picker, filtered, ...requests] = run(
    execute(setup),
    { op: "table", name: "events" },
    { op: "columnValues", name: "events", valueColumn: 2 },
    { op: "table", name: "events", ...conditions },
    { op: "queryCode", name: "events", ...conditions },
    ...["events", "wide", "ambient"].map(name => ({ op: "queryCode", name, query: wall })),
    { op: "queryCode", name: "ambient", query: "2024-03-10 07:00:00" },
  );
  for (const reply of [ready, page, picker, filtered, ...requests]) assert.ok(reply.ok, reply.error);
  assert.equal(page.table.columns[1].timeZone, "America/New_York");
  assert.deepEqual(page.table.rows.map(row => row[1]), ["2024-03-10 01:59:59", wall, null]);
  assert.deepEqual(picker.values, ["2024-03-10 01:59:59", wall]);
  assert.deepEqual(filtered.table.sourceRows, [2]);
  const lines = requests.map(r => "stopifnot(identical(rownames(" + r.queryCode + "), '2'))");
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env: { ...env, TZ: "Asia/Shanghai" }, input: [setup, ...lines].join("\n"),
    encoding: "utf8", timeout: 30000,
  });
  assert.ifError(replay.error);
  assert.equal(replay.status, 0, replay.stderr);
});

test("wall-time metadata, guarded reads and value selection follow the R column time zone", t => {
  const { run } = fixture(t, "", { env: { TZ: "UTC" } });
  const source = { op: "table", name: "events" };
  const field = { name: "seen", type: "POSIXct", storage: "double", timeZone: "Asia/Shanghai" };
  const guard = { column: 2, ...field };
  const filter = { column: 2, op: "between", value: "2024-02-29 00:00:00", upper: "2024-02-29 23:59:59" };
  const guarded = { ...source, columnGuards: [guard], filters: [filter], refresh: true };
  const pinned = { ...source, columnLimit: 1, pinColumns: [{ column: 2, field }] };
  const [setup, page, schema, values, both, last, pin, invalid, changed, next, rejected, unpinned] = run(
    execute(`utc <- as.POSIXct("2024-02-28 16:00:00", tz="UTC") + c(0,86399,86400,NA_real_)
      seen <- utc
      attr(seen, "tzone") <- "Asia/Shanghai"
      events <- data.frame(id=1:4, seen=seen, day=as.Date(seen, tz="Asia/Shanghai"), local=utc)
      attr(events$local, "tzone") <- NULL
      events$lt <- as.POSIXlt(seen, tz="Asia/Shanghai")`),
    source, { ...source, op: "schema", stableOnly: true },
    { ...source, op: "columnValues", valueColumn: 2 }, guarded,
    { ...source, filters: [{ column: 2, op: "in", values: [filter.upper] }] }, pinned,
    { ...source, filters: [{ column: 3, op: "eq", value: "2023-02-29" }] },
    execute('Sys.setenv(TZ="America/New_York"); attr(events$seen, "tzone") <- "UTC"'),
    source, guarded, pinned);
  for (const r of [setup,page,schema,values,both,last,pin,changed,next,rejected,unpinned]) assert.ok(r.ok, r.error);
  assert.deepEqual(page.table.columns[1], field);
  assert.equal(page.table.columns[2].timeZone, undefined);
  assert.equal(page.table.columns[3].timeZone, "UTC");
  assert.equal(page.table.columns[4].timeZone, "Asia/Shanghai");
  assert.deepEqual(schema.schema, page.table.columns);
  assert.deepEqual(page.table.rows[0].slice(1), [filter.value, "2024-02-29", "2024-02-28 16:00:00", filter.value]);
  assert.deepEqual(values.values, [filter.value, filter.upper, "2024-03-01 00:00:00"]);
  assert.deepEqual(both.table.sourceRows, [1, 2]);
  assert.deepEqual(last.table.sourceRows, [2]);
  assert.deepEqual(pin.table.pinColumns[0].field, field);
  assert.equal(invalid.ok, false);
  assert.equal(next.table.columns[1].timeZone, "UTC");
  assert.equal(next.table.columns[3].timeZone, "America/New_York");
  assert.equal(next.table.rows[0][1], "2024-02-28 16:00:00");
  assert.equal(next.table.rows[0][3], "2024-02-28 11:00:00");
  assert.deepEqual(rejected.table.rejectedColumns, [2]);
  assert.equal(rejected.table.total, 4);
  assert.deepEqual(unpinned.table.pinColumns ?? [], []);
});

test("date comparisons reject impossible calendar dates and reversed bounds even on another page", t => {
  const { run } = fixture(t);
  const requests = [
    { op: "between", value: "2025-02-29", upper: "2025-03-01" },
    { op: "gt", value: "2025-04-31" },
    { op: "between", value: "2025-03-02", upper: "2025-03-01" }
  ].map(filter => ({ op: "table", name: "x", columnOffset: 1, filters: [{ column: 1, ...filter }] }));
  const [, ...replies] = run(execute('x <- data.frame(day=as.Date("2025-03-01"), a=1)'), ...requests);
  for (const reply of replies) assert.equal(reply.ok, false);
});

test("console index keeps empty, single and wide names as ordered arrays across executions", t => {
  const { run } = fixture(t);
  const [small, wide, again] = run(
    execute('f0 <- function() 42L; f1 <- function(参数) 参数; one <- list("净 额"=1L)'),
    execute('rm(f0, f1, one); a <- as.list(seq_len(4097L)); names(a) <- paste0("列", seq_along(a)); b <- a'),
    execute("print(42L)")
  );
  for (const reply of [small, wide, again]) assert.ok(reply.ok, reply.error);
  const members = small.consoleIndex.members;
  assert.deepEqual(members.find(x => x.name === "f0").arguments, []);
  assert.deepEqual(members.find(x => x.name === "f1").arguments, ["参数"]);
  assert.deepEqual(members.find(x => x.name === "one").fields, ["净 额"]);
  const keys = Array.from({ length: 4096 }, (_, i) => "列" + (i + 1));
  for (const reply of [wide, again]) {
    for (const name of ["a", "b"]) {
      assert.deepEqual(reply.consoleIndex.members.find(x => x.name === name).fields, keys);
    }
  }
  assert.equal(again.output.trim(), "[1] 42");
});

test("console index follows packages and members without evaluating user code", t => {
  const {run} = fixture(t);
  const [start, created, refreshed, removed, changed] = run(
    {op:"start"},
    execute(`df <- data.frame("odd name"=1, check.names=FALSE)
      f <- function(abc, z = stop("no forcing")) abc
      x <- list(key=1, "字段"=2)
      names.sneaky <- function(x) stop("no names dispatch")
      class(x) <- "sneaky"
      makeActiveBinding("danger", function() stop("active binding"), .GlobalEnv)`),
    {op:"objects"}, execute("rm(df, f)"), execute("library(splines)")
  );
  for (const reply of [start,created,refreshed,removed,changed]) {
    assert.ok(reply.ok,reply.error);
    assert.ok(Array.isArray(reply.consoleIndex.members));
  }
  assert.ok(start.consoleIndex.packages.find(p => p.name === "stats" && p.attached).exports.includes("rnorm"));
  assert.deepEqual(created.consoleIndex.members.find(x => x.name === "df").fields, ["odd name"]);
  assert.deepEqual(created.consoleIndex.members.find(x => x.name === "f").arguments, ["abc","z"]);
  assert.deepEqual(created.consoleIndex.members.find(x => x.name === "x").fields, ["key","字段"]);
  assert.equal(created.consoleIndex.members.some(x => x.name === "danger"), false);
  assert.equal(refreshed.consoleIndex.packages, undefined);
  assert.equal(removed.consoleIndex.members.some(x => x.name === "df" || x.name === "f"), false);
  assert.ok(changed.consoleIndex.packages.find(p => p.name === "splines" && p.attached).exports.includes("bs"));
});

test("indexed matrix pages and copied queries preserve source positions before slicing", t => {
  const { run } = fixture(t);
  const setup = execute([
    "m <- cbind(id=1:6, rows=11:16, columns=21:26)",
    "clock <- stats::ts(m)",
    "blank <- matrix(integer(), ncol=2L, dimnames=list(NULL, c('a', 'b')))",
    "custom <- structure(m, class='privateMatrix')",
    'registerS3method("[", "privateMatrix", function(...) stop("unexpected custom subset"), envir=baseenv())',
    'if (requireNamespace("zoo", quietly=TRUE)) { z <- zoo::zoo(m); z0 <- zoo::zoo(blank) }',
    'if (requireNamespace("xts", quietly=TRUE)) { xt <- xts::xts(m, order.by=as.Date("2000-01-01")+1:6); xt0 <- xts::xts(blank, order.by=as.Date(character())) }',
    'cat(paste(intersect(c("clock", "z", "xt"), ls()), collapse=","))',
  ].join("\n"));
  const [available, refused] = run(setup, { op: "queryCode", name: "custom" });
  assert.ok(available.ok, available.error);
  assert.equal(refused.ok, false);
  assert.equal(refused.errorCode, "queryMatrixType");
  assert.equal(refused.queryCode, undefined);
  const names = available.output.trim().split(",");
  assert.equal(names[0], "clock");
  const sorted = { filters: [{ column: 1, op: "ge", value: "2" }], sortColumn: 1, descending: true };
  const blanks = ["blank", ...names.slice(1).map(name => name + "0")];
  const [, ...pages] = run(setup, ...names.flatMap(name => [
    { op: "table", name, ...sorted, columnLimit: 3, limit: 3, offset: 1 },
    { op: "columnValues", name, valueColumn: 3, ...sorted },
    { op: "queryCode", name, ...sorted },
    { op: "table", name, ...sorted, limit: 1, offset: 9 },
  ]), ...blanks.flatMap(name => [{ op: "table", name, ...sorted }, { op: "queryCode", name, ...sorted }]));
  const scripts = names.map((name, i) => {
    const [page, choices, code, empty] = pages.slice(i * 4, i * 4 + 4);
    for (const r of [page, choices, code, empty]) assert.ok(r.ok, name + " " + r.error);
    assert.deepEqual(page.table.sourceRows, [5, 4, 3]);
    assert.deepEqual(page.table.rows, [["5","15","25"],["4","14","24"],["3","13","23"]]);
    assert.deepEqual(choices.values, ["22","23","24","25","26"]);
    assert.deepEqual(empty.table.rows, []);
    return execute("m2 <- " + code.queryCode +
      "\nstopifnot(identical(dim(m2), c(5L,3L)), identical(m2[,1L], 6:2)," +
      " identical(as.vector(m2[c(3,1),c(3,2)]), c(24L,26L,14L,16L)))");
  });
  for (const [i, name] of blanks.entries()) {
    const [page, code] = pages.slice(4 * names.length + 2 * i);
    for (const r of [page, code]) assert.ok(r.ok, name + " " + r.error);
    assert.deepEqual(page.table.rows, []);
    assert.equal(page.table.totalColumns, 2);
    scripts.push(execute("m2 <- " + code.queryCode +
      '\nstopifnot(identical(dim(m2), c(0L,2L)), identical(colnames(m2), c("a","b")))'));
  }
  for (const r of run(setup, ...scripts)) assert.ok(r.ok, r.error);
});

test("query code fixes session-local times to a known zone and disambiguates repeated fields", t => {
  const { run } = fixture(t, "", { env: { TZ: "UTC" } });
  const zone = 'z <- suppressWarnings(suppressMessages(Sys.timezone())); ' +
    'cat(if (length(z) == 1L && !is.na(z) && z %in% c("UTC", "GMT", OlsonNames())) z else "unknown")';
  const query = column => ({ op: "queryCode", name: "events",
    filters: [{ column, op: "ge", value: "2024-01-01 00:00:00" }] });
  const [system, first, empty, second, invalid, unknown, badZone, custom] = run(
    execute('stamp <- as.POSIXct("2024-11-03 05:30:00", tz = "UTC") + c(0, NA_real_); ' +
      'events <- data.frame(id = 1:2, a = stamp, b = stamp, c = stamp, d = stamp); ' +
      'attr(events$a, "tzone") <- NULL; attr(events$b, "tzone") <- ""; ' +
      'attr(events$c, "tzone") <- NA_character_; class(events$d) <- c("custom_stamp", "POSIXct", "POSIXt"); ' +
      'names(events)[2:3] <- "seen"; Sys.unsetenv("TZ"); ' + zone),
    query(2), execute('Sys.setenv(TZ = ""); ' + zone), query(3),
    execute('Sys.setenv(TZ = "No/Such_Zone")'), query(2), query(4), query(5),
  );
  for (const [status, reply, column] of [[system, first, 2], [empty, second, 3]]) {
    assert.ok(status.ok, status.error);
    const expected = status.output.trim();
    if (expected === "unknown") {
      assert.equal(reply.ok, false);
      assert.match(reply.error, /known time zone/);
    } else {
      assert.ok(reply.ok, reply.error);
      assert.ok(reply.queryCode.includes("x[[" + column + "L]]"));
      assert.ok(reply.queryCode.includes("tz = " + JSON.stringify(expected)));
    }
  }
  assert.ok(invalid.ok, invalid.error);
  assert.match(unknown.error, /known time zone/);
  for (const [reply, column, code] of [[unknown, 2, "queryTimeZone"], [badZone, 4, "queryTimeZone"],
    [custom, 5, "queryFilterType"]]) {
    assert.equal(reply.ok, false);
    assert.equal(reply.errorCode, code);
    assert.equal(reply.queryColumn, column);
    assert.equal(reply.queryCode, undefined);
    assert.match(reply.error, /Cannot copy/);
  }
});

test("query code uses the attached dataset even if global names shadow it", t => {
  const { run, project, env } = fixture(t);
  const pkg = "package:datasets";
  const shadow = "iris <- penguins_raw <- data.frame(shadow = 1)";
  const cases = [["iris", 1, "5.1"], ["penguins_raw", 9, "2007-11-11"]];
  const [setup, ...results] = run(
    execute(shadow + '; cat(exists("penguins_raw", as.environment("package:datasets"), inherits = FALSE))'),
    ...cases.flatMap(([name, column, value]) => {
      const src = { environment: pkg, name };
      const filters = [{ column, op: "eq", value }];
      return [{ op: "resolveObject", ...src }, { op: "table", ...src, filters },
        { op: "queryCode", ...src, filters }];
    }),
  );
  assert.ok(setup.ok, setup.error);
  const lines = [shadow], expected = [];
  for (const [i, [name]] of cases.entries()) {
    const [resolved, page, copy] = results.slice(3 * i, 3 * i + 3);
    // penguins_raw with a Date column was added in R 4.5.
    if (name === "penguins_raw" && setup.output.trim() === "FALSE") {
      assert.equal(copy.ok, false);
      continue;
    }
    for (const reply of [resolved, page, copy]) assert.ok(reply.ok, reply.error);
    assert.ok(copy.queryCode.includes('base::as.environment("package:datasets"), inherits = FALSE'));
    if (name === "penguins_raw") assert.ok(copy.queryCode.includes('x[["Date Egg"]]'));
    assert.ok(page.table.sourceRows.length > 0);
    expected.push(page.table.sourceRows.join(","));
    lines.push("cat(paste(rownames(" + copy.queryCode + "), collapse=','), '\\n', sep='')");
  }
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), expected);
});

test("query code preserves POSIXlt missing text and POSIXct NaN when searching and sorting", t => {
  const { run, project, env } = fixture(t);
  const setup = 'ticks <- data.frame(id = 1:3, ts = as.POSIXct(c(0, NA_real_, NaN), origin = "1970-01-01", tz = "UTC")); ' +
    'clock <- ticks; clock$ts <- as.POSIXlt(ticks$ts)';
  const cases = [
    ["clock", { sortColumn: 2, descending: true }, [1, 2, 3]],
    ["clock", { query: "nan" }, []],
    ["clock", { filters: [{ column: 2, op: "missing" }], sortColumn: 2 }, [2, 3]],
    ["ticks", { query: "nan" }, [3]],
  ];
  const [ready, ...results] = run(execute(setup),
    ...cases.flatMap(([name, rules]) => ["table", "queryCode"].map(op => ({ op, name, ...rules }))));
  assert.ok(ready.ok, ready.error);
  const lines = [setup];
  for (const [i, [, , expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows ?? [], expected);
    assert.ok(copy.ok, copy.error);
    lines.push("cat(paste((" + copy.queryCode + ")$id, collapse=','), '\\n', sep='')");
  }
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, , ids]) => ids.join(",")));
});

test("query code scans wide frames and matrices without a deep expression", { timeout: 90000 }, t => {
  const { run, project, env } = fixture(t, "", { env: { TZ: "America/New_York" }, timeout: 60000 });
  const setup = `
wide <- as.data.frame(matrix("ordinary", nrow = 3, ncol = 6508), stringsAsFactors = FALSE)
wide[2, 6508] <- "needle"
mtx <- matrix("ordinary", nrow = 3, ncol = 9, dimnames = list(as.character(1:3), NULL))
mtx[c(1, 3), 9] <- "needle"
mixed <- data.frame(id = 1:4, city = c("AbC", "D", "ABC", NA), flag = TRUE,
  team = factor(c("other", "target", "other", NA)), amount = c(1 + .Machine$double.eps, 1, NA, 9),
  day = as.Date("2024-02-26") + 0:3, stringsAsFactors = FALSE)
mixed$stamp <- as.POSIXct("2024-11-03 05:30:00", tz = "UTC") + c(0, 3600, 7200, NA)
mixed$local <- as.POSIXlt(mixed$stamp, tz = "Asia/Tokyo")
mixed$ambient <- mixed$stamp
attr(mixed$ambient, "tzone") <- NULL
explicit <- mixed
attr(explicit$ambient, "tzone") <- "America/New_York"
single <- mixed
single$stamp <- single$ambient
missingTime <- missingTicks <- mixed
missingTicks$stamp <- as.POSIXct(c(0, NA_real_, NaN, 0), origin = "1970-01-01", tz = "UTC")
missingTime$local <- as.POSIXlt(missingTicks$stamp)
unknown <- nested <- mixed
unknown$city <- nested$city <- "hit"
attr(unknown$ambient, "tzone") <- "No/Such_Zone"
nested$items <- as.list(1:4)`;
  const cases = [
    ["wide", "needle", {}, [2]],
    ["mtx", "needle", { sortColumn: 1 }, [1, 3]],
    ["mixed", "abc", { filters: [{ column: 1, op: "ge", value: "2" }] }, [3]],
    ["mixed", "abc", { filters: [{ column: 1, op: "ge", value: "5" }] }, []],
    ["mixed", "1.0000000000000002", {}, [1]],
    ["mixed", "target", {}, [2]],
    ["mixed", "2024-02-29", {}, [4]],
    ["mixed", "01:30:00", { sortColumn: 1, descending: true }, [2, 1]],
    ["mixed", "05:30:00", {}, [1]],
    ["mixed", "15:30:00", {}, [2]],
    ["missingTime", "nan", {}, []],
    ["missingTicks", "nan", {}, [3]],
    ["single", "01:30:00", {}, [1, 2]],
    ["explicit", "01:30:00", {}, [1, 2]],
  ];
  const [ready, unknown, nested, ...results] = run(execute(setup),
    ...["unknown", "nested"].map(name => ({ op: "queryCode", query: "hit", name })),
    ...cases.flatMap(([name, query, rules]) => ["table", "queryCode"].map(op => (
      { op, name, query, ...rules, columnLimit: 2 }))));
  assert.ok(ready.ok, ready.error);
  // A match on every row in the second column must not bypass preflight.
  for (const [reply, code, column] of [[unknown, "queryTimeZone", 9], [nested, "querySearchType", 10]]) {
    assert.equal(reply.ok, false);
    assert.equal(reply.errorCode, code);
    assert.equal(reply.queryColumn, column);
    assert.equal(reply.queryCode, undefined);
  }
  const lines = [setup];
  for (const [i, [name, query, , expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows ?? [], expected, name + " " + query);
    assert.ok(copy.ok, copy.error);
    if (name === "wide") assert.ok(copy.queryCode.length < 1000);
    lines.push("cat(paste(rownames(" + copy.queryCode + "), collapse=','), '\\n', sep='')");
  }
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env: { ...env, TZ: "UTC" }, input: lines.join("\n"), encoding: "utf8", timeout: 30000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, , , ids]) => ids.join(",")));
});

test("query code compares the displayed hms nanoseconds without merging adjacent bounds", t => {
  const { run, env, project } = fixture(t);
  const setup = 'scores <- data.frame(id = 1:9); scores$elapsed <- structure(c(-5363212.6450538635, ' +
    '5363212.6450538635, -12.456789123, 8536212.6450538635, 1e-9, -1e-9, 0, NA_real_, ' +
    '5363212.6450538626), class = c("hms", "difftime"), units = "secs")';
  const stamp = "1489:46:52.645053864", earlier = "1489:46:52.645053863";
  // At this magnitude the two decimal inputs round to the same double.
  const long = "2371:10:12.645053864", before = "2371:10:12.645053863";
  const cases = [
    [{ op: "eq", value: "-" + stamp }, [1]],
    [{ op: "in", values: ["-" + stamp] }, [1]],
    [{ op: "between", value: "-" + stamp, upper: "-" + stamp }, [1]],
    [{ op: "lt", value: "-" + earlier }, [1]],
    [{ op: "eq", value: earlier }, [9]],
    [{ op: "eq", value: stamp }, [2]],
    [{ op: "ge", value: stamp }, [2, 4]],
    [{ op: "eq", value: before }, []],
    [{ op: "gt", value: before }, [4]],
    [{ op: "eq", value: long }, [4]],
    [{ op: "eq", value: "-00:00:00.000000001" }, [6]],
    [{ op: "eq", value: "00:00:00" }, [7]],
    [{ op: "eq", value: "00:00:00.000000001" }, [5]],
  ];
  const request = (op, filter) => ({ op, name: "scores", filters: [{ column: 2, ...filter }] });
  const [ready, full, invalidPage, invalidCopy, ...results] = run(execute(setup), { op: "table", name: "scores" },
    ...["table", "queryCode"].map(op => request(op, { op: "between", value: long, upper: before })),
    ...cases.flatMap(([filter]) => ["table", "queryCode"].map(op => request(op, filter))));
  assert.ok(ready.ok, ready.error);
  assert.ok(full.ok, full.error);
  assert.deepEqual(full.table.rows.map(row => row[1]), ["-" + stamp, stamp, "-00:00:12.456789123",
    long, "00:00:00.000000001", "-00:00:00.000000001", "00:00:00", null, earlier]);
  for (const reply of [invalidPage, invalidCopy]) assert.match(reply.error, /Reversed duration/);
  const lines = [setup];
  for (const [i, [, expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows ?? [], expected);
    assert.ok(copy.ok, copy.error);
    lines.push("cat(paste((" + copy.queryCode + ")$id, collapse=','), '\\n', sep='')");
  }
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, ids]) => ids.join(",")));
});

test("query code replays signed hms bounds, value sets and searches in base R", t => {
  const { run, env, project } = fixture(t);
  const setup = `
times <- data.frame(id = 1:11)
times$elapsed <- structure(c(-360000, -1.001, 0, 60.123456789, 86399, 86400, 360000, NA_real_, NaN, Inf, -Inf),
  class = c("hms", "difftime"), units = "secs")
wide <- times
wide[paste0("extra", 1:7)] <- "x"
custom <- times
class(custom$elapsed) <- c("custom_hms", "hms", "difftime")
as.double.custom_hms <- function(...) stop("unexpected conversion")`;
  const filter = fields => ({ filters: [{ column: 2, ...fields }] });
  const cases = [
    ["times", { ...filter({ op: "between", value: "-100:00:00", upper: "-00:00:01.001" }),
      sortColumn: 2, descending: true }, [2, 1]],
    ["times", filter({ op: "between", value: "+24:00:00", upper: "100:00:00" }), [6, 7]],
    ["times", filter({ op: "eq", value: "00:01:00.123456789" }), [4]],
    ["times", filter({ op: "in", values: ["00:01:00.123456789", "-00:00:01.001", "Inf"] }), [2, 4, 10]],
    ["times", filter({ op: "not_in", values: ["00:00:00", "100:00:00", "-Inf", "Inf"] }), [1, 2, 4, 5, 6]],
    ["times", filter({ op: "starts", value: "-100:" }), [1]],
    ["times", filter({ op: "missing" }), [8, 9]],
    ["times", { ...filter({ op: "present" }), sortColumn: 2 }, [11, 1, 2, 3, 4, 5, 6, 7, 10]],
    ["times", { query: "nan" }, [9]],
    ["wide", { query: ":01:00.123456" }, [4]],
  ];
  const [ready, invalid, reversed, unsupported, ...results] = run(execute(setup),
    { op: "queryCode", name: "times", ...filter({ op: "eq", value: "23:60:00" }) },
    { op: "queryCode", name: "times", ...filter({ op: "between", value: "100:00:00", upper: "24:00:00" }) },
    { op: "queryCode", name: "custom", ...filter({ op: "eq", value: "00:00:00" }) },
    ...cases.flatMap(([name, rules]) => ["table", "queryCode"].map(op => ({ op, name, ...rules, columnLimit: 1 }))));
  assert.ok(ready.ok, ready.error);
  assert.match(invalid.error, /HH:MM:SS/);
  assert.match(reversed.error, /Reversed duration/);
  assert.equal(unsupported.errorCode, "queryFilterType");
  assert.equal(unsupported.queryColumn, 2);
  const lines = [setup];
  for (const [i, [, , expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows ?? [], expected);
    assert.ok(copy.ok, copy.error);
    if (i < 3) assert.doesNotMatch(copy.queryCode, /openide_hms_text/);
    lines.push("cat(paste((" + copy.queryCode + ")$id, collapse=','), '\\n', sep='')");
  }
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, , ids]) => ids.join(",")));
});

test("query code replays SAS TIME fields imported through haven", t => {
  const { run, project, env } = fixture(t);
  const query = { name: "visits", filters: [{ column: 2, op: "between", value: "-00:00:01.001", upper: "24:00:00" }],
    sortColumn: 2, descending: true };
  const [setup, page, copy] = run(execute(`
if (!requireNamespace("haven", quietly = TRUE) || !requireNamespace("hms", quietly = TRUE) ||
    !"write_sas" %in% getNamespaceExports("haven")) {
  cat("no haven")
} else {
  d <- data.frame(id = 1:6, elapsed = hms::hms(c(-1.001, 0, 60.125, 86400, 360000, NA_real_)))
  suppressWarnings(haven::write_sas(d, "visits.sas7bdat"))
  visits <- haven::read_sas("visits.sas7bdat")
  stopifnot(inherits(visits$elapsed, "hms"), attr(visits$elapsed, "format.sas") == "TIME")
}`), { op: "table", ...query }, { op: "queryCode", ...query });
  assert.ok(setup.ok, setup.error);
  if (setup.output === "no haven") return t.skip("optional haven writer unavailable");
  assert.ok(page.ok, page.error);
  assert.deepEqual(page.table.sourceRows, [4, 3, 2, 1]);
  assert.ok(copy.ok, copy.error);
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, encoding: "utf8", timeout: 15000,
    input: 'visits <- haven::read_sas("visits.sas7bdat")\ncat(paste((' + copy.queryCode + ')$id, collapse=","))\n',
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.equal(replay.stdout, "4,3,2,1");
});

test("query code restores numeric display options around labelled text even on conversion failure", t => {
  const { run, env, project } = fixture(t);
  const setup = `
trials <- data.frame(id = 1:4)
trials$code <- structure(c(1, 1 + .Machine$double.eps, 1.21, 1e6),
  labels = c(Yes = 1), class = c("haven_labelled", "vctrs_vctr", "double"))`;
  const request = { name: "trials", filters: [{ column: 2, op: "in", values: ["1", "1,21", "1000000"] }] };
  const [ready, page, copy, after] = run(execute('options(OutDec = ",", scipen = 999); ' + setup),
    { op: "table", ...request }, { op: "queryCode", ...request },
    execute('stopifnot(getOption("OutDec") == ",", getOption("scipen") == 999)'));
  for (const r of [ready, page, copy, after]) assert.ok(r.ok, r.error);
  assert.deepEqual(page.table.sourceRows, [1, 2, 3, 4]);
  const failed = copy.queryCode.replace("base::as.character(plain)", 'base::stop("conversion failed")');
  assert.notEqual(failed, copy.queryCode);
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, encoding: "utf8", timeout: 15000,
    input: setup + `
options(OutDec = ".", scipen = 0)
before <- options("OutDec", "scipen")
as.character.haven_labelled <- function(...) stop("dispatched a user method")
selected <- ` + copy.queryCode + `
stopifnot(identical(selected$id, 1:4), identical(options("OutDec", "scipen"), before))
err <- tryCatch(` + failed + `, error = conditionMessage)
stopifnot(identical(err, "conversion failed"), identical(options("OutDec", "scipen"), before))
`,
  });
  assert.equal(replay.status, 0, replay.stderr);
});

test("query code distinguishes haven raw values, tagged missing, NaN and value labels", t => {
  const { run, env, project } = fixture(t);
  const setup = `
trials <- data.frame(id = 1:10)
trials$code <- haven::labelled(c(1, NA_real_, 2, haven::tagged_na("a"), NaN, Inf, -Inf,
  1 + .Machine$double.eps, 1.21, 1e6), c(Yes = 1, No = 2, Absent = haven::tagged_na("a")))
trials$group <- haven::labelled(c("A", NA, "B", "NA", "", "C", "D", "E", "F", "G"), c(Apple = "A"))
trials$rank <- haven::labelled(1:10, c(First = 1L))
wide <- trials
wide[paste0("extra", 1:5)] <- "x"
spss <- custom <- trials
spss$code <- haven::labelled_spss(1:10, c(Absent = 2L), na_values = 2L)
class(custom$code) <- c("custom_code", class(custom$code))`;
  const filter = (column, op, value) => ({ filters: [{ column, op, value }] });
  const cases = [
    ["trials", filter(2, "eq", "1"), [1]],
    ["trials", filter(2, "eq", "1.0000000000000002"), [8]],
    ["trials", { filters: [{ column: 2, op: "in", values: ["1"] }] }, [1, 8]],
    ["trials", filter(2, "missing"), [2, 4, 5]],
    ["trials", { ...filter(2, "present"), sortColumn: 2 }, [7, 1, 8, 9, 3, 10, 6]],
    ["trials", { sortColumn: 2, descending: true }, [6, 10, 3, 9, 8, 1, 7, 2, 4, 5]],
    ["trials", filter(3, "eq", "NA"), [4]],
    ["trials", filter(4, "le", "2"), [1, 2]],
    ["trials", { query: "Yes" }, []],
    ["trials", { query: "nan" }, [5]],
    ["wide", { query: "1,21" }, [9]],
    ["wide", { query: "1000000" }, [10]],
  ];
  const [ready, spss, custom, ...results] = run(
    execute('if (!requireNamespace("haven", quietly = TRUE)) cat("no haven") else { options(OutDec = ",", scipen = 999); ' + setup + '\n}'),
    ...["spss", "custom"].map(name => ({ op: "queryCode", name, ...filter(2, "missing") })),
    ...cases.flatMap(([name, rules]) => ["table", "queryCode"].map(op => ({ op, name, ...rules, columnLimit: 1 }))));
  assert.ok(ready.ok, ready.error);
  if (ready.output === "no haven") return t.skip("optional haven package unavailable");
  for (const r of [spss, custom]) {
    assert.equal(r.errorCode, "queryFilterType");
    assert.equal(r.queryColumn, 2);
    assert.equal(r.queryCode, undefined);
  }
  const lines = [setup, 'options(OutDec = ".", scipen = 0)'];
  for (const [i, [, , expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows ?? [], expected);
    assert.ok(copy.ok, copy.error);
    lines.push("cat(paste((" + copy.queryCode + ")$id, collapse=','), '\\n', sep='')");
  }
  lines.push('stopifnot(getOption("OutDec") == ".", getOption("scipen") == 0)');
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, , ids]) => ids.join(",")));
});

test("query code searches labelled integer and character columns with and without labelled doubles", t => {
  const { run, env, project } = fixture(t, "", { env: { LC_ALL: "C" } });
  const setup = `
label <- if (requireNamespace("haven", quietly = TRUE)) haven::labelled else function(x, labels) {
  structure(x, labels = labels, class = c("haven_labelled", "vctrs_vctr", typeof(x)))
}
short <- data.frame(id = 1:5)
short$rank <- label(c(10L, 2L, NA_integer_, 9L, 11L), c(Ten = 10L))
short$group <- label(c("z", "hot", "NA", NA, "hotter"), c(Warm = "hot"))
wide <- short
wide[paste0("extra", 1:6)] <- "x"
mixed <- wide
mixed$score <- label(c(1.75, NA, 1.9, 1 + .Machine$double.eps, 3.5), c(Top = 3.5))`;
  const cases = [
    ["wide", { query: "11" }, [5]],
    ["wide", { query: "hot", sortColumn: 2, descending: true }, [5, 2]],
    ["wide", { sortColumn: 2 }, [2, 4, 1, 5, 3]],
    ["wide", { sortColumn: 3 }, [3, 2, 5, 1, 4]],
    ["mixed", { query: "11" }, [5]],
    ["mixed", { query: "hot" }, [2, 5]],
    ["mixed", { query: "1.75" }, [1]],
    ["mixed", { query: "1.0000000000000002" }, []],
    ["short", { filters: [{ column: 2, op: "in", values: ["10", "11"] }] }, [1, 5]],
    ["short", { filters: [{ column: 3, op: "in", values: ["hot", "NA"] }] }, [2, 3]],
  ];
  const [ready, ...results] = run(execute('options(OutDec = ".", scipen = 0); ' + setup),
    ...cases.flatMap(([name, rules]) => ["table", "queryCode"].map(op => ({ op, name, ...rules }))));
  assert.ok(ready.ok, ready.error);
  const lines = [setup, 'options(OutDec = ",", scipen = 999)',
    'as.character.haven_labelled <- function(...) stop("unexpected labelled conversion")'];
  for (const [i, [, , expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows ?? [], expected);
    assert.ok(copy.ok, copy.error);
    lines.push("cat(paste((" + copy.queryCode + ")$id, collapse=','), '\\n', sep='')");
  }
  lines.push('stopifnot(getOption("OutDec") == ",", getOption("scipen") == 999)');
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, , ids]) => ids.join(",")));
});

test("query code keeps standard RDS labels after another filter without loading haven", t => {
  const { run, env, project } = fixture(t, "", { baseLibraries: true });
  const setup = `
stopifnot(!"vctrs" %in% loadedNamespaces())
plain <- data.frame(id = 1:4, code = c(1 + .Machine$double.eps, 1, 2, NA))
scores <- plain
scores$code <- structure(plain$code, labels = c(Yes = 1), label = "Status",
                         class = c("haven_labelled", "vctrs_vctr", "double"))
saveRDS(scores, "scores.rds")
scores <- readRDS("scores.rds")
wide <- charwide <- scores
charwide$id <- as.character(scores$id)
charwide[paste0("pad", 1:7)] <- wide[paste0("pad", 1:7)] <- "x"`;
  const present = { column: 1, op: "present" };
  const search = { filters: [present], query: "1.0000000000000002" };
  const chosen = { filters: [present, { column: 2, op: "in", values: ["1"] }] };
  const cases = [
    ["scores", search, []], ["wide", search, []], ["charwide", search, []],
    ["scores", chosen, [1, 2]], ["wide", chosen, [1, 2]],
    ["scores", { filters: [present, { column: 2, op: "eq", value: "1" }] }, [2]],
    ["plain", search, [1]], ["plain", chosen, [2]],
  ];
  const [ready, all, choices, ...results] = run(execute(setup),
    { op: "table", name: "scores", filters: [present] },
    { op: "columnValues", name: "scores", valueColumn: 2, filters: [present] },
    ...cases.flatMap(([name, rules]) => ["table", "queryCode"].map(op => ({ op, name, ...rules }))));
  assert.ok(ready.ok, ready.error);
  assert.ok(all.ok, all.error);
  assert.deepEqual(all.table.rows.map(row => row[1]), ["1", "1", "2", null]);
  assert.deepEqual(choices.values, ["1", "2"]);
  const lines = [setup];
  for (const [i, [, , expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows ?? [], expected);
    assert.ok(copy.ok, copy.error);
    lines.push("cat(paste((" + copy.queryCode + ")$id, collapse=','), '\\n', sep='')");
  }
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, , ids]) => ids.join(",")));
});

test("integer64 RDS pages and copied expressions preserve signed IDs", { timeout: 60000 }, t => {
  const { run, env, project } = fixture(t);
  const low = "-9223372036854775807", high = "9223372036854775807";
  const a = "9007199254740992", b = "9007199254740993";
  const codes = [low, "-1", "0", a, b, high, null, a, "-65536", "-65535", "65535", "65536"];
  const [saved] = run(execute(`
    if (!requireNamespace("bit64", quietly = TRUE)) cat("no bit64") else {
      x <- data.frame(id = seq_len(12))
      x$code <- bit64::as.integer64(c(${codes.map(s => s === null ? "NA" : JSON.stringify(s)).join(", ")}))
      saveRDS(x, "wide-id.rds")
    }`));
  assert.ok(saved.ok, saved.error);
  if (saved.output === "no bit64") return t.skip("optional bit64 package unavailable");
  const setup = `
stopifnot(!isNamespaceLoaded("bit64"))
x <- readRDS("wide-id.rds")
wrapped <- x
wrapped$code <- I(x$code)
wide <- x
wide[paste0("pad", 1:7)] <- "x"`;
  const filter = (op, value, upper) => ({ filters: [{ column: 2, op, value, upper }] });
  const cases = [
    ["x", { sortColumn: 2 }, [1, 9, 10, 2, 3, 11, 12, 4, 8, 5, 6, 7]],
    ["x", { sortColumn: 2, descending: true, sortKeys: [{ column: 1, descending: true }] },
      [6, 5, 8, 4, 12, 11, 3, 2, 10, 9, 1, 7]],
    ["x", filter("eq", b), [5]],
    ["x", filter("ne", a), [1, 2, 3, 5, 6, 9, 10, 11, 12]],
    ["x", filter("ge", " +00" + b + " "), [5, 6]],
    ["x", filter("between", low, "-65536"), [1, 9]],
    ["x", filter("between", b, high), [5, 6]],
    ["x", filter("eq", "-00"), [3]],
    ["x", filter("missing"), [7]],
    ["x", { filters: [{ column: 2, op: "in", values: [a, b] }] }, [4, 5, 8]],
    ["x", { query: high }, [1, 6]],
    ["wide", { ...filter("present"), query: b }, [5]],
    ["wrapped", filter("eq", b), [5]],
    ["wrapped", { sortColumn: 2 }, [1, 9, 10, 2, 3, 11, 12, 4, 8, 5, 6, 7]],
  ];
  const invalid = [filter("between", b, a), ...["-9223372036854775808", "9223372036854775808",
    "1.5", "3e8", "1);stop('not a number')"].map(value => filter("eq", value))];
  const [ready, picker, profile, duplicates, ...results] = run(execute(setup + "\nView(x)"),
    { op: "columnValues", name: "x", valueColumn: 2 },
    { op: "columnProfile", name: "x", profileColumn: 2, filters: [{ column: 1, op: "present" }] },
    { op: "duplicateGroups", name: "x", keyColumns: [2] },
    ...cases.flatMap(([name, rules]) => ["table", "queryCode"].map(op => ({ op, name, ...rules }))),
    ...invalid.flatMap(rules => ["table", "queryCode"].map(op => ({ op, name: "x", ...rules }))));
  for (const reply of [ready, picker, profile, duplicates]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(ready.table.rows.map(row => row[1]), codes);
  assert.deepEqual(picker.values, [...new Set(codes.filter(s => s !== null))]);
  assert.equal(profile.columnProfile.mode, "values");
  assert.equal(profile.columnProfile.valid, 11);
  assert.equal(profile.columnProfile.missing, 1);
  assert.equal(profile.columnProfile.distinct, 10);
  assert.deepEqual(profile.columnProfile.counts[0], { value: a, count: 2 });
  assert.deepEqual(duplicates.duplicateGroups.duplicates.map(g => g.rows), [[4, 8]]);
  const lines = [setup];
  for (const [i, [, , expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows, expected);
    assert.ok(copy.ok, copy.error);
    lines.push("picked <- " + copy.queryCode,
      'stopifnot(identical(as.character(picked$code), as.character(x$code)[picked$id]))',
      "cat(paste(picked$id, collapse=','), '\\n', sep='')");
  }
  for (const [i, reply] of results.slice(cases.length * 2).entries()) {
    assert.equal(reply.ok, false);
    assert.match(reply.error, i < 2 ? /Reversed numeric interval/ : /Expected an integer/);
    assert.equal(reply.queryCode, undefined);
  }
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, , ids]) => ids.join(",")));
});

test("integer64 variable previews show the length until bit64 is loaded", t => {
  const { run, project } = fixture(t);
  const [passive, fields, active, children] = run(execute(`
    records <- data.frame(id = 1:3)
    ids <- records$code <- structure(c(0, -0, 1), class = "integer64")`),
    { op: "children", name: "records" },
    execute(`
      stopifnot(!isNamespaceLoaded("bit64"))
      if (!requireNamespace("bit64", quietly = TRUE)) {
        cat("no bit64")
      } else {
        ids <- records$code <- bit64::as.integer64(c("-1", "9007199254740993", NA))
        unexpected <- function(...) {
          writeLines("unexpected dispatch", "called.txt")
          stop("Unexpected dispatch")
        }
        for (verb in c("[", "length", "as.character", "format")) {
          registerS3method(verb, "integer64", unexpected, envir = baseenv())
        }
      }`), { op: "children", name: "records" });
  for (const result of [passive, fields, active, children]) assert.ok(result.ok, result.error);
  const summary = reply => reply.objects.find(item => item.name === "ids").summary;
  assert.equal(summary(passive), "[3]");
  assert.equal(fields.children[1].summary, "[3]");
  if (active.output === "no bit64") return;
  assert.equal(summary(active), "-1, 9007199254740993, NA");
  assert.equal(children.children[1].summary, summary(active));
  assert.equal(existsSync(join(project, "called.txt")), false);
});

test("explicit integer64 inspection loads the RDS formatter only for displayed columns", t => {
  const { run } = fixture(t);
  const [saved] = run(execute(`
    if (!requireNamespace("bit64", quietly = TRUE)) cat("no bit64") else {
      saveRDS(bit64::as.integer64(c("-1", "9007199254740993", "9223372036854775807", NA)), "ids.rds")
    }`));
  assert.ok(saved.ok, saved.error);
  if (saved.output === "no bit64") return t.skip("optional bit64 package unavailable");
  const init = execute(`
    ids <- readRDS("ids.rds")
    x <- data.frame(idx = 1:4)
    x$code <- I(ids)
    nested <- list(group = list(data = x))
    omitted <- c(as.list(1:100), list(ids))
    pairs <- pairlist(code = ids)
    metadata <- structure(1L, key = list(inner = structure(2L, values = ids)))`);
  const [setup, omitted, check, nested, direct, column] = run(init, { op: "inspect", name: "omitted" },
    execute('stopifnot(!isNamespaceLoaded("bit64"))'),
    { op: "inspect", name: "nested" }, { op: "inspect", name: "ids" },
    { op: "inspect", name: "x", objectPath: [2] });
  for (const reply of [setup, omitted, check]) assert.ok(reply.ok, reply.error);
  const [, view] = run(init, execute("View(ids)"));
  const [, metadata] = run(init, { op: "inspect", name: "metadata" });
  const [, pairs] = run(init, { op: "inspect", name: "pairs" });
  for (const reply of [nested, direct, column, view, metadata, pairs]) {
    assert.ok(reply.ok, reply.error);
    assert.match(reply.output, /-1 9007199254740993 9223372036854775807 NA/);
    assert.doesNotMatch(reply.output, /NaN|e-308/);
  }
});

test("nested integer64 previews never expose storage or dispatch user methods", t => {
  const { run, project } = fixture(t);
  const setup = `
    df <- data.frame(id = 1:3)
    df$code <- structure(c(-.Machine$double.xmin, 0, 1), class = "integer64")
    linked <- data.frame(id = 1:3)
    linked$fields <- df
    linked$items <- lapply(1:3, function(i) structure(.subset(df$code, i), class = "integer64"))`;
  const [ready, passive, state, active] = run(execute(setup), { op: "table", name: "linked" },
    execute(`
      if (!requireNamespace("bit64", quietly = TRUE)) {
        cat("no bit64")
      } else {
        df$code <- bit64::as.integer64(c("-1", "9007199254740993", "9223372036854775807"))
        linked$fields <- df
        linked$items <- lapply(1:3, function(i) df$code[i])
        unexpected <- function(...) {
          writeLines("unexpected dispatch", "called.txt")
          stop("Unexpected dispatch")
        }
        registerS3method("[", "integer64", unexpected, envir = baseenv())
        registerS3method("length", "integer64", unexpected, envir = baseenv())
      }`), { op: "table", name: "linked" });
  assert.ok(ready.ok, ready.error);
  assert.ok(passive.ok, passive.error);
  for (const row of passive.table.rows) {
    assert.match(row[1], /<integer64>/);
    assert.equal(row[2], "<integer64>");
  }
  assert.ok(state.ok, state.error);
  if (state.output === "no bit64") return;
  assert.ok(active.ok, active.error);
  assert.equal(existsSync(join(project, "called.txt")), false);
  const codes = ["-1", "9007199254740993", "9223372036854775807"];
  for (const [i, row] of active.table.rows.entries()) {
    assert.ok(row[1].includes("code = " + codes[i]), row[1]);
    assert.equal(row[2], codes[i]);
  }
});

test("nested integer64 table pages and list previews keep stored IDs", async t => {
  const { send, stop } = fixture(t).open();
  try {
    const ready = await send(execute(`
      if (!requireNamespace("bit64", quietly = TRUE)) {
        cat("no bit64")
      } else {
        data <- data.frame(id = 1:3)
        data$code <- bit64::as.integer64(c("-1", "9007199254740993", NA))
        records <- data.frame(id = 1:2)
        records$parts <- I(list(data, lapply(1:3, function(i) data$code[i])))
        View(records)
      }`));
    assert.ok(ready.ok, ready.error);
    if (ready.output === "no bit64") return t.skip("optional bit64 package unavailable");
    const drill = row => send({ op: "tableDrill", name: "records",
      drillToken: ready.table.drillToken, drillPath: [{ row, column: 2 }] });
    const table = await drill(1), list = await drill(2);
    assert.ok(table.ok, table.error);
    assert.ok(list.ok, list.error);
    assert.equal(table.drill.table.columns[1].type, "integer64");
    assert.deepEqual(table.drill.table.rows.map(row => row[1]), ["-1", "9007199254740993", null]);
    assert.deepEqual(list.drill.items.map(item => item.preview), ["-1", "9007199254740993", "NA"]);
  } finally {
    await stop();
  }
});

test("unsupported integer64 storage or dimensions never fall back to raw numbers", t => {
  const { run } = fixture(t, "", { baseLibraries: true });
  const names = ["foreign", "suffix", "invalid", "nested", "matrix64"];
  const [ready, ...out] = run(execute(`
    foreign <- suffix <- invalid <- nested <- data.frame(id = 1:2)
    foreign$code <- structure(c(0, -0), class = c("wrapped", "integer64"))
    suffix$code <- structure(c(0, -0), class = c("integer64", "wrapped"))
    invalid$code <- structure(1:2, class = "integer64")
    nested$code <- matrix64 <- structure(c(0, -0), class = "integer64", dim = c(2L, 1L))`),
    ...names.flatMap(name => {
      const j = name === "matrix64" ? 1 : 2;
      return [
        { op: "inspect", name }, { op: "table", name }, { op: "table", name, sortColumn: j },
        { op: "table", name, filters: [{ column: j, op: "eq", value: "0" }] },
        { op: "columnValues", name, valueColumn: j }, { op: "columnProfile", name, profileColumn: j },
        { op: "duplicateGroups", name, keyColumns: [j] }, { op: "queryCode", name, sortColumn: j },
      ];
    }));
  assert.ok(ready.ok, ready.error);
  for (const reply of out) {
    assert.equal(reply.ok, false);
    assert.match(reply.error, /Unsupported integer64/);
    assert.equal(reply.table, undefined);
    assert.equal(reply.queryCode, undefined);
  }
});

test("integer64 without bit64 never exposes raw doubles as IDs", t => {
  const { run, project } = fixture(t, "", { baseLibraries: true });
  const [ready, ...responses] = run(execute(`
    if (requireNamespace("bit64", quietly = TRUE)) cat("has bit64")
    x <- data.frame(id = 1:2)
    x$code <- structure(c(0, -0), class = "integer64")
    unexpected <- function(...) {
      writeLines("unexpected integer64 dispatch", "called.txt")
      stop("Unexpected dispatch")
    }
    for (verb in c("[", "length", "is.na", "as.character", "xtfrm", "Ops", "format")) {
      registerS3method(verb, "integer64", unexpected, envir = baseenv())
    }`),
    { op: "inspect", name: "x" }, { op: "inspect", name: "x", objectPath: [2] },
    { op: "table", name: "x" }, { op: "columnValues", name: "x", valueColumn: 2 },
    { op: "table", name: "x", columnLimit: 1, sortColumn: 2 },
    { op: "table", name: "x", columnLimit: 1, filters: [{ column: 2, op: "eq", value: "0" }] },
    { op: "columnProfile", name: "x", profileColumn: 2 }, { op: "duplicateGroups", name: "x", keyColumns: [2] });
  assert.ok(ready.ok, ready.error);
  if (ready.output === "has bit64") return t.skip("bit64 installed in R's base library");
  assert.equal(existsSync(join(project, "called.txt")), false);
  for (const reply of responses) {
    assert.equal(reply.ok, false);
    assert.match(reply.error, /integer64.*bit64/);
  }
});

test("saved haven codes sort by storage and UTF-8 bytes with or without vctrs", t => {
  const { run, env, project } = fixture(t);
  const setup = `
label <- function(x, labels) structure(x, labels = labels,
  class = c("haven_labelled", "vctrs_vctr", typeof(x)))
scores <- data.frame(id = 1:6)
scores$code <- label(c("?", "2", "AZ", "a", "b", NA), c(Alpha = "a"))
scores$rank <- label(c(1L, 10L, NA, 5L, 0L, 9L), c(One = 1L))
scores$amount <- label(c(0, 1, NA, NaN, 1 + 2^-52, 2), c(First = 1))
saveRDS(scores, "scores.rds")
scores <- readRDS("scores.rds")`;
  const cases = [
    [{ filters: [{ column: 2, op: "ne", value: "b" }], sortColumn: 2, descending: true }, [4, 3, 1, 2]],
    [{ filters: [{ column: 3, op: "ge", value: "1" }], sortColumn: 3 }, [1, 4, 6, 2]],
    [{ filters: [{ column: 4, op: "eq", value: "1" }] }, [2]],
    [{ filters: [{ column: 4, op: "in", values: ["1"] }] }, [2, 5]],
    [{ sortColumn: 4 }, [1, 2, 5, 6, 3, 4]],
  ];
  const requests = cases.flatMap(([rules]) => ["table", "queryCode"].map(op => ({ op, name: "scores", ...rules })));
  for (const mode of ["base", "vctrs"]) {
    const load = mode === "base" ? "" : 'if (!requireNamespace("vctrs", quietly = TRUE)) cat("no vctrs")';
    const [ready, page, choices, ...results] = run(execute(setup + "\n" + load), execute("View(scores)"),
      { op: "columnValues", name: "scores", valueColumn: 4 }, ...requests);
    assert.ok(ready.ok, ready.error);
    if (ready.output === "no vctrs") continue;
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.rows.map(row => row[3]), ["0", "1", null, "NaN", "1", "2"]);
    assert.deepEqual(choices.values, ["0", "1", "2"]);
    const lines = [setup, load];
    for (const [i, [, expected]] of cases.entries()) {
      const filtered = results[i * 2], copy = results[i * 2 + 1];
      assert.ok(filtered.ok, filtered.error);
      assert.deepEqual(filtered.table.sourceRows, expected);
      assert.ok(copy.ok, copy.error);
      lines.push("cat(paste((" + copy.queryCode + ")$id, collapse=','), '\\n', sep='')");
    }
    const replay = spawnSync("Rscript", ["--vanilla", "-"], {
      cwd: project, env, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
    });
    assert.equal(replay.status, 0, replay.stderr);
    assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, ids]) => ids.join(",")));
  }
});

test("query code replays calendar filters and mixed timestamp ordering in ordinary R", { timeout: 60000 }, t => {
  const { run, project, env } = fixture(t, "", { env: { TZ: "America/New_York" } });
  const setup = `
events <- data.frame(id = 1:7, at = as.POSIXct(c(
  "2024-11-03 06:30:00", "2024-11-03 05:30:00", "2024-11-03 06:15:00",
  "2024-03-10 06:59:59", "2024-03-10 07:00:00", "2024-02-29 05:00:00", NA),
  tz = "UTC") + c(.875, .125, .25, .5, .75, 0, 0))
attr(events$at, "tzone") <- "America/New_York"
events$day <- as.Date(events$at, tz = "America/New_York")
events$local <- as.POSIXlt(events$at, tz = "America/New_York")
events$ambient <- events$at
attr(events$ambient, "tzone") <- NULL`;
  const repeated = "2024-11-03 01:30:00";
  const earlier = "2024-11-03 01:15:00";
  const cases = [
    [{ filters: [{ column: 2, op: "eq", value: repeated }], sortColumn: 2 }, [2, 1]],
    [{ filters: [{ column: 2, op: "between", value: earlier, upper: repeated }], sortColumn: 2 }, [2, 3, 1]],
    [{ filters: [{ column: 2, op: "in", values: [repeated, earlier] }], sortColumn: 4 }, [3, 1, 2]],
    [{ filters: [{ column: 2, op: "eq", value: "2024-03-10 02:30:00" }] }, []],
    [{ filters: [{ column: 2, op: "between", value: "2024-03-10 01:59:59", upper: "2024-03-10 03:00:00" }] }, [4, 5]],
    [{ filters: [{ column: 3, op: "eq", value: "2024-02-29" }] }, [6]],
    [{ filters: [{ column: 3, op: "ge", value: "2024-11-03" }], sortColumn: 3, sortKeys: [{ column: 2, descending: true }] }, [1, 3, 2]],
    [{ query: "01:30:00" }, [1, 2]],
    [{ filters: [{ column: 5, op: "eq", value: repeated }] }, [1, 2]],
    [{ filters: [{ column: 4, op: "missing" }] }, [7]],
    [{ filters: [{ column: 2, op: "not_in", values: [repeated] }] }, [3, 4, 5, 6]],
  ];
  const invalid = [
    { column: 3, op: "eq", value: "2023-02-29" },
    { column: 4, op: "between", value: repeated, upper: earlier },
  ];
  const [ready, ...results] = run(execute(setup),
    ...cases.flatMap(([query]) => ["table", "queryCode"].map(op => ({ op, name: "events", ...query }))),
    ...invalid.map(filter => ({ op: "queryCode", name: "events", filters: [filter] })));
  assert.ok(ready.ok, ready.error);
  const lines = [setup];
  for (const [i, [, expected]] of cases.entries()) {
    const page = results[i * 2], copy = results[i * 2 + 1];
    assert.ok(page.ok, page.error);
    assert.deepEqual(page.table.sourceRows ?? [], expected);
    assert.ok(copy.ok, copy.error);
    assert.equal(copy.output, "");
    assert.equal(copy.table, undefined);
    lines.push("cat(paste((" + copy.queryCode + ")$id, collapse=','), '\\n', sep='')");
  }
  for (const reply of results.slice(2 * cases.length)) {
    assert.equal(reply.ok, false);
    assert.equal(reply.queryCode, undefined);
    assert.match(reply.error, /date or time/i);
  }
  // Replay in a clean process that has no OpenIDE helpers and another TZ.
  const replay = spawnSync("Rscript", ["--vanilla", "-"], {
    cwd: project, env: { ...env, TZ: "UTC" }, input: lines.join("\n"), encoding: "utf8", timeout: 15000,
  });
  assert.equal(replay.status, 0, replay.stderr);
  assert.deepEqual(replay.stdout.trimEnd().split(/\r?\n/), cases.map(([, ids]) => ids.join(",")));
});

test("query code quotes names, missing values and sort keys without running", { timeout: 90000 }, t => {
  const { run } = fixture(t);
  const hostile = "a']; stop('oops') #";
  const demo = 'demo <- data.frame(id = 1:120, group = rep(c("A", "B", "C"), 40), ' +
    '"净 额" = rep(c(10, NA, 30, 10), 30), check.names = FALSE, stringsAsFactors = FALSE)';
  const benchFilters = [
    { column: 2, op: "eq", value: "A" },
    { column: 3, op: "present" },
  ];
  const benchSort = { sortColumn: 3, descending: true, sortKeys: [{ column: 1 }] };
  const requests = [execute(demo + `
    twins <- data.frame(a = c("keep", "drop"), a = c("drop", "keep"), check.names = FALSE, stringsAsFactors = FALSE)
    notes <- data.frame(who = c("O'Brien", "OBrien", "x"), stringsAsFactors = FALSE)
    assign(${JSON.stringify(hostile)}, data.frame(v = 2:1))
    bad <- data.frame(id = 1:2)
    bad$item <- list(1, 2)
    days <- data.frame(day = as.Date("2020-01-02"))
    class(days$day) <- c("custom_day", "Date")
    as.character.custom_day <- function(...) stop("unexpected conversion")
    nest <- list(demo)
    hits <- 0L
    makeActiveBinding("trap", function() { hits <<- hits + 1L; data.frame(id = 1) }, .GlobalEnv)
  `)];
  const add = request => {
    requests.push(request);
    return requests.length;
  };
  const benchID = add({ op: "queryCode", name: "demo", columnLimit: 1, filters: benchFilters, ...benchSort });
  const twinsID = add({ op: "queryCode", name: "twins", filters: [{ column: 2, op: "eq", value: "keep" }] });
  const notesID = add({ op: "queryCode", name: "notes", filters: [{ column: 1, op: "eq", value: "O'Brien" }] });
  const groupedID = add({ op: "queryCode", name: "demo", filters: [
    { column: 2, op: "eq", value: "A", group: 1 },
    { column: 3, op: "missing", group: 1, or: true },
  ] });
  const narrowedID = add({ op: "queryCode", name: "demo", filters: [
    { column: 2, op: "eq", value: "A", group: 1 },
    { column: 3, op: "missing", group: 1, or: true },
    { column: 1, op: "le", value: "12" },
  ] });
  const flatID = add({ op: "queryCode", name: "demo", filters: [
    { column: 2, op: "eq", value: "A" },
    { column: 3, op: "missing", or: true },
    { column: 1, op: "le", value: "12" },
  ] });
  const searchID = add({ op: "queryCode", name: "demo", query: "b" });
  const bothID = add({ op: "queryCode", name: "demo", query: "b", filters: [{ column: 2, op: "eq", value: "A" }] });
  const viewID = add(execute("View(head(demo, 3))"));
  const unnamedID = add({
    op: "queryCode", name: "head(demo)", previewID: String(viewID), filters: benchFilters, ...benchSort,
  });
  const hostileID = add({ op: "queryCode", name: hostile, filters: [{ column: 1, op: "ge", value: "2" }] });
  const badID = add({ op: "queryCode", name: "bad", filters: [{ column: 2, op: "missing" }] });
  const sortID = add({ op: "queryCode", name: "bad", sortColumn: 1, sortKeys: [{ column: 2 }] });
  const scanID = add({ op: "queryCode", name: "bad", columnLimit: 1, query: "1" });
  const daysID = add({ op: "queryCode", name: "days", filters: [{ column: 1, op: "eq", value: "2020-01-02" }] });
  const trapID = add({ op: "queryCode", name: "trap", filters: [{ column: 1, op: "ge", value: "1" }] });
  const nestTableID = add({ op: "table", name: "nest", objectPath: [1], limit: 1 });
  const nestID = add({
    op: "queryCode", name: "nest[[1]]", previewID: String(nestTableID), filters: benchFilters, ...benchSort,
  });
  const forgedID = add({
    op: "queryCode", name: "nest[[1]]; stop('nope')", previewID: String(nestTableID), filters: benchFilters,
  });
  const checkID = add(execute(
    'cat(nrow(demo), ncol(demo), sum(demo$id), hits, "copied" %in% ls(envir = .GlobalEnv), sep = " ")',
  ));
  const replies = run(...requests);
  const at = id => replies[id - 1];
  const benchReply = at(benchID);
  assert.ok(benchReply.ok, benchReply.error);
  assert.equal(benchReply.output, "");
  assert.equal(benchReply.table, undefined);
  assert.match(benchReply.queryCode, /x <- demo\n/);
  assert.match(benchReply.queryCode, /\[\["净 额"\]\]/);
  assert.match(benchReply.queryCode, /\[\["group"\]\]/);
  assert.match(benchReply.queryCode, /== "A"/);
  assert.match(benchReply.queryCode, /!base::is\.na\(x\[\["净 额"\]\]\)/);
  assert.match(benchReply.queryCode, /method = "radix"/);
  assert.match(benchReply.queryCode, /decreasing = base::c\(TRUE, FALSE\)/);
  assert.doesNotMatch(benchReply.queryCode, /base::get\("demo"/);
  assert.doesNotMatch(benchReply.queryCode, /\beval\s*\(/);
  const twinsReply = at(twinsID);
  assert.ok(twinsReply.ok, twinsReply.error);
  assert.equal(twinsReply.output, "");
  assert.match(twinsReply.queryCode, /\[\[2L\]\]/);
  assert.doesNotMatch(twinsReply.queryCode, /\[\["a"\]\]/);
  const notesReply = at(notesID);
  assert.ok(notesReply.ok, notesReply.error);
  assert.equal(notesReply.output, "");
  assert.match(notesReply.queryCode, /"O'Brien"/);
  assert.match(notesReply.queryCode, /drop = FALSE/);
  for (const id of [groupedID, narrowedID, flatID, searchID, bothID, hostileID, nestID]) {
    const reply = at(id);
    assert.ok(reply.ok, reply.error);
    assert.equal(reply.output, "");
    assert.equal(reply.table, undefined);
  }
  assert.match(at(searchID).queryCode, /fixed = TRUE/);
  assert.match(at(searchID).queryCode, /"b"/);
  const unnamed = at(unnamedID);
  assert.ok(unnamed.ok, unnamed.error);
  assert.equal(unnamed.queryUnnamed, true);
  assert.equal(unnamed.queryCode, undefined);
  assert.equal(unnamed.output, "");
  assert.equal(JSON.stringify(unnamed).includes("head(demo)"), false);
  const nestReply = at(nestID);
  assert.match(nestReply.queryCode, /nest\[\[1L\]\]/);
  assert.doesNotMatch(nestReply.queryCode, /nest\[\[1\]\]/);
  assert.ok(at(viewID).ok, at(viewID).error);
  assert.ok(at(nestTableID).ok, at(nestTableID).error);
  const forged = at(forgedID);
  assert.equal(forged.ok, false);
  assert.match(forged.error, /expired/i);
  assert.equal(forged.output, "");
  for (const [id, code, column] of [[badID, "queryFilterType", 2], [daysID, "queryFilterType", 1],
    [sortID, "querySortType", 2], [scanID, "querySearchType", 2]]) {
    const reply = at(id);
    assert.equal(reply.errorCode, code);
    assert.equal(reply.queryColumn, column);
    assert.equal(reply.queryCode, undefined);
    assert.equal(reply.ok, false, reply.queryCode);
    assert.match(reply.error, /Cannot copy this query/);
    assert.equal(reply.output, "");
  }
  const trap = at(trapID);
  assert.equal(trap.ok, false);
  assert.match(trap.error, /Evaluate this binding first/);
  assert.equal(trap.errorCode, undefined);
  assert.equal(trap.queryColumn, undefined);
  assert.equal(trap.output, "");
  const check = at(checkID);
  assert.ok(check.ok, check.error);
  assert.equal(check.output.trim(), "120 3 7260 0 FALSE");
  assert.doesNotMatch(check.output, /oops|nope/);
  const pasted = fixture(t).run(execute([
    demo,
    'twins <- data.frame(a = c("keep", "drop"), a = c("drop", "keep"), check.names = FALSE, stringsAsFactors = FALSE)',
    'notes <- data.frame(who = c("O\'Brien", "OBrien", "x"), stringsAsFactors = FALSE)',
    "assign(" + JSON.stringify(hostile) + ", data.frame(v = 2:1))",
    "nest <- list(demo)",
    "bench <- " + benchReply.queryCode,
    'writeLines(paste("bench", nrow(bench), bench$id[[1]], bench[["净 额"]][[1]]))',
    "twins_out <- " + twinsReply.queryCode,
    'writeLines(paste("twins", nrow(twins_out), twins_out[[1]][[1]], twins_out[[2]][[1]]))',
    "notes_out <- " + notesReply.queryCode,
    'writeLines(paste("notes", nrow(notes_out), notes_out$who[[1]]))',
    "grouped <- " + at(groupedID).queryCode,
    'writeLines(paste("grouped", nrow(grouped)))',
    "narrowed <- " + at(narrowedID).queryCode,
    'writeLines(paste("narrowed", nrow(narrowed), paste(narrowed$id, collapse = ",")))',
    "flat <- " + at(flatID).queryCode,
    'writeLines(paste("flat", nrow(flat)))',
    "search <- " + at(searchID).queryCode,
    'writeLines(paste("search", nrow(search)))',
    "both <- " + at(bothID).queryCode,
    'writeLines(paste("both", nrow(both)))',
    "hostile_out <- " + at(hostileID).queryCode,
    'writeLines(paste("hostile", nrow(hostile_out), hostile_out$v[[1]]))',
    "nested <- " + nestReply.queryCode,
    'writeLines(paste("nested", nrow(nested), nested$id[[1]]))',
  ].join("\n")));
  assert.ok(pasted[0].ok, pasted[0].error);
  const output = pasted[0].output;
  assert.match(output, /^bench 30 7 30$/m);
  assert.match(output, /^twins 1 drop keep$/m);
  assert.match(output, /^notes 1 O'Brien$/m);
  assert.match(output, /^grouped 60$/m);
  assert.match(output, /^narrowed 6 1,2,4,6,7,10$/m);
  assert.match(output, /^flat 42$/m);
  assert.match(output, /^search 40$/m);
  assert.match(output, /^both 0$/m);
  assert.match(output, /^hostile 1 2$/m);
  assert.match(output, /^nested 30 7$/m);
  assert.doesNotMatch(output, /oops|nope/);
});

test("haven import keeps SAS and XPT names, labels, dates and explicit encoding in copied code", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      if (!requireNamespace("haven", quietly=TRUE) || !"write_sas" %in% getNamespaceExports("haven")) {
        cat("no haven")
      } else local({
        d <- data.frame(subject=101:130, site=rep(c("杭州","南京","成都"),10),
                        visit=as.Date("2025-03-01")+0:29, score=seq(63,92))
        attr(d$subject,"label") <- "Participant code"
        attr(d$site,"label") <- "研究中心"
        attr(d$visit,"label") <- "Assessment date"
        attr(d$score,"label") <- "Overall score"
        suppressWarnings(haven::write_sas(d, "a 'visit'.SAS7BDAT"))
        haven::write_xpt(d, "visits.xpt", version=8)
      })`));
    assert.ok(setup.ok, setup.error);
    if (setup.output === "no haven") return t.skip("optional haven writer unavailable");
    for (const [path, reader] of [["a 'visit'.SAS7BDAT", "read_sas"], ["visits.xpt", "read_xpt"]]) {
      const request = { path, name: "study visits", sampleRows: 2, header: true, naStrings: [] };
      if (reader === "read_sas") request.encoding = "UTF-8";
      const preview = await send({ ...request, op: "importPreview" });
      assert.ok(preview.ok, preview.error);
      const p = preview.importPreview;
      assert.equal(p.truncated, true);
      assert.deepEqual(p.rows, [["101","杭州","2025-03-01","63"],["102","南京","2025-03-02","64"]]);
      assert.deepEqual(p.columns.map(c => c.name), ["subject","site","visit","score"]);
      assert.equal(p.columns[1].label, "研究中心");
      assert.equal(p.columns[2].type, "Date");
      assert.equal(p.columns[2].format, "DATE");
      assert.ok(p.code.includes("haven::" + reader + "("));
      assert.equal(p.code.includes('encoding = "UTF-8"'), reader === "read_sas");
      assert.doesNotMatch(p.code, /n_max/);
      const copy = await send(execute('stopifnot(!exists("study visits")); ' + p.code +
        '; expected <- get("study visits"); rm(list="study visits")'));
      assert.ok(copy.ok, copy.error);
      const commit = await send({ ...request, op: "importData" });
      assert.ok(commit.ok, commit.error);
      assert.equal(commit.importPreview.code, p.code);
      assert.equal(commit.importPreview.rowCount, 30);
      assert.deepEqual(commit.importPreview.columns, p.columns);
      const refused = await send({ ...request, op: "importData" });
      assert.equal(refused.errorCode, "importObjectExists");
      const compare = await send(execute('stopifnot(identical(expected,get("study visits"))); rm(list="study visits")'));
      assert.ok(compare.ok, compare.error);
    }
  } finally {
    await stop();
  }
});

test("haven import rejects invalid UTF-8 before preview or replacement and decodes explicit Latin-1", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      keep <- 42L
      if (!requireNamespace("haven", quietly=TRUE) || !"write_sas" %in% getNamespaceExports("haven")) {
        cat("no haven")
      } else local({
        path <- "legacy.sas7bdat"
        d <- data.frame(site=c("east","west","cafX"))
        suppressWarnings(haven::write_sas(d, path))
        bytes <- readBin(path, "raw", n=file.size(path))
        at <- grepRaw("cafX", bytes, fixed=TRUE, all=TRUE)
        stopifnot(length(at) == 1L)
        bytes[at+3L] <- as.raw(233L)
        writeBin(bytes, path)
      })`));
    assert.ok(setup.ok, setup.error);
    if (setup.output === "no haven") return t.skip("optional haven writer unavailable");
    const request = { path: "legacy.sas7bdat", name: "keep", encoding: "UTF-8" };
    const early = await send({ ...request, op: "importPreview", sampleRows: 1 });
    assert.ok(early.ok, early.error);
    for (const op of ["importPreview", "importData"]) {
      const bad = await send({ ...request, op, replace: true });
      assert.equal(bad.ok, false);
      assert.equal(bad.errorCode, "importHavenRead");
      assert.equal(bad.importPreview, undefined);
    }
    assert.ok((await send(execute("stopifnot(identical(keep,42L))"))).ok);
    const fixed = { ...request, encoding: "latin1" };
    const preview = await send({ ...fixed, op: "importPreview" });
    assert.ok(preview.ok, preview.error);
    assert.deepEqual(preview.importPreview.rows, [["east"], ["west"], ["café"]]);
    const imported = await send({ ...fixed, op: "importData", replace: true });
    assert.ok(imported.ok, imported.error);
    const compare = await send(execute("expected <- keep; " + preview.importPreview.code +
      '; stopifnot(identical(keep, expected), keep$site[3] == "café")'));
    assert.ok(compare.ok, compare.error);
  } finally {
    await stop();
  }
});

test("haven import retains SPSS special missing values, Stata value labels and variable labels", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(`
      if (!requireNamespace("haven", quietly=TRUE)) {
        cat("no haven")
      } else local({
        d <- data.frame(code=haven::labelled_spss(c(1,9,NA), c(Yes=1,Skip=9), na_values=9, label="Answer"))
        haven::write_sav(d, "results.sav")
        haven::write_sav(d, "results.zsav", compress="zsav")
        d$code <- haven::labelled(c(1,9,haven::tagged_na("a")), c(Yes=1,Skip=9), label="Answer")
        haven::write_dta(d, "results.dta")
      })`));
    assert.ok(setup.ok, setup.error);
    if (setup.output === "no haven") return t.skip("optional haven package unavailable");
    for (const ext of ["sav", "zsav", "dta"]) {
      const request = { path: "results." + ext, name: "result", sampleRows: 2 };
      const preview = await send({ ...request, op: "importPreview" });
      assert.ok(preview.ok, preview.error);
      const p = preview.importPreview;
      assert.equal(p.columns[0].label, "Answer");
      assert.equal(p.columns[0].type, ext === "dta" ? "haven_labelled" : "haven_labelled_spss");
      assert.equal(p.code.includes("user_na = TRUE"), ext !== "dta");
      const copy = await send(execute(p.code + "; expected <- result; rm(result)"));
      assert.ok(copy.ok, copy.error);
      const commit = await send({ ...request, op: "importData" });
      assert.ok(commit.ok, commit.error);
      const checks = ext === "dta" ? 'haven::na_tag(result$code)[3] == "a"' : 'attr(result$code,"na_values") == 9';
      const verify = await send(execute('stopifnot(identical(expected,result), attr(result$code,"labels")[["Skip"]] == 9, ' + checks + '); rm(result)'));
      assert.ok(verify.ok, verify.error);
    }
  } finally {
    await stop();
  }
});

test("haven import attaches only the chosen SAS catalog and reproduces value labels in code", async t => {
  const { project, open } = fixture(t);
  const { send, stop } = open();
  const sidecar = "formats '研究'.SAS7BCAT";
  try {
    const setup = await send(execute(readFileSync(new URL("./testdata/sas-catalog.R", import.meta.url), "utf8")));
    assert.ok(setup.ok, setup.error);
    if (setup.output === "no haven") return t.skip("optional haven writer unavailable");
    writeFileSync(join(project, sidecar), readFileSync(join(project, "formats.sas7bcat")));
    const base = { path: "answers.sas7bdat", name: "answers", sampleRows: 2 };
    const plain = await send({ ...base, op: "importPreview" });
    assert.ok(plain.ok, plain.error);
    assert.doesNotMatch(plain.importPreview.code, /catalog_file/);
    assert.equal(plain.importPreview.catalogColumns, undefined);
    assert.notEqual(plain.importPreview.columns[0].type, "haven_labelled");
    const withLabels = { ...base, catalogFile: sidecar, catalogEncoding: "UTF-8" };
    const sample = await send({ ...withLabels, op: "importPreview" });
    assert.ok(sample.ok, sample.error);
    assert.equal(sample.importPreview.sampled, 2);
    assert.equal(sample.importPreview.truncated, true);
    assert.equal(sample.importPreview.catalogColumns, 1);
    assert.equal(sample.importPreview.columns[0].label, "Your answer");
    assert.equal(sample.importPreview.columns[0].type, "haven_labelled");
    assert.match(sample.importPreview.code, /catalog_file = /);
    assert.match(sample.importPreview.code, /catalog_encoding = "UTF-8"/);
    const committed = await send({ ...withLabels, op: "importData" });
    assert.ok(committed.ok, committed.error);
    assert.equal(committed.importPreview.rowCount, 3);
    assert.equal(committed.importPreview.code, sample.importPreview.code);
    const copied = await send(execute('expected <- answers; rm(answers)\n' + sample.importPreview.code +
      '\nstopifnot(identical(answers,expected), identical(attr(answers$answer,"labels"), c(Yes=1,No=2)))'));
    assert.ok(copied.ok, copied.error);
    // Only the catalog uses Latin-1. Inheriting UTF-8 from the data file
    // would leave an invalid label name, even though all values are numeric.
    const latin = readFileSync(join(project, sidecar));
    const label = latin.indexOf("Yes");
    assert.ok(label > 0);
    latin[label + 1] = 0xe9;
    writeFileSync(join(project, sidecar), latin);
    const invalid = await send({ ...base, op: "importData", replace: true, catalogFile: sidecar, encoding: "UTF-8" });
    assert.equal(invalid.ok, false);
    const recovered = await send({ ...withLabels, op: "importPreview", encoding: "UTF-8", catalogEncoding: "latin1", name: "decoded" });
    assert.ok(recovered.ok, recovered.error);
    const decoded = await send(execute(recovered.importPreview.code +
      '\nstopifnot(identical(names(attr(decoded$answer,"labels")), c("Yés","No")))'));
    assert.ok(decoded.ok, decoded.error);
    writeFileSync(join(project, sidecar), "broken");
    const failed = await send({ ...withLabels, op: "importData", replace: true });
    assert.equal(failed.ok, false);
    assert.equal(failed.errorCode, "importCatalogRead");
    const untouched = await send(execute("stopifnot(identical(answers,expected))"));
    assert.ok(untouched.ok, untouched.error);
  } finally { await stop(); }
});

test("haven import rejects unsafe or unmatched SAS catalogs before replacing data", async t => {
  const { project, open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute(readFileSync(new URL("./testdata/sas-catalog.R", import.meta.url), "utf8")));
    assert.ok(setup.ok, setup.error);
    if (setup.output === "no haven") return t.skip("optional haven writer unavailable");
    const other = await send(execute('original <- 17L; other <- data.frame(x=c(1,2));' +
      'suppressWarnings(haven::write_sas(other,"other.sas7bdat")); haven::write_xpt(other,"other.xpt")'));
    assert.ok(other.ok, other.error);
    const catalogFile = "formats.sas7bcat";
    writeFileSync(join(project, "large.sas7bcat"), Buffer.alloc(8 * 1024 * 1024));
    writeFileSync(join(project, "other.csv"), "x\n1\n2\n");
    writeFileSync(join(dirname(project), "secret.sas7bcat"), readFileSync(join(project, catalogFile)));
    if (process.platform !== "win32") symlinkSync(catalogFile, join(project, "alias.sas7bcat"));
    const req = { op: "importData", name: "original", replace: true, path: "answers.sas7bdat" };
    for (const [extra, code] of [
      [{ catalogEncoding: "UTF-8" }, "importCatalogPath"],
      [{ catalogFile, catalogEncoding: "not an encoding" }, "importCatalogEncoding"],
      [{ catalogFile: "../secret.sas7bcat" }, "importCatalogPath"],
      [{ catalogFile: "alias.sas7bcat" }, "importCatalogPath"],
      [{ catalogFile: "https://example.invalid/f.sas7bcat" }, "importCatalogPath"],
      [{ catalogFile: "answers.sas7bdat" }, "importCatalogPath"],
      [{ catalogFile: 7 }, "importCatalogPath"],
      [{ catalogFile: "large.sas7bcat" }, "importCatalogLimit"],
      [{ catalogFile, path: "other.sas7bdat" }, "importCatalogNoMatch"],
      [{ catalogFile, path: "other.csv" }], [{ catalogFile, path: "other.xpt" }], [{ path: catalogFile }],
    ]) {
      const reply = await send({ ...req, ...extra });
      assert.equal(reply.ok, false, JSON.stringify(extra));
      if (code) assert.equal(reply.errorCode, code);
      assert.equal(reply.importPreview, undefined);
      assert.equal(reply.imported, undefined);
    }
    const unchanged = await send(execute("stopifnot(identical(original,17L))"));
    assert.ok(unchanged.ok, unchanged.error);
  } finally { await stop(); }
});

test("haven import refuses invalid settings, damaged files and oversized data before replacement", t => {
  const { run, project } = fixture(t);
  writeFileSync(join(project, "large.xpt"), Buffer.alloc(8 * 1024 * 1024 + 1));
  writeFileSync(join(project, "broken.sas7bdat"), "id,score\n1,42\n");
  const request = { op: "importData", path: "broken.sas7bdat", name: "keep", replace: true };
  const cases = [
    { encoding: "UTF-8\nanything" }, { delimiter: ";" }, { header: false }, { colClasses: ["integer"] },
    { catalogFile: "../other.sas7bcat" }, { path: "large.xpt", encoding: "UTF-8" },
    { path: "../broken.sas7bdat" }, { path: "large.xpt" }, {},
  ];
  const [setup, ...results] = run(execute('keep <- 17L'), ...cases.map(extra => ({ ...request, ...extra })),
    execute("stopifnot(identical(keep,17L))"));
  assert.ok(setup.ok);
  assert.ok(results.pop().ok);
  for (const reply of results) {
    assert.equal(reply.ok, false);
    assert.equal(reply.imported, undefined);
    assert.equal(reply.importPreview, undefined);
  }
  assert.equal(results[0].errorCode, "importHavenEncoding");
  assert.equal(results.at(-2).errorCode, "importHavenLimit");
  assert.ok(["importHavenMissing","importHavenRead"].includes(results.at(-1).errorCode));
});

test("haven import checks metadata width and compressed record count before assigning", t => {
  const { run } = fixture(t);
  const [setup, wide, sample, tooMany, verify] = run(execute(`
    keep <- "original"
    if (!requireNamespace("haven", quietly=TRUE)) {
      cat("no haven")
    } else local({
      haven::write_dta(as.data.frame(matrix(0, nrow=1, ncol=257)), "wide.dta")
      haven::write_sav(as.data.frame(matrix(0, nrow=4000, ncol=251)), "rows.sav")
    })`),
    { op: "importPreview", path: "wide.dta" },
    { op: "importPreview", path: "rows.sav", sampleRows: 1 },
    { op: "importData", path: "rows.sav", name: "keep", replace: true },
    execute('stopifnot(identical(keep,"original"))'));
  assert.ok(setup.ok, setup.error);
  if (setup.output === "no haven") return t.skip("optional haven package unavailable");
  assert.equal(wide.errorCode, "importHavenLimit");
  assert.match(wide.error, /256 columns/);
  assert.ok(sample.ok, sample.error);
  assert.equal(sample.importPreview.sampled, 1);
  assert.equal(sample.importPreview.truncated, true);
  assert.equal(tooMany.errorCode, "importHavenLimit");
  assert.match(tooMany.error, /1000000 cells/);
  assert.ok(verify.ok, verify.error);
});

test("haven import explains a missing reader without falling back to text or installing packages", t => {
  const { run, project } = fixture(t, "", { baseLibraries: true });
  writeFileSync(join(project, "table.xpt"), "id,value\n1,10\n");
  const [probe, preview, commit, check] = run(execute('cat(requireNamespace("haven", quietly=TRUE))'),
    { op: "importPreview", path: "table.xpt" },
    { op: "importData", path: "table.xpt", name: "data_xpt" }, execute('stopifnot(!exists("data_xpt"))'));
  if (probe.output === "TRUE") return t.skip("haven is installed in R's base library");
  for (const reply of [preview, commit]) {
    assert.equal(reply.ok, false);
    assert.equal(reply.errorCode, "importHavenMissing");
    assert.match(reply.error, /haven/);
  }
  assert.ok(check.ok, check.error);
});

test("CSV import overrides one column while the others infer from the full file", async t => {
  const { project, open } = fixture(t);
  writeFileSync(join(project, "data.csv"), "sku,id,note\n001,42,1\n002,12,2\n003,9007199254740993,later\n");
  const wide = Array.from({ length: 256 }, (_, i) => "v" + i);
  writeFileSync(join(project, "sparse.csv"), wide.join(",") + "\n" + "1\n".repeat(4000));
  const { send, stop } = open();
  try {
    const request = { path: "data.csv", name: "products", sampleRows: 1, colClasses: ["character", "auto", "auto"] };
    const preview = await send({ ...request, op: "importPreview" });
    assert.ok(preview.ok, preview.error);
    const p = preview.importPreview;
    assert.deepEqual(p.rows, [["001", "42", "1"]]);
    assert.deepEqual(p.columns.map(c => c.type), ["character", "integer", "integer"]);
    assert.match(p.code, /colClasses = c\("character", NA_character_, NA_character_\)/);
    const saved = await send(execute(p.code + "; expected <- products; rm(products)"));
    assert.ok(saved.ok, saved.error);
    const commit = await send({ ...request, op: "importData" });
    assert.ok(commit.ok, commit.error);
    assert.equal(commit.importPreview.code, p.code);
    assert.deepEqual(commit.importPreview.columns.map(c => c.type), ["character", "character", "character"]);
    const last = await send({ op: "table", name: "products", offset: 2 });
    assert.deepEqual(last.table.rows, [["003", "9007199254740993", "later"]]);
    const sparse = { path: "sparse.csv", name: "products", replace: true, sampleRows: 1 };
    assert.ok((await send({ ...sparse, op: "importPreview" })).ok);
    for (const options of [{}, { colClasses: ["character", ...Array(255).fill("auto")] }]) {
      const refused = await send({ ...sparse, ...options, op: "importData" });
      assert.equal(refused.ok, false);
      assert.match(refused.error, /1000000 cells/);
      assert.equal(refused.imported, undefined);
    }
    assert.ok((await send(execute("stopifnot(identical(products, expected))"))).ok);
  } finally {
    await stop();
  }
});

test("CSV import keeps short and quoted records but refuses hidden fields and split rows", async t => {
  const { project, open } = fixture(t);
  const path = join(project, "records.csv");
  writeFileSync(path, '编号,说明,数量\r\n1,"温度,十\r\n度",9\r\n2,北京\r\n3\r\n');
  const { send, stop } = open();
  try {
    const request = { path: "records.csv", name: "records" };
    const preview = await send({ ...request, op: "importPreview" });
    assert.ok(preview.ok, preview.error);
    assert.deepEqual(preview.importPreview.columns.map(c => c.name), ["编号", "说明", "数量"]);
    assert.deepEqual(preview.importPreview.rows, [["1", "温度,十\n度", "9"], ["2", "北京", null], ["3", "", null]]);
    const saved = await send(execute(preview.importPreview.code + "; expected <- records; rm(records)"));
    assert.ok(saved.ok, saved.error);
    const commit = await send({ ...request, op: "importData" });
    assert.ok(commit.ok, commit.error);
    assert.equal(commit.importPreview.rowCount, 3);
    for (const [text, header] of [
      ["编号,说明\n1,a,b\n2,c,d\n", true],
      ["编号,说明\n1,a\n2,b\n3,c\n4,d\n5,e,extra\n", true],
      ["1,a\n2,b\n3,c\n4,d\n5,e\n6,f,extra\n", false],
    ]) {
      writeFileSync(path, text);
      for (const op of ["importPreview", "importData"]) {
        const refused = await send({ ...request, op, header, replace: true, sampleRows: 1 });
        assert.equal(refused.ok, false);
        assert.match(refused.error, /Cannot read the import file/);
        assert.equal(refused.imported, undefined);
        assert.equal(refused.importPreview, undefined);
      }
    }
    writeFileSync(path, "1\n2\n3,three\n");
    const inferred = await send({ ...request, op: "importPreview", sampleRows: 1, header: false });
    assert.ok(inferred.ok, inferred.error);
    assert.deepEqual(inferred.importPreview.rows, [["1", ""]]);
    assert.ok((await send(execute("stopifnot(identical(records, expected))"))).ok);
  } finally {
    await stop();
  }
});

test("CSV import keeps lone quoted empty fields and skips only physical blank lines", async t => {
  const { project, open } = fixture(t);
  const { send, stop } = open();
  try {
    const request = { path: "empty.csv", name: "records", colClasses: ["character"] };
    for (const [text, values] of [
      ['id\na\n""\nb\n', ["a", "", "b"]],
      ['\r\nid\r\n\r\n甲\r\n""\r\n\r\n"乙\r\n\r\n丙"\r\n', ["甲", "", "乙\n\n丙"]],
      ['id\n\na\n\nb\n', ["a", "b"]],
      ['id\n1\n2\n3\n4\n5\n\n""', ["1", "2", "3", "4", "5", ""]],
    ]) {
      writeFileSync(join(project, request.path), text);
      const preview = await send({ ...request, op: "importPreview" });
      assert.ok(preview.ok, preview.error);
      assert.deepEqual(preview.importPreview.rows, values.map(value => [value]));
      const copied = await send(execute(preview.importPreview.code + "; expected <- records; rm(records)"));
      assert.ok(copied.ok, copied.error);
      const commit = await send({ ...request, op: "importData" });
      assert.ok(commit.ok, commit.error);
      assert.equal(commit.importPreview.rowCount, values.length);
      assert.equal(commit.importPreview.code, preview.importPreview.code);
      assert.ok((await send(execute("stopifnot(identical(records, expected))"))).ok);
    }
  } finally {
    await stop();
  }
});

test("CSV import preserves long IDs, accepts a missing final newline and refuses unfinished quotes", async t => {
  const { project, open } = fixture(t);
  writeFileSync(join(project, "ids.csv"), 'id,n\n9007199254740993,"a""b"\n9223372036854775807,"two\nlines"');
  const { send, stop } = open();
  try {
    const request = { path: "ids.csv", name: "ids" };
    const preview = await send({ ...request, op: "importPreview" });
    assert.ok(preview.ok, preview.error);
    const expected = [["9007199254740993", 'a"b'], ["9223372036854775807", "two\nlines"]];
    assert.deepEqual(preview.importPreview.rows, expected);
    assert.match(preview.importPreview.code, /numerals = "no\.loss"/);
    const copied = await send(execute(preview.importPreview.code + "; saved <- ids; rm(ids)"));
    assert.ok(copied.ok, copied.error);
    const imported = await send({ ...request, op: "importData" });
    assert.ok(imported.ok, imported.error);
    assert.equal(imported.importPreview.code, preview.importPreview.code);
    assert.deepEqual((await send({ op: "table", name: "ids" })).table.rows, expected);
    for (const end of ["\n", ""]) {
      writeFileSync(join(project, "ids.csv"), 'id,n\n1,a\n2,"x\n3,c\n4,d' + end);
      for (const op of ["importPreview", "importData"]) {
        const refused = await send({ ...request, op, replace: true });
        assert.equal(refused.ok, false);
        assert.match(refused.error, /Cannot read the import file/);
        assert.equal(refused.importPreview, undefined);
        assert.equal(refused.imported, undefined);
      }
    }
    assert.ok((await send(execute("stopifnot(identical(ids, saved))"))).ok);
  } finally {
    await stop();
  }
});

test("CSV import preview quotes the read and does not assign until the name is free", { timeout: 40000 }, async t => {
  const { project, open } = fixture(t);
  const secret = "秘密不会进预览";
  const scores = [
    "id,净 额,n",
    "#keep,10,1",
    "b,,2",
    "c,NA,3",
    "d,20,4",
    "",
  ].join("\n");
  writeFileSync(join(project, "scores.csv"), scores);
  writeFileSync(join(project, "other.csv"), "id,净 额,n\nz,1,9\n");
  writeFileSync(join(project, "empty.csv"), "id,净 额,n\n");
  writeFileSync(join(project, "bad.csv"), "id,净 额,n\na,1,b\n");
  writeFileSync(join(project, "notes.csv"), "name;city\nO'Brien;上海\n");
  writeFileSync(join(project, "tabs.csv"), "name\tcity\nA\tB\n");
  writeFileSync(join(project, "plain.csv"), "#keep,1\nb,2\n");
  writeFileSync(join(project, "latin.csv"), Buffer.concat([
    Buffer.from("name\n"),
    Buffer.from([0x63, 0x61, 0x66, 0xe9, 0x0a]),
  ]));
  writeFileSync(join(project, "nul.csv"), Buffer.from("a,b\n1,\0\n"));
  writeFileSync(join(project, "sheet.xlsx"), secret);
  writeFileSync(join(project, "huge.csv"), Buffer.alloc(8 * 1024 * 1024 + 1, 0x61));
  const wide = Array.from({ length: 257 }, (_, i) => "c" + i);
  writeFileSync(join(project, "wide.csv"), wide.join(",") + "\n" + wide.map(() => "1").join(",") + "\n");
  mkdirSync(join(project, "nested"));
  writeFileSync(join(project, "nested", "inner.csv"), "a\n1\n");
  writeFileSync(join(dirname(project), "secret.csv"), secret + "\n");
  symlinkSync(join(dirname(project), "secret.csv"), join(project, "link.csv"));
  symlinkSync(join(project, "scores.csv"), join(project, "alias.csv"));

  const session = open();
  const replies = [];
  const send = async request => {
    const reply = await session.send(request);
    replies.push(reply);
    return reply;
  };
  const typed = {
    path: "scores.csv",
    colClasses: ["character", "numeric", "integer"],
    naStrings: ["NA"],
  };
  const text = { path: "scores.csv", colClasses: ["character", "character", "character"] };
  try {
    const preview = await send({ op: "importPreview", name: "scores", sampleRows: 2, ...typed, replace: true });
    assert.ok(preview.ok, preview.error);
    assert.equal(preview.imported, undefined);
    assert.equal(preview.importPreview.sampled, 2);
    assert.equal(preview.importPreview.truncated, true);
    assert.deepEqual(preview.importPreview.rows, [["#keep", "10", "1"], ["b", null, "2"]]);
    assert.deepEqual(preview.importPreview.columns, [
      { name: "id", type: "character" },
      { name: "净 额", type: "numeric" },
      { name: "n", type: "integer" },
    ]);
    const code = preview.importPreview.code;
    assert.match(code, /^scores <- utils::read\.table\("scores\.csv", /);
    assert.match(code, /header = TRUE/);
    assert.match(code, /sep = ","/);
    assert.match(code, /fileEncoding = "UTF-8"/);
    assert.match(code, /na\.strings = c\("NA"\)/);
    assert.match(code, /colClasses = c\("character", "numeric", "integer"\)/);
    assert.match(code, /check\.names = FALSE/);
    assert.match(code, /comment\.char = ""/);
    assert.doesNotMatch(code, /nrows|#keep|openide-r-|仅预览/);

    const markers = await send({ op: "importPreview", name: "labels", sampleRows: 20, ...text, naStrings: ["NA"] });
    assert.ok(markers.ok, markers.error);
    assert.equal(markers.importPreview.sampled, 4);
    assert.equal(markers.importPreview.truncated, false);
    assert.equal(markers.importPreview.rows[1][1], "");
    assert.equal(markers.importPreview.rows[2][1], null);
    assert.match(markers.importPreview.code, /na\.strings = c\("NA"\)/);
    const keptMarker = await send({ op: "importPreview", name: "labels", ...text, naStrings: [] });
    assert.ok(keptMarker.ok, keptMarker.error);
    assert.equal(keptMarker.importPreview.rows[1][1], "");
    assert.equal(keptMarker.importPreview.rows[2][1], "NA");
    assert.match(keptMarker.importPreview.code, /na\.strings = character\(\)/);
    const blanks = await send({ op: "importPreview", name: "labels", ...text, naStrings: ["NA", ""] });
    assert.ok(blanks.ok, blanks.error);
    assert.equal(blanks.importPreview.rows[1][1], null);
    assert.equal(blanks.importPreview.rows[2][1], null);
    assert.match(blanks.importPreview.code, /na\.strings = c\("NA", ""\)/);

    const unnamed = await send({ op: "importPreview", ...text });
    assert.ok(unnamed.ok, unnamed.error);
    assert.match(unnamed.importPreview.code, /^imported <- utils::read\.table\(/);
    const absent = await send(execute('cat(c(exists("scores", inherits=FALSE), exists("labels", inherits=FALSE), exists("imported", inherits=FALSE)), sep="|")'));
    assert.equal(absent.output, "FALSE|FALSE|FALSE");

    const ran = await send(execute(code));
    assert.ok(ran.ok, ran.error);
    const page = await send({ op: "table", name: "scores", limit: 10 });
    assert.ok(page.ok, page.error);
    assert.equal(page.table.total, 4);
    assert.deepEqual(page.table.rows.slice(0, 2), preview.importPreview.rows);
    assert.deepEqual(page.table.rows[2], ["c", null, "3"]);
    assert.equal(page.table.rows[3][0], "d");
    assert.equal(page.table.columns[1].name, "净 额");

    const named = await send({ op: "importData", name: "净 额", ...typed });
    assert.ok(named.ok, named.error);
    assert.ok(named.objects.some(x => x.name === "净 额" && x.table));
    assert.deepEqual(named.consoleIndex.members.find(x => x.name === "净 额").fields, ["id", "净 额", "n"]);
    assert.match(named.importPreview.code, /^base::assign\("净 额", utils::read\.table\(/);
    const removed = await send(execute('rm(list = "净 额", envir = .GlobalEnv)'));
    assert.ok(removed.ok, removed.error);
    const renamed = await send(execute(named.importPreview.code));
    assert.ok(renamed.ok, renamed.error);
    const renamedPage = await send({ op: "table", name: "净 额", limit: 1 });
    assert.equal(renamedPage.table.rows[0][0], "#keep");

    const clash = await send({ op: "importData", name: "scores", ...typed });
    assert.equal(clash.ok, false);
    assert.match(clash.error, /Object already exists/);
    assert.equal(clash.errorCode, "importObjectExists");
    assert.equal(clash.objects, undefined);
    const still = await send({ op: "table", name: "scores", limit: 1 });
    assert.equal(still.table.rows[0][0], "#keep");
    const broken = await send({ op: "importData", name: "scores", path: "bad.csv", replace: true, colClasses: typed.colClasses, naStrings: typed.naStrings });
    assert.equal(broken.ok, false);
    assert.match(broken.error, /Cannot read the import file/);
    const kept = await send({ op: "table", name: "scores", limit: 1 });
    assert.equal(kept.table.rows[0][0], "#keep");
    const replaced = await send({ op: "importData", name: "scores", path: "other.csv", replace: true, colClasses: typed.colClasses, naStrings: typed.naStrings });
    assert.ok(replaced.ok, replaced.error);
    assert.equal(replaced.imported, "scores");
    assert.equal(replaced.importPreview.rowCount, 1);
    assert.equal(replaced.importPreview.rows, undefined);
    assert.doesNotMatch(replaced.importPreview.code, /nrows/);
    const other = await send({ op: "table", name: "scores", limit: 5 });
    assert.equal(other.table.total, 1);
    assert.equal(other.table.rows[0][0], "z");

    const moved = await send(execute('setwd(tempdir()); writeLines("id,净 额,n\\ndecoy,1,1", "scores.csv")'));
    assert.ok(moved.ok, moved.error);
    const fromProject = await send({ op: "importData", name: "fromProject", ...typed });
    assert.ok(fromProject.ok, fromProject.error);
    assert.match(fromProject.importPreview.code, /"scores\.csv"/);
    assert.doesNotMatch(fromProject.importPreview.code, /decoy|tempdir|openide-r-/);
    const projectRows = await send({ op: "table", name: "fromProject", limit: 1 });
    assert.equal(projectRows.table.rows[0][0], "#keep");
    assert.equal(projectRows.table.total, 4);

    const bindings = await send(execute([
      "hits <- 0L",
      'delayedAssign("later", {hits <<- hits + 1L; 1})',
      'makeActiveBinding("live", function() {hits <<- hits + 1L; 1}, .GlobalEnv)',
      "sealed <- 1",
      'lockBinding("sealed", .GlobalEnv)',
      "keep <- 7",
    ].join("\n")));
    assert.ok(bindings.ok, bindings.error);
    const blocked = [
      [{ op: "importData", name: "later", ...typed }, /Object already exists/],
      [{ op: "importData", name: "live", replace: true, ...typed }, /Cannot replace this binding/],
      [{ op: "importData", name: "sealed", replace: true, ...typed }, /Cannot replace this binding/],
      [{ op: "importData", name: "keep", path: "missing.csv" }, /regular file inside the project/],
    ];
    for (const [request, pattern] of blocked) {
      const reply = await send(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
    }
    const forced = await send(execute('cat(c(hits, sealed, keep), sep="|")'));
    assert.equal(forced.output, "0|1|7");
    const promised = await send({ op: "importData", name: "later", replace: true, ...typed });
    assert.ok(promised.ok, promised.error);
    const promiseHits = await send(execute("cat(hits)"));
    assert.equal(promiseHits.output, "0");
    const later = await send({ op: "table", name: "later", limit: 1 });
    assert.equal(later.table.rows[0][0], "#keep");

    const semi = await send({ op: "importPreview", name: "notes", path: "notes.csv", delimiter: ";", colClasses: ["character", "character"] });
    assert.ok(semi.ok, semi.error);
    assert.deepEqual(semi.importPreview.rows, [["O'Brien", "上海"]]);
    assert.match(semi.importPreview.code, /sep = ";"/);
    const tabbed = await send({ op: "importPreview", name: "tabs", path: "tabs.csv", delimiter: "\t" });
    assert.ok(tabbed.ok, tabbed.error);
    assert.match(tabbed.importPreview.code, /sep = "\\t"/);
    assert.deepEqual(tabbed.importPreview.rows, [["A", "B"]]);
    const headless = await send({
      op: "importPreview", name: "plain", path: "plain.csv", header: false,
      colClasses: ["character", "character"],
    });
    assert.ok(headless.ok, headless.error);
    assert.deepEqual(headless.importPreview.columns.map(column => column.name), ["V1", "V2"]);
    assert.equal(headless.importPreview.rows[0][0], "#keep");
    assert.match(headless.importPreview.code, /header = FALSE/);
    const latin = await send({ op: "importPreview", name: "latin", path: "latin.csv", encoding: "latin1" });
    assert.ok(latin.ok, latin.error);
    assert.equal(latin.importPreview.rows[0][0], "café");
    assert.match(latin.importPreview.code, /fileEncoding = "latin1"/);
    assert.equal(latin.imported, undefined);
    const utf8 = await send({ op: "importPreview", name: "latin", path: "latin.csv", encoding: "UTF-8" });
    assert.equal(utf8.ok, false);
    assert.match(utf8.error, /not valid UTF-8/);
    const inner = await send({ op: "importPreview", name: "inner", path: "nested/inner.csv" });
    assert.ok(inner.ok, inner.error);
    assert.match(inner.importPreview.code, /"nested\/inner\.csv"/);
    assert.deepEqual(inner.importPreview.rows, [["1"]]);
    const headerOnly = await send({ op: "importPreview", name: "empty_frame", path: "empty.csv", ...{ colClasses: typed.colClasses, naStrings: ["NA"] } });
    assert.ok(headerOnly.ok, headerOnly.error);
    assert.equal(headerOnly.importPreview.sampled, 0);
    assert.equal(headerOnly.importPreview.truncated, false);
    assert.deepEqual(headerOnly.importPreview.rows, []);
    assert.equal(headerOnly.importPreview.columns[1].name, "净 额");
    const emptyAssigned = await send({ op: "importData", name: "empty_frame", path: "empty.csv", colClasses: typed.colClasses, naStrings: ["NA"] });
    assert.ok(emptyAssigned.ok, emptyAssigned.error);
    assert.equal(emptyAssigned.importPreview.rowCount, 0);
    const emptyPage = await send({ op: "table", name: "empty_frame", limit: 5 });
    assert.equal(emptyPage.table.total, 0);

    const rejected = [
      [{ op: "importPreview", name: "nope", path: "../secret.csv" }, /regular file inside the project/],
      [{ op: "importPreview", name: "nope", path: "link.csv" }, /regular file inside the project/],
      [{ op: "importPreview", name: "nope", path: "alias.csv" }, /regular file inside the project/],
      [{ op: "importPreview", name: "nope", path: "sheet.xlsx" }, /Cannot read the Excel workbook|Install the readxl package/],
      [{ op: "importPreview", name: "nope", path: "huge.csv" }, /exceeds 8 MiB/],
      [{ op: "importPreview", name: "nope", path: "wide.csv" }, /exceeds 256 columns/],
      [{ op: "importPreview", name: "nope", path: "nul.csv" }, /not text/],
      [{ op: "importPreview", name: "nope", path: "bad.csv", colClasses: typed.colClasses }, /Cannot read the import file/],
      [{ op: "importPreview", name: "nope", path: "scores.csv", colClasses: ["character", "numeric"] }, /do not match the file/],
      [{ op: "importPreview", name: "nope", path: "scores.csv", colClasses: ["Date"] }, /Unsupported import column type/],
      [{ op: "importPreview", name: "nope", path: "scores.csv", sampleRows: 0 }, /Invalid import sample size/],
      [{ op: "importPreview", name: "nope", path: "scores.csv", delimiter: ":" }, /Unsupported import delimiter/],
      [{ op: "importPreview", name: "nope", path: "scores.csv", encoding: "no-such" }, /Unknown import encoding/],
      [{ op: "importData", path: "scores.csv" }, /Expected an object name/],
      [{ op: "importPreview", name: "scores", path: "scores.csv", code: "injected <- TRUE" }, null],
      [{ op: "importPreview", name: "scores", path: "scores.csv", environment: "package:base" }, /does not accept a package environment/],
      [{ op: "importPreview", name: "scores", path: "scores.csv", objectPath: [1] }, /does not accept an object path/],
    ];
    for (const [request, pattern] of rejected) {
      const reply = await send(request);
      if (pattern) {
        assert.equal(reply.ok, false, reply.error);
        assert.match(reply.error, pattern);
      } else {
        assert.ok(reply.ok, reply.error);
      }
    }
    const untouched = await send(execute('cat(c(exists("injected", inherits=FALSE), exists("nope", inherits=FALSE), exists("latin", inherits=FALSE)), sep="|")'));
    assert.equal(untouched.output, "FALSE|FALSE|FALSE");
    assert.doesNotMatch(JSON.stringify(replies), new RegExp(secret));
  } finally {
    await session.stop();
  }
});

function columnName(index) {
  let name = "";
  let n = index;
  while (n > 0) {
    const rem = (n - 1) % 26;
    name = String.fromCharCode(65 + rem) + name;
    n = Math.floor((n - 1) / 26);
  }
  return name;
}

function xmlText(value) {
  return String(value).replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
}

function zipFiles(entries) {
  const locals = [];
  const centrals = [];
  let offset = 0;
  for (const entry of entries) {
    const name = Buffer.from(entry.name);
    const raw = Buffer.from(entry.data);
    const data = deflateRawSync(raw);
    const crc = crc32(raw) >>> 0;
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4);
    local.writeUInt16LE(8, 8);
    // 1980-01-01 is the earliest DOS date. A zero date is not a valid workbook.
    local.writeUInt16LE(0x21, 12);
    local.writeUInt32LE(crc, 14);
    local.writeUInt32LE(data.length, 18);
    local.writeUInt32LE(raw.length, 22);
    local.writeUInt16LE(name.length, 26);
    const localEntry = Buffer.concat([local, name, data]);
    const central = Buffer.alloc(46);
    central.writeUInt32LE(0x02014b50, 0);
    central.writeUInt16LE(20, 4);
    central.writeUInt16LE(20, 6);
    central.writeUInt16LE(8, 10);
    central.writeUInt16LE(0x21, 14);
    central.writeUInt32LE(crc, 16);
    central.writeUInt32LE(data.length, 20);
    central.writeUInt32LE(raw.length, 24);
    central.writeUInt16LE(name.length, 28);
    central.writeUInt32LE(offset, 42);
    locals.push(localEntry);
    centrals.push(Buffer.concat([central, name]));
    offset += localEntry.length;
  }
  const centralDir = Buffer.concat(centrals);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(entries.length, 8);
  end.writeUInt16LE(entries.length, 10);
  end.writeUInt32LE(centralDir.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, centralDir, end]);
}

function worksheetXml(rows, merge) {
  const body = rows.map((row, r) => {
    const cells = row.map((cell, c) => {
      if (cell == null) return "";
      const ref = `${columnName(c + 1)}${r + 1}`;
      if (typeof cell === "number") return `<c r="${ref}"><v>${cell}</v></c>`;
      if (typeof cell === "object") {
        if ("date" in cell) return `<c r="${ref}" s="1"><v>${cell.date}</v></c>`;
        if ("logical" in cell) return `<c r="${ref}" t="b"><v>${cell.logical ? 1 : 0}</v></c>`;
      }
      return `<c r="${ref}" t="inlineStr"><is><t xml:space="preserve">${xmlText(cell)}</t></is></c>`;
    }).join("");
    return `<row r="${r + 1}">${cells}</row>`;
  }).join("");
  const merged = merge ? `<mergeCells count="1"><mergeCell ref="${merge}"/></mergeCells>` : "";
  return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>${body}</sheetData>${merged}</worksheet>`;
}

const excelStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<numFmts count="1"><numFmt numFmtId="164" formatCode="yyyy-mm-dd hh:mm:ss"/></numFmts>
<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>
<fills count="1"><fill><patternFill patternType="none"/></fill></fills>
<borders count="1"><border/></borders>
<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
<cellXfs count="2">
<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>
</cellXfs>
</styleSheet>`;

function writeWorkbook(file, sheets, merged = {}) {
  const names = Object.keys(sheets);
  const overrides = [
    ["/xl/workbook.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"],
    ["/xl/styles.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"],
    ...names.map((_, i) => [`/xl/worksheets/sheet${i + 1}.xml`, "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"]),
  ];
  const contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
${overrides.map(([part, type]) => `<Override PartName="${part}" ContentType="${type}"/>`).join("\n")}
</Types>`;
  const entries = [
    { name: "[Content_Types].xml", data: contentTypes },
    {
      name: "_rels/.rels",
      data: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
    },
    {
      name: "xl/_rels/workbook.xml.rels",
      data: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
${names.map((_, i) => `<Relationship Id="rId${i + 1}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet${i + 1}.xml"/>`).join("\n")}
<Relationship Id="rId${names.length + 1}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
    },
    {
      name: "xl/workbook.xml",
      data: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets>
${names.map((name, i) => `<sheet name="${xmlText(name).replaceAll('"', "&quot;")}" sheetId="${i + 1}" r:id="rId${i + 1}"/>`).join("\n")}
</sheets>
</workbook>`,
    },
    { name: "xl/styles.xml", data: excelStyles },
    ...names.map((name, i) => ({ name: `xl/worksheets/sheet${i + 1}.xml`, data: worksheetXml(sheets[name], merged[name]) })),
  ];
  writeFileSync(file, zipFiles(entries));
}

test("CSV and Excel projections keep original positions, duplicate names, types and copied code", async t => {
  const { project, open } = fixture(t);
  const labels = ["编号", "drop", "重复", "重复", "", "x);stop(1)"];
  const rows = [["001", "hidden", 1, 4, "A", 9], ["002", "unselected", 2, 5, "B", 7]];
  writeFileSync(join(project, "fields.csv"), [labels, ...rows].map(r => r.join(",")).join("\n"));
  writeWorkbook(join(project, "fields.xlsx"), { Data: [labels, ...rows] });
  const { send, stop } = open();
  try {
    for (const [path, text] of [["fields.csv", "character"], ["fields.xlsx", "text"]]) {
      const fields = labels.map((name, i) => ({ name, keep: i !== 1 }));
      const base = { path, name: "selected", fields, colClasses: [text, "numeric", "auto", "auto", "auto", "auto"] };
      const preview = await send({ ...base, op: "importPreview", sampleRows: 1 });
      assert.ok(preview.ok, path + " " + preview.error);
      const sample = preview.importPreview;
      assert.deepEqual(sample.sourceColumns.map(c => c.name), labels);
      assert.deepEqual(sample.columns.map(c => c.name), ["编号", "重复", "重复", "", "x);stop(1)"]);
      assert.deepEqual(sample.rows, [["001", "1", "4", "A", "9"]]);
      assert.equal(sample.truncated, true);
      assert.equal(sample.code.includes("hidden"), false);
      assert.equal(sample.code.includes("unselected"), false);
      const imported = await send({ ...base, op: "importData", replace: true });
      assert.ok(imported.ok, imported.error);
      assert.equal(imported.importPreview.columnCount, 5);
      assert.equal(imported.importPreview.code, sample.code);
      const check = await send(execute("expected <- selected; rm(selected)\n" + sample.code +
        '\nstopifnot(identical(selected, expected), identical(names(selected), c("编号","重复","重复","","x);stop(1)")),' +
        'identical(selected[[1]], c("001","002")), selected[[3]][[1]] == 4)'));
      assert.ok(check.ok, check.error);
      const one = await send({ op: "importPreview", path, fields: labels.map((name, i) => ({ name, keep: i === 3 })) });
      assert.ok(one.ok, one.error);
      assert.deepEqual(one.importPreview.rows, [["4"], ["5"]]);
      assert.deepEqual(one.importPreview.columns.map(c => c.name), ["重复"]);
      const single = await send(execute(one.importPreview.code + "\nstopifnot(is.data.frame(imported), ncol(imported)==1L, imported[[1]][[2]]==5)"));
      assert.ok(single.ok, single.error);
      const headless = await send({ op: "importPreview", path, header: false, colClasses: labels.map(() => text),
        fields: labels.map((_, i) => ({ name: "V"+(i+1), keep: i === 1 || i === 3 })) });
      assert.ok(headless.ok, headless.error);
      assert.deepEqual(headless.importPreview.columns.map(c => c.name), ["V2", "V4"]);
      assert.deepEqual(headless.importPreview.rows[0], ["drop", "重复"]);
    }
  } finally { await stop(); }
});

test("CSV projections can omit a long label and enforce the same total size limit as preview", async t => {
  const { project, open } = fixture(t);
  const path = "long-header.csv";
  const label = "测".repeat(1400);
  const fields = [{ name: "ok", keep: true }, { name: label, keep: false }];
  writeFileSync(join(project, path), "ok," + label + "\n1,2\n");
  const { send, stop } = open();
  try {
    const first = await send({ op: "importPreview", path });
    assert.ok(first.ok, first.error);
    assert.equal(first.importPreview.columns[1].name, label);
    const selected = await send({ op: "importData", path, fields, name: "selected" });
    assert.ok(selected.ok, selected.error);
    assert.equal(selected.importPreview.columnCount, 1);
    const copied = await send(execute("saved <- selected; rm(selected)\n" + selected.importPreview.code +
      '\nstopifnot(identical(selected, saved), identical(names(selected), "ok"))'));
    assert.ok(copied.ok, copied.error);
    const wide = Array.from({ length: 128 }, (_, i) => i + "x".repeat(8192));
    // A leading blank line is not the first complete record.
    writeFileSync(join(project, path), "\n" + wide.join(",") + "\n" + wide.map(() => 2).join(",") + "\n");
    const failed = await send({ op: "importPreview", path });
    assert.equal(failed.errorCode, "importHeaderLimit", failed.error);
    const filtered = await send({ op: "importData", path, name: "selected", replace: true,
      fields: wide.map((name, i) => ({ name, keep: i === 0 })) });
    assert.equal(filtered.errorCode, "importHeaderLimit", filtered.error);
    assert.ok((await send(execute("stopifnot(identical(selected, saved))"))).ok);
  } finally { await stop(); }
});

test("CSV and Excel projections reject empty, malformed and stale selections before assigning", async t => {
  const { project, open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute("original <- 17L"));
    assert.ok(setup.ok, setup.error);
    for (const path of ["values.csv", "values.xlsx"]) {
      const write = rows => path.endsWith(".csv")
        ? writeFileSync(join(project, path), rows.map(row => row.join(",")).join("\n"))
        : writeWorkbook(join(project, path), { Data: rows });
      write([["name", "value"], ["A", 2]]);
      const base = { path, name: "original", op: "importData", replace: true };
      const first = { name: "name", keep: false }, second = { name: "value", keep: true };
      for (const fields of [[], null, "x", [true, false], [first], [first, first],
        [first, { ...second, keep: 1 }], [first, { ...second, keep: null }],
        [first, { ...second, keep: false }], [first, { ...second, name: 1 }],
        [first, { ...second, extra: 1 }], Array(257).fill(second)]) {
        const failed = await send({ ...base, fields });
        assert.equal(failed.ok, false);
        assert.equal(failed.importPreview, undefined);
      }
      const fields = [first, second];
      const preview = await send({ ...base, op: "importPreview", fields });
      assert.ok(preview.ok, preview.error);
      write([["value", "name"], [8, "B"]]);
      const stale = await send({ ...base, fields });
      assert.equal(stale.ok, false);
      assert.equal(stale.errorCode, "importFieldsChanged");
      assert.equal(stale.imported, undefined);
      const copied = await send(execute(preview.importPreview.code));
      assert.equal(copied.ok, false);
      const typed = { ...base, fields, colClasses: ["auto", "numeric"] };
      const shifted = await send(typed);
      assert.equal(shifted.errorCode, "importFieldsChanged");
      write([["name", "value", "added"], ["A", 2, 3]]);
      const resized = await send(typed);
      assert.equal(resized.errorCode, "importFieldsChanged");
      const unchanged = await send(execute("stopifnot(identical(original,17L))"));
      assert.ok(unchanged.ok, unchanged.error);
    }
  } finally { await stop(); }
});

test("Delimited previews suggest stable separators and keep decimal commas in copied code", async t => {
  const { project, open } = fixture(t);
  const { send, stop } = open();
  try {
    for (const [path, separator, body] of [
      ["euro.csv", ";", '编号;值;备注\n9007199254740993;1,25;"a, b"\n2;2,5;"c,\nd"'],
      ["tabs.txt", "\t", '编号\t值\t备注\n9007199254740993\t1,25\t"a, b"\n2\t2,5\t"c,\nd"'],
      ["pipe.csv", "|", '编号|值|备注\n9007199254740993|1,25|"a, b"\n2|2,5|"c,\nd"'],
      ["quotes.csv", ",", '编号,值,备注\n9007199254740993,"1,25","a, b"\n2,"2,5","c,\nd"'],
    ]) {
      writeFileSync(join(project, path), 'Heading ; ; ; , , ,\n' + body);
      const req = { path, name: "numbers", skip: 1, delimiter: "auto", decimal: "," };
      const sample = await send({ ...req, op: "importPreview" });
      assert.equal(sample.ok, true, path + " " + sample.error);
      assert.equal(sample.importPreview.delimiter, separator);
      assert.deepEqual(sample.importPreview.columns.map(c => c.type), ["character", "numeric", "character"]);
      assert.deepEqual(sample.importPreview.rows, [["9007199254740993", "1.25", "a, b"], ["2", "2.5", "c,\nd"]]);
      assert.match(sample.importPreview.code, /dec = ","/);
      assert.equal(sample.importPreview.code.includes("auto"), false);
      const data = await send({ ...req, op: "importData", replace: true, delimiter: sample.importPreview.delimiter });
      assert.equal(data.ok, true, data.error);
      assert.equal(data.importPreview.code, sample.importPreview.code);
      const copied = await send(execute('expected <- numbers; rm(numbers)\n' + sample.importPreview.code +
        '\nstopifnot(identical(numbers,expected), identical(numbers[[2]], c(1.25,2.5)))'));
      assert.equal(copied.ok, true, copied.error);
      const forced = await send({ ...req, op: "importPreview", colClasses: ["character", "numeric", "auto"] });
      assert.equal(forced.ok, true, forced.error);
      assert.deepEqual(forced.importPreview.rows, sample.importPreview.rows);
      const manual = await send(execute(forced.importPreview.code + '\nstopifnot(identical(numbers,expected))'));
      assert.equal(manual.ok, true, manual.error);
    }
    writeFileSync(join(project, "wrong.csv"), "id;reading\n1;1,25\n2;invalid");
    const wrong = await send({ op: "importData", name: "numbers", replace: true, path: "wrong.csv",
      delimiter: ";", decimal: ",", colClasses: ["auto", "numeric"] });
    assert.equal(wrong.ok, false);
    assert.equal(wrong.importPreview, undefined);
    writeFileSync(join(project, "both.csv"), "x,y;z\n1,2;3\n4,5;6\n");
    const ambiguous = { path: "both.csv", name: "numbers", op: "importPreview", delimiter: "auto" };
    const rejected = await send(ambiguous);
    assert.equal(rejected.errorCode, "importAmbiguousDelimiter");
    assert.equal(rejected.importPreview, undefined);
    const manual = await send({ ...ambiguous, delimiter: ";" });
    assert.equal(manual.ok, true, manual.error);
    assert.deepEqual(manual.importPreview.rows, [["1,2", "3"], ["4,5", "6"]]);
    for (const decimal of [null, "x", "1,2", false, 0]) {
      const invalid = await send({ ...ambiguous, delimiter: ";", decimal, op: "importData", replace: true });
      assert.equal(invalid.ok, false);
    }
    const untouched = await send(execute("stopifnot(identical(numbers,expected))"));
    assert.equal(untouched.ok, true, untouched.error);
  } finally { await stop(); }
});

test("Excel preview on an empty cover sheet still lists the other sheets", t => {
  const { project, run } = fixture(t);
  const path = "reports.xlsx";
  writeWorkbook(join(project, path), { Cover: [], "真实 数据": [["测站", "读数"], ["北", 5]] });
  const req = { op: "importPreview", name: "reports", path };
  const [cover, typo, data, assignment, untouched] = run(
    req, { ...req, sheet: "missing" }, { ...req, sheet: "真实 数据" },
    { ...req, op: "importData" }, execute('stopifnot(!exists("reports", inherits=FALSE))'));
  for (const failed of [cover, typo]) {
    assert.equal(failed.ok, false);
    assert.equal(failed.importPreview, undefined);
    assert.deepEqual(failed.excelSheets, ["Cover", "真实 数据"]);
  }
  assert.equal(data.ok, true, data.error);
  assert.deepEqual(data.importPreview.rows, [["北", "5"]]);
  assert.equal(data.excelSheets, undefined);
  assert.equal(assignment.ok, false);
  assert.equal(assignment.excelSheets, undefined);
  assert.equal(untouched.ok, true, untouched.error);
});

test("Excel row skipping applies to dimensions, typed reads and copied code", async t => {
  const { project, open } = fixture(t);
  const path = "report.xlsx";
  writeWorkbook(join(project, path), {
    Report: [["标题", "过", "宽"], [], ["编号", "数值"], ["001", 4], ["002", 5]],
    Invalid: [["标题"], ["编号", "数值"], ["001", 4], ["002", "invalid"]],
  });
  const { send, stop } = open();
  try {
    const req = { name: "values", path, skip: 2, sampleRows: 1, colClasses: ["text", "numeric"] };
    const sample = await send({ ...req, op: "importPreview" });
    assert.equal(sample.ok, true, sample.error);
    assert.deepEqual(sample.importPreview.columns.map(c => c.name), ["编号", "数值"]);
    assert.deepEqual(sample.importPreview.rows, [["001", "4"]]);
    assert.equal(sample.importPreview.truncated, true);
    assert.match(sample.importPreview.code, /skip = 2/);
    const committed = await send({ ...req, op: "importData" });
    assert.equal(committed.ok, true, committed.error);
    assert.equal(committed.importPreview.rowCount, 2);
    assert.equal(committed.importPreview.code, sample.importPreview.code);
    const copied = await send(execute('expected <- values; rm(values)\n' + sample.importPreview.code +
      '\nstopifnot(identical(values, expected), identical(values[[1]], c("001","002")), identical(values[[2]], c(4,5)))'));
    assert.equal(copied.ok, true, copied.error);
    for (const extra of [{ range: "A3:B5" }, { sheet: "Invalid", skip: 1 }, { skip: 5 }]) {
      const failed = await send({ ...req, op: "importData", replace: true, ...extra });
      assert.equal(failed.ok, false);
      assert.equal(failed.importPreview, undefined);
    }
    const unchanged = await send(execute("stopifnot(identical(values,expected))"));
    assert.equal(unchanged.ok, true, unchanged.error);
  } finally { await stop(); }
});

test("Delimited row skipping ignores quotes in the preamble and preserves actual records", async t => {
  const { project, open } = fixture(t);
  const { send, stop } = open();
  try {
    for (const [path, body, expected, count, preamble = 'Preamble "mismatched,fields,extra\r\n\r\n'] of [
      ["mac.csv", '"编号",值\r1,2\r3,4\r', [["1", "2"], ["3", "4"]], 2, "Title\rNotes\r"],
      ["mac-single.csv", '""\r甲\r\r""\r乙\r', [["甲"], [""], ["乙"]], 3, "Title\rNotes\r"],
      ["readings.csv", '测站,记录\r\n北,"4,\r\n5"\r\n南,6', [["北", "4,\n5"], ["南", "6"]], 2],
      ["single.csv", '测站\n北\n\n""\n南\n', [["北"], [""], ["南"]], 3],
    ]) {
      writeFileSync(join(project, path), preamble + body);
      const req = { path, name: "records", skip: 2 };
      const sample = await send({ ...req, op: "importPreview" });
      assert.equal(sample.ok, true, sample.error);
      assert.deepEqual(sample.importPreview.rows, expected);
      const data = await send({ ...req, op: "importData", replace: true });
      assert.equal(data.ok, true, data.error);
      assert.equal(data.importPreview.rowCount, count);
      assert.equal(data.importPreview.code, sample.importPreview.code);
      const copied = await send(execute('expected <- records; rm(records)\n' + sample.importPreview.code +
        '\nstopifnot(identical(records, expected))'));
      assert.equal(copied.ok, true, copied.error);
    }
    for (const skip of [-1, 1.5, 1048576, "2", true, null, 100]) {
      const failed = await send({ op: "importData", path: "single.csv", replace: true, name: "records", skip });
      assert.equal(failed.ok, false);
      assert.equal(failed.importPreview, undefined);
    }
    const untouched = await send(execute("stopifnot(identical(records, expected))"));
    assert.equal(untouched.ok, true, untouched.error);
  } finally { await stop(); }
});

test("Excel preview and import keep columns after blank rows and a merged heading", async t => {
  const { project, open } = fixture(t);
  writeWorkbook(join(project, "heading.xlsx"), {
    Sheet: [[], ["标题"], ["001"], ["002", 5]],
  }, { Sheet: "A2:B2" });
  const { send, stop } = open();
  try {
    const request = { path: "heading.xlsx", name: "records", sampleRows: 1, colClasses: ["text", "auto"] };
    for (const [options, rows, first] of [
      [{}, 2, ["001", null]],
      [{ header: false }, 3, ["标题", null]],
      [{ range: "A2:B4" }, 2, ["001", null]],
      [{ range: "A1:B4", header: false }, 4, [null, null]],
    ]) {
      const preview = await send({ ...request, ...options, op: "importPreview" });
      if (!preview.ok && /Install the readxl package/.test(preview.error || "")) {
        return t.skip("optional readxl package unavailable");
      }
      assert.ok(preview.ok, JSON.stringify(options) + " " + preview.error);
      assert.equal(preview.importPreview.columns.length, 2);
      assert.deepEqual(preview.importPreview.rows, [first]);
      const saved = await send(execute(preview.importPreview.code + "; expected <- records; rm(records)"));
      assert.ok(saved.ok, saved.error);
      const commit = await send({ ...request, ...options, op: "importData" });
      assert.ok(commit.ok, commit.error);
      assert.equal(commit.importPreview.rowCount, rows);
      assert.equal(commit.importPreview.columnCount, 2);
      const last = await send({ op: "table", name: "records", offset: rows - 1 });
      assert.deepEqual(last.table.rows, [["002", "5"]]);
      assert.ok((await send(execute("stopifnot(identical(records, expected))"))).ok);
    }
  } finally {
    await stop();
  }
});

test("Excel checks decompressed workbook size before opening even a small range", async t => {
  const { project, open } = fixture(t);
  const file = join(project, "large.xlsx");
  writeWorkbook(file, { Sheet: [["tiny"], [1]] });
  // Advertise a large sheet in the ZIP directory without creating one.
  const bytes = readFileSync(file);
  const entry = bytes.lastIndexOf("xl/worksheets/sheet1.xml") - 46;
  assert.equal(bytes.readUInt32LE(entry), 0x02014b50);
  bytes.writeUInt32LE(129 * 1024 * 1024, entry + 24);
  writeFileSync(file, bytes);
  const { send, stop } = open();
  try {
    for (const op of ["importPreview", "importData"]) {
      const refused = await send({ op, path: "large.xlsx", name: "large", range: "A1:A2" });
      if (!refused.ok && /Install the readxl package/.test(refused.error || "")) {
        return t.skip("optional readxl package unavailable");
      }
      assert.equal(refused.ok, false);
      assert.match(refused.error, /128 MiB after decompression/);
      assert.equal(refused.importPreview, undefined);
      assert.equal(refused.imported, undefined);
    }
  } finally {
    await stop();
  }
});

test("Excel import overrides one column and preserves later text in automatic columns", async t => {
  const { project, open } = fixture(t);
  writeWorkbook(join(project, "mixed.xlsx"), {
    Sheet: [["sku", "score"], ...Array.from({ length: 1000 }, (_, i) => [String(i + 1), i + 1]), ["001", "late"]],
  });
  const { send, stop } = open();
  try {
    const request = { path: "mixed.xlsx", name: "mixed", sampleRows: 1, colClasses: ["text", "auto"] };
    const preview = await send({ ...request, op: "importPreview" });
    if (!preview.ok && /Install the readxl package/.test(preview.error || "")) {
      return t.skip("optional readxl package unavailable");
    }
    assert.ok(preview.ok, preview.error);
    const sample = preview.importPreview;
    assert.deepEqual(sample.columns.map(c => c.type), ["character", "numeric"]);
    assert.match(sample.code, /guess_max = 1048576, col_types = c\("text", "guess"\)/);
    const copied = await send(execute(sample.code + "; expected <- mixed; rm(mixed)"));
    assert.ok(copied.ok, copied.error);
    const read = await send({ ...request, op: "importData" });
    assert.ok(read.ok, read.error);
    assert.equal(read.importPreview.code, sample.code);
    assert.deepEqual(read.importPreview.columns.map(c => c.type), ["character", "character"]);
    assert.deepEqual((await send({ op: "table", name: "mixed", offset: 1000 })).table.rows, [["001", "late"]]);
    assert.ok((await send(execute("stopifnot(identical(mixed, expected))"))).ok);
    const wrong = await send({ ...request, op: "importData", replace: true, colClasses: ["auto", "numeric"] });
    assert.equal(wrong.ok, false);
    assert.ok((await send(execute("stopifnot(identical(mixed, expected))"))).ok);
  } finally {
    await stop();
  }
});

test("Excel whole-sheet imports check the full rectangle before allocating sparse columns", async t => {
  const { project, open } = fixture(t);
  const rows = [["a", "b", "c", "d", "e"], [1, 2, 3, 4, 5]];
  const narrow = [["a"], [1]];
  rows[200001] = narrow[200001] = [null, null, null, null, 15];
  const wider = Array.from({ length: 32 }, () => [1]);
  wider.push([2, "keep"]);
  writeWorkbook(join(project, "sparse.xlsx"), { Wide: rows, Late: narrow, Wider: wider });
  const { send, stop } = open();
  try {
    const request = { name: "sparse", path: "sparse.xlsx", sampleRows: 1 };
    const preview = await send({ ...request, op: "importPreview" });
    if (!preview.ok && /Install the readxl package/.test(preview.error || "")) {
      return t.skip("optional readxl package unavailable");
    }
    assert.ok(preview.ok, preview.error);
    assert.equal(preview.importPreview.sampled, 1);
    for (const options of [{}, { header: false }, { colClasses: Array(5).fill("numeric") }, { sheet: "Late" }]) {
      const refused = await send({ ...request, op: "importData", ...options });
      assert.equal(refused.ok, false);
      assert.match(refused.error, /1000000 cells/);
      assert.equal(refused.imported, undefined);
    }
    const changedWidth = await send({ ...request, op: "importData", sheet: "Wider", header: false });
    assert.equal(changedWidth.ok, false);
    assert.match(changedWidth.error, /Select a range/);
    const kept = await send({ op: "importData", name: "wider", path: request.path, sheet: "Wider",
      header: false, range: "A1:B33" });
    assert.ok(kept.ok, kept.error);
    assert.deepEqual((await send({ op: "table", name: "wider", offset: 32 })).table.rows, [["2", "keep"]]);
    const selected = await send({ ...request, op: "importData", range: "A1:E2" });
    assert.ok(selected.ok, selected.error);
    assert.equal(selected.importPreview.rowCount, 1);
    assert.equal(selected.importPreview.columnCount, 5);
  } finally {
    await stop();
  }
});

test("Excel import infers types beyond the first thousand rows without dropping text", async t => {
  const { project, open } = fixture(t);
  writeWorkbook(join(project, "labels.xlsx"), {
    IDs: [["id"], ...Array.from({ length: 1000 }, (_, i) => [i + 1]), ["MISSING_TOKEN"]],
  });
  const { send, stop } = open();
  try {
    const request = { name: "labels", path: "labels.xlsx", sampleRows: 3 };
    const preview = await send({ ...request, op: "importPreview" });
    if (!preview.ok && /Install the readxl package/.test(preview.error || "")) {
      return t.skip("optional readxl package unavailable");
    }
    assert.ok(preview.ok, preview.error);
    assert.equal(preview.importPreview.sampled, 3);
    const imported = await send({ ...request, op: "importData" });
    assert.ok(imported.ok, imported.error);
    const last = await send({ op: "table", name: "labels", offset: 1000 });
    assert.deepEqual(last.table.rows, [["MISSING_TOKEN"]]);
    assert.equal(imported.importPreview.code, preview.importPreview.code);
    assert.match(preview.importPreview.code, /guess_max = 1048576/);
    const copied = await send(execute("saved <- labels; " + preview.importPreview.code + "; stopifnot(identical(labels, saved))"));
    assert.ok(copied.ok, copied.error);
  } finally {
    await stop();
  }
});

test("Excel import reads the chosen sheet and range without assigning the preview", { timeout: 40000 }, async t => {
  const { project, open } = fixture(t);
  const secret = "秘密不会进预览";
  const typed = { colClasses: ["text", "numeric", "text"] };
  writeWorkbook(join(project, "scores.xlsx"), {
    Decoy: [["id", "净 额"], ["decoy", 1]],
    "净 额": [
      ["id", "净 额", "note"],
      ["#keep", 10, " O'Brien"],
      ["b", null, "NA"],
      ["c", 20, ""],
      ["d", 30, "keep"],
    ],
    Dates: [["when", "ok"], [{ date: 44927 }, { logical: true }], [{ date: 44928.5 }, { logical: false }]],
    'stop("oops")': [["id"], ["safe"]],
  });
  const wide = Array.from({ length: 257 }, (_, i) => "c" + i);
  writeWorkbook(join(project, "wide.xlsx"), { Wide: [wide, wide.map(() => 1)] });
  writeWorkbook(join(project, "late.xlsx"), { Late: [["score"], [1], [2], [secret]] });
  writeFileSync(join(project, "fake.xlsx"), secret);
  writeFileSync(join(project, "fake.xls"), secret);
  writeFileSync(join(project, "macro.xlsm"), secret);
  writeFileSync(join(project, "huge.xlsx"), Buffer.alloc(8 * 1024 * 1024 + 1, 0x61));
  writeFileSync(join(dirname(project), "secret.xlsx"), secret + "\n");
  symlinkSync(join(dirname(project), "secret.xlsx"), join(project, "link.xlsx"));
  symlinkSync(join(project, "scores.xlsx"), join(project, "alias.xlsx"));

  const session = open();
  const replies = [];
  const send = async request => {
    const reply = await session.send(request);
    replies.push(reply);
    return reply;
  };
  try {
    const hidden = await send(execute(
      'saved_libs <- .libPaths(); .libPaths(.Library, include.site=FALSE); cat(requireNamespace("readxl", quietly=TRUE))',
    ));
    assert.equal(hidden.ok, true, hidden.error);
    assert.equal(hidden.output.replaceAll("\r\n", "\n").trim(), "FALSE");
    // Even with readxl hidden, oversized rectangles must fail before a
    // workbook reader can allocate the requested cells.
    for (const [range, reason] of [["A1:IW2", /exceeds 256 columns/],
      ["A1:B500001", /exceeds 1000000 cells/], ["A1:", /Invalid Excel range/]]) {
      const refused = await send({ op: "importPreview", path: "scores.xlsx", range, sampleRows: 1 });
      assert.equal(refused.ok, false, range);
      assert.match(refused.error, reason);
      assert.equal(refused.importPreview, undefined);
    }
    const missing = await send({ op: "importPreview", name: "scores", path: "fake.xlsx" });
    assert.equal(missing.ok, false);
    assert.match(missing.error, /Install the readxl package and restart R/);
    assert.equal(missing.imported, undefined);
    const huge = await send({ op: "importPreview", name: "scores", path: "huge.xlsx" });
    assert.equal(huge.ok, false);
    assert.match(huge.error, /exceeds 8 MiB/);
    const outside = await send({ op: "importPreview", name: "scores", path: "../secret.xlsx" });
    assert.equal(outside.ok, false);
    assert.match(outside.error, /regular file inside the project/);
    const restored = await send(execute('.libPaths(saved_libs); cat(requireNamespace("readxl", quietly=TRUE))'));
    assert.equal(restored.ok, true, restored.error);
    if (restored.output.replaceAll("\r\n", "\n").trim() !== "TRUE") {
      const absent = await send(execute('cat(exists("scores", inherits=FALSE))'));
      assert.equal(absent.output.replaceAll("\r\n", "\n").trim(), "FALSE");
      assert.doesNotMatch(JSON.stringify(replies), new RegExp(secret));
      return t.skip("optional readxl package unavailable");
    }

    const first = await send({ op: "importPreview", name: "scores", path: "scores.xlsx", sampleRows: 5 });
    assert.ok(first.ok, first.error);
    assert.equal(first.imported, undefined);
    assert.equal(first.importPreview.sheet, "Decoy");
    assert.equal(first.importPreview.sheetIndex, 1);
    assert.deepEqual(first.importPreview.sheets, ["Decoy", "净 额", "Dates", 'stop("oops")']);
    assert.deepEqual(first.importPreview.rows, [["decoy", "1"]]);
    assert.equal(first.importPreview.sampled, 1);
    assert.equal(first.importPreview.truncated, false);
    assert.equal(first.importPreview.code,
      'scores <- base::as.data.frame(readxl::read_excel("scores.xlsx", col_names = TRUE, guess_max = 1048576, na = c("NA"), trim_ws = FALSE, progress = FALSE, .name_repair = "minimal"), optional = TRUE, stringsAsFactors = FALSE)');

    const named = await send({
      op: "importPreview", name: "scores", path: "scores.xlsx", sheet: "净 额", sampleRows: 2, ...typed,
    });
    assert.ok(named.ok, named.error);
    assert.equal(named.importPreview.sheet, "净 额");
    assert.equal(named.importPreview.sheetIndex, 2);
    assert.equal(named.importPreview.sampled, 2);
    assert.equal(named.importPreview.truncated, true);
    assert.deepEqual(named.importPreview.rows, [["#keep", "10", " O'Brien"], ["b", null, null]]);
    assert.deepEqual(named.importPreview.columns, [
      { name: "id", type: "character" },
      { name: "净 额", type: "numeric" },
      { name: "note", type: "character" },
    ]);
    assert.equal(named.importPreview.code,
      'scores <- base::as.data.frame(readxl::read_excel("scores.xlsx", sheet = "净 额", col_names = TRUE, col_types = c("text", "numeric", "text"), na = c("NA"), trim_ws = FALSE, progress = FALSE, .name_repair = "minimal"), optional = TRUE, stringsAsFactors = FALSE)');

    const indexed = await send({
      op: "importPreview", name: "scores", path: "scores.xlsx", sheet: 2, sampleRows: 20, ...typed,
    });
    assert.ok(indexed.ok, indexed.error);
    assert.equal(indexed.importPreview.sheet, "净 额");
    assert.equal(indexed.importPreview.sheetIndex, 2);
    assert.equal(indexed.importPreview.sampled, 4);
    assert.equal(indexed.importPreview.truncated, false);
    assert.match(indexed.importPreview.code, /sheet = 2,/);
    assert.doesNotMatch(indexed.importPreview.code, /n_max|nrows/);
    assert.equal(indexed.importPreview.rows[3][0], "d");

    const ranged = await send({
      op: "importPreview", name: "scores", path: "scores.xlsx", sheet: "净 额",
      range: "$A$1:$C$4", sampleRows: 1, ...typed,
    });
    assert.ok(ranged.ok, ranged.error);
    assert.equal(ranged.importPreview.sampled, 1);
    assert.equal(ranged.importPreview.truncated, true);
    assert.deepEqual(ranged.importPreview.rows, [["#keep", "10", " O'Brien"]]);
    assert.match(ranged.importPreview.code, /range = "A1:C4"/);
    assert.doesNotMatch(ranged.importPreview.code, /\$|n_max/);

    // readxl ignores n_max for an explicit range. Only the first data
    // row and the lookahead row are valid numbers here. Importing the
    // full rectangle must still reject the conversion in its final row.
    for (const [header, range] of [[true, "A1:A4"], [false, "A2:A4"]]) {
      const selection = { name: "late", path: "late.xlsx", range, header, sampleRows: 1, colClasses: ["numeric"] };
      const sampled = await send({ ...selection, op: "importPreview" });
      assert.ok(sampled.ok, sampled.error);
      assert.equal(sampled.importPreview.truncated, true);
      assert.deepEqual(sampled.importPreview.rows, [["1"]]);
      assert.ok(sampled.importPreview.code.includes('range = "' + range + '"'));
      const all = await send({ ...selection, op: "importData" });
      assert.equal(all.ok, false);
      assert.match(all.error, /Cannot read the import file/);
      assert.equal(all.imported, undefined);
    }

    const keptMarker = await send({
      op: "importPreview", name: "labels", path: "scores.xlsx", sheet: "净 额",
      ...typed, naStrings: [], sampleRows: 20,
    });
    assert.ok(keptMarker.ok, keptMarker.error);
    assert.equal(keptMarker.importPreview.rows[1][2], "NA");
    assert.equal(keptMarker.importPreview.rows[2][2], null);
    assert.match(keptMarker.importPreview.code, /na = character\(\)/);

    const headless = await send({
      op: "importPreview", name: "plain", path: "scores.xlsx", sheet: "Decoy", header: false,
      colClasses: ["text", "text"], sampleRows: 5,
    });
    assert.ok(headless.ok, headless.error);
    assert.deepEqual(headless.importPreview.columns.map(column => column.name), ["V1", "V2"]);
    assert.equal(headless.importPreview.rows[0][0], "id");
    assert.match(headless.importPreview.code, /col_names = FALSE/);
    assert.match(headless.importPreview.code, /names\(value\) <- paste0\("V", seq_len\(ncol\(value\)\)\)/);

    const dates = await send({
      op: "importPreview", name: "when", path: "scores.xlsx", sheet: "Dates",
      colClasses: ["date", "logical"], sampleRows: 5,
    });
    assert.ok(dates.ok, dates.error);
    assert.deepEqual(dates.importPreview.columns, [
      { name: "when", type: "date" },
      { name: "ok", type: "logical" },
    ]);
    assert.deepEqual(dates.importPreview.rows, [
      ["2023-01-01 00:00:00", "TRUE"],
      ["2023-01-02 12:00:00", "FALSE"],
    ]);
    assert.match(dates.importPreview.code, /col_types = c\("date", "logical"\)/);

    const hostile = await send({
      op: "importPreview", name: "trap", path: "scores.xlsx", sheet: 'stop("oops")',
      colClasses: ["text"],
    });
    assert.ok(hostile.ok, hostile.error);
    assert.deepEqual(hostile.importPreview.rows, [["safe"]]);
    assert.match(hostile.importPreview.code, /sheet = "stop\(\\"oops\\"\)"/);

    const absent = await send(execute('cat(c(exists("scores", inherits=FALSE), exists("labels", inherits=FALSE), exists("when", inherits=FALSE), exists("trap", inherits=FALSE), exists("plain", inherits=FALSE)), sep="|")'));
    assert.equal(absent.output, "FALSE|FALSE|FALSE|FALSE|FALSE");

    const ran = await send(execute(ranged.importPreview.code));
    assert.ok(ran.ok, ran.error);
    const rangedPage = await send({ op: "table", name: "scores", limit: 10 });
    assert.equal(rangedPage.table.total, 3);
    assert.deepEqual(rangedPage.table.rows.map(row => row[0]), ["#keep", "b", "c"]);

    const removed = await send(execute("rm(scores)"));
    assert.ok(removed.ok, removed.error);
    const stored = await send({
      op: "importData", name: "净 额", path: "scores.xlsx", sheet: "净 额", ...typed,
    });
    assert.ok(stored.ok, stored.error);
    assert.equal(stored.imported, "净 额");
    assert.equal(stored.importPreview.rowCount, 4);
    assert.equal(stored.importPreview.columnCount, 3);
    assert.equal(stored.importPreview.rows, undefined);
    assert.match(stored.importPreview.code, /^base::assign\("净 额", base::as\.data\.frame\(readxl::read_excel\(/);
    assert.doesNotMatch(stored.importPreview.code, /n_max/);
    const storedPage = await send({ op: "table", name: "净 额", limit: 10 });
    assert.equal(storedPage.table.total, 4);
    assert.equal(storedPage.table.rows[0][0], "#keep");
    assert.equal(storedPage.table.rows[3][0], "d");
    assert.equal(storedPage.table.columns[1].name, "净 额");

    const clash = await send({ op: "importData", name: "净 额", path: "scores.xlsx", sheet: "Decoy" });
    assert.equal(clash.ok, false);
    assert.match(clash.error, /Object already exists/);
    const still = await send({ op: "table", name: "净 额", limit: 1 });
    assert.equal(still.table.rows[0][0], "#keep");

    const broken = await send({
      op: "importData", name: "净 额", path: "scores.xlsx", sheet: "净 额", replace: true,
      colClasses: ["numeric", "numeric", "numeric"],
    });
    assert.equal(broken.ok, false);
    assert.match(broken.error, /Cannot read the import file/);
    assert.doesNotMatch(`${broken.error}\n${broken.log || ""}`, /O'Brien|Expecting numeric/);
    const kept = await send({ op: "table", name: "净 额", limit: 1 });
    assert.equal(kept.table.rows[0][0], "#keep");

    const moved = await send(execute('setwd(tempdir()); writeLines("not a workbook", "scores.xlsx")'));
    assert.ok(moved.ok, moved.error);
    const fromProject = await send({
      op: "importData", name: "fromProject", path: "scores.xlsx", sheet: "净 额", ...typed,
    });
    assert.ok(fromProject.ok, fromProject.error);
    assert.match(fromProject.importPreview.code, /"scores\.xlsx"/);
    assert.doesNotMatch(fromProject.importPreview.code, /tempdir|decoy/);
    const projectRows = await send({ op: "table", name: "fromProject", limit: 1 });
    assert.equal(projectRows.table.rows[0][0], "#keep");

    const bindings = await send(execute([
      "hits <- 0L",
      'delayedAssign("later", {hits <<- hits + 1L; 1})',
      'makeActiveBinding("live", function() {hits <<- hits + 1L; 1}, .GlobalEnv)',
      "sealed <- 1",
      'lockBinding("sealed", .GlobalEnv)',
    ].join("\n")));
    assert.ok(bindings.ok, bindings.error);
    const blocked = [
      [{ op: "importData", name: "later", path: "scores.xlsx", sheet: "净 额", ...typed }, /Object already exists/],
      [{ op: "importData", name: "live", path: "scores.xlsx", sheet: "净 额", replace: true, ...typed }, /Cannot replace this binding/],
      [{ op: "importData", name: "sealed", path: "scores.xlsx", sheet: "净 额", replace: true, ...typed }, /Cannot replace this binding/],
    ];
    for (const [request, pattern] of blocked) {
      const reply = await send(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
    }
    const forced = await send(execute("cat(hits)"));
    assert.equal(forced.output, "0");

    const rejected = [
      [{ op: "importPreview", name: "nope", path: "link.xlsx", sheet: "净 额" }, /regular file inside the project/],
      [{ op: "importPreview", name: "nope", path: "alias.xlsx", sheet: "净 额" }, /regular file inside the project/],
      [{ op: "importPreview", name: "nope", path: "fake.xlsx" }, /Cannot read the Excel workbook/],
      [{ op: "importPreview", name: "nope", path: "fake.xls" }, /Cannot read the Excel workbook/],
      [{ op: "importPreview", name: "nope", path: "macro.xlsm" }, /not supported/],
      [{ op: "importPreview", name: "nope", path: "wide.xlsx" }, /exceeds 256 columns/],
      [{ op: "importPreview", name: "nope", path: "scores.xlsx", sheet: "净 额", colClasses: ["text", "numeric"] }, /do not match the file/],
      [{ op: "importPreview", name: "nope", path: "scores.xlsx", sheet: "净 额", colClasses: ["integer"] }, /Unsupported import column type/],
      [{ op: "importPreview", name: "nope", path: "scores.xlsx", sheet: "missing" }, /Excel sheet was not found/],
      [{ op: "importPreview", name: "nope", path: "scores.xlsx", sheet: 0 }, /Invalid Excel sheet/],
      [{ op: "importPreview", name: "nope", path: "scores.xlsx", sheet: 9 }, /Excel sheet was not found/],
      [{ op: "importPreview", name: "nope", path: "scores.xlsx", sheet: "净 额", range: "B2:A3" }, /Invalid Excel range/],
      [{ op: "importPreview", name: "nope", path: "scores.xlsx", sheet: "净 额", range: "Sheet1!A1:B2" }, /Invalid Excel range/],
      [{ op: "importPreview", name: "scores", path: "scores.xlsx", code: "injected <- TRUE", sheet: "净 额" }, null],
      [{ op: "importPreview", name: "scores", path: "scores.xlsx", environment: "package:base" }, /does not accept a package environment/],
      [{ op: "importPreview", name: "scores", path: "scores.xlsx", objectPath: [1] }, /does not accept an object path/],
    ];
    for (const [request, pattern] of rejected) {
      const reply = await send(request);
      if (pattern) {
        assert.equal(reply.ok, false, reply.error);
        assert.match(reply.error, pattern);
      } else {
        assert.ok(reply.ok, reply.error);
      }
    }
    const clean = await send(execute('cat(exists("injected", inherits=FALSE), exists("nope", inherits=FALSE), sep="|")'));
    assert.equal(clean.output, "FALSE|FALSE");
    assert.equal(existsSync(join(dirname(project), "library", "readxl")), false);
    assert.doesNotMatch(JSON.stringify(replies), new RegExp(secret));
    assert.doesNotMatch(JSON.stringify(replies), /Expecting numeric/);
  } finally {
    await session.stop();
  }
});

// Linux keeps an exited child visible to kill(pid, 0) until its parent
// collects it. Require an exited state immediately, independent of when
// the parent runs waitpid. A stopped or sleeping worker still fails.
function exitedJobStat(stat) {
  const end = stat.lastIndexOf(")");
  return end >= 0 && /^ [ZXx] /.test(stat.slice(end + 1));
}

function assertJobExited(pid) {
  assert.ok(Number.isSafeInteger(pid) && pid > 0);
  if (process.platform !== "linux" || !existsSync("/proc/self/stat")) {
    assert.throws(() => process.kill(pid, 0), { code: "ESRCH" });
    return;
  }
  let stat;
  try {
    stat = readFileSync(`/proc/${pid}/stat`, "utf8");
  } catch (error) {
    if (error.code === "ENOENT" || error.code === "ESRCH") return;
    throw error;
  }
  assert.ok(exitedJobStat(stat), `job ${pid} is still running`);
}

test("job exit checks distinguish an unreaped worker from a live process", () => {
  for (const state of ["X", "x", "Z"]) {
    assert.equal(exitedJobStat(`42 (R ) worker\n) ${state} 1 2`), true);
  }
  for (const stat of ["", " Z 1 2", "42 (R) Z", "42 (name) Z ) R 1", "42 (R) S 1", "42 (R) T 1"]) {
    assert.equal(exitedJobStat(stat), false);
  }
  assert.throws(() => assertJobExited(process.pid), { code: "ERR_ASSERTION" });
});

function releaseJobPids(dir) {
  if (!existsSync(dir)) return;
  for (const name of readdirSync(dir)) {
    if (!/^job-\d+\.pid$/.test(name)) continue;
    const pid = Number(readFileSync(join(dir, name), "utf8"));
    if (!Number.isInteger(pid) || pid <= 0 || pid === process.pid) continue;
    try { process.kill(pid, "SIGKILL"); } catch { /* The job already exited. */ }
  }
}

test("background job keeps foreground objects and releases its process", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  mkdirSync(join(project, "work"));
  writeFileSync(join(project, "slow.R"), "secret <- 1\nSys.sleep(120)\n");
  writeFileSync(join(project, "see.R"), [
    'writeLines(if (exists("demo", envir = globalenv(), inherits = FALSE)) "yes" else "no", "saw-demo.txt")',
    'writeLines(normalizePath(getwd(), winslash = "/"), "wd.txt")',
    "",
  ].join("\n"));
  writeFileSync(join(project, "bad.R"), 'stop("job broke")\n');
  writeFileSync(join(project, "notes.txt"), "secret <- 1\n");
  writeFileSync(join(dirname(project), "outside.R"), "secret <- 1\n");
  symlinkSync(join(project, "see.R"), join(project, "linked.R"));
  symlinkSync(join(dirname(project), "outside.R"), join(project, "linked-dir"));
  const session = open();
  const send = request => session.send(request);
  let slowPid = 0;
  try {
    const made = await send(execute("demo <- data.frame(id = 1:120)"));
    assert.equal(made.ok, true, made.error);
    const rejected = [
      [{ op: "jobStart", path: "slow.R", code: "secret <- 1" }, /does not evaluate submitted code/],
      [{ op: "jobStart", path: "slow.R", import: true }, /import target is chosen/],
      [{ op: "jobStart", path: "../outside.R" }, /regular R file inside the project/],
      [{ op: "jobStart", path: "linked.R" }, /regular R file inside the project/],
      [{ op: "jobStart", path: "notes.txt" }, /regular R file inside the project/],
      [{ op: "jobStart", path: "missing.R" }, /regular R file inside the project/],
      [{ op: "jobStart", path: "slow.R", directory: "../outside.R" }, /real directory inside the project/],
      [{ op: "jobStart", path: "slow.R", directory: "linked-dir" }, /real directory inside the project/],
      [{ op: "jobStart", path: "slow.R", objectPath: [1] }, /does not accept an object path/],
    ];
    for (const [request, pattern] of rejected) {
      const reply = await send(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
    }
    assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);

    const started = await send({ op: "jobStart", path: "slow.R", name: "slow" });
    assert.equal(started.ok, true, started.error);
    assert.equal(started.job.state, "running");
    assert.equal(started.job.alive, true);
    assert.equal(started.job.name, "slow");
    assert.equal(started.job.path, "slow.R");
    assert.equal(started.job.directory, "");
    assert.equal(Number.isInteger(started.job.elapsed) && started.job.elapsed >= 0, true);
    const busy = await send({ op: "jobStart", path: "see.R" });
    assert.equal(busy.ok, false);
    assert.match(busy.error, /already running/);
    assert.equal(existsSync(join(project, "work", "saw-demo.txt")), false);
    const page = await send({ op: "table", name: "demo", limit: 2 });
    assert.equal(page.ok, true, page.error);
    assert.equal(page.table.total, 120);
    assert.equal(page.table.rows.length, 2);
    const during = await send(execute('cat(nrow(demo), exists("secret", envir = globalenv(), inherits = FALSE), sep = "\\n")'));
    assert.equal(during.ok, true, during.error);
    assert.equal(during.output.replaceAll("\r\n", "\n"), "120\nFALSE\n");
    assert.equal(during.objects.some(item => item.name === "secret"), false);
    const pidPath = join(output, `job-${started.job.id}.pid`);
    const pid = Number(readFileSync(pidPath, "utf8"));
    assert.equal(Number.isInteger(pid) && pid > 0, true);
    assert.equal(process.kill(pid, 0), true);
    const cancelled = await send({ op: "jobCancel", job: started.job.id });
    assert.equal(cancelled.ok, true, cancelled.error);
    assert.equal(cancelled.job.state, "cancelled");
    assert.equal(cancelled.job.alive, false);
    assertJobExited(pid);

    const seen = await send({ op: "jobStart", path: "see.R", directory: "work" });
    assert.equal(seen.ok, true, seen.error);
    assert.equal(seen.job.name, "see.R");
    assert.equal(seen.job.directory, "work");
    const finished = await settleJob(send, seen.job);
    assert.equal(finished.state, "finished");
    assert.equal(finished.alive, false);
    assert.equal(readFileSync(join(project, "work", "saw-demo.txt"), "utf8").trim(), "no");
    assert.equal(existsSync(join(project, "saw-demo.txt")), false);
    const wd = readFileSync(join(project, "work", "wd.txt"), "utf8").trim();
    assert.ok(wd.endsWith("/work") || wd.endsWith("\\work"), wd);

    const broke = await send({ op: "jobStart", path: "bad.R" });
    assert.equal(broke.ok, true, broke.error);
    const failed = await settleJob(send, broke.job);
    assert.equal(failed.state, "failed");
    assert.equal(failed.alive, false);
    assert.match(failed.log, /job broke/);
    const still = await send(execute('cat(nrow(demo), exists("secret", envir = globalenv(), inherits = FALSE), sep = "\\n")'));
    assert.equal(still.output.replaceAll("\r\n", "\n"), "120\nFALSE\n");

    const again = await send({ op: "jobStart", path: "slow.R", name: "again" });
    assert.equal(again.ok, true, again.error);
    assert.equal(again.job.state, "running");
    slowPid = Number(readFileSync(join(output, `job-${again.job.id}.pid`), "utf8"));
    assert.equal(process.kill(slowPid, 0), true);
  } finally {
    await session.stop();
  }
  assertJobExited(slowPid);
});

test("job import preview lists conflicts without copying objects", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  writeFileSync(join(project, ".Rprofile"), 'writeLines("ran", "profile-ran.txt")\n');
  writeFileSync(join(project, "values.R"), [
    "demo <- 5",
    'secret <- "secret-value-token"',
    'assign("净额", 1)',
    "live <- 1",
    "makeActiveBinding(\"trap\", function() {",
    "  writeLines(\"ran\", \"trap-ran.txt\")",
    "  1",
    "}, globalenv())",
    "delayedAssign(\"later\", {",
    "  writeLines(\"ran\", \"later-ran.txt\")",
    "  1",
    "})",
    "",
  ].join("\n"));
  writeFileSync(join(project, "bad.R"), [
    "demo <- 9",
    'secret <- "secret-value-token"',
    'stop("broke-import")',
    "",
  ].join("\n"));
  writeFileSync(join(project, "wide.R"), [
    "for (i in 1:1025) assign(sprintf(\"n%04d\", i), 1L)",
    "assign(\"zzzz-tail\", 1L)",
    "",
  ].join("\n"));
  writeFileSync(join(project, "slow.R"), "Sys.sleep(120)\n");
  const session = open();
  const send = request => session.send(request);
  const replies = [];
  const tracked = async request => {
    const reply = await send(request);
    replies.push(reply);
    return reply;
  };
  const named = (report, name) => {
    const found = report.objects.filter(item => item.name === name);
    assert.equal(found.length, 1, name);
    return found[0];
  };
  const foreground = async () => {
    const reply = await tracked(execute('cat(nrow(demo), exists("secret", inherits=FALSE), hits, sep="|")'));
    assert.equal(reply.ok, true, reply.error);
    assert.equal(reply.output.replaceAll("\r\n", "\n").trim(), "120|FALSE|0");
    assert.equal(existsSync(join(project, "trap-ran.txt")), false);
    assert.equal(existsSync(join(project, "later-ran.txt")), false);
    assert.equal(existsSync(join(project, "profile-ran.txt")), false);
  };
  let slowPid = 0;
  try {
    const made = await tracked(execute([
      "demo <- data.frame(id = 1:120)",
      "hits <- 0L",
      "makeActiveBinding(\"live\", function() { hits <<- hits + 1L; 1 }, .GlobalEnv)",
      "delayedAssign(\"later_fg\", { hits <<- hits + 1L; 1 })",
    ].join("\n")));
    assert.equal(made.ok, true, made.error);
    const rejected = [
      [{ op: "jobImport", job: 1 }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, plan: false }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, plan: true, code: "secret <- 1" }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, plan: true, import: true }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, plan: true, replace: true }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, plan: "yes" }, /Expected a boolean/],
      [{ op: "jobImport", job: 1, plan: true, names: [] }, /Invalid job import target/],
      [{ op: "jobImport", job: 1, plan: true, names: ["secret", "secret"] }, /Invalid job import target/],
      [{ op: "jobImport", job: 1, plan: true, names: ["a\nb"] }, /Invalid job import target/],
      [{ op: "jobImport", job: 1, plan: true, names: Array.from({ length: 65 }, (_, i) => `n${i}`) }, /Invalid job import target/],
      [{ op: "jobImport", job: 1, plan: true }, /Unknown job/],
      [{ op: "jobImport", job: 1, plan: true, objectPath: [1] }, /object path/],
      [{ op: "jobImport", job: 1, plan: true, environment: "package:base" }, /package environment/],
      [{ op: "jobStart", path: "values.R", import: true }, /import target is chosen/],
    ];
    for (const [request, pattern] of rejected) {
      const reply = await tracked(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
    }
    assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);
    await foreground();

    const started = await tracked({ op: "jobStart", path: "values.R", name: "values" });
    assert.equal(started.ok, true, started.error);
    const finished = await settleJob(tracked, started.job);
    assert.equal(finished.state, "finished");
    assert.equal(finished.alive, false);
    const listed = readFileSync(join(output, `job-${started.job.id}.objects`), "utf8");
    assert.match(listed, /^openide-job-objects-v1\n/);
    assert.equal(listed.includes("secret-value-token"), false);
    assert.match(listed, /value\t"secret"/);
    assert.match(listed, /active\t"trap"/);
    assert.match(listed, /promise\t"later"/);
    assert.match(listed, /value\t"净额"/);
    const preview = await tracked({ op: "jobImport", job: started.job.id, plan: true });
    assert.equal(preview.ok, true, preview.error);
    const report = preview.jobImport;
    assert.equal(report.job, started.job.id);
    assert.equal(report.state, "finished");
    assert.equal(report.imported, false);
    assert.equal(report.truncated, false);
    assert.equal(report.conflicts, 2);
    assert.equal(report.objects.length, 6);
    assert.equal(named(report, "demo").kind, "value");
    assert.equal(named(report, "demo").conflict, true);
    assert.equal(named(report, "live").kind, "value");
    assert.equal(named(report, "live").conflict, true);
    assert.equal(named(report, "secret").kind, "value");
    assert.equal(named(report, "secret").conflict, false);
    assert.equal(named(report, "净额").kind, "value");
    assert.equal(named(report, "净额").conflict, false);
    assert.equal(named(report, "trap").kind, "active");
    assert.equal(named(report, "trap").conflict, false);
    assert.equal(named(report, "later").kind, "promise");
    assert.equal(named(report, "later").conflict, false);
    await foreground();

    const picked = await tracked({
      op: "jobImport", job: started.job.id, plan: true, names: ["secret", "absent", "净额"],
    });
    assert.equal(picked.ok, true, picked.error);
    assert.equal(picked.jobImport.imported, false);
    assert.equal(picked.jobImport.conflicts, 0);
    assert.deepEqual(picked.jobImport.objects, [
      { name: "secret", kind: "value", conflict: false },
      { name: "absent", kind: "missing", conflict: false },
      { name: "净额", kind: "value", conflict: false },
    ]);
    const moved = await tracked(execute("setwd(tempdir())"));
    assert.equal(moved.ok, true, moved.error);
    const away = await tracked({ op: "jobImport", job: started.job.id, plan: true, names: ["secret"] });
    assert.equal(away.ok, true, away.error);
    assert.deepEqual(away.jobImport.objects, [{ name: "secret", kind: "value", conflict: false }]);
    assert.equal(away.jobImport.imported, false);
    await foreground();

    const outside = join(dirname(project), "outside-objects.txt");
    const listPath = join(output, `job-${started.job.id}.objects`);
    writeFileSync(outside, "secret-value-token\n");
    rmSync(listPath);
    symlinkSync(outside, listPath);
    const linked = await tracked({ op: "jobImport", job: started.job.id, plan: true });
    assert.equal(linked.ok, false, linked.error);
    assert.match(linked.error, /unreadable/);
    await foreground();

    const broke = await tracked({ op: "jobStart", path: "bad.R" });
    assert.equal(broke.ok, true, broke.error);
    const failedJob = await settleJob(tracked, broke.job);
    assert.equal(failedJob.state, "failed");
    assert.match(failedJob.log, /broke-import/);
    const failed = await tracked({ op: "jobImport", job: broke.job.id, plan: true });
    assert.equal(failed.ok, true, failed.error);
    assert.equal(failed.jobImport.state, "failed");
    assert.equal(failed.jobImport.imported, false);
    assert.equal(named(failed.jobImport, "demo").conflict, true);
    assert.equal(named(failed.jobImport, "secret").conflict, false);
    assert.equal(readFileSync(join(output, `job-${broke.job.id}.objects`), "utf8").includes("secret-value-token"), false);
    await foreground();
    writeFileSync(join(output, `job-${broke.job.id}.objects`), "secret-value-token\n");
    const junk = await tracked({ op: "jobImport", job: broke.job.id, plan: true });
    assert.equal(junk.ok, false, junk.error);
    assert.match(junk.error, /unreadable/);
    await foreground();

    const wide = await tracked({ op: "jobStart", path: "wide.R" });
    assert.equal(wide.ok, true, wide.error);
    const wideJob = await settleJob(tracked, wide.job);
    assert.equal(wideJob.state, "finished");
    const capped = await tracked({ op: "jobImport", job: wide.job.id, plan: true });
    assert.equal(capped.ok, true, capped.error);
    assert.equal(capped.jobImport.truncated, true);
    assert.equal(capped.jobImport.imported, false);
    assert.equal(capped.jobImport.objects.length, 1024);
    assert.equal(capped.jobImport.objects.some(item => item.name === "n0001"), true);
    assert.equal(capped.jobImport.objects.some(item => item.name === "zzzz-tail"), false);
    const omitted = await tracked({ op: "jobImport", job: wide.job.id, plan: true, names: ["zzzz-tail"] });
    assert.equal(omitted.ok, true, omitted.error);
    assert.equal(omitted.jobImport.truncated, true);
    assert.deepEqual(omitted.jobImport.objects, [{ name: "zzzz-tail", kind: "missing", conflict: false }]);
    await foreground();

    const slow = await tracked({ op: "jobStart", path: "slow.R", name: "slow" });
    assert.equal(slow.ok, true, slow.error);
    assert.equal(slow.job.state, "running");
    slowPid = Number(readFileSync(join(output, `job-${slow.job.id}.pid`), "utf8"));
    assert.equal(process.kill(slowPid, 0), true);
    const early = await tracked({ op: "jobImport", job: slow.job.id, plan: true });
    assert.equal(early.ok, false, early.error);
    assert.match(early.error, /still running/);
    const cancelled = await tracked({ op: "jobCancel", job: slow.job.id });
    assert.equal(cancelled.ok, true, cancelled.error);
    assert.equal(cancelled.job.state, "cancelled");
    assert.equal(cancelled.job.alive, false);
    const lost = await tracked({ op: "jobImport", job: slow.job.id, plan: true });
    assert.equal(lost.ok, false, lost.error);
    assert.match(lost.error, /did not record/);
    assertJobExited(slowPid);
    await foreground();
  } finally {
    await session.stop();
  }
  if (slowPid) assertJobExited(slowPid);
  const dumped = replies.map(reply => JSON.stringify(reply)).join("\n");
  assert.equal(dumped.includes("secret-value-token"), false);
});

test("job import copies only listed names into the foreground", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  writeFileSync(join(project, ".Rprofile"), 'writeLines("ran", "profile-ran.txt")\n');
  writeFileSync(join(project, "values.R"), [
    "demo <- 7",
    'secret <- "secret-value-token"',
    'assign("净额", 3)',
    "kept <- 11",
    "other <- 6",
    "live <- 2",
    "sealed <- 2",
    "makeActiveBinding(\"trap\", function() {",
    "  writeLines(\"ran\", \"trap-ran.txt\")",
    "  1",
    "}, globalenv())",
    "delayedAssign(\"later\", {",
    "  writeLines(\"ran\", \"later-ran.txt\")",
    "  1",
    "})",
    "",
  ].join("\n"));
  writeFileSync(join(project, "bad.R"), [
    "kept_fail <- 4",
    'secret <- "secret-value-token"',
    'stop("broke-copy")',
    "",
  ].join("\n"));
  writeFileSync(join(project, "slow.R"), 'secret <- "secret-value-token"\nSys.sleep(120)\n');
  const session = open();
  const send = request => session.send(request);
  const replies = [];
  const tracked = async request => {
    const reply = await send(request);
    replies.push(reply);
    return reply;
  };
  const quiet = () => {
    assert.equal(existsSync(join(project, "profile-ran.txt")), false);
    assert.equal(existsSync(join(project, "trap-ran.txt")), false);
    assert.equal(existsSync(join(project, "later-ran.txt")), false);
  };
  const snapshot = async () => {
    const reply = await tracked(execute([
      'present <- function(name) exists(name, envir = globalenv(), inherits = FALSE)',
      'cat(if (is.data.frame(demo)) nrow(demo) else demo, present("secret"), present("净额"),',
      'if (present("净额")) get("净额", envir = globalenv(), inherits = FALSE) else "NA",',
      'present("kept"), if (present("kept")) kept else "NA",',
      'present("other"), present("kept_fail"),',
      'if (present("kept_fail")) kept_fail else "NA",',
      'bindingIsActive("live", .GlobalEnv), bindingIsLocked("sealed", .GlobalEnv), sealed, hits,',
      'sep = "|")',
    ].join("\n")));
    assert.equal(reply.ok, true, reply.error);
    return reply.output.replaceAll("\r\n", "\n").trim();
  };
  let slowPid = 0;
  try {
    const made = await tracked(execute([
      "demo <- data.frame(id = 1:120)",
      "hits <- 0L",
      "makeActiveBinding(\"live\", function() { hits <<- hits + 1L; 1 }, .GlobalEnv)",
      "delayedAssign(\"later_fg\", { hits <<- hits + 1L; 1 })",
      "sealed <- 1",
      'lockBinding("sealed", .GlobalEnv)',
    ].join("\n")));
    assert.equal(made.ok, true, made.error);
    const rejected = [
      [{ op: "jobImport", job: 1 }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, plan: false, names: ["kept"] }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, all: true }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, names: ["kept"], all: true }, /only previews name conflicts/],
      [{ op: "jobImport", job: 1, names: ["kept"], everything: true }, /only previews name conflicts/],
    ];
    for (const [request, pattern] of rejected) {
      const reply = await tracked(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
      assert.equal(reply.jobImport, undefined);
    }
    assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);
    assert.equal(await snapshot(), "120|FALSE|FALSE|NA|FALSE|NA|FALSE|FALSE|NA|TRUE|TRUE|1|0");
    quiet();

    const started = await tracked({ op: "jobStart", path: "values.R", name: "values" });
    assert.equal(started.ok, true, started.error);
    const finished = await settleJob(tracked, started.job);
    assert.equal(finished.state, "finished");
    assert.equal(finished.alive, false);
    const listed = readFileSync(join(output, `job-${started.job.id}.objects`), "utf8");
    assert.equal(listed.includes("secret-value-token"), false);
    const preview = await tracked({
      op: "jobImport", job: started.job.id, plan: true, names: ["净额", "secret"],
    });
    assert.equal(preview.ok, true, preview.error);
    assert.equal(preview.jobImport.imported, false);
    assert.equal(preview.jobImport.objects.some(item => Object.hasOwn(item, "copied")), false);
    assert.equal(await snapshot(), "120|FALSE|FALSE|NA|FALSE|NA|FALSE|FALSE|NA|TRUE|TRUE|1|0");
    const star = await tracked({ op: "jobImport", job: started.job.id, names: ["*"] });
    assert.equal(star.ok, true, star.error);
    assert.equal(star.jobImport.imported, false);
    assert.deepEqual(star.jobImport.objects, [{ name: "*", kind: "missing", conflict: false, copied: false }]);
    assert.equal(await snapshot(), "120|FALSE|FALSE|NA|FALSE|NA|FALSE|FALSE|NA|TRUE|TRUE|1|0");

    const moved = await tracked(execute("setwd(tempdir())"));
    assert.equal(moved.ok, true, moved.error);
    const copied = await tracked({
      op: "jobImport", job: started.job.id, names: ["净额", "kept", "trap", "later", "absent"],
    });
    assert.equal(copied.ok, true, copied.error);
    assert.equal(copied.jobImport.imported, true);
    assert.equal(copied.jobImport.state, "finished");
    assert.equal(copied.jobImport.conflicts, 0);
    assert.deepEqual(copied.jobImport.objects, [
      { name: "净额", kind: "value", conflict: false, copied: true },
      { name: "kept", kind: "value", conflict: false, copied: true },
      { name: "trap", kind: "active", conflict: false, copied: false },
      { name: "later", kind: "promise", conflict: false, copied: false },
      { name: "absent", kind: "missing", conflict: false, copied: false },
    ]);
    assert.equal(copied.jobImport.objects.some(item => item.name === "secret"), false);
    assert.equal(await snapshot(), "120|FALSE|TRUE|3|TRUE|11|FALSE|FALSE|NA|TRUE|TRUE|1|0");
    quiet();

    const replaced = await tracked({ op: "jobImport", job: started.job.id, names: ["demo"] });
    assert.equal(replaced.ok, true, replaced.error);
    assert.equal(replaced.jobImport.imported, true);
    assert.deepEqual(replaced.jobImport.objects, [
      { name: "demo", kind: "value", conflict: true, copied: true },
    ]);
    const demo = await tracked(execute('cat(demo, present <- exists("secret", inherits = FALSE), sep = "|")'));
    assert.equal(demo.ok, true, demo.error);
    assert.equal(demo.output.replaceAll("\r\n", "\n").trim(), "7|FALSE");

    const held = await tracked({
      op: "jobImport", job: started.job.id, names: ["live", "sealed", "later_fg"],
    });
    assert.equal(held.ok, true, held.error);
    assert.equal(held.jobImport.imported, false);
    assert.deepEqual(held.jobImport.objects, [
      { name: "live", kind: "value", conflict: true, copied: false },
      { name: "sealed", kind: "value", conflict: true, copied: false },
      { name: "later_fg", kind: "missing", conflict: false, copied: false },
    ]);
    const promise = await tracked(execute([
      "{",
      "  frame <- new.env(parent = emptyenv())",
      '  .Internal(importIntoEnv(frame, "item", .GlobalEnv, "later_fg"))',
      "  bound <- substitute(item, frame)",
      '  cat(isTRUE((is.call(bound) || is.symbol(bound)) && !is.object(bound)), hits, sealed, bindingIsActive("live", .GlobalEnv), sep = "|")',
      "}",
    ].join("\n")));
    assert.equal(promise.ok, true, promise.error);
    assert.equal(promise.output.replaceAll("\r\n", "\n").trim(), "TRUE|0|1|TRUE");
    quiet();

    const outside = join(dirname(project), "outside-values.txt");
    writeFileSync(outside, "secret-value-token\n");
    const valuesPath = join(output, `job-${started.job.id}.values`);
    rmSync(valuesPath);
    symlinkSync(outside, valuesPath);
    const stillPlan = await tracked({ op: "jobImport", job: started.job.id, plan: true, names: ["other"] });
    assert.equal(stillPlan.ok, true, stillPlan.error);
    assert.equal(stillPlan.jobImport.imported, false);
    assert.deepEqual(stillPlan.jobImport.objects, [{ name: "other", kind: "value", conflict: false }]);
    const linked = await tracked({ op: "jobImport", job: started.job.id, names: ["other"] });
    assert.equal(linked.ok, false, linked.error);
    assert.match(linked.error, /unreadable/);
    assert.equal(linked.jobImport, undefined);
    assert.equal(await snapshot(), "7|FALSE|TRUE|3|TRUE|11|FALSE|FALSE|NA|TRUE|TRUE|1|0");
    quiet();

    const broke = await tracked({ op: "jobStart", path: "bad.R" });
    assert.equal(broke.ok, true, broke.error);
    const failedJob = await settleJob(tracked, broke.job);
    assert.equal(failedJob.state, "failed");
    assert.match(failedJob.log, /broke-copy/);
    assert.equal(readFileSync(join(output, `job-${broke.job.id}.objects`), "utf8").includes("secret-value-token"), false);
    const failed = await tracked({ op: "jobImport", job: broke.job.id, names: ["kept_fail"] });
    assert.equal(failed.ok, true, failed.error);
    assert.equal(failed.jobImport.state, "failed");
    assert.equal(failed.jobImport.imported, true);
    assert.deepEqual(failed.jobImport.objects, [
      { name: "kept_fail", kind: "value", conflict: false, copied: true },
    ]);
    assert.equal(await snapshot(), "7|FALSE|TRUE|3|TRUE|11|FALSE|TRUE|4|TRUE|TRUE|1|0");
    quiet();

    const slow = await tracked({ op: "jobStart", path: "slow.R", name: "slow" });
    assert.equal(slow.ok, true, slow.error);
    assert.equal(slow.job.state, "running");
    slowPid = Number(readFileSync(join(output, `job-${slow.job.id}.pid`), "utf8"));
    assert.equal(process.kill(slowPid, 0), true);
    const early = await tracked({ op: "jobImport", job: slow.job.id, names: ["kept"] });
    assert.equal(early.ok, false, early.error);
    assert.match(early.error, /still running/);
    assert.equal(early.jobImport, undefined);
    const cancelled = await tracked({ op: "jobCancel", job: slow.job.id });
    assert.equal(cancelled.ok, true, cancelled.error);
    assert.equal(cancelled.job.state, "cancelled");
    assert.equal(cancelled.job.alive, false);
    assertJobExited(slowPid);
    const lost = await tracked({ op: "jobImport", job: slow.job.id, names: ["kept"] });
    assert.equal(lost.ok, false, lost.error);
    assert.match(lost.error, /did not record/);
    assert.equal(await snapshot(), "7|FALSE|TRUE|3|TRUE|11|FALSE|TRUE|4|TRUE|TRUE|1|0");
    slowPid = 0;
    quiet();
  } finally {
    await session.stop();
  }
  if (slowPid) assertJobExited(slowPid);
  const dumped = replies.map(reply => JSON.stringify(reply)).join("\n") + session.stderr();
  assert.equal(dumped.includes("secret-value-token"), false);
});

test("job polling and cancellation detect unreaped Linux children and reused PIDs",
  { skip: process.platform !== "linux" || !existsSync("/proc/self/stat"), timeout: 45000 }, t => {
    const { project, output } = fixture(t);
    writeFileSync(join(output, "session.R"), readFileSync(service));
    writeFileSync(join(project, "kernel.R"), String.raw`
      local({
        dir <- Sys.getenv("OPENIDE_ARK_SESSION_DIR")
        source(file.path(dir, "session.R"), local = new.env(parent = baseenv()))
        api <- environment(getOption("openide.ark.dispatch"))
        # Keep this parent in charge of waitpid. Only collect after the
        # session has observed the exited child and removed its PID file.
        check <- function(cancel) {
          child <- parallel::mcparallel(Sys.sleep(60), silent = TRUE, mc.set.seed = FALSE)
          on.exit({
            tools::pskill(child$pid, tools::SIGKILL)
            suppressWarnings(parallel::mccollect(child))
          })
          path <- file.path("/proc", child$pid, "stat")
          stat <- function() strsplit(sub("^.*\\) ", "", readLines(path, n = 1L)), " ", fixed = TRUE)[[1L]]
          start <- stat()[[20L]]
          job <- list(id = 1L, state = "running", pid = child$pid, pidStart = start,
                      pidfile = file.path(dir, "child.pid"), exit = file.path(dir, "child.exit"))
          writeLines(as.character(child$pid), job$pidfile)
          writeLines("0", job$exit)
          stopifnot(api$job_reap(job)$state == "running", file.exists(job$pidfile))
          if (cancel) {
            stale <- job
            stale$pidStart <- paste0(start, "0")
            stopifnot(api$job_reap(stale)$state == "finished")
            api$job_cancel(stale)
            stopifnot(stat()[[1L]] != "Z")
            writeLines(as.character(child$pid), job$pidfile)
            result <- api$job_cancel(job)
            stopifnot(result$state == "cancelled", !file.exists(job$exit))
          } else {
            tools::pskill(child$pid, tools::SIGKILL)
            deadline <- proc.time()[[3L]] + 5
            while (stat()[[1L]] != "Z") {
              if (proc.time()[[3L]] > deadline) stop("child still running")
              Sys.sleep(0.01)
            }
            result <- api$job_reap(job)
            stopifnot(result$state == "finished")
          }
          stopifnot(stat()[[1L]] == "Z", !result$alive, !file.exists(job$pidfile))
        }
        check(FALSE)
        check(TRUE)
      })
    `);
    const result = spawnSync("Rscript", ["--vanilla", "kernel.R"], {
      cwd: project, encoding: "utf8", timeout: 30000,
      env: { ...process.env, OPENIDE_ARK_SESSION_DIR: output },
    });
    assert.ifError(result.error);
    assert.equal(result.status, 0, result.stderr);
  });

test("job transfers leave Ark password bindings private in both directions", { timeout: 45000 }, t => {
  const { project, output } = fixture(t);
  t.after(() => releaseJobPids(output));
  writeFileSync(join(output, "session.R"), readFileSync(service));
  writeFileSync(join(project, "result.R"), [
    'stopifnot(!exists("pin", envir = globalenv(), inherits = FALSE))',
    "pin <- 1L",
    "score <- 2L",
    "",
  ].join("\n"));
  // Keep the fake password prompt and its stand-in reply in this Rscript process.
  writeFileSync(join(project, "kernel.R"), String.raw`
    local({
      dir <- Sys.getenv("OPENIDE_ARK_SESSION_DIR")
      options(askpass = function(prompt) { .ps.ui.askForPassword(prompt) })
      base::source(file.path(dir, "session.R"), local = base::new.env(parent = base::baseenv()))
      marker <- paste0("private-", basename(tempfile()))
      unlockBinding("readline", baseenv())
      assign("readline", function(prompt) paste0("~", marker, "~"), envir = baseenv())
      lockBinding("readline", baseenv())
      id <- 0L
      submit <- function(op, ...) {
        id <<- id + 1L
        req <- list(id = id, op = op, ...)
        jsonlite::write_json(req, file.path(dir, "request.json"), auto_unbox = TRUE)
        base::getOption("openide.ark.dispatch")()
        raw <- readLines(file.path(dir, "response.json"), warn = FALSE)
        stopifnot(!grepl(marker, raw, fixed = TRUE))
        reply <- jsonlite::parse_json(raw, simplifyVector = FALSE)
        stopifnot(reply$ok)
        reply
      }
      stored <- submit("execute", code = 'pin <- getOption("askpass")("test")', interactiveInput = TRUE)
      stopifnot(identical(get("pin", envir = .GlobalEnv), marker))
      start <- submit("jobStart", path = "result.R", names = list("pin"))
      stopifnot(!start$jobSupply$supplied, start$jobSupply$objects[[1L]]$kind == "private")
      job <- start$job
      deadline <- proc.time()[[3L]] + 10
      while (job$state == "running") {
        if (proc.time()[[3L]] > deadline) stop("job still running")
        Sys.sleep(0.02)
        job <- submit("jobStatus", job = job$id)$job
      }
      stopifnot(job$state == "finished")
      preview <- submit("jobImport", job = job$id, plan = TRUE, names = list("pin"))
      stopifnot(isTRUE(preview$jobImport$objects[[1L]]$protected))
      copy <- submit("jobImport", job = job$id, names = list("pin", "score"), expectedConflicts = list("pin"))
      stopifnot(!copy$jobImport$objects[[1L]]$copied, copy$jobImport$objects[[2L]]$copied,
                length(copy$jobImport$copiedObjects) == 1L, copy$jobImport$copiedObjects[[1L]]$name == "score",
                identical(get("pin", envir = .GlobalEnv), marker), identical(get("score", envir = .GlobalEnv), 2L))
    }, envir = new.env(parent = baseenv()))
  `);
  const result = spawnSync("Rscript", ["--vanilla", "kernel.R"], {
    cwd: project, encoding: "utf8", timeout: 30000,
    env: { ...process.env, OPENIDE_ARK_SESSION_DIR: output, OPENIDE_ARK_PASSWORD_TOKEN: "isolated" },
  });
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stdout, "");
});

test("job cancellation discards transfer files but retains the last progress and log", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  writeFileSync(join(project, "wait.R"), [
    "stopifnot(input == 42L)",
    'message("input received")',
    "jobSetProgress(17L)",
    "Sys.sleep(120)",
    "",
  ].join("\n"));
  const session = open();
  const send = request => session.send(request);
  try {
    const made = await send(execute("input <- 42L"));
    assert.equal(made.ok, true, made.error);
    const start = await send({ op: "jobStart", path: "wait.R", names: ["input"] });
    assert.equal(start.ok, true, start.error);
    const job = start.job.id;
    await waitJobProgress(send, job, 17);
    const file = ext => join(output, `job-${job}.${ext}`);
    assert.ok(readFileSync(file("input")).length > 0);
    const pid = Number(readFileSync(file("pid"), "utf8"));
    const stop = await send({ op: "jobCancel", job });
    assert.equal(stop.ok, true, stop.error);
    assert.equal(stop.job.state, "cancelled");
    assert.equal(stop.job.alive, false);
    assertJobExited(pid);
    for (const ext of ["pid", "input", "objects", "values", "exit"]) {
      assert.equal(existsSync(file(ext)), false, ext);
    }
    const status = await send({ op: "jobStatus", job });
    assert.equal(status.job.progress, 17);
    assert.match(status.job.log, /input received/);
    assert.deepEqual((await send({ op: "jobCancel", job })).job, status.job);
    assert.equal((await send({ op: "jobImport", job, plan: true })).ok, false);
    assert.equal((await send(execute("stopifnot(input == 42L)"))).ok, true);
  } finally {
    await session.stop();
  }
});

test("job log retains the final error after verbose output", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  writeFileSync(join(project, "verbose.R"), [
    'cat(strrep("正在计算", 30000L), "\\n", sep = "")',
    'stop("模型未收敛")',
    "",
  ].join("\n"));
  const session = open();
  const send = request => session.send(request);
  try {
    const start = await send({ op: "jobStart", path: "verbose.R" });
    assert.equal(start.ok, true, start.error);
    const job = await settleJob(send, start.job);
    assert.equal(job.state, "failed");
    assert.ok(Buffer.byteLength(job.log) <= 256 * 1024 + 4);
    assert.match(job.log.slice(0, 8), /^…\r?\n/);
    assert.match(job.log.slice(-64), /模型未收敛/);
    assert.doesNotMatch(job.log.slice(0, 16), /[?�]/);
  } finally {
    await session.stop();
  }
});

test("job import rechecks only the explicitly confirmed conflicts before any assignment", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  writeFileSync(join(project, "results.R"), "first <- 11L\nsecond <- 22L\nthird <- 33L\n");
  const session = open();
  const send = request => session.send(request);
  try {
    const start = await send({ op: "jobStart", path: "results.R" });
    assert.equal(start.ok, true, start.error);
    const job = await settleJob(send, start.job);
    assert.equal(job.state, "finished", job.log);
    const request = { op: "jobImport", job: job.id, names: ["first", "second"] };
    const preview = await send({ ...request, plan: true });
    assert.equal(preview.ok, true, preview.error);
    assert.equal(preview.jobImport.conflicts, 0);
    assert.equal((await send(execute("second <- -1L"))).ok, true);

    const changed = await send({ ...request, expectedConflicts: [] });
    assert.equal(changed.ok, false, "An intervening foreground assignment needs a new preview");
    assert.equal(changed.errorCode, "jobConflictsChanged");
    for (const expectedConflicts of [null, {}, [true], ["third"], ["second", "second"]]) {
      const bad = await send({ ...request, expectedConflicts });
      assert.equal(bad.ok, false, JSON.stringify(expectedConflicts));
      assert.equal(bad.jobImport, undefined);
    }
    const untouched = await send(execute("stopifnot(!exists('first'), second == -1L, !exists('third'))"));
    assert.equal(untouched.ok, true, untouched.error);

    const confirmed = await send({ ...request, expectedConflicts: ["second"] });
    assert.equal(confirmed.ok, true, confirmed.error);
    assert.deepEqual(confirmed.jobImport.objects.map(item => item.copied), [true, true]);
    assert.deepEqual(confirmed.jobImport.copiedObjects.map(item => item.name), ["first", "second"]);
    assert.equal(confirmed.jobImport.copiedObjects[1].type, "integer");
    assert.equal(confirmed.objects, undefined);
    const verify = await send(execute("stopifnot(first == 11L, second == 22L, !exists('third'))"));
    assert.equal(verify.ok, true, verify.error);
    const fresh = await send({ ...request, names: ["third"], expectedConflicts: [] });
    assert.equal(fresh.ok, true, fresh.error);
    assert.equal(fresh.jobImport.imported, true);
    assert.deepEqual(fresh.jobImport.copiedObjects.map(item => item.name), ["third"]);

    assert.equal((await send(execute("rm(first)"))).ok, true);
    const lost = await send({ ...request, expectedConflicts: ["first", "second"] });
    assert.equal(lost.ok, false, "A stale replacement plan must fail even if a conflict disappeared");
    assert.equal(lost.errorCode, "jobConflictsChanged");
    assert.equal((await send(execute("stopifnot(!exists('first'))"))).ok, true);
    const protect = await send(execute([
      "reads <- 0L",
      "rm(second)",
      "makeActiveBinding('first', function() { reads <<- reads + 1L }, .GlobalEnv)",
      "delayedAssign('second', { reads <- reads + 1L; 8L })",
      "lockBinding('third', .GlobalEnv)",
    ].join("\n")));
    assert.equal(protect.ok, true, protect.error);
    const blocked = await send({ op: "jobImport", job: job.id, plan: true });
    assert.equal(blocked.ok, true, blocked.error);
    assert.equal(blocked.jobImport.conflicts, 3);
    assert.ok(blocked.jobImport.objects.every(item => item.protected));
    assert.equal((await send(execute("stopifnot(reads == 0L)"))).ok, true);
  } finally {
    await session.stop();
  }
});

test("job progress records a percent without copying objects or loading history", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  const historyText = 'secret_hist <- "secret-history-token"\n';
  const history = join(project, ".Rhistory");
  const image = join(project, ".RData");
  writeFileSync(history, historyText);
  writeFileSync(image, "not-a-workspace");
  writeFileSync(join(project, ".Rprofile"), 'writeLines("ran", "profile-ran.txt")\n');
  writeFileSync(join(project, "pace.R"), "jobSetProgress(40)\nSys.sleep(120)\n");
  writeFileSync(join(project, "marks.R"), [
    "jobSetProgress(140)",
    "jobSetProgress(-1)",
    'jobSetProgress("40")',
    "jobSetProgress(NA)",
    "jobSetProgress(40.5)",
    "jobSetProgress(100)",
    "jobSetProgress(70)",
    "kept <- 1",
    "",
  ].join("\n"));
  writeFileSync(join(project, "zero.R"), "jobSetProgress(0)\nzero <- 1\n");
  writeFileSync(join(project, "plain.R"), "plain <- 1\n");
  const session = open();
  const send = request => session.send(request);
  let pacePid = 0;
  try {
    const made = await send(execute("demo <- data.frame(id = 1:120)"));
    assert.equal(made.ok, true, made.error);
    for (const [request, pattern] of [
      [{ op: "jobStart", path: "pace.R", code: "secret <- 1" }, /does not evaluate submitted code/],
      [{ op: "jobStart", path: "pace.R", import: true }, /import target is chosen/],
    ]) {
      const reply = await send(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
    }
    assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);

    const started = await send({ op: "jobStart", path: "pace.R", name: "pace" });
    assert.equal(started.ok, true, started.error);
    const running = await waitJobProgress(send, started.job.id, 40);
    assert.equal(running.state, "running");
    assert.equal(running.alive, true);
    assert.equal(running.progress, 40);
    pacePid = Number(readFileSync(join(output, `job-${started.job.id}.pid`), "utf8"));
    assert.equal(process.kill(pacePid, 0), true);
    const during = await send(execute(
      'cat(nrow(demo), exists("secret", envir = globalenv(), inherits = FALSE), exists("kept", envir = globalenv(), inherits = FALSE), exists("jobSetProgress", envir = globalenv(), inherits = FALSE), sep = "\\n")',
    ));
    assert.equal(during.ok, true, during.error);
    assert.equal(during.output.replaceAll("\r\n", "\n"), "120\nFALSE\nFALSE\nFALSE\n");
    const cancelled = await send({ op: "jobCancel", job: started.job.id });
    assert.equal(cancelled.ok, true, cancelled.error);
    assert.equal(cancelled.job.state, "cancelled");
    assert.equal(cancelled.job.alive, false);
    assert.equal(cancelled.job.progress, 40);
    assertJobExited(pacePid);
    pacePid = 0;

    const marked = await send({ op: "jobStart", path: "marks.R", name: "marks" });
    assert.equal(marked.ok, true, marked.error);
    const finished = await settleJob(send, marked.job);
    assert.equal(finished.state, "finished");
    assert.equal(finished.alive, false);
    assert.equal(finished.progress, 70);
    const preview = await send({ op: "jobImport", job: marked.job.id, plan: true });
    assert.equal(preview.ok, true, preview.error);
    assert.equal(preview.jobImport.imported, false);
    assert.equal(preview.jobImport.truncated, false);
    assert.deepEqual(preview.jobImport.objects, [{ name: "kept", kind: "value", conflict: false }]);

    const zeroed = await send({ op: "jobStart", path: "zero.R" });
    assert.equal(zeroed.ok, true, zeroed.error);
    const zeros = await settleJob(send, zeroed.job);
    assert.equal(zeros.state, "finished");
    assert.equal(zeros.progress, 0);

    const plain = await send({ op: "jobStart", path: "plain.R", progress: 99 });
    assert.equal(plain.ok, true, plain.error);
    const quiet = await settleJob(send, plain.job);
    assert.equal(quiet.state, "finished");
    assert.equal(quiet.progress, undefined);

    const still = await send(execute(
      'cat(nrow(demo), exists("kept", envir = globalenv(), inherits = FALSE), exists("zero", envir = globalenv(), inherits = FALSE), exists("plain", envir = globalenv(), inherits = FALSE), exists("secret_hist", envir = globalenv(), inherits = FALSE), sep = "\\n")',
    ));
    assert.equal(still.ok, true, still.error);
    assert.equal(still.output.replaceAll("\r\n", "\n"), "120\nFALSE\nFALSE\nFALSE\nFALSE\n");
    assert.equal(existsSync(join(project, "profile-ran.txt")), false);
    assert.equal(readFileSync(history, "utf8"), historyText);
    assert.equal(readFileSync(image, "utf8"), "not-a-workspace");
  } finally {
    await session.stop();
  }
  if (pacePid) assertJobExited(pacePid);
});

test("job rerun repeats the recorded script without importing objects", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  const historyText = 'secret_hist <- "secret-history-token"\n';
  const history = join(project, ".Rhistory");
  const image = join(project, ".RData");
  const outside = join(dirname(project), "outside.R");
  const outsideSlot = join(dirname(project), "outside-slot");
  writeFileSync(history, historyText);
  writeFileSync(image, "not-a-workspace");
  writeFileSync(join(project, ".Rprofile"), 'writeLines("ran", "profile-ran.txt")\n');
  writeFileSync(join(project, "tick.R"), [
    "jobSetProgress(40)",
    'cat("1\\n", file = "ticks.txt", append = TRUE)',
    'secret <- "secret-rerun-token"',
    "",
  ].join("\n"));
  writeFileSync(join(project, "slot.R"), 'cat("s\\n", file = "marker.txt", append = TRUE)\n');
  writeFileSync(join(project, "slow.R"), "Sys.sleep(120)\n");
  writeFileSync(outside, 'cat("ran\\n", file = "outside-ran.txt")\n');
  mkdirSync(join(project, "slot"));
  mkdirSync(outsideSlot);
  const session = open();
  const send = request => session.send(request);
  const replies = [];
  const tracked = async request => {
    const reply = await send(request);
    replies.push(reply);
    return reply;
  };
  const foreground = async () => {
    const reply = await tracked(execute(
      'cat(nrow(demo), exists("secret", inherits=FALSE), exists("other", inherits=FALSE), exists("secret_hist", inherits=FALSE), sep="|")',
    ));
    assert.equal(reply.ok, true, reply.error);
    assert.equal(reply.output.replaceAll("\r\n", "\n").trim(), "120|FALSE|FALSE|FALSE");
  };
  const pids = () => readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name));
  let slowPid = 0;
  try {
    const made = await tracked(execute("demo <- data.frame(id = 1:120)"));
    assert.equal(made.ok, true, made.error);
    const rejected = [
      [{ op: "jobRerun", job: 1, code: "secret <- 1" }, /does not evaluate submitted code or import objects/],
      [{ op: "jobRerun", job: 1, import: true }, /does not evaluate submitted code or import objects/],
      [{ op: "jobRerun", job: 1, path: "slow.R" }, /does not evaluate submitted code or import objects/],
      [{ op: "jobRerun", job: 1, directory: "slot" }, /does not evaluate submitted code or import objects/],
      [{ op: "jobRerun", job: 1, name: "other" }, /does not evaluate submitted code or import objects/],
      [{ op: "jobRerun", job: 1, restore: true }, /does not evaluate submitted code or import objects/],
      [{ op: "jobRerun", job: 1, render: true }, /does not evaluate submitted code or import objects/],
      [{ op: "jobRerun", job: 1, history: true }, /does not evaluate submitted code or import objects/],
      [{ op: "jobRerun", job: 1 }, /Unknown job/],
      [{ op: "jobRerun", job: 1, objectPath: [1] }, /object path/],
      [{ op: "jobRerun", job: 1, environment: "package:base" }, /package environment/],
    ];
    for (const [request, pattern] of rejected) {
      const reply = await tracked(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
      assert.equal(reply.job, undefined);
      assert.equal(reply.jobRerun, undefined);
    }
    assert.deepEqual(pids(), []);
    await foreground();

    const started = await tracked({ op: "jobStart", path: "tick.R", name: "tick" });
    assert.equal(started.ok, true, started.error);
    const finished = await settleJob(tracked, started.job);
    assert.equal(finished.state, "finished");
    assert.equal(finished.alive, false);
    assert.equal(finished.progress, 40);
    assert.equal(finished.path, "tick.R");
    assert.equal(finished.name, "tick");
    assert.equal(finished.directory, "");
    assert.equal(readFileSync(join(project, "ticks.txt"), "utf8"), "1\n");
    await foreground();

    writeFileSync(join(project, "tick.R"), [
      'cat("2\\n", file = "ticks.txt", append = TRUE)',
      "other <- 1",
      "",
    ].join("\n"));
    const moved = await tracked(execute("setwd(tempdir())"));
    assert.equal(moved.ok, true, moved.error);
    const again = await tracked({ op: "jobRerun", job: started.job.id });
    assert.equal(again.ok, true, again.error);
    assert.equal(again.jobRerun.imported, false);
    assert.equal(again.jobRerun.source, started.job.id);
    assert.equal(again.jobRerun.job, again.job.id);
    assert.notEqual(again.job.id, started.job.id);
    assert.equal(again.job.path, "tick.R");
    assert.equal(again.job.name, "tick");
    assert.equal(again.job.directory, "");
    assert.equal(again.job.progress, undefined);
    const repeated = await settleJob(tracked, again.job);
    assert.equal(repeated.state, "finished");
    assert.equal(repeated.alive, false);
    assert.equal(repeated.progress, undefined);
    assert.equal(readFileSync(join(project, "ticks.txt"), "utf8"), "1\n2\n");
    const old = await tracked({ op: "jobStatus", job: started.job.id });
    assert.equal(old.ok, true, old.error);
    assert.equal(old.job.state, "finished");
    assert.equal(old.job.progress, 40);
    const oldPlan = await tracked({ op: "jobImport", job: started.job.id, plan: true });
    assert.equal(oldPlan.ok, true, oldPlan.error);
    assert.equal(oldPlan.jobImport.imported, false);
    assert.deepEqual(oldPlan.jobImport.objects, [{ name: "secret", kind: "value", conflict: false }]);
    const newPlan = await tracked({ op: "jobImport", job: again.job.id, plan: true });
    assert.equal(newPlan.ok, true, newPlan.error);
    assert.equal(newPlan.jobImport.imported, false);
    assert.deepEqual(newPlan.jobImport.objects, [{ name: "other", kind: "value", conflict: false }]);
    await foreground();
    assert.equal(readFileSync(join(output, `job-${started.job.id}.objects`), "utf8").includes("secret-rerun-token"), false);
    assert.equal(readFileSync(join(output, `job-${again.job.id}.objects`), "utf8").includes("secret-rerun-token"), false);

    const slotted = await tracked({ op: "jobStart", path: "slot.R", directory: "slot", name: "slot" });
    assert.equal(slotted.ok, true, slotted.error);
    const slotDone = await settleJob(tracked, slotted.job);
    assert.equal(slotDone.state, "finished");
    assert.equal(slotDone.directory, "slot");
    assert.equal(readFileSync(join(project, "slot", "marker.txt"), "utf8"), "s\n");
    const slotAgain = await tracked({ op: "jobRerun", job: slotted.job.id });
    assert.equal(slotAgain.ok, true, slotAgain.error);
    assert.equal(slotAgain.jobRerun.imported, false);
    assert.equal(slotAgain.jobRerun.source, slotted.job.id);
    assert.equal(slotAgain.job.path, "slot.R");
    assert.equal(slotAgain.job.name, "slot");
    assert.equal(slotAgain.job.directory, "slot");
    const slotRepeated = await settleJob(tracked, slotAgain.job);
    assert.equal(slotRepeated.state, "finished");
    assert.equal(readFileSync(join(project, "slot", "marker.txt"), "utf8"), "s\ns\n");
    assert.equal(existsSync(join(project, "marker.txt")), false);
    await foreground();

    const ticks = readFileSync(join(project, "ticks.txt"), "utf8");
    rmSync(join(project, "tick.R"));
    symlinkSync(outside, join(project, "tick.R"));
    const linked = await tracked({ op: "jobRerun", job: started.job.id });
    assert.equal(linked.ok, false, linked.error);
    assert.match(linked.error, /regular R file inside the project/);
    assert.equal(linked.jobRerun, undefined);
    assert.equal(readFileSync(join(project, "ticks.txt"), "utf8"), ticks);
    assert.equal(existsSync(join(project, "outside-ran.txt")), false);
    assert.equal(existsSync(join(dirname(project), "outside-ran.txt")), false);
    rmSync(join(project, "tick.R"));
    const missing = await tracked({ op: "jobRerun", job: started.job.id });
    assert.equal(missing.ok, false, missing.error);
    assert.match(missing.error, /regular R file inside the project/);
    assert.deepEqual(pids(), []);

    rmSync(join(project, "slot"), { recursive: true });
    symlinkSync(outsideSlot, join(project, "slot"));
    const linkedDir = await tracked({ op: "jobRerun", job: slotted.job.id });
    assert.equal(linkedDir.ok, false, linkedDir.error);
    assert.match(linkedDir.error, /real directory inside the project/);
    assert.equal(linkedDir.jobRerun, undefined);
    assert.equal(existsSync(join(outsideSlot, "marker.txt")), false);
    assert.deepEqual(pids(), []);
    await foreground();

    const slow = await tracked({ op: "jobStart", path: "slow.R", name: "slow" });
    assert.equal(slow.ok, true, slow.error);
    assert.equal(slow.job.state, "running");
    slowPid = Number(readFileSync(join(output, `job-${slow.job.id}.pid`), "utf8"));
    assert.equal(process.kill(slowPid, 0), true);
    const blocked = await tracked({ op: "jobRerun", job: slow.job.id });
    assert.equal(blocked.ok, false, blocked.error);
    assert.match(blocked.error, /already running/);
    assert.equal(blocked.jobRerun, undefined);
    assert.deepEqual(pids(), [`job-${slow.job.id}.pid`]);
    const cancelled = await tracked({ op: "jobCancel", job: slow.job.id });
    assert.equal(cancelled.ok, true, cancelled.error);
    assert.equal(cancelled.job.state, "cancelled");
    assert.equal(cancelled.job.alive, false);
    assertJobExited(slowPid);
    const restarted = await tracked({ op: "jobRerun", job: slow.job.id });
    assert.equal(restarted.ok, true, restarted.error);
    assert.equal(restarted.jobRerun.imported, false);
    assert.equal(restarted.jobRerun.source, slow.job.id);
    assert.notEqual(restarted.job.id, slow.job.id);
    assert.equal(restarted.job.path, "slow.R");
    assert.equal(restarted.job.name, "slow");
    assert.equal(restarted.job.state, "running");
    const restartedPid = Number(readFileSync(join(output, `job-${restarted.job.id}.pid`), "utf8"));
    assert.equal(Number.isInteger(restartedPid) && restartedPid > 0 && restartedPid !== slowPid, true);
    assert.equal(process.kill(restartedPid, 0), true);
    slowPid = restartedPid;
    const stopped = await tracked({ op: "jobCancel", job: restarted.job.id });
    assert.equal(stopped.ok, true, stopped.error);
    assert.equal(stopped.job.state, "cancelled");
    assert.equal(stopped.job.alive, false);
    assertJobExited(slowPid);
    slowPid = 0;
    await foreground();
    assert.equal(existsSync(join(project, "profile-ran.txt")), false);
    assert.equal(readFileSync(history, "utf8"), historyText);
    assert.equal(readFileSync(image, "utf8"), "not-a-workspace");
  } finally {
    await session.stop();
  }
  if (slowPid) assertJobExited(slowPid);
  const dumped = replies.map(reply => JSON.stringify(reply)).join("\n") + session.stderr();
  assert.equal(dumped.includes("secret-rerun-token"), false);
  assert.equal(dumped.includes("secret-history-token"), false);
});

test("job start supplies only listed foreground names", { timeout: 45000 }, async t => {
  const { project, output, open } = fixture(t);
  t.after(() => releaseJobPids(output));
  const profileRan = join(project, "profile-ran.txt");
  const laterRan = join(project, "later-ran.txt");
  const historyText = 'secret_hist <- "secret-history-token"\n';
  const history = join(project, ".Rhistory");
  const image = join(project, ".RData");
  const outside = join(dirname(project), "outside.R");
  writeFileSync(history, historyText);
  writeFileSync(image, "not-a-workspace");
  writeFileSync(join(project, ".Rprofile"), `writeLines("ran", ${JSON.stringify(profileRan)})\n`);
  writeFileSync(join(project, "see.R"), [
    'seen <- function(name) exists(name, envir = globalenv(), inherits = FALSE)',
    'rows <- if (seen("demo") && is.data.frame(demo)) nrow(demo) else -1L',
    'amount <- if (seen("净额")) get("净额", envir = globalenv(), inherits = FALSE) else "NA"',
    'writeLines(paste(rows, seen("secret"), seen("other"), seen("live"), seen("later_fg"), seen("tool"), seen("sealed"), amount, sep = "|"), "saw.txt")',
    "",
  ].join("\n"));
  writeFileSync(outside, 'secret <- "secret-value-token"\n');
  symlinkSync(join(project, "see.R"), join(project, "linked.R"));
  symlinkSync(outside, join(project, "linked-dir"));
  const absent = "-1|FALSE|FALSE|FALSE|FALSE|FALSE|FALSE|NA";
  const present = "120|FALSE|FALSE|FALSE|FALSE|FALSE|FALSE|9";
  const session = open();
  const send = request => session.send(request);
  const replies = [];
  const tracked = async request => {
    const reply = await send(request);
    replies.push(reply);
    return reply;
  };
  const token = "secret-value-token";
  const fileHas = path => existsSync(path) && readFileSync(path).includes(Buffer.from(token));
  const foreground = async () => {
    const reply = await tracked(execute([
      "{",
      '  present <- function(name) exists(name, envir = globalenv(), inherits = FALSE)',
      "  frame <- new.env(parent = emptyenv())",
      '  .Internal(importIntoEnv(frame, "item", .GlobalEnv, "later_fg"))',
      "  bound <- substitute(item, frame)",
      '  cat(nrow(demo), present("secret"), present("other"), other,',
      'bindingIsActive("live", .GlobalEnv), bindingIsLocked("sealed", .GlobalEnv), sealed, hits,',
      'present("净额"), get("净额", envir = globalenv(), inherits = FALSE),',
      'present("tool"), present("demo"),',
      'isTRUE((is.call(bound) || is.symbol(bound)) && !is.object(bound)),',
      'sep = "|")',
      "}",
    ].join("\n")));
    assert.equal(reply.ok, true, reply.error);
    assert.equal(reply.output.replaceAll("\r\n", "\n").trim(), "120|TRUE|TRUE|4|TRUE|TRUE|1|0|TRUE|9|TRUE|TRUE|TRUE");
    const secret = reply.objects.find(item => item.name === "secret");
    assert.equal(secret.summary.includes(token), true);
    assert.equal(existsSync(profileRan), false);
    assert.equal(existsSync(laterRan), false);
    assert.equal(readFileSync(history, "utf8"), historyText);
    assert.equal(readFileSync(image, "utf8"), "not-a-workspace");
  };
  const pids = () => readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name));
  try {
    const made = await tracked(execute([
      "demo <- data.frame(id = 1:120)",
      'secret <- "secret-value-token"',
      "other <- 4",
      'assign("净额", 9)',
      "hits <- 0L",
      "makeActiveBinding(\"live\", function() { hits <<- hits + 1L; 1 }, .GlobalEnv)",
      `delayedAssign("later_fg", { writeLines("ran", ${JSON.stringify(laterRan)}); 1 })`,
      'local({ hidden <- "secret-value-token"; tool <<- function() hidden })',
      "sealed <- 1",
      'lockBinding("sealed", .GlobalEnv)',
    ].join("\n")));
    assert.equal(made.ok, true, made.error);
    const rejected = [
      [{ op: "jobStart", path: "see.R", names: ["demo"], code: "secret <- 1" }, /does not evaluate submitted code/],
      [{ op: "jobStart", path: "see.R", names: ["demo"], import: true }, /import target is chosen/],
      [{ op: "jobStart", path: "see.R", all: true }, /does not receive every foreground object/],
      [{ op: "jobStart", path: "see.R", everything: true }, /does not receive every foreground object/],
      [{ op: "jobStart", path: "see.R", importEnv: true }, /does not receive every foreground object/],
      [{ op: "jobStart", path: "see.R", names: ["demo"], all: true }, /does not receive every foreground object/],
      [{ op: "jobStart", path: "see.R", names: [] }, /Invalid job supply target/],
      [{ op: "jobStart", path: "see.R", names: ["demo", "demo"] }, /Invalid job supply target/],
      [{ op: "jobStart", path: "see.R", names: ["a\nb"] }, /Invalid job supply target/],
      [{ op: "jobStart", path: "see.R", names: Array.from({ length: 65 }, (_, i) => `n${i}`) }, /Invalid job supply target/],
      [{ op: "jobStart", path: "../outside.R", names: ["demo"] }, /regular R file inside the project/],
      [{ op: "jobStart", path: "linked.R", names: ["demo"] }, /regular R file inside the project/],
      [{ op: "jobStart", path: "see.R", directory: "../outside", names: ["demo"] }, /real directory inside the project/],
      [{ op: "jobStart", path: "see.R", directory: "linked-dir", names: ["demo"] }, /real directory inside the project/],
      [{ op: "jobStart", path: "see.R", names: ["demo"], objectPath: [1] }, /object path/],
      [{ op: "jobStart", path: "see.R", names: ["demo"], environment: "package:base" }, /package environment/],
    ];
    for (const [request, pattern] of rejected) {
      const reply = await tracked(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
      assert.equal(reply.job, undefined);
      assert.equal(reply.jobSupply, undefined);
    }
    assert.deepEqual(pids(), []);
    assert.equal(existsSync(join(project, "saw.txt")), false);
    await foreground();

    const plain = await tracked({ op: "jobStart", path: "see.R" });
    assert.equal(plain.ok, true, plain.error);
    assert.equal(plain.jobSupply, undefined);
    const plainDone = await settleJob(tracked, plain.job);
    assert.equal(plainDone.state, "finished", plainDone.log);
    assert.equal(readFileSync(join(project, "saw.txt"), "utf8").trim(), absent);
    assert.equal(readFileSync(join(output, `job-${plain.job.id}.input`)).length, 0);
    await foreground();

    const star = await tracked({ op: "jobStart", path: "see.R", names: ["*"] });
    assert.equal(star.ok, true, star.error);
    assert.equal(star.jobSupply.supplied, false);
    assert.deepEqual(star.jobSupply.objects, [{ name: "*", kind: "missing", copied: false }]);
    const starDone = await settleJob(tracked, star.job);
    assert.equal(starDone.state, "finished", starDone.log);
    assert.equal(readFileSync(join(project, "saw.txt"), "utf8").trim(), absent);
    assert.equal(fileHas(join(output, `job-${star.job.id}.input`)), false);
    await foreground();

    const moved = await tracked(execute("setwd(tempdir())"));
    assert.equal(moved.ok, true, moved.error);
    const started = await tracked({
      op: "jobStart",
      path: "see.R",
      name: "see",
      names: ["demo", "净额", "live", "later_fg", "tool", "sealed", "absent"],
    });
    assert.equal(started.ok, true, started.error);
    assert.equal(started.jobSupply.job, started.job.id);
    assert.equal(started.jobSupply.supplied, true);
    assert.deepEqual(started.jobSupply.objects, [
      { name: "demo", kind: "value", copied: true },
      { name: "净额", kind: "value", copied: true },
      { name: "live", kind: "active", copied: false },
      { name: "later_fg", kind: "promise", copied: false },
      { name: "tool", kind: "value", copied: false },
      { name: "sealed", kind: "locked", copied: false },
      { name: "absent", kind: "missing", copied: false },
    ]);
    assert.equal(JSON.stringify(started.jobSupply).includes(token), false);
    const finished = await settleJob(tracked, started.job);
    assert.equal(finished.state, "finished", finished.log);
    assert.equal(finished.path, "see.R");
    assert.equal(readFileSync(join(project, "saw.txt"), "utf8").trim(), present);
    const inputPath = join(output, `job-${started.job.id}.input`);
    const input = readFileSync(inputPath);
    assert.equal(input.subarray(0, Buffer.from("openide-job-input-v1").length).toString(), "openide-job-input-v1");
    for (const path of [
      inputPath,
      join(output, `job-${started.job.id}.values`),
      join(output, `job-${started.job.id}.objects`),
      join(output, `job-${started.job.id}.log`),
      join(project, "saw.txt"),
    ]) {
      assert.equal(fileHas(path), false, path);
      assert.equal(readFileSync(path).includes(Buffer.from("secret-history-token")), false, path);
    }
    await foreground();

    const again = await tracked({ op: "jobRerun", job: started.job.id });
    assert.equal(again.ok, true, again.error);
    assert.equal(again.jobRerun.imported, false);
    assert.equal(again.jobRerun.source, started.job.id);
    assert.equal(again.jobSupply, undefined);
    const repeated = await settleJob(tracked, again.job);
    assert.equal(repeated.state, "finished", repeated.log);
    assert.equal(readFileSync(join(project, "saw.txt"), "utf8").trim(), absent);
    assert.equal(readFileSync(join(output, `job-${again.job.id}.input`)).length, 0);
    assert.equal(fileHas(join(output, `job-${again.job.id}.values`)), false);
    await foreground();
    assert.equal(existsSync(join(dirname(project), "outside-ran.txt")), false);
  } finally {
    await session.stop();
  }
});

function writePackage(dir, name, version, sources) {
  mkdirSync(join(dir, "R"), { recursive: true });
  writeFileSync(join(dir, "DESCRIPTION"), [
    `Package: ${name}`,
    `Version: ${version}`,
    "Title: Probe",
    "Description: Probe package.",
    "License: MIT",
  ].join("\n") + "\n");
  writeFileSync(join(dir, "NAMESPACE"), "export(score)\n");
  for (const [file, body] of Object.entries(sources)) writeFileSync(join(dir, "R", file), body);
}

test("loadAll attaches a project package in this session without installing it", { timeout: 40000 }, async t => {
  const { project, output, open } = fixture(t);
  // The project starts without a DESCRIPTION. A nested package is its own root.
  writePackage(join(project, "oiload"), "oiload", "0.0.1", {
    "score.R": "score <- function(x) x + 1L\n",
  });
  writeFileSync(join(project, "oiload", ".Rprofile"), "profile_ran <- TRUE\n");
  writePackage(join(project, "oibad"), "oibad", "0.0.1", {
    "score.R": "score <- function(x) {\n  x +\n}\n",
  });
  writePackage(join(project, "oihide"), "oihide", "0.0.1", {
    "score.R": 'writeLines("ran", "oihide-ran.txt")\nscore <- function(x) x\n',
  });
  writePackage(join(project, "oisneak"), "oisneak", "0.0.1", {
    "score.R": 'writeLines("ran", "oisneak-ran.txt")\nscore <- function(x) x\n',
  });
  symlinkSync(join(project, "oiload"), join(project, "linked"));
  mkdirSync(join(project, "plain"));
  const outside = join(dirname(project), "outside");
  mkdirSync(outside);
  writeFileSync(join(outside, "DESCRIPTION"), "Package: outside\nVersion: 0.0.1\n");
  const session = open();
  const send = request => session.send(request);
  const ran = pkg => existsSync(join(project, `${pkg}-ran.txt`)) || existsSync(join(project, pkg, `${pkg}-ran.txt`));
  try {
    const made = await send(execute("demo <- data.frame(id = 1:120); cat(Sys.getpid())"));
    assert.equal(made.ok, true, made.error);
    const pid = Number(made.output.trim());
    assert.equal(Number.isInteger(pid) && pid > 0, true);

    const absent = await send({ op: "loadAll" });
    assert.equal(absent.ok, false);
    assert.match(absent.error, /package directory with a DESCRIPTION file/);
    const plain = await send({ op: "loadAll", path: "plain" });
    assert.equal(plain.ok, false);
    assert.match(plain.error, /package directory with a DESCRIPTION file/);

    const nested = await send({ op: "loadAll", path: "oiload/R/score.R" });
    assert.equal(nested.ok, true, nested.error);
    assert.equal(nested.packageLoad.name, "oiload");
    assert.equal(nested.packageLoad.version, "0.0.1");
    assert.equal(nested.packageLoad.root, "oiload");
    assert.equal(nested.packageLoad.loaded, false);
    assert.equal(nested.packageLoad.session, true);
    assert.equal(nested.packageLoad.pid, pid);
    assert.equal(nested.objects.some(item => item.name === "demo" && item.rows === 120), true);

    writePackage(project, "oiparent", "1.0.0", {
      "note.R": 'writeLines("ran", "oiparent-ran.txt")\n',
    });
    const parent = await send({ op: "loadAll" });
    assert.equal(parent.ok, true, parent.error);
    assert.equal(parent.packageLoad.name, "oiparent");
    assert.equal(parent.packageLoad.version, "1.0.0");
    assert.equal(parent.packageLoad.root, "");
    assert.equal(parent.packageLoad.loaded, false);
    assert.equal(ran("oiparent"), false);

    const hiddenLibs = await send(execute(
      'saved_libs <- .libPaths(); .libPaths(.Library, include.site=FALSE); cat(requireNamespace("pkgload", quietly=TRUE), requireNamespace("devtools", quietly=TRUE), sep="|")',
    ));
    assert.equal(hiddenLibs.ok, true, hiddenLibs.error);
    assert.equal(hiddenLibs.output.replaceAll("\r\n", "\n").trim(), "FALSE|FALSE");
    const missing = await send({ op: "loadAll", path: "oihide", load: true });
    assert.equal(missing.ok, false);
    assert.match(missing.error, /Install the pkgload or devtools package and restart R/);
    assert.equal(missing.errorCode, "packageLoaderMissing");
    assert.equal(missing.packageLoad.loaded, false);
    assert.equal(missing.packageLoad.root, "oihide");
    assert.equal(missing.packageLoad.session, true);
    assert.equal(missing.packageLoad.pid, pid);
    assert.equal(missing.objects.some(item => item.name === "demo" && item.rows === 120), true);
    assert.equal(ran("oihide"), false);
    const restored = await send(execute('.libPaths(saved_libs); cat(requireNamespace("pkgload", quietly=TRUE))'));
    assert.equal(restored.ok, true, restored.error);
    assert.match(restored.output, /TRUE/);

    const rejected = [
      [{ op: "loadAll", path: "oiload", load: true, code: "injected <- TRUE" }, /does not evaluate submitted code/],
      [{ op: "loadAll", path: "oisneak", load: true, name: "oiload" }, /description changed/],
      [{ op: "loadAll", path: "oisneak", load: true, install: true }, /does not install packages/],
      [{ op: "loadAll", path: "oisneak", load: true, build: true }, /does not start R CMD/],
      [{ op: "loadAll", path: "oisneak", load: true, check: true }, /does not start R CMD/],
      [{ op: "loadAll", path: "oisneak", load: true, document: true }, /does not start R CMD/],
      [{ op: "loadAll", path: "../outside", load: true }, /real file or directory inside the project/],
      [{ op: "loadAll", path: "linked", load: true }, /real file or directory inside the project/],
      [{ op: "loadAll", path: "linked/R/score.R", load: true }, /real file or directory inside the project/],
      [{ op: "loadAll", path: "oiload", load: true, objectPath: [1] }, /does not accept an object path/],
      [{ op: "loadAll", path: "oiload", load: true, environment: "package:base" }, /does not accept a package environment/],
      [{ op: "loadAll", path: "oiload", load: "yes" }, /Expected a boolean/],
      [{ op: "loadAll", path: "no-such-package", load: true }, /real file or directory inside the project/],
    ];
    for (const [request, pattern] of rejected) {
      const reply = await send(request);
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
    }
    assert.equal(ran("oisneak"), false);
    assert.equal(ran("oihide"), false);
    assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);
    const untouched = await send(execute('cat(exists("injected", inherits=FALSE), exists("profile_ran", inherits=FALSE), sep="|")'));
    assert.equal(untouched.output.replaceAll("\r\n", "\n").trim(), "FALSE|FALSE");

    const moved = await send(execute([
      "setwd(tempdir())",
      'dir.create("oidecoy/R", recursive=TRUE, showWarnings=FALSE)',
      'writeLines(c("Package: oidecoy","Version: 9.9.9","Title: Decoy","Description: Decoy package.","License: MIT"), "oidecoy/DESCRIPTION")',
      'writeLines("export(score)", "oidecoy/NAMESPACE")',
      'writeLines("score <- function(x) 0L", "oidecoy/R/score.R")',
      "cat(basename(getwd()))",
    ].join("\n")));
    assert.equal(moved.ok, true, moved.error);
    const loaded = await send({ op: "loadAll", path: "oiload/R/score.R", load: true });
    assert.equal(loaded.ok, true, loaded.error);
    assert.equal(loaded.packageLoad.name, "oiload");
    assert.equal(loaded.packageLoad.version, "0.0.1");
    assert.equal(loaded.packageLoad.root, "oiload");
    assert.equal(loaded.packageLoad.loaded, true);
    assert.equal(loaded.packageLoad.session, true);
    assert.equal(loaded.packageLoad.pid, pid);
    assert.equal(loaded.objects.some(item => item.name === "demo" && item.rows === 120), true);
    const called = await send(execute([
      'cat(oiload::score(1), "package:oiload" %in% search(), nrow(demo), Sys.getpid(),',
      'exists("score", envir=globalenv(), inherits=FALSE),',
      'exists("profile_ran", envir=globalenv(), inherits=FALSE),',
      'exists("profile_ran", envir=asNamespace("oiload"), inherits=FALSE),',
      'dir.exists(file.path(Sys.getenv("R_LIBS_USER"), "oiload")),',
      'sep="|")',
    ].join(" ")));
    assert.equal(called.ok, true, called.error);
    assert.equal(called.output.replaceAll("\r\n", "\n").trim(), `2|TRUE|120|${pid}|FALSE|FALSE|FALSE|FALSE`);
    assert.equal(ran("oiparent"), false);

    const broke = await send({ op: "loadAll", path: "oibad", load: true });
    assert.equal(broke.ok, false);
    assert.match(broke.error, /oibad\/R\/score\.R:3/);
    assert.equal(broke.packageLoad.loaded, false);
    assert.equal(broke.packageLoad.root, "oibad");
    assert.equal(broke.packageLoad.pid, pid);
    assert.equal(broke.cmdSource.package, "oibad");
    assert.ok(broke.cmdSource.locations.some(item => item.path === "oibad/R/score.R" && item.line === 3));
    const still = await send(execute('cat(nrow(demo), requireNamespace("oibad", quietly=TRUE), oiload::score(1), sep="|")'));
    assert.equal(still.ok, true, still.error);
    assert.equal(still.output.replaceAll("\r\n", "\n").trim(), "120|FALSE|2");
    assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);
  } finally {
    await session.stop();
  }
});

test("sqlite connection previews a quoted query without keeping the password or a closed preview", async t => {
  const { run, project, diagnostics, open } = fixture(t);
  const secret = "openide-secret-7f3a";
  const root = dirname(project);
  writeFileSync(join(project, "scores.sqlite"), "csv-marker,not-a-database\n");
  writeFileSync(join(project, "notes.txt"), "csv-marker\n");
  writeFileSync(join(root, "secret.sqlite"), "outside-marker\n");
  const [hidden, rejectedCode, missingPackage] = run(
    execute('.libPaths(.Library, include.site=FALSE); cat(requireNamespace("RSQLite", quietly=TRUE))'),
    { op: "connectionOpen", path: "scores.sqlite", password: secret, code: 'writeLines("ran", "ran.txt")' },
    { op: "connectionOpen", path: "scores.sqlite", password: secret },
  );
  assert.equal(hidden.ok, true, hidden.error);
  assert.equal(rejectedCode.ok, false);
  assert.match(rejectedCode.error, /does not evaluate submitted code/);
  assert.equal(existsSync(join(project, "ran.txt")), false);
  assert.equal(missingPackage.ok, false);
  if (hidden.output.replaceAll("\r\n", "\n").trim() === "FALSE") {
    assert.match(missingPackage.error, /Install the RSQLite package and restart R/);
    assert.equal(missingPackage.connection, undefined);
  }
  assert.equal(JSON.stringify([rejectedCode, missingPackage]).includes(secret), false);
  assert.equal(JSON.stringify([rejectedCode, missingPackage]).includes("csv-marker"), false);

  rmSync(join(project, "scores.sqlite"));
  writeFileSync(join(project, "notes.sqlite"), "csv-marker,not-a-database\n");
  symlinkSync(join(project, "scores.sqlite"), join(project, "alias.sqlite"));
  const session = open();
  const seen = [];
  const send = async request => {
    const reply = await session.send(request);
    seen.push(reply);
    return reply;
  };
  try {
    const created = await send(execute([
      "local({",
      "  con <- DBI::dbConnect(RSQLite::SQLite(), 'scores.sqlite', bigint = 'integer')",
      "  on.exit(DBI::dbDisconnect(con), add = TRUE)",
      '  DBI::dbExecute(con, \'CREATE TABLE "other" (id INTEGER)\')',
      '  DBI::dbExecute(con, \'CREATE TABLE "净 额" (id INTEGER, label TEXT, "a""b" TEXT)\')',
      '  DBI::dbExecute(con, \'INSERT INTO "净 额" (id, label, "a""b") VALUES (1, \\\'#keep\\\', NULL), (2, \\\'\\\', \\\'x\\\'), (3, \\\'b\\\', \\\'y\\\'), (4, \\\'c\\\', \\\'z\\\')\')',
      "})",
    ].join("\n")));
    if (!created.ok && /there is no package called .RSQLite./.test(created.error || "")) {
      assert.equal(JSON.stringify(seen).includes(secret), false);
      return t.skip("optional RSQLite package unavailable");
    }
    assert.equal(created.ok, true, created.error);
    const badFile = await send({ op: "connectionOpen", path: "notes.sqlite", password: secret });
    const alias = await send({ op: "connectionOpen", path: "alias.sqlite", password: secret });
    const outside = await send({ op: "connectionOpen", path: "../secret.sqlite", password: secret });
    const textFile = await send({ op: "connectionOpen", path: "notes.txt", password: secret });
    const submitted = await send({ op: "connectionOpen", path: "scores.sqlite", password: secret, sql: "SELECT * FROM other" });
    const objectPath = await send({ op: "connectionOpen", path: "scores.sqlite", password: secret, objectPath: [1] });
    const environment = await send({ op: "connectionOpen", path: "scores.sqlite", password: secret, environment: "package:stats" });
    const opened = await send({ op: "connectionOpen", path: "scores.sqlite", password: secret });
    for (const reply of [badFile, alias, outside, textFile, submitted, objectPath, environment]) {
      assert.equal(reply.ok, false, reply.error);
      assert.equal(reply.connection, undefined);
      assert.equal(reply.connectionPreview, undefined);
    }
    assert.match(badFile.error, /not a database|file is encrypted|malformed/i);
    assert.match(alias.error, /regular SQLite file inside the project/);
    assert.match(outside.error, /regular SQLite file inside the project/);
    assert.match(textFile.error, /regular SQLite file inside the project/);
    assert.match(submitted.error, /does not evaluate submitted code/);
    assert.match(objectPath.error, /does not accept an object path/);
    assert.match(environment.error, /does not accept a package environment/);
    assert.equal(JSON.stringify(badFile).includes("csv-marker"), false);
    assert.equal(JSON.stringify(outside).includes("outside-marker"), false);
    assert.ok(opened.ok, opened.error);
    assert.equal(opened.connection.id, 1);
    assert.equal(opened.connection.path, "scores.sqlite");
    assert.equal(opened.connection.password, undefined);
    assert.equal(opened.connectionPreview, undefined);
    assert.equal(opened.connection.rows, undefined);
    const scored = opened.connection.tables.find(table => table.name === "净 额");
    const other = opened.connection.tables.find(table => table.name === "other");
    assert.deepEqual(scored.columns, [
      { name: "id", type: "integer" },
      { name: "label", type: "character" },
      { name: 'a"b', type: "character" },
    ]);
    assert.deepEqual(other.columns, [{ name: "id", type: "integer" }]);
    const listed = await send(execute('cat(paste(ls(all.names = TRUE), collapse = ","))'));
    assert.equal(listed.ok, true, listed.error);
    assert.equal(listed.output.split(",").includes("con"), false);
    const preview = await send({ op: "connectionPreview", connection: 1, table: "净 额", limit: 2, password: secret });
    assert.ok(preview.ok, preview.error);
    assert.equal(preview.connectionPreview.connection, 1);
    assert.equal(preview.connectionPreview.table, "净 额");
    assert.equal(preview.connectionPreview.sampled, 2);
    assert.equal(preview.connectionPreview.truncated, true);
    assert.deepEqual(preview.connectionPreview.columns, scored.columns);
    assert.deepEqual(preview.connectionPreview.rows, [
      ["1", "#keep", null],
      ["2", "", "x"],
    ]);
    const code = preview.connectionPreview.code;
    assert.match(code, /DBI::dbConnect\(RSQLite::SQLite\(\), "scores\.sqlite", flags = RSQLite::SQLITE_RO/);
    assert.match(code, /`净 额`/);
    assert.match(code, /`a\\"b`/);
    assert.doesNotMatch(code, /LIMIT|n_max|openide-secret-7f3a|\[redacted\]|\/scores\.sqlite/);
    const executed = await send(execute(
      'keep <- "#keep"; value <- ' + code +
      '; cat(nrow(value), paste(value[[2L]], collapse = ","), keep, exists("con", inherits = FALSE), sep = "|")',
    ));
    assert.equal(executed.ok, true, executed.error);
    assert.equal(executed.output.replaceAll("\r\n", "\n").trim(), "4|#keep,,b,c|#keep|FALSE");
    const traced = await send(execute('invisible(suppressMessages(trace(DBI::dbFetch, quote(signalCondition(structure(list(), class = c("interrupt", "condition")))), print = FALSE)))'));
    assert.equal(traced.ok, true, traced.error);
    const cancelled = await send({ op: "connectionPreview", connection: 1, table: "净 额", limit: 2, password: secret });
    assert.equal(cancelled.ok, false);
    assert.equal(cancelled.interrupted, true);
    assert.equal(cancelled.connectionPreview, undefined);
    const untraced = await send(execute("invisible(suppressMessages(untrace(DBI::dbFetch)))"));
    assert.equal(untraced.ok, true, untraced.error);
    const moved = await send(execute("setwd(tempdir())"));
    assert.equal(moved.ok, true, moved.error);
    const still = await send({ op: "connectionPreview", connection: 1, table: "净 额", limit: 1, password: secret });
    assert.ok(still.ok, still.error);
    assert.deepEqual(still.connectionPreview.rows, [["1", "#keep", null]]);
    const back = await send(execute("setwd(" + JSON.stringify(project) + ")"));
    assert.equal(back.ok, true, back.error);
    const closed = await send({ op: "connectionClose", connection: 1, password: secret });
    assert.equal(closed.ok, true, closed.error);
    assert.deepEqual(closed.connection, { id: 1, open: false });
    assert.equal(closed.connectionPreview, undefined);
    const stale = await send({ op: "connectionPreview", connection: 1, table: "净 额", password: secret });
    assert.equal(stale.ok, false);
    assert.match(stale.error, /Unknown connection/);
    assert.equal(stale.connectionPreview, undefined);
    const updated = await send(execute([
      "local({",
      "  con <- DBI::dbConnect(RSQLite::SQLite(), 'scores.sqlite')",
      "  on.exit(DBI::dbDisconnect(con), add = TRUE)",
      '  DBI::dbExecute(con, \'UPDATE "净 额" SET label = \\\'next\\\' WHERE id = 1\')',
      "})",
    ].join("\n")));
    assert.equal(updated.ok, true, updated.error);
    const reopened = await send({ op: "connectionOpen", path: "scores.sqlite", password: secret });
    assert.ok(reopened.ok, reopened.error);
    assert.equal(reopened.connection.id, 2);
    assert.equal(reopened.connection.path, "scores.sqlite");
    const fresh = await send({ op: "connectionPreview", connection: 2, table: "净 额", limit: 4, password: secret });
    assert.ok(fresh.ok, fresh.error);
    assert.equal(fresh.connectionPreview.sampled, 4);
    assert.equal(fresh.connectionPreview.truncated, false);
    assert.deepEqual(fresh.connectionPreview.rows.map(row => row[1]), ["next", "", "b", "c"]);
    assert.doesNotMatch(fresh.connectionPreview.code, /LIMIT/);
    const reused = await send({ op: "connectionPreview", connection: 1, table: "净 额", password: secret });
    assert.equal(reused.ok, false);
    assert.match(reused.error, /Unknown connection/);
    assert.equal(reused.connectionPreview, undefined);
    const finished = await send({ op: "connectionClose", connection: 2, password: secret });
    assert.equal(finished.ok, true, finished.error);
    assert.deepEqual(finished.connection, { id: 2, open: false });
    const leaked = JSON.stringify([hidden, rejectedCode, missingPackage, ...seen, diagnostics, session.stderr()]);
    assert.equal(leaked.includes(secret), false);
    assert.equal(leaked.includes("csv-marker"), false);
    assert.equal(leaked.includes("outside-marker"), false);
    assert.equal(existsSync(join(project, "ran.txt")), false);
  } finally {
    await session.stop();
  }
});

test("sqlite projects only approved columns into the preview, SQL, R code and imported data", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  const account = 'account`id';
  const label = '单位"; DROP TABLE hidden;--';
  const table = "order details";
  const selectedColumns = [label, account];
  const quote = name => "`" + name.replaceAll("`", "``") + "`";
  const sql = "SELECT " + selectedColumns.map(quote).join(", ") + " FROM " + quote(table);
  const write = statements => execute([
    'local({',
    '  con <- DBI::dbConnect(RSQLite::SQLite(), "sample.sqlite")',
    '  on.exit(DBI::dbDisconnect(con))',
    ...statements.map(statement => "  DBI::dbExecute(con, " + JSON.stringify(statement) + ")"),
    '})',
  ].join("\n"));
  try {
    const made = await send(write([
      "CREATE TABLE hidden (id INTEGER)",
      "CREATE TABLE " + quote(table) + " (" + quote(account) + " INTEGER, " + quote(label) + " TEXT, payload BLOB)",
      "INSERT INTO " + quote(table) + " VALUES(1, 'a', zeroblob(9000000)),(2, 'b', NULL),(3, NULL, NULL)",
    ]));
    if (!made.ok && /there is no package called .RSQLite./.test(made.error || "")) {
      return t.skip("optional RSQLite package unavailable");
    }
    assert.ok(made.ok, made.error);
    const opened = await send({ op: "connectionOpen", path: "sample.sqlite" });
    assert.ok(opened.ok, opened.error);
    const request = { connection: opened.connection.id, table, name: "selected", selectedColumns };
    const all = await send({ op: "connectionPreview", connection: request.connection, table });
    assert.equal(all.ok, false);
    assert.match(all.error, /8 MiB/);
    for (const op of ["connectionPreview", "connectionImport"]) {
      for (const invalid of [null, [], [account, account], ["Account`ID"], ["*"], ["payload AS id"],
        ["rowid"], [1], [true], account, { x: account }, Array(257).fill(account)]) {
        const bad = await send({ ...request, op, selectedColumns: invalid });
        assert.equal(bad.ok, false, JSON.stringify(invalid));
        assert.match(bad.error, /column selection/);
        assert.equal(bad.connectionPreview, undefined);
        assert.equal(bad.imported, undefined);
      }
      for (const injection of [{ sql: "DROP TABLE hidden" }, { code: "x <- 1" }, { where: "1=1" }]) {
        assert.equal((await send({ ...request, op, ...injection })).ok, false);
      }
    }
    const secret = await send({ ...request, op: "connectionPreview", password: label });
    assert.equal(secret.ok, false);
    assert.doesNotMatch(JSON.stringify(secret), /DROP TABLE hidden/);
    const preview = await send({ ...request, op: "connectionPreview", limit: 1 });
    assert.ok(preview.ok, preview.error);
    const sample = preview.connectionPreview;
    assert.deepEqual(sample.columns.map(c => c.name), selectedColumns);
    assert.deepEqual(sample.rows, [["a", "1"]]);
    assert.equal(sample.truncated, true);
    assert.equal(sample.sql, sql);
    assert.doesNotMatch(sample.code, /payload|LIMIT/);
    const copied = await send(execute(sample.code + [
      '; sqlResult <- local({',
      '  con <- DBI::dbConnect(RSQLite::SQLite(), "sample.sqlite", flags = RSQLite::SQLITE_RO)',
      '  on.exit(DBI::dbDisconnect(con))',
      '  stopifnot(DBI::dbExistsTable(con, "hidden"))',
      '  DBI::dbGetQuery(con, ' + JSON.stringify(sql) + ')',
      '}); stopifnot(identical(sqlResult, selected), nrow(selected) == 3L); rm(selected)',
    ].join("\n")));
    assert.ok(copied.ok, copied.error);
    const imported = await send({ ...request, op: "connectionImport" });
    assert.ok(imported.ok, imported.error);
    assert.equal(imported.importPreview.code, sample.code);
    assert.equal(imported.importPreview.sql, sample.sql);
    assert.equal(imported.importPreview.columnCount, 2);
    assert.ok((await send(execute("stopifnot(identical(sqlResult, selected))"))).ok);
    assert.deepEqual((await send({ op: "table", name: "selected" })).table.rows,
      [["a", "1"], ["b", "2"], [null, "3"]]);

    const one = await send({ ...request, op: "connectionPreview", selectedColumns: [account] });
    assert.ok(one.ok, one.error);
    assert.deepEqual(one.connectionPreview.columns.map(c => c.name), [account]);
    assert.equal(one.connectionPreview.sql, "SELECT " + quote(account) + " FROM " + quote(table));
    assert.ok((await send(write(["ALTER TABLE " + quote(table) + " ADD COLUMN new_field TEXT"]))).ok);
    const stale = await send({ ...request, op: "connectionImport", replace: true });
    assert.equal(stale.ok, false);
    assert.equal(stale.errorCode, "connectionSchemaChanged");
    assert.ok((await send(execute("stopifnot(identical(sqlResult, selected))"))).ok);
    assert.match((await send({ ...request, op: "connectionPreview" })).error, /Unknown connection/);
  } finally {
    await stop();
  }
});

test("sqlite mixed numeric and text values survive preview, import and copied code", async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  try {
    const setup = await send(execute([
      'local({',
      '  db <- DBI::dbConnect(RSQLite::SQLite(), "items.sqlite")',
      '  on.exit(DBI::dbDisconnect(db))',
      '  DBI::dbExecute(db, "CREATE TABLE ambiguous(id INTEGER)")',
      '  DBI::dbExecute(db, "INSERT INTO ambiguous VALUES(1),(2),(\'sku-01\'),(zeroblob(3))")',
      '  DBI::dbExecute(db, "CREATE TABLE money(id INTEGER, amount REAL)")',
      '  DBI::dbExecute(db, "INSERT INTO money VALUES(42,1),(\'sku-01\',\'notNumeric\'),(43,3),(NULL,NULL)")',
      '  DBI::dbExecute(db, "INSERT INTO money VALUES(1,1.0000000000000002),(2,1.7976931348623157e308),(3,1e400),(4,-1e400)")',
      '  DBI::dbExecute(db, "CREATE TABLE embedded(label TEXT)")',
      '  DBI::dbExecute(db, "INSERT INTO embedded VALUES(\'a\'),(\'b\'),(\'abc\'||char(0)||\'def\')")',
      '})',
    ].join("\n")));
    if (!setup.ok && /there is no package called .RSQLite./.test(setup.error || "")) {
      return t.skip("optional RSQLite package unavailable");
    }
    assert.ok(setup.ok, setup.error);
    const opened = await send({ op: "connectionOpen", path: "items.sqlite" });
    assert.ok(opened.ok, opened.error);
    const request = { connection: 1, table: "money", name: "items" };
    const preview = await send({ ...request, op: "connectionPreview" });
    assert.ok(preview.ok, preview.error);
    const expected = [["42", "1.0"], ["sku-01", "notNumeric"], ["43", "3.0"], [null, null],
      ["1", "1.0000000000000002"], ["2", "1.7976931348623157e+308"], ["3", "Inf"], ["4", "-Inf"]];
    assert.deepEqual(preview.connectionPreview.rows, expected);
    assert.deepEqual(preview.connectionPreview.textColumns, ["id", "amount"]);
    const imported = await send({ ...request, op: "connectionImport" });
    assert.ok(imported.ok, imported.error);
    assert.deepEqual((await send({ op: "table", name: "items" })).table.rows, expected);
    const copied = await send(execute("saved <- items; " + preview.connectionPreview.code +
      "; stopifnot(identical(items, saved), identical(as.numeric(items$amount[4:8]), c(NA_real_, 1 + .Machine$double.eps, .Machine$double.xmax, Inf, -Inf)))"));
    assert.ok(copied.ok, copied.error);
    // A BLOB after the first two records normally raises a driver warning
    // and is returned as zero. No path may publish this lossy conversion.
    // A TEXT cell with an embedded NUL is silently cut short by RSQLite.
    for (const table of ["ambiguous", "embedded"]) {
      const bad = { ...request, name: table, table };
      const sampled = await send({ ...bad, op: "connectionPreview", limit: 1 });
      assert.ok(sampled.ok, sampled.error);
      for (const op of ["connectionPreview", "connectionImport"]) {
        const rejected = await send({ ...bad, op });
        assert.equal(rejected.ok, false);
        assert.match(rejected.error, table === "embedded" ? /embedded NUL/ : /without loss/);
        assert.equal(rejected.connectionPreview, undefined);
        assert.equal(rejected.imported, undefined);
      }
      const refused = await send(execute(sampled.connectionPreview.code));
      assert.equal(refused.ok, false);
      if (table === "embedded") assert.match(refused.error, /embedded NUL/);
      assert.ok((await send(execute('stopifnot(!exists("' + table + '", inherits = FALSE))'))).ok);
    }
  } finally {
    await stop();
  }
});

test("sqlite keeps signed integers exact and rejects a changed schema before import", { timeout: 40000 }, async t => {
  const { open } = fixture(t);
  const { send, stop } = open();
  const values = ["42", null, "2147483648", "9007199254740993", "9223372036854775807",
    "-9223372036854775808", "-2147483648", "-9007199254740993", "0"];
  const write = sql => execute([
    'local({',
    '  db <- DBI::dbConnect(RSQLite::SQLite(), "ids.sqlite")',
    '  on.exit(DBI::dbDisconnect(db))',
    ...sql.map(statement => '  DBI::dbExecute(db, ' + JSON.stringify(statement) + ')'),
    '})',
  ].join("\n"));
  const connect = { op: "connectionOpen", path: "ids.sqlite" };
  const preview = { op: "connectionPreview", connection: 1, table: "ids", name: "records" };
  try {
    const setup = await send(write([
      'CREATE TABLE ids (counter INTEGER, "wide id" INTEGER)',
      'INSERT INTO ids VALUES ' + values.map((value, i) => "(" + (i + 1) + "," + (value ?? "NULL") + ")").join(","),
    ]));
    if (!setup.ok && /there is no package called .RSQLite./.test(setup.error || "")) {
      return t.skip("optional RSQLite package unavailable");
    }
    assert.ok(setup.ok, setup.error);
    const opened = await send(connect);
    assert.ok(opened.ok, opened.error);
    const full = await send(preview);
    assert.ok(full.ok, full.error);
    assert.deepEqual(full.connectionPreview.rows, values.map((value, i) => [String(i + 1), value]));
    assert.deepEqual(full.connectionPreview.textColumns, ["wide id"]);
    assert.deepEqual(full.connectionPreview.columns.map(column => column.type), ["integer", "character"]);
    const short = await send({ ...preview, limit: 1 });
    assert.ok(short.ok, short.error);
    assert.deepEqual(short.connectionPreview.rows, [["1", "42"]]);
    // The minimum signed 64-bit integer is outside the sample. A copied
    // expression must protect it too, without coercing the counter column.
    const copied = await send(execute(short.connectionPreview.code + "; saved <- records; rm(records)"));
    assert.ok(copied.ok, copied.error);
    const imported = await send({ ...preview, op: "connectionImport" });
    assert.ok(imported.ok, imported.error);
    assert.deepEqual(imported.importPreview.textColumns, ["wide id"]);
    assert.equal(imported.importPreview.code, full.connectionPreview.code);
    const inspected = await send(execute('stopifnot(identical(records, saved), is.integer(records[[1]]), is.character(records[[2]])); cat(jsonlite::toJSON(records[[2]], na = "null"))'));
    assert.ok(inspected.ok, inspected.error);
    assert.deepEqual(JSON.parse(inspected.output), values);
    const changed = await send(write(["ALTER TABLE ids ADD COLUMN extra TEXT"]));
    assert.ok(changed.ok, changed.error);
    const stale = await send({ ...preview, op: "connectionImport", replace: true });
    assert.equal(stale.ok, false);
    assert.equal(stale.errorCode, "connectionSchemaChanged");
    assert.equal(stale.imported, undefined);
    assert.equal(stale.objects, undefined);
    assert.ok((await send(execute("stopifnot(identical(records, saved))"))).ok);
    assert.match((await send(preview)).error, /Unknown connection/);
    const reopened = await send(connect);
    assert.ok(reopened.ok, reopened.error);
    const fresh = await send({ ...preview, connection: reopened.connection.id });
    assert.ok(fresh.ok, fresh.error);
    assert.equal(fresh.connectionPreview.columns[2].name, "extra");
  } finally {
    await stop();
  }
});

test("sqlite import checks the live catalog, size and destination before assigning", { timeout: 40000 }, t => {
  const { run } = fixture(t);
  const load = { op: "connectionImport", connection: 1, table: 'a"b', name: "净 额" };
  const [setup, opened, preview, clash, kept, blocked, unknown, injected, tooLong, tooBig, tooBigToPreview,
    replaced, assigned, closed, expired] = run(
    execute([
      'assign("净 额", 42); locked <- 1; lockBinding("locked", .GlobalEnv)',
      'local({',
      '  con <- DBI::dbConnect(RSQLite::SQLite(), "sales.sqlite")',
      '  on.exit(DBI::dbDisconnect(con))',
      '  DBI::dbWriteTable(con, \'a"b\', data.frame(id = 1:3, label = c("α", NA, "β")))',
      '  DBI::dbExecute(con, "CREATE TABLE huge AS SELECT zeroblob(9000000) AS payload")',
      '  DBI::dbWriteTable(con, "long", data.frame(id = seq_len(100001L)))',
      '})',
    ].join("\n")),
    { op: "connectionOpen", path: "sales.sqlite" },
    { ...load, op: "connectionPreview", limit: 1 },
    load,
    execute('cat(get("净 额"))'),
    { ...load, name: "locked", replace: true },
    { ...load, name: "missing", table: 'a"b; DROP TABLE huge' },
    { ...load, name: "injected", sql: "SELECT 42" },
    { ...load, table: "long", replace: true },
    { ...load, table: "huge", replace: true },
    { ...load, op: "connectionPreview", table: "huge", limit: 1 },
    { ...load, replace: true },
    execute('cat(nrow(get("净 额")), get("净 额")$label[[3L]], exists("con", inherits=FALSE), sep="|")'),
    { op: "connectionClose", connection: 1 },
    { ...load, name: "after" },
  );
  if (!setup.ok && /there is no package called .RSQLite./.test(setup.error || "")) {
    return t.skip("optional RSQLite package unavailable");
  }
  assert.ok(setup.ok, setup.error);
  assert.ok(opened.ok, opened.error);
  assert.ok(preview.ok, preview.error);
  assert.equal(preview.connectionPreview.sampled, 1);
  assert.equal(preview.connectionPreview.truncated, true);
  assert.match(preview.connectionPreview.code, /^base::assign\("净 额", local\(/);
  assert.doesNotMatch(preview.connectionPreview.code, /LIMIT/);
  assert.equal(clash.errorCode, "importObjectExists");
  assert.equal(kept.output, "42");
  assert.match(blocked.error, /Cannot replace this binding/);
  assert.match(unknown.error, /Unknown table/);
  assert.match(injected.error, /does not evaluate submitted code/);
  for (const refused of [tooLong, tooBig]) {
    assert.equal(refused.errorCode, "connectionImportLimit");
  }
  assert.match(tooBigToPreview.error, /preview exceeds 8 MiB/);
  for (const refused of [clash, blocked, unknown, injected, tooLong, tooBig, tooBigToPreview, expired]) {
    assert.equal(refused.ok, false);
    assert.equal(refused.imported, undefined);
    assert.equal(refused.objects, undefined);
    assert.equal(refused.connectionPreview, undefined);
  }
  assert.ok(replaced.ok, replaced.error);
  assert.equal(replaced.imported, "净 额");
  assert.equal(replaced.importPreview.rowCount, 3);
  assert.equal(replaced.importPreview.columnCount, 2);
  assert.equal(replaced.importPreview.code, preview.connectionPreview.code);
  assert.equal(replaced.importPreview.rows, undefined);
  assert.ok(replaced.objects.some(x => x.name === "净 额" && x.rows === 3));
  assert.equal(assigned.output, "3|β|FALSE");
  assert.ok(closed.ok, closed.error);
  assert.match(expired.error, /Unknown connection/);
});

test("Quarto chunk source returns one closed R chunk without running neighbors", { timeout: 40000 }, async t => {
  const { project, open } = fixture(t);
  const lineOf = (rows, text) => {
    const index = rows.indexOf(text);
    assert.notEqual(index, -1, text);
    return index + 1;
  };
  const lines = [
    "---",
    "title: 报告",
    "---",
    "",
    "散文 secret-markdown",
    "",
    "```{python}",
    'print("secret-py")',
    "```",
    "",
    "```{r}",
    "demo <- 1",
    "```",
    "",
    "```{r setup, echo=FALSE}",
    "#| label: keep",
    'keep <- "净 额"',
    "```",
    "",
    "  ```{r}",
    "  indented <- 3",
    "  ```",
    "",
    "```{r broken}",
    "bad <- {",
    "```",
    "",
    '```{r, engine="python"}',
    'print("secret-engine")',
    "```",
    "",
    "```{r, child='notes.R'}",
    "```",
    "",
    "```{R}",
    "not_r <- 1",
    "```",
    "",
    "尾部 `r secret-inline`",
  ];
  const keepOpen = lineOf(lines, "```{r setup, echo=FALSE}");
  const keepBody = lineOf(lines, 'keep <- "净 额"');
  const keepClose = keepBody + 1;
  assert.equal(lines[keepClose - 1], "```");
  const bulk = "y <- 1" + "x".repeat(60);
  lines.push("```{r bulk}");
  const bulkBody = lines.length + 1;
  for (let i = 0; i < 4500; i++) lines.push(bulk);
  lines.push("```");
  const source = lines.join("\n") + "\n";
  writeFileSync(join(project, "analysis.qmd"), source);
  writeFileSync(join(project, "notes.R"), 'writeLines("ran-child", "ran-child.txt")\nsecret-child <- 1\n');
  writeFileSync(join(project, "open.qmd"), "```{r}\npartial <- 1\nsecret-open\n");
  writeFileSync(join(project, "Upper.Qmd"), "```{r}\nupper <- 2\n```\n");
  writeFileSync(join(project, "bom.qmd"), Buffer.concat([
    Buffer.from([0xef, 0xbb, 0xbf]),
    Buffer.from("```{r}\nbom <- 1\n```\n", "utf8"),
  ]));
  writeFileSync(join(project, "empty.qmd"), "");
  writeFileSync(join(project, "bad.qmd"), Buffer.from([0xff, 0xfe, 0xfd]));
  writeFileSync(join(project, "huge.qmd"), Buffer.alloc(1024 * 1024 + 1, 0x61));
  writeFileSync(join(project, "script.R"), "secret-script <- 1\n");
  writeFileSync(join(project, "real.qmd"), "```{r}\nsecret-link <- 1\n```\n");
  symlinkSync(join(project, "real.qmd"), join(project, "alias.qmd"));
  writeFileSync(join(dirname(project), "secret.qmd"), "```{r}\nsecret-out <- 1\n```\n");

  const session = open();
  const seen = [];
  const send = async request => {
    const reply = await session.send(request);
    seen.push(reply);
    return reply;
  };
  const chunk = (path, line, extra = {}) => send({ op: "chunkSource", path, line, ...extra });
  try {
    const moved = await send(execute("setwd(tempdir()); cat('moved')"));
    assert.equal(moved.ok, true, moved.error);
    assert.equal(moved.output, "moved");

    const keep = await chunk("analysis.qmd", keepBody);
    assert.equal(keep.ok, true, keep.error);
    assert.equal(keep.output, "");
    assert.equal(keep.log, "");
    assert.equal(keep.objects, undefined);
    assert.deepEqual(keep.chunkSource, {
      found: true,
      path: "analysis.qmd",
      engine: "r",
      runnable: true,
      closed: true,
      line: keepOpen,
      endLine: keepClose,
      label: "setup",
      code: '#| label: keep\nkeep <- "净 额"',
    });
    const fromFence = await chunk("analysis.qmd", keepOpen);
    const fromClose = await chunk("analysis.qmd", keepClose);
    assert.deepEqual(fromFence.chunkSource, keep.chunkSource);
    assert.deepEqual(fromClose.chunkSource, keep.chunkSource);

    const demo = await chunk("analysis.qmd", lineOf(lines, "demo <- 1"));
    assert.equal(demo.ok, true, demo.error);
    assert.equal(demo.chunkSource.label, undefined);
    assert.equal(demo.chunkSource.code, "demo <- 1");
    assert.equal(demo.chunkSource.runnable, true);
    const indented = await chunk("analysis.qmd", lineOf(lines, "  indented <- 3"));
    assert.equal(indented.chunkSource.code, "  indented <- 3");
    const broken = await chunk("analysis.qmd", lineOf(lines, "bad <- {"));
    assert.equal(broken.ok, true, broken.error);
    assert.equal(broken.chunkSource.code, "bad <- {");
    assert.equal(broken.chunkSource.label, "broken");

    const python = await chunk("analysis.qmd", lineOf(lines, 'print("secret-py")'));
    assert.equal(python.ok, true, python.error);
    assert.equal(python.chunkSource.engine, "python");
    assert.equal(python.chunkSource.runnable, false);
    assert.equal(python.chunkSource.closed, true);
    assert.equal(python.chunkSource.code, undefined);
    const prose = await chunk("analysis.qmd", lineOf(lines, "散文 secret-markdown"));
    assert.deepEqual(prose.chunkSource, { found: false, path: "analysis.qmd" });
    const inline = await chunk("analysis.qmd", lineOf(lines, "尾部 `r secret-inline`"));
    assert.equal(inline.chunkSource.found, false);
    const otherEngine = await chunk("analysis.qmd", lineOf(lines, 'print("secret-engine")'));
    assert.equal(otherEngine.chunkSource.engine, "r");
    assert.equal(otherEngine.chunkSource.runnable, false);
    assert.equal(otherEngine.chunkSource.code, undefined);
    const child = await chunk("analysis.qmd", lineOf(lines, "```{r, child='notes.R'}"));
    assert.equal(child.chunkSource.runnable, false);
    assert.equal(child.chunkSource.closed, true);
    assert.equal(child.chunkSource.code, undefined);
    assert.equal(child.chunkSource.label, undefined);
    const upperEngine = await chunk("analysis.qmd", lineOf(lines, "not_r <- 1"));
    assert.equal(upperEngine.chunkSource.engine, "R");
    assert.equal(upperEngine.chunkSource.runnable, false);
    assert.equal(upperEngine.chunkSource.code, undefined);
    const bulky = await chunk("analysis.qmd", bulkBody);
    assert.equal(bulky.ok, true, bulky.error);
    assert.equal(bulky.chunkSource.label, "bulk");
    assert.equal(bulky.chunkSource.runnable, false);
    assert.equal(bulky.chunkSource.truncated, true);
    assert.equal(bulky.chunkSource.closed, true);
    assert.equal(bulky.chunkSource.code, undefined);

    const named = await chunk("Upper.Qmd", 2);
    assert.equal(named.chunkSource.code, "upper <- 2");
    assert.equal(named.chunkSource.path, "Upper.Qmd");
    const bom = await chunk("bom.qmd", 2);
    assert.equal(bom.chunkSource.code, "bom <- 1");
    assert.equal(bom.chunkSource.line, 1);
    const empty = await chunk("empty.qmd", 1);
    assert.deepEqual(empty.chunkSource, { found: false, path: "empty.qmd" });
    const unclosed = await chunk("open.qmd", 2);
    assert.equal(unclosed.ok, true, unclosed.error);
    assert.equal(unclosed.chunkSource.closed, false);
    assert.equal(unclosed.chunkSource.runnable, false);
    assert.equal(unclosed.chunkSource.code, undefined);

    const rejected = [
      [await chunk("analysis.qmd", keepBody, { code: "created <- 1" }), /does not evaluate submitted code/],
      [await chunk("analysis.qmd", keepBody, { run: true }), /does not evaluate submitted code/],
      [await chunk("analysis.qmd", keepBody, { render: true }), /does not evaluate submitted code/],
      [await chunk("analysis.qmd", 0), /Invalid chunk line/],
      [await chunk("analysis.qmd", "2"), /Invalid index or page size/],
      [await chunk("../secret.qmd", 1), /regular R Markdown or Quarto file inside the project/],
      [await chunk("alias.qmd", 1), /regular R Markdown or Quarto file inside the project/],
      [await chunk("script.R", 1), /regular R Markdown or Quarto file inside the project/],
      [await chunk("huge.qmd", 1), /exceeds 1 MiB/],
      [await chunk("bad.qmd", 1), /not valid UTF-8/],
      [await chunk("analysis.qmd", keepBody, { environment: "package:base" }), /package environment/],
      [await chunk("analysis.qmd", keepBody, { objectPath: [1] }), /object path/],
    ];
    for (const [reply, pattern] of rejected) {
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
      assert.equal(reply.chunkSource, undefined);
      assert.ok(reply.error.length < 200, reply.error);
    }

    const quiet = await send(execute(
      'present <- function(name) exists(name, envir = globalenv(), inherits = FALSE); cat(present("demo"), present("keep"), present("not_r"), present("partial"), present("upper"), present("bom"), present("created"), present("indented"), present("bad"), present("secret-child"), sep="|")',
    ));
    assert.equal(quiet.ok, true, quiet.error);
    assert.equal(quiet.output, "FALSE|FALSE|FALSE|FALSE|FALSE|FALSE|FALSE|FALSE|FALSE|FALSE");
    const ran = await send(execute(keep.chunkSource.code));
    assert.equal(ran.ok, true, ran.error);
    const shown = await send(execute('present <- function(name) exists(name, envir = globalenv(), inherits = FALSE); cat(keep, present("demo"), present("not_r"), present("indented"), sep="|")'));
    assert.equal(shown.ok, true, shown.error);
    assert.equal(shown.output, "净 额|FALSE|FALSE|FALSE");
    assert.equal(readFileSync(join(project, "analysis.qmd"), "utf8"), source);
    assert.equal(existsSync(join(project, "ran-child.txt")), false);
    assert.equal(readFileSync(join(project, "notes.R"), "utf8"), 'writeLines("ran-child", "ran-child.txt")\nsecret-child <- 1\n');

    const forbidden = [
      "secret-markdown", "secret-py", "secret-engine", "secret-child", "secret-out",
      "secret-link", "secret-inline", "secret-open", "secret-script", "not_r",
      "partial <-", "y <- 1", "ran-child",
    ];
    const leaked = JSON.stringify([seen, session.stderr()]);
    for (const secret of forbidden) assert.equal(leaked.includes(secret), false, secret);
  } finally {
    await session.stop();
  }
});

test("dedicated document executions use their own directory without redirecting lookups", { timeout: 40000 }, t => {
  const { project, run } = fixture(t);
  for (const dir of ["analysis A", "analysis B"]) {
    mkdirSync(join(project, dir));
    writeFileSync(join(project, dir, "report.qmd"), "```{r}\nlocal_value <- 1\n```\n");
    writeFileSync(join(project, dir, "value.txt"), dir + "\n");
  }
  writeFileSync(join(project, "analysis B/report.Rmd"), "");
  writeFileSync(join(project, "analysis B/report.ipynb"), "{}");
  const invalid = ["../outside.qmd", "analysis A/value.txt", "/abs/report.qmd", "analysis B/missing.qmd"];
  if (process.platform !== "win32") {
    symlinkSync(join(project, "analysis A/report.qmd"), join(project, "link.qmd"));
    invalid.push("link.qmd");
  }
  const execute = chunkPath => ({ op: "execute", chunkPath, code: 'cat(readLines("value.txt"))' });
  const [first, lookup, second, markdown, notebook, ...rejected] = run(
    execute("analysis A/report.qmd"),
    { op: "chunkSource", path: "analysis B/report.qmd", line: 2 },
    execute("analysis B/report.qmd"),
    execute("analysis B/report.Rmd"),
    execute("analysis B/report.ipynb"),
    ...invalid.map(chunkPath => ({ op: "execute", chunkPath, code: 'stop("must not execute")' })),
  );
  for (const item of [first, lookup, second, markdown, notebook]) assert.ok(item.ok, item.error);
  assert.equal(first.output.trim(), "analysis A");
  assert.equal(lookup.chunkSource.code, "local_value <- 1");
  for (const item of [second, markdown, notebook]) assert.equal(item.output.trim(), "analysis B");
  for (const item of rejected) {
    assert.equal(item.ok, false);
    assert.match(item.error, /Expected a document inside the project/);
  }
});

test("chunk lookup skips Markdown examples, YAML and short closing fences", { timeout: 40000 }, t => {
  const { project, run } = fixture(t);
  const path = "examples.qmd";
  const rows = [
    "---", "title: |", "  ```{r}", "  yaml <- 1", "  ```", "---",
    "````markdown", "```{r}", "example <- 1", "```", "````",
    "~~~text", "```{r}", "tilde <- 1", "```", "~~~",
    "```markdown", "    ```", "```{r}", "nested <- 1", "```",
    "<!--", "```{r}", "comment <- 1", "```", "-->",
    '<PRE class="source">', "```{r}", "pre <- 1", "```", "</pre>",
    "    ```{r}", "    indented <- 1", "    ```",
    "```{r}", "#| child: notes.Rmd", "child <- 1", "```",
    "````{r valid}", "keep <- 42", "`````",
    "````{r partial}", "partial <- 1", "```",
  ];
  writeFileSync(join(project, path), rows.join("\r\n"));
  const at = text => rows.indexOf(text) + 1;
  const [above, partial, ...excluded] = run(
    { op: "chunksAbove", path, line: rows.length + 1 },
    { op: "chunkSource", path, line: at("partial <- 1") },
    ...["  yaml <- 1", "example <- 1", "tilde <- 1", "nested <- 1", "comment <- 1",
      "pre <- 1", "    indented <- 1", "child <- 1"]
      .map(text => ({ op: "chunkSource", path, line: at(text) })),
  );
  for (const reply of [partial, ...excluded]) {
    assert.ok(reply.ok, reply.error);
    assert.equal(reply.chunkSource.code, undefined);
  }
  assert.equal(partial.chunkSource.closed, false);
  assert.deepEqual(above.chunksAbove.chunks, [
    { line: at("````{r valid}"), endLine: at("`````"), label: "valid", code: "keep <- 42" },
  ]);
});

test("chunk lookup skips inline HTML comments and quoted YAML overrides, with explicit eval opt-in", { timeout: 40000 }, t => {
  const { project, run } = fixture(t);
  const path = "comments.qmd";
  const rows = [
    "Intro <!--", "```{r}", "commented <- 1", "```", "-->",
    "<!--x--> <!--", "```{r}", "again <- 2", "```", "--> <!-- next",
    "```{r}", "third <- 3", "```", "-->",
    "```{r}", '#| "engine": python', "quoted <- 4", "```",
    "```{r}", "#| 'child': notes.Rmd", "child <- 5", "```",
    "<pre><!--", "-->", "```{r}", "hidden <- 1", "```", "</pre>",
    "```{r, 'engine'='python'}", "override <- 1", "```",
    '```{r, `child`="other.Rmd"}', "link <- 1", "```",
    "```{r}", "#| {engine: python}", "flow <- 1", "```",
    "```{r}", '#| {echo: false, "child": notes.Rmd}', "include <- 1", "```",
    "```{r}", '#| engine = "python"', "python <- 1", "```",
    "```{r}", '#| `child` = "other.Rmd"', "nested <- 1", "```",
    "```{r manual, eval=FALSE}", "manual <- 6", "```",
    "```{r}", "#| eval: false", "disabled <- 7", "```",
    "```{r}", "#| {eval: false}", "flowOff <- 2", "```",
    '```{r, "eval"=FALSE}', "quotedOff <- 3", "```",
    "```{r}", "#| echo = FALSE, eval = FALSE", "inlineOff <- 4", "```",
    "```{r active}", "keep <- 8", "```",
  ];
  writeFileSync(join(project, path), rows.join("\n"));
  const at = text => rows.indexOf(text) + 1;
  const [above, manual, disabled, flowOff, quotedOff, inlineOff, ...excluded] = run(
    { op: "chunksAbove", path, line: rows.length + 1 },
    ...["manual <- 6", "disabled <- 7", "flowOff <- 2", "quotedOff <- 3",
      "inlineOff <- 4", "commented <- 1", "again <- 2", "third <- 3", "quoted <- 4", "child <- 5",
      "hidden <- 1", "override <- 1", "link <- 1", "flow <- 1",
      "include <- 1", "python <- 1", "nested <- 1"]
      .map(text => ({ op: "chunkSource", path, line: at(text) })),
  );
  for (const reply of excluded) {
    assert.ok(reply.ok, reply.error);
    assert.equal(reply.chunkSource.code, undefined);
  }
  assert.equal(manual.chunkSource.code, "manual <- 6");
  assert.equal(disabled.chunkSource.code, "#| eval: false\ndisabled <- 7");
  assert.equal(flowOff.chunkSource.code, "#| {eval: false}\nflowOff <- 2");
  assert.equal(quotedOff.chunkSource.code, "quotedOff <- 3");
  assert.equal(inlineOff.chunkSource.code, "#| echo = FALSE, eval = FALSE\ninlineOff <- 4");
  assert.deepEqual(above.chunksAbove.chunks, [
    { line: at("```{r active}"), endLine: rows.length, label: "active", code: "keep <- 8" },
  ]);
});

test("chunks above require a single literal true for explicit eval options", { timeout: 40000 }, t => {
  const { project, run } = fixture(t);
  const path = "evaluation.qmd";
  const blocks = [
    ["```{r}", "#| eval:", "#|   false", "multi <- 1"],
    ["```{r}", "#| eval: !!bool false", "tagged <- 2"],
    ["```{r, eval=(FALSE)}", "expression <- 3"],
    ["```{r}", "#| eval: !expr FALSE", "knitr <- 4"],
    ["```{r, eval=TRUE && FALSE}", "computed <- 5"],
    ["```{r, eval=TRUE}", "#| eval: false", "duplicate <- 6"],
    ["```{r}", "#| {eval: false, eval: true}", "flow <- 7"],
    ["```{r, eval=TRUE, echo=FALSE}", "plain <- 8"],
    ["```{r}", "#| {echo: false, eval: true}", "mapped <- 9"],
    ["```{r}", "eval <- FALSE", "ordinary <- 10"],
  ];
  const rows = blocks.flatMap(block => [...block, "```"]);
  writeFileSync(join(project, path), rows.join("\n"));
  const [above, ...current] = run(
    { op: "chunksAbove", path, line: rows.length + 1 },
    ...blocks.map(block => ({ op: "chunkSource", path, line: rows.indexOf(block.at(-1)) + 1 })),
  );
  const bodies = blocks.map(block => block.slice(1).join("\n"));
  assert.deepEqual(current.map(reply => reply.chunkSource.code), bodies);
  assert.deepEqual(above.chunksAbove.chunks.map(item => item.code), bodies.slice(-3));
});

test("chunks above the cursor are returned and not run", { timeout: 40000 }, async t => {
  const { project, open } = fixture(t);
  const nth = (rows, text, n) => {
    let seen = 0;
    for (let i = 0; i < rows.length; i++) {
      if (rows[i] === text && ++seen === n) return i + 1;
    }
    assert.fail(`${text} #${n}`);
  };
  const lines = [
    "---",
    "title: 报告",
    "---",
    "",
    "散文 secret-markdown",
    "",
    "```{python}",
    'print("secret-py")',
    "```",
    "",
    "```{r}",
    "demo <- 1",
    "```",
    "",
    "```{r setup, echo=FALSE}",
    "#| label: keep",
    'keep <- "净 额"',
    "```",
    "",
    "```{r}",
    "```",
    "",
    "```{r later}",
    "later <- 4",
    "```",
    "",
    '```{r, engine="python"}',
    'print("secret-engine")',
    "```",
    "",
    "```{r, child='notes.R'}",
    "```",
    "",
    "```{r broken}",
    "bad <- {",
    "```",
    "",
    "尾部 `r secret-inline`",
  ];
  const demoOpen = nth(lines, "```{r}", 1);
  const demoClose = nth(lines, "demo <- 1", 1) + 1;
  const setupOpen = nth(lines, "```{r setup, echo=FALSE}", 1);
  const setupClose = nth(lines, 'keep <- "净 额"', 1) + 1;
  const emptyOpen = nth(lines, "```{r}", 2);
  const emptyClose = emptyOpen + 1;
  const laterOpen = nth(lines, "```{r later}", 1);
  const laterBody = nth(lines, "later <- 4", 1);
  const laterClose = laterBody + 1;
  const brokenOpen = nth(lines, "```{r broken}", 1);
  const brokenClose = nth(lines, "bad <- {", 1) + 1;
  const tail = nth(lines, "尾部 `r secret-inline`", 1);
  assert.equal(lines[demoClose - 1], "```");
  assert.equal(lines[setupClose - 1], "```");
  assert.equal(lines[emptyClose - 1], "```");
  assert.equal(lines[laterClose - 1], "```");
  assert.equal(lines[brokenClose - 1], "```");
  assert.equal(lines[demoClose], "");
  const source = lines.join("\n") + "\n";
  writeFileSync(join(project, "analysis.qmd"), source);
  writeFileSync(join(project, "notes.R"), 'writeLines("ran-child", "ran-child.txt")\nsecret-child <- 1\n');
  writeFileSync(join(dirname(project), "secret.qmd"), "```{r}\nsecret-out <- 1\n```\n");
  writeFileSync(join(project, "real.qmd"), "```{r}\nsecret-link <- 1\n```\n");
  symlinkSync(join(project, "real.qmd"), join(project, "alias.qmd"));

  const demoChunk = { line: demoOpen, endLine: demoClose, code: "demo <- 1" };
  const setupChunk = {
    line: setupOpen,
    endLine: setupClose,
    code: '#| label: keep\nkeep <- "净 额"',
    label: "setup",
  };
  const emptyChunk = { line: emptyOpen, endLine: emptyClose, code: "" };
  const laterChunk = { line: laterOpen, endLine: laterClose, code: "later <- 4", label: "later" };
  const brokenChunk = { line: brokenOpen, endLine: brokenClose, code: "bad <- {", label: "broken" };

  const session = open();
  const seen = [];
  const send = async request => {
    const reply = await session.send(request);
    seen.push(reply);
    return reply;
  };
  const above = (line, extra = {}) => send({ op: "chunksAbove", path: "analysis.qmd", line, ...extra });
  try {
    const moved = await send(execute("setwd(tempdir()); cat('moved')"));
    assert.equal(moved.ok, true, moved.error);
    assert.equal(moved.output, "moved");

    const inside = await above(laterBody);
    assert.equal(inside.ok, true, inside.error);
    assert.equal(inside.output, "");
    assert.equal(inside.log, "");
    assert.equal(inside.objects, undefined);
    assert.deepEqual(inside.chunksAbove, {
      path: "analysis.qmd",
      line: laterBody,
      chunks: [demoChunk, setupChunk, emptyChunk],
    });
    assert.equal(JSON.stringify(inside.chunksAbove).includes("later <- 4"), false);
    assert.equal(JSON.stringify(inside.chunksAbove).includes("bad <- {"), false);

    const onOpen = await above(laterOpen);
    const onClose = await above(laterClose);
    assert.deepEqual(onOpen.chunksAbove.chunks, inside.chunksAbove.chunks);
    assert.deepEqual(onClose.chunksAbove.chunks, inside.chunksAbove.chunks);

    const afterDemo = await above(demoClose + 1);
    assert.deepEqual(afterDemo.chunksAbove.chunks, [demoChunk]);
    const onDemoFence = await above(demoClose);
    assert.deepEqual(onDemoFence.chunksAbove.chunks, []);
    const inPython = await above(nth(lines, 'print("secret-py")', 1));
    assert.deepEqual(inPython.chunksAbove.chunks, []);

    const atTail = await above(tail);
    assert.equal(atTail.ok, true, atTail.error);
    assert.deepEqual(atTail.chunksAbove.chunks, [
      demoChunk, setupChunk, emptyChunk, laterChunk, brokenChunk,
    ]);
    assert.equal(JSON.stringify(atTail.chunksAbove).includes("secret-engine"), false);
    assert.equal(JSON.stringify(atTail.chunksAbove).includes("notes.R"), false);

    const rejected = [
      [await above(laterBody, { code: "created <- 1" }), /does not evaluate submitted code/],
      [await above(laterBody, { run: true }), /does not evaluate submitted code/],
      [await above(laterBody, { render: true }), /does not evaluate submitted code/],
      [await above(laterBody, { knit: true }), /does not evaluate submitted code/],
      [await above(0), /Invalid chunk line/],
      [await above("2"), /Invalid index or page size/],
      [await send({ op: "chunksAbove", path: "../secret.qmd", line: 1 }), /regular R Markdown or Quarto file inside the project/],
      [await send({ op: "chunksAbove", path: "alias.qmd", line: 1 }), /regular R Markdown or Quarto file inside the project/],
      [await above(laterBody, { environment: "package:base" }), /package environment/],
      [await above(laterBody, { objectPath: [1] }), /object path/],
    ];
    for (const [reply, pattern] of rejected) {
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
      assert.equal(reply.chunksAbove, undefined);
      assert.ok(reply.error.length < 200, reply.error);
    }

    const quiet = await send(execute(
      'present <- function(name) exists(name, envir = globalenv(), inherits = FALSE); cat(present("demo"), present("keep"), present("later"), present("bad"), present("secret-child"), sep="|")',
    ));
    assert.equal(quiet.ok, true, quiet.error);
    assert.equal(quiet.output, "FALSE|FALSE|FALSE|FALSE|FALSE");
    assert.equal(readFileSync(join(project, "analysis.qmd"), "utf8"), source);
    assert.equal(existsSync(join(project, "ran-child.txt")), false);
    assert.equal(readFileSync(join(project, "notes.R"), "utf8"), 'writeLines("ran-child", "ran-child.txt")\nsecret-child <- 1\n');

    const forbidden = [
      "secret-markdown", "secret-py", "secret-engine", "secret-child", "secret-out",
      "secret-link", "secret-inline", "ran-child",
    ];
    const leaked = JSON.stringify([seen, session.stderr()]);
    for (const secret of forbidden) assert.equal(leaked.includes(secret), false, secret);
  } finally {
    await session.stop();
  }
});

test("project file reports the selected encoding and does not restore or run scripts", { timeout: 180000 }, t => {
  const { run, project } = fixture(t);
  const selected = join(project, "project.Rproj");
  const source = [
    "Version: 1.0",
    "RestoreWorkspace: Yes",
    "SaveWorkspace: Default",
    "AlwaysSaveHistory: No",
    "DisableExecuteRprofile: No",
    "NumSpacesForTab: 8",
    "",
    "# comment does not split the record",
    "Encoding: UTF-8",
    "Label: 净额",
  ].join("\n") + "\n";
  writeFileSync(join(project, "other.Rproj"), "Encoding: latin1\nRestoreWorkspace: Yes\n");
  writeFileSync(selected, source);
  writeFileSync(join(project, ".Rprofile"), 'profile_ran <- TRUE\nwriteLines("ran", "profile-ran.txt")\n');
  const rdata = join(project, ".RData");
  const saved = spawnSync("Rscript", ["--vanilla", "-e",
    `keep <- "secret-keep"; save(keep, file=${JSON.stringify(rdata)})`],
  { encoding: "utf8", timeout: 30000 });
  assert.equal(saved.status, 0, saved.stderr);
  const field = (report, name, line) => report.fields.find(item => item.name === name && item.line === line);
  const untouched = () => {
    assert.equal(existsSync(join(project, "profile-ran.txt")), false);
    assert.equal(readFileSync(join(project, ".Rprofile"), "utf8"), 'profile_ran <- TRUE\nwriteLines("ran", "profile-ran.txt")\n');
  };

  const [start, again, state, ...rejected] = run(
    { op: "start" },
    { op: "projectFile" },
    execute('cat(getOption("encoding"), exists("keep", inherits=FALSE), exists("profile_ran", inherits=FALSE), sep="|")'),
    { op: "projectFile", code: 'keep <- "secret-keep"' },
    { op: "projectFile", restore: true },
    { op: "projectFile", run: true },
    { op: "projectFile", render: true },
    { op: "projectFile", objectPath: [1] },
    { op: "projectFile", environment: "package:base" },
  );
  assert.equal(start.ok, true, start.error);
  assert.equal(start.log, "");
  assert.equal(again.ok, true, again.error);
  assert.deepEqual(again.project, start.project);
  const report = start.project;
  assert.equal(report.file, "project.Rproj");
  assert.deepEqual(report.others, ["other.Rproj"]);
  assert.equal(report.encoding, "UTF-8");
  assert.equal(report.encodingLine, 9);
  assert.equal(report.encodingApplied, true);
  assert.equal(report.problem, "");
  assert.equal(report.line, 0);
  assert.equal(report.workspaceRestore, "none");
  assert.equal(report.runsProjectScripts, false);
  assert.equal(report.adopted, 1);
  assert.equal(field(report, "Encoding", 9).status, "adopted");
  assert.equal(field(report, "Encoding", 9).value, "UTF-8");
  assert.deepEqual(field(report, "RestoreWorkspace", 2),
    { name: "RestoreWorkspace", value: "Yes", line: 2, status: "ignored" });
  assert.deepEqual(field(report, "NumSpacesForTab", 6),
    { name: "NumSpacesForTab", value: "8", line: 6, status: "ignored" });
  assert.deepEqual(field(report, "DisableExecuteRprofile", 5),
    { name: "DisableExecuteRprofile", value: "No", line: 5, status: "ignored" });
  assert.deepEqual(field(report, "Label", 10),
    { name: "Label", value: "净额", line: 10, status: "ignored" });
  assert.equal(report.fields.filter(item => item.status === "ignored").length, report.ignored);
  assert.equal(state.output.replaceAll("\r\n", "\n").trim(), "UTF-8|FALSE|FALSE");
  const refused = /does not restore the workspace or run project scripts/;
  for (const reply of rejected.slice(0, 4)) {
    assert.equal(reply.ok, false, reply.error);
    assert.match(reply.error, refused);
    assert.equal(reply.project, undefined);
  }
  assert.match(rejected[4].error, /object path/);
  assert.match(rejected[5].error, /package environment/);
  untouched();
  assert.equal(readFileSync(selected, "utf8"), source);

  // A comment cannot split a record or start an Encoding entry. The last
  // field in the first record wins, with its original physical line number.
  const commented = "\uFEFFEncoding: invalid\r\n# Encoding: latin1\r\nEncoding: UTF-8\r\n\r\nEncoding: invalid\r\n";
  writeFileSync(selected, commented);
  const [duplicate, duplicateState] = run({ op: "start" }, execute('cat(getOption("encoding"))'));
  assert.equal(duplicate.ok, true, duplicate.error);
  assert.equal(duplicate.log, "");
  assert.equal(duplicate.project.encodingLine, 3);
  assert.equal(duplicate.project.encodingApplied, true);
  assert.deepEqual(duplicate.project.fields, [
    { name: "Encoding", value: "UTF-8", line: 3, status: "adopted" },
    { name: "Encoding", value: "invalid", line: 5, status: "ignored" },
  ]);
  assert.equal(duplicateState.output.trim(), "UTF-8");
  assert.equal(readFileSync(selected, "utf8"), commented);
  untouched();

  writeFileSync(selected, "Encoding:\n\nEncoding: UTF-8\n");
  const [blocked, blockedState] = run(
    { op: "start" },
    execute('cat(getOption("encoding"), exists("keep", inherits=FALSE), exists("profile_ran", inherits=FALSE), sep="|")'),
  );
  assert.equal(blocked.ok, true, blocked.error);
  assert.equal(blocked.project.file, "project.Rproj");
  assert.equal(blocked.project.encoding, "");
  assert.equal(blocked.project.encodingLine, 1);
  assert.equal(blocked.project.encodingApplied, false);
  assert.equal(blocked.project.problem, "encoding");
  assert.equal(blocked.project.line, 1);
  assert.equal(blocked.project.workspaceRestore, "none");
  assert.equal(blocked.project.runsProjectScripts, false);
  assert.deepEqual(field(blocked.project, "Encoding", 1),
    { name: "Encoding", value: "", line: 1, status: "corrupt" });
  assert.deepEqual(field(blocked.project, "Encoding", 3),
    { name: "Encoding", value: "UTF-8", line: 3, status: "ignored" });
  assert.equal(blockedState.output.replaceAll("\r\n", "\n").trim(), "native.enc|FALSE|FALSE");
  untouched();

  writeFileSync(selected, "Encoding: UTF-8 # tail\nLabel: 净额\n");
  const [damaged, damagedState] = run(
    { op: "projectFile" },
    execute('cat(getOption("encoding"))'),
  );
  assert.equal(damaged.ok, true, damaged.error);
  assert.equal(damaged.project.file, "project.Rproj");
  assert.deepEqual(damaged.project.others, ["other.Rproj"]);
  assert.equal(damaged.project.encoding, "UTF-8 # tail");
  assert.equal(damaged.project.encodingLine, 1);
  assert.equal(damaged.project.encodingApplied, false);
  assert.equal(damaged.project.problem, "encoding");
  assert.equal(damaged.project.line, 1);
  assert.equal(field(damaged.project, "Encoding", 1).status, "corrupt");
  assert.equal(damaged.project.encoding === "latin1", false);
  assert.equal(damagedState.output.replaceAll("\r\n", "\n").trim(), "native.enc");
  untouched();

  writeFileSync(selected, "Encoding: UTF-8\nprivate-value not a field\n");
  const [malformed, malformedState] = run(
    { op: "start" },
    execute('cat(getOption("encoding"), exists("keep", inherits=FALSE), sep="|")'),
  );
  assert.equal(malformed.ok, true, malformed.error);
  assert.match(malformed.log, /Malformed \.Rproj field on line 2/);
  assert.doesNotMatch(JSON.stringify(malformed), /private-value/);
  assert.equal(malformed.project.problem, "malformed");
  assert.equal(malformed.project.line, 2);
  assert.equal(malformed.project.encodingApplied, false);
  assert.equal(malformed.project.encoding, undefined);
  assert.equal(malformed.project.runsProjectScripts, false);
  assert.equal(malformedState.output.replaceAll("\r\n", "\n").trim(), "native.enc|FALSE");
  untouched();

  writeFileSync(selected, Buffer.concat([
    Buffer.from("Encoding: UTF-8\n"),
    Buffer.from([0xff]),
    Buffer.from("\n"),
  ]));
  const [bytes] = run({ op: "projectFile" });
  assert.equal(bytes.ok, true, bytes.error);
  assert.equal(bytes.project.problem, "malformed");
  assert.equal(bytes.project.line, 2);
  assert.equal(bytes.project.encodingApplied, false);
  assert.equal(bytes.project.file, "project.Rproj");
  untouched();

  writeFileSync(selected, "Encoding: UTF-8\nLabel: private-label\0tail\n");
  const [binary] = run({ op: "start" });
  assert.equal(binary.ok, true, binary.error);
  assert.equal(binary.project.problem, "malformed");
  assert.equal(binary.project.line, 2);
  assert.equal(binary.project.encodingApplied, false);
  assert.deepEqual(binary.project.fields, []);
  assert.equal(JSON.stringify(binary).includes("private-label"), false);
  untouched();

  writeFileSync(selected, Buffer.concat([
    Buffer.from("Encoding: UTF-8\n"),
    Buffer.alloc(projectBytes(), 0x41),
  ]));
  const [huge, hugeState] = run(
    { op: "projectFile" },
    execute('cat(getOption("encoding"))'),
  );
  assert.equal(huge.ok, true, huge.error);
  assert.equal(huge.project.problem, "too_large");
  assert.equal(huge.project.encodingApplied, false);
  assert.equal(huge.project.fields.length, 0);
  assert.equal(JSON.stringify(huge.project).includes("AAAA"), false);
  assert.equal(hugeState.output.replaceAll("\r\n", "\n").trim(), "native.enc");
  untouched();

  rmSync(selected);
  mkdirSync(selected);
  const [directory, directoryState] = run(
    { op: "projectFile" },
    execute('cat(getOption("encoding"), exists("keep", inherits=FALSE), sep="|")'),
  );
  assert.equal(directory.ok, true, directory.error);
  assert.equal(directory.project.problem, "not_file");
  assert.equal(directory.project.file, "project.Rproj");
  assert.deepEqual(directory.project.others, ["other.Rproj"]);
  assert.equal(directory.project.encodingApplied, false);
  assert.equal(directory.project.encoding, undefined);
  assert.equal(directory.project.runsProjectScripts, false);
  assert.equal(directoryState.output.replaceAll("\r\n", "\n").trim(), "native.enc|FALSE");
  untouched();
});

test("project file records indent and history without loading either history or the workspace", { timeout: 120000 }, t => {
  const { run, project, diagnostics } = fixture(t);
  const selected = join(project, "project.Rproj");
  const source = [
    "Version: 1.0",
    "RestoreWorkspace: Yes",
    "SaveWorkspace: Default",
    "AlwaysSaveHistory: No",
    "DisableExecuteRprofile: No",
    "UseSpacesForTab: Yes",
    "NumSpacesForTab: 8",
    "Encoding: UTF-8",
    "Label: 净额",
    "",
    "UseSpacesForTab: No",
    "NumSpacesForTab: 2",
    "AlwaysSaveHistory: Yes",
    "RestoreWorkspace: No",
    "Encoding: latin1",
  ].join("\n") + "\n";
  const historyText = 'secret_hist <- "secret-history-token"\n';
  const history = join(project, ".Rhistory");
  const outside = join(dirname(project), "secret-history.txt");
  const decoy = join(dirname(project), `${basename(dirname(project))}.Rproj`);
  writeFileSync(selected, source);
  writeFileSync(join(project, "other.Rproj"), [
    "UseSpacesForTab: No",
    "NumSpacesForTab: 2",
    "AlwaysSaveHistory: Yes",
    "RestoreWorkspace: No",
    "Label: secret-other-indent",
  ].join("\n") + "\n");
  writeFileSync(decoy, "NumSpacesForTab: 2\nLabel: secret-setwd-indent\nAlwaysSaveHistory: Yes\n");
  writeFileSync(history, historyText);
  writeFileSync(outside, "secret-history-link\n");
  writeFileSync(join(project, ".Rprofile"), 'secret_profile <- TRUE\nwriteLines("ran", "profile-ran.txt")\n');
  const rdata = join(project, ".RData");
  const saved = spawnSync("Rscript", ["--vanilla", "-e",
    `keep <- "secret-keep"; save(keep, file=${JSON.stringify(rdata)})`],
  { encoding: "utf8", timeout: 30000 });
  assert.equal(saved.status, 0, saved.stderr);
  const field = (report, name, line) => report.fields.find(item => item.name === name && item.line === line);
  const secretsStayOut = () => {
    const text = diagnostics.join("\n");
    assert.equal(existsSync(join(project, "profile-ran.txt")), false);
    assert.equal(readFileSync(outside, "utf8"), "secret-history-link\n");
    for (const secret of ["secret-history-token", "secret-history-link", "secret-other-indent", "secret-setwd-indent"]) {
      assert.equal(text.includes(secret), false, secret);
    }
  };

  const [start, again, state, moved, still, ...rejected] = run(
    { op: "start" },
    { op: "projectFile" },
    execute('cat(paste(getOption("encoding"), exists("keep", inherits=FALSE), exists("secret_profile", inherits=FALSE), exists("secret_hist", inherits=FALSE), is.null(getOption("useSpacesForTab")), is.null(getOption("numSpacesForTab")), sep="|"))'),
    execute(`setwd(${JSON.stringify(dirname(project))}); cat("moved")`),
    { op: "projectFile" },
    { op: "projectFile", history: true },
    { op: "projectFile", indent: true },
    { op: "projectFile", loadHistory: true },
    { op: "projectFile", saveHistory: true },
  );
  assert.equal(start.ok, true, start.error);
  assert.equal(start.log, "");
  assert.equal(again.ok, true, again.error);
  assert.deepEqual(again.project, start.project);
  const report = start.project;
  assert.equal(report.file, "project.Rproj");
  assert.deepEqual(report.others, ["other.Rproj"]);
  assert.equal(report.encoding, "UTF-8");
  assert.equal(report.encodingLine, 8);
  assert.equal(report.encodingApplied, true);
  assert.equal(report.adopted, 1);
  assert.equal(report.workspaceRestore, "none");
  assert.equal(report.runsProjectScripts, false);
  assert.equal(report.indent.applied, false);
  assert.equal(report.indent.useSpaces, true);
  assert.equal(report.indent.useSpacesLine, 6);
  assert.equal(report.indent.spaces, 8);
  assert.equal(report.indent.spacesLine, 7);
  assert.equal(report.indent.useSpacesProblem, undefined);
  assert.equal(report.indent.spacesProblem, undefined);
  assert.equal(report.history.applied, false);
  assert.equal(report.history.save, "no");
  assert.equal(report.history.line, 4);
  assert.equal(report.history.problem, undefined);
  assert.equal(report.restore.applied, "none");
  assert.equal(report.restore.requested, "yes");
  assert.equal(report.restore.line, 2);
  assert.equal(report.restore.problem, undefined);
  assert.equal(field(report, "Encoding", 8).status, "adopted");
  assert.equal(field(report, "Encoding", 15).status, "ignored");
  assert.deepEqual(field(report, "UseSpacesForTab", 6),
    { name: "UseSpacesForTab", value: "Yes", line: 6, status: "ignored" });
  assert.deepEqual(field(report, "UseSpacesForTab", 11),
    { name: "UseSpacesForTab", value: "No", line: 11, status: "ignored" });
  assert.deepEqual(field(report, "NumSpacesForTab", 7),
    { name: "NumSpacesForTab", value: "8", line: 7, status: "ignored" });
  assert.deepEqual(field(report, "AlwaysSaveHistory", 4),
    { name: "AlwaysSaveHistory", value: "No", line: 4, status: "ignored" });
  assert.deepEqual(field(report, "RestoreWorkspace", 2),
    { name: "RestoreWorkspace", value: "Yes", line: 2, status: "ignored" });
  assert.equal(state.output.replaceAll("\r\n", "\n").trim(), "UTF-8|FALSE|FALSE|FALSE|TRUE|TRUE");
  assert.equal(moved.output.replaceAll("\r\n", "\n").trim(), "moved");
  assert.deepEqual(still.project, start.project);
  const refused = /does not restore the workspace or run project scripts/;
  for (const reply of rejected) {
    assert.equal(reply.ok, false, reply.error);
    assert.match(reply.error, refused);
    assert.equal(reply.project, undefined);
  }
  const leaked = JSON.stringify([start, again, state, moved, still, ...rejected]);
  for (const secret of ["secret-history-token", "secret-history-link", "secret-other-indent", "secret-setwd-indent", "secret-keep"]) {
    assert.equal(leaked.includes(secret), false, secret);
  }
  assert.equal(readFileSync(selected, "utf8"), source);
  assert.equal(readFileSync(history, "utf8"), historyText);
  secretsStayOut();

  writeFileSync(selected, [
    "Encoding: UTF-8",
    "UseSpacesForTab: Maybe",
    "NumSpacesForTab: 0",
    "AlwaysSaveHistory: Sometimes",
    "RestoreWorkspace: Sure",
    "",
    "UseSpacesForTab: Yes",
    "NumSpacesForTab: 4",
    "AlwaysSaveHistory: Yes",
    "RestoreWorkspace: Yes",
  ].join("\n") + "\n");
  const [blocked, blockedState] = run(
    { op: "start" },
    execute('cat(paste(getOption("encoding"), exists("keep", inherits=FALSE), exists("secret_hist", inherits=FALSE), sep="|"))'),
  );
  assert.equal(blocked.ok, true, blocked.error);
  assert.equal(blocked.project.encoding, "UTF-8");
  assert.equal(blocked.project.encodingApplied, true);
  assert.equal(blocked.project.workspaceRestore, "none");
  assert.equal(blocked.project.runsProjectScripts, false);
  assert.equal(blocked.project.indent.applied, false);
  assert.equal(blocked.project.indent.useSpaces, undefined);
  assert.equal(blocked.project.indent.useSpacesProblem, "invalid");
  assert.equal(blocked.project.indent.useSpacesLine, 2);
  assert.equal(blocked.project.indent.spaces, undefined);
  assert.equal(blocked.project.indent.spacesProblem, "invalid");
  assert.equal(blocked.project.indent.spacesLine, 3);
  assert.equal(blocked.project.history.applied, false);
  assert.equal(blocked.project.history.save, undefined);
  assert.equal(blocked.project.history.problem, "invalid");
  assert.equal(blocked.project.history.line, 4);
  assert.equal(blocked.project.restore.applied, "none");
  assert.equal(blocked.project.restore.requested, undefined);
  assert.equal(blocked.project.restore.problem, "invalid");
  assert.equal(blocked.project.restore.line, 5);
  assert.equal(JSON.stringify(blocked.project.indent).includes("Maybe"), false);
  assert.equal(JSON.stringify(blocked.project.history).includes("Sometimes"), false);
  assert.equal(JSON.stringify(blocked.project.restore).includes("Sure"), false);
  assert.equal(JSON.stringify(blocked.project.indent).includes("\"spaces\":4"), false);
  assert.equal(blockedState.output.replaceAll("\r\n", "\n").trim(), "UTF-8|FALSE|FALSE");
  assert.equal(readFileSync(history, "utf8"), historyText);
  secretsStayOut();

  rmSync(history);
  symlinkSync(outside, history);
  writeFileSync(selected, [
    "NumSpacesForTab: 8",
    "NumSpacesForTab: 4",
    "UseSpacesForTab: No",
    "UseSpacesForTab: Yes",
    "AlwaysSaveHistory: No",
    "AlwaysSaveHistory: Yes",
    "RestoreWorkspace: Yes",
    "RestoreWorkspace: No",
    "Encoding: UTF-8",
  ].join("\n") + "\n");
  const [last, lastState] = run(
    { op: "start" },
    execute('cat(paste(getOption("encoding"), exists("keep", inherits=FALSE), exists("secret_hist", inherits=FALSE), sep="|"))'),
  );
  assert.equal(last.ok, true, last.error);
  assert.equal(last.project.indent.applied, false);
  assert.equal(last.project.indent.useSpaces, true);
  assert.equal(last.project.indent.useSpacesLine, 4);
  assert.equal(last.project.indent.spaces, 4);
  assert.equal(last.project.indent.spacesLine, 2);
  assert.equal(last.project.history.applied, false);
  assert.equal(last.project.history.save, "yes");
  assert.equal(last.project.history.line, 6);
  assert.equal(last.project.restore.applied, "none");
  assert.equal(last.project.restore.requested, "no");
  assert.equal(last.project.restore.line, 8);
  assert.equal(last.project.workspaceRestore, "none");
  assert.equal(last.project.encodingApplied, true);
  assert.equal(lastState.output.replaceAll("\r\n", "\n").trim(), "UTF-8|FALSE|FALSE");
  assert.equal(lstatSync(history).isSymbolicLink(), true);
  assert.equal(readlinkSync(history), outside);
  assert.equal(readFileSync(outside, "utf8"), "secret-history-link\n");
  const lastDump = JSON.stringify([last, lastState]);
  assert.equal(lastDump.includes("secret-history-link"), false);
  assert.equal(lastDump.includes("secret-history-token"), false);
  secretsStayOut();
});

test("render engine reports format and tool without rendering", { timeout: 40000 }, async t => {
  const { project, output, open } = fixture(t);
  const bin = join(project, "bin");
  const emptyBin = join(project, "empty-bin");
  const bare = join(project, "empty-lib");
  const lib = join(project, "stub-lib", "rmarkdown");
  mkdirSync(bin);
  mkdirSync(emptyBin);
  mkdirSync(bare);
  mkdirSync(join(lib, "R"), { recursive: true });
  writeFileSync(join(lib, "DESCRIPTION"), [
    "Package: rmarkdown",
    "Version: 0.0.1",
    "Title: secret-desc",
    "Description: Stub package for the render engine probe.",
    "License: MIT",
  ].join("\n") + "\n");
  writeFileSync(join(lib, "NAMESPACE"), "export()\n");
  writeFileSync(join(lib, "R", "zzz.R"), [
    ".onLoad <- function(libname, pkgname) {",
    '  writeLines("ran", "rmarkdown-loaded.txt")',
    "}",
    "",
  ].join("\n"));
  const quartoFile = process.platform === "win32" ? "quarto.cmd" : "quarto";
  writeFileSync(join(bin, quartoFile), process.platform === "win32"
    ? "@echo off\r\necho secret-quarto-bin> \"%~dp0..\\quarto-ran.txt\"\r\n"
    : "#!/bin/sh\nprintf '%s\\n' secret-quarto-bin > \"$(dirname \"$0\")/../quarto-ran.txt\"\n");
  chmodSync(join(bin, quartoFile), 0o755);
  const analysis = [
    "---",
    "title: \"净额\"",
    "format: html # secret-format",
    "---",
    "",
    "散文 secret-markdown",
    "",
    "```{r setup}",
    'keep <- "净 额"',
    'writeLines("ran", "ran-render.txt")',
    "```",
    "",
  ].join("\n");
  const report = [
    "---",
    "output:",
    "  pdf_document:",
    "    toc: secret-option",
    "format: html",
    "---",
    "",
    "```{r}",
    "demo <- 1",
    "```",
    "",
  ].join("\n");
  writeFileSync(join(project, "analysis.qmd"), analysis);
  writeFileSync(join(project, "report.Rmd"), report);
  writeFileSync(join(project, "nested.qmd"), [
    "---",
    "format:",
    "  pdf:",
    "    toc: secret-option",
    "output: html_document",
    "---",
    "",
  ].join("\n"));
  writeFileSync(join(project, "fallback.qmd"), "---\noutput: html_document\n---\n");
  writeFileSync(join(project, "odd.qmd"), "---\nformat: ../secret-path\n---\n");
  writeFileSync(join(project, "open-yaml.qmd"), "---\nformat: html\nsecret-open-yaml\n");
  writeFileSync(join(project, "plain.qmd"), "```{r}\nplain <- 1\n```\n");
  writeFileSync(join(project, "Upper.Qmd"), "---\nformat: docx\n---\n");
  writeFileSync(join(project, "script.R"), "secret-script <- 1\n");
  writeFileSync(join(dirname(project), "secret.qmd"), "---\nformat: html\n---\nsecret-out\n");
  writeFileSync(join(project, "real.qmd"), "---\nformat: html\n---\nsecret-link\n");
  symlinkSync(join(project, "real.qmd"), join(project, "alias.qmd"));
  writeFileSync(join(project, "huge.qmd"), Buffer.alloc(1024 * 1024 + 1, 0x61));
  const stub = join(project, "stub-lib");
  const session = open();
  const seen = [];
  const send = async request => {
    const reply = await session.send(request);
    seen.push(reply);
    return reply;
  };
  const engine = (path, extra = {}) => send({ op: "renderEngine", path, ...extra });
  const hideTools = () => send(execute(
    `Sys.setenv(PATH = ${JSON.stringify(emptyBin)}); .libPaths(${JSON.stringify(bare)}, include.site = FALSE); cat("hidden")`,
  ));
  const showQuarto = () => send(execute(
    `Sys.setenv(PATH = ${JSON.stringify([bin, emptyBin].join(delimiter))}); cat("quarto")`,
  ));
  const showRmarkdown = () => send(execute(
    `Sys.setenv(PATH = ${JSON.stringify(emptyBin)}); .libPaths(c(${JSON.stringify(stub)}, ${JSON.stringify(bare)}), include.site = FALSE); cat("rmarkdown")`,
  ));
  const showBoth = () => send(execute(
    `Sys.setenv(PATH = ${JSON.stringify([bin, emptyBin].join(delimiter))}); cat("both")`,
  ));
  try {
    const rejected = [
      [await engine("analysis.qmd", { code: "created <- 1" }), /does not render or evaluate submitted code/],
      [await engine("analysis.qmd", { run: true }), /does not render or evaluate submitted code/],
      [await engine("analysis.qmd", { render: true }), /does not render or evaluate submitted code/],
      [await engine("analysis.qmd", { knit: true }), /does not render or evaluate submitted code/],
      [await engine("analysis.qmd", { eval: true }), /does not render or evaluate submitted code/],
      [await engine("../secret.qmd"), /regular R Markdown or Quarto file inside the project/],
      [await engine("alias.qmd"), /regular R Markdown or Quarto file inside the project/],
      [await engine("script.R"), /regular R Markdown or Quarto file inside the project/],
      [await engine("huge.qmd"), /exceeds 1 MiB/],
      [await engine("analysis.qmd", { objectPath: [1] }), /object path/],
      [await engine("analysis.qmd", { environment: "package:base" }), /package environment/],
    ];
    for (const [reply, pattern] of rejected) {
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
      assert.equal(reply.renderEngine, undefined);
      assert.ok(reply.error.length < 200, reply.error);
    }
    assert.equal(existsSync(join(project, "ran-render.txt")), false);
    assert.equal(existsSync(join(project, "quarto-ran.txt")), false);

    const hidden = await hideTools();
    assert.equal(hidden.ok, true, hidden.error);
    assert.equal(hidden.output, "hidden");
    const missingQmd = await engine("analysis.qmd");
    assert.equal(missingQmd.ok, true, missingQmd.error);
    assert.equal(missingQmd.output, "");
    assert.equal(missingQmd.objects, undefined);
    assert.deepEqual(missingQmd.renderEngine, {
      path: "analysis.qmd",
      format: "html",
      engine: "",
      quarto: false,
      rmarkdown: false,
      missing: "Install Quarto to render this document",
    });
    const missingRmd = await engine("report.Rmd");
    assert.deepEqual(missingRmd.renderEngine, {
      path: "report.Rmd",
      format: "pdf",
      engine: "",
      quarto: false,
      rmarkdown: false,
      missing: "Install the rmarkdown package or Quarto",
    });
    const nested = await engine("nested.qmd");
    assert.equal(nested.renderEngine.format, "pdf");
    assert.equal(nested.renderEngine.engine, "");
    const fallback = await engine("fallback.qmd");
    assert.equal(fallback.renderEngine.format, "html");
    assert.equal(fallback.renderEngine.missing, "Install Quarto to render this document");
    const odd = await engine("odd.qmd");
    assert.equal(odd.renderEngine.format, "");
    assert.equal(odd.renderEngine.engine, "");
    const openYaml = await engine("open-yaml.qmd");
    assert.equal(openYaml.renderEngine.format, "");
    const plain = await engine("plain.qmd");
    assert.equal(plain.renderEngine.format, "");
    assert.equal(plain.renderEngine.path, "plain.qmd");

    const quartoOnly = await showQuarto();
    assert.equal(quartoOnly.output, "quarto");
    const qmdQuarto = await engine("analysis.qmd", { format: "secret-request" });
    assert.equal(qmdQuarto.ok, true, qmdQuarto.error);
    assert.deepEqual(qmdQuarto.renderEngine, {
      path: "analysis.qmd",
      format: "html",
      engine: "quarto",
      quarto: true,
      rmarkdown: false,
    });
    const rmdQuarto = await engine("report.Rmd");
    assert.equal(rmdQuarto.renderEngine.engine, "quarto");
    assert.equal(rmdQuarto.renderEngine.format, "pdf");
    assert.equal(rmdQuarto.renderEngine.rmarkdown, false);
    assert.equal(rmdQuarto.renderEngine.missing, undefined);
    const upper = await engine("Upper.Qmd");
    assert.deepEqual(upper.renderEngine, {
      path: "Upper.Qmd",
      format: "docx",
      engine: "quarto",
      quarto: true,
      rmarkdown: false,
    });
    assert.equal(existsSync(join(project, "quarto-ran.txt")), false);

    const rmarkdownOnly = await showRmarkdown();
    assert.equal(rmarkdownOnly.output, "rmarkdown");
    const qmdIgnored = await engine("analysis.qmd");
    assert.equal(qmdIgnored.renderEngine.engine, "");
    assert.equal(qmdIgnored.renderEngine.quarto, false);
    assert.equal(qmdIgnored.renderEngine.rmarkdown, true);
    assert.equal(qmdIgnored.renderEngine.format, "html");
    assert.equal(qmdIgnored.renderEngine.missing, "Install Quarto to render this document");
    const rmdNative = await engine("report.Rmd");
    assert.deepEqual(rmdNative.renderEngine, {
      path: "report.Rmd",
      format: "pdf",
      engine: "rmarkdown",
      quarto: false,
      rmarkdown: true,
    });
    assert.equal(existsSync(join(project, "rmarkdown-loaded.txt")), false);

    const both = await showBoth();
    assert.equal(both.output, "both");
    const qmdPreferred = await engine("nested.qmd");
    assert.equal(qmdPreferred.renderEngine.engine, "quarto");
    assert.equal(qmdPreferred.renderEngine.format, "pdf");
    assert.equal(qmdPreferred.renderEngine.quarto, true);
    assert.equal(qmdPreferred.renderEngine.rmarkdown, true);
    const rmdPreferred = await engine("report.Rmd");
    assert.equal(rmdPreferred.renderEngine.engine, "rmarkdown");
    assert.equal(rmdPreferred.renderEngine.format, "pdf");
    assert.equal(rmdPreferred.renderEngine.quarto, true);

    const moved = await send(execute("setwd(tempdir()); cat('moved')"));
    assert.equal(moved.ok, true, moved.error);
    assert.equal(moved.output, "moved");
    const still = await engine("analysis.qmd");
    assert.equal(still.renderEngine.path, "analysis.qmd");
    assert.equal(still.renderEngine.format, "html");
    assert.equal(still.renderEngine.engine, "quarto");
    const quiet = await send(execute(
      'present <- function(name) exists(name, envir = globalenv(), inherits = FALSE); cat(present("keep"), present("demo"), present("plain"), present("created"), sep = "|")',
    ));
    assert.equal(quiet.ok, true, quiet.error);
    assert.equal(quiet.output.replaceAll("\r\n", "\n").trim(), "FALSE|FALSE|FALSE|FALSE");
    assert.equal(readFileSync(join(project, "analysis.qmd"), "utf8"), analysis);
    assert.equal(readFileSync(join(project, "report.Rmd"), "utf8"), report);
    assert.equal(existsSync(join(project, "ran-render.txt")), false);
    assert.equal(existsSync(join(project, "quarto-ran.txt")), false);
    assert.equal(existsSync(join(project, "rmarkdown-loaded.txt")), false);
    assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);

    const forbidden = [
      "secret-format", "secret-markdown", "secret-option", "secret-path", "secret-open-yaml",
      "secret-request", "secret-desc", "secret-quarto-bin", "secret-script", "secret-out",
      "secret-link", "净 额", "keep <-", "demo <-", "plain <-", "ran-render", "quarto-ran",
      "rmarkdown-loaded",
    ];
    const leaked = JSON.stringify([seen, session.stderr()]);
    for (const secret of forbidden) assert.equal(leaked.includes(secret), false, secret);
  } finally {
    await session.stop();
  }
});

test("render error names the closed chunk in a knit log without rendering", { timeout: 40000 }, async t => {
  const { project, output, open, env } = fixture(t);
  const lineOf = (rows, text) => {
    const index = rows.indexOf(text);
    assert.notEqual(index, -1, text);
    return index + 1;
  };
  const lines = [
    "---",
    "title: 报告",
    "---",
    "",
    "散文 secret-markdown",
    "",
    "```{python}",
    'print("secret-py")',
    "```",
    "",
    "```{r setup, echo=FALSE}",
    "#| label: keep",
    'keep <- "净 额"',
    "secret-render-body",
    "```",
    "",
    "```{r}",
    "demo <- 1",
    "```",
    "",
    "```{r open}",
    "partial <- 1",
  ];
  const source = lines.join("\n") + "\n";
  const setupOpen = lineOf(lines, "```{r setup, echo=FALSE}");
  const setupBody = lineOf(lines, 'keep <- "净 额"');
  const setupLast = lineOf(lines, "secret-render-body");
  const setupClose = setupLast + 1;
  assert.equal(lines[setupClose - 1], "```");
  const pythonBody = lineOf(lines, 'print("secret-py")');
  assert.equal(lines[pythonBody - 2], "```{python}");
  assert.equal(lines[pythonBody], "```");
  const prose = lineOf(lines, "散文 secret-markdown");
  const demoBody = lineOf(lines, "demo <- 1");
  const demoOpen = demoBody - 1;
  const demoClose = demoBody + 1;
  assert.equal(lines[demoOpen - 1], "```{r}");
  assert.equal(lines[demoClose - 1], "```");
  const openFence = lineOf(lines, "```{r open}");
  const openBody = lineOf(lines, "partial <- 1");
  assert.equal(openBody, lines.length);
  writeFileSync(join(project, "analysis.qmd"), source);
  writeFileSync(join(project, "decoy.qmd"), "```{r decoy-label}\nsecret-decoy\n```\n");
  writeFileSync(join(project, "notes.R"), 'writeLines("ran-child", "notes-ran.txt")\nsecret-child <- 1\n');
  writeFileSync(join(project, "script.R"), 'writeLines("ran", "script-ran.txt")\nsecret-script <- 1\n');
  writeFileSync(join(project, ".Rprofile"), 'writeLines("ran", "profile-ran.txt")\n');
  writeFileSync(join(dirname(project), "secret.qmd"), "```{r}\nsecret-outside\n```\n");
  writeFileSync(join(project, "real.qmd"), "```{r}\nsecret-link\n```\n");
  symlinkSync(join(project, "real.qmd"), join(project, "alias.qmd"));
  const quitting = (path, start, end, extra = "") =>
    `Quitting from ${path}:${start}-${end}${extra}\n`;
  const knitLog = [
    quitting("../secret.qmd", 1, 3),
    quitting("script.R", 1, 2),
    `${"x".repeat(5000)}Quitting from decoy.qmd:1-2`,
    quitting("analysis.qmd", setupOpen, setupClose, " [decoy]"),
    "secret-log-tail",
    'source("notes.R")',
    'keep <- "净 额"',
    "",
  ].join("\n");
  writeFileSync(join(project, "knit-error.txt"), knitLog);
  writeFileSync(join(project, "interior-error.txt"), quitting("analysis.qmd", setupBody, setupLast));
  writeFileSync(join(project, "python-error.txt"), quitting("analysis.qmd", pythonBody, pythonBody));
  writeFileSync(join(project, "prose-error.txt"), quitting("analysis.qmd", prose, prose));
  writeFileSync(join(project, "demo-error.txt"), quitting("analysis.qmd", demoBody, demoBody));
  writeFileSync(join(project, "open-error.txt"), quitting("analysis.qmd", openBody, openBody));
  writeFileSync(join(project, "absolute-error.txt"),
    quitting(realpathSync(join(project, "analysis.qmd")), setupOpen, setupClose));
  writeFileSync(join(project, "reversed-error.txt"), quitting("analysis.qmd", setupClose, setupOpen));
  writeFileSync(join(project, "script-error.txt"), quitting("script.R", 1, 2));
  writeFileSync(join(project, "empty-error.txt"), "");
  writeFileSync(join(project, "alias-doc-error.txt"), quitting("alias.qmd", 1, 3));
  writeFileSync(join(project, "real-error.txt"), quitting("analysis.qmd", setupOpen, setupClose));
  symlinkSync(join(project, "real-error.txt"), join(project, "alias-error.txt"));
  writeFileSync(join(dirname(project), "secret-log.txt"), `secret-outside-log\n${quitting("analysis.qmd", 1, 1)}`);
  writeFileSync(join(project, "huge.qmd"), Buffer.alloc(1024 * 1024 + 1, 0x61));
  writeFileSync(join(project, "huge-error.txt"), quitting("huge.qmd", 1, 1));
  writeFileSync(join(project, "bad-error.txt"), Buffer.from([0xff, 0xfe, 0xfd]));
  writeFileSync(join(project, "bad.qmd"), Buffer.from([0xff, 0xfe, 0xfd]));
  writeFileSync(join(project, "bad-doc-error.txt"), quitting("bad.qmd", 1, 1));
  writeFileSync(join(project, "rejected-error.txt"),
    `secret-rejected\n${quitting("analysis.qmd", setupOpen, setupClose)}`);
  const bin = join(dirname(project), "bin");
  mkdirSync(bin);
  const quartoRan = join(project, "quarto-ran.txt");
  writeFileSync(join(bin, "quarto"), `#!/bin/sh\necho ran > ${JSON.stringify(quartoRan)}\n`);
  chmodSync(join(bin, "quarto"), 0o755);
  env.PATH = `${bin}${delimiter}${env.PATH ?? ""}`;

  const session = open();
  const seen = [];
  const send = async request => {
    const reply = await session.send(request);
    seen.push(reply);
    return reply;
  };
  const locate = (path, extra = {}) => send({ op: "renderError", path, format: "pdf", ...extra });
  try {
    const moved = await send(execute("setwd(tempdir()); cat('moved')"));
    assert.equal(moved.ok, true, moved.error);
    assert.equal(moved.output, "moved");

    const located = await locate("knit-error.txt");
    assert.equal(located.ok, true, located.error);
    assert.equal(located.output, "");
    assert.equal(located.log, "");
    assert.equal(located.objects, undefined);
    assert.deepEqual(located.renderError, {
      found: true,
      path: "analysis.qmd",
      line: setupOpen,
      endLine: setupClose,
      inChunk: true,
      engine: "r",
      chunkLine: setupOpen,
      chunkEnd: setupClose,
      closed: true,
      label: "setup",
    });
    assert.equal(located.renderError.code, undefined);
    assert.equal(located.renderError.runnable, undefined);

    const interior = await locate("interior-error.txt");
    assert.equal(interior.ok, true, interior.error);
    assert.deepEqual(interior.renderError, {
      found: true,
      path: "analysis.qmd",
      line: setupBody,
      endLine: setupLast,
      inChunk: true,
      engine: "r",
      chunkLine: setupOpen,
      chunkEnd: setupClose,
      closed: true,
      label: "setup",
    });

    const python = await locate("python-error.txt");
    assert.equal(python.ok, true, python.error);
    assert.deepEqual(python.renderError, {
      found: true,
      path: "analysis.qmd",
      line: pythonBody,
      endLine: pythonBody,
      inChunk: true,
      engine: "python",
      chunkLine: pythonBody - 1,
      chunkEnd: pythonBody + 1,
      closed: true,
    });
    assert.equal(python.renderError.label, undefined);
    assert.equal(python.renderError.code, undefined);

    const proseReply = await locate("prose-error.txt");
    assert.deepEqual(proseReply.renderError, {
      found: true,
      path: "analysis.qmd",
      line: prose,
      endLine: prose,
      inChunk: false,
    });

    const demo = await locate("demo-error.txt");
    assert.equal(demo.ok, true, demo.error);
    assert.deepEqual(demo.renderError, {
      found: true,
      path: "analysis.qmd",
      line: demoBody,
      endLine: demoBody,
      inChunk: true,
      engine: "r",
      chunkLine: demoOpen,
      chunkEnd: demoClose,
      closed: true,
    });
    assert.equal(demo.renderError.label, undefined);
    assert.equal(demo.renderError.code, undefined);

    const unclosed = await locate("open-error.txt");
    assert.equal(unclosed.ok, true, unclosed.error);
    assert.deepEqual(unclosed.renderError, {
      found: true,
      path: "analysis.qmd",
      line: openBody,
      endLine: openBody,
      inChunk: true,
      engine: "r",
      chunkLine: openFence,
      chunkEnd: openBody,
      closed: false,
      label: "open",
    });
    assert.equal(unclosed.renderError.code, undefined);

    const absolute = await locate("absolute-error.txt");
    assert.equal(absolute.ok, true, absolute.error);
    assert.deepEqual(absolute.renderError, located.renderError);

    const reversed = await locate("reversed-error.txt");
    assert.equal(reversed.ok, true, reversed.error);
    assert.deepEqual(reversed.renderError, { found: false });
    const scriptOnly = await locate("script-error.txt");
    assert.deepEqual(scriptOnly.renderError, { found: false });
    const empty = await locate("empty-error.txt");
    assert.deepEqual(empty.renderError, { found: false });
    const aliasDoc = await locate("alias-doc-error.txt");
    assert.deepEqual(aliasDoc.renderError, { found: false });

    const rejected = [
      [await locate("alias-error.txt"), /regular file inside the project/],
      [await locate("../secret-log.txt"), /regular file inside the project/],
      [await locate("missing-error.txt"), /regular file inside the project/],
      [await locate("huge-error.txt"), /exceeds 1 MiB/],
      [await locate("bad-error.txt"), /Log is not valid UTF-8/],
      [await locate("bad-doc-error.txt"), /Document is not valid UTF-8/],
      [await locate("knit-error.txt", { code: "created <- 1" }), /does not render or evaluate submitted code/],
      [await locate("knit-error.txt", { run: true }), /does not render or evaluate submitted code/],
      [await locate("knit-error.txt", { render: true }), /does not render or evaluate submitted code/],
      [await locate("knit-error.txt", { knit: true }), /does not render or evaluate submitted code/],
      [await locate("knit-error.txt", { eval: true }), /does not render or evaluate submitted code/],
      [await locate("knit-error.txt", { objectPath: [1] }), /object path/],
      [await locate("knit-error.txt", { environment: "package:base" }), /package environment/],
    ];
    for (const [reply, pattern] of rejected) {
      assert.equal(reply.ok, false, reply.error);
      assert.match(reply.error, pattern);
      assert.equal(reply.renderError, undefined);
      assert.ok(reply.error.length < 200, reply.error);
    }

    const quiet = await send(execute(
      'present <- function(name) exists(name, envir = globalenv(), inherits = FALSE); cat(present("keep"), present("demo"), present("partial"), present("created"), present("secret-child"), present("secret-script"), sep = "|")',
    ));
    assert.equal(quiet.ok, true, quiet.error);
    assert.equal(quiet.output, "FALSE|FALSE|FALSE|FALSE|FALSE|FALSE");
    const loaded = await send(execute(
      'cat(isNamespaceLoaded("knitr"), isNamespaceLoaded("rmarkdown"), sep = "|")',
    ));
    assert.equal(loaded.ok, true, loaded.error);
    assert.equal(loaded.output, "FALSE|FALSE");
    assert.equal(readFileSync(join(project, "analysis.qmd"), "utf8"), source);
    assert.equal(existsSync(quartoRan), false);
    assert.equal(existsSync(join(project, "profile-ran.txt")), false);
    assert.equal(existsSync(join(project, "notes-ran.txt")), false);
    assert.equal(existsSync(join(project, "script-ran.txt")), false);
    assert.equal(existsSync(join(project, "ran-child.txt")), false);
    assert.equal(readdirSync(project).some(name => /\.(pdf|html)$/.test(name)), false);
    assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);

    const forbidden = [
      "secret-markdown", "secret-py", "secret-render-body", "secret-decoy", "secret-log-tail",
      "secret-outside", "secret-outside-log", "secret-link", "secret-child", "secret-script",
      "secret-rejected", "decoy-label", "decoy", "净 额", "keep <-", "demo <-", "partial <-",
      "notes-ran", "script-ran", "profile-ran", "quarto-ran", "ran-child",
    ];
    const leaked = JSON.stringify([seen, session.stderr()]);
    for (const secret of forbidden) assert.equal(leaked.includes(secret), false, secret);
  } finally {
    await session.stop();
  }
});

function projectBytes() {
  return 256 * 1024;
}

async function settleJob(send, job) {
  const deadline = Date.now() + 10000;
  while (job.state === "running") {
    if (Date.now() >= deadline) throw new Error(`job ${job.id} still ${job.state}\n${job.log}`);
    await new Promise(resolve => setTimeout(resolve, 20));
    const reply = await send({ op: "jobStatus", job: job.id });
    assert.equal(reply.ok, true, reply.error);
    job = reply.job;
  }
  return job;
}

// The child process writes the percent. Poll that observable file, with a
// deadline, instead of sleeping until the script's own Sys.sleep ends.
async function waitJobProgress(send, id, expected) {
  const deadline = Date.now() + 8000;
  let job = { state: "running", log: "" };
  while (true) {
    if (Date.now() >= deadline) {
      throw new Error(`job ${id} progress ${job.progress} state ${job.state}\n${job.log}`);
    }
    const reply = await send({ op: "jobStatus", job: id });
    assert.equal(reply.ok, true, reply.error);
    job = reply.job;
    if (job.progress === expected && job.state === "running") return job;
    if (job.state !== "running") {
      throw new Error(`job ${id} ended ${job.state} before progress ${expected}\n${job.log}`);
    }
    await new Promise(resolve => setTimeout(resolve, 20));
  }
}

test("cmdSource reads bounded Run output without evaluating it or leaving the project", t => {
  const { run, project } = fixture(t);
  writePackage(project, "oilog", "0.0.1", { "answer.R": 'writeLines("ran", "source-ran")\n' });
  mkdirSync(join(project, "tests", "testthat"), { recursive: true });
  writeFileSync(join(project, "tests", "testthat", "test-score.R"), "stop('not a script')\n");
  writeFileSync(join(dirname(project), "outside.R"), "unsafe\n");
  symlinkSync(join(dirname(project), "outside.R"), join(project, "R", "linked.R"));
  const lines = [
    'Failure (test-score.R:5:3)',
    'R/answer.R:1:2',
    'R/linked.R:1:1',
    '../outside.R:4',
    'writeLines("secret", "log-ran")',
  ].join("\n");
  const wanted = { op: "cmdSource", logText: lines };
  const [result, tooLarge, both, wrongType, injected, absent, kept] = run(
    wanted,
    { op: "cmdSource", logText: "长".repeat(90000) },
    { ...wanted, path: "check.log" },
    { op: "cmdSource", logText: ["data"] },
    { ...wanted, code: 'writeLines("secret", "code-ran")' },
    { op: "cmdSource", logText: "" },
    execute('cat("package:oilog" %in% search())'),
  );
  assert.ok(result.ok, result.error);
  assert.deepEqual(result.cmdSource, { path: "", package: "", locations: [
    { path: "tests/testthat/test-score.R", line: 5, column: 3 },
    { path: "R/answer.R", line: 1, column: 2 },
  ] });
  assert.doesNotMatch(JSON.stringify(result), /secret|unsafe|source-ran/);
  assert.match(tooLarge.error, /256 KiB/);
  assert.match(both.error, /one log/);
  assert.match(injected.error, /does not evaluate/);
  for (const reply of [tooLarge, both, wrongType, injected, absent]) {
    assert.equal(reply.ok, false);
    assert.equal(reply.cmdSource, undefined);
  }
  assert.equal(kept.output, "FALSE");
  for (const marker of ["source-ran", "log-ran", "code-ran"]) assert.equal(existsSync(join(project, marker)), false);
});

test("cmdSource locates R CMD check lines without running R CMD", { timeout: 40000 }, t => {
  const { project, output, run, diagnostics } = fixture(t);
  // Package sources, the Quarto document, and .Rprofile create these if run.
  const markers = [
    "oiload-ran.txt", "test-ran.txt", "many-ran.txt", "notes-ran.txt", "hash-ran.txt",
    "only-ran.txt", "twin-ran.txt", "other-ran.txt", "note-ran.txt", "vignette-ran.txt",
    "profile-ran.txt", "package-profile-ran.txt", "cmd-ran.txt", "code-ran.txt",
    "huge-ran.txt", "link-ran.txt", "outside-ran.txt",
  ];
  let scratch = "";
  t.after(() => {
    if (!scratch) return;
    for (const name of markers) rmSync(join(scratch, name), { force: true });
    rmSync(join(scratch, "oiload.Rcheck"), { recursive: true, force: true });
  });
  const markerSource = name => `writeLines("ran", "${name}")\n`;
  const scoreBody = 'writeLines("ran", "oiload-ran.txt")\n# secret-body-token\nscore <- function(x) x + 1L\n';
  const qmd = [
    "---",
    "title: walk",
    "format: html",
    "---",
    "",
    "```{r}",
    "# secret-qmd-token",
    'writeLines("ran", "vignette-ran.txt")',
    "demo <- 1",
    "```",
    "",
  ].join("\n");
  for (const dir of [
    "oiload/R", "oiload/man", "oiload/tests/testthat", "oiload/vignettes", "oiload/src", "decoy/R", "plain",
  ]) mkdirSync(join(project, dir), { recursive: true });
  writeFileSync(join(project, "oiload", "DESCRIPTION"), [
    "Package: oiload",
    "Version: 0.0.1",
    "Title: Locate",
    "Description: Locate package.",
    "License: MIT",
    "",
  ].join("\n"));
  writeFileSync(join(project, ".Rprofile"), 'writeLines("profile", "profile-ran.txt")\nprofile_ran <- TRUE\n# secret-profile-token\n');
  writeFileSync(join(project, "oiload", ".Rprofile"), 'writeLines("profile", "package-profile-ran.txt")\n# secret-profile-token\n');
  const scorePath = join(project, "oiload", "R", "score.R");
  writeFileSync(scorePath, scoreBody);
  writeFileSync(join(project, "oiload", "R", "note.R"), markerSource("note-ran.txt"));
  writeFileSync(join(project, "oiload", "R", "notes.r"), markerSource("notes-ran.txt"));
  writeFileSync(join(project, "oiload", "R", "many.R"), markerSource("many-ran.txt"));
  writeFileSync(join(project, "oiload", "R", "twin.R"), markerSource("twin-ran.txt"));
  writeFileSync(join(project, "oiload", "R", "huge-only.R"), markerSource("huge-ran.txt"));
  writeFileSync(join(project, "oiload", "R", "only-via-link.R"), markerSource("link-ran.txt"));
  symlinkSync(scorePath, join(project, "oiload", "R", "linked.R"));
  writeFileSync(join(project, "oiload", "man", "score.Rd"), "\\name{score}\n\\title{secret-rd-token}\n");
  writeFileSync(join(project, "oiload", "tests", "testthat", "test-score.R"), 'writeLines("ran", "test-ran.txt")\n# secret-test-token\n');
  writeFileSync(join(project, "oiload", "tests", "testthat", "test-only.R"), markerSource("only-ran.txt"));
  writeFileSync(join(project, "oiload", "tests", "testthat", "only-hash.R"), markerSource("hash-ran.txt"));
  writeFileSync(join(project, "oiload", "tests", "testthat", "twin.R"), markerSource("twin-ran.txt"));
  const qmdPath = join(project, "oiload", "vignettes", "walk.qmd");
  writeFileSync(qmdPath, qmd);
  writeFileSync(join(project, "oiload", "src", "native.c"), "/* secret-c-token */\n");
  writeFileSync(join(project, "decoy", "R", "note.R"), markerSource("note-ran.txt"));
  writeFileSync(join(project, "decoy", "R", "other.R"), markerSource("other-ran.txt"));
  writeFileSync(join(dirname(project), "secret.R"), 'writeLines("ran", "outside-ran.txt")\n# secret-outside-token\n');
  writeFileSync(join(dirname(project), "secret.log"), "secret-outside-log\nR/score.R:1:1\n");
  const head = [
    { path: "oiload/tests/testthat/test-score.R", line: 5, column: 3 },
    { path: "oiload/R/score.R", line: 3, column: 1 },
    { path: "oiload/man/score.Rd", line: 12 },
    { path: "oiload/R/note.R", line: 9, column: 2 },
    { path: "oiload/tests/testthat/test-only.R", line: 2, column: 4 },
    { path: "oiload/tests/testthat/only-hash.R", line: 6 },
    { path: "oiload/tests/testthat/twin.R", line: 8, column: 1 },
    { path: "decoy/R/other.R", line: 4, column: 1 },
    { path: "oiload/R/notes.r", line: 2, column: 1 },
    { path: "oiload/vignettes/walk.qmd", line: 4, column: 1 },
  ];
  const keptMany = 32 - head.length;
  assert.equal(keptMany > 0, true);
  const logLines = [
    "Failure ('test-score.R:5:3'): score doubles",
    "Error: oiload/R/score.R:3:1: unexpected '}'",
    "checkRd: (5) score.Rd:12: Unknown macro",
    "R/note.R:9:2: warning: unused",
    "Failure (\u2018test-only.R:2:4\u2019): curly",
    "@only-hash.R#6",
    "tests/testthat/twin.R:8:1: explicit",
    "decoy/R/other.R:4:1: explicit project path",
    "R/notes.r:2:1",
    "vignettes/walk.qmd:4:1",
    "twin.R:7:1: ambiguous",
    "R/note.R:9:2: duplicate",
    "R/note.R:0:1: zero",
    "R/note.R:10000001:1: too big",
    "R/note.R:9:1000001: wide column",
    "R/linked.R:4:1: symlink",
    "linked.R:4:1: symlink basename",
    "../secret.R:1:1: outside",
    "/tmp/passwd.R:1:1: absolute",
    "src/native.c:10:5: not R",
    "demo <- 1",
    'keep <- "secret-keep"',
    'source(".Rprofile")',
    'source("oiload/R/score.R")',
    'source("../secret.R")',
    'system("touch cmd-ran.txt")',
  ];
  for (let line = 1; line <= keptMany + 3; line += 1) logLines.push(`R/many.R:${line}`);
  const expected = head.concat(Array.from({ length: keptMany }, (_, index) => ({
    path: "oiload/R/many.R",
    line: index + 1,
  })));
  const logText = `${logLines.join("\n")}\n`;
  const logPath = join(project, "check.log");
  writeFileSync(logPath, logText);
  writeFileSync(join(project, "empty.log"), "");
  writeFileSync(join(project, "linked-log.txt"), "R/only-via-link.R:77:1\nsecret-link-token\n");
  symlinkSync(join(project, "linked-log.txt"), join(project, "alias.log"));
  symlinkSync(join(project, "oiload"), join(project, "linked"));
  const huge = Buffer.alloc(256 * 1024 + 1, 0x61);
  Buffer.from("R/huge-only.R:55:1\nsecret-huge-token\n").copy(huge);
  writeFileSync(join(project, "huge.log"), huge);
  writeFileSync(join(project, "bad.log"), Buffer.concat([Buffer.from("R/note.R:9:2\n"), Buffer.from([0xff])]));
  const rejected = [
    [{ op: "cmdSource", path: "check.log", package: "oiload", code: 'writeLines("ran", "code-ran.txt"); demo <- 1' }, /does not evaluate submitted code/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", run: true }, /does not evaluate submitted code/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", eval: true }, /does not evaluate submitted code/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", render: true }, /does not evaluate submitted code/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", knit: true }, /does not evaluate submitted code/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", check: true }, /does not start R CMD/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", build: true }, /does not start R CMD/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", document: true }, /does not start R CMD/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", install: true }, /does not start R CMD/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", test: true }, /does not start R CMD/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", objectPath: [1] }, /does not accept an object path/],
    [{ op: "cmdSource", path: "check.log", package: "oiload", environment: "package:base" }, /does not accept a package environment/],
    [{ op: "cmdSource", path: "alias.log", package: "oiload" }, /regular file inside the project/],
    [{ op: "cmdSource", path: "huge.log", package: "oiload" }, /exceeds 256 KiB/],
    [{ op: "cmdSource", path: "bad.log", package: "oiload" }, /not valid UTF-8/],
    [{ op: "cmdSource", path: "oiload", package: "oiload" }, /regular file inside the project/],
    [{ op: "cmdSource", path: "missing.log", package: "oiload" }, /regular file inside the project/],
    [{ op: "cmdSource", path: "../secret.log", package: "oiload" }, /regular file inside the project/],
    [{ op: "cmdSource", path: "check.log", package: "linked" }, /real file or directory inside the project/],
    [{ op: "cmdSource", path: "check.log", package: "../outside" }, /real file or directory inside the project/],
    [{ op: "cmdSource", path: "check.log", package: "plain" }, /package directory with a DESCRIPTION file/],
    [{ op: "cmdSource", path: "check.log" }, /package directory with a DESCRIPTION file/],
    [{ op: "cmdSource", package: "oiload" }, /Expected a string/],
  ];
  const replies = run(
    { op: "cmdSource", path: "check.log", package: "oiload" },
    { op: "cmdSource", path: "empty.log", package: "oiload" },
    ...rejected.map(([request]) => request),
    execute("setwd(tempdir()); cat(getwd())"),
    { op: "cmdSource", path: "check.log", package: "oiload" },
    execute([
      "present <- function(name) exists(name, envir = globalenv(), inherits = FALSE)",
      'cat(present("demo"), present("keep"), present("profile_ran"), present("score"), "package:oiload" %in% search(), sep = "|")',
    ].join("\n")),
  );
  const located = replies[0];
  const empty = replies[1];
  const rejectedReplies = replies.slice(2, 2 + rejected.length);
  const moved = replies[2 + rejected.length];
  const again = replies[3 + rejected.length];
  const absent = replies[4 + rejected.length];
  assert.equal(replies.length, 5 + rejected.length);
  assert.equal(located.ok, true, located.error);
  assert.equal(located.output, "");
  assert.equal(located.log, "");
  assert.equal(Array.isArray(located.cmdSource.locations), true);
  assert.deepEqual(located.cmdSource, {
    path: "check.log",
    package: "oiload",
    truncated: true,
    locations: expected,
  });
  assert.equal(located.cmdSource.locations.some(item => item.path === "oiload/R/many.R" && item.line === keptMany + 1), false);
  assert.equal(empty.ok, true, empty.error);
  assert.equal(empty.output, "");
  assert.deepEqual(empty.cmdSource, { path: "empty.log", package: "oiload", locations: [] });
  for (const [index, [, pattern]] of rejected.entries()) {
    const reply = rejectedReplies[index];
    assert.equal(reply.ok, false, reply.error);
    assert.match(reply.error, pattern);
    assert.equal(reply.cmdSource, undefined);
  }
  assert.equal(moved.ok, true, moved.error);
  scratch = moved.output.replaceAll("\r\n", "\n").trim();
  assert.equal(scratch.length > 0, true);
  assert.notEqual(scratch, project);
  assert.equal(again.ok, true, again.error);
  assert.equal(again.output, "");
  assert.deepEqual(again.cmdSource, located.cmdSource);
  assert.equal(absent.ok, true, absent.error);
  assert.equal(absent.output.replaceAll("\r\n", "\n").trim(), "FALSE|FALSE|FALSE|FALSE|FALSE");
  assert.equal(readFileSync(logPath, "utf8"), logText);
  assert.equal(readFileSync(scorePath, "utf8"), scoreBody);
  assert.equal(readFileSync(qmdPath, "utf8"), qmd);
  for (const dir of [project, scratch, output]) {
    for (const name of markers) assert.equal(existsSync(join(dir, name)), false, join(dir, name));
    assert.equal(existsSync(join(dir, "oiload.Rcheck")), false, dir);
  }
  assert.deepEqual(readdirSync(output).filter(name => /^job-\d+\.pid$/.test(name)), []);
  const dumped = `${JSON.stringify(replies)}\n${diagnostics.join("\n")}`;
  for (const secret of [
    "secret-body-token", "secret-test-token", "secret-qmd-token", "secret-link-token",
    "secret-rd-token", "secret-c-token", "secret-profile-token", "secret-outside-token",
    "secret-outside-log", "secret-huge-token", "secret-keep", "score doubles",
    "only-via-link", "huge-only", "native.c", "linked.R", "vignette-ran", "oiload-ran",
  ]) assert.equal(dumped.includes(secret), false, secret);
});

test("an NA factor level sorts last in both directions and in copied queries", t => {
  const { run } = fixture(t);
  const setup = execute('x <- data.frame(f = addNA(factor(c("a",NA,"b","a"), levels=c("b","a"))), id=1:4)');
  for (const descending of [false, true]) {
    const req = { name: "x", sortColumn: 1, descending, sortKeys: [{column: 2, descending: true}] };
    const [, page, copy] = run(setup, { op: "table", ...req }, { op: "queryCode", ...req });
    assert.ok(page.ok, page.error);
    assert.ok(copy.ok, copy.error);
    const ids = descending ? [4,1,3,2] : [3,4,1,2];
    assert.deepEqual(page.table.rows.map(r => Number(r[1])), ids);
    const [, replay] = run(setup, execute("cat((" + copy.queryCode + ")$id)"));
    assert.ok(replay.ok, replay.error);
    assert.equal(replay.output, ids.join(" "));
  }
});

test("columns at the floating point limits keep a finite arithmetic mean", t => {
  const { run } = fixture(t);
  const [setup, high, low, near] = run(
    execute('limit <- .Machine$double.xmax; ' +
      'x <- data.frame(high=rep(limit, 3), low=rep(-limit, 3), near=c(limit,limit,limit*.999))'),
    ...[1, 2, 3].map(profileColumn => ({ op: "columnProfile", name: "x", profileColumn })),
  );
  for (const reply of [setup, high, low, near]) assert.ok(reply.ok, reply.error);
  for (const [reply, fraction] of [[high, 1], [low, -1], [near, 2.999 / 3]]) {
    const mean = reply.columnProfile.mean;
    assert.ok(Number.isFinite(mean), JSON.stringify(reply.columnProfile));
    assert.ok(Math.abs(mean / Number.MAX_VALUE - fraction) < 1e-14);
  }
});

test("extreme integers and numeric fences remain finite without hiding outliers", t => {
  const {run}=fixture(t);
  const [setup, ints, left, right]=run(
    execute([
      'options(warn=2)',
      'ints <- data.frame(k=c(-2147483647L,0L,2147483647L))',
      'scaled <- .Machine$double.xmax*c(-1,.2,.2,.2,.7,.95,.95,.95,1)',
      'left <- data.frame(k=scaled)',
      'right <- data.frame(k=-scaled)',
    ].join("\n")),
    ...["ints","left","right"].map(name=>({op:"columnProfile", profileColumn:1, name})),
  );
  for(const reply of [setup, ints, left, right]) assert.ok(reply.ok,reply.error);
  assert.equal(ints.columnProfile.histogram.length,5);
  assert.equal(ints.columnProfile.mean,0);
  for(const p of [left.columnProfile,right.columnProfile]){
    assert.deepEqual(p.outsideRows, [1]);
    assert.equal(p.outside,1);
    assert.ok(Number.isFinite(p.lowerFence) && Number.isFinite(p.upperFence));
  }
  assert.ok(Math.abs(left.columnProfile.lowerFence / Number.MAX_VALUE + 0.925) < 1e-14);
  assert.equal(right.columnProfile.upperFence, -left.columnProfile.lowerFence);
});

test("column profiles bin exact source values and report positions independently of display rows", t => {
  const { run } = fixture(t);
  const setup = execute([
    'x <- data.frame(id = 1:14, value = c(999,0,1,2,3,4,5,NA,NaN,Inf,-Inf,1,1,100))',
    'constant <- data.frame(v = rep(0.5, 4))',
    'edges <- data.frame(v = c(0:5,NA,-Inf,Inf,NaN))',
    'extremes <- data.frame(v = c(-.Machine$double.xmax,0,.Machine$double.xmax))',
    'close <- data.frame(v = c(1,1+.Machine$double.eps))',
    'options(OutDec=",")',
    'empty <- data.frame(v = rep(NA_real_, 3))',
  ].join("\n"));
  const matching = {name: "x", filters: [{column: 1, op: "gt", value: "1"}]};
  const [created, page, single, all, constant, edges, extremes, close, empty, closeRange] = run(
    setup, {op: "table", ...matching, sortColumn: 2, descending: true, limit: 3},
    {op: "table", ...matching, offset: 12, limit: 1},
    {op: "columnProfile", ...matching, profileColumn: 2, limit: 1},
    ...["constant","edges","extremes","close","empty"].map(name => ({op: "columnProfile", name, profileColumn: 1})),
    {op: "columnRange", name: "close", rangeColumn: 1},
  );
  for (const reply of [created, page, single, all, constant, edges, extremes, close, empty, closeRange]) assert.ok(reply.ok, reply.error);
  assert.deepEqual(page.table.sourceRows,[10,14,7]);
  assert.deepEqual(single.table.sourceRows,[14]);
  assert.equal(all.columnProfile.rows, 13);
  assert.equal(all.columnProfile.valid, 9);
  assert.equal(all.columnProfile.outside, 1);
  assert.deepEqual(all.columnProfile.outsideRows, [14]);
  assert.deepEqual(constant.columnProfile.histogram, [{lower:0.5, upper:0.5, count:4}]);
  assert.equal(constant.columnProfile.distinct, 1);
  // A single bin can span adjacent doubles, even if JSON rounds both to 1.
  assert.equal(close.columnProfile.distinct, undefined);
  assert.deepEqual(edges.columnProfile.histogram, [0,1,2,3,4].map(i => ({lower:i, upper:i+1, count:i===4 ? 2 : 1})));
  assert.equal(edges.columnProfile.excluded, 2);
  assert.equal(edges.columnProfile.missing, 2);
  assert.equal(empty.columnProfile.histogram, undefined);
  assert.equal(close.columnProfile.histogram.length,1);
  assert.equal(close.columnProfile.maximum, 1 + Number.EPSILON);
  assert.equal(closeRange.columnRange.maximum, 1 + Number.EPSILON);
  assert.equal(extremes.columnProfile.maximum, Number.MAX_VALUE);
  assert.equal(extremes.columnProfile.minimum, -Number.MAX_VALUE);
  for (const {columnProfile: p} of [all, edges, extremes, close]) {
    assert.ok(p.histogram.length >= 1 && p.histogram.length <= 5);
    assert.equal(p.histogram.reduce((n,b) => n+b.count,0), p.valid);
    assert.equal(p.histogram[0].lower, p.minimum);
    assert.equal(p.histogram.at(-1).upper, p.maximum);
    assert.ok(Number.isFinite(p.lowerFence) && Number.isFinite(p.upperFence));
    for (const [i, bin] of p.histogram.entries()) {
      if (i) assert.equal(bin.lower, p.histogram[i-1].upper);
      assert.ok(Number.isFinite(bin.lower) && Number.isFinite(bin.upper) && bin.lower < bin.upper);
    }
  }
});

test("column profiles count full strings before capping labels and bounding the number of choices", t => {
  const { run } = fixture(t);
  const [made, labels, none, many] = run(
    execute([
      'big <- strrep("蓝", 400000L)',
      'x <- data.frame(v=c(paste0(big, 1:17),paste0(big,2),NA,"", ""))',
      'empty <- data.frame(v = rep(NA_character_, 2))',
      'many <- data.frame(v=rep(sprintf("id-%02d", 1:33), each=2))',
    ].join("\n")),
    ...["x","empty","many"].map(name => ({ op:"columnProfile", name, profileColumn:1 })),
  );
  for (const reply of [made, labels, none, many]) assert.ok(reply.ok, reply.error);
  const p=labels.columnProfile;
  assert.equal(p.rows,21);
  assert.equal(p.missing,1);
  assert.equal(p.distinct,18);
  assert.equal(p.counts.length,18);
  assert.equal(p.counts[0].count,2);
  assert.equal(p.counts[0].truncated,true);
  assert.deepEqual(p.counts[1],{value:"",count:2});
  assert.ok(p.counts.filter(x => x.truncated).every(x => x.value.length<=512));
  assert.equal(none.columnProfile.distinct,0);
  assert.equal(many.columnProfile.counts.length,32);
  assert.equal(many.columnProfile.distinct,33);
  assert.equal(many.columnProfile.moreValues,true);
  assert.deepEqual(many.columnProfile.counts[31],{value:"id-32",count:2});
});

test("column profiles and duplicate groups count across scan blocks without sampling", t => {
  const { run }=fixture(t);
  const req = { name:"x", filters:[{column:1,op:"in",values:["16384","16385","100001","140002"]}] };
  const broad = { name:"x", filters:[{column:1,op:"gt",value:"39000"}] };
  const [setup, few, dup, over, largeGroups]=run(
    execute('x <- data.frame(id=seq_len(140002L), v=rep(c(10,20),70001L))'),
    {...req, op:"columnProfile", profileColumn:2},
    {...req, op:"duplicateGroups", keyColumns:[2]},
    {...broad, op:"columnProfile", profileColumn:2},
    {...broad, op:"duplicateGroups", keyColumns:[2]},
  );
  for(const reply of [setup, few, dup, over, largeGroups]) assert.ok(reply.ok, reply.error);
  assert.equal(few.columnProfile.rows,4);
  assert.equal(few.columnProfile.mean,15);
  assert.deepEqual(dup.duplicateGroups.duplicates, [{rows:[16384,140002]},{rows:[16385,100001]}]);
  assert.deepEqual(over.columnProfile,{column:2,rows:101002,truncated:true});
  assert.deepEqual(largeGroups.duplicateGroups,{rows:101002,truncated:true});
});

test("column profile keeps labelled categories and counts numeric NaN as missing across scopes", t => {
  const { run } = fixture(t, "", { baseLibraries: true });
  const present = { column: 1, op: "present" };
  const columns = [2, 3, 4, 5, 6, 7];
  const [ready, ...results] = run(execute(`
    x <- data.frame(id = 1:5, plain = c(1, 1, 2, NA, NaN))
    x$code <- structure(c(1 + 2^-52, 1, 2, NA, NaN), labels = c(Yes = 1),
                        class = c("haven_labelled", "vctrs_vctr", "double"))
    x$elapsed <- structure(c(0, .1, 1, NA, NaN), class = c("hms", "difftime"), units = "secs")
    x$seen <- as.POSIXct(c(0, .1, 1, NA, NaN), origin = "1970-01-01", tz = "UTC")
    x$text <- c("NaN", "1", "2", NA, "NaN")
    x$level <- factor(x$text)
    View(x)`), ...columns.flatMap(column => [
      { op: "columnProfile", name: "x", profileColumn: column },
      { op: "columnProfile", name: "x", profileColumn: column, filters: [present] },
      { op: "table", name: "x", filters: [{ column, op: "missing" }] },
    ]));
  assert.ok(ready.ok, ready.error);
  assert.deepEqual(ready.table.rows[4].slice(1), Array(6).fill("NaN"));
  for (const [i, column] of columns.entries()) {
    const [source, matched, missing] = results.slice(i * 3, i * 3 + 3);
    for (const response of [source, matched, missing]) assert.ok(response.ok, response.error);
    const profile = source.columnProfile;
    assert.deepEqual(matched.columnProfile, profile);
    assert.equal(profile.mode, column === 2 ? "numbers" : "values");
    assert.equal(profile.missing, column < 6 ? 2 : 1);
    assert.equal(profile.missing, missing.table.total);
    assert.equal(profile.valid, 5 - profile.missing);
    if (column === 3) assert.deepEqual(profile.counts, [{ value: "1", count: 2 }, { value: "2", count: 1 }]);
    if (column >= 6) assert.deepEqual(profile.counts[0], { value: "NaN", count: 2 });
  }
});

test("column profile counts every matching row, not the current page", { timeout: 60000 }, t => {
  const { run } = fixture(t, "", { timeout: 45000 });
  const page = {
    op: "table", name: "x", sortColumn: 2, columnLimit: 1, limit: 1,
    filters: [{ column: 3, op: "present" }],
  };
  const profile = {
    op: "columnProfile", name: "x", profileColumn: 3,
    limit: 100, offset: 100, sortColumn: 1,
  };
  const requests = [
    execute(observedTable(
      'data.frame(id=1:120, group=rep(c("A","B","C"),40), "净 额"=rep(c(10,NA,30,10),30), ' +
      'note=rep("secret-keep",120), check.names=FALSE)',
    ) + [
      'text <- data.frame(label=c("NaN", "", NA, "NA", "NaN", ""), stringsAsFactors=FALSE)',
      "empty <- data.frame(n=numeric())",
      "gone <- data.frame(n=c(NA_real_, NaN, NA_real_))",
      "special <- data.frame(n=c(2, NA, NaN, Inf, -Inf, 4))",
      "wide <- data.frame(v=rep(c(1, NA_real_), 750))",
      "over <- data.frame(v=rep.int(1L, 100001L))",
      "nested <- data.frame(id=1:3)",
      'nested$payload <- I(list(1, "secret-nest", 3))',
    ].join("; ")),
    page,
    profile,
    { ...page, offset: 1 },
    { ...profile, profileColumn: 9 },
    { ...page, offset: 1 },
    { ...profile, filters: [{ column: 2, op: "eq", value: "A" }] },
    { ...page, offset: 1 },
    { op: "columnProfile", name: "text", profileColumn: 1 },
    { op: "columnProfile", name: "empty", profileColumn: 1 },
    { op: "columnProfile", name: "gone", profileColumn: 1 },
    { op: "columnProfile", name: "special", profileColumn: 1 },
    { op: "columnProfile", name: "wide", profileColumn: 1, limit: 1000, offset: 1000 },
    { op: "columnProfile", name: "over", profileColumn: 1, limit: 100, offset: 100 },
    { op: "columnProfile", name: "nested", profileColumn: 2 },
    { ...profile, code: 'injected <- "secret-code"' },
    execute('View(data.frame(n=c(NA, NaN, Inf, 2)), "snap")'),
  ];
  const viewID = String(requests.length);
  requests.push(
    { op: "columnProfile", name: "snap", previewID: viewID, profileColumn: 1 },
    execute('cat(nrow(x), .subset2(x, 3L)[[1L]], exists("injected", inherits=FALSE), sep="|")'),
  );
  const [
    created, first, full, cached, bad, cachedAgain, group, cachedAfter,
    labels, empty, gone, special, wide, over, nested, refused, viewed, snap, state,
  ] = run(...requests);
  assert.ok(created.ok, created.error);
  assert.ok(first.ok, first.error);
  assert.match(first.output, /read 2/);
  assert.match(first.output, /read 3/);
  assert.equal(full.output, "");
  assert.equal(full.table, undefined);
  assert.equal(full.columnProfile.column, 3);
  assert.equal(full.columnProfile.rows, 120);
  assert.equal(full.columnProfile.mode, "numbers");
  assert.equal(full.columnProfile.valid, 90);
  assert.equal(full.columnProfile.missing, 30);
  assert.equal(full.columnProfile.excluded, 0);
  assert.equal(full.columnProfile.missingRate, 0.25);
  assert.equal(full.columnProfile.minimum, 10);
  assert.equal(full.columnProfile.maximum, 30);
  // Session JSON keeps four digits after the decimal, so 50/3 arrives as 16.6667.
  assert.ok(Math.abs(full.columnProfile.mean - 50 / 3) < 1e-4, String(full.columnProfile.mean));
  assert.equal(full.columnProfile.truncated, undefined);
  assert.equal(full.columnProfile.nested, undefined);
  assert.equal(cached.output, "");
  assert.equal(bad.ok, false);
  assert.equal(bad.columnProfile, undefined);
  assert.equal(cachedAgain.output, "");
  assert.deepEqual(cachedAgain.table.rows, cached.table.rows);
  assert.equal(group.columnProfile.rows, 40);
  assert.equal(group.columnProfile.missing, 10);
  assert.equal(group.columnProfile.valid, 30);
  assert.equal(group.columnProfile.missingRate, 0.25);
  assert.ok(Math.abs(group.columnProfile.mean - 50 / 3) < 1e-4, String(group.columnProfile.mean));
  assert.match(group.output, /read 2/);
  assert.equal(group.output.includes("read 3"), false);
  assert.equal(cachedAfter.output, "");
  assert.deepEqual(cachedAfter.table.rows, cached.table.rows);
  assert.equal(labels.columnProfile.mode, "values");
  assert.equal(labels.columnProfile.rows, 6);
  assert.equal(labels.columnProfile.missing, 1);
  assert.equal(labels.columnProfile.valid, 5);
  assert.equal(labels.columnProfile.mean, undefined);
  assert.ok(Math.abs(labels.columnProfile.missingRate - 1 / 6) < 1e-4);
  assert.deepEqual(labels.columnProfile.counts, [
    { value: "NaN", count: 2 },
    { value: "", count: 2 },
    { value: "NA", count: 1 },
  ]);
  assert.equal(empty.columnProfile.rows, 0);
  assert.equal(empty.columnProfile.mode, "numbers");
  assert.equal(empty.columnProfile.missingRate, undefined);
  assert.equal(empty.columnProfile.valid, undefined);
  assert.equal(empty.columnProfile.mean, undefined);
  assert.equal(gone.columnProfile.rows, 3);
  assert.equal(gone.columnProfile.missing, 3);
  assert.equal(gone.columnProfile.valid, 0);
  assert.equal(gone.columnProfile.excluded, 0);
  assert.equal(gone.columnProfile.missingRate, 1);
  assert.equal(gone.columnProfile.mean, undefined);
  assert.equal(gone.columnProfile.minimum, undefined);
  assert.equal(special.columnProfile.missing, 2);
  assert.equal(special.columnProfile.excluded, 2);
  assert.equal(special.columnProfile.valid, 2);
  assert.equal(special.columnProfile.minimum, 2);
  assert.equal(special.columnProfile.maximum, 4);
  assert.equal(special.columnProfile.mean, 3);
  assert.ok(Math.abs(special.columnProfile.missingRate - 1 / 3) < 1e-4);
  assert.equal(wide.columnProfile.rows, 1500);
  assert.equal(wide.columnProfile.missing, 750);
  assert.equal(wide.columnProfile.valid, 750);
  assert.equal(wide.columnProfile.mean, 1);
  assert.equal(wide.columnProfile.missingRate, 0.5);
  assert.equal(over.ok, true, over.error);
  assert.deepEqual(over.columnProfile, { column: 1, rows: 100001, truncated: true });
  assert.equal(over.columnProfile.mean, undefined);
  assert.equal(nested.columnProfile.nested, true);
  assert.equal(nested.columnProfile.rows, 3);
  assert.equal(nested.columnProfile.mode, undefined);
  assert.equal(nested.columnProfile.missingRate, undefined);
  assert.equal(nested.columnProfile.valid, undefined);
  assert.equal(nested.columnProfile.mean, undefined);
  assert.equal(refused.ok, false, refused.output);
  assert.match(refused.error, /does not run code/);
  assert.equal(refused.columnProfile, undefined);
  assert.ok(viewed.ok, viewed.error);
  assert.equal(snap.columnProfile.rows, 4);
  assert.equal(snap.columnProfile.missing, 2);
  assert.equal(snap.columnProfile.excluded, 1);
  assert.equal(snap.columnProfile.valid, 1);
  assert.equal(snap.columnProfile.mean, 2);
  assert.equal(snap.columnProfile.missingRate, 0.5);
  assert.equal(state.output, "120|10|FALSE");
  const dumped = JSON.stringify([
    full.columnProfile, group.columnProfile, labels.columnProfile, nested.columnProfile, snap.columnProfile,
  ]);
  assert.equal(dumped.includes("secret-keep"), false);
  assert.equal(dumped.includes("secret-nest"), false);
  assert.equal(dumped.includes("secret-code"), false);
});

test("column profile quartile fences cover every match and the source column", { timeout: 60000 }, t => {
  const { run } = fixture(t, "", { timeout: 45000 });
  const setup = [
    "hits <- 0L",
    "quantile.bomb <- function(x, ...) { hits <<- hits + 1L; stats::quantile(as.numeric(unclass(x)), ...) }",
    "jb <- data.frame(",
    '  group = c(rep("A", 8), rep("B", 12)),',
    "  score = c(1, 2, 3, 4, 5, 6, 7, 100, rep(4, 12)),",
    "  stringsAsFactors = FALSE)",
    "edge <- data.frame(n = c(0, 1, 2, 3, 6, NA, NA, NA))",
    "flag <- data.frame(ok = c(TRUE, FALSE, TRUE, FALSE, TRUE, FALSE, TRUE, FALSE))",
    "messy <- data.frame(n = c(1, 2, Inf, -Inf, NaN, 3, 4, 5))",
    "bomb <- data.frame(n = c(1, 100))",
    'class(bomb$n) <- "bomb"',
    "over <- data.frame(v = c(rep.int(1L, 100000L), 1000L))",
  ].join("\n");
  const matched = {
    op: "columnProfile", name: "jb", profileColumn: 2,
    limit: 1, offset: 0, sortColumn: 2, descending: true,
    filters: [{ column: 1, op: "eq", value: "A" }],
  };
  const source = {
    op: "columnProfile", name: "jb", profileColumn: 2,
    limit: 1, offset: 7, sortColumn: 2, descending: true,
  };
  const [created, matches, whole, boundary, logical, special, classed, truncated, refused, state] = run(
    execute(setup),
    matched,
    source,
    { op: "columnProfile", name: "edge", profileColumn: 1, limit: 1, offset: 0 },
    { op: "columnProfile", name: "flag", profileColumn: 1 },
    { op: "columnProfile", name: "messy", profileColumn: 1 },
    { op: "columnProfile", name: "bomb", profileColumn: 1 },
    { op: "columnProfile", name: "over", profileColumn: 1, limit: 1, offset: 0 },
    { ...matched, code: "hits <<- 9L" },
    execute('cat(paste(c(paste(jb$score[jb$group == "A"], collapse = ","), nrow(jb), hits), collapse = "|"))'),
  );
  assert.equal(created.ok, true, created.error);
  assert.equal(matches.ok, true, matches.error);
  assert.equal(matches.columnProfile.rows, 8);
  assert.equal(matches.columnProfile.valid, 8);
  assert.equal(matches.columnProfile.missing, 0);
  assert.equal(matches.columnProfile.excluded, 0);
  assert.equal(matches.columnProfile.q1, 2.75);
  assert.equal(matches.columnProfile.q3, 6.25);
  assert.equal(matches.columnProfile.lowerFence, -2.5);
  assert.equal(matches.columnProfile.upperFence, 11.5);
  assert.equal(matches.columnProfile.outside, 1);
  assert.equal(matches.columnProfile.minimum, 1);
  assert.equal(matches.columnProfile.maximum, 100);
  assert.equal(whole.ok, true, whole.error);
  assert.equal(whole.columnProfile.rows, 20);
  assert.equal(whole.columnProfile.valid, 20);
  assert.equal(whole.columnProfile.q1, 4);
  assert.equal(whole.columnProfile.q3, 4);
  assert.equal(whole.columnProfile.lowerFence, 4);
  assert.equal(whole.columnProfile.upperFence, 4);
  assert.equal(whole.columnProfile.outside, 7);
  assert.equal(whole.columnProfile.maximum, 100);
  assert.equal(boundary.ok, true, boundary.error);
  assert.equal(boundary.columnProfile.rows, 8);
  assert.equal(boundary.columnProfile.valid, 5);
  assert.equal(boundary.columnProfile.missing, 3);
  assert.equal(boundary.columnProfile.q1, 1);
  assert.equal(boundary.columnProfile.q3, 3);
  assert.equal(boundary.columnProfile.lowerFence, -2);
  assert.equal(boundary.columnProfile.upperFence, 6);
  assert.equal(boundary.columnProfile.outside, 0);
  assert.equal(logical.ok, true, logical.error);
  assert.equal(logical.columnProfile.mode, "values");
  assert.equal(logical.columnProfile.q1, undefined);
  assert.equal(logical.columnProfile.q3, undefined);
  assert.equal(logical.columnProfile.lowerFence, undefined);
  assert.equal(logical.columnProfile.upperFence, undefined);
  assert.equal(logical.columnProfile.outside, undefined);
  assert.equal(special.ok, true, special.error);
  assert.equal(special.columnProfile.valid, 5);
  assert.equal(special.columnProfile.missing, 1);
  assert.equal(special.columnProfile.excluded, 2);
  assert.equal(special.columnProfile.q1, 2);
  assert.equal(special.columnProfile.q3, 4);
  assert.equal(special.columnProfile.lowerFence, -1);
  assert.equal(special.columnProfile.upperFence, 7);
  assert.equal(special.columnProfile.outside, 0);
  assert.equal(classed.ok, true, classed.error);
  assert.equal(classed.columnProfile.q1, undefined);
  assert.equal(classed.columnProfile.outside, undefined);
  assert.equal(truncated.ok, true, truncated.error);
  assert.deepEqual(truncated.columnProfile, { column: 1, rows: 100001, truncated: true });
  assert.equal(truncated.columnProfile.q1, undefined);
  assert.equal(truncated.columnProfile.outside, undefined);
  assert.equal(truncated.columnProfile.mean, undefined);
  assert.equal(refused.ok, false, refused.output);
  assert.match(refused.error, /does not run code/);
  assert.equal(refused.columnProfile, undefined);
  assert.equal(state.ok, true, state.error);
  assert.equal(state.output.replaceAll("\r\n", "\n").trim(), "1,2,3,4,5,6,7,100|20|0");
});

test("duplicate groups scan the whole table, not the current page", { timeout: 60000 }, t => {
  const { run } = fixture(t, "", { timeout: 45000 });
  const setup = [
    "jb <- data.frame(",
    "  id = 1:8,",
    '  group = factor(c("A", "B", "A", "B", "A", "B", "A", "B")),',
    "  score = c(1:7, 100),",
    '  note = c(NA_character_, "NA", "", " ", "上海", "上海", "a\\nb", "a\\nc"),',
    "  fixed = 3L, blank = NA_real_,",
    '  row.names = sprintf("case-%02d", 1:8),',
    "  stringsAsFactors = FALSE)",
    "jb_dup <- rbind(jb, jb[c(2, 2, 6), , drop = FALSE])",
    "edge <- data.frame(amount = c(1.231, 1.234, 1.231))",
    "close <- data.frame(amount = c(1 + 1e-10, 1 + 2e-10, 1 + 1e-10))",
    "pairs <- data.frame(k = rep(seq_len(257), each = 2))",
    "over <- data.frame(v = rep.int(1L, 100001L))",
    "nested <- data.frame(id = c(1L, 1L))",
    'nested$payload <- I(list("secret-nest", "secret-nest"))',
    "empty <- data.frame(id = integer())",
  ].join("\n");
  const page = {
    op: "duplicateGroups", name: "jb_dup",
    limit: 1, offset: 0, sortColumn: 3, descending: true,
  };
  const requests = [
    execute(setup),
    { op: "table", name: "jb_dup", limit: 1, offset: 0, sortColumn: 3, descending: true },
    page,
    { ...page, keyColumns: [4] },
    { ...page, filters: [{ column: 1, op: "eq", value: "2" }] },
    { op: "duplicateGroups", name: "edge" },
    { op: "duplicateGroups", name: "close", limit: 1, offset: 1 },
    { op: "duplicateGroups", name: "pairs", limit: 1 },
    { op: "duplicateGroups", name: "over", limit: 1, offset: 0 },
    { op: "duplicateGroups", name: "nested" },
    { op: "duplicateGroups", name: "nested", keyColumns: [1] },
    { op: "duplicateGroups", name: "empty" },
    { op: "duplicateGroups", name: "jb_dup", keyColumns: [99] },
    { ...page, code: 'injected <- "secret-code"' },
    execute('View(data.frame(amount = c(1.231, 1.234, 1.231)), "snap")'),
  ];
  const viewID = String(requests.length);
  requests.push(
    { op: "duplicateGroups", name: "snap", previewID: viewID, limit: 1, sortColumn: 1, descending: true },
    execute([
      "cat(nrow(jb_dup),",
      "identical(rownames(jb_dup)[2], rownames(jb_dup)[9]),",
      "identical(rownames(jb_dup)[2], rownames(jb_dup)[10]),",
      'exists("injected", inherits = FALSE),',
      ".subset2(jb_dup, 3L)[[1]], sep = \"|\")",
    ].join(" ")),
  );
  const [
    created, tablePage, whole, byNote, filtered, edge, close, pairs, over,
    nested, nestedKey, empty, badKey, refused, viewed, snap, state,
  ] = run(...requests);
  assert.ok(created.ok, created.error);
  assert.ok(tablePage.ok, tablePage.error);
  assert.equal(tablePage.table.rows.length, 1);
  assert.equal(tablePage.table.total, 11);
  assert.equal(whole.ok, true, whole.error);
  assert.equal(whole.output, "");
  assert.equal(whole.table, undefined);
  // Copies of rows 2 and 6 keep distinct row names. All six fields still group them.
  assert.deepEqual(whole.duplicateGroups, {
    rows: 11,
    columns: 6,
    groups: 2,
    extra: 3,
    involved: 5,
    duplicates: [
      { rows: [2, 9, 10] },
      { rows: [6, 11] },
    ],
  });
  assert.equal(byNote.ok, true, byNote.error);
  assert.deepEqual(byNote.duplicateGroups, {
    rows: 11,
    columns: 1,
    groups: 2,
    extra: 4,
    involved: 6,
    duplicates: [
      { rows: [2, 9, 10] },
      { rows: [5, 6, 11] },
    ],
  });
  assert.equal(filtered.ok, true, filtered.error);
  assert.deepEqual(filtered.duplicateGroups, {
    rows: 3,
    columns: 6,
    groups: 1,
    extra: 2,
    involved: 3,
    duplicates: [{ rows: [2, 9, 10] }],
  });
  // 1.231 and 1.234 both display as 1.23. Stored values stay apart.
  assert.equal(edge.ok, true, edge.error);
  assert.deepEqual(edge.duplicateGroups, {
    rows: 3, columns: 1, groups: 1, extra: 1, involved: 2,
    duplicates: [{ rows: [1, 3] }],
  });
  // format() prints both nearby values as 1. The middle row is the page offset would show.
  assert.equal(close.ok, true, close.error);
  assert.deepEqual(close.duplicateGroups, {
    rows: 3, columns: 1, groups: 1, extra: 1, involved: 2,
    duplicates: [{ rows: [1, 3] }],
  });
  assert.equal(pairs.ok, true, pairs.error);
  assert.deepEqual(pairs.duplicateGroups, { rows: 514, truncated: true });
  assert.equal(pairs.duplicateGroups.groups, undefined);
  assert.equal(pairs.duplicateGroups.duplicates, undefined);
  assert.equal(over.ok, true, over.error);
  assert.deepEqual(over.duplicateGroups, { rows: 100001, truncated: true });
  assert.equal(over.duplicateGroups.groups, undefined);
  assert.equal(over.duplicateGroups.extra, undefined);
  assert.equal(over.duplicateGroups.involved, undefined);
  assert.equal(over.duplicateGroups.duplicates, undefined);
  assert.equal(nested.ok, true, nested.error);
  assert.deepEqual(nested.duplicateGroups, { rows: 2, columns: 2, nested: true });
  assert.equal(nested.duplicateGroups.groups, undefined);
  assert.equal(nested.duplicateGroups.duplicates, undefined);
  assert.equal(nestedKey.ok, true, nestedKey.error);
  assert.deepEqual(nestedKey.duplicateGroups, {
    rows: 2, columns: 1, groups: 1, extra: 1, involved: 2,
    duplicates: [{ rows: [1, 2] }],
  });
  assert.equal(empty.ok, true, empty.error);
  assert.deepEqual(empty.duplicateGroups, {
    rows: 0, columns: 1, groups: 0, extra: 0, involved: 0, duplicates: [],
  });
  assert.equal(badKey.ok, false, badKey.error);
  assert.match(badKey.error, /Invalid index/);
  assert.equal(badKey.duplicateGroups, undefined);
  assert.equal(refused.ok, false, refused.output);
  assert.match(refused.error, /do not run code/);
  assert.equal(refused.duplicateGroups, undefined);
  assert.ok(viewed.ok, viewed.error);
  assert.equal(snap.ok, true, snap.error);
  assert.deepEqual(snap.duplicateGroups, {
    rows: 3, columns: 1, groups: 1, extra: 1, involved: 2,
    duplicates: [{ rows: [1, 3] }],
  });
  assert.equal(state.ok, true, state.error);
  assert.equal(state.output.replaceAll("\r\n", "\n").trim(), "11|FALSE|FALSE|FALSE|1");
  const dumped = JSON.stringify([
    whole.duplicateGroups, byNote.duplicateGroups, nested.duplicateGroups, snap.duplicateGroups,
  ]);
  assert.equal(dumped.includes("secret-nest"), false);
  assert.equal(dumped.includes("secret-code"), false);
  assert.equal(dumped.includes("case-02"), false);
});

test("column range reads the whole numeric column, not the page or the filter", { timeout: 60000 }, t => {
  const { run } = fixture(t, "", { timeout: 45000 });
  const setup = [
    observedTable(
      'data.frame(id=1:8, group=c("A","B","A","B","A","B","A","B"), ' +
      "score=c(1.231, -4, NA, NaN, Inf, -Inf, 9, 100), " +
      'note=rep("secret-keep", 8), row.names=sprintf("case-%02d", 1:8), ' +
      "check.names=FALSE, stringsAsFactors=FALSE)",
    ),
    'text <- data.frame(label=c("1", "100", "-4"), stringsAsFactors=FALSE)',
    'grades <- data.frame(grade=factor(c("10", "2", "10")))',
    "flags <- data.frame(ok=c(TRUE, FALSE, NA))",
    "fixed <- data.frame(n=c(3, 3, 3))",
    "blank <- data.frame(n=c(NA_real_, NaN, NA_real_))",
    "poles <- data.frame(n=c(Inf, -Inf, Inf))",
    "empty <- data.frame(n=numeric())",
    'wide <- data.frame(score=c(2008, 1), note=c("secret-keep", "secret-keep"), ' +
      "score=c(65008, 3), check.names=FALSE, stringsAsFactors=FALSE)",
    "mx <- matrix(c(4, 1, NA, 9), nrow=2)",
    "fit <- data.frame(v=c(rep.int(2L, 99999L), -8L))",
    "over <- data.frame(v=c(rep.int(1L, 100000L), -50L))",
    "nested <- data.frame(id=1:2)",
    'nested$payload <- I(list("secret-nest", "secret-nest"))',
    "tagged <- data.frame(n=c(1, 100))",
    'class(tagged$n) <- "labelled"',
  ].join("\n");
  const page = {
    op: "table", name: "x", sortColumn: 2, columnLimit: 1, limit: 1,
    filters: [{ column: 2, op: "eq", value: "A" }],
  };
  const range = {
    op: "columnRange", name: "x", rangeColumn: 3,
    limit: 1, offset: 0, sortColumn: 99, descending: true,
    query: "zzzz-no-match",
    filters: [
      { column: 2, op: "eq", value: "A" },
      { column: 99, op: "eq", value: "nope" },
    ],
  };
  const requests = [
    execute(setup),
    page,
    range,
    { ...page, offset: 1 },
    { ...range, rangeColumn: 9 },
    { ...page, offset: 1 },
    { op: "columnRange", name: "text", rangeColumn: 1 },
    { op: "columnRange", name: "grades", rangeColumn: 1 },
    { op: "columnRange", name: "flags", rangeColumn: 1 },
    { op: "columnRange", name: "fixed", rangeColumn: 1 },
    { op: "columnRange", name: "blank", rangeColumn: 1 },
    { op: "columnRange", name: "poles", rangeColumn: 1 },
    { op: "columnRange", name: "empty", rangeColumn: 1 },
    { op: "columnRange", name: "wide", rangeColumn: 1, limit: 1, offset: 1 },
    { op: "columnRange", name: "wide", rangeColumn: 3, limit: 1 },
    { op: "columnRange", name: "mx", rangeColumn: 2, limit: 1, offset: 1 },
    { op: "columnRange", name: "fit", rangeColumn: 1, limit: 1, offset: 99999 },
    { op: "columnRange", name: "over", rangeColumn: 1, limit: 1, offset: 0 },
    { op: "columnRange", name: "nested", rangeColumn: 2 },
    { op: "columnRange", name: "tagged", rangeColumn: 1 },
    { ...range, code: 'injected <- "secret-code"' },
    execute('View(data.frame(amount=c(1.231, 1.234, NA, Inf)), "snap")'),
  ];
  const viewID = String(requests.length);
  requests.push(
    {
      op: "columnRange", name: "snap", previewID: viewID, rangeColumn: 1,
      limit: 1, offset: 1, sortColumn: 1, descending: true,
      filters: [{ column: 1, op: "eq", value: "1.231" }],
    },
    execute([
      "cat(nrow(x), .subset2(x, 3L)[[2L]], .subset2(x, 3L)[[8L]], .subset2(x, 3L)[[1L]],",
      'rownames(x)[[1L]], exists("injected", inherits = FALSE), sep = "|")',
    ].join(" ")),
  );
  const [
    created, first, full, cached, bad, cachedAfter,
    text, grades, flags, fixed, blank, poles, empty,
    wideFirst, wideSecond, matrixColumn, fit, over, nested, tagged, refused, viewed, snap, state,
  ] = run(...requests);
  assert.ok(created.ok, created.error);
  assert.ok(first.ok, first.error);
  assert.equal(first.table.rows.length, 1);
  assert.equal(first.table.total, 4);
  assert.match(first.output, /read 2/);
  assert.equal(full.ok, true, full.error);
  assert.equal(full.output, "");
  assert.equal(full.log, "");
  assert.equal(full.table, undefined);
  // Group A would end at 9. The one-row page would be 1.231. The column is -4..100.
  assert.deepEqual(full.columnRange, {
    column: 3, rows: 8, numeric: true, valid: 4, missing: 2, excluded: 2,
    minimum: -4, maximum: 100,
  });
  assert.equal(cached.ok, true, cached.error);
  assert.equal(cached.output, "");
  assert.equal(cached.table.total, 4);
  assert.equal(cached.table.rows.length, 1);
  assert.equal(bad.ok, false, bad.error);
  assert.match(bad.error, /Invalid index/);
  assert.equal(bad.columnRange, undefined);
  assert.equal(cachedAfter.ok, true, cachedAfter.error);
  assert.equal(cachedAfter.output, "");
  assert.equal(cachedAfter.table.total, 4);
  assert.deepEqual(cachedAfter.table.rows, cached.table.rows);
  assert.deepEqual(text.columnRange, { column: 1, rows: 3, numeric: false });
  assert.equal(text.columnRange.minimum, undefined);
  assert.deepEqual(grades.columnRange, { column: 1, rows: 3, numeric: false });
  assert.equal(grades.columnRange.minimum, undefined);
  assert.deepEqual(flags.columnRange, { column: 1, rows: 3, numeric: false });
  assert.equal(flags.columnRange.minimum, undefined);
  assert.deepEqual(fixed.columnRange, {
    column: 1, rows: 3, numeric: true, valid: 3, missing: 0, excluded: 0,
    minimum: 3, maximum: 3,
  });
  assert.deepEqual(blank.columnRange, {
    column: 1, rows: 3, numeric: true, valid: 0, missing: 3, excluded: 0,
  });
  assert.equal(blank.columnRange.minimum, undefined);
  assert.equal(blank.columnRange.maximum, undefined);
  assert.deepEqual(poles.columnRange, {
    column: 1, rows: 3, numeric: true, valid: 0, missing: 0, excluded: 3,
  });
  assert.equal(poles.columnRange.minimum, undefined);
  assert.equal(poles.columnRange.maximum, undefined);
  assert.deepEqual(empty.columnRange, {
    column: 1, rows: 0, numeric: true, valid: 0, missing: 0, excluded: 0,
  });
  assert.equal(empty.columnRange.minimum, undefined);
  // The second row of each score is 1 and 3. Both columns keep their own ends.
  assert.deepEqual(wideFirst.columnRange, {
    column: 1, rows: 2, numeric: true, valid: 2, missing: 0, excluded: 0,
    minimum: 1, maximum: 2008,
  });
  assert.deepEqual(wideSecond.columnRange, {
    column: 3, rows: 2, numeric: true, valid: 2, missing: 0, excluded: 0,
    minimum: 3, maximum: 65008,
  });
  assert.deepEqual(matrixColumn.columnRange, {
    column: 2, rows: 2, numeric: true, valid: 1, missing: 1, excluded: 0,
    minimum: 9, maximum: 9,
  });
  assert.deepEqual(fit.columnRange, {
    column: 1, rows: 100000, numeric: true, valid: 100000, missing: 0, excluded: 0,
    minimum: -8, maximum: 2,
  });
  assert.equal(fit.columnRange.truncated, undefined);
  assert.equal(over.ok, true, over.error);
  assert.deepEqual(over.columnRange, { column: 1, rows: 100001, truncated: true });
  assert.equal(over.columnRange.minimum, undefined);
  assert.equal(over.columnRange.maximum, undefined);
  assert.equal(over.columnRange.valid, undefined);
  assert.equal(over.columnRange.numeric, undefined);
  assert.deepEqual(nested.columnRange, { column: 2, rows: 2, nested: true });
  assert.equal(nested.columnRange.minimum, undefined);
  assert.equal(nested.columnRange.numeric, undefined);
  assert.deepEqual(tagged.columnRange, { column: 1, rows: 2, numeric: false });
  assert.equal(tagged.columnRange.minimum, undefined);
  assert.equal(tagged.columnRange.maximum, undefined);
  assert.equal(refused.ok, false, refused.output);
  assert.match(refused.error, /does not run code/);
  assert.equal(refused.columnRange, undefined);
  assert.ok(viewed.ok, viewed.error);
  assert.equal(snap.ok, true, snap.error);
  assert.deepEqual(snap.columnRange, {
    column: 1, rows: 4, numeric: true, valid: 2, missing: 1, excluded: 1,
    minimum: 1.231, maximum: 1.234,
  });
  assert.equal(state.ok, true, state.error);
  assert.equal(state.output.replaceAll("\r\n", "\n").trim(), "8|-4|100|1.231|case-01|FALSE");
  const dumped = JSON.stringify([
    full.columnRange, text.columnRange, wideFirst.columnRange, nested.columnRange,
    tagged.columnRange, snap.columnRange,
  ]);
  assert.equal(dumped.includes("secret-keep"), false);
  assert.equal(dumped.includes("secret-nest"), false);
  assert.equal(dumped.includes("secret-code"), false);
  assert.equal(dumped.includes("zzzz-no-match"), false);
  assert.equal(dumped.includes("case-01"), false);
});
