package workbench

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations/rcode"
)

// Titles come only from literal options. Never evaluate an R expression,
// resolve YAML tags or read a child document to draw the Structure panel.
var (
	scienceRLabelValue  = regexp.MustCompile(`^("[^"\r\n]+"|'[^'\r\n]+'|[\pL\pN._:-]+)[ \t]*(?:,|$| #)`)
	scienceRHeaderLabel = regexp.MustCompile(`^['"]?label['"]?[ \t]*=[ \t]*`)
	scienceRBodyLabel   = regexp.MustCompile(`^['"]?label['"]?[ \t]*[:=][ \t]*`)
)

func scienceRLiteralLabel(field string) string {
	match := scienceRLabelValue.FindStringSubmatch(field)
	if match == nil || len(match[1]) > 130 {
		return ""
	}
	label := strings.Trim(match[1], "'\"")
	if len(label) > 128 {
		return ""
	}
	return strings.Clone(strings.Join(strings.Fields(label), " "))
}

func scienceROutlineLabel(header, body string) string {
	// The header has already matched scienceRChunkHeader.
	options := strings.TrimSpace(header[2 : len(header)-1])
	if label := scienceRLiteralLabel(options); label != "" {
		return label
	}
	if strings.Contains(options, "label") {
		// Ask the R scanner for top-level separators at the same byte
		// offsets. A comma in a caption or nested call is not an option.
		var scan rcode.Scanner
		from := 0
		for _, to := range append(scan.Scan(strings.ReplaceAll(options, ",", ";")), len(options)) {
			field := strings.TrimSpace(options[from:to])
			if key := scienceRHeaderLabel.FindStringIndex(field); key != nil {
				return scienceRLiteralLabel(field[key[1]:])
			}
			from = to + 1
		}
	}
	// Quarto chunk options precede the first line of source. A #| line
	// inside a multiline R string is just part of the string.
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		field, ok := strings.CutPrefix(line, "#|")
		if !ok {
			break
		}
		field = strings.TrimSpace(field)
		if key := scienceRBodyLabel.FindStringIndex(field); key != nil {
			return scienceRLiteralLabel(field[key[1]:])
		}
	}
	return ""
}

// CommonMark can treat lines after a comment opened in mid-paragraph as
// new blocks. Mask just those hidden lines for Core, preserving all line
// offsets and the original editor text for chunk labels and navigation.
func scienceRDocumentOutline(ctx context.Context, kernel markdownOutlineKernel, lang i18n.Language, source rope.Rope) ([]core.DocumentSymbol, error) {
	text := source.String()
	var masked []byte
	fences := scienceRChunkFences(text, func(from, to int) {
		if to <= from {
			return
		}
		if masked == nil {
			masked = []byte(text)
		}
		for i := from; i < to; i++ {
			if masked[i] != '\r' {
				masked[i] = ' '
			}
		}
	})
	if masked != nil {
		text = string(masked)
	}
	headings, err := kernel.MarkdownOutline(ctx, text)
	if err != nil {
		return nil, err
	}
	return scienceROutline(ctx, lang, source, fences, headings), nil
}

// Core supplies the Markdown heading hierarchy. Augment it with the same
// top-level, closed R fences accepted by the editor guard. Read the rope
// snapshot, so unsaved edits are available without a trusted R process.
func scienceROutline(ctx context.Context, lang i18n.Language, source rope.Rope, fences map[int]int, headings []core.DocumentSymbol) []core.DocumentSymbol {
	if ctx.Err() != nil {
		return headings
	}
	var chunks []core.DocumentSymbol
	for _, open := range slices.Sorted(maps.Keys(fences)) {
		if ctx.Err() != nil {
			return headings
		}
		close := fences[open]
		line := source.Line(open - 1)
		text := strings.TrimSpace(line)
		header := strings.TrimSpace(strings.TrimLeft(text, "`"))
		if !strings.HasPrefix(text, "```") || !scienceRChunkHeader.MatchString(header) || scienceRChunkForeign.MatchString(header) {
			continue
		}
		body, _ := source.Substring(source.LineStart(open), source.LineStart(close-1))
		if scienceRChunkOption.MatchString(body) {
			continue
		}
		name := scienceROutlineLabel(header, body)
		info := scienceRChunkTitle(lang, open, "")
		if name == "" {
			name, info = info, ""
		}
		if !scienceRChunkBatchEnabled(header, strings.ReplaceAll(body, "\r\n", "\n")) || strings.TrimSpace(body) == "" {
			// Prioritize the skip notice in a narrow panel. The complete
			// location remains available from the detail's truncation tip.
			status := i18n.Shared(lang, "desktop.science.rOutline.batchSkipped")
			if info != "" {
				status += " · " + info
			}
			info = status
		}
		column := len(line) - len(strings.TrimLeft(line, " "))
		symbol := core.DocumentSymbol{
			Name: name, Kind: 2, // LSP Module
			Range: core.PluginDocumentRange{
				Start: core.PluginDocumentPosition{Line: open - 1},
				End:   core.PluginDocumentPosition{Line: close - 1, UTF16Column: len(strings.TrimSuffix(source.Line(close-1), "\r"))},
			},
			SelectionRange: core.PluginDocumentRange{
				Start: core.PluginDocumentPosition{Line: open - 1, UTF16Column: column},
				End:   core.PluginDocumentPosition{Line: open - 1, UTF16Column: column + 3},
			},
		}
		if info != "" {
			symbol.Detail = &info
		}
		chunks = append(chunks, symbol)
	}
	if len(chunks) == 0 {
		return headings
	}
	if len(headings) == 0 {
		return chunks
	}
	// Both lists are in source order. Consume each chunk once, placing
	// it under the most specific heading that contains its opening line.
	var merge func([]core.DocumentSymbol, int) []core.DocumentSymbol
	merge = func(items []core.DocumentSymbol, end int) []core.DocumentSymbol {
		if len(chunks) == 0 || chunks[0].Range.Start.Line >= end {
			return items
		}
		var result []core.DocumentSymbol
		take := func(before int) {
			for len(chunks) > 0 && chunks[0].Range.Start.Line < before {
				result = append(result, chunks[0])
				chunks = chunks[1:]
			}
		}
		for _, heading := range items {
			take(heading.Range.Start.Line)
			heading.Children = merge(heading.Children, heading.Range.End.Line)
			result = append(result, heading)
		}
		take(end)
		return result
	}
	return merge(headings, source.LineCount())
}
