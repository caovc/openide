// Evaluated only in the opt-in WebKitGTK test, after the real page loads.
async function exercise(kind) {
  const one = selector => document.querySelector(selector);
  const all = selector => Array.from(document.querySelectorAll(selector));
  const report = result => {
    const signal = new Image();
    signal.hidden = true;
    document.body.appendChild(signal);
    signal.src = "/__openide_gtk_test__/" + result;
  };
  async function until(label, test) {
    const deadline = performance.now() + 8000;
    while (!test()) {
      if (performance.now() > deadline) throw new Error(label);
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
  }
  function mouse(target, type, x, y) {
    target.dispatchEvent(new MouseEvent(type, {
      clientX: x, clientY: y, bubbles: true, cancelable: true,
      view: window, button: 0, buttons: type === "mouseup" ? 0 : 1,
    }));
  }
  function drag(target, dx, dy, start = "mousedown") {
    const {left, top, width, height} = target.getBoundingClientRect();
    const x = left + width / 2, y = top + height / 2;
    mouse(target, start, x, y);
    mouse(document, "mousemove", x + dx, y + dy);
    mouse(document, "mouseup", x + dx, y + dy);
  }
  try {
    if (kind === "dt") {
      const rows = "table.dataTable tbody tr";
      const first = () => one(rows + " td")?.textContent.trim();
      await until("initial", () => all(rows).length === 10 && first() === "1");
      all("table.dataTable thead th")[2].click();
      await until("sort", () => first() === "33");
      one(".paginate_button.next, button.next").click();
      await until("next", () => first() === "23");
      const search = one("input[type=search]");
      search.focus();
      await until("focus", () => document.activeElement === search);
      search.value = "上海";
      search.dispatchEvent(new Event("input", { bubbles: true }));
      await until("search", () => all(rows).length === 1 &&
        all(rows + " td").map(cell => cell.textContent.trim()).join("/") === "1/上海/33");
      all(rows + " td")[1].click();
      await until("select", () => one(rows + ".selected"));
    } else if (kind === "plotly" || kind === "ggplotly") {
      const expected = kind === "plotly" ? 150 : 32;
      await until("points", () => all(".scatterlayer path.point").length === expected);
      const axis = () => one(".js-plotly-plot").layout.xaxis;
      const span = () => axis().range[1] - axis().range[0];
      const before = span();
      one('[data-title="Zoom in"]').click();
      await until("zoom", () => !axis().autorange && span() < before);
    } else if (kind === "dygraphs") {
      const handle = ".dygraph-rangesel-zoomhandle";
      await until("range", () => one(handle)?.getBoundingClientRect().width > 0);
      const plot = HTMLWidgets.find(".dygraphs").dygraph;
      const before = plot.xAxisRange()[0];
      // Dygraphs uses the browser dragstart event on its image handles.
      drag(one(handle), 100, 0, "dragstart");
      await until("dates", () => plot.xAxisRange()[0] > before);
    } else if (kind === "networkD3") {
      await until("network", () => all(".node").length === 5 && all("path.link").length === 5);
      const node = all(".node").find(n => n.textContent.includes("Browse")).querySelector("rect");
      const before = node.getBoundingClientRect().top;
      drag(node, 0, -25);
      await until("drag", () => node.getBoundingClientRect().top < before - 5);
    } else {
      throw new Error("unknown");
    }
    report("ok");
  } catch (err) {
    report("failed-" + err.message.replace(/[^a-zA-Z0-9-]+/g, "-").slice(0, 80));
  }
}
