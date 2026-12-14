package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// sessionRef is one session as found on disk, before it is parsed.
type sessionRef struct {
	Kind      string
	Key       string
	Path      string
	Paths     []string
	CwdHint   string
	TitleHint string
	Size      int64
	Mod       time.Time
	Sig       string
}

// ID is the session's stable identifier.
func (r sessionRef) ID() string { return r.Kind + ":" + r.Key }

// parsed is the result of reading a session: its summary and, in detail
// mode, its timeline.
type parsed struct {
	Session Session
	Events  []Event
	Prompts []string
}

// agentDef knows where one agent keeps its sessions and how to read them.
type agentDef struct {
	Kind  string
	Name  string
	Note  string
	Roots func() []string
	List  func(root string) ([]sessionRef, error)
	Parse func(ref sessionRef, detail bool) (parsed, error)
}

// agents is the registry of supported session stores.
var agents = []*agentDef{
	{
		Kind:  AgentClaude,
		Name:  "Claude Code",
		Note:  "Projects recorded by Claude Code and the Claude desktop app.",
		Roots: func() []string { return []string{homePath(".claude", "projects")} },
		List:  listJSONLTree("*.jsonl"),
		Parse: parseClaude,
	},
	{
		Kind:  AgentCodex,
		Name:  "Codex",
		Note:  "Rollouts from the Codex CLI and Codex desktop.",
		Roots: func() []string { return []string{homePath(".codex", "sessions")} },
		// Codex compresses rollouts once they age, keeping the JSONL inside;
		// a continued or reverted thread writes another rollout that shares
		// its thread ID, so listCodex groups them into one conversation.
		List:  listCodex,
		Parse: parseCodex,
	},
	{
		Kind:  AgentGemini,
		Name:  "Gemini CLI",
		Note:  "Chat recordings of the Gemini CLI.",
		Roots: func() []string { return []string{homePath(".gemini", "tmp")} },
		List:  listGemini,
		Parse: parseGemini,
	},
	{
		Kind:  AgentCursor,
		Name:  "Cursor",
		Note:  "Agent transcripts of Cursor's editor and CLI.",
		Roots: func() []string { return []string{homePath(".cursor", "projects")} },
		List:  listCursor,
		Parse: parseCursor,
	},
	{
		Kind:  AgentAntigravity,
		Name:  "Antigravity",
		Note:  "Conversations of the Antigravity IDE.",
		Roots: func() []string { return []string{homePath(".gemini", "antigravity")} },
		List:  listAntigravity,
		Parse: parseAntigravity,
	},
	{
		Kind:  AgentOMP,
		Name:  "OMP",
		Note:  "Sessions of the OMP coding agent.",
		Roots: func() []string { return []string{homePath(".omp", "agent", "sessions")} },
		List:  listJSONLTree("*.jsonl"),
		Parse: parseOMP,
	},
	{
		Kind:  AgentCopilot,
		Name:  "Copilot CLI",
		Note:  "Event logs of GitHub Copilot CLI sessions.",
		Roots: func() []string { return []string{homePath(".copilot", "session-state")} },
		List:  listCopilot,
		Parse: parseCopilot,
	},
	{
		Kind:  AgentOpenCode,
		Name:  "OpenCode",
		Note:  "Session storage of OpenCode.",
		Roots: func() []string { return openCodeRoots() },
		List:  listOpenCode,
		Parse: parseOpenCode,
	},
	{
		Kind:  AgentContinue,
		Name:  "Continue",
		Note:  "Sessions saved by the Continue extension.",
		Roots: func() []string { return []string{homePath(".continue", "sessions")} },
		List:  listJSONTree("*.json"),
		Parse: parseContinue,
	},
	{
		Kind:  AgentCline,
		Name:  "Cline / Roo",
		Note:  "Tasks of Cline, Roo Code and Kilo Code in VS Code and its forks.",
		Roots: clineRoots,
		List:  listCline,
		Parse: parseCline,
	},
}

func agentByKind(kind string) *agentDef {
	for _, a := range agents {
		if a.Kind == kind {
			return a
		}
	}
	return nil
}

func agentName(kind string) string {
	if a := agentByKind(kind); a != nil {
		return a.Name
	}
	return kind
}

// agentCommand is the CLI that launches an agent inside a terminal, or ""
// when the agent is an editor extension with no standalone CLI. It is the
// single source for the "reuse this prompt" and "open in terminal" actions.
func agentCommand(kind string) string {
	switch kind {
	case AgentClaude:
		return "claude"
	case AgentCodex:
		return "codex"
	case AgentGemini:
		return "gemini"
	case AgentOMP:
		return "omp"
	case AgentOpenCode:
		return "opencode"
	case AgentCopilot:
		return "copilot"
	}
	return ""
}

// resumeID extracts an agent's native session ID from its on-disk file name.
func resumeID(kind, path string) string {
	base := filepath.Base(path)
	switch kind {
	case AgentClaude:
		// ~/.claude/projects/<project>/<uuid>.jsonl → <uuid>.
		return strings.TrimSuffix(base, filepath.Ext(base))
	case AgentCodex:
		// The Codex app resumes by the stable thread ID, which the file
		// name carries before its rollout ID.
		return codexThreadID(path)
	case AgentGemini:
		// <uuid>.jsonl → <uuid>.
		return strings.TrimSuffix(base, ".jsonl")
	case AgentOpenCode:
		// <id>.json → <id>.
		return strings.TrimSuffix(base, filepath.Ext(base))
	case AgentOMP:
		// <stamp>_<uuid>.jsonl → <uuid>.
		id := strings.TrimSuffix(base, ".jsonl")
		if i := strings.LastIndex(id, "_"); i >= 0 {
			return id[i+1:]
		}
		return id
	case AgentCopilot:
		// session-state/<id>/events.jsonl → <id>; flat <id>.jsonl → <id>.
		if strings.HasSuffix(base, "events.jsonl") {
			return filepath.Base(filepath.Dir(path))
		}
		return strings.TrimSuffix(base, ".jsonl")
	}
	return ""
}

// resumeArgsFor returns the CLI arguments that resume a session by its
// native ID, or nil when the agent has no resume flag we know.
func resumeArgsFor(kind, id string) []string {
	if id == "" {
		return nil
	}
	switch kind {
	case AgentClaude:
		return []string{"--resume", id}
	case AgentCodex:
		return []string{"resume", id}
	case AgentGemini:
		return []string{"--resume", id}
	case AgentOpenCode:
		return []string{"--session", id}
	case AgentOMP:
		return []string{"--resume", id}
	case AgentCopilot:
		return []string{"--resume", id}
	}
	return nil
}

// resumeArgs returns the CLI arguments that resume a session in its own
// agent, deriving the native ID from the session's file name, or nil when
// that agent has no resume flag we know.
func resumeArgs(kind, path string) []string {
	return resumeArgsFor(kind, resumeID(kind, path))
}

// existingRoots returns the agent's roots that exist on this machine.
func existingRoots(a *agentDef) []string {
	var out []string
	for _, root := range a.Roots() {
		if root != "" && pathExists(root) {
			out = append(out, root)
		}
	}
	return out
}

// listSource returns every session file one agent has, across its roots.
func listSource(a *agentDef) ([]sessionRef, error) {
	var refs []sessionRef
	for _, root := range existingRoots(a) {
		found, err := a.List(root)
		if err != nil {
			metricScanErrors.WithLabelValues(a.Kind, "list").Inc()
			continue
		}
		for i := range found {
			found[i].Kind = a.Kind
		}
		refs = append(refs, found...)
	}
	return refs, nil
}

// listJSONLTree walks a directory for session files matching any pattern.
func listJSONLTree(patterns ...string) func(root string) ([]sessionRef, error) {
	return func(root string) ([]sessionRef, error) {
		var refs []sessionRef
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") && path != root {
					return filepath.SkipDir
				}
				return nil
			}
			match := false
			for _, pattern := range patterns {
				if ok, _ := filepath.Match(pattern, d.Name()); ok {
					match = true
					break
				}
			}
			if !match {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			refs = append(refs, sessionRef{
				Key:  path,
				Path: path,
				Size: info.Size(),
				Mod:  info.ModTime(),
				Sig:  sigOf(info),
			})
			return nil
		})
		return refs, err
	}
}

func sigOf(info os.FileInfo) string {
	return info.ModTime().UTC().Format(time.RFC3339Nano) + ":" + itoa(info.Size())
}

// codexThreadID is the stable thread a rollout belongs to: the Codex app
// groups every rollout of one conversation under it. A continued or
// reverted thread names its rollout <thread-id>_<rollout-id>; a normal one
// names it <thread-id> alone.
func codexThreadID(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, ".zst")
	base = strings.TrimSuffix(base, ".jsonl")
	base = strings.TrimPrefix(base, "rollout-")
	if len(base) > 20 && base[19] == '-' {
		rest := base[20:]
		if i := strings.IndexByte(rest, '_'); i >= 0 {
			return rest[:i]
		}
		return rest
	}
	return base
}

// codexThreadTitles reads the names the Codex app gave its conversations,
// which it keeps in session_index.jsonl beside the rollouts.
func codexThreadTitles() map[string]string {
	out := map[string]string{}
	data := readFileString(homePath(".codex", "session_index.jsonl"))
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec struct {
			ID   string `json:"id"`
			Name string `json:"thread_name"`
		}
		if json.Unmarshal([]byte(line), &rec) == nil && rec.ID != "" && rec.Name != "" {
			out[rec.ID] = rec.Name
		}
	}
	return out
}

// listCodex groups a thread's rollout files into one session, as the Codex
// app does, so a conversation continued or reverted into another rollout
// reads as one history rather than several.
func listCodex(root string) ([]sessionRef, error) {
	type group struct {
		paths []string
		mod   time.Time
		size  int64
		sig   strings.Builder
	}
	titles := codexThreadTitles()
	groups := map[string]*group{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasPrefix(name, "rollout-") {
			return nil
		}
		if !strings.HasSuffix(name, ".jsonl") && !strings.HasSuffix(name, ".jsonl.zst") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		tid := codexThreadID(path)
		g := groups[tid]
		if g == nil {
			g = &group{}
			groups[tid] = g
		}
		g.paths = append(g.paths, path)
		if info.ModTime().After(g.mod) {
			g.mod = info.ModTime()
		}
		g.size += info.Size()
		g.sig.WriteString(path)
		g.sig.WriteByte(':')
		g.sig.WriteString(sigOf(info))
		g.sig.WriteByte(';')
		return nil
	})
	if err != nil {
		return nil, err
	}
	refs := make([]sessionRef, 0, len(groups))
	for tid, g := range groups {
		sort.Slice(g.paths, func(i, j int) bool {
			mi, errI := os.Stat(g.paths[i])
			mj, errJ := os.Stat(g.paths[j])
			if errI != nil || errJ != nil {
				return g.paths[i] < g.paths[j]
			}
			return mi.ModTime().Before(mj.ModTime())
		})
		refs = append(refs, sessionRef{
			Key:       tid,
			Path:      g.paths[len(g.paths)-1],
			Paths:     append([]string(nil), g.paths...),
			TitleHint: titles[tid],
			Size:      g.size,
			Mod:       g.mod,
			Sig:       "v2:" + g.sig.String(),
		})
	}
	return refs, nil
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// listJSONTree walks a directory for session files directly inside it.
func listJSONTree(pattern string) func(root string) ([]sessionRef, error) {
	return func(root string) ([]sessionRef, error) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, err
		}
		var refs []sessionRef
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			match, _ := filepath.Match(pattern, e.Name())
			if !match {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			path := filepath.Join(root, e.Name())
			refs = append(refs, sessionRef{
				Key:  path,
				Path: path,
				Size: info.Size(),
				Mod:  info.ModTime(),
				Sig:  sigOf(info),
			})
		}
		return refs, nil
	}
}

// listGemini finds the chat recordings of the Gemini CLI, which live under
// a temporary project directory.
func listGemini(root string) ([]sessionRef, error) {
	var refs []sessionRef
	projects, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, project := range projects {
		if !project.IsDir() {
			continue
		}
		dir := filepath.Join(root, project.Name())
		cwd := strings.TrimSpace(readFileString(filepath.Join(dir, ".project_root")))
		chats, err := os.ReadDir(filepath.Join(dir, "chats"))
		if err != nil {
			continue
		}
		for _, chat := range chats {
			if chat.IsDir() || !strings.HasSuffix(chat.Name(), ".jsonl") {
				continue
			}
			info, err := chat.Info()
			if err != nil {
				continue
			}
			path := filepath.Join(dir, "chats", chat.Name())
			refs = append(refs, sessionRef{
				Key:     chat.Name() + ":" + path,
				Path:    path,
				CwdHint: cwd,
				Size:    info.Size(),
				Mod:     info.ModTime(),
				Sig:     sigOf(info),
			})
		}
	}
	return refs, nil
}

// listCursor finds Cursor's agent transcripts.
func listCursor(root string) ([]sessionRef, error) {
	var refs []sessionRef
	projects, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, project := range projects {
		if !project.IsDir() {
			continue
		}
		slug := project.Name()
		transcripts := filepath.Join(root, slug, "agent-transcripts")
		entries, err := os.ReadDir(transcripts)
		if err != nil {
			continue
		}
		cwd := decodeProjectSlug(slug)
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			file := filepath.Join(transcripts, e.Name(), e.Name()+".jsonl")
			info, err := os.Stat(file)
			if err != nil {
				continue
			}
			refs = append(refs, sessionRef{
				Key:     file,
				Path:    file,
				CwdHint: cwd,
				Size:    info.Size(),
				Mod:     info.ModTime(),
				Sig:     sigOf(info),
			})
		}
	}
	return refs, nil
}

// decodeProjectSlug turns Cursor's project directory name into a path. A
// dash may be a separator or part of a directory's name, so try the splits
// fewest first and keep the first that exists; fall back to splitting all.
func decodeProjectSlug(slug string) string {
	parts := strings.Split(slug, "-")
	if len(parts) > 1 && pathExists("/"+strings.Join(parts, "/")) == false {
		// Try the other splits, preferring those with fewer separators.
		for seps := 1; seps < len(parts); seps++ {
			if path, ok := slugSplit(parts, seps, 0, "", 0); ok {
				return path
			}
		}
	}
	s := "/" + strings.Join(parts, "/")
	return s
}

// slugSplit joins parts into a path with exactly n separators, recursing
// over the places for them, and reports whether the path exists.
func slugSplit(parts []string, n, i int, prefix string, used int) (string, bool) {
	if i == len(parts) {
		if used != n {
			return "", false
		}
		path := "/" + prefix
		if pathExists(path) {
			return path, true
		}
		return "", false
	}
	for j := i + 1; j <= len(parts); j++ {
		segment := strings.Join(parts[i:j], "-")
		next := segment
		if prefix != "" {
			next = prefix + "/" + segment
		}
		added := 0
		if prefix != "" {
			added = 1
		}
		if used+added > n {
			break
		}
		if path, ok := slugSplit(parts, n, j, next, used+added); ok {
			return path, true
		}
	}
	return "", false
}

func readFileString(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func sortRefs(refs []sessionRef) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Mod.Equal(refs[j].Mod) {
			return refs[i].Key < refs[j].Key
		}
		return refs[i].Mod.After(refs[j].Mod)
	})
}
