package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Layout presets exist on every platform, independently of installed runtimes.
var scienceProfileChoices = [...]struct {
	provider *integrations.Provider
	id       string
}{
	{&integrations.R, "science.layoutR"},
	{&integrations.SAS, "science.layoutSAS"},
}

func scienceProfileChoiceText(lang i18n.Language, provider *integrations.Provider) (label, hint string) {
	if provider == &integrations.SAS {
		return i18n.Shared(lang, "desktop.science.profile.layoutSAS"), i18n.Shared(lang, "desktop.science.profile.layoutSASHint")
	}
	return i18n.Shared(lang, "desktop.science.profile.layoutR"), i18n.Shared(lang, "desktop.science.profile.layoutRHint")
}

func scienceProfileVisible(p *project) bool {
	return p != nil && !p.standalone && p.remote == nil
}

func (a *App) scienceProfileChecked(id string) bool {
	if !scienceProfileVisible(a.project) {
		return false
	}
	for _, choice := range scienceProfileChoices {
		if choice.id == id {
			return a.project.scienceProfile() == choice.provider
		}
	}
	return false
}

func scienceProfileSegmentWidth(available float32) float32 {
	if available < minWindowWidth {
		return 36
	}
	return 44
}

// Reserve the native controls, each title action, and space for the branch
// chevrons and window drag area. Share what remains between the two long
// labels. Measurements are logical points, including at 2x backing scale.
func scienceProfileLabelWidth(available float32, actions int) float32 {
	const project = chromeAvatarTitle + chromeMarkSize + 2*(chromeTitleGap+chromeEdge)
	const selector = chromeIconSize + chromeMarkSize + 2*(chromeGap+chromeEdge)
	const button = chromeIconButton + chromeGap
	const options = 24
	profile := 2*scienceProfileSegmentWidth(available) + 4 + chromeGap + options
	fixed := float32(project + 2*selector + 2*chromeEdge + 6*chromeGap + (actions+1)*button)
	return min(chromeProjectMax, max(24, (available-fixed-profile)/2))
}

func (a *App) scienceProfileSwitch(c ui.C, p *project, available float32) {
	lang, current := a.language(), p.scienceProfile()
	enabled := a.canSwitchScienceProfile(p)
	width := scienceProfileSegmentWidth(available)
	ui.Row(c).Shrink(0).Items(ui.Center).Gap(chromeGap).Children(func() {
		ui.Row(c.Part("layouts")).Height(26).Pad(2).Shrink(0).Items(ui.Center).
			Radius(7).Background(a.colors.Ground).Stroke(1, a.colors.Line).Children(func() {
			for i, option := range scienceProfileChoices {
				k := c.Part(option.id)
				on := option.provider == current
				label, hint := scienceProfileChoiceText(lang, option.provider)
				segment := ui.Row(k).Size(width, 22).Shrink(0).Radius(5).Center().
					HitWith(ui.ID(k), label, gfx.HitOptions{
						Role: gfx.RoleRadio, Checked: on, PosInSet: int32(i + 1), SetSize: int32(len(scienceProfileChoices)),
						Cursor: gfx.PointerCursorHand,
					}).Tooltip(hint).TooltipOn(ui.TooltipBottom).Disabled(!enabled)
				ink := a.colors.Subtle
				if on {
					segment = segment.Background(a.theme.Primary)
					ink = a.theme.PrimaryForeground
				} else {
					segment = a.chromeHover(segment)
				}
				segment.Children(func() {
					ui.Text(k, option.provider.Name).Bold().FontSize(a.theme.Metrics.FontSizeS).LineHeight(chromeLineHeight).Color(ink)
				})
				if enabled && segment.Clicked() {
					c.After(func() { a.applyScienceProfileChoice(p, option.provider) })
				}
			}
		})
		a.scienceProfileOptions(c.Part("options"), p)
	})
}

func (a *App) applyScienceProfileChoice(p *project, provider *integrations.Provider) {
	if a.project == p && scienceProfileVisible(p) && a.canSwitchScienceProfile(p) {
		a.switchScienceProfile(p, provider)
	}
}
