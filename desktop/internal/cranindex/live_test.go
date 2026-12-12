package cranindex

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// TestLiveCRAN is an opt-in integration test only. A reachable mirror must
// yield a real, complete index. Never hide a decoder failure behind a retry.
func TestLiveCRAN(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_CRAN") != "1" {
		t.Skip("set OPENIDE_TEST_CRAN=1 to check public CRAN mirrors")
	}
	for _, mirror := range []string{
		"https://cloud.r-project.org",
		"https://cran.r-project.org",
		"https://cran.rstudio.com",
		"https://ftp.osuosl.org/pub/cran",
		"https://mirrors.tuna.tsinghua.edu.cn/CRAN",
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		index, err := Fetch(ctx, mirror)
		cancel()
		if err != nil {
			var network net.Error
			if errors.Is(err, errUnavailable) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) {
				t.Logf("%s unavailable: %v", mirror, err)
				continue
			}
			t.Fatalf("%s: %v", mirror, err)
		}
		if len(index) < 20_000 {
			t.Fatalf("%s returned only %d packages", mirror, len(index))
		}
		found := make(map[string]string)
		for _, pkg := range index {
			switch pkg.Name {
			case "ggplot2", "dplyr", "data.table":
				found[pkg.Name] = pkg.Version
			}
		}
		if len(found) != 3 {
			t.Fatalf("%s missing ggplot2, dplyr or data.table: %v", mirror, found)
		}
		t.Logf("%s: %d packages, %v", mirror, len(index), found)
		return
	}
	t.Skip("all public CRAN mirrors unavailable; see connection errors above")
}
