package shortcuts

import (
	"runtime"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

func TestFindPluginChanges(t *testing.T) {
	const id = "plugin.test-action"
	t.Cleanup(func() { SetPluginActions(nil) })
	actions := []Action{{ID: id, Group: GroupToolWindows}}
	SetPluginActions(actions)
	actions[0].ID = "changed-by-caller"
	if got, ok := Find(id); !ok || got.ID != id || got.Group != GroupToolWindows {
		t.Fatal("plugin action did not retain its registered value")
	}
	SetPluginActions([]Action{{ID: id, Group: GroupEditor}})
	if got, ok := Find(id); !ok || got.Group != GroupEditor {
		t.Fatal("plugin action was not replaced")
	}
	SetPluginActions(nil)
	if _, ok := Find(id); ok {
		t.Fatal("removed plugin action is still present")
	}
	if got, ok := Find("search.files"); !ok || got.ID != "search.files" {
		t.Fatal("plugin changes removed a built-in action")
	}
}

func TestOwnerPluginDefaultsAndOverrides(t *testing.T) {
	const id = "plugin.test-action"
	t.Cleanup(func() { SetPluginActions(nil) })
	key := chord(keymap.Primary|gfx.ModifierShift, "i")
	SetPluginActions([]Action{{ID: id, Defaults: chords(key)}})
	var defaults Overrides
	if owner, ok := defaults.Owner(key, ""); !ok || owner.ID != id {
		t.Fatal("the active plugin should own its default key")
	}
	if _, ok := defaults.Owner(key, id); ok {
		t.Fatal("the excluded plugin still claimed its key")
	}
	custom := defaults.With(id, nil).With("editor.find", chords(key))
	if owner, ok := custom.Owner(key, ""); !ok || owner.ID != "editor.find" {
		t.Fatal("a user override must take precedence over the removed default")
	}
	SetPluginActions(nil)
	if _, ok := defaults.Owner(key, ""); ok {
		t.Fatal("the removed plugin retained its key")
	}
}

func BenchmarkFind(b *testing.B) {
	const plugin = "plugin.test-action"
	SetPluginActions([]Action{{ID: plugin}})
	b.Cleanup(func() { SetPluginActions(nil) })
	for _, id := range []string{"search.files", plugin, "missing.action"} {
		b.Run(id, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				Find(id)
			}
		})
	}
}

// Keycaps' glyph set comes from the build target of the viva keymap package, so each CI
// runner checks the expectation for its own platform.
func TestKeycapsOnThisPlatform(t *testing.T) {
	if runtime.GOOS == "darwin" {
		if got, want := Keycaps(chord(gfx.ModifierMeta|gfx.ModifierShift, "o")), "⇧⌘O"; got != want {
			t.Fatalf("macOS keycaps = %q, want %q", got, want)
		}
		return
	}
	if got, want := Keycaps(chord(gfx.ModifierControl|gfx.ModifierShift, "o")), "Ctrl+Shift+O"; got != want {
		t.Fatalf("other keycaps = %q, want %q", got, want)
	}
}

func TestDoubleShiftLabelPerPlatform(t *testing.T) {
	if got, want := doubleShiftFor(true), "⇧⇧"; got != want {
		t.Fatalf("macOS double shift = %q, want %q", got, want)
	}
	if got, want := doubleShiftFor(false), "Shift+Shift"; got != want {
		t.Fatalf("other double shift = %q, want %q", got, want)
	}
}

// The empty-editor hints read Label, so a user's change must show up there and defaults must
// match what the menus show.
func TestLabelFollowsUserOverride(t *testing.T) {
	var overrides Overrides
	action, ok := Find("search.files")
	if !ok {
		t.Fatal("search.files is not registered")
	}
	if got, want := overrides.Label(i18n.For(i18n.English), "search.files"), Keycaps(action.Defaults[0]); got != want {
		t.Fatalf("default label = %q, want %q", got, want)
	}

	changed := chord(keymap.Primary|gfx.ModifierAlt, "x")
	overrides = overrides.With("search.files", []keymap.Chord{changed})
	if got, want := overrides.Label(i18n.For(i18n.English), "search.files"), Keycaps(changed); got != want {
		t.Fatalf("overridden label = %q, want %q", got, want)
	}
}

// Regression test for #2406: Git sync commands are registered in the shortcut catalog
// and no two catalog actions share a default chord.
func TestGitSyncShortcutsRegisteredWithoutDefaultConflicts(t *testing.T) {
	for _, id := range []string{"git.pull", "git.push", "git.fetch", "git.updateBranch"} {
		action, ok := Find(id)
		if !ok {
			t.Fatalf("%s is not registered in shortcuts.Catalog", id)
		}
		if action.Group != GroupGit {
			t.Fatalf("%s group = %v, want GroupGit", id, action.Group)
		}
	}

	seen := map[keymap.Chord]string{}
	for _, action := range Catalog {
		for _, c := range action.Defaults {
			if other, dup := seen[c]; dup {
				t.Fatalf("default chord %v conflicts between %s and %s", c, other, action.ID)
			}
			seen[c] = action.ID
		}
	}
}
