package workbench

import (
	"path/filepath"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
)

func (f scienceBuildFile) actions(lang i18n.Language) (test, peer scienceBuildAction) {
	test = scienceBuildAction{
		title: i18n.SharedFormat(lang, "desktop.science.buildFile.test", map[string]string{"file": filepath.Base(f.test)}),
		tip:   i18n.SharedFormat(lang, "desktop.science.buildFile.testTip", map[string]string{"path": f.test}),
		icon:  icons.FlaskConical,
	}
	peer = scienceBuildAction{
		title: i18n.Shared(lang, "desktop.science.buildFile.openTest"),
		tip:   i18n.SharedFormat(lang, "desktop.science.buildFile.openTip", map[string]string{"path": f.peer}),
		icon:  icons.FileCode,
	}
	if f.current == f.test {
		peer.title = i18n.Shared(lang, "desktop.science.buildFile.openSource")
	}
	return test, peer
}
