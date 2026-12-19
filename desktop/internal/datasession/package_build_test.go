package datasession

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPackageBuildRequestsKeepRunOutputSeparateFromCode(t *testing.T) {
	for _, req := range []Request{
		{Op: "loadAll", Name: "tiny", Load: true},
		{Op: "cmdSource", LogText: "R/add.R:4:3"},
		{Op: "cmdSource", Path: "checks.log"},
		{Op: "load", Name: "tiny"},
	} {
		req.BuildToken = 876
		raw, err := json.Marshal(req)
		body := string(raw)
		if err != nil || strings.Contains(body, "876") || strings.Contains(body, `"code":`) ||
			strings.Contains(body, `"load":true`) != req.Load ||
			strings.Contains(body, `"logText":"R/add.R:4:3"`) != (req.LogText != "") ||
			strings.Contains(body, `"path":"checks.log"`) != (req.Path != "") {
			t.Fatalf("%s: invalid request %s (%v)", req.Op, body, err)
		}
	}
	var r Response
	err := json.Unmarshal([]byte(`{"packageLoad":{"name":"tiny","session":true,"pid":410},"cmdSource":{"locations":[{"path":"R/add.R","line":4,"column":3}],"truncated":true}}`), &r)
	if err != nil || r.PackageLoad == nil || !r.PackageLoad.Session || r.PackageLoad.PID != 410 || r.PackageLoad.Loaded ||
		r.CmdSource == nil || !r.CmdSource.Truncated || len(r.CmdSource.Locations) != 1 ||
		r.CmdSource.Locations[0] != (CommandLocation{Path: "R/add.R", Line: 4, Column: 3}) {
		t.Fatalf("load failure lost its source: %+v %+v %v", r.PackageLoad, r.CmdSource, err)
	}
}
