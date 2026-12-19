package datasession

// PackageLoad identifies the package and interpreter that handled loadAll.
// Loaded is false when the request inspected the package or loading failed.
type PackageLoad struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Root    string `json:"root"`
	Loaded  bool   `json:"loaded"`
	Session bool   `json:"session"`
	PID     int    `json:"pid"`
}

// CommandSource contains resolved project files only. Path is empty for a
// load error or a scan of the Run console. Log contents stay out of replies.
type CommandSource struct {
	Path      string            `json:"path"`
	Package   string            `json:"package"`
	Locations []CommandLocation `json:"locations"`
	Truncated bool              `json:"truncated,omitempty"`
}

type CommandLocation struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`             // One-based.
	Column int    `json:"column,omitempty"` // One-based when present.
}
