// Build the native plugin and a Lithe install-from-disk archive. No downloads
// take place when an editor opens a document or validates the installation.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmodSync, cpSync, existsSync, mkdirSync, mkdtempSync,
  readFileSync, renameSync, rmSync, writeFileSync,
} from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const source = fileURLToPath(new URL(".", import.meta.url));
const artifacts = resolve(source, "../../../.artifacts");
const output = join(artifacts, "integrations", "r-language");
const id = "io.github.caovc.r";
const windows = process.platform === "win32";
const suffix = windows ? ".exe" : "";
// The desktop packs both Apple Silicon and Intel builds on a single host.
const arch = (process.env.OPENIDE_ARK_ARCH || process.arch).replace(/^amd64$/, "x64");
const target = `${windows ? "windows" : process.platform}-${arch}`;
const { version, sha256 } = JSON.parse(readFileSync(join(source, "ark.lock.json")));
if (!sha256[target]) throw new Error(`Unsupported Ark platform ${target}`);

function installArk(stage, plugin) {
  const local = process.env.OPENIDE_ARK_ZIP || join(artifacts, "r-env", arch === process.arch ? "ark.zip" : `ark-${target}.zip`);
  const archive = existsSync(local) ? resolve(local) : join(stage, "ark.zip");
  if (archive !== resolve(local)) {
    if (process.env.OPENIDE_ARK_ZIP) throw new Error(`Cannot find ${local}`);
    const url = `https://github.com/posit-dev/ark/releases/download/${version}/ark-${version}-${target}.zip`;
    execFileSync("curl", ["--fail", "--location", "--silent", "--show-error",
      "--connect-timeout", "20", "--max-time", "180", "--retry", "2", "--output", archive, url], { stdio: "inherit" });
  }
  const digest = createHash("sha256").update(readFileSync(archive)).digest("hex");
  if (digest !== sha256[target]) {
    throw new Error(`Expected Ark ${version} for ${target}, checksum mismatch for ${archive}`);
  }
  const bin = join(plugin, "bin");
  mkdirSync(bin);
  if (windows) {
    execFileSync("tar.exe", ["-xf", archive, "-C", bin], { stdio: "inherit" });
  } else {
    execFileSync("unzip", ["-q", archive, "-d", bin], { stdio: "inherit" });
  }
  chmodSync(join(bin, "ark" + suffix), 0o755);
  for (const name of ["LICENSE", "NOTICE"]) {
    renameSync(join(bin, name), join(plugin, "ARK-" + name));
  }
}

mkdirSync(output, { recursive: true });
const stage = mkdtempSync(join(output, ".build-"));
try {
  const plugin = join(stage, id);
  cpSync(join(source, id), plugin, { recursive: true });
  installArk(stage, plugin);
  const manifestPath = join(plugin, "plugin.json");
  const manifest = JSON.parse(readFileSync(manifestPath));
  const launch = manifest.languageServers[0].launch;
  launch.path += suffix;
  manifest.debugAdapters[0].launch.process.launch.path = launch.path;
  writeFileSync(manifestPath, JSON.stringify(manifest, null, 2) + "\n");
  const go = (args, stdio = "inherit") => execFileSync("go", args, {
    cwd: source,
    stdio,
    env: {
      ...process.env,
      CGO_ENABLED: "0",
      GOOS: windows ? "windows" : process.platform,
      GOARCH: arch === "x64" ? "amd64" : arch,
    },
  });
  // Unrelated desktop commits must not change the bytes of a released
  // adapter. The desktop verifies the installed package against its own ZIP.
  go(["build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", join(plugin, launch.path), "."]);
  for (const mod of ["github.com/go-zeromq/zmq4", "golang.org/x/sync", "golang.org/x/text"]) {
    const dir = go(["list", "-mod=readonly", "-m", "-f", "{{.Dir}}", mod], "pipe").toString().trim();
    cpSync(join(dir, "LICENSE"), join(plugin, mod.split("/").at(-1) + "-LICENSE"));
  }
  const zip = `${id}-${manifest.version}-${target}.zip`;
  if (windows) {
    execFileSync("tar.exe", ["-acf", zip, id], { cwd: stage });
  } else {
    execFileSync("zip", ["-qr", zip, id], { cwd: stage });
  }
  rmSync(join(output, id), { recursive: true, force: true });
  renameSync(plugin, join(output, id));
  renameSync(join(stage, zip), join(output, zip));
  console.log(join(output, zip));
} finally {
  rmSync(stage, { recursive: true, force: true });
}
