package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// Select the missing-value rule once per column, before scanning any cells.
// A short row is unavailable data and must be handled by the caller.
type gridMissingRule uint8

const (
	gridMissingNull gridMissingRule = iota
	gridMissingNaN
	gridMissingBlanks
)

func gridMissingFor(col datasession.Column, sas bool) gridMissingRule {
	if sas || col.Length > 0 {
		// The fallback SAS dictionary can omit Length. Only ordinary
		// spaces are padding, not tabs or non-breaking spaces.
		if gridKindOf(col) == gridTextual {
			return gridMissingBlanks
		}
	} else if gridRDouble(col) {
		// R keeps NaN visible but includes it in is.na. The same text in
		// character and factor columns remains a literal.
		return gridMissingNaN
	}
	return gridMissingNull
}

func (rule gridMissingRule) matches(value *string) bool {
	return value == nil || rule == gridMissingNaN && *value == "NaN" ||
		rule == gridMissingBlanks && strings.Trim(*value, " ") == ""
}
