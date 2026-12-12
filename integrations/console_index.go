package integrations

// ConsoleIndex describes inert session metadata. Members replace the previous
// snapshot. An omitted package list means the search path did not change.
type ConsoleIndex struct {
	Packages []ConsolePackage `json:"packages"`
	Members  []ConsoleMember  `json:"members"`
}

type ConsolePackage struct {
	Name     string   `json:"name"`
	Attached bool     `json:"attached"`
	Exports  []string `json:"exports"`
}

type ConsoleMember struct {
	Name      string   `json:"name"`
	Fields    []string `json:"fields"`
	Arguments []string `json:"arguments"`
}

// Update takes ownership of a fresh, read-only session snapshot.
func (index *ConsoleIndex) Update(next *ConsoleIndex) {
	if next == nil {
		return
	}
	if next.Packages != nil {
		index.Packages = next.Packages
	}
	index.Members = next.Members
}
