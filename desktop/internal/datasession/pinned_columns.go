package datasession

// Ignore an invalid optional projection without discarding the primary
// window or retrying the read. A pin must belong to the exact request,
// appear at most once, and cover every returned row in that order.
func (req *Request) acceptTablePins(page *Table) {
	if page == nil || len(page.PinColumns) == 0 {
		return
	}
	if page.PinVersion != 1 || req.Name != page.Name || req.PreviewID != page.PreviewID ||
		req.Op != "table" && req.Op != "refreshTable" || req.ExportWindow || req.ExportStart ||
		len(req.PinColumns) > 32 || len(page.PinColumns) > len(req.PinColumns) ||
		len(page.Columns)+len(page.PinColumns) > 256 || (len(page.Columns)+len(page.PinColumns))*len(page.Rows) > 25000 {
		page.PinColumns = nil
		return
	}
	// Providers may omit optional fields when there is no space or the
	// schema changed. The ones present must follow the requested pin order.
	at := 0
	budget := 1 << 20
	for i, item := range page.PinColumns {
		if item.Column < 1 || item.Column > page.TotalColumns || item.Column > page.ColumnOffset && item.Column <= page.ColumnOffset+len(page.Columns) ||
			len(item.Values) != len(page.Rows) || item.Field.Nested {
			page.PinColumns = nil
			return
		}
		for _, prior := range page.PinColumns[:i] {
			if prior.Column == item.Column {
				page.PinColumns = nil
				return
			}
		}
		for at < len(req.PinColumns) && req.PinColumns[at].Column != item.Column {
			at++
		}
		if at == len(req.PinColumns) || req.PinColumns[at].Field != item.Field {
			page.PinColumns = nil
			return
		}
		at++
		for _, value := range item.Values {
			if value != nil {
				budget -= len(*value)
			}
		}
		if budget < 0 {
			page.PinColumns = nil
			return
		}
	}
}
