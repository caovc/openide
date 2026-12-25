package datasession

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestImportOptionsStayOnFileReads(t *testing.T) {
	options := &ImportOptions{Header: false, NAStrings: []string{}, Delimiter: "\t", Decimal: ",", Skip: 2, SampleRows: 5}
	data, err := json.Marshal(Request{Op: "importPreview", Path: "a.tsv", Name: "d", ImportToken: 91, ImportOptions: options})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"header":false`, `"naStrings":[]`, `"delimiter":"\t"`, `"decimal":","`, `"skip":2`, `"sampleRows":5`} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("missing %s from %s", key, data)
		}
	}
	if strings.Contains(string(data), "91") {
		t.Fatalf("leaked desktop token: %s", data)
	}
	for _, op := range []string{"execute", "connectionPreview", "connectionImport", "connectionClose", "objects"} {
		data, err := json.Marshal(Request{Op: op})
		if err != nil || strings.Contains(string(data), "header") || strings.Contains(string(data), "naStrings") {
			t.Fatalf("%s had file options: %s %v", op, data, err)
		}
	}
	var r Response
	err = json.Unmarshal([]byte(`{"ok":true,"connectionPreview":{"connection":17,"table":"data","sampled":1,"rows":[["",null]],"truncated":true}}`), &r)
	sample := r.ConnectionPreview
	if err != nil || sample == nil || sample.Connection != 17 || sample.Table != "data" || !sample.Truncated || sample.Sampled != 1 || len(sample.Rows) != 1 || len(sample.Rows[0]) != 2 || sample.Rows[0][0] == nil || *sample.Rows[0][0] != "" || sample.Rows[0][1] != nil {
		t.Fatalf("sample lost empty or missing cells: %+v %v", sample, err)
	}
}

func TestImportInterruptOnlyPreview(t *testing.T) {
	for op, want := range map[string]bool{"importPreview": true, "connectionPreview": true, "importData": false, "connectionOpen": false, "connectionImport": false, "connectionClose": false} {
		if (Request{Op: op}).interruptible() != want {
			t.Fatalf("interruptibility of %s should be %v", op, want)
		}
	}
}

func TestImportFieldPositionsSurviveTheWire(t *testing.T) {
	fields := []ImportField{{Name: "编号", Keep: false}, {Name: "编号", Keep: true}, {Name: "", Keep: true}}
	for _, op := range []string{"importPreview", "importData"} {
		data, err := json.Marshal(Request{Op: op, ImportOptions: &ImportOptions{Header: true, Fields: fields}})
		if err != nil || !strings.Contains(string(data), `"keep":false`) {
			t.Fatalf("missing explicit exclusion: %s %v", data, err)
		}
		var decoded Request
		if err := json.Unmarshal(data, &decoded); err != nil || decoded.ImportOptions == nil || !slices.Equal(decoded.Fields, fields) {
			t.Fatalf("lost a field position: %s %v", data, err)
		}
	}
	var reply Response
	err := json.Unmarshal([]byte(`{"ok":true,"importPreview":{"columns":[{"name":"b"}],"sourceColumns":[{"name":"a"},{"name":"b"}]}}`), &reply)
	if err != nil || reply.ImportPreview == nil || len(reply.ImportPreview.SourceColumns) != 2 || len(reply.ImportPreview.Columns) != 1 {
		t.Fatalf("lost the original columns in the sample: %+v %v", reply.ImportPreview, err)
	}
}

func TestImportSQLiteColumnSelectionIsExplicit(t *testing.T) {
	for _, names := range [][]string{{}, {"净 额", "a\"b"}} {
		for _, op := range []string{"connectionPreview", "connectionImport"} {
			data, err := json.Marshal(Request{Op: op, Connection: 12, Table: "order", SelectedColumns: &names})
			if err != nil || strings.Contains(string(data), `"sql"`) || strings.Contains(string(data), `"code"`) {
				t.Fatalf("unexpected SQLite request %s: %v", data, err)
			}
			var decoded Request
			if err := json.Unmarshal(data, &decoded); err != nil || decoded.SelectedColumns == nil || !slices.Equal(*decoded.SelectedColumns, names) {
				t.Fatalf("lost selection %s: %v", data, err)
			}
		}
	}
	data, err := json.Marshal(Request{Op: "connectionClose", Connection: 12})
	if err != nil || strings.Contains(string(data), "selectedColumns") {
		t.Fatalf("close picked columns %s: %v", data, err)
	}
	var response Response
	err = json.Unmarshal([]byte(`{"connectionPreview":{"sql":"SELECT x FROM t","code":"dbGetQuery(...)"}}`), &response)
	if err != nil || response.ConnectionPreview == nil || response.ConnectionPreview.SQL != "SELECT x FROM t" {
		t.Fatalf("missing query: %+v %v", response, err)
	}
}
