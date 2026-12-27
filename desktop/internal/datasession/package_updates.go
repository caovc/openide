package datasession

// PackageUpdate is a comparison against a particular repository index.
// Loaded means attached to the search path. The plan additionally checks
// namespaces, which R also requires users to unload before updating.
type PackageUpdate struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Available     string `json:"available"`
	Loaded        bool   `json:"loaded"`
	NamespaceOnly bool   `json:"namespaceOnly,omitempty"`
}

// PackageUpgrade describes the reviewed destination and the outcome for
// one package. A batch can succeed for some packages and fail for others.
type PackageUpgrade struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	Available  string `json:"available"`
	Repository string `json:"repository"`
	Library    string `json:"library"`
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
}
