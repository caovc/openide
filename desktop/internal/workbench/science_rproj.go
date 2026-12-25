package workbench

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/rowkey"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rproj"
	"github.com/vivaui/viva/ui"
)

// scienceRprojState shares one .Rproj read between the editors and the variables panel.
// The report is filled off the UI thread. Open keeps the detail visible.
type scienceRprojState struct {
	open    bool
	root    string
	token   uint64
	loading bool
	pending bool
	ready   bool
	failed  bool
	report  rproj.Report
}

func scienceRprojVisible(p *project) bool {
	return localRProject(p) && p.science.active() == &integrations.R
}

func scienceRprojSummaryKind(v scienceRprojState) string {
	if v.failed {
		return "failed"
	}
	if !v.ready {
		return "loading"
	}
	switch v.report.Problem {
	case rproj.ProblemNotFile:
		return "not_file"
	case rproj.ProblemTooLarge:
		return "too_large"
	case rproj.ProblemMalformed:
		return "malformed"
	case rproj.ProblemEncoding:
		return "encoding"
	}
	if v.report.File == "" {
		return "none"
	}
	if v.report.OthersTruncated {
		return "many_truncated"
	}
	if len(v.report.Others) > 0 {
		return "many"
	}
	return "ready"
}

func (a *App) ensureScienceRproj(p *project) {
	if !localRProject(p) {
		return
	}
	v := &p.rproj
	if v.root == p.root && (v.loading || v.ready || v.failed) {
		return
	}
	a.reloadScienceRproj(p)
}

func (a *App) reloadScienceRproj(p *project) {
	if !localRProject(p) || p.root == "" {
		return
	}
	v := &p.rproj
	if v.loading && v.root == p.root {
		v.pending = true
		return
	}
	v.pending = false
	v.token++
	token := v.token
	v.loading = true
	v.failed = false
	v.root = p.root
	root := p.root
	a.background(p, 2*time.Second, func(ctx context.Context) func(*App) {
		report, err := rproj.Inspect(ctx, root)
		return func(a *App) {
			if a.project != p || p.root != root || p.rproj.token != token {
				return
			}
			state := &p.rproj
			state.loading = false
			if state.pending {
				a.reloadScienceRproj(p)
				return
			}
			defer a.applyProjectIndents(p)
			if err != nil {
				state.ready = false
				state.failed = true
				state.report = rproj.Report{}
				// log-exempt: 用户取消：项目关闭后不再读取项目文件。
				if errors.Is(err, context.Canceled) {
					return
				}
				a.backgroundFailed("science_rproj_read", documentLogError(err))
				return
			}
			state.ready = true
			state.failed = false
			state.report = report
			switch report.Problem {
			case rproj.ProblemMalformed:
				a.backgroundFailed("science_rproj_read", rproj.ErrMalformed)
			case rproj.ProblemEncoding:
				a.backgroundFailed("science_rproj_encoding", rproj.ErrEncoding)
			case rproj.ProblemNotFile, rproj.ProblemTooLarge:
				a.backgroundFailed("science_rproj_read", rproj.ErrUnreadable)
			}
		}
	})
}

func (a *App) scienceRprojBar(c ui.C, p *project) {
	v := &p.rproj
	lang := a.language()
	ui.Row(c.Part("rproj-bar")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		label := i18n.Shared(lang, "desktop.science.rproj.open")
		if _, clicked := a.toolIconButton(c.Part("rproj-open"), label, icons.FileText, v.open, false); clicked {
			v.open = !v.open
			if v.open {
				a.performed("science.rproj.open", surfaceButton)
				c.After(func() { a.reloadScienceRproj(p) })
			}
		}
		text := a.scienceRprojSummaryText(lang, p.projectOptions())
		color := a.colors.Subtle
		if v.failed || (v.ready && v.report.Problem != "") {
			color = a.colors.Warning
		}
		ui.Text(c, text).Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(color)
	})
	if !p.trust.allowed() {
		ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.untrusted")).FillWidth().MinWidth(0).PadX(8).Ellipsis().EllipsisTooltip(true).Color(a.colors.Warning)
	}
	if v.open {
		a.scienceRprojDetail(c, p)
	}
}

func (a *App) scienceRprojSummaryText(lang i18n.Language, v scienceRprojState) string {
	switch scienceRprojSummaryKind(v) {
	case "failed":
		return i18n.Shared(lang, "desktop.science.rproj.readFailed")
	case "loading":
		return i18n.Shared(lang, "desktop.science.rproj.loading")
	case "not_file":
		return i18n.SharedFormat(lang, "desktop.science.rproj.summaryNotFile", map[string]string{"file": v.report.File})
	case "too_large":
		return i18n.SharedFormat(lang, "desktop.science.rproj.summaryTooLarge", map[string]string{"file": v.report.File})
	case "malformed":
		return i18n.SharedFormat(lang, "desktop.science.rproj.summaryMalformed", map[string]string{
			"file": v.report.File, "line": strconv.Itoa(v.report.Line),
		})
	case "encoding":
		return i18n.SharedFormat(lang, "desktop.science.rproj.summaryEncoding", map[string]string{
			"file": v.report.File, "line": strconv.Itoa(v.report.Line),
		})
	case "none":
		return i18n.Shared(lang, "desktop.science.rproj.summaryNone")
	case "many_truncated":
		return i18n.SharedFormat(lang, "desktop.science.rproj.summaryManyTruncated", map[string]string{"file": v.report.File})
	case "many":
		return i18n.SharedFormat(lang, "desktop.science.rproj.summaryMany", map[string]string{
			"file":    v.report.File,
			"count":   strconv.Itoa(len(v.report.Others)),
			"adopted": strconv.Itoa(v.report.Adopted),
			"ignored": strconv.Itoa(v.report.Ignored),
		})
	default:
		return i18n.SharedFormat(lang, "desktop.science.rproj.summary", map[string]string{
			"file":    v.report.File,
			"adopted": strconv.Itoa(v.report.Adopted),
			"ignored": strconv.Itoa(v.report.Ignored),
		})
	}
}

func (a *App) scienceRprojDetail(c ui.C, p *project) {
	v := &p.rproj
	lang := a.language()
	report := v.report
	indent := p.scriptIndent()
	ui.Scroll(c.Part("rproj-detail")).Scrollbars().FillWidth().MaxHeight(220).PadX(8).Gap(6).Children(func() {
		if report.File != "" {
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.selected", map[string]string{"file": report.File})).FillWidth().MinWidth(0).Ellipsis().EllipsisTooltip(true)
		}
		if report.OthersTruncated {
			ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.othersTruncated")).FillWidth().MinWidth(0).Color(a.colors.Subtle)
		} else if len(report.Others) > 0 {
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.others", map[string]string{
				"count": strconv.Itoa(len(report.Others)),
			})).FillWidth().MinWidth(0).Color(a.colors.Subtle)
		}
		var otherKeys rowkey.Keys
		for _, name := range report.Others {
			ui.Text(c.Key(otherKeys.Next(name)), name).FillWidth().MinWidth(0).Ellipsis().EllipsisTooltip(true)
		}
		ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.adoptedHeading")).Bold().Color(a.colors.Subtle)
		switch {
		case report.EncodingOK:
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.adoptedEncoding", map[string]string{
				"value": report.EncodingValue, "line": strconv.Itoa(report.EncodingLine),
			})).FillWidth().MinWidth(0)
		case report.Problem == rproj.ProblemEncoding:
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.encodingCorrupt", map[string]string{
				"line": strconv.Itoa(report.Line),
			})).FillWidth().MinWidth(0).Color(a.colors.Warning)
		case report.Problem == rproj.ProblemMalformed:
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.malformedDetail", map[string]string{
				"line": strconv.Itoa(report.Line),
			})).FillWidth().MinWidth(0).Color(a.colors.Warning)
		case indent.Unit == "":
			ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.adoptedNone")).FillWidth().MinWidth(0).Color(a.colors.Subtle)
		}
		switch {
		case indent.Unit == "\t":
			ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.editorTabs")).FillWidth().MinWidth(0)
		case indent.Unit != "":
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.editorSpaces", map[string]string{
				"count": strconv.Itoa(len(indent.Unit)),
			})).FillWidth().MinWidth(0)
		case indent.InvalidLine > 0:
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.indentInvalid", map[string]string{
				"line": strconv.Itoa(indent.InvalidLine),
			})).FillWidth().MinWidth(0).Color(a.colors.Warning)
		}
		ui.Row(c.Part("rproj-restore")).FillWidth().Height(24).Items(ui.Center).Gap(4).Children(func() {
			ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.restore")).Shrink(0)
			ui.Button(c.Part("rproj-restore-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).
				Tooltip(i18n.Shared(lang, "desktop.science.rproj.restoreHelp"))
			ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.restoreValue")).Color(a.colors.Subtle).Grow(1).MinWidth(0).Ellipsis()
		})
		for _, field := range report.Requested {
			if field.Name != "RestoreWorkspace" {
				continue
			}
			if field.Value == "" {
				ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.requestedEmpty", map[string]string{"name": field.Name})).FillWidth().MinWidth(0)
			} else {
				ui.Text(c, i18n.SharedFormat(lang, "desktop.science.rproj.requested", map[string]string{
					"name": field.Name, "value": field.Value,
				})).FillWidth().MinWidth(0)
			}
			break
		}
		ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.ignoredHeading")).Bold().Color(a.colors.Subtle)
		ignored := 0
		var fieldKeys rowkey.Keys
		for _, field := range report.Fields {
			if field.Status == rproj.StatusAdopted || field.Status == rproj.StatusCorrupt || indent.Applied(field.Line) {
				continue
			}
			ignored++
			value := strings.ReplaceAll(field.Value, "\n", " ")
			if value == "" {
				value = i18n.Shared(lang, "desktop.science.rproj.emptyValue")
			}
			ui.Row(c.Key(fieldKeys.Next(strconv.Itoa(field.Line)))).FillWidth().Height(22).Items(ui.Center).Gap(8).Children(func() {
				ui.Text(c, field.Name).Width(148).Shrink(0).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				ui.Text(c, value).Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
			})
		}
		if ignored == 0 {
			ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.ignoredEmpty")).FillWidth().MinWidth(0).Color(a.colors.Subtle)
		}
		if report.FieldsTruncated {
			ui.Text(c, i18n.Shared(lang, "desktop.science.rproj.fieldsTruncated")).FillWidth().MinWidth(0).Color(a.colors.Subtle)
		}
		if ui.Button(c.Part("rproj-refresh"), i18n.Shared(lang, "ui.refresh")).Small().Ghost().Icon(icons.RefreshCw).Clicked() {
			a.performed("science.rproj.refresh", surfaceButton)
			c.After(func() { a.reloadScienceRproj(p) })
		}
	})
}
