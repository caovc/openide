package workbench

import (
	"maps"
	"unicode"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/pluginhost"
	"github.com/caovc/openide/integrations"
	appupdate "github.com/vivaui/viva/update"
)

func (adapter debugAdapter) isPackagedArk() bool {
	d := adapter.Declaration
	return adapter.PluginID == scienceArkID && d.AdapterID == integrations.R.DebugAdapterID &&
		d.Transport == "stdio" && d.LaunchKind == pluginhost.LaunchPackaged
}

// The first adapter that can answer exceptionInfo also removes this
// host-only opt-in from the environment passed to the R interpreter.
func (adapter debugAdapter) supportsArkConditionInfo() bool {
	if !adapter.isPackagedArk() {
		return false
	}
	order, err := appupdate.Compare(adapter.Version, "0.2.11")
	return err == nil && order >= 0
}

func (start debugStart) enableArkConditionInfo(trusted bool) bool {
	return trusted && start.request == "launch" && start.adapter.supportsArkConditionInfo()
}

func (launch *preparedDebugLaunch) enableArkConditionInfo() {
	launch.Environment = maps.Clone(launch.Environment)
	if launch.Environment == nil {
		launch.Environment = make(map[string]string)
	}
	launch.Environment["OPENIDE_ARK_EXCEPTION_INFO"] = "1"
}

func (d *debugState) negotiatedArkConditionInfo() bool {
	session := d.rWatchSession()
	return session != nil && d.capabilities != nil && d.capabilities.SupportsExceptionInfoRequest && session.adapter.supportsArkConditionInfo()
}

// Read the class only when the user opens the full message. The original
// description is authoritative and remains available even on old adapters,
// unrecognized condition classes or rejected metadata requests.
func (a *App) inspectArkCondition(p *project, dialog *debugRConditionDialog) {
	d := &p.debug
	thread, trust := d.selectedThread, p.trust.revision
	current := func() bool {
		return a.project == p && !a.closingProject && p.trust.allowed() && p.trust.revision == trust &&
			d.conditionDialog == dialog && dialog.open && d.exceptionStop == dialog.stop && d.showingRCondition() &&
			d.negotiatedArkConditionInfo() && !d.resumingRFrame() && d.pausedThread != nil && *d.pausedThread == thread &&
			d.selectedThread == thread && thread > 0
	}
	if !current() {
		return
	}
	dialog.pending = a.inspectThreadException(p, thread, debugOperationHandlers{
		stopScoped: true,
		failed:     func(*App, string, bool) { dialog.pending = "" },
		done: func(_ *App, result core.DebugOperationResult) {
			dialog.pending = ""
			info := result.ExceptionInfo
			if !current() || result.Kind != "exceptionInfo" || info == nil || info.Description != dialog.stop.Description ||
				info.ExceptionID == "" || len(info.ExceptionID) > 128 {
				return
			}
			for _, r := range info.ExceptionID {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '-' && r != '_' {
					return
				}
			}
			dialog.class = info.ExceptionID
		},
	})
}
