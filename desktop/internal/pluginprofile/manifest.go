// Package pluginprofile describes the desktop product's plugin surface.
// Java source is handled by the built-in highlighter. Match declarations,
// never package IDs, paths or the runtime a plugin happens to use.
package pluginprofile

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// ErrUnavailable rejects a package before it can be installed or updated.
var ErrUnavailable = errors.New("plugin is unavailable in this edition")

// SyntaxOnly identifies a file language for which the product starts no servers.
func SyntaxOnly(language string) bool {
	return strings.EqualFold(strings.TrimSpace(language), "java")
}

func javaExtension(ext string) bool {
	ext = strings.TrimPrefix(strings.TrimSpace(ext), ".")
	return SyntaxOnly(ext) || strings.EqualFold(ext, "jav")
}

func javaLanguage(id string) bool {
	return SyntaxOnly(id) || strings.EqualFold(id, "jsp")
}

// HiddenTool affects user-facing SDK choices. Tools used internally to run
// another language's plugin still resolve through the shared runtime registry.
func HiddenTool(id string) bool {
	// A tool may be named by its unqualified ID or its owner-qualified alias.
	if _, short, qualified := strings.Cut(id, ":"); qualified {
		id = short
	}
	switch strings.ToLower(id) {
	case "java", "jdk", "javac", "jdtls", "jdtls-runtime", "tomcat":
		return true
	}
	return false
}

func javaGenerator(id string) bool {
	id = strings.ToLower(id)
	return javaLanguage(id) || id == "spring-boot" || strings.HasSuffix(id, "-java")
}

type named struct {
	ID string `json:"id"`
}

// Inspect reads just what admission and language-server displacement need,
// sharing the lifecycle's bounded manifest read. Core still validates the
// original bytes and owns the installation, approval and enablement rules.
func Inspect(reader io.Reader) (servers []string, allowed bool, err error) {
	var manifest struct {
		Languages       []named `json:"languages"`
		LanguageServers []struct {
			LanguageID string `json:"languageID"`
		} `json:"languageServers"`
		ActivationEvents []string `json:"activationEvents"`
		BuildSystems     []named  `json:"buildSystems"`
		DebugAdapters    []struct {
			ID        string `json:"id"`
			AdapterID string `json:"adapterID"`
		} `json:"debugAdapters"`
		ToolDefinitions []struct {
			ID       string `json:"id"`
			Audience string `json:"audience"`
		} `json:"toolDefinitions"`
		ProjectGenerators []named `json:"projectGenerators"`
	}
	if err := json.NewDecoder(reader).Decode(&manifest); err != nil {
		return nil, false, err
	}
	var excluded, other bool
	note := func(hidden bool) {
		if hidden {
			excluded = true
		} else {
			other = true
		}
	}
	for _, lang := range manifest.Languages {
		note(javaLanguage(lang.ID))
	}
	for _, server := range manifest.LanguageServers {
		note(javaLanguage(server.LanguageID))
		if !SyntaxOnly(server.LanguageID) {
			servers = append(servers, server.LanguageID)
		}
	}
	for _, event := range manifest.ActivationEvents {
		switch kind, id, _ := strings.Cut(event, ":"); kind {
		case "onLanguage", "onDebug":
			note(javaLanguage(id))
		case "onBuildSystem":
			note(HiddenTool(id))
		}
	}
	for _, build := range manifest.BuildSystems {
		note(HiddenTool(build.ID))
	}
	for _, debug := range manifest.DebugAdapters {
		note(javaLanguage(debug.ID) || javaLanguage(debug.AdapterID))
	}
	for _, generator := range manifest.ProjectGenerators {
		note(javaGenerator(generator.ID))
	}
	for _, tool := range manifest.ToolDefinitions {
		if tool.Audience != "plugin" {
			note(HiddenTool(tool.ID))
		}
	}
	return servers, !excluded || other, nil
}
