package workbench

import (
	"github.com/caovc/openide/desktop/internal/agents"
	"github.com/caovc/openide/desktop/internal/ai"
	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/store"
)

// DesktopOptions assembles the production Core consumers. Tests may still use
// explicit Options to isolate a surface, but the executable shares one Core
// client between application, logging, plugin and AI adapters.
func DesktopOptions(client *core.Client, preferences *store.Store, version string) Options {
	return Options{Kernel: client, PluginKernel: client, Store: preferences, LogKernel: client, Version: version, AIKernel: ai.NewClient(client), AgentKernel: agents.NewClient(client)}
}
