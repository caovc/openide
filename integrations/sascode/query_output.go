package sascode

import (
	"strconv"
	"strings"
)

// User-defined names use the portable SAS V7 subset. Always quote the name
// as a name literal so SQL keywords cannot change the SELECT syntax.
func outputField(expr, name, alias string) (string, string, error) {
	if alias == "" {
		return expr, strings.TrimRight(name, " "), nil
	}
	if !member.MatchString(alias) {
		return "", "", ErrAlias
	}
	return expr + " as " + variable(alias), alias, nil
}

func (t Task) outputColumns() (string, error) {
	if len(t.Aliases) != 0 && len(t.Aliases) != len(t.Columns) {
		return "", ErrAlias
	}
	// An explicit computed list replaces the star. Callers that want every
	// source column plus an expression select those columns by index.
	if len(t.Columns) == 0 && len(t.Computed) == 0 {
		return "a.*", nil
	}
	names := make(map[string]bool, len(t.Columns)+len(t.Computed))
	used := make(map[int]bool, len(t.Columns))
	fields := make([]string, 0, len(t.Columns)+len(t.Computed))
	for i, index := range t.Columns {
		col, expr, err := t.field(index)
		if err != nil || used[index] {
			return "", ErrColumn
		}
		used[index] = true
		var alias string
		if len(t.Aliases) > 0 {
			alias = t.Aliases[i]
		}
		field, name, err := outputField(expr, col.Name, alias)
		key := strings.ToUpper(name)
		if err != nil || names[key] {
			return "", ErrAlias
		}
		names[key] = true
		fields = append(fields, field)
	}
	extra, err := t.appendComputed(names)
	if err != nil {
		return "", err
	}
	return strings.Join(append(fields, extra...), ",\n         "), nil
}

// INOBS is per input dataset, OUTOBS applies to the result. Explicit
// options are identical for VALIDATE and execution. The automatic display
// limit applies only to statements that actually return rows to the viewer.
func (t Task) rowOptions(display bool) (string, error) {
	var options string
	for _, limit := range []struct{ name, value string }{
		{"inobs", t.InputRows}, {"outobs", t.OutputRows},
	} {
		if limit.value == "" {
			continue
		}
		n, err := strconv.ParseUint(limit.value, 10, 31)
		if err != nil || n == 0 || len(limit.value) > 10 {
			return "", ErrLimit
		}
		options += " " + limit.name + "=" + strconv.FormatUint(n, 10)
	}
	if display && t.OutputRows == "" {
		options += " outobs=100"
	}
	return options, nil
}
