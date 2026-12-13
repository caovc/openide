package workbench

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// The session already shortened a structural preview to this size. A longer
// string is not a loaded list cell, so the drill refuses it before scanning.
const gridListPreviewMax = 4096

// A list preview expands at most a handful of fields. More than this is not
// the session format, and a partial list could hide the id the drill must show.
const gridListFieldMax = 8

// gridListField is one top-level name already present in a loaded list
// preview. value is that preview's text, not a value read from the session.
type gridListField struct {
	name, value string
}

// gridListDrill shows one level of a list cell that is already on the page.
// scroll is the grid offset from before the drill, so Back can return there.
// id is the loaded non-nested column named id on that same row, when the
// page actually has one. Nothing here is sent to a session.
type gridListDrill struct {
	on      bool
	scroll  float32
	row     int
	column  int
	id      string
	idShown bool
	fields  []gridListField
}

func (g *scienceGrid) listDrillLabel() string {
	if g == nil {
		return ""
	}
	row := strconv.Itoa(g.listDrill.row)
	if g.listDrill.idShown {
		return i18n.SharedFormat(g.language, "desktop.science.grid.listDrill.row", map[string]string{
			"row": row,
			"id":  g.listDrill.id,
		})
	}
	return i18n.SharedFormat(g.language, "desktop.science.grid.listDrill.fields", map[string]string{
		"row": row,
	})
}

// loadedListReady is true when the selected cell is a list preview already
// on this page, or a drill of such a cell is open and can be closed. A
// slice preview or a swapped rectangle owns the data area instead.
func (g *scienceGrid) loadedListReady() bool {
	if g == nil || g.page == nil || g.stale || g.page.Stale || g.slice.on || g.transpose.on {
		return false
	}
	if g.listDrill.on {
		return true
	}
	_, ok := g.selectedListFields()
	return ok
}

// openLoadedList drills into the selected list using only text this page
// already holds. An expression, a matrix, or a cell that is not loaded is
// refused here and does not change the scroll.
func (g *scienceGrid) openLoadedList() bool {
	if g == nil || g.page == nil || g.stale || g.page.Stale || g.slice.on || g.transpose.on || g.listDrill.on {
		return false
	}
	row := g.currentRow()
	col := g.active
	fields, ok := g.selectedListFields()
	if !ok || row < 0 || col < 1 || col > len(g.page.Columns) {
		return false
	}
	id, idShown := g.loadedID(row)
	g.listDrill = gridListDrill{
		on:      true,
		scroll:  g.state.Scroll.Offset,
		row:     g.page.Offset + row + 1,
		column:  g.page.ColumnOffset + col,
		id:      id,
		idShown: idShown,
		fields:  fields,
	}
	return true
}

// closeLoadedList drops the drill and puts the grid scroll back.
func (g *scienceGrid) closeLoadedList() {
	if g == nil || !g.listDrill.on {
		return
	}
	offset := g.listDrill.scroll
	g.listDrill = gridListDrill{}
	g.state.Scroll.ScrollTo(offset)
}

func (g *scienceGrid) selectedListFields() ([]gridListField, bool) {
	row := g.currentRow()
	col := g.active
	if row < 0 || col < 1 || col > len(g.page.Columns) || !g.page.Columns[col-1].Nested {
		return nil, false
	}
	return parseLoadedListFields(g.loadedListPreview(row, col))
}

// loadedListPreview prefers the structural text for this page-local cell.
// When that text is absent or is not a list, the ordinary cell text is the
// same loaded preview with one level less detail. Neither path reads again.
func (g *scienceGrid) loadedListPreview(row, column int) string {
	if text := g.structure(row, column); text != "" {
		if _, ok := parseLoadedListFields(text); ok {
			return text
		}
	}
	raw := g.raw(row, column)
	if raw == nil {
		return ""
	}
	return *raw
}

// loadedID is the raw text of the first non-nested column named id on this
// page. A missing cell or a column that is not loaded stays unreported.
func (g *scienceGrid) loadedID(row int) (string, bool) {
	if g == nil || g.page == nil || row < 0 || row >= g.Len() {
		return "", false
	}
	for i, col := range g.page.Columns {
		if col.Nested || col.Name != "id" {
			continue
		}
		raw := g.raw(row, i+1)
		if raw == nil || *raw == "" {
			return "", false
		}
		return *raw, true
	}
	return "", false
}

// parseLoadedListFields reads the top-level fields of a session list preview.
// The one-line cell and the multiline structural preview are both display
// text. A colon, a bracket expression, or any other shape is refused and is
// not evaluated.
func parseLoadedListFields(text string) ([]gridListField, bool) {
	if text == "" || len(text) > gridListPreviewMax || strings.Contains(text, "\r") {
		return nil, false
	}
	if strings.Contains(text, "\n") {
		return parseLoadedListDetail(text)
	}
	rest, ok := splitListTitle(text)
	if !ok {
		return nil, false
	}
	return parseListFieldBody(rest)
}

func parseLoadedListDetail(text string) ([]gridListField, bool) {
	text = strings.TrimRight(text, "\n")
	lines := strings.Split(text, "\n")
	rest, ok := splitListTitle(lines[0])
	if !ok || rest != "" {
		return nil, false
	}
	fields := make([]gridListField, 0, 4)
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		// Deeper lines belong to a nested frame. They stay on the page but
		// are not another row of this list.
		if strings.HasPrefix(line, "   ") {
			continue
		}
		if !strings.HasPrefix(line, "  ") {
			return nil, false
		}
		body := line[2:]
		if body == "…" {
			continue
		}
		name, value, next, ok := readLoadedListField(body)
		if !ok || next != "" {
			return nil, false
		}
		fields = append(fields, gridListField{name: name, value: value})
		if len(fields) > gridListFieldMax {
			return nil, false
		}
	}
	if len(fields) == 0 {
		return nil, false
	}
	return fields, true
}

func parseListFieldBody(body string) ([]gridListField, bool) {
	body = strings.TrimSpace(body)
	if body == "" || body == "…" {
		return nil, false
	}
	fields := make([]gridListField, 0, 4)
	for body != "" {
		if body == "…" {
			break
		}
		name, value, next, ok := readLoadedListField(body)
		if !ok {
			return nil, false
		}
		fields = append(fields, gridListField{name: name, value: value})
		if len(fields) > gridListFieldMax {
			return nil, false
		}
		body = next
	}
	if len(fields) == 0 {
		return nil, false
	}
	return fields, true
}

func splitListTitle(line string) (string, bool) {
	const prefix = "list ["
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	end := strings.IndexByte(line, ']')
	if end < 0 || !decimalToken(line[len(prefix):end], true) {
		return "", false
	}
	rest := line[end+1:]
	if rest == "" {
		return "", true
	}
	if rest[0] != ' ' {
		return "", false
	}
	return rest[1:], true
}

func readLoadedListField(body string) (name, value, next string, ok bool) {
	if strings.HasPrefix(body, "[[") {
		end := strings.Index(body, "]] = ")
		if end <= 2 || !decimalToken(body[2:end], false) {
			return "", "", "", false
		}
		name = body[:end+2]
		body = body[end+len("]] = "):]
	} else {
		cut := strings.Index(body, " = ")
		if cut <= 0 || !validListLabel(body[:cut]) {
			return "", "", "", false
		}
		name = body[:cut]
		body = body[cut+len(" = "):]
	}
	stop := listValueEnd(body)
	if stop <= 0 {
		return "", "", "", false
	}
	value = body[:stop]
	rest := body[stop:]
	if rest == "" {
		return name, value, "", true
	}
	if !strings.HasPrefix(rest, ", ") {
		return "", "", "", false
	}
	return name, value, rest[2:], true
}

// listValueEnd stops at a comma that begins another field. Commas inside a
// quoted preview or an atomic vector stay inside the value.
func listValueEnd(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			next := skipEncodedQuote(s, i)
			if next < 0 {
				return -1
			}
			i = next - 1
			continue
		}
		if strings.HasPrefix(s[i:], ", ") {
			rest := s[i+2:]
			if rest == "…" || listFieldStarts(rest) {
				return i
			}
		}
	}
	return len(s)
}

func listFieldStarts(s string) bool {
	if s == "" || s == "…" {
		return false
	}
	if strings.HasPrefix(s, "[[") {
		end := strings.Index(s, "]] = ")
		return end > 2 && decimalToken(s[2:end], false)
	}
	cut := strings.Index(s, " = ")
	return cut > 0 && validListLabel(s[:cut])
}

func skipEncodedQuote(s string, start int) int {
	if start >= len(s) || s[start] != '"' {
		return -1
	}
	for i := start + 1; i < len(s); i++ {
		if s[i] == '\\' {
			if i+1 >= len(s) {
				return -1
			}
			i++
			continue
		}
		if s[i] == '"' {
			return i + 1
		}
	}
	return -1
}

func validListLabel(name string) bool {
	if name == "" || name == "…" || utf8.RuneCountInString(name) > 60 {
		return false
	}
	if strings.HasPrefix(name, " ") || strings.HasSuffix(name, " ") || strings.Contains(name, ",") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func decimalToken(s string, allowZero bool) bool {
	if s == "" || len(s) > 9 || (len(s) > 1 && s[0] == '0') {
		return false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		n = n*10 + int(s[i]-'0')
	}
	return allowZero || n > 0
}

func (a *App) scienceGridListDrill(c ui.C, g *scienceGrid) {
	lang := a.language()
	field := i18n.Shared(lang, "desktop.science.grid.listDrill.field")
	value := i18n.Shared(lang, "desktop.science.grid.listDrill.value")
	ui.Column(c).FillHeight().MinWidth(0).Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() {
		ui.Row(c).FillWidth().Height(logToolbarHeight).Items(ui.Center).PadX(8).Gap(6).Shrink(0).Children(func() {
			back := ui.Button(c.Part("list-drill-back"), i18n.Shared(lang, "desktop.science.grid.slice.back")).Small().Shrink(0).Icon(icons.ChevronLeft)
			if back.Clicked() {
				a.performed("science.grid.listDrill.back", surfaceButton)
				g.closeLoadedList()
			}
			ui.Text(c, g.listDrillLabel()).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
				MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
		})
		ui.Scroll(c.Part("list-drill-fields")).Scrollbars().ScrollbarLabels(field, value).
			Fill().MinWidth(0).MinHeight(0).Grow(1).Pad(8).Gap(4).Children(func() {
			ui.Row(c.Part("headers")).Shrink(0).Gap(12).Children(func() {
				ui.Text(c.Key("field"), field).Bold().Width(160).Shrink(0)
				ui.Text(c.Key("value"), value).Bold().Shrink(0)
			})
			for i, item := range g.listDrill.fields {
				ui.Row(c.Key("f" + strconv.Itoa(i))).Shrink(0).Gap(12).Children(func() {
					ui.Text(c.Key("name"), item.name).Width(160).Shrink(0)
					ui.Text(c.Key("value"), item.value).Shrink(0)
				})
			}
		})
	})
}
