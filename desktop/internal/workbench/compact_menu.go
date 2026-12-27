package workbench

import (
	"runtime"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/sciencework"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Windows and Linux expose the same commands as the native macOS menu
// bar in a title-bar button. Keep one snapshot for the lifetime of the
// open popup. The closed button never collects commands.
type compactMenuState struct {
	project  *project
	document *document
	menus    []desktopMenu
}

// compactMenuButton declares the compact menu's button at the start of the title bar and the menu
// while it is open. It is declared on Windows and Linux only.
func (a *App) compactMenuButton(c ui.C) {
	if runtime.GOOS == "darwin" {
		return
	}
	k := c.Part("compact-menu")
	open := a.title.menuOpen
	button := ui.Row(k).Height(chromeIconButton).Shrink(0).Items(ui.Center).PadX(chromeEdge).
		Radius(a.theme.Metrics.RadiusItem()).
		HitWith(ui.ID(k), i18n.Shared(a.language(), "desktop.menu.open"), gfx.HitOptions{
			Role:       gfx.RoleButton,
			Cursor:     gfx.PointerCursorHand,
			Expandable: true,
			Expanded:   open,
		})
	if open {
		button = button.Background(a.colors.Active)
	} else {
		button = a.chromeHover(button)
	}
	button.Children(func() {
		ui.Icon(c, icons.Ellipsis).Size(chromeMarkSize, chromeMarkSize).Color(a.colors.Text)
	})
	if button.Clicked() {
		c.After(func() {
			a.closeRemoteHostMenu()
			a.title.menuOpen = !a.title.menuOpen
		})
	}
	state := ui.State[compactMenuState](k, "desktop-menus")
	if !open {
		*state = compactMenuState{}
		return
	}
	d := a.selectedEditorDocument()
	if state.menus == nil || state.project != a.project || state.document != d {
		*state = compactMenuState{project: a.project, document: d, menus: a.desktopMenus()}
	}
	a.compactMenu(c, button, state.menus)
}

func (a *App) compactMenu(c ui.C, anchor ui.Box, menus []desktopMenu) {
	open := true
	lang := a.language()
	help := i18n.Shared(lang, "desktop.menu.help")
	science := i18n.Shared(lang, "desktop.science.title")
	height := c.Bounds().Height
	const rowHeight = 24
	ui.Menu(c, anchor, &open, func(menu *ui.MenuItems) {
		// Leave room for both columns on narrow screens. Viva scrolls long
		// submenus and handles left/right navigation and keyboard dismissal.
		menu.WidthRange(148, 202)
		menu.RowHeight(26)
		for i, section := range menus {
			if i > 0 && (section.title == a.text.Commands.GroupRun || section.title == help) {
				menu.Separator()
			}
			item := menu.Sub(section.title, func(sub *ui.MenuItems) {
				sub.WidthRange(212, 360)
				sub.RowHeight(rowHeight)
				add := func(menu *ui.MenuItems, cmd command) {
					row := menu.Item(cmd.title).Disabled(!cmd.runnable())
					if cmd.id == "science.layoutR" || cmd.id == "science.layoutSAS" {
						row = row.Chosen(a.scienceProfileChecked(cmd.id))
					}
					if cmd.id == sciencework.CommandScript || cmd.id == sciencework.CommandNotebook {
						row = row.Chosen(a.scienceWorkChecked(cmd.id))
					}
					if mods, key := desktopEditorChord(cmd.id); key != "" {
						row = row.Keys(mods, key)
					} else if cmd.id == "science.run" || cmd.id == debugSelectionCommandID {
						if cmd.shortcut != "" {
							row = row.Keys(primaryModifier(), "enter")
						}
					} else if cmd.id == "science.runCellAndAdvance" {
						if cmd.shortcut != "" {
							row = row.Keys(gfx.ModifierShift, "enter")
						}
					} else if chord := a.scienceRScriptKey(cmd.id); cmd.shortcut != "" && chord.Valid() {
						row = row.Keys(chord.Modifiers, chord.Name())
					} else if digit, ok := sciencework.FocusCommandDigit(cmd.id); ok {
						row = row.Keys(gfx.ModifierControl, digit)
					} else {
						row = a.withCommandKeys(row, cmd.id)
					}
					if cmd.id == "settings.open" {
						row = row.Icon(icons.Settings)
					} else if cmd.id == debugSelectionCommandID {
						row = row.Icon(icons.SquareDashedMousePointer)
					} else if cmd.id == debugConsoleCommandID {
						row = row.Icon(icons.Bug)
					} else if cmd.id == toolCommandPrefix+itemScience {
						row = row.Icon(*a.chromeItemIcon(catalogIndex[itemScience]))
					}
					if row.Clicked() {
						// A nested menu normally restores focus to its title bar
						// anchor. Local script commands return to the source.
						switch cmd.id {
						case "science.previousCell", "science.nextCell", "science.insertCell", "science.insertSection":
							if d := a.selectedEditorDocument(); cmd.runnable() && scienceRScriptDocument(a.project, d) && !d.hit.IsZero() {
								c.Canvas().RequestFocusOnce(d.hit)
							}
						}
						c.After(func() {
							a.title.menuOpen = false
							a.runCommand(cmd, surfaceMenu)
						})
					}
				}
				// On short screens the list of analysis tools can push the
				// session settings below the window. Keep each row full size.
				panel := func(cmd command) bool {
					id, ok := strings.CutPrefix(cmd.id, toolCommandPrefix)
					return ok && isScienceItem(id)
				}
				// A marked R script adds a dozen commands. Use the actual
				// rows, separators and padding (menu and viewport) to keep
				// interpreter preferences visible even on a laptop display.
				short, groupScript := false, false
				if section.title == science {
					needed := 4 * components.DropdownMenuPadding
					for _, cmd := range section.items {
						if cmd.id == "" {
							needed += components.DropdownMenuSeparatorHeight
						} else {
							needed += rowHeight
						}
						groupScript = groupScript || cmd.id == "science.insertCell"
					}
					short = height < 620 || needed > height
					groupScript = groupScript && short
				}
				script := func(cmd command) bool {
					switch cmd.id {
					case "science.run", debugSelectionCommandID, "science.runFile", debugConsoleCommandID, "science.runCell", "science.runCellsAbove", "science.runCellAndAdvance", "science.insertCell", "science.insertSection",
						"science.previousCell", "science.nextCell", "science.runPreviousCell", "science.runFollowingCell", "science.runCellsBelow":
						return groupScript
					}
					return false
				}
				grouped, scriptAdded, separator := false, false, false
				for _, cmd := range section.items {
					if cmd.id == "" {
						separator = true
						continue
					}
					if scriptAdded && script(cmd) || grouped && panel(cmd) {
						continue
					}
					if separator {
						sub.Separator()
						separator = false
					}
					switch {
					case script(cmd):
						scriptAdded = true
						sub.Sub(i18n.Shared(lang, "desktop.science.rScript.actions"), func(entries *ui.MenuItems) {
							entries.RowHeight(rowHeight)
							for _, entry := range section.items {
								if script(entry) {
									add(entries, entry)
								}
							}
						}).Icon(icons.FileCode)
					case short && panel(cmd):
						grouped = true
						sub.Sub(i18n.Shared(lang, "desktop.science.profile.analysis"), func(tools *ui.MenuItems) {
							tools.RowHeight(rowHeight)
							for _, tool := range section.items {
								if panel(tool) {
									add(tools, tool)
								}
							}
						}).Icon(icons.PanelsTopLeft)
					default:
						add(sub, cmd)
					}
				}
			})
			switch section.title {
			case i18n.Shared(lang, "desktop.menu.file"):
				item.Icon(icons.Folder)
			case i18n.Shared(lang, "desktop.menu.edit"):
				item.Icon(icons.Pencil)
			case i18n.Shared(lang, "menu.find"):
				item.Icon(icons.Search)
			case a.text.Commands.GroupView:
				item.Icon(icons.Eye)
			case a.text.Commands.GroupRun:
				item.Icon(icons.Play)
			case science:
				item.Icon(icons.ChartNoAxesColumn)
			case a.text.Commands.GroupGit:
				item.Icon(icons.GitBranch)
			case a.text.Commands.GroupTerminal:
				item.Icon(icons.SquareTerminal)
			case a.text.Commands.GroupToolWindows:
				item.Icon(icons.PanelsTopLeft)
			case help:
				item.Icon(icons.BookOpen)
			}
		}
	})
	if !open {
		c.After(func() { a.title.menuOpen = false })
	}
}
