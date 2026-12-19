package datasession

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPackageUpdatesApprovalAndIndex(t *testing.T) {
	for _, req := range []Request{
		{Op: "packages", CheckUpdates: true},
		{Op: "upgrade", Names: []string{"demo"}, Plan: true},
		{Op: "upgrade", Names: []string{"demo"}, UpgradePlan: 41},
		{Op: "upgrade", UpgradePlan: 43, RetryFailed: true},
	} {
		req.PackageToken = 8765
		raw, err := json.Marshal(req)
		body := string(raw)
		if err != nil || strings.Contains(body, "8765") || strings.Contains(body, `"checkUpdates":true`) != req.CheckUpdates ||
			strings.Contains(body, `"plan":true`) != req.Plan || strings.Contains(body, `"upgradePlan":`) != (req.UpgradePlan > 0) ||
			strings.Contains(body, `"retryFailed":true`) != req.RetryFailed || strings.Contains(body, `"names":`) != (len(req.Names) > 0) {
			t.Fatalf("unexpected upgrade wire fields %s (%v)", body, err)
		}
	}
	var absent, empty, stale, plan Response
	for dst, raw := range map[*Response]string{
		&absent: `{"packageIndexError":"offline"}`,
		&empty:  `{"updates":[],"packageIndexTime":"2024-01-02T03:04:05Z"}`,
		&stale:  `{"updates":[{"name":"demo","version":"1.0","available":"2.0","loaded":true}],"packageIndexStale":true}`,
		&plan:   `{"upgradePlan":9,"upgrades":[{"name":"demo","version":"1.0","available":"2.0","repository":"file:///local","library":"/readonly","status":"read-only","error":"Cannot write"}]}`,
	} {
		if err := json.Unmarshal([]byte(raw), dst); err != nil {
			t.Fatal(err)
		}
	}
	if absent.Updates != nil || absent.PackageIndexError == "" || empty.Updates == nil || len(empty.Updates) != 0 || empty.PackageIndexTime == "" ||
		!stale.PackageIndexStale || len(stale.Updates) != 1 || !stale.Updates[0].Loaded || stale.Updates[0].Available != "2.0" ||
		plan.UpgradePlan != 9 || len(plan.Upgrades) != 1 || plan.Upgrades[0].Library != "/readonly" || plan.Upgrades[0].Error != "Cannot write" {
		t.Fatal("lost offline state or a package plan field")
	}
}
