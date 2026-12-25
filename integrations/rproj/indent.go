package rproj

import (
	"strconv"
	"strings"
)

// Indent is a script editor preference. The R process still only uses
// Encoding. Line numbers refer to the original file, including comments.
type Indent struct {
	Unit                            string
	UseLine, WidthLine, InvalidLine int
}

func (i Indent) Applied(line int) bool {
	return i.Unit != "" && line > 0 && (line == i.UseLine || line == i.WidthLine && i.Unit != "\t")
}

func (i Indent) Count() int {
	n := 0
	if i.Applied(i.UseLine) {
		n++
	}
	if i.Applied(i.WidthLine) {
		n++
	}
	return n
}

// readIndent follows the same record precedence as the session's project
// report. A tab takes precedence over an unused space count. RStudio
// defaults to two spaces when spaces are requested without a width.
func readIndent(fields []rawField) Indent {
	var use, width rawField
	for _, f := range fields {
		switch f.name {
		case "UseSpacesForTab":
			if use.line == 0 {
				use = f
			}
		case "NumSpacesForTab":
			if width.line == 0 {
				width = f
			}
		}
	}
	i := Indent{UseLine: use.line, WidthLine: width.line}
	if use.line == 0 && width.line == 0 {
		return i
	}
	if use.line != 0 {
		switch strings.ToLower(use.value) {
		case "no":
			i.Unit = "\t"
			return i
		case "yes":
		default:
			i.InvalidLine = use.line
			return i
		}
	}
	n := 2
	if width.line != 0 {
		count, err := strconv.Atoi(width.value)
		if err != nil || count < 1 || count > 64 || strconv.Itoa(count) != width.value {
			i.InvalidLine = width.line
			return i
		}
		n = count
	}
	i.Unit = strings.Repeat(" ", n)
	return i
}
