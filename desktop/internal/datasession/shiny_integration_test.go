package datasession

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The marker in regular output is intentionally fake. A launch that
// exhausts the console preview must still publish its own listener.
func TestArkShinyReceiptLifecycle(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_SHINY") != "1" {
		t.Skip("requires Ark and shiny")
	}
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if !filepath.IsAbs(adapter) {
		t.Fatal("provide an absolute path to the Ark adapter")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
	defer cancel()
	root := t.TempDir()
	client := NewWithArk(ctx, root, "", func(context.Context) (string, error) { return adapter, nil })
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.Wait(ctx); err != nil {
			t.Error(err)
		}
	})
	check := func(code string) {
		t.Helper()
		reply, err := client.Do(ctx, Request{Op: "execute", Code: code})
		if err != nil || !reply.OK {
			t.Fatalf("R session: %v %s", err, reply.Error)
		}
	}
	check("stopifnot(requireNamespace('shiny',quietly=TRUE)); start_pid <- Sys.getpid()")
	const app = `shiny::shinyApp(shiny::fluidPage("OpenIDE"),function(input,output,session){})`
	const fake = `message("Listening on http://127.0.0.1:65535")`
	for _, tc := range []struct {
		name, source string
		running      bool
	}{
		{"before-listen-error", fake + `; stop("cancelled before launch")`, false},
		{"full-console", `cat(strrep("Q",262144L),"\\n"); ` + fake + "; " + app, true},
		{"same-session", fake + "; " + app, true},
	} {
		if !t.Run(tc.name, func(t *testing.T) {
			target := filepath.Join(root, "app.R")
			if err := os.WriteFile(target, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			req := Request{Op: "execute", Code: ShinyCommand(target, false), MergeConsole: true}
			handle := client.PrepareInterrupt(&req)
			if handle == nil {
				t.Fatal("missing interrupt")
			}
			type result struct {
				reply Response
				err   error
			}
			done, ready := make(chan result, 1), make(chan string, 2)
			go func() {
				r, err := client.DoShiny(ctx, req, nil, func(string) {}, nil, func(address string) { ready <- address })
				done <- result{r, err}
			}()
			select {
			case address := <-ready:
				if !tc.running || address == "http://127.0.0.1:65535/" {
					t.Fatal("accepted a console message")
				}
				browser := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				response, err := browser.Get(address)
				if err != nil {
					t.Fatal(err)
				}
				response.Body.Close()
				if response.StatusCode != 200 {
					t.Fatal(response.Status)
				}
				if err := handle.Send(ctx); err != nil {
					t.Fatal(err)
				}
				select {
				case r := <-done:
					if r.err != nil || !r.reply.Interrupted {
						t.Fatalf("interrupt: %v %s", r.err, r.reply.Error)
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			case r := <-done:
				if tc.running || r.err != nil || r.reply.OK {
					t.Fatalf("unexpected exit: %v %s", r.err, r.reply.Error)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if len(ready) != 0 {
				t.Fatal("published more than once")
			}
			entries, err := os.ReadDir(client.ArkDirectory())
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), "shiny-") {
					t.Fatal("orphaned endpoint receipt")
				}
			}
		}) {
			return
		}
		check("stopifnot(start_pid==Sys.getpid())")
	}
}
