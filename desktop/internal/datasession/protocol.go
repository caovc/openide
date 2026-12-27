// Package datasession owns a workspace's private, long-running analysis process.
// Its interface contains only data and paths, never UI callbacks or shell commands.
package datasession

import (
	"encoding/json"

	"github.com/caovc/openide/integrations"
)

// Column numbers on the wire are one-based across the full table.
type SortKey struct {
	Column     int  `json:"column"`
	Descending bool `json:"descending,omitempty"`
}

type Filter struct {
	Paused bool     `json:"-"` // Only in the editor's draft. Never an executed filter.
	Column int      `json:"column"`
	Op     string   `json:"op"`
	Value  string   `json:"value,omitempty"`
	Upper  string   `json:"upper,omitempty"`
	Values []string `json:"values,omitempty"`
	// Group, Or and GroupOr are optional. Zero keeps the historical flat
	// intersection. A positive Group is one pair of parentheses around
	// consecutive filters: Or on every member after the first is the single
	// interior connector, and GroupOr joins that whole term to the previous
	// one. A filter with no group uses Or as its own connector. AND binds
	// more tightly than OR only when there are no parentheses, so removing
	// a group changes which rows match. The R session evaluates these
	// fields. A reader that ignores unknown JSON properties still intersects
	// every leaf.
	Group   int  `json:"group,omitempty"`
	Or      bool `json:"or,omitempty"`
	GroupOr bool `json:"groupOr,omitempty"`
}

// ColumnGuard identifies a field used by a saved sort or filter. On refresh
// both interpreters check it against the full source, before applying rules.
type ColumnGuard struct {
	// Check identity without evaluating the paused condition or exposing its values.
	Paused   bool   `json:"paused,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
	Storage  string `json:"storage,omitempty"`
	Column   int    `json:"column"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Format   string `json:"format,omitempty"`
	Nested   bool   `json:"nested,omitempty"`
}

type Request struct {
	// One manual row page requested from Find. Never replayed or sent to the provider.
	GridFindToken uint64 `json:"-"`
	RefreshKey    uint64 `json:"-"` // One pending automatic refresh of a named table.
	// Automatic reads and ACP must never run an active or lazy binding.
	StableOnly   bool     `json:"stableOnly,omitempty"`
	ExportWindow bool     `json:"exportWindow,omitempty"`
	ExportStart  bool     `json:"exportStart,omitempty"`
	MergeConsole bool     `json:"mergeConsole,omitempty"`
	AfterDebug   bool     `json:"afterDebug,omitempty"` // Collect pending plot pages on the first Ark catalog refresh after detach.
	ColumnPage   bool     `json:"-"`                    // Set by the manual column pager and consumed on arrival, never retained for the next read.
	ScrollRows   bool     `json:"-"`
	ScrollKey    uint64   `json:"-"`
	Names        []string `json:"names,omitempty"`
	Repositories []string `json:"repositories,omitempty"`
	// Only an explicit check reads repository indexes. An upgrade carries
	// the one-use plan reviewed in this session. RetryFailed omits Names.
	CheckUpdates bool   `json:"checkUpdates,omitempty"`
	RetryFailed  bool   `json:"retryFailed,omitempty"`
	UpgradePlan  int    `json:"upgradePlan,omitempty"`
	PackageToken uint64 `json:"-"`
	interrupt    *Interrupt
	Complete     bool `json:"-"`
	// Desktop routing state must never be serialized to the interpreter.
	FlowStep       string `json:"-"`
	AgentCall      string `json:"-"`
	Silent         bool   `json:"-"`
	ObjectKey      int    `json:"-"`
	ValueToken     uint64 `json:"-"`
	CatalogToken   uint64 `json:"-"` // Only the requesting grid can accept a schema or column jump.
	ProfileToken   uint64 `json:"-"` // Only the requesting grid can accept a column summary.
	ColumnToken    uint64 `json:"-"` // Only the requesting column summary can accept a columnProfile reply.
	RangeToken     uint64 `json:"-"` // Only the requesting column summary can accept a columnRange reply.
	SourceColumn   int    `json:"-"` // One-based source column for focusing a value reached via a row jump.
	SourceRow      int    `json:"-"` // One-based source row for an explicit jump after a table reply.
	DuplicateToken uint64 `json:"-"` // Only the requesting grid can accept a duplicateGroups reply.
	DrillSerial    uint64 `json:"-"` // UI generation of a read-only nested cell request.
	QueryToken     uint64 `json:"-"` // Only the requesting grid can accept a queryCode reply.
	JobToken       uint64 `json:"-"` // A background job reply belongs to one request in one console.
	FindToken      uint64 `json:"-"` // Only the requesting variables tree can accept an objectFind reply.
	ImportToken    uint64 `json:"-"` // Scoped to a single request from the open import dialog.
	BuildToken     uint64 `json:"-"` // Only the package panel that sent the request can show its source links.
	// The ordered draft is needed only while some rules are paused. Filters
	// always contains only the active subset consumed by the interpreter.
	FilterDraft []Filter `json:"-"`
	// One-based positions below Name. Never a user expression or a display label.
	// Only the variables panel supplies an attached package environment.
	// An empty name always means the global workspace.
	Environment      string        `json:"environment,omitempty"`
	ExpectedObjects  []string      `json:"expectedObjects,omitempty"`
	WorkspaceNewFile bool          `json:"-"` // An implicit extension must never replace an existing file.
	WorkspacePath    string        `json:"-"` // Local file picker only, never an RPC path.
	WorkspaceID      string        `json:"workspaceId,omitempty"`
	WorkspacePeer    string        `json:"workspacePeer,omitempty"`
	WorkspacePort    int           `json:"workspacePort,omitempty"`
	WorkspaceReplace bool          `json:"workspaceReplace,omitempty"`
	ObjectPath       []int         `json:"objectPath,omitempty"`
	ObjectMembers    []string      `json:"objectMembers,omitempty"` // Exact keys parallel ObjectPath. Empty strings denote positions.
	Recursive        bool          `json:"recursive,omitempty"`
	DrillToken       string        `json:"drillToken,omitempty"`
	DrillPath        []DrillStep   `json:"drillPath,omitempty"`
	HTML             bool          `json:"html,omitempty"`
	SortKeys         []SortKey     `json:"sortKeys,omitempty"`
	Filters          []Filter      `json:"filters,omitempty"`
	ColumnGuards     []ColumnGuard `json:"columnGuards,omitempty"`
	// Optional reference fields outside the continuous column window.
	// Request them only from providers advertising PinVersion 1.
	PinColumns []PinRequest `json:"pinColumns,omitempty"`

	// A distinct-value lookup is independent of the row and column page.
	ValueColumn int `json:"valueColumn,omitempty"`
	// ProfileColumn is the one-based column for columnProfile. The page
	// window is not part of that request: limit and offset must not shrink it.
	ProfileColumn int `json:"profileColumn,omitempty"`
	// RangeColumn is the one-based column for columnRange. The page window,
	// sort, query and filters are not part of that request: any of them would
	// shrink the endpoints to the current grid.
	RangeColumn int `json:"rangeColumn,omitempty"`
	// KeyColumns are the one-based columns for duplicateGroups. The page
	// window, limit, offset, and sort are not part of that request.
	KeyColumns  []int  `json:"keyColumns,omitempty"`
	ValueSearch string `json:"valueSearch,omitempty"`
	Refresh     bool   `json:"refresh,omitempty"`
	PreviewID   string `json:"previewID,omitempty"`
	// LivePreviewIDs acknowledges retained R pages. An empty list releases
	// all pins. Omitted for SAS and clients without multiple preview tabs.
	LivePreviewIDs *[]string `json:"livePreviewIDs,omitempty"`
	ID             int       `json:"id"`
	Op             string    `json:"op"`
	Format         string    `json:"format,omitempty"`
	// Only execute carries a source. A lookup carries a PNG name and its version.
	PlotSource  *PlotSource `json:"plotSource,omitempty"`
	PlotVersion string      `json:"version,omitempty"`
	// Width and Height are the exportPlot page size in inches.
	// Zero omits them so the R session keeps its recorded 9 by 6 inch page.
	Width        float64 `json:"width,omitempty"`
	Height       float64 `json:"height,omitempty"`
	Code         string  `json:"code,omitempty"`
	Load         bool    `json:"load,omitempty"`    // Explicit loadAll only.
	LogText      string  `json:"logText,omitempty"` // Bounded Run output for cmdSource.
	Name         string  `json:"name,omitempty"`
	Query        string  `json:"query,omitempty"`
	Offset       int     `json:"offset,omitempty"`
	Limit        int     `json:"limit,omitempty"`
	ColumnOffset int     `json:"columnOffset,omitempty"`
	ColumnLimit  int     `json:"columnLimit,omitempty"`
	SortColumn   int     `json:"sortColumn,omitempty"`
	Descending   bool    `json:"descending,omitempty"`
	// File readers and the read-only database use different selectors.
	// Neither receives a submitted expression or user-provided SQL.
	*ImportOptions
	Connection int    `json:"connection,omitempty"`
	Table      string `json:"table,omitempty"`
	Replace    bool   `json:"replace,omitempty"`
	// SQLite uses only exact catalog names. Missing selects all for older
	// callers. An explicit empty array cannot turn into a full-table read.
	SelectedColumns *[]string `json:"selectedColumns,omitempty"`
	// Job is the session's recorded background-job id. Status and rerun name
	// that id only. They do not submit code or copy the job's objects.
	// jobStart does not set Job. It names a project script in Path and, when
	// Names is set, copies only those foreground names into the new process.
	// jobImport with Plan lists names and does not copy. jobImport without
	// Plan copies only Names.
	Job int `json:"job,omitempty"`
	// Plan previews package upgrades without writing or lists a job's
	// names without copying. jobImport requires false to be omitted.
	Plan bool `json:"plan,omitempty"`
	// Only the requesting editor can advance an R chunk execution.
	ChunkDocument int    `json:"-"`
	ChunkToken    uint64 `json:"-"`
	NotebookToken uint64 `json:"-"`
	// Only dedicated document executions set their working directory.
	ChunkPath string `json:"chunkPath,omitempty"`
	Line      int    `json:"line,omitempty"` // One-based cursor line for chunkSource or chunksAbove.
	// Path is a project-relative file for jobStart, importPreview,
	// importData, connectionOpen, chunkSource, chunksAbove or renderEngine.
	Path string `json:"path,omitempty"`
	// Directory is the job's project-relative working directory. Omit for
	// the project root. Reruns use the directory the session recorded.
	Directory string `json:"directory,omitempty"`
	// Only a jobImport copy supplies ExpectedConflicts. An explicit [] means
	// no replacements were approved. A missing field has legacy semantics.
	ExpectedConflicts *[]string `json:"expectedConflicts,omitempty"`
}

type Library struct {
	Name   string `json:"name"`
	Engine string `json:"engine"`
	Path   string `json:"path"`
}

// WidgetHistoryLimit bounds one reply and the live R Viewer history.
const WidgetHistoryLimit = 25

type Response struct {
	// Read only from the failed local Ark handshake, never from an RPC frame.
	JSONLiteTarget   *JSONLiteTarget `json:"-"`
	AllowAutoRefresh bool            `json:"allowAutoRefresh,omitempty"` // No pending R task callbacks at the end of this request.
	// The local R runtime reports its installation on startup for display only.
	RScriptPath  string                     `json:"rscriptPath,omitempty"`
	RVersion     string                     `json:"rVersion,omitempty"`
	Interrupted  bool                       `json:"interrupted,omitempty"`
	ConsoleIndex *integrations.ConsoleIndex `json:"consoleIndex,omitempty"`
	// Unframed process output cannot be attributed to an approved tool call.
	Diagnostics        string            `json:"-"`
	Libraries          []Library         `json:"libraries"`
	Schema             []Column          `json:"schema"`
	ID                 int               `json:"id"`
	OK                 bool              `json:"ok"`
	Error              string            `json:"error"`
	ErrorCode          string            `json:"errorCode,omitempty"`
	Workspace          *WorkspaceSummary `json:"workspace,omitempty"`
	WorkspaceBlocked   bool              `json:"workspaceBlocked,omitempty"`
	Output             string            `json:"output"`
	Log                string            `json:"log"`
	CatalogStatus      string            `json:"catalogStatus,omitempty"`
	Objects            []Object          `json:"objects"`
	BuiltinObjects     []Object          `json:"builtinObjects,omitempty"`
	Environments       []string          `json:"environments,omitempty"`
	Namespaces         []string          `json:"namespaces,omitempty"`
	Environment        string            `json:"environment,omitempty"`
	EnvironmentObjects []Object          `json:"environmentObjects,omitempty"`
	ResolvedObject     *Object           `json:"resolvedObject,omitempty"`
	Children           []Object          `json:"children"`
	// ObjectFind is the session's name search. The workbench does not scan
	// names itself. Truncated on that result means the session stopped at its
	// name cap and did not read later names.
	ObjectFind *ObjectFind `json:"objectFind,omitempty"`
	Packages   []Package   `json:"packages"`
	// A missing Updates list means no index. An empty list means checked.
	Updates           []PackageUpdate  `json:"updates,omitempty"`
	PackageIndexTime  string           `json:"packageIndexTime,omitempty"`
	PackageIndexStale bool             `json:"packageIndexStale,omitempty"`
	PackageIndexError string           `json:"packageIndexError,omitempty"`
	Upgrades          []PackageUpgrade `json:"upgrades,omitempty"`
	UpgradePlan       int              `json:"upgradePlan,omitempty"`

	PackageLoad       *PackageLoad   `json:"packageLoad,omitempty"`
	CmdSource         *CommandSource `json:"cmdSource,omitempty"`
	Document          *HelpDocument  `json:"document,omitempty"`
	Help              string         `json:"help"`
	Table             *Table         `json:"table"`
	Drill             *TableDrill    `json:"drill,omitempty"`
	ImportPreview     *ImportPreview `json:"importPreview,omitempty"`
	ExcelSheets       []string       `json:"excelSheets,omitempty"`
	Imported          string         `json:"imported,omitempty"`
	Connection        *Connection    `json:"connection,omitempty"`
	ConnectionPreview *ImportPreview `json:"connectionPreview,omitempty"`
	// ColumnProfile counts every matching row in one column. Truncated means
	// the session stopped without a mean. That mean is not taken from the page.
	ColumnProfile *ColumnProfile `json:"columnProfile,omitempty"`
	// ColumnRange is the whole column's finite endpoints. Filters on the open
	// grid are not applied. Truncated means the session stopped without
	// endpoints. Those endpoints are not taken from the page.
	ColumnRange *ColumnRange `json:"columnRange,omitempty"`
	// DuplicateGroups is the session's scan of the key columns. Rows is the
	// whole comparison, not the loaded page. Truncated means the session
	// stopped without a group list. A list in that same payload is not shown.
	DuplicateGroups *DuplicateGroups `json:"duplicateGroups,omitempty"`
	// QueryCode is the R expression for the accepted filters, sort and search.
	// The session does not execute it. QueryUnnamed means the preview has no
	// binding, so the display title must not be copied as that expression.
	QueryCode    string `json:"queryCode,omitempty"`
	QueryUnnamed bool   `json:"queryUnnamed,omitempty"`
	// QueryColumn is the one-based source column for a queryCode error.
	QueryColumn int `json:"queryColumn,omitempty"`
	// Document lookups do not execute or render the source.
	ChunkSource  *ChunkSource  `json:"chunkSource,omitempty"`
	ChunksAbove  *ChunksAbove  `json:"chunksAbove,omitempty"`
	RenderEngine *RenderEngine `json:"renderEngine,omitempty"`
	// Job is the public record of one background job. Progress is nil when
	// the script has not written a percent. Zero is a real percent.
	Job *ScienceJob `json:"job,omitempty"`
	// JobRerun identifies the new job. Imported is false when no object was
	// copied into the foreground session.
	JobRerun *ScienceJobRerun `json:"jobRerun,omitempty"`
	// JobImport is a name preview or a copy of the requested names.
	// Imported is false for a preview. A copy reports only the names that
	// were requested. This is not a replacement for Objects.
	JobImport        *ScienceJobImport `json:"jobImport,omitempty"`
	JobSupply        *ScienceJobSupply `json:"jobSupply,omitempty"`
	Values           []string          `json:"values,omitempty"`
	MoreValues       bool              `json:"moreValues,omitempty"`
	Plots            []string          `json:"plots"`
	DebugPlotSkipped bool              `json:"debugPlotSkipped,omitempty"`
	// The keys are session-local PNG basenames, not user-selected paths.
	VectorPlots       map[string][]string `json:"vectorPlots"`
	VectorPlotReasons map[string]string   `json:"vectorPlotReasons"`
	WholePointPDFs    []string            `json:"wholePointPDFs"`
	PlotExport        string              `json:"plotExport"`
	PlotSource        *PlotSourceReply    `json:"plotSource"`
	Widget            string              `json:"widget"`
	PreviousWidgets   []string            `json:"previousWidgets,omitempty"` // Earlier items in this request only, oldest first.
}

// ScienceJob is the session's public background-job record.
type ScienceJob struct {
	ID    int    `json:"id"`
	Name  string `json:"name,omitempty"`
	State string `json:"state,omitempty"`
	Alive bool   `json:"alive,omitempty"`
	// Elapsed is the session's millisecond count. Nil means that reply
	// omitted the field. Zero is a real duration. It is never read from Log.
	Elapsed   *int   `json:"elapsed,omitempty"`
	Path      string `json:"path,omitempty"`
	Directory string `json:"directory,omitempty"`
	// Log is the session's job output. LogReported is false when the reply
	// omitted the field. An empty string is present and stays blank. A missing
	// field is not stored as that empty string.
	Log         string `json:"log,omitempty"`
	LogReported bool   `json:"-"`
	Progress    *int   `json:"progress,omitempty"`
}

// UnmarshalJSON records whether log was present. An empty string is present.
// Null and an omitted field are not.
func (j *ScienceJob) UnmarshalJSON(data []byte) error {
	type wire ScienceJob
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*j = ScienceJob(decoded)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	logRaw, ok := raw["log"]
	if !ok || string(logRaw) == "null" {
		j.Log = ""
		j.LogReported = false
		return nil
	}
	j.LogReported = true
	return nil
}

// ScienceJobRerun is the session's record that a rerun started a new job
// without copying objects into the foreground.
type ScienceJobRerun struct {
	Source   int  `json:"source"`
	Job      int  `json:"job"`
	Imported bool `json:"imported"`
}

// ScienceJobImport is one job's name preview or a copy of requested names.
// Objects are those names. They are not the foreground catalog.
type ScienceJobImport struct {
	Job       int                      `json:"job"`
	State     string                   `json:"state,omitempty"`
	Imported  bool                     `json:"imported"`
	Truncated bool                     `json:"truncated,omitempty"`
	Conflicts int                      `json:"conflicts,omitempty"`
	Objects   []ScienceJobImportObject `json:"objects,omitempty"`
	// CopiedObjects describes only the bindings assigned by a guarded copy.
	CopiedObjects []Object `json:"copiedObjects,omitempty"`
}

// ScienceJobSupply reports which explicitly selected inputs reached this job.
type ScienceJobSupply struct {
	Job      int                      `json:"job"`
	Supplied bool                     `json:"supplied"`
	Objects  []ScienceJobImportObject `json:"objects"`
}

// ScienceJobImportObject is one name in a job import reply.
// Copied is true only when the name was assigned into the destination.
type ScienceJobImportObject struct {
	Name      string `json:"name"`
	Kind      string `json:"kind,omitempty"`
	Conflict  bool   `json:"conflict,omitempty"`
	Protected bool   `json:"protected,omitempty"`
	Copied    bool   `json:"copied,omitempty"`
}

// Help is retained as plain text for non-graphical clients. Index entries
// live there once, while topic links are resolved by the R session.
type HelpDocument struct {
	Kind        string        `json:"kind"`
	Package     string        `json:"package"`
	Topic       string        `json:"topic"`
	Title       string        `json:"title"`
	Version     string        `json:"version"`
	Description string        `json:"description"`
	Sections    []HelpSection `json:"sections"`
	Links       []HelpLink    `json:"links"`
}

type HelpSection struct {
	Kind  string     `json:"kind"`
	Title string     `json:"title"`
	Text  string     `json:"text"`
	Items []HelpItem `json:"items"`
}

type HelpItem struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

type HelpLink struct {
	Package string `json:"package"`
	Topic   string `json:"topic"`
	Title   string `json:"title"`
}

// DuplicateGroups is one duplicateGroups answer. Groups, Extra, Involved,
// and Duplicates arrive together when the scan finishes. A missing field is
// absent, not zero. Truncated answers have no group list.
type DuplicateGroups struct {
	Rows       int              `json:"rows"`
	Columns    int              `json:"columns,omitempty"`
	Truncated  bool             `json:"truncated,omitempty"`
	Nested     bool             `json:"nested,omitempty"`
	Groups     *int             `json:"groups,omitempty"`
	Extra      *int             `json:"extra,omitempty"`
	Involved   *int             `json:"involved,omitempty"`
	Duplicates []DuplicateGroup `json:"duplicates,omitempty"`
}

// DuplicateGroup is one set of one-based source rows that share stored values.
type DuplicateGroup struct {
	Rows []int `json:"rows"`
}

// ColumnRange is the session's range for one column. Rows is the whole
// column, not the loaded page and not the filtered matches. When Truncated
// is set, or Minimum and Maximum are absent, the column has no endpoints.
type ColumnRange struct {
	Column    int      `json:"column"`
	Rows      int      `json:"rows"`
	Truncated bool     `json:"truncated,omitempty"`
	Nested    bool     `json:"nested,omitempty"`
	Numeric   bool     `json:"numeric,omitempty"`
	Valid     *int     `json:"valid,omitempty"`
	Missing   *int     `json:"missing,omitempty"`
	Excluded  *int     `json:"excluded,omitempty"`
	Minimum   *float64 `json:"minimum,omitempty"`
	Maximum   *float64 `json:"maximum,omitempty"`
}

// ProfileBin counts finite values in [Lower, Upper). The final bin
// includes Upper, including a single bin for a constant column.
type ProfileBin struct {
	Lower float64 `json:"lower"`
	Upper float64 `json:"upper"`
	Count int     `json:"count"`
}

// ProfileCount holds a display value. A truncated label cannot be used
// as an equality filter because different values may share the prefix.
type ProfileCount struct {
	Value     string `json:"value"`
	Count     int    `json:"count"`
	Truncated bool   `json:"truncated,omitempty"`
}

// ColumnProfile is the session's summary of one column. Rows is every
// matching row, not the loaded page. When Truncated is set, the session
// did not return a mean or quartile fences. Q1, Q3, LowerFence, UpperFence,
// and Outside arrive together for a finished numeric column. A missing
// field is absent, not zero, and the workbench does not fill it in.
type ColumnProfile struct {
	Column      int            `json:"column"`
	Rows        int            `json:"rows"`
	Truncated   bool           `json:"truncated,omitempty"`
	Nested      bool           `json:"nested,omitempty"`
	Mode        string         `json:"mode,omitempty"`
	Valid       *int           `json:"valid,omitempty"`
	Missing     *int           `json:"missing,omitempty"`
	Excluded    *int           `json:"excluded,omitempty"`
	MissingRate *float64       `json:"missingRate,omitempty"`
	Minimum     *float64       `json:"minimum,omitempty"`
	Maximum     *float64       `json:"maximum,omitempty"`
	Mean        *float64       `json:"mean,omitempty"`
	Q1          *float64       `json:"q1,omitempty"`
	Q3          *float64       `json:"q3,omitempty"`
	LowerFence  *float64       `json:"lowerFence,omitempty"`
	UpperFence  *float64       `json:"upperFence,omitempty"`
	Outside     *int           `json:"outside,omitempty"`
	OutsideRows []int          `json:"outsideRows,omitempty"` // Sorted one-based source rows strictly outside the fences.
	Histogram   []ProfileBin   `json:"histogram,omitempty"`
	Counts      []ProfileCount `json:"counts,omitempty"`
	Distinct    *int           `json:"distinct,omitempty"`
	MoreValues  bool           `json:"moreValues,omitempty"`
}

// ObjectFind is one page from the session's objectFind operation. The query
// matches a child's name, display type, or summary. ChildCount is the full
// list. Matched counts hits inside the session's scan. Truncated means names
// past that scan were not read. More means further hits exist inside the
// scan; the next page repeats the query at offset plus the number of matches
// returned. More is not a license to read past the cap, and a truncated
// reply is not a license to ask for another page.
type ObjectFind struct {
	ChildCount int      `json:"childCount"`
	Matched    int      `json:"matched"`
	Truncated  bool     `json:"truncated,omitempty"`
	More       bool     `json:"more,omitempty"`
	Matches    []Object `json:"matches"`
	// Recursive scans count all visited descendants. ChildCount remains
	// the size of the direct list. Each result has one positional path.
	Recursive    bool             `json:"recursive,omitempty"`
	Scanned      int              `json:"scanned,omitempty"`
	DepthLimited bool             `json:"depthLimited,omitempty"`
	Paths        []ObjectFindPath `json:"paths,omitempty"`
}

// Path includes the requested branch prefix. Ancestors are display-only
// labels below that branch and above the match, never executable names.
type ObjectFindPath struct {
	Path      []int    `json:"path"`
	Ancestors []string `json:"ancestors"`
	Members   []string `json:"members,omitempty"`
}

type Object struct {
	Builtin bool `json:"builtin,omitempty"`
	// Kind is an optional base class hint for presentation. Type is the
	// original class name. Actions are gated by Table, Widget and Binding.
	Kind       string `json:"kind,omitempty"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Summary    string `json:"summary"`
	Rows       int    `json:"rows"`
	Columns    int    `json:"columns"`
	Table      bool   `json:"table"`
	Widget     bool   `json:"widget"`
	ChildCount int    `json:"childCount,omitempty"`
	Binding    string `json:"binding,omitempty"`
	// Position is the 1-based child index from objectFind. Other replies leave it at zero.
	Position int `json:"position,omitempty"`
	// Member is an exact named step, independent of the shortened display name.
	Member string `json:"member,omitempty"`
	// SearchDescendants identifies traversable storage regardless of class.
	SearchDescendants bool `json:"searchDescendants,omitempty"`
}

type Package struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Loaded        bool   `json:"loaded"` // Attached to the R search path.
	NamespaceOnly bool   `json:"namespaceOnly,omitempty"`
	Description   string `json:"description"`
}

type Column struct {
	// R formats POSIX timestamps as wall times in this zone. SAS datetimes have no zone.
	TimeZone  string `json:"timeZone,omitempty"`
	Storage   string `json:"storage,omitempty"`
	Ambiguous bool   `json:"ambiguous,omitempty"`
	Nested    bool   `json:"nested,omitempty"`
	Label     string `json:"label"`
	Format    string `json:"format"`
	Length    int    `json:"length"`
	Name      string `json:"name"`
	Type      string `json:"type"`
}

// RemappedColumn is one guarded field that a refresh found at a new
// absolute ordinal. The workbench retargets saved rules; it does not
// decide that the field moved.
type RemappedColumn struct {
	Column int    `json:"column"`
	To     int    `json:"to"`
	Name   string `json:"name"`
}

// DrillStep uses exact one-based ordinals only. A data frame step names
// both a source row and an absolute list column. A list step names one
// item, including when two entries have the same or no name.
type DrillStep struct {
	Row    int `json:"row,omitempty"`
	Column int `json:"column,omitempty"`
	Index  int `json:"index,omitempty"`
}

type DrillItem struct {
	Index   int    `json:"index"`
	Name    string `json:"name,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Preview string `json:"preview"`
}

// The nested page never replaces the source tab or the session's View()
// preview. A directory carries Items, a data frame or matrix carries Table.
type TableDrill struct {
	Token  string      `json:"token"`
	Path   []DrillStep `json:"path"`
	Kind   string      `json:"kind"`
	Offset int         `json:"offset,omitempty"`
	Total  int         `json:"total,omitempty"`
	Items  []DrillItem `json:"items,omitempty"`
	Table  *Table      `json:"table,omitempty"`
}

// Structural previews are sparse and page-relative. They never replace a
// cell's ordinary clipboard value or participate in sorting.
type CellDetail struct {
	DrillKind string `json:"drillKind,omitempty"`
	Row       int    `json:"row"`
	Column    int    `json:"column"`
	Text      string `json:"text"`
}

// Value labels annotate cells only. Column uses a one-based source ordinal,
// Codes holds one-based dictionary indexes in page order (zero for no label),
// and UserMissing uses one-based page rows. Match stored R values on the
// provider, never rounded display strings. Keep Column itself comparable for
// existing query and column-window identity checks.
type ValueLabels struct {
	Column        int            `json:"column"`
	Entries       []ValueLabel   `json:"entries,omitempty"`
	Codes         []int          `json:"codes,omitempty"`
	UserMissing   []ValueMissing `json:"userMissing,omitempty"`
	MissingValues []string       `json:"missingValues,omitempty"`
	MissingRange  []string       `json:"missingRange,omitempty"`
	Truncated     bool           `json:"truncated,omitempty"`
}

type ValueLabel struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Missing bool   `json:"missing,omitempty"` // A native NA (including a tagged NA), not text "NA".
}

type ValueMissing struct {
	Row  int    `json:"row"`
	Code string `json:"code"`
}

// PinRequest is a one-based absolute ordinal and the accepted metadata.
// The provider must look up the ordinal in its current schema.
type PinRequest struct {
	Column int    `json:"column"`
	Field  Column `json:"field"`
}

// PinValues are returned by the same operation as Table.Rows. Values has
// one element per displayed record. Nil elements represent missing cells.
type PinValues struct {
	Column int       `json:"column"`
	Field  Column    `json:"field"`
	Values []*string `json:"values"`
}

type Table struct {
	PinVersion  int         `json:"pinVersion,omitempty"`
	PinColumns  []PinValues `json:"pinColumns,omitempty"`
	Refreshable bool        `json:"refreshable,omitempty"` // The R adapter permits guarded automatic reads.
	// Version 1 confirms the provider understands compound filters and
	// secondary ordering. Older bridges silently ignored either argument.
	QueryVersion int `json:"queryVersion,omitempty"`
	// An opaque revision shared only by adjacent full-result export windows.
	ExportRevision string `json:"exportRevision,omitempty"`
	// Code following View(name) in the same submission may have changed it.
	Stale bool `json:"stale,omitempty"`
	// RejectedColumns contains the original ordinals that could not be
	// verified. The returned page has no column filters or ordering applied.
	RejectedColumns []int `json:"rejectedColumns,omitempty"`
	// RemappedColumns lists guarded fields that still match at a new
	// absolute ordinal. The page rows already use those ordinals. Column
	// is the ordinal the workbench sent; To is where that field is now.
	RemappedColumns []RemappedColumn `json:"remappedColumns,omitempty"`
	SourceRows      []int            `json:"sourceRows,omitempty"` // One-based source ordinals in display order.
	RowNames        []string         `json:"rowNames,omitempty"`
	CellDetails     []CellDetail     `json:"cellDetails,omitempty"`
	ValueLabels     []ValueLabels    `json:"valueLabels,omitempty"`
	DrillToken      string           `json:"drillToken,omitempty"`
	PreviewID       string           `json:"previewID,omitempty"`
	Name            string           `json:"name"`
	Columns         []Column         `json:"columns"`
	Rows            [][]*string      `json:"rows"`
	Total           int              `json:"total"`
	// A missing count is distinct from a known empty table.
	SourceTotal  *int `json:"sourceTotal,omitempty"`
	TotalColumns int  `json:"totalColumns"`
	Offset       int  `json:"offset"`
	ColumnOffset int  `json:"columnOffset"`
}
