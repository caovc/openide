package webpreview

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"

	"github.com/vivaui/viva/app"
)

// ShinyPage displays a running local Shiny app. Unlike an HTML file it needs a
// live WebSocket, so it never uses the file server or the host message bridge.
const ShinyPage = "shiny"

// ShinySite is private to a single WebView and one execution of runApp.
type ShinySite struct {
	page    *shinyPreview
	claimed atomic.Bool
}

// OpenShinySite prepares the route off the window thread. The caller owns it
// until it hands it to Open. Cancelling ctx disconnects even a busy page.
func OpenShinySite(ctx context.Context, address string) (*ShinySite, error) {
	page, err := openShinyPreview(ctx, address)
	if err != nil {
		return nil, err
	}
	return &ShinySite{page: page}, nil
}

// Close revokes the route and disconnects its WebSocket. Repeated calls are safe.
func (s *ShinySite) Close() {
	if s != nil && s.page != nil {
		s.page.close()
	}
}

func (p *Page) shinyWeb() (app.WebViewConfig, error) {
	s := p.config.Shiny
	if s == nil || s.page == nil || s.page.ctx.Err() != nil || !s.claimed.CompareAndSwap(false, true) {
		return app.WebViewConfig{}, errors.New("webpreview: missing or expired Shiny session")
	}
	cancel := p.cancel
	p.cancel = func() {
		cancel()
		s.Close()
	}
	root := s.page.origin() + "/"
	// Viva refuses Proxy on engines that cannot force all traffic through
	// it, including WebSockets, DNS and loopback. Never retry without it.
	return app.WebViewConfig{
		URL: root, Proxy: s.page.Addr().String(), Ephemeral: true,
		BridgeMainFrameOnly: true,
		Navigate: func(nav app.WebNavigation) bool {
			return s.page.ctx.Err() == nil && nav.MainFrame && strings.HasPrefix(nav.URL, root)
		},
		OnLoad: func(load app.WebLoad) {
			if load.Phase == app.WebLoadStarted {
				p.site.loadError = ""
			} else if load.Phase == app.WebLoadFinished && load.Code != app.WebLoadNoError && load.Code != app.WebLoadCancelled {
				p.site.loadError = load.Code.String()
			}
			if p.config.OnLoad != nil {
				p.config.OnLoad(load)
			}
		},
		OnProcessFailed: p.processFailed,
	}, nil
}
