package workbench

import (
	"context"
	"errors"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

type scienceRChoice struct {
	launcher, version string
}

type scienceRDiscovery struct {
	cancel  context.CancelFunc
	choices []scienceRChoice
	failed  bool
}

func (s *scienceState) stopRDiscovery() {
	if scan := s.rDiscovery; scan != nil && scan.cancel != nil {
		scan.cancel()
	}
	s.rDiscovery = nil
}

// This is a menu-scoped inventory. Reuse the package reader's size, file type
// and DCF checks. Never run a candidate to render a version label.
func (a *App) discoverScienceR(p *project) {
	if a.project != p || a.closingProject || p.scienceLayout.menu != itemScience ||
		p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R || p.science.rDiscovery != nil {
		return
	}
	s := &p.science
	selected := []string{a.scienceLauncher(&integrations.R), s.launcher}
	for _, rec := range s.rSessions {
		selected = append(selected, rec.launcher)
	}
	scan := &scienceRDiscovery{}
	s.rDiscovery = scan
	scan.cancel = a.background(p, 4*time.Second, func(ctx context.Context) func(*App) {
		installations, err := datasession.DiscoverRInstallations(ctx, selected)
		var choices []scienceRChoice
		for _, installation := range installations {
			if ctx.Err() != nil {
				break
			}
			choice := scienceRChoice{launcher: installation.Launcher}
			if installation.BasePackage != "" {
				pkg, readErr := readScienceBuildPackage(installation.BasePackage)
				if readErr != nil {
					err = errors.Join(err, readErr)
				} else if pkg.name == "base" {
					choice.version = pkg.version
				}
			}
			choices = append(choices, choice)
		}
		// log-exempt: 用户取消：关闭菜单或项目时丢弃本次读取。
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return func(a *App) {
			if p.science.rDiscovery != scan {
				return
			}
			scan.cancel, scan.choices, scan.failed = nil, choices, err != nil
			if err != nil {
				a.backgroundFailed("science_r_discovery", documentLogError(err))
			}
		}
	})
}
