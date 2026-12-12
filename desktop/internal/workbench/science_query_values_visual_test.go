//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
)

func TestVisualScienceQueryValues(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "zh-Hans")
	p := h.app.project
	cities := []string{"北京", "上海", "广州", "深圳", "杭州", "南京", "苏州", "成都", "武汉", "西安", "天津", "青岛", "长沙", "重庆", "厦门", "大连"}
	page := &datasession.Table{Name: "stations", Total: 3460, TotalColumns: 3, Columns: []datasession.Column{
		{Name: "station_id", Type: "integer"}, {Name: "城市", Type: "factor"}, {Name: "temperature", Type: "numeric"},
	}}
	for i, city := range cities {
		station, temp := strconv.Itoa(1382+i), strconv.FormatFloat(16.8+float64(i)*0.3, 'f', 1, 64)
		page.Rows = append(page.Rows, []*string{&station, &city, &temp})
	}
	h.app.showScienceTable(p, nil, page, datasession.Request{Op: "table", Name: page.Name})
	h.redraw()
	h.settleChain()
	tab := p.science.tables.recent
	g := &tab.grid
	g.openColumnQuery(2)
	g.filters[0].Op = "in"
	g.openQueryValues(0)
	request, ok := g.queryValuesRequest()
	if !ok {
		t.Fatal("missing city lookup")
	}
	h.app.receiveScienceFor(p, request, datasession.Response{OK: true, Values: cities, MoreValues: true}, nil, tab)
	h.redraw()
	h.settleChain()
	h.sendNamed("北京")
	h.sendNamed("杭州")
	h.settleChain()
	if len(g.values.selected) != 2 {
		t.Fatal("city list clicks did not update selection")
	}
	if err := window.Screenshot(filepath.Join(dir, "science-query-values-light-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
