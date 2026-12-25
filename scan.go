package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"go.opentelemetry.io/otel/attribute"

	"ctx-box/locales"
)

type cacheEntry struct {
	Sig     string   `json:"sig"`
	Session Session  `json:"session"`
	Prompts []string `json:"prompts,omitempty"`
}

type indexDoc struct {
	Version   int                   `json:"version"`
	IndexedAt time.Time             `json:"indexedAt"`
	Entries   map[string]cacheEntry `json:"entries"`
}

// Library is the bound service: it finds, reads and searches agent
// sessions on this machine.
type Library struct {
	mu    sync.Mutex
	ready bool
	dir   string

	settings Settings
	index    map[string]cacheEntry

	// details are the timelines read lately, by session ID, until their
	// files change or the cache needs the room.
	details     map[string]detailEntry
	detailOrder []string
	detailBytes int64

	sessions  []Session
	sources   []SourceInfo
	scanning  bool
	indexedAt time.Time
}

// NewLibrary returns the service, loading what it saved before.
func NewLibrary() *Library {
	return &Library{index: map[string]cacheEntry{}, details: map[string]detailEntry{}}
}

func (l *Library) ensure() {
	if l.ready {
		return
	}
	l.ready = true
	l.dir = appDataDir()
	l.settings = Settings{Theme: "dark"}
	if data := readFileString(filepath.Join(l.dir, "settings.json")); data != "" {
		var s Settings
		if json.Unmarshal([]byte(data), &s) == nil {
			l.settings = s
		}
	}
	if data := readFileString(filepath.Join(l.dir, "index.json")); data != "" {
		var doc indexDoc
		if json.Unmarshal([]byte(data), &doc) == nil && doc.Entries != nil {
			l.index = doc.Entries
			l.indexedAt = doc.IndexedAt
		}
	}
	if l.indexedAt.IsZero() {
		l.indexedAt = l.settings.LastScan
	}
	enabled := map[string]bool{}
	for _, kind := range l.settings.Enabled {
		enabled[kind] = true
	}
	l.rebuildLocked(enabled)
}

// appDataDir is where ctx-box keeps its settings and index.
func appDataDir() string {
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return dir
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "ctx-box")
	}
	return os.TempDir()
}

// Detect finds the agents installed on this machine and counts their
// sessions. It keeps the result for the view.
func (l *Library) Detect() (sources []SourceInfo) {
	_, span := startSpan(context.Background(), "detect")
	defer endSpan(span, nil)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ensure()
	sources = l.detectLocked()
	l.sources = sources
	return sources
}

func (l *Library) detectLocked() []SourceInfo {
	sources := make([]SourceInfo, 0, len(agents))
	for _, a := range agents {
		info := SourceInfo{Kind: a.Kind, Name: a.Name, Note: a.Note}
		roots := existingRoots(a)
		if len(roots) > 0 {
			info.Found = true
			info.Root = displayPath(roots[0])
			refs, _ := listSource(a)
			info.Sessions = len(refs)
			for _, ref := range refs {
				info.Bytes += ref.Size
			}
		}
		sources = append(sources, info)
		metricSourcesFound.WithLabelValues(info.Kind).Set(boolFloat(info.Found))
		metricSourceSessions.WithLabelValues(info.Kind).Set(float64(info.Sessions))
	}
	return sources
}

// State returns the library as the view draws it.
func (l *Library) State() AppState {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ensure()
	return l.stateLocked()
}

func (l *Library) stateLocked() AppState {
	state := AppState{
		Sources:   append([]SourceInfo(nil), l.sources...),
		Sessions:  append([]Session(nil), l.sessions...),
		Settings:  l.settings,
		IndexedAt: l.indexedAt,
	}
	if state.Sources == nil {
		state.Sources = []SourceInfo{}
	}
	if state.Sessions == nil {
		state.Sessions = []Session{}
	}
	return state
}

// Scan reads the sessions of the chosen agents and returns the new state,
// reporting its progress to the caller.
func (l *Library) Scan(ctx context.Context, kinds []string, progress func(ScanProgress)) (state AppState, err error) {
	l.mu.Lock()
	l.ensure()
	if l.scanning {
		l.mu.Unlock()
		return AppState{}, errors.New(locales.T("a scan is already running"))
	}
	l.scanning = true
	l.settings.Enabled = kinds
	l.settings.Scanned = true
	l.sources = l.detectLocked()
	l.mu.Unlock()

	ctx, span := startSpan(ctx, "scan", attribute.StringSlice("scan.agents", kinds))
	defer func() { endSpan(span, err) }()
	started := time.Now()
	obsScans.Add(1)
	metricScanRunning.Inc()
	defer func() {
		obsScans.Add(-1)
		metricScanRunning.Dec()
		status := "ok"
		if err != nil {
			status = "error"
		}
		metricScanDuration.WithLabelValues(status).Observe(time.Since(started).Seconds())
		metricScanRuns.WithLabelValues(status).Inc()
	}()

	defer func() {
		l.mu.Lock()
		l.scanning = false
		l.mu.Unlock()
	}()

	enabled := map[string]bool{}
	for _, kind := range kinds {
		enabled[kind] = true
	}

	type sourceRefs struct {
		a    *agentDef
		refs []sessionRef
	}
	var sources []sourceRefs
	total := 0
	for _, a := range agents {
		if !enabled[a.Kind] {
			continue
		}
		refs, _ := listSource(a)
		sortRefs(refs)
		sources = append(sources, sourceRefs{a: a, refs: refs})
		total += len(refs)
	}
	if total == 0 {
		l.mu.Lock()
		l.sessions = nil
		l.settings.LastScan = time.Now()
		l.indexedAt = time.Now()
		l.rebuildLocked(enabled)
		state = l.stateLocked()
		l.mu.Unlock()
		l.saveLocked()
		return state, nil
	}

	if progress != nil {
		progress(ScanProgress{Phase: "start", Total: total})
	}

	type result struct {
		ref    sessionRef
		parsed parsed
	}
	results := make(chan result, 8)
	sem := make(chan struct{}, scanWorkers())
	var wg sync.WaitGroup
	done := 0
	var progressMu sync.Mutex
	lastEmit := time.Time{}

	go func() {
		for _, src := range sources {
			for _, ref := range src.refs {
				select {
				case <-ctx.Done():
					break
				case sem <- struct{}{}:
				}
				if ctx.Err() != nil {
					break
				}
				wg.Add(1)
				go func(ref sessionRef, name string) {
					defer wg.Done()
					defer func() { <-sem }()
					l.mu.Lock()
					cached, ok := l.index[ref.ID()]
					l.mu.Unlock()
					var out parsed
					if ok && cached.Sig == ref.Sig {
						metricScanCacheHits.WithLabelValues(ref.Kind).Inc()
						out = parsed{Session: cached.Session, Prompts: cached.Prompts}
					} else {
						metricScanCacheMisses.WithLabelValues(ref.Kind).Inc()
						var err error
						out, err = readSession(ctx, ref)
						if err != nil {
							out = parsed{}
						}
					}
					results <- result{ref: ref, parsed: out}
					progressMu.Lock()
					done++
					now := time.Now()
					if now.Sub(lastEmit) > 80*time.Millisecond || done == total {
						lastEmit = now
						if progress != nil {
							progress(ScanProgress{
								Kind:    ref.Kind,
								Name:    name,
								Done:    done,
								Total:   total,
								Current: filepath.Base(ref.Path),
								Phase:   "parse",
							})
						}
					}
					progressMu.Unlock()
				}(ref, src.a.Name)
			}
		}
		wg.Wait()
		close(results)
	}()

	collected := map[string]cacheEntry{}
	failed := 0
	for res := range results {
		if res.parsed.Session.ID == "" {
			failed++
			continue
		}
		if res.parsed.Session.Prompts == 0 && res.parsed.Session.Tools == 0 {
			continue
		}
		collected[res.ref.ID()] = cacheEntry{
			Sig:     res.ref.Sig,
			Session: res.parsed.Session,
			Prompts: res.parsed.Prompts,
		}
		metricScanSessions.WithLabelValues(res.ref.Kind).Inc()
	}
	if ctx.Err() != nil {
		return AppState{}, ctx.Err()
	}
	if failed > 0 {
		obsWarn(ctx, "sessions could not be read", "count", failed)
	}

	l.mu.Lock()
	// Forget sessions of the scanned agents that went away; keep others.
	for id := range l.index {
		kind := strings.SplitN(id, ":", 2)[0]
		if enabled[kind] {
			delete(l.index, id)
		}
	}
	for id, entry := range collected {
		l.index[id] = entry
	}
	l.pruneDetailsLocked()
	l.settings.LastScan = time.Now()
	l.indexedAt = l.settings.LastScan
	l.rebuildLocked(enabled)
	l.scanning = false
	state = l.stateLocked()
	l.mu.Unlock()
	l.saveLocked()
	if progress != nil {
		progress(ScanProgress{Phase: "done", Done: total, Total: total})
	}
	return state, nil
}

func (l *Library) rebuildLocked(enabled map[string]bool) {
	l.sessions = l.sessions[:0]
	counts := map[string]int{}
	for id, entry := range l.index {
		kind := strings.SplitN(id, ":", 2)[0]
		if !enabled[kind] {
			continue
		}
		s := entry.Session
		s.Agent = kind
		s.AgentName = agentName(kind)
		l.sessions = append(l.sessions, s)
		counts[kind]++
	}
	for _, a := range agents {
		metricSessionsIndexed.WithLabelValues(a.Kind).Set(float64(counts[a.Kind]))
	}
	sort.Slice(l.sessions, func(i, j int) bool {
		a, b := l.sessions[i], l.sessions[j]
		if a.End.Equal(b.End) {
			return a.Start.After(b.Start)
		}
		return a.End.After(b.End)
	})
}

// readSession parses a session's summary.
func readSession(ctx context.Context, ref sessionRef) (out parsed, err error) {
	_, span := startSpan(ctx, "session.parse",
		attribute.String("agent", ref.Kind),
		attribute.String("session.id", ref.Key),
		attribute.Int64("session.bytes", ref.Size),
	)
	started := time.Now()
	defer func() {
		if err != nil {
			metricParseErrors.WithLabelValues(ref.Kind).Inc()
		}
		metricParseDuration.WithLabelValues(ref.Kind).Observe(time.Since(started).Seconds())
		endSpan(span, err)
	}()
	a := agentByKind(ref.Kind)
	if a == nil || a.Parse == nil {
		err = fmt.Errorf(locales.T("unsupported agent %q"), ref.Kind)
		return parsed{}, err
	}
	out, err = a.Parse(ref, false)
	if err != nil {
		return parsed{}, err
	}
	out.Session.ID = ref.ID()
	out.Session.Agent = ref.Kind
	out.Session.AgentName = a.Name
	out.Session.Path = ref.Path
	if len(ref.Paths) > 0 {
		out.Session.Paths = append([]string(nil), ref.Paths...)
	}
	return out, nil
}

// detailEntry is one session's timeline, kept while its files keep the
// signature they had when it was read.
type detailEntry struct {
	sig    string
	detail SessionDetail
	bytes  int64
}

// The timeline cache holds a few sessions at most, by count and by the text
// they carry, so opening the largest histories does not pin their bytes.
const (
	detailCacheMax   = 8
	detailCacheBytes = 64 << 20
)

// Detail returns one session with its timeline, read once per signature.
func (l *Library) Detail(id string) (detail SessionDetail, err error) {
	_, span := startSpan(context.Background(), "session.detail", attribute.String("session.id", id))
	started := time.Now()
	read := false
	defer func() {
		status := "ok"
		if err != nil || !read {
			status = "error"
		}
		metricDetailDuration.WithLabelValues(status).Observe(time.Since(started).Seconds())
		endSpan(span, err)
	}()
	l.mu.Lock()
	entry, ok := l.index[id]
	if ok {
		if c, hit := l.details[id]; hit && c.sig == entry.Sig {
			metricDetailCacheHits.Inc()
			d := c.detail
			l.mu.Unlock()
			read = true
			return d, nil
		}
	}
	l.mu.Unlock()
	if !ok {
		return SessionDetail{}, fmt.Errorf(locales.T("session %q is not in the library"), id)
	}
	metricDetailCacheMisses.Inc()
	detail = SessionDetail{Session: entry.Session}
	ref := refFor(entry.Session)
	a := agentByKind(ref.Kind)
	if a != nil {
		out, parseErr := a.Parse(ref, true)
		if parseErr == nil {
			read = true
			out.Session.ID = id
			out.Session.Agent = ref.Kind
			out.Session.AgentName = a.Name
			out.Session.Path = ref.Path
			if len(ref.Paths) > 0 {
				out.Session.Paths = append([]string(nil), ref.Paths...)
			}
			detail.Session = out.Session
			detail.Events = out.Events
		}
	}
	if detail.Events == nil {
		detail.Events = []Event{}
	}
	if read {
		// A read that failed may succeed next time: only a timeline that
		// was actually read is worth keeping.
		l.mu.Lock()
		l.keepDetailLocked(id, entry.Sig, detail)
		l.mu.Unlock()
	}
	return detail, nil
}

// keepDetailLocked caches a timeline, dropping the least recently read
// ones beyond the cache's room.
func (l *Library) keepDetailLocked(id, sig string, d SessionDetail) {
	if l.details == nil {
		l.details = map[string]detailEntry{}
	}
	if old, ok := l.details[id]; ok {
		l.detailBytes -= old.bytes
		for i, v := range l.detailOrder {
			if v == id {
				l.detailOrder = append(l.detailOrder[:i], l.detailOrder[i+1:]...)
				break
			}
		}
	}
	bytes := detailTextBytes(d)
	l.details[id] = detailEntry{sig: sig, detail: d, bytes: bytes}
	l.detailOrder = append(l.detailOrder, id)
	l.detailBytes += bytes
	for len(l.detailOrder) > 1 && (len(l.detailOrder) > detailCacheMax || l.detailBytes > detailCacheBytes) {
		old := l.detailOrder[0]
		l.detailOrder = l.detailOrder[1:]
		if e, ok := l.details[old]; ok {
			l.detailBytes -= e.bytes
			delete(l.details, old)
		}
	}
}

// pruneDetailsLocked forgets timelines whose session went away or whose
// files changed since they were read.
func (l *Library) pruneDetailsLocked() {
	for id, c := range l.details {
		if e, ok := l.index[id]; ok && e.Sig == c.sig {
			continue
		}
		l.detailBytes -= c.bytes
		delete(l.details, id)
	}
	if l.detailBytes < 0 {
		l.detailBytes = 0
	}
	kept := l.detailOrder[:0]
	for _, id := range l.detailOrder {
		if _, ok := l.details[id]; ok {
			kept = append(kept, id)
		}
	}
	l.detailOrder = kept
}

// detailTextBytes estimates what a timeline holds, its text being nearly
// all of it.
func detailTextBytes(d SessionDetail) int64 {
	n := int64(0)
	for _, e := range d.Events {
		n += int64(len(e.Text) + len(e.Input) + len(e.Output) + len(e.Summary) + len(e.Meta) + len(e.Tool))
		n += 96 // the Event header and its strings
	}
	return n
}

// refFor rebuilds the on-disk reference of a cached session.
func refFor(s Session) sessionRef {
	kind := s.Agent
	key := strings.TrimPrefix(s.ID, kind+":")
	return sessionRef{
		Kind:      kind,
		Key:       key,
		Path:      s.Path,
		Paths:     append([]string(nil), s.Paths...),
		TitleHint: s.Title,
		CwdHint:   s.Cwd,
		Mod:       s.End,
	}
}

// Search looks for a query in the sessions' prompts.
func (l *Library) Search(query string, limit int) (hits []SearchHit) {
	_, span := startSpan(context.Background(), "search",
		attribute.String("search.query", query),
		attribute.Int("search.limit", limit),
	)
	started := time.Now()
	defer func() {
		metricSearchDuration.Observe(time.Since(started).Seconds())
		metricSearchHits.Add(float64(len(hits)))
		endSpan(span, nil)
	}()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return []SearchHit{}
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	hits = make([]SearchHit, 0, limit)
	for _, s := range l.sessions {
		if len(hits) >= limit {
			break
		}
		entry, ok := l.index[s.ID]
		if !ok {
			continue
		}
		for _, prompt := range entry.Prompts {
			if strings.Contains(strings.ToLower(prompt), q) {
				hits = append(hits, SearchHit{
					SessionID: s.ID,
					Agent:     s.Agent,
					Title:     s.Title,
					Prompt:    prompt,
					Snippet:   snippetAround(prompt, q),
					At:        s.End,
				})
				break
			}
		}
	}
	return hits
}

// snippetAround shows the query in its context.
func snippetAround(text, query string) string {
	lower := strings.ToLower(text)
	i := strings.Index(lower, query)
	if i < 0 {
		return truncateRunes(oneLine(text), 160)
	}
	start := i - 60
	if start < 0 {
		start = 0
	}
	end := i + len(query) + 80
	if end > len(text) {
		end = len(text)
	}
	s := strings.TrimSpace(text[start:end])
	if start > 0 {
		s = "…" + s
	}
	if end < len(text) {
		s += "…"
	}
	return truncateRunes(oneLine(s), 200)
}

// SaveSettings stores the window's preferences.
func (l *Library) SaveSettings(s Settings) error {
	l.mu.Lock()
	l.ensure()
	l.settings = s
	l.mu.Unlock()
	l.saveLocked()
	return nil
}

// Reveal shows a session's file in the file manager.
func (l *Library) Reveal(path string) error {
	if path == "" || !pathExists(path) {
		return errors.New(locales.T("that session file is gone"))
	}
	mygo.Shell.ShowItemInFolder(path)
	return nil
}

// Delete backs the session up into ctx-box's backups folder, then moves its
// native files to the Trash and drops the entry from the index, so a rescan
// does not bring it back. The backup is the fallback for the agent's own
// history: the originals are recoverable from the Trash and the zip.
func (l *Library) Delete(id string) (err error) {
	_, span := startSpan(context.Background(), "session.delete", attribute.String("session.id", id))
	defer func() {
		status := "ok"
		if err != nil {
			status = "error"
		}
		metricDeleteTotal.WithLabelValues(status).Inc()
		endSpan(span, err)
	}()
	l.mu.Lock()
	l.ensure()
	entry, ok := l.index[id]
	l.mu.Unlock()
	if !ok {
		return fmt.Errorf(locales.T("session %q is not in the library"), id)
	}
	path := entry.Session.Path
	if path == "" {
		return errors.New(locales.T("this session has no file to delete"))
	}
	var targets []string
	switch entry.Session.Agent {
	case AgentOpenCode:
		targets = openCodeSessionFiles(path)
	case AgentCopilot:
		if filepath.Base(path) == "events.jsonl" {
			targets = []string{filepath.Dir(path)}
		} else {
			targets = []string{path}
		}
	default:
		if len(entry.Session.Paths) > 1 {
			targets = append(targets, entry.Session.Paths...)
		} else {
			targets = []string{path}
		}
	}
	existing := targets[:0]
	for _, target := range targets {
		if pathExists(target) {
			existing = append(existing, target)
		}
	}
	if len(existing) > 0 {
		if _, err := backupSession(id, existing); err != nil {
			return fmt.Errorf("%s: %w", locales.T("backup failed; nothing was deleted"), err)
		}
		for _, target := range existing {
			if err := mygo.Shell.TrashItem(target); err != nil {
				return err
			}
		}
	}
	l.mu.Lock()
	delete(l.index, id)
	enabled := map[string]bool{}
	for _, kind := range l.settings.Enabled {
		enabled[kind] = true
	}
	l.rebuildLocked(enabled)
	l.mu.Unlock()
	l.saveLocked()
	return nil
}

// backupDir is where ctx-box keeps a copy of a session before it leaves an
// agent's own store.
func backupDir() string {
	return filepath.Join(appDataDir(), "backups")
}

// backupSession copies a session's files into a zip under backupDir.
func backupSession(id string, targets []string) (string, error) {
	return backupSessionTo(backupDir(), id, targets)
}

func backupSessionTo(dir, id string, targets []string) (string, error) {
	if len(targets) == 0 {
		return "", errors.New(locales.T("nothing to back up"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	safe := strings.NewReplacer("/", "-", ":", "-", " ", "-", "\\", "-").Replace(id)
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.zip", safe, time.Now().Format("20060102-150405.000")))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)
	fail := func(err error) (string, error) {
		zw.Close()
		f.Close()
		os.Remove(path)
		return "", err
	}
	for _, target := range targets {
		info, err := os.Stat(target)
		if err != nil {
			continue
		}
		if info.IsDir() {
			base := filepath.Dir(target)
			err = filepath.WalkDir(target, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				rel, relErr := filepath.Rel(base, p)
				if relErr != nil {
					return relErr
				}
				return addZipEntry(zw, p, rel)
			})
		} else {
			err = addZipEntry(zw, target, filepath.Base(target))
		}
		if err != nil {
			return fail(err)
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

func addZipEntry(zw *zip.Writer, src, name string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		_, err := zw.Create(strings.TrimSuffix(name, "/") + "/")
		return err
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

// saveLocked writes the settings and index next to each other.
func (l *Library) saveLocked() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ensure()
	if l.dir == "" {
		return
	}
	_ = os.MkdirAll(l.dir, 0o755)
	writeJSON(filepath.Join(l.dir, "settings.json"), l.settings)
	doc := indexDoc{Version: 1, IndexedAt: l.indexedAt, Entries: l.index}
	writeJSON(filepath.Join(l.dir, "index.json"), doc)
}

func writeJSON(path string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, path)
	}
}

func scanWorkers() int {
	n := runtime.NumCPU()
	if n < 2 {
		return 2
	}
	if n > 6 {
		return 6
	}
	return n
}

// displayPath shortens a path under the home directory.
func displayPath(p string) string {
	home, err := os.UserHomeDir()
	if err == nil && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// reload 1794988492
