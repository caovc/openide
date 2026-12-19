package datasession

// RChunk carries a one-based pair of fence lines from a saved .Rmd or
// .qmd. Only a closed, runnable R chunk can include source text.
type RChunk struct {
	Line    int    `json:"line"`
	EndLine int    `json:"endLine"`
	Label   string `json:"label,omitempty"`
	Code    string `json:"code,omitempty"`
}

type ChunkSource struct {
	RChunk
	Found     bool   `json:"found"`
	Path      string `json:"path"`
	Engine    string `json:"engine,omitempty"`
	Closed    bool   `json:"closed,omitempty"`
	Runnable  bool   `json:"runnable,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

type ChunksAbove struct {
	Path   string   `json:"path"`
	Line   int      `json:"line"`
	Chunks []RChunk `json:"chunks"`
}

// RenderEngine describes the tool and format available to this document.
// Looking up the tool neither loads rmarkdown nor launches Quarto.
type RenderEngine struct {
	Path      string `json:"path"`
	Engine    string `json:"engine"`
	Format    string `json:"format"`
	Quarto    bool   `json:"quarto"`
	RMarkdown bool   `json:"rmarkdown"`
	Missing   string `json:"missing,omitempty"`
}
