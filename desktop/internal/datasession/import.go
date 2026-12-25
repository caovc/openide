package datasession

// ImportOptions is present on importPreview and importData only. An explicit
// false header or an empty list of NA markers differs from omitting the option.
type ImportOptions struct {
	Header     bool     `json:"header"`
	NAStrings  []string `json:"naStrings"`
	Delimiter  string   `json:"delimiter,omitempty"`
	Decimal    string   `json:"decimal,omitempty"`
	Encoding   string   `json:"encoding,omitempty"`
	ColClasses []string `json:"colClasses,omitempty"`
	Sheet      string   `json:"sheet,omitempty"`
	Range      string   `json:"range,omitempty"`
	Skip       int      `json:"skip,omitempty"`
	SampleRows int      `json:"sampleRows,omitempty"`

	CatalogFile     string `json:"catalogFile,omitempty"`
	CatalogEncoding string `json:"catalogEncoding,omitempty"`

	Fields []ImportField `json:"fields,omitempty"`
}

// ImportField describes one original file position, including unchecked
// positions. Blank and duplicate names remain distinct.
type ImportField struct {
	Name string `json:"name"`
	Keep bool   `json:"keep"`
}

// ImportPreview is a bounded sample and an unevaluated expression. Successful
// assignments report dimensions instead of sending the entire object back.
type ImportPreview struct {
	Code        string      `json:"code"`
	Delimiter   string      `json:"delimiter,omitempty"`
	SQL         string      `json:"sql,omitempty"`
	Columns     []Column    `json:"columns"`
	TextColumns []string    `json:"textColumns"`
	Rows        [][]*string `json:"rows"`
	Sampled     int         `json:"sampled"`
	Truncated   bool        `json:"truncated"`
	Sheets      []string    `json:"sheets"`
	Sheet       string      `json:"sheet"`
	Connection  int         `json:"connection"`
	Table       string      `json:"table"`
	RowCount    int         `json:"rowCount"`
	ColumnCount int         `json:"columnCount"`

	CatalogColumns int      `json:"catalogColumns,omitempty"`
	SourceColumns  []Column `json:"sourceColumns,omitempty"`
}

// Connection is local to one R process. Closing returns its ID and open=false.
type Connection struct {
	ID     int               `json:"id"`
	Path   string            `json:"path"`
	Tables []ConnectionTable `json:"tables"`
	Open   *bool             `json:"open,omitempty"`
}

type ConnectionTable struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
}
