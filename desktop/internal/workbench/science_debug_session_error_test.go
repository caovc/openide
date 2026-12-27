package workbench

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestDebugRCurrentSessionLaunchErrors(t *testing.T) {
	live := &debugSession{console: &scienceDebugConsole{}}
	standalone := &debugSession{}
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		a := &App{systemLanguage: lang}
		// Exercise the real adapter preflight after a console disappeared.
		err := a.openDebugConsoleTransport(t.Context(), &project{}, live, "")
		if !errors.Is(err, datasession.ErrUnavailable) {
			t.Fatalf("lost the unavailable console error: %v", err)
		}
		for _, test := range []struct {
			err error
			key string
		}{
			{err, "desktop.science.debug.session.unavailable"},
			{datasession.ErrArkDebugBusy, "desktop.science.debug.session.changed"},
			{datasession.ErrArkDebugQueueFull, "desktop.science.debug.session.pendingLimit"},
			{errors.Join(datasession.ErrArkDebugFailed, datasession.ErrUnavailable), "desktop.science.debug.session.cleanup"},
		} {
			wrapped := fmt.Errorf("private adapter path: %w", test.err)
			want := i18n.Shared(lang, test.key)
			if got := a.debugSessionFailureText(live, wrapped); got != want || got == "" || got == test.key || strings.Contains(got, "private adapter") {
				t.Fatalf("incorrect live diagnostic for %s: %q", test.key, got)
			}
			if got := a.debugSessionFailureText(standalone, wrapped); got != a.debugFailureText(wrapped) {
				t.Fatalf("changed an independent debugger failure: %q", got)
			}
		}
		other := errors.New("user script error")
		if got := a.debugSessionFailureText(live, other); got != other.Error() {
			t.Fatalf("lost script error: %q", got)
		}
	}
}
