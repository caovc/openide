module github.com/caovc/openide/integrations/agents

go 1.27.4

require (
	github.com/Lithe-IDEA/Lithe-core-rust/shared/plugins/sdk/go v0.0.0
	github.com/coder/acp-go-sdk v0.20.0
)

// Build against exactly the SDK that implements the desktop's agent protocol.
replace github.com/Lithe-IDEA/Lithe-core-rust/shared/plugins/sdk/go => ../../.artifacts/desktop/lithe-core-rust/source/shared/plugins/sdk/go
