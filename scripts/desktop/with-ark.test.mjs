import assert from "node:assert/strict";
import { copyFile, mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { runProcess } from "../../.agents/skills/write-stable-tests/scripts/test-timing-lib.mjs";

// Exercise real Go embed resolution in a tiny module. Neither the workbench
// nor an R installation or a network download is needed.
test("with-ark overlays missing or existing inputs and removes only its private stage", async t => {
  const root = await mkdtemp(join(tmpdir(), "ark development test-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const scratch = join(root, "temporary files");
  await mkdir(scratch);
  const env = { ...process.env, TMPDIR: scratch, GOWORK: "off", GOFLAGS: "" };
  for (const key of ["GOOS", "GOARCH", "OPENIDE_TEST_R", "OPENIDE_TEST_R_PLUGIN", "OPENIDE_TEST_ARK_ADAPTER"]) {
    delete env[key];
  }
  const write = async (name, text, mode = 0o644) => {
    const path = join(root, name);
    await mkdir(dirname(path), { recursive: true });
    await writeFile(path, text, { mode });
  };
  const fixture = "desktop/internal/pluginservice";
  await write("scripts/desktop/desktop-go.sh", '#!/usr/bin/env bash\nset -eu\ncd desktop\nexec go "$@"\n', 0o755);
  await copyFile(new URL("with-ark.sh", import.meta.url), join(root, "scripts/desktop/with-ark.sh"));
  await write("integrations/go.mod", "module example.org/runtime\n");
  await write("integrations/go.sum", "");
  await write("integrations/r/rhome/fixture", "");
  await write("integrations/rcode/fixture", "");
  await write("integrations/r/language/package.mjs", `
    import { accessSync, mkdirSync, writeFileSync } from "node:fs";
    accessSync(new URL("../../rcode/fixture", import.meta.url));
    import { fileURLToPath } from "node:url";
    import { join } from "node:path";
    const out = fileURLToPath(new URL("../../../.artifacts/integrations/r-language/", import.meta.url));
    const plugin = join(out, "dev.lithe.test.fixture");
    mkdirSync(join(plugin, "bin"), {recursive: true});
    writeFileSync(join(plugin, "plugin.json"), "manifest");
    writeFileSync(join(plugin, "bin", process.platform === "win32" ? "openide-ark-lsp.exe" : "openide-ark-lsp"), "adapter");
    writeFileSync(join(out, "fixture.zip"), "archive");
    console.log(join(out, "fixture.zip"));
  `);
  await write("desktop/go.mod", "module example.org/dev\n\ngo 1.26\n");
  await write(fixture + "/embed.go", `//go:build dev && openide_bundled_plugin
package pluginservice
import _ "embed"
//go:embed bundled-plugin.json
var Manifest string
//go:embed bundled-plugin.zip
var Archive string
`);
  await write(fixture + "/embed_test.go", `//go:build vivahead && lithevisual
package pluginservice
import ("testing"; "os"; "path/filepath")
func TestOverlay(t *testing.T) {
  if Manifest != "manifest" || Archive != "archive" || os.Getenv("OPENIDE_TEST_R") != "1" { t.Fatal("missing test inputs") }
  for path, expected := range map[string]string{
    filepath.Join(os.Getenv("OPENIDE_TEST_R_PLUGIN"), "plugin.json"): Manifest,
    os.Getenv("OPENIDE_TEST_ARK_ADAPTER"): "adapter",
  } {
    data, err := os.ReadFile(path)
    if err != nil || string(data) != expected { t.Fatalf("bad file %s: %v", path, err) }
  }
}
`);
  await write("desktop/cmd/openide/main.go", `package main
import ("example.org/dev/internal/pluginservice"; "fmt"; "os")
func main() {
  fmt.Printf("%s %s %q %q", pluginservice.Manifest, pluginservice.Archive, os.Args[1:], os.Getenv("OPENIDE_TEST_R"))
}
`);
  async function invoke(args, success = true) {
    const result = await runProcess({ command: "bash", args: ["scripts/desktop/with-ark.sh", ...args],
      cwd: root, env, timeoutMs: 90000, maxCapturedBytes: 1024 * 1024 });
    assert.equal(result.timedOut, false, result.stderr);
    assert.equal(result.terminationConfirmed, true);
    assert.equal(result.code === 0, success, result.stdout + result.stderr);
    assert.deepEqual(await readdir(scratch), []);
    return result.stdout.trim();
  }
  assert.match(await invoke(["test", "-tags", "dev vivahead lithevisual", "-v", "-run", "^TestOverlay$", "./internal/pluginservice"]), /PASS: TestOverlay/);
  assert.deepEqual((await readdir(join(root, fixture))).sort(), ["embed.go", "embed_test.go"]);
  for (const ext of ["json", "zip"]) await write(fixture + "/bundled-plugin." + ext, "original " + ext);
  assert.equal(await invoke(["run", "-tags=dev,extra", "./cmd/openide", "-tags", "user flag"]), 'manifest archive ["-tags" "user flag"] ""');
  await invoke(["test", "-tags=dev", "./missing"], false);
  for (const ext of ["json", "zip"]) {
    assert.equal(await readFile(join(root, fixture, "bundled-plugin." + ext), "utf8"), "original " + ext);
  }
});
