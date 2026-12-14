package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// clineRoots lists the tasks directories of Cline, Roo Code and Kilo Code
// across the editors that host them.
func clineRoots() []string {
	bases := []string{
		homePath("Library", "Application Support", "Code", "User", "globalStorage"),
		homePath("Library", "Application Support", "Cursor", "User", "globalStorage"),
		homePath("Library", "Application Support", "Windsurf", "User", "globalStorage"),
		homePath("Library", "Application Support", "VSCodium", "User", "globalStorage"),
		homePath(".config", "Code", "User", "globalStorage"),
		homePath(".config", "Cursor", "User", "globalStorage"),
		homePath(".config", "VSCodium", "User", "globalStorage"),
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		bases = append(bases, filepath.Join(appData, "Code", "User", "globalStorage"))
	}
	extensions := []string{
		"saoudrizwan.claude-dev",
		"rooveterinaryinc.roo-cline",
		"kilocode.kilo-code",
	}
	var roots []string
	for _, base := range bases {
		for _, ext := range extensions {
			tasks := filepath.Join(base, ext, "tasks")
			if pathExists(tasks) {
				roots = append(roots, tasks)
			}
		}
	}
	return roots
}

// listCline finds the tasks saved by Cline and its forks.
func listCline(root string) ([]sessionRef, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var refs []sessionRef
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		file := filepath.Join(dir, "api_conversation_history.json")
		info, err := os.Stat(file)
		if err != nil {
			continue
		}
		sig := sigOf(info)
		mod := info.ModTime()
		uiInfo, uiErr := os.Stat(filepath.Join(dir, "ui_messages.json"))
		if uiErr == nil {
			sig += ":" + sigOf(uiInfo)
			if uiInfo.ModTime().After(mod) {
				mod = uiInfo.ModTime()
			}
		}
		refs = append(refs, sessionRef{
			Key:  dir,
			Path: file,
			Size: info.Size(),
			Mod:  mod,
			Sig:  sig,
		})
	}
	return refs, nil
}

type clineMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type clineContent struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// parseCline reads a task's conversation: Anthropic-style messages with
// tool calls and results.
func parseCline(ref sessionRef, detail bool) (parsed, error) {
	var out parsed
	start, end := clineTimes(filepath.Dir(ref.Path), ref.Mod)
	out.Session.Start = start
	out.Session.End = end
	var (
		events      []Event
		pending     = map[string]int{}
		firstAssist string
	)
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	var messages []clineMessage
	if err := json.Unmarshal([]byte(readFileString(ref.Path)), &messages); err != nil {
		return out, err
	}
	for _, m := range messages {
		var items []clineContent
		if len(m.Content) > 0 && m.Content[0] == '[' {
			_ = json.Unmarshal(m.Content, &items)
		} else {
			var text string
			if json.Unmarshal(m.Content, &text) == nil {
				items = []clineContent{{Type: "text", Text: text}}
			}
		}
		switch m.Role {
		case "user":
			for _, item := range items {
				switch item.Type {
				case "tool_result":
					output := prettyValue(item.Content, 16000)
					if idx, ok := pending[item.ToolUseID]; ok {
						events[idx].Output = output
						events[idx].Status = "ok"
						if item.IsError {
							events[idx].Status = "error"
						}
						delete(pending, item.ToolUseID)
					} else if detail && output != "" {
						add(Event{Kind: KindResult, At: start, Output: output, Status: "ok"})
					}
				case "text":
					text := cleanPrompt(item.Text)
					if text == "" {
						continue
					}
					out.Prompts = append(out.Prompts, text)
					if detail {
						add(Event{Kind: KindPrompt, At: start, Text: truncateRunes(text, 20000)})
					}
				}
			}
		case "assistant":
			for _, item := range items {
				switch item.Type {
				case "text":
					if strings.TrimSpace(item.Text) == "" {
						continue
					}
					if firstAssist == "" {
						firstAssist = item.Text
					}
					if detail {
						add(Event{Kind: KindAssistant, At: start, Text: truncateRunes(item.Text, 20000)})
					}
				case "tool_use":
					out.Session.Tools++
					if !detail {
						continue
					}
					pending[item.ToolUseID] = len(events)
					add(Event{
						Kind:    KindTool,
						At:      start,
						Tool:    item.Name,
						Input:   prettyValue(item.Input, 8000),
						Summary: summarizeInput(item.Name, nil, string(item.Input)),
						Status:  "running",
					})
				}
			}
		}
	}
	out.Session.Title = sessionTitle("", out.Prompts)
	out.Session.Prompts = len(out.Prompts)
	out.Session.Steps = len(events)
	out.Session.Preview = truncateRunes(oneLine(firstAssist), 200)
	if detail {
		out.Events = events
	}
	return out, nil
}

// clineTimes reads when a task started and ended from its UI messages.
func clineTimes(taskDir string, fallback time.Time) (time.Time, time.Time) {
	var start, end time.Time
	var messages []struct {
		TS int64 `json:"ts"`
	}
	if json.Unmarshal([]byte(readFileString(filepath.Join(taskDir, "ui_messages.json"))), &messages) == nil {
		for _, m := range messages {
			if m.TS <= 0 {
				continue
			}
			at := time.UnixMilli(m.TS)
			if start.IsZero() || at.Before(start) {
				start = at
			}
			if at.After(end) {
				end = at
			}
		}
	}
	if start.IsZero() {
		start = fallback
	}
	if end.IsZero() {
		end = fallback
	}
	return start, end
}
