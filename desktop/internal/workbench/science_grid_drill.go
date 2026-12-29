package workbench

import (
	"slices"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

const (
	gridDrillDepth   = 8
	gridDrillRows    = 50
	gridDrillColumns = 4
	// A preview of an unmatched source field is never an actionable kind.
	gridDrillUnverified = "unverified"
)

var nextGridDrill atomic.Uint64

// Each level stores its exact position, never the previous page's cells.
// Going back revalidates the root and reads the previous path again.
type gridDrillLevel struct {
	step                 datasession.DrillStep
	kind, name           string
	offset, columnOffset int
	selected             int
	record               *gridRecordRead // only the root of an off-window record drill
}

type gridDrill struct {
	columnLimit        int
	refocus            bool
	page               *datasession.Table
	client             *datasession.Client
	generation, serial uint64
	open, failed       bool
	levels             []gridDrillLevel
	answer             *datasession.TableDrill
	rows               ui.ListState
	targets            map[[2]int]string
}

func gridDrillKind(kind string) bool {
	return kind == "list" || kind == "data.frame" || kind == "matrix"
}

func (g *scienceGrid) drillUnverified(row, column int) bool {
	if g.page == nil || g.stale || g.page.Stale {
		return false
	}
	g.structure(row, column)
	return g.detail.drillKinds[[2]int{row, column}] == gridDrillUnverified
}

func (a *App) gridDrillTarget(g *scienceGrid, row, column int) (gridDrillLevel, bool) {
	page := g.page
	if page == nil || page.DrillToken == "" || page.PreviewID != "" || g.stale || page.Stale ||
		!a.gridProfileCanRead() || a.project.science.active() != &integrations.R ||
		row < 0 || row >= len(page.Rows) || len(page.SourceRows) != len(page.Rows) ||
		page.SourceRows[row] < 1 || page.SourceTotal != nil && page.SourceRows[row] > *page.SourceTotal ||
		column < 1 || column > len(page.Columns) || column > len(page.Rows[row]) || !page.Columns[column-1].Nested {
		return gridDrillLevel{}, false
	}
	g.structure(row, column)
	kind := g.detail.drillKinds[[2]int{row, column}]
	if !gridDrillKind(kind) {
		return gridDrillLevel{}, false
	}
	return gridDrillLevel{
		step: datasession.DrillStep{Row: page.SourceRows[row], Column: page.ColumnOffset + column},
		kind: kind, name: page.Columns[column-1].Name,
	}, true
}

func (a *App) openGridDrill(g *scienceGrid, level gridDrillLevel, send func(datasession.Request)) {
	if g.scrollPending() || a.project == nil || a.project.science.busy || send == nil {
		return
	}
	s := &a.project.science
	d := &gridDrill{page: g.page, client: s.client, generation: s.rGeneration, open: true, levels: []gridDrillLevel{level}}
	d.columnLimit = gridDrillColumns
	if g.viewport > 0 && g.viewport < 520 {
		d.columnLimit = 2
	}
	g.drill = d
	send(d.request())
}

func (d *gridDrill) current() *gridDrillLevel { return &d.levels[len(d.levels)-1] }

func (d *gridDrill) sourceToken() string {
	if r := d.levels[0].record; r != nil {
		return r.drillToken
	}
	return d.page.DrillToken
}

func (d *gridDrill) sourceCurrent(g *scienceGrid) bool {
	if g.stale || g.page == nil || g.page.Stale || d.page != g.page || len(d.levels) == 0 {
		return false
	}
	root := d.levels[0]
	r := root.record
	if r == nil {
		return true
	}
	return r.verified && g.recordReadCurrent(r) && r.client == d.client && r.drillToken != "" &&
		(g.page.DrillToken == "" || r.drillToken == g.page.DrillToken) &&
		root.step.Row == r.sourceRow && root.step.Column == r.number
}

func (d *gridDrill) request() datasession.Request {
	d.serial = nextGridDrill.Add(1)
	d.answer, d.targets, d.failed = nil, nil, false
	path := make([]datasession.DrillStep, len(d.levels))
	for i, level := range d.levels {
		path[i] = level.step
	}
	last := d.current()
	return datasession.Request{
		Op: "tableDrill", Name: d.page.Name, DrillToken: d.sourceToken(), DrillPath: path,
		Limit: gridDrillRows, ColumnLimit: d.columnLimit, Offset: last.offset, ColumnOffset: last.columnOffset,
		DrillSerial: d.serial, StableOnly: true, Silent: true,
	}
}

// Resolve navigation only against a cell offered by this exact page.
// Neither the rendered preview nor a duplicate field name is an address.
func (d *gridDrill) enter(step datasession.DrillStep, send func(datasession.Request)) {
	if !d.open || d.serial != 0 || d.answer == nil || len(d.levels) >= gridDrillDepth {
		return
	}
	child := gridDrillLevel{step: step}
	index := 0
	if page := d.answer.Table; page != nil {
		index = step.Row - page.Offset - 1
		column := step.Column - page.ColumnOffset - 1
		if step.Index != 0 || index < 0 || index >= len(page.Rows) || column < 0 || column >= len(page.Columns) {
			return
		}
		child.kind = d.targets[[2]int{index, column}]
		child.name = page.Columns[column].Name
	} else {
		index = step.Index - d.answer.Offset - 1
		if step.Row != 0 || step.Column != 0 || index < 0 || index >= len(d.answer.Items) {
			return
		}
		item := d.answer.Items[index]
		child.kind, child.name = item.Kind, item.Name
	}
	if !gridDrillKind(child.kind) {
		return
	}
	d.current().selected = index
	d.levels = append(d.levels, child)
	send(d.request())
}

func (d *gridDrill) back(send func(datasession.Request)) {
	if !d.open || d.serial != 0 || len(d.levels) <= 1 {
		return
	}
	d.levels = d.levels[:len(d.levels)-1]
	send(d.request())
}

func (d *gridDrill) session(p *project) bool {
	return p != nil && d.client != nil && p.science.client == d.client && p.science.rGeneration == d.generation &&
		p.science.active() == &integrations.R
}

func (a *App) pendingGridDrill(p *project, tab *scienceTableTab, req datasession.Request) *gridDrill {
	if p == nil || p != a.project || a.closingProject || tab == nil || p.science.tables.open[tab.member] != tab {
		return nil
	}
	g := &tab.grid
	d := g.drill
	if d == nil || !d.open || d.serial == 0 || req.DrillSerial != d.serial || !d.sourceCurrent(g) ||
		g.page != tab.page || !d.session(p) || g.page.Name != req.Name ||
		d.sourceToken() != req.DrillToken || len(req.DrillPath) != len(d.levels) {
		return nil
	}
	for i, level := range d.levels {
		if level.step != req.DrillPath[i] {
			return nil
		}
	}
	return d
}

func (a *App) postGridDrill(p *project, tab *scienceTableTab, req datasession.Request) {
	a.post(func(a *App) {
		d := a.pendingGridDrill(p, tab, req)
		if d == nil {
			return
		}
		if !p.science.busy && p.trust.allowed() {
			a.sendScienceTo(p, req, tab)
			if p.science.busy {
				return
			}
		}
		d.serial, d.failed = 0, true
	})
}

func (a *App) receiveGridDrill(p *project, tab *scienceTableTab, req datasession.Request, r datasession.Response) {
	d := a.pendingGridDrill(p, tab, req)
	if d == nil {
		return
	}
	d.serial = 0
	data := r.Drill
	if !r.OK || r.Interrupted || r.Error != "" || data == nil || data.Token != req.DrillToken ||
		!slices.Equal(data.Path, req.DrillPath) || data.Kind != d.current().kind || !validGridDrill(data, req) {
		d.failed = true
		return
	}
	d.answer = data
	d.rows = ui.ListState{}
	d.refocus = true
	if page := data.Table; page != nil && len(page.CellDetails) > 0 {
		d.targets = make(map[[2]int]string, len(page.CellDetails))
		for _, entry := range page.CellDetails {
			d.targets[[2]int{entry.Row - 1, entry.Column - 1}] = entry.DrillKind
		}
	}
}

func validGridDrill(data *datasession.TableDrill, req datasession.Request) bool {
	if data.Kind == "list" {
		if data.Table != nil || data.Offset != req.Offset || data.Total < req.Offset ||
			len(data.Items) != min(req.Limit, data.Total-data.Offset) {
			return false
		}
		for i, item := range data.Items {
			if item.Index != data.Offset+i+1 || item.Kind != "" && !gridDrillKind(item.Kind) {
				return false
			}
		}
		return true
	}
	p := data.Table
	if p == nil || p.Stale || p.Name != data.Kind || len(data.Items) != 0 ||
		p.Offset != req.Offset || p.Total < p.Offset || len(p.Rows) != min(req.Limit, p.Total-p.Offset) ||
		p.ColumnOffset != req.ColumnOffset || p.TotalColumns < p.ColumnOffset ||
		len(p.Columns) != min(req.ColumnLimit, p.TotalColumns-p.ColumnOffset) || len(p.SourceRows) != len(p.Rows) {
		return false
	}
	for i, row := range p.Rows {
		if len(row) != len(p.Columns) || p.SourceRows[i] != p.Offset+i+1 {
			return false
		}
	}
	for _, entry := range p.CellDetails {
		if entry.Row < 1 || entry.Row > len(p.Rows) || entry.Column < 1 || entry.Column > len(p.Columns) ||
			!p.Columns[entry.Column-1].Nested || !gridDrillKind(entry.DrillKind) {
			return false
		}
	}
	return true
}
