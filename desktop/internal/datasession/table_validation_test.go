package datasession

import (
	"encoding/json"
	"testing"
)

func TestSessionTableMetadata(t *testing.T) {
	// Display and source positions differ on both axes. Names and labels
	// may repeat, but each sparse annotation has a unique local coordinate.
	const wire = `{"ok":true,"table":{"name":"patients","total":9,"offset":7,"totalColumns":13,"columnOffset":11,
		"columns":[{"name":"id","type":"integer"},{"name":"x","type":"list","nested":true}],
		"rows":[["11","list [2]"],["2","list [1]"]],"rowNames":["same","same"],
		"sourceRows":[11,2],"sourceTotal":11,
		"cellDetails":[{"row":1,"column":2,"text":"first"},{"row":2,"column":2,"text":"second"}]}}`
	page := func(t *testing.T) *Table {
		t.Helper()
		var r Response
		if err := json.Unmarshal([]byte(wire), &r); err != nil {
			t.Fatal(err)
		}
		return r.Table
	}
	for _, tc := range []struct {
		name   string
		change func(*Table)
	}{
		{"short row", func(p *Table) { p.Rows[1] = p.Rows[1][:1] }},
		{"extra cell", func(p *Table) { p.Rows[0] = append(p.Rows[0], nil) }},
		{"negative row offset", func(p *Table) { p.Offset = -1 }},
		{"negative column offset", func(p *Table) { p.ColumnOffset = -1 }},
		{"row window exceeds total", func(p *Table) { p.Total-- }},
		{"column window exceeds total", func(p *Table) { p.TotalColumns-- }},
		{"missing row name", func(p *Table) { p.RowNames = p.RowNames[:1] }},
		{"extra row name", func(p *Table) { p.RowNames = append(p.RowNames, "orphan") }},
		{"incomplete source mapping", func(p *Table) { p.SourceRows = p.SourceRows[:1] }},
		{"long source mapping", func(p *Table) { p.SourceRows = append(p.SourceRows, 3) }},
		{"zero source row", func(p *Table) { p.SourceRows[1] = 0 }},
		{"negative source row", func(p *Table) { p.SourceRows[0] = -1 }},
		{"source row outside original", func(p *Table) { p.SourceRows[0] = 12 }},
		{"same source twice", func(p *Table) { p.SourceRows[1] = 11 }},
		{"source read without positions", func(p *Table) { p.DrillToken = "token"; p.SourceRows = nil }},
		{"zero detail row", func(p *Table) { p.CellDetails[0].Row = 0 }},
		{"absolute detail row", func(p *Table) { p.CellDetails[0].Row = 8 }},
		{"zero detail column", func(p *Table) { p.CellDetails[0].Column = 0 }},
		{"absolute detail column", func(p *Table) { p.CellDetails[0].Column = 13 }},
		{"ambiguous detail", func(p *Table) { p.CellDetails[0].Row = 2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := page(t)
			tc.change(p)
			if validate("", &Response{OK: true, Table: p}) == nil {
				t.Fatal("accepted a malformed root page")
			}
			if validate("", &Response{OK: true, Drill: &TableDrill{Table: p}}) == nil {
				t.Fatal("accepted a malformed child page")
			}
		})
	}
	p := page(t)
	for _, valid := range []*Table{
		p,
		{},
		{Total: 2, Rows: [][]*string{{}, {}}, SourceRows: []int{2, 1}},
		{TotalColumns: 1, Columns: []Column{{Name: "empty"}}},
		// Older bridges and filtered SAS pages have no source mapping.
		{Total: 1, Rows: [][]*string{{nil}}, TotalColumns: 1, Columns: []Column{{Name: "field", Label: "O'Brien & %"}}},
	} {
		if err := validate("", &Response{OK: true, Table: valid}); err != nil {
			t.Fatalf("valid page rejected: %v", err)
		}
	}
	p.SourceTotal = nil
	if err := validate("", &Response{OK: true, Table: p}); err != nil {
		t.Fatalf("used the filtered result count as a source bound: %v", err)
	}
}

func TestSessionTableMetadataBounds(t *testing.T) {
	// The first, 65th and last cells share bit positions in distinct
	// words. Cover the largest page without materializing cell text.
	row := make([]*string, 256)
	p := &Table{
		Total: 1000, TotalColumns: len(row), Columns: make([]Column, len(row)),
		Rows: make([][]*string, 1000), SourceRows: make([]int, 1000),
		CellDetails: []CellDetail{
			{Row: 1, Column: 1}, {Row: 1, Column: 64}, {Row: 1, Column: 65}, {Row: 1000, Column: 256},
		},
	}
	for i := range p.Rows {
		p.Rows[i] = row
		p.SourceRows[i] = 1 + 37*i%len(p.Rows)
	}
	reply := &Response{OK: true, Table: p}
	if err := validate("", reply); err != nil {
		t.Fatal(err)
	}
	for i, source := range p.SourceRows {
		if source != 1+37*i%len(p.Rows) {
			t.Fatal("validation reordered the source rows")
		}
	}
	p.SourceRows[999] = p.SourceRows[0]
	if validate("", reply) == nil {
		t.Fatal("accepted non-adjacent duplicate source rows")
	}
	p.SourceRows[999] = 1 + 37*999%len(p.Rows)
	p.CellDetails = append(p.CellDetails, CellDetail{Row: 1000, Column: 256})
	if validate("", reply) == nil {
		t.Fatal("accepted a duplicate annotation on the last cell")
	}
}
