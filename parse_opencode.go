package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func openCodeRoots() []string {
	var roots []string
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		roots = append(roots, filepath.Join(xdg, "opencode", "storage"))
	}
	roots = append(roots,
		homePath(".local", "share", "opencode", "storage"),
		homePath("Library", "Application Support", "opencode", "storage"),
	)
	return roots
}

// listOpenCode finds OpenCode's sessions, each a JSON file under a project.
func listOpenCode(root string) ([]sessionRef, error) {
	var refs []sessionRef
	projects, err := os.ReadDir(filepath.Join(root, "session"))
	if err != nil {
		return nil, err
	}
	for _, project := range projects {
		if !project.IsDir() {
			continue
		}
		dir := filepath.Join(root, "session", project.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			path := filepath.Join(dir, e.Name())
			id := strings.TrimSuffix(e.Name(), ".json")
			msgDir := filepath.Join(root, "message", id)
			msgMod := time.Time{}
			msgCount := 0
			if entries, err := os.ReadDir(msgDir); err == nil {
				msgCount = len(entries)
				for _, me := range entries {
					if mi, err := me.Info(); err == nil && mi.ModTime().After(msgMod) {
						msgMod = mi.ModTime()
					}
				}
			}
			refs = append(refs, sessionRef{
				Key:  id,
				Path: path,
				Size: info.Size(),
				Mod:  info.ModTime(),
				Sig:  sigOf(info) + ":" + itoa(int64(msgCount)) + ":" + msgMod.UTC().Format(time.RFC3339Nano),
			})
		}
	}
	return refs, nil
}

type openCodeSession struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Directory string `json:"directory"`
	ParentID  string `json:"parentID"`
	Time      struct {
		Created int64 `json:"created"`
		Updated int64 `json:"updated"`
	} `json:"time"`
	MigrationSource string   `json:"migrationSource"`
	MigrationModels []string `json:"migrationModels"`
}

type openCodeMessage struct {
	ID         string `json:"id"`
	Role       string `json:"role"`
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
	Time       struct {
		Created int64 `json:"created"`
	} `json:"time"`
}

type openCodePart struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Text  string `json:"text"`
	Tool  string `json:"tool"`
	State struct {
		Status string          `json:"status"`
		Input  json.RawMessage `json:"input"`
		Output json.RawMessage `json:"output"`
		Title  string          `json:"title"`
		Error  string          `json:"error"`
	} `json:"state"`
}

// parseOpenCode reads a session and its messages and parts.
func parseOpenCode(ref sessionRef, detail bool) (parsed, error) {
	var out parsed
	var model string
	var models []string
	var migratedModels []string
	root := openCodeStorageRoot(ref.Path)
	var session openCodeSession
	if err := json.Unmarshal([]byte(readFileString(ref.Path)), &session); err != nil {
		return out, err
	}
	out.Session.Title = strings.TrimSpace(session.Title)
	out.Session.Cwd = session.Directory
	if session.MigrationSource != "" {
		out.Session.MigratedFrom = session.MigrationSource
	}
	if len(session.MigrationModels) > 0 {
		migratedModels = session.MigrationModels
	}
	out.Session.Start = time.UnixMilli(session.Time.Created)
	out.Session.End = time.UnixMilli(session.Time.Updated)

	msgDir := filepath.Join(root, "message", session.ID)
	entries, err := os.ReadDir(msgDir)
	if err != nil {
		return out, nil
	}
	var messages []openCodeMessage
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var m openCodeMessage
		if json.Unmarshal([]byte(readFileString(filepath.Join(msgDir, e.Name()))), &m) == nil {
			messages = append(messages, m)
		}
	}
	sort.Slice(messages, func(i, j int) bool {
		if messages[i].Time.Created == messages[j].Time.Created {
			return messages[i].ID < messages[j].ID
		}
		return messages[i].Time.Created < messages[j].Time.Created
	})

	var events []Event
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	for _, m := range messages {
		if m.ModelID != "" {
			model = m.ModelID
			if m.ProviderID != "" {
				model = m.ProviderID + "/" + m.ModelID
			}
			models = addModel(models, model)
		}
		at := time.UnixMilli(m.Time.Created)
		parts := readOpenCodeParts(root, m.ID)
		var texts []string
		for _, p := range parts {
			switch p.Type {
			case "text":
				if strings.TrimSpace(p.Text) == "" {
					continue
				}
				if m.Role == "user" {
					texts = append(texts, p.Text)
				} else {
					if detail {
						add(Event{Kind: KindAssistant, At: at, Text: truncateRunes(p.Text, 20000)})
					}
					if out.Session.Preview == "" {
						out.Session.Preview = truncateRunes(oneLine(p.Text), 200)
					}
				}
			case "reasoning":
				if detail && strings.TrimSpace(p.Text) != "" {
					add(Event{Kind: KindThinking, At: at, Text: truncateRunes(p.Text, 8000)})
				}
			case "tool":
				out.Session.Tools++
				if !detail {
					continue
				}
				status := p.State.Status
				switch status {
				case "completed":
					status = "ok"
				case "error":
					status = "error"
				case "":
					status = "running"
				}
				summary := p.State.Title
				if summary == "" {
					summary = summarizeInput(p.Tool, nil, string(p.State.Input))
				}
				output := prettyValue(p.State.Output, 16000)
				if output == "" && p.State.Error != "" {
					output = truncateRunes(p.State.Error, 16000)
				}
				add(Event{
					Kind:    KindTool,
					At:      at,
					Tool:    p.Tool,
					Input:   prettyValue(p.State.Input, 8000),
					Output:  output,
					Summary: truncateRunes(oneLine(summary), 140),
					Status:  status,
				})
			}
		}
		if m.Role == "user" && len(texts) > 0 {
			text := cleanPrompt(strings.Join(texts, "\n\n"))
			if text != "" {
				out.Prompts = append(out.Prompts, text)
				if detail {
					add(Event{Kind: KindPrompt, At: at, Text: truncateRunes(text, 20000)})
				}
			}
		}
	}
	if out.Session.Title == "" {
		out.Session.Title = sessionTitle("", out.Prompts)
	}
	out.Session.Model = model
	out.Session.Models = models
	if len(migratedModels) > 0 {
		out.Session.Models = migratedModels
	}
	out.Session.Prompts = len(out.Prompts)
	out.Session.Steps = len(events)
	if detail {
		out.Events = events
	}
	return out, nil
}

func openCodeStorageRoot(sessionPath string) string {
	return filepath.Dir(filepath.Dir(filepath.Dir(sessionPath)))
}

func readOpenCodeParts(root, messageID string) []openCodePart {
	dir := filepath.Join(root, "part", messageID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var parts []openCodePart
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var p openCodePart
		if json.Unmarshal([]byte(readFileString(filepath.Join(dir, e.Name()))), &p) == nil {
			parts = append(parts, p)
		}
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].ID < parts[j].ID })
	return parts
}

// openCodeSessionFiles lists every path that belongs to one OpenCode
// session: its session JSON, its message directory and each message's part
// directory, so Delete can trash the whole session.
func openCodeSessionFiles(sessionPath string) []string {
	root := openCodeStorageRoot(sessionPath)
	id := strings.TrimSuffix(filepath.Base(sessionPath), filepath.Ext(sessionPath))
	files := []string{sessionPath, filepath.Join(root, "message", id)}
	if entries, err := os.ReadDir(filepath.Join(root, "message", id)); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			mid := strings.TrimSuffix(e.Name(), ".json")
			files = append(files, filepath.Join(root, "part", mid))
		}
	}
	return files
}
