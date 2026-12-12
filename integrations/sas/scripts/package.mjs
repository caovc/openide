import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { join } from "node:path";

const rid = process.argv[2] ?? "win-x64";
if (!["win-x64", "win-x86"].includes(rid)) throw new Error("Expected win-x64 or win-x86");
const project = join(import.meta.dirname, "..");
const output = join(project, "../../.artifacts/integrations/sas");
mkdirSync(output, { recursive: true });
const stage = mkdtempSync(join(output, ".publish-"));
const zip = "io.github.caovc.sas.zip";
try {
  execFileSync("dotnet", [
    "publish", "OpenIDE.Sas.csproj", "-c", "Release", "-r", rid,
    "--self-contained", "true", "-p:PublishSingleFile=true", "-p:IncludeNativeLibrariesForSelfExtract=true",
    "-p:SasPluginZip=" + join(stage, zip), "-o", join(stage, "package")
  ], { cwd: project, stdio: "inherit" });
  for (const file of ["OpenIDE.Sas.exe", "SAS-LICENSE.txt", "NOTICE.txt", "LICENSE.TXT", "THIRD-PARTY-NOTICES.TXT"]) {
    copyFileSync(join(stage, "package", file), join(output, file));
  }
  copyFileSync(join(stage, zip), join(output, zip));
  console.log(createHash("sha256").update(readFileSync(join(output, zip))).digest("hex"), zip);
} finally {
  rmSync(stage, { recursive: true, force: true });
}
