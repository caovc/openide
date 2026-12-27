package workbench

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"sync"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/bridge"
)

// The window owns both pointers. A new project or trust decision gets a new
// host, so a queued request from an earlier listener cannot borrow its grant.
type scienceAgentState struct {
	host    *scienceAgentHost
	pending *scienceAgentCall
}

type scienceAgentHost struct {
	ctx    context.Context
	cancel context.CancelFunc
	root   string

	// Only background conversation starts touch the listener.
	mu     sync.Mutex
	server *bridge.Server
}

type scienceAgentCall struct {
	scienceAgentTool
	ctx      context.Context
	host     *scienceAgentHost
	done     chan scienceAgentAnswer
	prompt   *pluginPrompt
	client   *datasession.Client
	selected *integrations.Provider
}

type scienceAgentAnswer struct {
	value any
	err   error
}

func (a *App) scienceAgentProject(p *project) bool {
	return p != nil && a.project == p && !p.standalone && p.remote == nil &&
		p.ctx != nil && p.ctx.Err() == nil && p.trust.allowed()
}

// Capture the workspace on the window thread. Start the listener off-thread
// before the CLI discovers tools, once per project even on concurrent resumes.
func (a *App) prepareScienceAgent(p *project) func(context.Context) {
	if !a.scienceAgentProject(p) {
		return func(context.Context) {}
	}
	if p.scienceAgent.host == nil {
		ctx, cancel := context.WithCancel(p.ctx)
		p.scienceAgent.host = &scienceAgentHost{ctx: ctx, cancel: cancel, root: p.root}
	}
	h := p.scienceAgent.host
	return func(ctx context.Context) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if ctx.Err() != nil || h.ctx.Err() != nil {
			return
		}
		if h.server != nil {
			select {
			case <-h.server.Done():
			default:
				return
			}
		}
		server, err := bridge.Listen(h.ctx, h.root, func(ctx context.Context, call bridge.Call) (any, error) {
			return a.handleScienceAgent(ctx, p, h, call)
		})
		if err != nil {
			if h.ctx.Err() == nil {
				a.backgroundFailedIn(ctx, "science_agent_listen", documentLogError(err))
			}
			// Failure to publish local tools should not disable ordinary chat.
			return
		}
		h.server = server
	}
}

// Called from the bridge goroutine. All accesses to the project, including
// the consent dialog and the interpreter, happen in the posted window turn.
func (a *App) handleScienceAgent(ctx context.Context, p *project, h *scienceAgentHost, call bridge.Call) (any, error) {
	tool, err := parseScienceAgentTool(call)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	stop := context.AfterFunc(h.ctx, cancel)
	defer stop()
	tool.request.AgentCall = rand.Text()
	pending := &scienceAgentCall{scienceAgentTool: tool, ctx: ctx, host: h, done: make(chan scienceAgentAnswer, 1)}
	a.post(func(a *App) { a.queueScienceAgent(p, pending) })
	select {
	case <-ctx.Done():
		// A cancelled agent stops waiting. Only an explicit interpreter
		// stop may interrupt code previously approved by the user.
		a.post(func(a *App) {
			if p.scienceAgent.pending == pending {
				a.cancelScienceAgentCall(p)
			}
		})
		return nil, ctx.Err()
	case result := <-pending.done:
		if result.err != nil {
			return nil, result.err
		}
		if ctx.Err() != nil || h.ctx.Err() != nil {
			return nil, bridge.ErrUnavailable
		}
		// Bound encoded bytes, including escapes. Never serialize the raw
		// interpreter response, which also contains unrelated session data.
		data, err := json.Marshal(result.value)
		if err != nil {
			return nil, bridge.ErrFailed
		}
		if len(data) > 256<<10 {
			return nil, bridge.ErrTooLarge
		}
		if ctx.Err() != nil || h.ctx.Err() != nil {
			return nil, bridge.ErrUnavailable
		}
		return json.RawMessage(data), nil
	}
}

func (a *App) checkScienceAgent(p *project, c *scienceAgentCall) error {
	if !a.scienceAgentProject(p) || p.scienceAgent.host != c.host || c.host.ctx.Err() != nil ||
		c.ctx.Err() != nil || p.root != c.host.root {
		return bridge.ErrUnavailable
	}
	s := &p.science
	if s.client.ArkDebugFailed() {
		return bridge.ErrUnavailable
	}
	if s.busy || s.workspaceFile != nil || s.sasFlowView.run.Token != "" ||
		(p.scienceAgent.pending != nil && p.scienceAgent.pending != c) {
		return bridge.ErrBusy
	}
	if c.provider != nil && c.provider != s.active() && (s.client != nil || s.activeRRecord().id != "" || s.panels.prompt.Text() != "" || s.sasFlowView.locked()) {
		return bridge.ErrUnavailable
	}
	return nil
}

func (a *App) queueScienceAgent(p *project, c *scienceAgentCall) {
	if err := a.checkScienceAgent(p, c); err != nil {
		c.done <- scienceAgentAnswer{err: err}
		return
	}
	s := &p.science
	if err := c.prepare(s); err != nil {
		c.done <- scienceAgentAnswer{err: err}
		return
	}
	c.client, c.selected = s.client, s.active()
	p.scienceAgent.pending = c
	lang := a.language()
	// pluginPrompt focuses the final action. Enter and Escape both deny.
	c.prompt = &pluginPrompt{
		title:   i18n.Shared(lang, "desktop.scienceAgent.title"),
		text:    c.approval(lang, p.name),
		mono:    true,
		actions: []string{i18n.Shared(lang, "desktop.scienceAgent.allow"), i18n.Shared(lang, "desktop.scienceAgent.deny")},
		onAnswer: func(choice *int) {
			if p.scienceAgent.pending != c {
				return
			}
			c.prompt = nil
			if choice == nil || *choice != 0 {
				a.finishScienceAgent(p, c, nil, bridge.ErrDenied)
				return
			}
			if err := a.checkScienceAgent(p, c); err != nil {
				a.finishScienceAgent(p, c, nil, err)
				return
			}
			if s.client != c.client || s.active() != c.selected {
				a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
				return
			}
			a.runScienceAgent(p, c)
		},
	}
	a.prompts.queue = append(a.prompts.queue, c.prompt)
}

func (a *App) runScienceAgent(p *project, c *scienceAgentCall) {
	s := &p.science
	switch c.tool {
	case "session_status":
		a.finishScienceAgent(p, c, map[string]any{
			"language": s.active().Name, "running": s.client != nil, "objects": len(s.objects),
			"libraries": len(s.libraries), "plots": len(s.plotPaths), "widget": s.widgetPreview != nil,
		}, nil)
	case "session_log":
		a.finishScienceAgent(p, c, scienceAgentLog(s.log, c.lines), nil)
	case "r_plot":
		if c.index < 1 || c.index > len(s.plotPaths) || s.plotPaths[c.index-1] != c.plot {
			a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
			return
		}
		// An approved request to show an R plot should reveal the R view,
		// even when the user is currently previewing the SAS workspace.
		a.showScienceSessionProfile(p, &integrations.R)
		if p.scienceProfile() != &integrations.R || s.active() != &integrations.R {
			a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
			return
		}
		if s.plotIndex != c.index-1 {
			s.selectPlot(c.index - 1)
		} else {
			s.gallery.open = false
		}
		a.selectScienceTool(p, itemSciencePlots)
		if !a.chrome.isOpen(catalogIndex[itemSciencePlots]) {
			a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
			return
		}
		a.finishScienceAgent(p, c, map[string]any{"shown": true, "index": c.index, "total": len(s.plotPaths)}, nil)
	default:
		if s.client == nil {
			if s.active() != c.provider && (s.panels.prompt.Text() != "" || s.sasFlowView.locked()) {
				a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
				return
			}
			s.provider = c.provider
		}
		if c.request.Op == "execute" || c.request.Op == "help" || c.request.Op == "widget" {
			a.showScienceSessionProfile(p, c.provider)
			if p.scienceProfile() != c.provider {
				a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
				return
			}
		}
		a.sendScience(p, c.request)
		if !s.busy || s.client == nil {
			a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
			return
		}
		c.client = s.client
	}
}

func (a *App) scienceAgentFinished(p *project, req datasession.Request, r datasession.Response, err error) {
	c := p.scienceAgent.pending
	if req.AgentCall == "" || c == nil || c.request.AgentCall != req.AgentCall || c.prompt != nil {
		return
	}
	if err != nil {
		a.finishScienceAgent(p, c, nil, bridge.ErrFailed)
		return
	}
	if !a.scienceAgentProject(p) || c.ctx.Err() != nil || p.scienceAgent.host != c.host ||
		c.client != p.science.client || p.science.active() != c.provider {
		a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
		return
	}
	a.finishScienceAgent(p, c, c.result(r), nil)
}

func (a *App) finishScienceAgent(p *project, c *scienceAgentCall, value any, err error) {
	if p.scienceAgent.pending != c {
		return
	}
	if c.prompt != nil {
		a.dropPrompt(c.prompt)
	}
	p.scienceAgent.pending = nil
	c.done <- scienceAgentAnswer{value: value, err: err}
}

func (a *App) cancelScienceAgentCall(p *project) {
	if c := p.scienceAgent.pending; c != nil {
		a.finishScienceAgent(p, c, nil, bridge.ErrUnavailable)
	}
}

func (a *App) closeScienceAgent(p *project) {
	a.cancelScienceAgentCall(p)
	if h := p.scienceAgent.host; h != nil {
		p.scienceAgent.host = nil
		// bridge.Listen closes the endpoint and removes its credentials
		// when this lifetime ends. Never wait for network IO on the window.
		h.cancel()
	}
}
