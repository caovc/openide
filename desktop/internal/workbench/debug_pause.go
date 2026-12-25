package workbench

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
)

const debugPauseOperationPrefix = "control-pause-"

// A successful DAP pause response only acknowledges the command. Until a
// stopped event arrives the program is still running and Stop remains usable.
// Keep this deadline independent of the selected frame and session tab.
type debugPause struct {
	sequence uint64
	id       string
	sent     bool
	timer    *time.Timer
	cancel   context.CancelFunc
	failure  string
}

func (d *debugState) canPause() bool {
	s := d.activeSession()
	return s != nil && d.state == "running" && s.pause.id == ""
}

func (s *debugSession) beginPause() string {
	p := &s.pause
	p.sequence++
	p.id = fmt.Sprintf("%s%s-%d", debugPauseOperationPrefix, s.id, p.sequence)
	p.sent = false
	p.failure = ""
	return p.id
}

func (p *debugPause) wait(a *App, id string, cancel context.CancelFunc) {
	p.cancel = cancel
	p.timer = time.AfterFunc(debugOperationTimeout, func() {
		a.post(func(a *App) { p.fail(a, id, context.DeadlineExceeded) })
	})
}

func (p *debugPause) fail(a *App, id string, err error) {
	if id != p.id || id == "" {
		return
	}
	p.clear()
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		p.failure = i18n.Shared(a.language(), "desktop.debug.pause.timeout")
	case err.Error() == "":
		p.failure = a.text.Debug.Failed
	default:
		p.failure = err.Error()
	}
}

func (p *debugPause) clear() {
	if p.timer != nil {
		p.timer.Stop()
		p.cancel()
	}
	*p = debugPause{sequence: p.sequence}
}
