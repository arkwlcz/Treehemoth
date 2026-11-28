package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"treehemoth/internal/apperr"
	"treehemoth/internal/edit"
	"treehemoth/internal/format"
	_ "treehemoth/internal/format/jsonfmt"
	_ "treehemoth/internal/format/xmlfmt"
	"treehemoth/internal/mmap"
	"treehemoth/internal/query"
	"treehemoth/internal/search"
	"treehemoth/internal/tree"
)

// App is bound to the frontend. Every exported method is callable from JS.
type App struct {
	ctx context.Context

	mu    sync.RWMutex // guards the document; readers hold RLock while using mapped bytes
	path  string
	file  *mmap.File
	fmt   format.Format
	doc   format.Document
	nav   *tree.Navigator
	edits *edit.Session

	jobMu     sync.Mutex
	jobCancel context.CancelFunc

	uiMu   sync.RWMutex
	ui     map[string]string
	uiLang string // language of the strings in ui (and of the native menu)

	startupFile string

	// temp is true when the document was created from pasted text / clipboard;
	// the backing temp file is removed when the document is closed.
	temp        bool
	displayName string
}

// NewApp creates the application.
func NewApp() *App {
	lang := detectLanguage()
	a := &App{edits: &edit.Session{}, ui: loadLocale(lang), uiLang: lang}
	if len(os.Args) > 1 {
		if st, err := os.Stat(os.Args[1]); err == nil && !st.IsDir() {
			a.startupFile = os.Args[1]
		}
	}
	return a
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) shutdown(context.Context) {
	a.cancelJob()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeLocked()
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.edits.Len() == 0 {
		return false
	}
	opts := wruntime.MessageDialogOptions{
		Type:    wruntime.QuestionDialog,
		Title:   a.str("dialog.unsaved.title", "Unsaved changes"),
		Message: a.str("dialog.unsaved.message", "There are unsaved changes. Quit anyway?"),
	}
	yes := "Yes"
	if runtime.GOOS == "darwin" {
		yes = a.str("dialog.unsaved.quit", "Quit")
		opts.Buttons = []string{yes, a.str("dialog.cancel", "Cancel")}
		opts.DefaultButton = opts.Buttons[1]
		opts.CancelButton = opts.Buttons[1]
	}
	res, err := wruntime.MessageDialog(ctx, opts)
	if err != nil {
		return false
	}
	return res != yes && res != "Yes" && res != "Ok"
}

// ---------- UI strings for native dialogs (supplied from frontend locale files)

// SetUIStrings receives translated strings used by native dialogs.
// The "_lang" entry carries the selected UI language; it is remembered so that
// the next start builds the native menu in that language right away.
func (a *App) SetUIStrings(m map[string]string) {
	lang := m["_lang"]
	a.uiMu.Lock()
	changed := false
	if supportedLanguages[lang] {
		changed = lang != a.uiLang
		a.ui = loadLocale(lang)
		a.uiLang = lang
	}
	for k, v := range m {
		if k != "_lang" && v != "" {
			a.ui[k] = v
		}
	}
	a.uiMu.Unlock()
	if supportedLanguages[lang] {
		saveLanguage(lang)
	}
	if changed {
		a.refreshMenu()
	}
}

func (a *App) str(key, def string) string {
	a.uiMu.RLock()
	defer a.uiMu.RUnlock()
	if v, ok := a.ui[key]; ok && v != "" {
		return v
	}
	return def
}

// ---------- jobs

func (a *App) beginJob() context.Context {
	a.jobMu.Lock()
	defer a.jobMu.Unlock()
	if a.jobCancel != nil {
		a.jobCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.jobCancel = cancel
	return ctx
}

func (a *App) cancelJob() {
	a.jobMu.Lock()
	defer a.jobMu.Unlock()
	if a.jobCancel != nil {
		a.jobCancel()
		a.jobCancel = nil
	}
}

// Cancel stops the running long operation (search, query, count, save).
func (a *App) Cancel() { a.cancelJob() }

func cancelled(err error) error {
	if errors.Is(err, context.Canceled) {
		return apperr.New("job.cancelled")
	}
	return err
}

type progressMsg struct {
	Op    string  `json:"op"`
	Value float64 `json:"value"`
}

func (a *App) progress(op string) func(float64) {
	var last time.Time
	return func(v float64) {
		if a.ctx == nil || time.Since(last) < 120*time.Millisecond {
			return
		}
		last = time.Now()
		wruntime.EventsEmit(a.ctx, "progress", progressMsg{op, v})
	}
}

// ---------- document lifecycle

// FormatDescriptor describes a supported format.
type FormatDescriptor struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Extensions    []string `json:"extensions"`
	QueryLanguage string   `json:"queryLanguage"`
}

// DocumentInfo describes the opened file.
type DocumentInfo struct {
	Path          string          `json:"path"`
	Name          string          `json:"name"`
	Size          int64           `json:"size"`
	Format        string          `json:"format"`
	FormatName    string          `json:"formatName"`
	QueryLanguage string          `json:"queryLanguage"`
	Root          format.NodeInfo `json:"root"`
	Editable      bool            `json:"editable"`
	Platform      string          `json:"platform"`
	Temporary     bool            `json:"temporary"` // created from pasted text, not saved yet
}

// Formats lists supported formats.
func (a *App) Formats() []FormatDescriptor {
	var out []FormatDescriptor
	for _, f := range format.All() {
		out = append(out, FormatDescriptor{f.ID(), f.DisplayName(), f.Extensions(), f.QueryLanguage()})
	}
	return out
}

// GetStartupFile returns a file passed on the command line.
func (a *App) GetStartupFile() string { return a.startupFile }

// OpenFileDialog shows the native open dialog and returns the chosen path.
func (a *App) OpenFileDialog() (string, error) {
	var filters []wruntime.FileFilter
	var all []string
	for _, f := range format.All() {
		var pats []string
		for _, e := range f.Extensions() {
			pats = append(pats, "*"+e)
		}
		all = append(all, pats...)
		filters = append(filters, wruntime.FileFilter{DisplayName: f.DisplayName() + " (" + strings.Join(pats, ", ") + ")", Pattern: strings.Join(pats, ";")})
	}
	filters = append([]wruntime.FileFilter{{DisplayName: a.str("dialog.filter.supported", "Supported files"), Pattern: strings.Join(all, ";")}}, filters...)
	filters = append(filters, wruntime.FileFilter{DisplayName: a.str("dialog.filter.all", "All files"), Pattern: "*.*"})
	return wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{
		Title:   a.str("dialog.open.title", "Open file"),
		Filters: filters,
	})
}

func (a *App) closeLocked() {
	if a.file != nil {
		_ = a.file.Close()
	}
	if a.temp && a.path != "" {
		_ = os.Remove(a.path)
	}
	a.file, a.doc, a.nav, a.fmt, a.path = nil, nil, nil, nil, ""
	a.temp, a.displayName = false, ""
	a.edits.Clear()
}

// Open maps and opens a file. formatID may be "" for auto-detection.
func (a *App) Open(path, formatID string) (*DocumentInfo, error) {
	a.cancelJob()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.openLocked(path, formatID)
}

func (a *App) openLocked(path, formatID string) (*DocumentInfo, error) {
	m, err := mmap.Open(path)
	if err != nil {
		return nil, err
	}
	head := m.Data
	if len(head) > 4096 {
		head = head[:4096]
	}
	var f format.Format
	if formatID != "" {
		f = format.ByID(formatID)
	} else {
		f = format.Detect(path, head)
	}
	if f == nil {
		m.Close()
		return nil, apperr.New("file.unknownFormat", "path", path)
	}
	doc, err := f.Open(m.Data)
	if err != nil {
		m.Close()
		return nil, err
	}
	a.closeLocked()
	a.path, a.file, a.fmt, a.doc, a.nav = path, m, f, doc, tree.New(doc)
	return a.infoLocked(), nil
}

func (a *App) infoLocked() *DocumentInfo {
	_, editable := a.doc.(format.Editor)
	root := a.doc.Info(a.doc.Root(), -1)
	name := filepath.Base(a.path)
	if a.temp && a.displayName != "" {
		name = a.displayName
	}
	root.Name = name
	return &DocumentInfo{
		Path: a.path, Name: name, Size: a.doc.Size(),
		Format: a.fmt.ID(), FormatName: a.fmt.DisplayName(), QueryLanguage: a.fmt.QueryLanguage(),
		Root: root, Editable: editable, Platform: runtime.GOOS, Temporary: a.temp,
	}
}

// Close closes the current document (pending changes are discarded).
func (a *App) Close() {
	a.cancelJob()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeLocked()
}

// read acquires the document for reading.
func (a *App) read() (format.Document, *tree.Navigator, func(), error) {
	a.mu.RLock()
	if a.doc == nil {
		a.mu.RUnlock()
		return nil, nil, func() {}, apperr.New("doc.none")
	}
	return a.doc, a.nav, a.mu.RUnlock, nil
}

func (a *App) span(doc format.Document, start, end int64) (format.Span, error) {
	if start == format.RootStart {
		return doc.Root(), nil
	}
	if start < 0 || end > doc.Size() || start >= end {
		return format.Span{}, apperr.New("node.invalid")
	}
	return format.Span{Start: start, End: end}, nil
}

// ---------- navigation

// Children returns a page of children of the node [start,end).
func (a *App) Children(start, end, offset int64, limit int) (*tree.Page, error) {
	doc, nav, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	s, err := a.span(doc, start, end)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 5000 {
		limit = 200
	}
	p, err := nav.Children(context.Background(), s, offset, limit)
	return p, cancelled(err)
}

// CountChildren scans and counts all children of a node.
func (a *App) CountChildren(start, end int64) (int64, error) {
	ctx := a.beginJob()
	doc, nav, done, err := a.read()
	defer done()
	if err != nil {
		return 0, err
	}
	s, err := a.span(doc, start, end)
	if err != nil {
		return 0, err
	}
	pr := a.progress("count")
	base, size := float64(max64(s.Start, 0)), float64(s.End-max64(s.Start, 0)+1)
	n, err := nav.Count(ctx, s, func(pos int64) { pr((float64(pos) - base) / size) })
	return n, cancelled(err)
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// NodeDetails is the detailed view of a node.
type NodeDetails struct {
	Node      format.NodeInfo `json:"node"`
	Attrs     []format.Attr   `json:"attrs"`
	Size      int64           `json:"size"`
	Value     string          `json:"value"`
	HasValue  bool            `json:"hasValue"`
	Truncated bool            `json:"truncated"`
	Caps      format.Caps     `json:"caps"`
}

// Details returns node details.
func (a *App) Details(start, end, index int64) (*NodeDetails, error) {
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	s, err := a.span(doc, start, end)
	if err != nil {
		return nil, err
	}
	n := doc.Info(s, index)
	d := &NodeDetails{Node: n, Attrs: doc.AllAttrs(s), Size: s.End - max64(s.Start, 0)}
	if len(d.Attrs) > 2000 {
		d.Attrs = d.Attrs[:2000]
	}
	if v, ok := doc.Value(s); ok {
		if len(v) > 1<<20 {
			v, d.Truncated = v[:1<<20], true
			for len(v) > 0 && !utf8.ValidString(v) {
				v = v[:len(v)-1]
			}
		}
		d.Value, d.HasValue = v, true
	}
	if ed, ok := doc.(format.Editor); ok {
		d.Caps = ed.Capabilities(n)
	}
	return d, nil
}

// ContentChunk is a slice of raw node text.
type ContentChunk struct {
	Text  string `json:"text"`
	From  int64  `json:"from"`
	To    int64  `json:"to"`
	Total int64  `json:"total"`
}

// Content returns raw bytes [from, from+max) relative to the node start.
func (a *App) Content(start, end, from int64, maxBytes int) (*ContentChunk, error) {
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	s, err := a.span(doc, start, end)
	if err != nil {
		return nil, err
	}
	b := doc.Bytes(s)
	if maxBytes <= 0 || maxBytes > 4<<20 {
		maxBytes = 256 << 10
	}
	if from < 0 || from > int64(len(b)) {
		from = 0
	}
	to := from + int64(maxBytes)
	if to >= int64(len(b)) {
		to = int64(len(b))
	} else {
		for to > from && !utf8.RuneStart(b[to]) {
			to--
		}
	}
	return &ContentChunk{Text: strings.ToValidUTF8(string(b[from:to]), "�"), From: from, To: to, Total: int64(len(b))}, nil
}

// Pretty returns the formatted node.
func (a *App) Pretty(start, end int64) (string, error) {
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return "", err
	}
	s, err := a.span(doc, start, end)
	if err != nil {
		return "", err
	}
	return doc.Pretty(s)
}

// Locate returns the node chain containing a byte offset.
func (a *App) Locate(offset int64) ([]format.NodeInfo, error) {
	_, nav, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	return nav.Locate(offset, nil)
}

// LocateNode returns the chain down to exactly [start,end).
func (a *App) LocateNode(start, end int64) ([]format.NodeInfo, error) {
	_, nav, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	t := format.Span{Start: start, End: end}
	return nav.Locate(start, &t)
}

// NodePath returns path segments of a node (used for copy-path and the query builder).
func (a *App) NodePath(start, end int64) ([]format.PathSegment, error) {
	ctx := a.beginJob()
	doc, nav, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	s, err := a.span(doc, start, end)
	if err != nil {
		return nil, err
	}
	if s.IsRoot() {
		return []format.PathSegment{}, nil
	}
	p, err := nav.Path(ctx, s)
	return p, cancelled(err)
}

// ---------- search & query

// SearchResult holds full-text search hits.
type SearchResult struct {
	Hits      []search.Hit `json:"hits"`
	Truncated bool         `json:"truncated"`
	Millis    int64        `json:"millis"`
}

// Search runs a full-text search over the file (or a node range).
func (a *App) Search(opt search.Options) (*SearchResult, error) {
	ctx := a.beginJob()
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	t := time.Now()
	hits, trunc, err := search.Find(ctx, doc.Bytes(doc.Root()), opt, a.progress("search"))
	if err != nil && !errors.Is(err, context.Canceled) {
		return nil, err
	}
	return &SearchResult{Hits: hits, Truncated: trunc || err != nil, Millis: time.Since(t).Milliseconds()}, nil
}

// QueryResult holds matched nodes.
type QueryResult struct {
	Items     []format.NodeInfo `json:"items"`
	Truncated bool              `json:"truncated"`
	Millis    int64             `json:"millis"`
}

func (a *App) runQuery(ctx context.Context, doc format.Document, expr string, limit int) ([]format.Span, bool, error) {
	q, err := query.Parse(a.fmt.QueryLanguage(), expr)
	if err != nil {
		return nil, false, err
	}
	pr := a.progress("query")
	size := float64(doc.Size() + 1)
	e := &query.Engine{Doc: doc, Ctx: ctx, Progress: func(pos int64) { pr(float64(pos) / size) }}
	res, trunc, err := e.Run(q, limit)
	return res, trunc, cancelled(err)
}

// Query evaluates an XPath / JSONPath expression.
func (a *App) Query(expr string, limit int) (*QueryResult, error) {
	ctx := a.beginJob()
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	t := time.Now()
	spans, trunc, err := a.runQuery(ctx, doc, expr, limit)
	if err != nil {
		return nil, err
	}
	out := &QueryResult{Truncated: trunc, Items: make([]format.NodeInfo, 0, len(spans))}
	for _, s := range spans {
		out.Items = append(out.Items, doc.Info(s, -1))
	}
	out.Millis = time.Since(t).Milliseconds()
	return out, nil
}

// SuggestFields proposes fields to extract from the query's matches.
func (a *App) SuggestFields(expr string) ([]query.FieldSuggestion, error) {
	ctx := a.beginJob()
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	spans, _, err := a.runQuery(ctx, doc, expr, 25)
	if err != nil {
		return nil, err
	}
	return query.SuggestFields(doc, spans), nil
}

// Table is an extraction result.
type Table struct {
	Columns   []string          `json:"columns"`
	Rows      [][]string        `json:"rows"`
	Nodes     []format.NodeInfo `json:"nodes"`
	Truncated bool              `json:"truncated"`
	Millis    int64             `json:"millis"`
}

// Extract runs a query and reads selected fields of every match.
func (a *App) Extract(expr string, fields []string, limit int) (*Table, error) {
	ctx := a.beginJob()
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return nil, err
	}
	t := time.Now()
	spans, trunc, err := a.runQuery(ctx, doc, expr, limit)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		fields = []string{""}
	}
	tb := &Table{Columns: fields, Truncated: trunc}
	for _, s := range spans {
		row := make([]string, len(fields))
		for i, f := range fields {
			row[i], _ = query.Resolve(doc, s, f)
		}
		tb.Rows = append(tb.Rows, row)
		tb.Nodes = append(tb.Nodes, doc.Info(s, -1))
	}
	tb.Millis = time.Since(t).Milliseconds()
	return tb, nil
}

func (a *App) saveDialog(def, kind string) (string, error) {
	var filter wruntime.FileFilter
	switch kind {
	case "csv":
		filter = wruntime.FileFilter{DisplayName: "CSV (*.csv)", Pattern: "*.csv"}
	case "json":
		filter = wruntime.FileFilter{DisplayName: "JSON (*.json)", Pattern: "*.json"}
	case "xml":
		filter = wruntime.FileFilter{DisplayName: "XML (*.xml)", Pattern: "*.xml"}
	}
	opts := wruntime.SaveDialogOptions{
		Title:           a.str("dialog.save.title", "Save as"),
		DefaultFilename: def,
	}
	if filter.Pattern != "" {
		opts.Filters = []wruntime.FileFilter{filter}
	}
	return wruntime.SaveFileDialog(a.ctx, opts)
}

// ExportTable writes the table as CSV or JSON. Returns the path ("" if cancelled).
func (a *App) ExportTable(kind string, columns []string, rows [][]string) (string, error) {
	path, err := a.saveDialog("export."+kind, kind)
	if err != nil || path == "" {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", apperr.New("file.write", "path", path, "detail", err.Error())
	}
	defer f.Close()
	cols := make([]string, len(columns))
	for i, c := range columns {
		cols[i] = c
		if c == "" {
			cols[i] = "value"
		}
	}
	switch kind {
	case "csv":
		f.WriteString("\xEF\xBB\xBF")
		w := csv.NewWriter(f)
		w.Write(cols)
		w.WriteAll(rows)
		w.Flush()
		err = w.Error()
	default:
		out := make([]map[string]string, 0, len(rows))
		for _, r := range rows {
			m := make(map[string]string, len(cols))
			for i, c := range cols {
				if i < len(r) {
					m[c] = r[i]
				}
			}
			out = append(out, m)
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		err = enc.Encode(out)
	}
	if err != nil {
		return "", apperr.New("file.write", "path", path, "detail", err.Error())
	}
	return path, nil
}

// ExportMatches writes all matched nodes into a new document of the same format.
func (a *App) ExportMatches(expr string, limit int) (string, error) {
	ctx := a.beginJob()
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return "", err
	}
	spans, _, err := a.runQuery(ctx, doc, expr, limit)
	if err != nil {
		return "", err
	}
	path, err := a.saveDialog("results."+a.fmt.ID(), a.fmt.ID())
	if err != nil || path == "" {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", apperr.New("file.write", "path", path, "detail", err.Error())
	}
	defer f.Close()
	if err := doc.WriteCollection(f, spans); err != nil {
		return "", apperr.New("file.write", "path", path, "detail", err.Error())
	}
	return path, nil
}

// ---------- editing

func (a *App) editor() (format.Document, format.Editor, func(), error) {
	doc, _, done, err := a.read()
	if err != nil {
		return nil, nil, done, err
	}
	ed, ok := doc.(format.Editor)
	if !ok {
		return nil, nil, done, apperr.New("edit.unsupported")
	}
	return doc, ed, done, nil
}

func (a *App) queue(op string, n format.NodeInfo, ps []format.Patch, err error) ([]edit.Change, error) {
	if err != nil {
		return nil, err
	}
	target := n.Name
	if target == "" && n.Index >= 0 {
		target = "[" + itoa(n.Index) + "]"
	}
	if _, err := a.edits.Add(edit.Change{Op: op, Target: target, Start: n.Start, End: n.End, Patches: ps}); err != nil {
		return nil, err
	}
	return a.edits.List(), nil
}

func itoa(i int64) string { b, _ := json.Marshal(i); return string(b) }

func (a *App) nodeFor(doc format.Document, start, end, index int64) (format.NodeInfo, error) {
	s, err := a.span(doc, start, end)
	if err != nil {
		return format.NodeInfo{}, err
	}
	return doc.Info(s, index), nil
}

// SetValue changes a scalar value.
func (a *App) SetValue(start, end, index int64, value, valueType string) ([]edit.Change, error) {
	doc, ed, done, err := a.editor()
	defer done()
	if err != nil {
		return nil, err
	}
	n, err := a.nodeFor(doc, start, end, index)
	if err != nil {
		return nil, err
	}
	ps, err := ed.SetValue(n, value, valueType)
	return a.queue("setValue", n, ps, err)
}

// Rename renames a key / element.
func (a *App) Rename(start, end, index int64, name string) ([]edit.Change, error) {
	doc, ed, done, err := a.editor()
	defer done()
	if err != nil {
		return nil, err
	}
	n, err := a.nodeFor(doc, start, end, index)
	if err != nil {
		return nil, err
	}
	ps, err := ed.Rename(n, name)
	return a.queue("rename", n, ps, err)
}

// DeleteNode removes a node. parentStart/parentEnd identify its parent.
func (a *App) DeleteNode(start, end, index, parentStart, parentEnd int64) ([]edit.Change, error) {
	doc, ed, done, err := a.editor()
	defer done()
	if err != nil {
		return nil, err
	}
	n, err := a.nodeFor(doc, start, end, index)
	if err != nil {
		return nil, err
	}
	p, err := a.span(doc, parentStart, parentEnd)
	if err != nil {
		return nil, err
	}
	ps, err := ed.Delete(n, p)
	return a.queue("delete", n, ps, err)
}

// ReplaceRaw replaces a node with raw source text (validated).
func (a *App) ReplaceRaw(start, end, index int64, raw string) ([]edit.Change, error) {
	doc, ed, done, err := a.editor()
	defer done()
	if err != nil {
		return nil, err
	}
	n, err := a.nodeFor(doc, start, end, index)
	if err != nil {
		return nil, err
	}
	ps, err := ed.ReplaceRaw(n, raw)
	return a.queue("editRaw", n, ps, err)
}

// AppendChild adds a child at the end of a container.
func (a *App) AppendChild(start, end, index int64, name, raw string) ([]edit.Change, error) {
	doc, ed, done, err := a.editor()
	defer done()
	if err != nil {
		return nil, err
	}
	n, err := a.nodeFor(doc, start, end, index)
	if err != nil {
		return nil, err
	}
	ps, err := ed.AppendChild(n, name, raw)
	return a.queue("appendChild", n, ps, err)
}

// Changes lists pending changes.
func (a *App) Changes() []edit.Change {
	c := a.edits.List()
	sort.Slice(c, func(i, j int) bool { return c[i].ID < c[j].ID })
	return c
}

// RevertChange removes one pending change.
func (a *App) RevertChange(id int) []edit.Change {
	a.edits.Remove(id)
	return a.edits.List()
}

// RevertAll drops all pending changes.
func (a *App) RevertAll() []edit.Change {
	a.edits.Clear()
	return a.edits.List()
}

// PreviewChanges renders the node with pending changes applied (small nodes only).
func (a *App) PreviewChanges(start, end int64) (string, error) {
	doc, _, done, err := a.read()
	defer done()
	if err != nil {
		return "", err
	}
	s, err := a.span(doc, start, end)
	if err != nil || s.IsRoot() {
		return "", apperr.New("node.invalid")
	}
	if s.End-s.Start > 4<<20 {
		return "", apperr.New("pretty.tooLarge", "limit", 4<<20)
	}
	var sb strings.Builder
	sub := &edit.Session{}
	for _, c := range a.edits.List() {
		var ps []format.Patch
		for _, p := range c.Patches {
			if p.Start >= s.Start && p.End <= s.End {
				ps = append(ps, format.Patch{Start: p.Start - s.Start, End: p.End - s.Start, Data: p.Data})
			}
		}
		if len(ps) > 0 {
			sub.Add(edit.Change{Patches: ps})
		}
	}
	if err := sub.Write(doc.Bytes(s), &sb, nil); err != nil {
		return "", err
	}
	return sb.String(), nil
}

// Save writes changes to the current file and reopens it.
func (a *App) Save() (*DocumentInfo, error) {
	a.mu.RLock()
	p, temp := a.path, a.temp
	a.mu.RUnlock()
	if p == "" {
		return nil, apperr.New("doc.none")
	}
	if temp {
		return a.SaveAs()
	}
	return a.saveTo(p)
}

// SaveAs asks for a path, writes the file there and opens it.
func (a *App) SaveAs() (*DocumentInfo, error) {
	a.mu.RLock()
	p, id, temp := a.path, "", a.temp
	if a.fmt != nil {
		id = a.fmt.ID()
	}
	a.mu.RUnlock()
	if p == "" {
		return nil, apperr.New("doc.none")
	}
	def := filepath.Base(p)
	if temp {
		def = "document." + id
	}
	target, err := a.saveDialog(def, id)
	if err != nil || target == "" {
		return nil, err
	}
	return a.saveTo(target)
}

func (a *App) saveTo(target string) (*DocumentInfo, error) {
	a.cancelJob()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return nil, apperr.New("doc.none")
	}
	tmp := target + ".tmh-saving"
	f, err := os.Create(tmp)
	if err != nil {
		return nil, apperr.New("file.write", "path", target, "detail", err.Error())
	}
	werr := a.edits.Write(a.file.Data, f, a.progress("save"))
	if werr == nil {
		werr = f.Sync()
	}
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(tmp)
		return nil, apperr.Wrap("file.write", werr)
	}
	if st, err := os.Stat(a.path); err == nil && !a.temp {
		os.Chmod(tmp, st.Mode())
	}
	fid := a.fmt.ID()
	a.closeLocked() // unmap before replacing (required on Windows)
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return nil, apperr.New("file.write", "path", target, "detail", err.Error())
	}
	return a.openLocked(target, fid)
}
