package pluginprofile

import (
	"slices"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
)

func TestProfileManifest(t *testing.T) {
	for _, test := range []struct {
		name, manifest string
		allowed        bool
		servers        []string
	}{
		{"server", `{"languageServers":[{"languageID":"java"}]}`, false, nil},
		{"workspace", `{"activationEvents":["onLanguage:java","onWorkspaceOpen"]}`, false, nil},
		{"language", `{"languages":[{"id":"java"},{"id":"jsp"}],"debugAdapters":[{"id":"java"}],"toolDefinitions":[{"id":"java"}]}`, false, nil},
		{"build", `{"buildSystems":[{"id":"tomcat"}],"requiresTools":["java"]}`, false, nil},
		{"sdk", `{"toolDefinitions":[{"id":"jdk"}]}`, false, nil},
		{"other JVM runtime", `{"requiresTools":["java"],"languages":[{"id":"kotlin"}]}`, true, nil},
		{"runtime", `{"toolDefinitions":[{"id":"java","audience":"plugin"}]}`, true, nil},
		{"build shared", `{"requiresTools":["java"],"buildSystems":[{"id":"gradle"}],"projectGenerators":[{"id":"gradle-java"}]}`, true, nil},
		{"mixed", `{"activationEvents":["onLanguage:java","onLanguage:kotlin"],"languageServers":[{"languageID":"JAVA"},{"languageID":"kotlin"},{"languageID":"javascript"}]}`, true, []string{"kotlin", "javascript"}},
		{"unrelated", `{"displayName":"JavaScript","activationEvents":["onWorkspaceOpen"]}`, true, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			servers, allowed, err := Inspect(strings.NewReader(test.manifest))
			if err != nil || allowed != test.allowed || !slices.Equal(servers, test.servers) {
				t.Fatalf("servers %q, allowed %v, error %v", servers, allowed, err)
			}
		})
	}
}

func TestProfileListingsAndRecommendations(t *testing.T) {
	for _, tt := range []struct {
		tags, ext               string
		hideListing, hidePrompt bool
	}{
		{"language JAVA", "", true, true},
		{"language javascript", ".js", false, false},
		{"jdk toolchain", "", true, true},
		{"tomcat server", "", true, true},
		{"language kotlin", ".java", false, true},
		{"language java kotlin", ".kt", false, false},
		{"toolchain jdk node", ".js", false, false},
		{"language kotlin", ".jav", false, true},
		{"build java maven", "", false, true},
		{"build java gradle", "", false, true},
		{"toolchain java node", ".js", false, false},
		{"language scala", ".scala", false, false},
	} {
		listing := core.MarketplacePlugin{Tags: strings.Fields(tt.tags)}
		rec := core.MarketplaceRecommendation{Plugin: listing, MatchedExtensions: []string{tt.ext}}
		if HiddenListing(listing) != tt.hideListing || HiddenRecommendation(rec) != tt.hidePrompt {
			t.Errorf("tags %q, ext %q hide listing %v, hide recommendation %v", tt.tags, tt.ext, HiddenListing(listing), HiddenRecommendation(rec))
		}
	}
}

func TestProfileMixedContributions(t *testing.T) {
	catalog := core.InstalledContributions{
		Plugins: []core.PluginContributions{{}, {
			Languages:       []core.ContributedLanguage{{ID: "java"}, {ID: "javascript", FileExtensions: []string{"java", "js"}, FileNames: []string{"Main.java", "build.js"}}},
			SearchLanguages: []core.SearchLanguageSource{{LanguageID: "java"}, {LanguageID: "kotlin", FileExtensions: []string{".java", "kt"}}},
			DebugAdapters:   []core.ContributedDebugAdapter{{Endpoint: &core.ContributedDebugEndpoint{LanguageID: "java"}}, {ID: "kotlin", ConfigurationTypes: []string{"java", "kotlin"}}},
			BuildSystems:    []core.ContributedBuildSystem{{ID: "tomcat"}, {ID: "gradle", Runs: []core.ContributedBuildRun{{DebugAdapter: "java"}, {ID: "test"}}}},
		}},
		Summaries: []core.PluginSummary{{PluginIndex: 1, Capabilities: []core.PluginCapability{{ID: "jdk"}, {ID: "kotlin"}}}},
	}
	RestrictContributions(&catalog)
	if len(catalog.Plugins) != 2 || len(catalog.Summaries) != 1 || catalog.Summaries[0].PluginIndex != 1 || len(catalog.Summaries[0].Capabilities) != 1 {
		t.Fatalf("projection indexes or summary changed: %+v", catalog)
	}
	p := catalog.Plugins[1]
	if len(p.Languages) != 1 || p.Languages[0].ID != "javascript" || !slices.Equal(p.Languages[0].FileExtensions, []string{"js"}) || !slices.Equal(p.Languages[0].FileNames, []string{"build.js"}) ||
		len(p.SearchLanguages) != 1 || !slices.Equal(p.SearchLanguages[0].FileExtensions, []string{"kt"}) ||
		len(p.DebugAdapters) != 1 || !slices.Equal(p.DebugAdapters[0].ConfigurationTypes, []string{"kotlin"}) ||
		len(p.BuildSystems) != 1 || len(p.BuildSystems[0].Runs) != 1 || p.BuildSystems[0].Runs[0].ID != "test" {
		t.Fatalf("mixed projection: %+v", p)
	}
}

func TestProfileGenericGenerators(t *testing.T) {
	for _, tt := range []struct {
		id, language string
		hidden       bool
	}{
		{"gradle-java", "", true}, {"maven-java", "", true}, {"app", "java", true}, {"app", "javascript", false}, {"gradle-kotlin", "kotlin", false},
	} {
		entry := core.ProjectGeneratorEntry{Generator: core.ProjectGeneratorDeclaration{ID: tt.id}, Requirements: []core.ProjectGeneratorRequirement{{LanguageID: tt.language}}}
		if HiddenGenerator(entry) != tt.hidden {
			t.Errorf("%s/%s hidden %v", tt.id, tt.language, !tt.hidden)
		}
	}
}

func TestProfileSettingsRetainOtherIndexes(t *testing.T) {
	javaPage := &core.PluginSettingPage{LanguageID: "java"}
	state := core.PluginSettingsState{
		Rows: []core.PluginSettingRow{
			{Declaration: core.PluginSettingDeclaration{Page: javaPage}},
			{Declaration: core.PluginSettingDeclaration{ID: "other"}},
		},
		Actions: []core.PluginSettingAction{
			{SourceEditor: &core.PluginSourceEditorDeclaration{LanguageID: "java"}},
			{ID: "other"},
		},
		Pages:    []core.SettingsPage{{ID: "java"}, {ID: "kotlin", Sections: []core.PluginSettingsSection{{Rows: []int{1}}}}},
		Sections: []core.PluginSettingsSection{{Rows: []int{0}}, {Rows: []int{0, 1}, Actions: []int{0, 1}}},
	}
	SettingsForm(&state)
	if len(state.Pages) != 1 || state.Pages[0].ID != "kotlin" || len(state.Sections) != 1 || !slices.Equal(state.Sections[0].Rows, []int{1}) || !slices.Equal(state.Sections[0].Actions, []int{1}) || len(state.Rows) != 2 || len(state.Actions) != 2 {
		t.Fatalf("settings projection: %+v", state)
	}
}

func TestProfileRetainsUnrelatedRunTypes(t *testing.T) {
	if !SyntaxOnlyFile("src/App.JAV") || SyntaxOnly("jav") || !SyntaxOnlyFile("src/App.JAVA") || SyntaxOnlyFile("src/java.js") || SyntaxOnlyFile("src/java.kt") {
		t.Fatal("source extension must be exact")
	}
	if !HiddenTool("dev.lithe.test.shared:java") || HiddenTool("dev.lithe.test.shared:javascript") {
		t.Fatal("incorrect owner-qualified SDK visibility")
	}
	if !HiddenRun("gradle", "java-main") || !HiddenRun("tomcat", "start") || !HiddenRun("gradle", "java") || !HiddenRun("", "java.main") || HiddenRun("gradle", "kotlin") || HiddenRun("npm", "javascript") || HiddenRun("", "process.shell") {
		t.Fatal("incorrect run kind visibility")
	}
}
