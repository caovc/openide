package datasession

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestTablePinProjection(t *testing.T) {
	a := Column{Name: "city", Type: "character"}
	b := Column{Name: "score", Type: "integer", Label: "final"}
	req := Request{Op: "table", Name: "visits", ColumnOffset: 5, ColumnLimit: 1,
		PinColumns: []PinRequest{{2, a}, {4, b}}}
	raw := `{"name":"visits","total":2,"totalColumns":8,"columnOffset":5,"columns":[{"name":"city","type":"character"}],"rows":[["Riga"],["Paris"]],"pinVersion":1,"pinColumns":[{"column":2,"field":{"name":"city","type":"character"},"values":[null,"Oslo"]},{"column":4,"field":{"name":"score","type":"integer","label":"final"},"values":["4","5"]}]}`
	var page Table
	if err := json.Unmarshal([]byte(raw), &page); err != nil {
		t.Fatal(err)
	}
	req.acceptTablePins(&page)
	if len(page.PinColumns) != 2 || page.PinColumns[0].Values[0] != nil || *page.PinColumns[1].Values[1] != "5" {
		t.Fatalf("pin columns %+v", page.PinColumns)
	}
	smaller := page
	smaller.PinColumns = smaller.PinColumns[1:]
	req.acceptTablePins(&smaller)
	if len(smaller.PinColumns) != 1 {
		t.Fatal("partial projection lost an exact match")
	}
	for _, change := range []func(*Table){
		func(p *Table) { p.PinVersion = 0 },
		func(p *Table) { p.Name = "other" },
		func(p *Table) { p.PreviewID = "elsewhere" },
		func(p *Table) { p.PinColumns[1].Column = 6 },
		func(p *Table) { p.PinColumns[1].Column = 9 },
		func(p *Table) { p.PinColumns[0].Column = 4 },
		func(p *Table) { p.PinColumns[1].Field.Label = "changed" },
		func(p *Table) { p.PinColumns[0].Values = nil },
		func(p *Table) { p.PinColumns[0].Values = []*string{nil} },
		func(p *Table) { s := strings.Repeat("x", 1<<20); p.PinColumns[0].Values = []*string{nil, &s} },
		func(p *Table) { slices.Reverse(p.PinColumns) },
	} {
		bad := page
		bad.PinColumns = slices.Clone(page.PinColumns)
		change(&bad)
		req.acceptTablePins(&bad)
		if len(bad.PinColumns) != 0 || *bad.Rows[0][0] != "Riga" {
			t.Fatalf("invalid extra fields changed a page: %+v", bad.PinColumns)
		}
	}
}
