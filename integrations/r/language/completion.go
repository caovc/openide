package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"slices"
)

// Ark returns completion items in hash order. Apply the server's LSP sort
// keys before Core or a particular surface caps the list. No other server,
// editor filtering, text edit, snippet or resolve payload is involved.
func orderArkCompletions(body, result []byte) []byte {
	items := result
	if len(result) > 0 && result[0] == '{' {
		var list struct{ Items json.RawMessage }
		if json.Unmarshal(result, &list) != nil {
			return nil
		}
		items = list.Items
	}
	if len(items) < 2 || items[0] != '[' || !bytes.Contains(items, []byte(`"sortText"`)) {
		return nil
	}
	// Preserve opaque JSON values (including numbers beyond float64) and
	// CompletionList defaults exactly. Never replace an ambiguous array.
	pos := bytes.Index(body, items)
	if pos < 0 || bytes.Contains(body[pos+len(items):], items) {
		return nil
	}
	type candidate struct {
		Label    *string
		SortText string
		raw      []byte
	}
	d := json.NewDecoder(bytes.NewReader(items))
	if _, err := d.Token(); err != nil {
		return nil
	}
	var ranked []candidate
	hasKey := false
	for d.More() {
		// Bound ranking metadata independently of the LSP frame byte cap.
		if len(ranked) >= 65536 {
			return nil
		}
		start := d.InputOffset()
		var item candidate
		if err := d.Decode(&item); err != nil || item.Label == nil {
			return nil
		}
		item.raw = bytes.TrimLeft(items[start:d.InputOffset()], ", \r\n\t")
		if item.SortText == "" {
			item.SortText = *item.Label
		} else {
			hasKey = true
		}
		ranked = append(ranked, item)
	}
	compare := func(a, b candidate) int {
		if c := cmp.Compare(a.SortText, b.SortText); c != 0 {
			return c
		}
		return cmp.Compare(*a.Label, *b.Label)
	}
	if !hasKey || slices.IsSortedFunc(ranked, compare) {
		return nil
	}
	slices.SortStableFunc(ranked, compare)
	ordered := make([]byte, 0, len(body))
	ordered = append(ordered, body[:pos+1]...)
	for i, item := range ranked {
		if i != 0 {
			ordered = append(ordered, ',')
		}
		ordered = append(ordered, item.raw...)
	}
	return append(ordered, body[pos+len(items)-1:]...)
}
