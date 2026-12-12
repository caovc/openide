package pluginprofile

import (
	"path"
	"slices"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
)

// RestrictContributions trims the validated projection of mixed plugins. Keep
// the per-plugin indexes intact for callers and leave signed manifests untouched.
func RestrictContributions(catalog *core.InstalledContributions) {
	for i := range catalog.Plugins {
		plugin := &catalog.Plugins[i]
		plugin.Languages = slices.DeleteFunc(plugin.Languages, func(lang core.ContributedLanguage) bool {
			return SyntaxOnly(lang.ID)
		})
		for j := range plugin.Languages {
			lang := &plugin.Languages[j]
			lang.FileExtensions = slices.DeleteFunc(lang.FileExtensions, javaExtension)
			lang.FileNames = slices.DeleteFunc(lang.FileNames, SyntaxOnlyFile)
		}
		plugin.SearchLanguages = slices.DeleteFunc(plugin.SearchLanguages, func(lang core.SearchLanguageSource) bool {
			return SyntaxOnly(lang.LanguageID)
		})
		for j := range plugin.SearchLanguages {
			lang := &plugin.SearchLanguages[j]
			lang.FileExtensions = slices.DeleteFunc(lang.FileExtensions, javaExtension)
			lang.FileNames = slices.DeleteFunc(lang.FileNames, SyntaxOnlyFile)
		}
		plugin.DebugAdapters = slices.DeleteFunc(plugin.DebugAdapters, func(adapter core.ContributedDebugAdapter) bool {
			return SyntaxOnly(adapter.ID) || SyntaxOnly(adapter.AdapterID) ||
				adapter.Endpoint != nil && SyntaxOnly(adapter.Endpoint.LanguageID)
		})
		for j := range plugin.DebugAdapters {
			adapter := &plugin.DebugAdapters[j]
			adapter.ConfigurationTypes = slices.DeleteFunc(adapter.ConfigurationTypes, SyntaxOnly)
		}
		plugin.BuildSystems = slices.DeleteFunc(plugin.BuildSystems, func(build core.ContributedBuildSystem) bool {
			return HiddenTool(build.ID)
		})
		for j := range plugin.BuildSystems {
			build := &plugin.BuildSystems[j]
			build.Runs = slices.DeleteFunc(build.Runs, javaRun)
			build.EntrypointRuns = slices.DeleteFunc(build.EntrypointRuns, javaRun)
		}
	}
	for i := range catalog.Summaries {
		summary := &catalog.Summaries[i]
		summary.Capabilities = slices.DeleteFunc(summary.Capabilities, func(capability core.PluginCapability) bool {
			return HiddenTool(capability.ID) || javaGenerator(capability.ID)
		})
	}
}

// SyntaxOnlyFile covers the file associations of the built-in Java grammar.
func SyntaxOnlyFile(name string) bool {
	return javaExtension(path.Ext(name))
}

func javaRun(run core.ContributedBuildRun) bool {
	return SyntaxOnly(run.DebugAdapter) || SyntaxOnly(run.DebugConfigurationType) ||
		len(run.Tags) > 0 && !slices.ContainsFunc(run.Tags, func(tag string) bool { return !SyntaxOnly(tag) })
}

// HiddenGenerator also handles generators contributed by shared build plugins.
func HiddenGenerator(entry core.ProjectGeneratorEntry) bool {
	if javaGenerator(entry.Generator.ID) {
		return true
	}
	for _, req := range entry.Requirements {
		if SyntaxOnly(req.LanguageID) || HiddenTool(req.BuildSystemID) {
			return true
		}
	}
	return false
}

// HiddenRun keeps stored runs intact on disk while omitting unsupported kinds.
func HiddenRun(system, kind string) bool {
	kind = strings.ToLower(kind)
	return HiddenTool(system) || javaGenerator(kind) || strings.HasPrefix(kind, "java.") || strings.HasPrefix(kind, "java-")
}

// SettingsPages leaves other contributions in their original display order.
func SettingsPages(pages []core.SettingsPage) []core.SettingsPage {
	return slices.DeleteFunc(pages, func(p core.SettingsPage) bool {
		return HiddenTool(p.ID)
	})
}

// SettingsForm filters references, preserving all row and editor indexes and
// the complete, unmodified values used when saving unrelated settings.
func SettingsForm(state *core.PluginSettingsState) {
	hidden := func(page *core.PluginSettingPage) bool {
		return page != nil && (SyntaxOnly(page.LanguageID) || HiddenTool(page.BuildSystemID) || HiddenTool(page.CompilerID))
	}
	sections := func(list []core.PluginSettingsSection) []core.PluginSettingsSection {
		for i := range list {
			s := &list[i]
			s.Rows = slices.DeleteFunc(s.Rows, func(index int) bool {
				return index >= 0 && index < len(state.Rows) && hidden(state.Rows[index].Declaration.Page)
			})
			s.Actions = slices.DeleteFunc(s.Actions, func(index int) bool {
				if index < 0 || index >= len(state.Actions) {
					return false
				}
				action := state.Actions[index]
				return hidden(action.Page) || action.SourceEditor != nil && (SyntaxOnly(action.SourceEditor.LanguageID) || HiddenTool(action.SourceEditor.BuildSystemID))
			})
		}
		return slices.DeleteFunc(list, func(s core.PluginSettingsSection) bool { return len(s.Rows)+len(s.Actions) == 0 })
	}
	state.Pages = SettingsPages(state.Pages)
	state.Sections = sections(state.Sections)
	for i := range state.Pages {
		state.Pages[i].Sections = sections(state.Pages[i].Sections)
	}
}
