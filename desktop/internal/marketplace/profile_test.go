package marketplace

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
)

type profileEvaluator struct{ *core.Client }

func (profileEvaluator) ValidateMarketplaceIndex(context.Context, json.RawMessage, core.MarketplaceSourceKind, string, map[string][]int) (core.MarketplaceIndex, error) {
	return core.MarketplaceIndex{Plugins: []core.MarketplacePlugin{
		{ID: "dev.lithe.test.single", Tags: []string{"language", "java"}},
		{ID: "dev.lithe.test.script", Tags: []string{"language", "javascript"}},
		{ID: "dev.lithe.test.server", Tags: []string{"tomcat"}},
	}}, nil
}

func TestProfileFetchFiltersTheValidatedIndex(t *testing.T) {
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
	})}
	service := New(profileEvaluator{core.NewClient()}, client)
	snapshot, err := service.Fetch(t.Context(), "https://github.com/example/lithe-plugins", core.MarketplaceThirdParty, "darwin-arm64", nil)
	if err != nil || len(snapshot.Index.Plugins) != 1 || snapshot.Index.Plugins[0].ID != "dev.lithe.test.script" || snapshot.Index.Plugins[0].MarketplaceIndexURL == "" {
		t.Fatalf("marketplace: %+v, %v", snapshot.Index, err)
	}
}
