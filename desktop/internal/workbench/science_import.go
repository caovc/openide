package workbench

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

type scienceImportKind int

const (
	importUnsupported scienceImportKind = iota
	importDelimited
	importExcel
	importSQLite
	importHaven
)

// Both entry points accept only project-relative file names. R checks the
// actual file and its resolved path again when it opens it.
func scienceImportLocal(path string) bool {
	return filepath.IsLocal(path) && filepath.ToSlash(filepath.Clean(path)) == path &&
		!strings.ContainsAny(path, "\\:") && strings.IndexFunc(path, unicode.IsControl) < 0
}

func scienceImportSource(path string) scienceImportKind {
	if !scienceImportLocal(path) {
		return importUnsupported
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv", ".tsv", ".txt", ".psv":
		return importDelimited
	case ".xls", ".xlsx":
		return importExcel
	case ".db", ".sqlite", ".sqlite3":
		return importSQLite
	case ".sas7bdat", ".xpt", ".sav", ".zsav", ".dta":
		return importHaven
	}
	return importUnsupported
}

type scienceImportSettings struct {
	path, name, delimiter, encoding, markers, sheet, cellRange, table string
	catalogFile, catalogEncoding                                      string
	skipRows, decimal                                                 string
	header                                                            bool
	limit                                                             int
	typeRevision, projectionRevision                                  uint64
}

type scienceImportDraft struct {
	scienceImportSettings
	seen, sent                          scienceImportSettings
	generation, trustRevision           uint64
	client                              *datasession.Client
	token                               uint64
	pending                             string
	browsing, cancelling, closing, open bool
	previewAt                           time.Duration
	fields                              ui.ListState
	problem                             string

	sheets     []string
	columns    []datasession.Column
	classes    []string
	explicit   bool
	db         *datasession.Connection
	expanded   int
	catalog    ui.TreeState
	projection scienceImportProjection
	showSQL    bool
	sql        scienceTranscript
	preview    *datasession.ImportPreview
	notice     string
	grid       scienceGrid
	code       scienceTranscript
}

// A token belongs to just one in-flight request. A new draft, even for the
// same file and connection number, cannot receive a previous draft's reply.
var scienceImportToken atomic.Uint64

func newScienceImportDraft(p *project, path string) *scienceImportDraft {
	s := &p.science
	d := &scienceImportDraft{client: s.client, generation: s.rGeneration, trustRevision: p.trust.revision, expanded: -1, open: true}
	d.path = path
	d.resetSource()
	return d
}

func (d *scienceImportDraft) resetSource() {
	path := d.path
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if name == "" || path == "" {
		name = "imported"
	}
	d.scienceImportSettings = scienceImportSettings{path: path, name: name, delimiter: ",", decimal: ".", encoding: "UTF-8", markers: "NA", header: true, limit: 20}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt":
		d.delimiter = "auto"
	case ".tsv":
		d.delimiter = "\t"
	case ".psv":
		d.delimiter = "|"
	}
	if scienceImportSource(path) == importHaven {
		d.encoding, d.markers = "", ""
	}
	d.seen = d.scienceImportSettings
	d.sheets = nil
	d.projection, d.showSQL = scienceImportProjection{}, false
	d.clearColumns()
	d.clearPreview()
	d.problem = ""
}

func (d *scienceImportDraft) clearColumns() {
	d.columns, d.classes, d.explicit = nil, nil, false
	d.fields = ui.ListState{}
	if d.db == nil {
		d.projection = scienceImportProjection{}
	}
}

func (d *scienceImportDraft) clearPreview() {
	if d.code.code != nil && d.code.code.cancel != nil {
		d.code.code.cancel()
	}
	d.preview, d.notice = nil, ""
	d.code = scienceTranscript{wrap: true}
	d.sql = scienceTranscript{wrap: true}
	d.grid = scienceGrid{}
}

func (d *scienceImportDraft) disconnect() {
	d.db, d.table, d.expanded = nil, "", -1
	d.catalog = ui.TreeState{}
	d.projection, d.showSQL, d.previewAt = scienceImportProjection{}, false, 0
	d.clearPreview()
	d.seen = d.scienceImportSettings
}

// A new delimiter, header, sheet or range can move fields. Never apply the
// previous column positions to a different layout.
func (d *scienceImportDraft) edited() bool {
	old := d.seen
	if old == d.scienceImportSettings {
		return false
	}
	if old.path != d.path {
		d.resetSource()
		return true
	}
	if old.delimiter != d.delimiter || old.header != d.header || old.sheet != d.sheet || old.cellRange != d.cellRange || old.skipRows != d.skipRows ||
		old.catalogFile != d.catalogFile || old.catalogEncoding != d.catalogEncoding ||
		old.encoding != d.encoding {
		d.clearColumns()
	}
	d.seen = d.scienceImportSettings
	d.clearPreview()
	d.problem = ""
	return true
}

func (d *scienceImportDraft) ready() bool {
	return d.preview != nil && d.sent == d.scienceImportSettings && d.pending == "" && !d.browsing
}

// Both readers skip physical rows. Excel's maximum row number is 2^20.
func (d *scienceImportDraft) skipCount() (int, bool) {
	value := strings.TrimSpace(d.skipRows)
	if value == "" {
		return 0, true
	}
	n, err := strconv.ParseUint(value, 10, 20)
	return int(n), err == nil && (n == 0 || d.cellRange == "")
}

func (d *scienceImportDraft) request(commit bool) datasession.Request {
	kind := scienceImportSource(d.path)
	if kind == importUnsupported || strings.TrimSpace(d.name) == "" || (commit && !d.ready()) {
		return datasession.Request{}
	}
	if kind == importSQLite {
		if d.db == nil {
			if commit {
				return datasession.Request{}
			}
			return datasession.Request{Op: "connectionOpen", Path: d.path}
		}
		names := d.selectedColumns()
		if d.table == "" || d.db.Path != d.path || len(names) == 0 {
			return datasession.Request{}
		}
		req := datasession.Request{Op: "connectionPreview", Connection: d.db.ID, Table: d.table, Name: d.name, Limit: d.limit, SelectedColumns: &names}
		if commit {
			req.Op, req.Limit = "connectionImport", 0
		}
		return req
	}
	options := &datasession.ImportOptions{Header: d.header, NAStrings: []string{}, SampleRows: d.limit}
	if kind == importExcel || kind == importDelimited {
		skip, ok := d.skipCount()
		if !ok || d.emptySelection() {
			return datasession.Request{}
		}
		options.Skip = skip
		if d.projection.count < len(d.projection.checked) {
			if len(d.columns) != len(d.projection.checked) {
				return datasession.Request{}
			}
			options.Fields = make([]datasession.ImportField, len(d.columns))
			for i, column := range d.columns {
				options.Fields[i] = datasession.ImportField{Name: column.Name, Keep: d.projection.checked[i]}
			}
		}
	}
	if d.markers != "" {
		options.NAStrings = strings.Split(d.markers, ",")
	}
	if d.explicit {
		options.ColClasses = slices.Clone(d.classes)
	}
	switch kind {
	case importHaven:
		options = &datasession.ImportOptions{Header: true, NAStrings: []string{}, SampleRows: d.limit}
		if d.catalogFile != "" {
			if !d.acceptsSASCatalog(d.catalogFile) {
				return datasession.Request{}
			}
			options.CatalogFile, options.CatalogEncoding = d.catalogFile, strings.TrimSpace(d.catalogEncoding)
		}
		if !strings.EqualFold(filepath.Ext(d.path), ".xpt") {
			options.Encoding = strings.TrimSpace(d.encoding)
		}
	case importExcel:
		options.Sheet, options.Range = d.sheet, d.cellRange
	default:
		options.Delimiter, options.Decimal, options.Encoding = d.delimiter, d.decimal, d.encoding
	}
	req := datasession.Request{Op: "importPreview", Path: d.path, Name: d.name, ImportOptions: options}
	if commit {
		req.Op = "importData"
	}
	return req
}

func (a *App) canOpenScienceImport(p *project) bool {
	return a.canSwitchScienceProfile(p) && p.science.imports == nil && p.science.active() == &integrations.R &&
		p.scienceProfile() == &integrations.R && p.ctx != nil && p.ctx.Err() == nil
}

func (a *App) openScienceImport(p *project, path string) {
	if !a.canOpenScienceImport(p) || (path != "" && scienceImportSource(path) == importUnsupported) {
		return
	}
	s := &p.science
	generation, client := s.rGeneration, s.client
	a.requireProjectTrust(p, func() {
		if !a.canOpenScienceImport(p) || !p.trust.allowed() || generation != s.rGeneration || client != s.client {
			return
		}
		d := newScienceImportDraft(p, path)
		s.imports = d
		if path != "" {
			a.previewScienceImport(p, d)
		}
	})
}

func (a *App) currentScienceImport(p *project, d *scienceImportDraft) bool {
	return p != nil && p == a.project && d != nil && p.science.imports == d && p.science.rGeneration == d.generation &&
		p.science.client == d.client && p.science.active() == &integrations.R && p.scienceProfile() == &integrations.R &&
		p.trust.allowed() && p.trust.revision == d.trustRevision && p.remote == nil && !p.standalone && !a.documentOnly && p.ctx != nil && p.ctx.Err() == nil
}

func (a *App) canSendScienceImport(p *project, d *scienceImportDraft) bool {
	return a.currentScienceImport(p, d) && a.canSwitchScienceProfile(p) && d.pending == "" && !d.browsing
}

func (a *App) previewScienceImport(p *project, d *scienceImportDraft) {
	if !a.canSendScienceImport(p, d) {
		return
	}
	d.edited()
	d.clearPreview()
	req := d.request(false)
	if req.Op == "" {
		a.operationRejected("science_import", "invalid_options")
		d.problem = i18n.Shared(a.language(), "desktop.science.import.invalid")
		if _, ok := d.skipCount(); !ok {
			d.problem = i18n.Shared(a.language(), "desktop.science.import.skipInvalid")
		}
		return
	}
	// Publish startup state separately. A first preview must not swallow
	// the console banner, built-ins or completion index.
	if p.science.client == nil {
		req = datasession.Request{Op: "start"}
	}
	a.sendScienceImport(p, d, req)
}

func (a *App) sendScienceImport(p *project, d *scienceImportDraft, req datasession.Request) {
	if req.Op == "" || !a.canSendScienceImport(p, d) {
		return
	}
	req.ImportToken, req.Silent = scienceImportToken.Add(1), true
	d.previewAt = 0
	d.pending, d.token, d.sent, d.problem = req.Op, req.ImportToken, d.scienceImportSettings, ""
	a.sendScience(p, req)
	d.client = p.science.client
}

func (a *App) closeScienceImport(p *project, d *scienceImportDraft, exit bool) {
	if !a.canSendScienceImport(p, d) {
		return
	}
	d.clearPreview()
	if d.db != nil {
		d.closing = exit
		a.sendScienceImport(p, d, datasession.Request{Op: "connectionClose", Connection: d.db.ID})
		return
	}
	if exit {
		p.science.imports = nil
	}
}

func (a *App) confirmScienceImport(p *project, d *scienceImportDraft) {
	if !a.canSendScienceImport(p, d) || !d.ready() || len(a.prompts.queue) > 0 {
		return
	}
	lang := a.language()
	token, preview, snapshot := d.token, d.preview, slices.Clone(p.science.objects)
	var first *datasession.Object
	if len(snapshot) > 0 {
		first = &p.science.objects[0]
	}
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title:   i18n.Shared(lang, "desktop.science.import.replaceTitle"),
		text:    i18n.SharedFormat(lang, "desktop.science.import.replaceText", map[string]string{"name": d.name}),
		actions: []string{i18n.Shared(lang, "desktop.science.import.replace"), i18n.Shared(lang, "ui.cancel")},
		onAnswer: func(choice *int) {
			if choice == nil || *choice != 0 || !a.currentScienceImport(p, d) {
				return
			}
			if !a.canSendScienceImport(p, d) || !d.ready() || token != d.token || d.preview != preview ||
				!slices.Equal(snapshot, p.science.objects) || first != nil && &p.science.objects[0] != first {
				a.operationRejected("science_import", "stale_snapshot")
				d.problem = i18n.Shared(a.language(), "desktop.science.import.changed")
				return
			}
			req := d.request(true)
			req.Replace = true
			a.sendScienceImport(p, d, req)
		},
	})
}

func scienceImportIntegerNotice(lang i18n.Language, sample *datasession.ImportPreview) string {
	if len(sample.TextColumns) == 0 {
		return ""
	}
	return i18n.SharedFormat(lang, "desktop.science.import.wideInteger", map[string]string{
		"columns": truncateDisplayText(strings.Join(sample.TextColumns, ", "), 140),
	})
}

// The display type is the last inferred sample. Keep automatic columns
// independent of overrides so the full file can still change their type.
func (d *scienceImportDraft) inferredType(i int) string {
	kind := d.columns[i].Type
	if scienceImportSource(d.path) == importExcel {
		switch kind {
		case "character":
			return "text"
		case "integer":
			return "numeric"
		}
	}
	return kind
}

func (d *scienceImportDraft) setType(i int, kind string) {
	if d.classes[i] == kind {
		return
	}
	d.classes[i] = kind
	d.explicit = slices.ContainsFunc(d.classes, func(c string) bool { return c != "auto" })
	d.typeRevision++
}

func (d *scienceImportDraft) acceptPreview(sample *datasession.ImportPreview, lang i18n.Language) bool {
	if sample == nil || sample.Code == "" || len(sample.Rows) != sample.Sampled || sample.Sampled > d.limit ||
		len(sample.Columns) == 0 || len(sample.Columns) > 256 {
		return false
	}
	for _, row := range sample.Rows {
		if len(row) != len(sample.Columns) {
			return false
		}
	}
	switch scienceImportSource(d.path) {
	case importHaven:
		if (sample.CatalogColumns > 0) != (d.catalogFile != "") || sample.CatalogColumns > len(sample.Columns) {
			return false
		}
	case importDelimited:
		// Freeze the concrete separator shown by the preview. A changed
		// file must not silently trigger another guess at import time.
		if d.delimiter == "auto" {
			switch sample.Delimiter {
			case ",", "\t", ";", "|":
				d.delimiter = sample.Delimiter
			default:
				return false
			}
		} else if sample.Delimiter != "" && sample.Delimiter != d.delimiter {
			return false
		}
	case importSQLite:
		if !d.matchesSQLitePreview(sample) {
			return false
		}
	case importExcel:
		if sample.Sheet == "" || !slices.Contains(sample.Sheets, sample.Sheet) || d.sheet != "" && d.sheet != sample.Sheet {
			return false
		}
		d.sheets, d.sheet = sample.Sheets, sample.Sheet
	}
	if d.db == nil {
		if !d.acceptSourceColumns(sample) {
			return false
		}
		if !d.explicit {
			d.classes = make([]string, len(d.columns))
			for i := range d.columns {
				d.classes[i] = "auto"
			}
		} else if len(d.classes) != len(d.columns) {
			return false
		}
	}
	d.seen, d.sent = d.scienceImportSettings, d.scienceImportSettings
	d.preview = sample
	d.notice = scienceImportIntegerNotice(lang, sample)
	if sample.CatalogColumns > 0 && d.catalogFile != "" {
		d.notice = i18n.SharedFormat(lang, "desktop.science.sasCatalog.matched", map[string]string{"count": strconv.Itoa(sample.CatalogColumns)})
	}
	d.grid.accept(&datasession.Table{Name: d.name, Rows: sample.Rows, Columns: sample.Columns, Total: sample.Sampled, TotalColumns: len(sample.Columns)}, datasession.Request{}, lang)
	d.grid.columns[0].Title = i18n.Shared(lang, "desktop.scienceGrid.index")
	for i := 1; i < len(d.grid.columns); i++ {
		d.grid.columns[i].Title = d.grid.titles[i]
	}
	d.code.wrap = true
	d.code.sync(sample.Code, "")
	d.sql.sync(sample.SQL, "")
	return true
}

// Startup and completed assignments use normal object/console publication.
// Samples and database catalogs stay local to this dialog.
func (a *App) receiveScienceImport(p *project, req datasession.Request, r datasession.Response, err error) bool {
	if req.ImportToken == 0 {
		return false
	}
	s, lang := &p.science, a.language()
	d := s.imports
	if !a.currentScienceImport(p, d) || req.ImportToken != d.token || req.Op != d.pending {
		return err == nil
	}
	cancelled := d.cancelling
	d.pending, d.cancelling = "", false
	if err != nil {
		d.disconnect()
		d.client, d.closing = nil, false
		d.problem = scienceSessionError(lang, s.active(), s.launcher, r, err)
		return false
	}
	if r.Interrupted || cancelled {
		d.clearPreview()
		d.problem = i18n.Shared(lang, "desktop.science.interrupted")
		return true
	}
	commit := req.Op == "importData" || req.Op == "connectionImport"
	if !r.OK {
		if commit && !req.Replace && r.ErrorCode == "importObjectExists" && d.ready() {
			a.confirmScienceImport(p, d)
			return true
		}
		a.operationRejected("science_import", "session_rejected")
		// A blank cover sheet can fail to preview. Keep a way to select
		// another sheet, without accepting the failed result as a sample.
		if req.Op == "importPreview" && d.sent == d.scienceImportSettings && req.Path == d.path &&
			scienceImportSource(d.path) == importExcel && len(r.ExcelSheets) > 0 {
			d.sheets = r.ExcelSheets
			if !slices.Contains(d.sheets, d.sheet) {
				d.clearColumns()
				d.sheet = d.sheets[0]
				d.seen = d.scienceImportSettings
			}
		}
		// A failed close (for example an already expired connection)
		// must not keep the user trapped in a dialog with a dead handle.
		if req.Op == "connectionClose" {
			d.disconnect()
			if d.closing {
				s.imports = nil
				a.notifyError(i18n.Shared(lang, "desktop.science.import.unavailable"))
				return true
			}
		}
		switch {
		case r.ErrorCode == "importHeaderLimit":
			d.problem = i18n.Shared(lang, "desktop.science.import.headerLimit")
		case r.ErrorCode == "importFieldsChanged":
			d.clearColumns()
			d.clearPreview()
			d.problem = i18n.Shared(lang, "desktop.science.import.fieldsChanged")
		case r.ErrorCode == "importAmbiguousDelimiter":
			d.problem = i18n.Shared(lang, "desktop.science.import.ambiguous")
		case r.ErrorCode == "importHavenMissing":
			d.problem = i18n.Shared(lang, "desktop.science.haven.missing")
		case r.ErrorCode == "importHavenRead":
			d.problem = i18n.Shared(lang, "desktop.science.haven.read")
		case r.ErrorCode == "importHavenLimit":
			d.problem = i18n.Shared(lang, "desktop.science.haven.limit")
		case r.ErrorCode == "importHavenEncoding":
			d.problem = i18n.Shared(lang, "desktop.science.haven.encoding")
		case r.ErrorCode == "importCatalogPath":
			d.problem = i18n.Shared(lang, "desktop.science.sasCatalog.invalid")
		case r.ErrorCode == "importCatalogRead":
			d.problem = i18n.Shared(lang, "desktop.science.sasCatalog.read")
		case r.ErrorCode == "importCatalogEncoding":
			d.problem = i18n.Shared(lang, "desktop.science.sasCatalog.encodingError")
		case r.ErrorCode == "importCatalogLimit":
			d.problem = i18n.Shared(lang, "desktop.science.sasCatalog.limit")
		case r.ErrorCode == "importCatalogNoMatch":
			d.problem = i18n.Shared(lang, "desktop.science.sasCatalog.noMatch")
		case r.ErrorCode == "connectionSchemaChanged":
			d.disconnect()
			d.problem = i18n.Shared(lang, "desktop.science.import.schemaChanged")
		case r.ErrorCode == "connectionImportLimit":
			d.problem = i18n.Shared(lang, "desktop.science.import.limitError")
		case r.Error != "":
			d.problem = i18n.SharedFormat(lang, "desktop.science.import.failed", map[string]string{"detail": truncateDisplayText(r.Error, 240)})
		default:
			d.problem = i18n.Shared(lang, "desktop.science.import.unavailable")
		}
		return true
	}
	switch req.Op {
	case "start":
		if d.sent == d.scienceImportSettings {
			a.previewScienceImport(p, d)
		}
		return false
	case "connectionOpen":
		if db := r.Connection; db != nil && db.ID > 0 && db.Path == req.Path && db.Path == d.path {
			d.db = db
			if len(db.Tables) == 0 {
				d.problem = i18n.Shared(lang, "desktop.science.import.noTables")
			} else {
				d.chooseTable(0)
				a.previewScienceImport(p, d)
			}
			return true
		}
	case "connectionClose":
		if db := r.Connection; db != nil && db.ID == req.Connection && db.Open != nil && !*db.Open {
			d.disconnect()
			if d.closing {
				s.imports = nil
			}
			return true
		}
	case "importPreview", "connectionPreview":
		sample := r.ImportPreview
		if req.Op == "connectionPreview" {
			sample = r.ConnectionPreview
		}
		if d.sent == d.scienceImportSettings && d.acceptPreview(sample, lang) {
			a.colorScienceCode(p, &d.code, sample.Code, 0, 0)
			return true
		}
	case "importData", "connectionImport":
		if summary := r.ImportPreview; summary != nil && r.Imported == req.Name && req.Name != "" {
			s.tables.markStale()
			s.panels.objects.switchEnvironment("", nil)
			s.panels.objects.query.SetText("")
			s.panels.objects.resetEnvironmentFilter()
			s.panels.tablesOnly = false
			a.closeScienceImport(p, d, true)
			a.openToolWindow(itemScienceVariables)
			message := i18n.SharedFormat(lang, "desktop.science.import.completed", map[string]string{
				"name": r.Imported, "rows": strconv.Itoa(summary.RowCount), "columns": strconv.Itoa(summary.ColumnCount),
			})
			if notice := scienceImportIntegerNotice(lang, summary); notice != "" {
				message += " · " + notice
			}
			a.notifyInfo(message)
			return false
		}
	}
	a.operationRejected("science_import", "unexpected_reply")
	d.clearPreview()
	d.problem = i18n.Shared(lang, "desktop.science.import.unavailable")
	return true
}
