package workbench

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// A history belongs to one verified editor revision and one session. Save
// only the latest result at each opening fence. Do not retain source text,
// decoded images or any object from the session beyond its plot paths.
const (
	scienceRChunkRecordLimit = 16
	scienceRChunkTextLimit   = 2 << 20
)

type scienceRChunkRecord struct {
	line, end, source, errorLine int
	label, text                  string
	summary                      string
	interrupted                  bool
	plots                        []string
	widget                       scienceCellWidget
	batch                        uint64
}

var scienceRChunkOptionLabel = regexp.MustCompile(`^#\|[ \t]*["']?label["']?[ \t]*[:=][ \t]*["']?([\p{L}\p{N}._-]{1,128})["']?[ \t]*(?:#.*)?$`)

// The opening fence identifies a chunk even when two labels are the same.
// A jump lands on code, past leading Quarto options. Clone a label parsed
// from the body so the history never pins the submitted code.
func scienceRChunkLocation(item datasession.RChunk) (string, int) {
	label, line := item.Label, item.Line+1
	if item.Code == "" {
		return label, line
	}
	for text := range strings.SplitSeq(item.Code, "\n") {
		text = strings.TrimSpace(text)
		if text != "" && !strings.HasPrefix(text, "#|") {
			break
		}
		if label == "" {
			if match := scienceRChunkOptionLabel.FindStringSubmatch(text); match != nil {
				label = strings.Clone(match[1])
			}
		}
		line++
	}
	if line >= item.EndLine {
		line = item.Line + 1
	}
	return label, line
}

type scienceRChunkHistory struct {
	items            []scienceRChunkRecord
	inline           *scienceRChunkNotes
	batch            uint64
	selected, cursor int
	open, trimmed    bool
	log              string
	logLine          int
}

func scienceRChunkTitle(lang i18n.Language, line int, label string) string {
	title := i18n.SharedFormat(lang, "desktop.science.chunk.result", map[string]string{"line": strconv.Itoa(line)})
	if label != "" && len(label) <= 128 {
		title += " · " + label
	}
	return title
}

func (h *scienceRChunkHistory) remove(line int) bool {
	for i, entry := range h.items {
		if entry.line == line {
			h.items = slices.Delete(h.items, i, i+1)
			h.inline = nil
			return true
		}
	}
	return false
}

// Return true if the panel needs rebuilding. Dropping a record from
// the active batch must also remove that record's text and plot paths
// from the combined view before it can be labeled as a single result.
func (h *scienceRChunkHistory) put(item scienceRChunkRecord) bool {
	h.remove(item.line)
	h.inline = nil
	if len(item.label) > 128 {
		item.label = ""
	}
	item.batch = h.batch
	if len(item.plots) > sciencePlotLimit {
		h.trimmed = true
	}
	item.plots = slices.Clone(item.plots[max(0, len(item.plots)-sciencePlotLimit):])
	h.items = append(h.items, item)
	var bytes, plots int
	for i := len(h.items) - 1; i >= 0; i-- {
		bytes += len(h.items[i].text)
		plots += len(h.items[i].plots)
		if len(h.items)-i > scienceRChunkRecordLimit || bytes > scienceRChunkTextLimit || plots > sciencePlotLimit {
			refresh := h.items[i].batch == h.batch
			h.items = slices.Delete(h.items, 0, i+1)
			h.trimmed = true
			return refresh
		}
	}
	return false
}

func (h *scienceRChunkHistory) batchSize() int {
	count := 0
	for _, entry := range h.items {
		if entry.batch == h.batch {
			count++
		}
	}
	return count
}

// Selection zero denotes the combined output of the most recent batch.
func (v *scienceRChunks) selectedRecord() (scienceRChunkRecord, bool) {
	if v.renderLog {
		return scienceRChunkRecord{}, false
	}
	h := &v.history
	if h.selected == 0 && h.batchSize() != 1 {
		return scienceRChunkRecord{}, false
	}
	for _, entry := range h.items {
		if h.selected == entry.line || h.selected == 0 && h.batch == entry.batch {
			return entry, true
		}
	}
	return scienceRChunkRecord{}, false
}

func (v *scienceRChunks) resetPanel() {
	v.scienceCellOutput.clear()
	v.renderLog, v.logOpen = false, false
	v.errorLine = 0
	v.history.open, v.history.selected = false, 0
}

func (v *scienceRChunks) beginChunkOutput(cursor int) {
	v.resetPanel()
	v.history.batch++
	v.history.cursor = cursor
}

func (v *scienceRChunks) appendChunkOutput(item scienceRChunkRecord, omitted string) {
	scienceAppend(&v.result, item.text, omitted)
	v.addPlots(item.plots)
	v.output.view.ScrollToEnd()
	if item.errorLine != 0 {
		v.errorLine = item.errorLine
		v.showPlot = false
		v.releaseThumbnail()
	}
}

func (v *scienceRChunks) showChunkOutput(line int, omitted string) bool {
	h := &v.history
	found := false
	for _, item := range h.items {
		if line != item.line && (line != 0 || item.batch != h.batch) {
			continue
		}
		if !found {
			v.resetPanel()
			h.selected = line
			found = true
		}
		v.appendChunkOutput(item, omitted)
	}
	return found
}

func (v *scienceRChunks) clearChunkOutput(line int, omitted string) {
	h := &v.history
	if !h.remove(line) {
		return
	}
	if len(h.items) > 0 {
		v.showChunkOutput(h.items[len(h.items)-1].line, omitted)
		return
	}
	h.trimmed = false
	if !v.showRenderLog() {
		v.resetPanel()
	}
}

func (v *scienceRChunks) rememberRenderLog() {
	v.history.log, v.history.logLine = v.result, v.errorLine
}

func (v *scienceRChunks) showRenderLog() bool {
	if v.history.log == "" {
		return false
	}
	v.resetPanel()
	v.renderLog, v.logOpen = true, true
	v.result, v.errorLine = v.history.log, v.history.logLine
	v.output.view.ScrollToEnd()
	return true
}

// Moving into a completed fence follows its output. A render or a running
// batch keeps control of the panel until its response is settled.
func (v *scienceRChunks) followChunkCursor(d *document, omitted string) {
	h := &v.history
	if len(h.items) == 0 || v.run != nil || v.render != nil || h.open || d.view.IsComposing() {
		return
	}
	_, caret := d.view.SelectionOffsets()
	line := d.view.TextSnapshot().LineOf(caret) + 1
	if h.cursor == line {
		return
	}
	previous := h.cursor
	h.cursor = line
	for _, item := range h.items {
		if line < item.line || line > item.end || item.line == h.selected ||
			previous >= item.line && previous <= item.end {
			continue
		}
		folded := v.folded
		v.showChunkOutput(item.line, omitted)
		v.folded = folded
		return
	}
}
