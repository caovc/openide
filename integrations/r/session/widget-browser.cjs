// Called by the Go integration test with a session-owned loopback URL.
// Chromium stays offline. Only the exact origin supplied by the test can
// serve responses, including scripts, styles and fonts.
const assert = require("node:assert/strict");
const { mkdir } = require("node:fs/promises");
const { join } = require("node:path");
const { chromium } = require("playwright");

async function center(locator) {
  await locator.waitFor({ state: "visible" });
  const box = await locator.boundingBox();
  assert.ok(box && box.width > 0 && box.height > 0, "empty interaction target");
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
}

async function drag(page, target, dx, dy) {
  const { x, y } = await center(target);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + dx, y + dy, { steps: 10 });
  await page.mouse.up();
}

async function resize(page, selector, width = 680) {
  const target = page.locator(selector).first();
  await target.waitFor({ state: "visible" });
  const before = (await target.boundingBox()).width;
  await page.setViewportSize({ width, height: 500 });
  // Check the rendered table, SVG or canvas, not just the host div.
  await page.waitForFunction(({ selector, before }) => {
    const r = document.querySelector(selector)?.getBoundingClientRect();
    return r && r.height > 0 && Math.abs(r.width - before) > 100 &&
      r.width > innerWidth - 160 && r.right <= innerWidth + 1;
  }, { selector, before });
  console.log("Rendered width", before, "→", (await target.boundingBox()).width);
}

async function dataTable(page) {
  const rows = page.locator("table.dataTable tbody tr");
  await rows.first().waitFor();
  assert.equal(await rows.count(), 10);
  const firstID = id => page.waitForFunction(want =>
    document.querySelector("table.dataTable tbody td")?.textContent.trim() === want, id);
  await firstID("1");
  await page.locator("table.dataTable thead th").nth(2).click();
  await firstID("33");
  await page.locator(".paginate_button.next, button.next").first().click();
  await firstID("23");
  await resize(page, "table.dataTable");
  await firstID("23");
  await page.locator("input[type=search]").fill("上海");
  await page.waitForFunction(() => document.querySelectorAll("table.dataTable tbody tr").length === 1);
  assert.deepEqual(await rows.locator("td").allTextContents(), ["1", "上海", "33"]);
  // The static fixture enables DT's Select extension. Default Shiny row
  // selection alone would have no effect in this standalone HTML document.
  await rows.locator("td").nth(1).click();
  await page.locator("table.dataTable tbody tr.selected").waitFor();
  console.log("10 rows, score ascending starts at 33, next page at 23, 上海 selected row 1");
}

async function scatter(page, kind) {
  const points = page.locator(".scatterlayer path.point");
  await points.first().waitFor();
  const count = kind === "plotly" ? 150 : 32;
  assert.equal(await points.count(), count);
  assert.equal(await page.locator(".legend .traces").count(), 3);
  // Leave room for the mode bar next to the title in the evidence image.
  await resize(page, ".js-plotly-plot svg.main-svg", 1120);
  const { x, y } = await center(points.nth(3));
  await page.mouse.move(x, y);
  const hover = page.locator(".hoverlayer .hovertext").first();
  await hover.waitFor();
  const text = (await hover.textContent()).trim();
  assert.ok(text, "empty Plotly tooltip");
  // ggplotly may already supply an explicit range before the first click.
  const span = await page.locator(".js-plotly-plot").evaluate(plot => {
    const [low, high] = plot.layout.xaxis.range;
    return high - low;
  });
  await page.locator('[data-title="Zoom in"]').first().click();
  await page.waitForFunction(before => {
    const axis = document.querySelector(".js-plotly-plot").layout.xaxis;
    return !axis.autorange && axis.range[1] - axis.range[0] < before;
  }, span);
  console.log(count, "points, hovered", text, "and zoomed in");
}

async function timeSeries(page) {
  const left = page.locator(".dygraph-rangesel-zoomhandle").first();
  await left.waitFor();
  await resize(page, ".dygraphs canvas");
  const { x, y } = await center(page.locator(".dygraphs"));
  await page.mouse.move(x, y);
  await page.waitForFunction(() => HTMLWidgets.find(".dygraphs").dygraph.getSelection() >= 0);
  const legend = (await page.locator(".dygraph-legend").innerText()).trim();
  assert.ok(legend, "empty time series legend");
  const start = await page.evaluate(() => HTMLWidgets.find(".dygraphs").dygraph.xAxisRange()[0]);
  await drag(page, left, 100, 0);
  await page.waitForFunction(before => {
    const graph = HTMLWidgets.find(".dygraphs").dygraph;
    return graph.isZoomed("x") && graph.xAxisRange()[0] > before;
  }, start);
  console.log("Hovered", legend, "and narrowed the date range");
}

async function sankey(page) {
  const node = page.locator(".node").filter({ hasText: "Browse" }).locator("rect");
  await node.waitFor();
  assert.equal(await page.locator(".node").count(), 5);
  assert.equal(await page.locator("path.link").count(), 5);
  await resize(page, ".sankeyNetwork svg");
  const before = await center(node);
  await drag(page, node, 0, -25);
  assert.ok((await center(node)).y < before.y - 5, "Sankey node did not move");
  console.log("5 nodes, 5 links, dragged Browse upward");
}

const checks = { dt: dataTable, plotly: scatter, ggplotly: scatter, dygraphs: timeSeries, networkD3: sankey };

// Shiny needs a live WebSocket. Allow only the captured app's origin for
// both transports and do not relax the static-widget checks below.
async function shiny(browser, kind, url, embedded) {
  const context = await browser.newContext({
    viewport: { width: 840, height: 580 }, locale: "zh-CN", serviceWorkers: "block",
  });
  context.setDefaultTimeout(12000);
  const errors = [];
  if (!embedded) {
    await context.route("**/*", route => {
      if (new URL(route.request().url()).origin === url.origin) return route.continue();
      errors.push("Unexpected HTTP origin");
      return route.abort();
    });
    await context.routeWebSocket(/.*/, socket => {
      if (new URL(socket.url()).origin === "ws://" + url.host) {
        socket.connectToServer();
      } else {
        errors.push("Unexpected WebSocket origin");
        return socket.close();
      }
    });
  }
  const page = await context.newPage();
  page.on("pageerror", error => errors.push(error.message));
  const response = await page.goto(url.href, { waitUntil: "load" });
  assert.equal(response?.status(), 200);
  if (kind === "shiny-demo") {
    const result = value => page.waitForFunction(
      expected => document.getElementById("result")?.textContent.trim() === expected, value);
    await result("40");
    assert.equal(await page.locator("#n").inputValue(), "20");
    await page.locator("#n").fill("21");
    await result("42");
    console.log("20 → 40, 21 → 42");
  } else {
    const chart = page.locator("#distPlot img");
    await chart.waitFor();
    const before = await chart.getAttribute("src");
    assert.ok(before?.length > 100);
    const bins = page.locator("#bins");
    const initial = await bins.inputValue();
    await page.locator(".irs-line").first().click({ position: { x: 27, y: 4 }, force: true });
    await page.waitForFunction(previous => {
      const src = document.querySelector("#distPlot img")?.getAttribute("src");
      return src?.length > 100 && src !== previous;
    }, before);
    const changed = await bins.inputValue();
    assert.notEqual(changed, initial);
    console.log("Histogram updated from", initial, "to", changed, "bins");
  }
  const dir = process.env.OPENIDE_WIDGET_SCREENSHOTS;
  if (dir) {
    await mkdir(dir, { recursive: true });
    await page.screenshot({ path: join(dir, kind + ".png"), fullPage: true });
  }
  if (kind === "shiny-demo") {
    await page.locator("#stop").click();
    // Wait for the server to acknowledge the click before closing the tab.
    await page.locator("#shiny-disconnected-overlay").waitFor({ state: "attached" });
  }
  assert.deepEqual(errors, []);
  await context.close();
}

async function verify(browser, kind, url) {
  const context = await browser.newContext({
    viewport: { width: 960, height: 640 }, offline: true, serviceWorkers: "block",
  });
  context.setDefaultTimeout(7000);
  const errors = [];
  await context.route("**/*", async route => {
    const request = route.request();
    const target = new URL(request.url());
    if (target.origin !== url.origin || target.protocol !== "http:" || request.method() !== "GET") {
      errors.push("Blocked a request outside the widget site");
      return route.abort("blockedbyclient");
    }
    // Never follow a redirect in Node outside the browser's route checks.
    try {
      const response = await route.fetch({ maxRedirects: 0, timeout: 5000 });
      if (!response.ok()) {
        errors.push("Widget resource returned HTTP " + response.status());
        return route.abort();
      }
      await route.fulfill({ response });
    } catch (error) {
      errors.push(error.message);
      await route.abort();
    }
  });
  const page = await context.newPage();
  page.on("pageerror", error => errors.push(error.message));
  page.on("requestfailed", request => errors.push(request.failure()?.errorText));
  page.on("console", event => { if (event.type() === "error") errors.push(event.text()); });
  // Plotly loads several megabytes through Playwright's offline route.
  // Give the initial load its own deadline within the same 25 s check.
  // Keep the shorter limits for individual fetches and interactions.
  const started = performance.now();
  try {
    await page.goto(url.href, { waitUntil: "load", timeout: 15000 });
  } finally {
    console.log("Initial load", Math.round(performance.now() - started), "ms,", errors.length, "resource or script errors");
  }
  assert.deepEqual(errors, []);
  await checks[kind](page, kind);
  if (process.env.OPENIDE_WIDGET_SCREENSHOTS) {
    const dir = process.env.OPENIDE_WIDGET_SCREENSHOTS;
    await mkdir(dir, { recursive: true });
    await page.screenshot({ path: join(dir, kind + ".png") });
  }
  assert.deepEqual(errors, []);
}

async function main() {
  const [kind, input] = process.argv.slice(2);
  const live = kind === "shiny-demo" || kind === "shiny-hello";
  assert.ok(process.argv.length === 4 && (live || Object.hasOwn(checks, kind)), "Expected a widget kind and loopback URL");
  const url = new URL(input);
  const proxy = process.env.OPENIDE_TEST_SHINY_PROXY;
  const args = ["--disable-background-networking", "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"];
  if (proxy) {
    assert.ok(live && /^127\.0\.0\.1:[1-9][0-9]{3,4}$/.test(proxy) &&
      /^http:\/\/shiny-[a-f0-9]{32}\.invalid\/$/.test(input), "Expected an isolated Shiny page");
    args.push("--proxy-server=socks5://" + proxy, "--proxy-bypass-list=<-loopback>",
      "--force-webrtc-ip-handling-policy=disable_non_proxied_udp");
  } else {
    assert.ok(url.protocol === "http:" && url.hostname === "127.0.0.1" && Number(url.port) > 0 &&
      !url.username && !url.password, "Expected an HTTP widget on a loopback port");
  }
  const browser = await chromium.launch({
    headless: true, timeout: 10000, executablePath: process.env.OPENIDE_TEST_CHROMIUM || undefined,
    args,
  });
  let timer;
  try {
    console.log("Chromium", browser.version(), kind);
    await Promise.race([
      live ? shiny(browser, kind, url, Boolean(proxy)) : verify(browser, kind, url),
      new Promise((_, reject) => { timer = setTimeout(() => reject(new Error("Widget check timed out")), 25000); }),
    ]);
    console.log(kind, "PASS");
  } finally {
    clearTimeout(timer);
    await browser.close();
  }
}

main().catch(error => {
  // The private URL includes a per-viewer token.
  console.error(String(error).replace(/https?:\/\/[^\s"']+/g, "[widget URL]"));
  process.exitCode = 1;
});
