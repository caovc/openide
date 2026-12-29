package workbench

import (
	"context"
	"errors"
	"io"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

const (
	gridFindLiveCells  = 1024
	gridFindLiveBytes  = 64 << 10
	gridFindCheckBytes = 4096
	gridFindRegexBytes = 64
	gridFindRegexLimit = 512
	gridFindTimeout    = 2 * time.Second
)

type gridFindOptions struct {
	matchCase, whole, regex, columnOnly, rowNames bool
}

type gridFindKey struct {
	gridFindOptions
	query string
}

// The table window is immutable. Only the live reference ordinals are
// mutable, so copy those once when opening Find. Removing a projection
// closes the search before the view can reuse its result.
type gridFindSource struct {
	page        *datasession.Table
	pins        []int
	startColumn int // original one-based local field, independent of later matches
	small       bool
	smallNames  bool
}

func (s gridFindSource) hasRowNames() bool {
	return s.page != nil && len(s.page.RowNames) > 0 && len(s.page.RowNames) == len(s.page.Rows)
}

func newGridFindSource(g *scienceGrid) gridFindSource {
	s := gridFindSource{page: g.page, pins: slices.Clone(g.pinLocals)}
	if g.active > 0 && g.active <= gridFieldCount(g.page) && (!g.projected(g.active) || g.columnShown(g.active)) {
		s.startColumn = g.active
	}
	// Row labels are a separate search scope. Their cost is independent
	// of the number or size of data cells on the same page.
	if s.hasRowNames() && len(s.page.Rows) <= gridFindLiveCells {
		remaining := gridFindLiveBytes
		for _, name := range s.page.RowNames {
			remaining -= len(name)
			if remaining < 0 {
				break
			}
		}
		s.smallNames = remaining >= 0
	}
	if len(s.page.Rows)*gridFieldCount(s.page) > gridFindLiveCells {
		return s
	}
	remaining := gridFindLiveBytes
	for _, row := range s.page.Rows {
		for _, v := range row {
			if v != nil {
				remaining -= len(*v)
				if remaining < 0 {
					return s
				}
			}
		}
	}
	for _, pin := range s.page.PinColumns {
		for _, v := range pin.Values {
			if v != nil {
				remaining -= len(*v)
				if remaining < 0 {
					return s
				}
			}
		}
	}
	s.small = true
	return s
}

type gridFindResult struct {
	matches []uint64
	total   int
	problem gridFindProblem
}

type gridFindProblem struct {
	at            int
	long, timeout bool
}

func (p gridFindProblem) label(lang i18n.Language) string {
	switch {
	case p.timeout:
		return i18n.SharedFormat(lang, "desktop.science.grid.find.timeout", map[string]string{"seconds": strconv.Itoa(int(gridFindTimeout / time.Second))})
	case p.long:
		return i18n.SharedFormat(lang, "desktop.science.grid.find.limit", map[string]string{"limit": strconv.Itoa(gridFindRegexLimit)})
	case p.at > 0:
		return i18n.SharedFormat(lang, "desktop.science.grid.find.invalid", map[string]string{"at": strconv.Itoa(p.at)})
	}
	return ""
}

func (s gridFindSource) search(ctx context.Context, key gridFindKey) (gridFindResult, error) {
	ctx, cancel := context.WithTimeout(ctx, gridFindTimeout)
	defer cancel()
	result := s.scan(ctx, key, nil)
	if err := ctx.Err(); err != nil {
		return gridFindResult{}, err
	}
	return result, nil
}

// A cell contributes at most one bit, even for a zero-width expression.
// Search raw values, skipping missing cells, headers and display placeholders.
func (s gridFindSource) scan(ctx context.Context, key gridFindKey, reuse []uint64) gridFindResult {
	var result gridFindResult
	if key.query == "" || ctx.Err() != nil {
		return result
	}
	matcher, problem := newGridCellMatcher(ctx, key)
	if problem != (gridFindProblem{}) {
		result.problem = problem
		return result
	}
	columns := gridFieldCount(s.page)
	size := len(s.page.Rows) * columns
	if key.rowNames {
		if key.columnOnly || !s.hasRowNames() {
			return result
		}
		size = len(s.page.Rows)
	} else if key.columnOnly {
		if s.startColumn < 1 || s.startColumn > columns || s.startColumn > len(s.page.Columns) && !slices.Contains(s.pins, s.startColumn) {
			return result
		}
		size = len(s.page.Rows)
	}
	words := (size + 63) / 64
	if cap(reuse) < words {
		result.matches = make([]uint64, words)
	} else {
		result.matches = reuse[:words]
		clear(result.matches)
	}
	if key.columnOnly || key.rowNames {
		// One bit per loaded row. Do not scan or allocate space for
		// neighboring columns, even if a preceding search visited them.
		for r := range s.page.Rows {
			if ctx.Err() != nil {
				return gridFindResult{}
			}
			var value *string
			if key.rowNames {
				// Search raw labels only. Never include the generated row
				// number, ellipsis, or other display text in a match.
				if s.page.RowNames[r] != "" {
					value = &s.page.RowNames[r]
				}
			} else if cell, present := gridFieldValue(s.page, r, s.startColumn); present {
				value = cell
			}
			if value != nil && matcher.contains(*value) {
				result.matches[r/64] |= uint64(1) << uint(r%64)
				result.total++
			}
		}
		if ctx.Err() != nil {
			return gridFindResult{}
		}
		return result
	}
	for row, values := range s.page.Rows {
		for col, value := range values[:min(len(values), len(s.page.Columns))] {
			if ctx.Err() != nil {
				return gridFindResult{}
			}
			if value != nil && matcher.contains(*value) {
				i := row*columns + col
				result.matches[i/64] |= uint64(1) << uint(i%64)
				result.total++
			}
		}
	}
	for _, local := range s.pins {
		if local <= len(s.page.Columns) || local > columns {
			continue
		}
		pin := &s.page.PinColumns[local-len(s.page.Columns)-1]
		for row, value := range pin.Values[:min(len(pin.Values), len(s.page.Rows))] {
			if ctx.Err() != nil {
				return gridFindResult{}
			}
			if value != nil && matcher.contains(*value) {
				i := row*columns + local - 1
				result.matches[i/64] |= uint64(1) << uint(i%64)
				result.total++
			}
		}
	}
	// A canceled RuneReader looks like EOF to regexp, including when
	// an end anchor matches the truncated last cell.
	if ctx.Err() != nil {
		return gridFindResult{}
	}
	return result
}

type gridCellMatcher struct {
	gridFindKey
	literal gridFindPattern
	re      *regexp.Regexp
	reader  gridFindReader
}

func newGridCellMatcher(ctx context.Context, key gridFindKey) (gridCellMatcher, gridFindProblem) {
	m := gridCellMatcher{gridFindKey: key, reader: gridFindReader{ctx: ctx}}
	if !key.regex {
		if !key.matchCase && !key.whole {
			m.literal = newGridFindPattern(key.query)
		}
		return m, gridFindProblem{}
	}
	if len(key.query) > gridFindRegexLimit*utf8.UTFMax || utf8.RuneCountInString(key.query) > gridFindRegexLimit {
		return m, gridFindProblem{long: true}
	}
	pattern := key.query
	if !key.matchCase {
		pattern = "(?i)" + pattern
	}
	if key.whole {
		// Validate before adding anchors so a stray parenthesis cannot
		// close our group. Reprint quoted text to finish an open \Q.
		parsed, err := syntax.Parse(pattern, syntax.Perl)
		if err != nil {
			// log-exempt: 随输入实时重算的正则校验，不记录单元格查找内容。
			return m, gridFindProblem{at: gridRegexProblemAt(key.query, err)}
		}
		if strings.Contains(pattern, "\\Q") {
			pattern = parsed.String()
		}
		// Force alternatives like "a|ab" to consume the entire cell.
		// MatchString can then avoid allocating a span for every hit.
		pattern = "\\A(?:" + pattern + ")\\z"
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		// log-exempt: 随输入实时重算的校验提示：用户仍在编辑表达式，不记录用户输入。
		return m, gridFindProblem{at: gridRegexProblemAt(key.query, err)}
	}
	m.re = re
	return m, gridFindProblem{}
}

func (m *gridCellMatcher) contains(value string) bool {
	if m.re == nil {
		switch {
		case m.whole && m.matchCase:
			return value == m.query
		case m.whole:
			return strings.EqualFold(value, m.query)
		case m.matchCase:
			return strings.Contains(value, m.query)
		default:
			return m.literal.containsContext(m.reader.ctx, value)
		}
	}
	// Counted repetitions can require thousands of regexp states per
	// rune. Keep the uninterruptible fast path to short cells only.
	if len(value) <= gridFindRegexBytes {
		return m.re.MatchString(value)
	}
	m.reader.text, m.reader.check = value, 0
	return m.re.MatchReader(&m.reader)
}

type gridFindReader struct {
	ctx   context.Context
	text  string
	check int
}

func (r *gridFindReader) ReadRune() (rune, int, error) {
	if len(r.text) == 0 {
		return 0, 0, io.EOF
	}
	if r.check <= 0 {
		if err := r.ctx.Err(); err != nil {
			return 0, 0, err
		}
		r.check = gridFindRegexBytes
	}
	ch, n := utf8.DecodeRuneInString(r.text)
	r.text, r.check = r.text[n:], r.check-n
	return ch, n, nil
}

// syntax.Error identifies the offending fragment. Never show its raw
// message or count the internal case-fold flag in the user's position.
func gridRegexProblemAt(query string, err error) int {
	var issue *syntax.Error
	if !errors.As(err, &issue) {
		return 1
	}
	switch issue.Code {
	case syntax.ErrMissingParen:
		return utf8.RuneCountInString(query) + 1
	case syntax.ErrMissingBracket:
		if strings.HasSuffix(query, issue.Expr) {
			return utf8.RuneCountInString(query[:len(query)-len(issue.Expr)]) + 1
		}
	case syntax.ErrTrailingBackslash:
		return utf8.RuneCountInString(query)
	case syntax.ErrUnexpectedParen:
		for i, r := range query {
			if r != ')' {
				continue
			}
			_, err := syntax.Parse(query[:i+1], syntax.Perl)
			if errors.As(err, &issue) && issue.Code == syntax.ErrUnexpectedParen {
				return utf8.RuneCountInString(query[:i]) + 1
			}
		}
	}
	if at := strings.Index(query, issue.Expr); at >= 0 {
		return utf8.RuneCountInString(query[:at]) + 1
	}
	return 1
}
