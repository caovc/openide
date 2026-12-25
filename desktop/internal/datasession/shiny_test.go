package datasession

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShinyReceiptAddress(t *testing.T) {
	dir := t.TempDir()
	receipt, err := prepareShinyReceipt(dir, 18, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer receipt.close()
	name := filepath.Join(dir, receipt.name)
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []string{
		"http://127.0.0.1:5555",
		"http://127.0.0.1:80\n",
		"http://127.0.0.1:01234\n",
		"https://127.0.0.1:5555\n",
		"http://127.0.0.1:65536\n",
		"http://127.0.0.1:5678@other\n",
		"http://localhost:5123\n",
		"http://127.0.0.1:5123/?x\n",
		"http://127.0.0.1:5123\nhttp://127.0.0.1:5124\n",
		strings.Repeat("x", 10000),
	} {
		write(value)
		if receipt.address() != "" {
			t.Fatalf("unexpected accepted location %.70q", value)
		}
	}
	const address = "http://127.0.0.1:5555"
	write(address + "\n")
	if got := receipt.address(); got != address+"/" {
		t.Fatal(got)
	}
	next, err := prepareShinyReceipt(dir, 19, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer next.close()
	if next.address() != "" {
		t.Fatal("inherited the previous app address")
	}
	link := filepath.Join(dir, next.name)
	if err := os.Symlink(name, link); err == nil && next.address() != "" {
		t.Fatal("accepted linked receipt")
	}
}

func TestShinyReceiptBeyondLogLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	client := &Client{ctx: ctx, dir: dir}
	delivered := make(chan string, 2)
	receipt, err := prepareShinyReceipt(dir, 17, func(addr string) { delivered <- addr })
	if err != nil {
		t.Fatal(err)
	}
	defer receipt.close()
	preview := prepareConsolePreview(dir, 17)
	preview.shiny = receipt
	preview.raw = make([]byte, maxLog)
	stop := preview.watch(client, func(string) { t.Error("oversized preview resumed") })
	defer stop()
	path := filepath.Join(dir, receipt.name)
	if err := os.WriteFile(path, []byte("http://127.0.0.1:5151\n"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case addr := <-delivered:
		if addr != "http://127.0.0.1:5151/" {
			t.Fatal(addr)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("full console lost the endpoint")
	}
	stop()
	if preview.shiny != nil {
		t.Fatal("a second URL could replace the first")
	}
	receipt.close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("receipt retained")
	}
}
