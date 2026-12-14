package main

import (
	"encoding/json"
	"strings"
	"time"
)

type claudeEnvelope struct {
	Type            string          `json:"type"`
	Subtype         string          `json:"subtype"`
	Timestamp       string          `json:"timestamp"`
	SessionID       string          `json:"sessionId"`
	UUID            string          `json:"uuid"`
	Cwd             string          `json:"cwd"`
	GitBranch       string          `json:"gitBranch"`
	IsSidechain     bool            `json:"isSidechain"`
	IsMeta          bool            `json:"isMeta"`
	CustomTitle     string          `json:"customTitle"`
	Summary         string          `json:"summary"`
	MigrationSource string          `json:"migrationSource"`
	MigrationModels []string        `json:"migrationModels"`
	Message         json.RawMessage `json:"message"`
	ToolUseResult   json.RawMessage `json:"toolUseResult"`
}

type claudeMessage struct {
	Role    string          `json:"role"`
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
	Usage   struct {
		InputTokens              int64 `json:"input_tokens"`
		OutputTokens             int64 `json:"output_tokens"`
		CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	} `json:"usage"`
}

type claudeContent struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// parseClaude reads a Claude Code transcript: JSONL records of user,
// assistant, system and title entries.
func parseClaude(ref sessionRef, detail bool) (parsed, error) {
	var (
		out            parsed
		events         []Event
		title          string
		summary        string
		model          string
		models         []string
		start          time.Time
		end            time.Time
		in, outTokens  int64
		pending        = map[string]int{}
		firstAssistant string
		migratedFrom   string
		migratedModels []string
	)
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	err := eachLine(ref.Path, func(line []byte) bool {
		var env claudeEnvelope
		if !decodeLine(line, &env) {
			return true
		}
		switch env.Type {
		case "custom-title":
			if strings.TrimSpace(env.CustomTitle) != "" {
				title = env.CustomTitle
			}
			if env.MigrationSource != "" {
				migratedFrom = env.MigrationSource
				migratedModels = env.MigrationModels
			}
		case "summary":
			if summary == "" && strings.TrimSpace(env.Summary) != "" {
				summary = env.Summary
			}
		}
		if env.Type != "user" && env.Type != "assistant" && env.Type != "system" {
			return true
		}
		at := parseTimestamp(env.Timestamp)
		if !at.IsZero() {
			if start.IsZero() {
				start = at
			}
			end = at
		}
		if env.Cwd != "" {
			out.Session.Cwd = env.Cwd
		}
		var msg claudeMessage
		_ = json.Unmarshal(env.Message, &msg)
		if msg.Model != "" {
			model = msg.Model
			models = addModel(models, msg.Model)
		}
		if env.Type == "system" {
			if env.Subtype == "compact_boundary" && detail {
				add(Event{Kind: KindSystem, At: at, Text: "Context compacted"})
			}
			return true
		}
		var items []claudeContent
		if len(msg.Content) > 0 && msg.Content[0] == '[' {
			_ = json.Unmarshal(msg.Content, &items)
		} else if len(msg.Content) > 0 {
			var text string
			if json.Unmarshal(msg.Content, &text) == nil {
				items = []claudeContent{{Type: "text", Text: text}}
			}
		}
		sidechain := env.IsSidechain
		switch env.Type {
		case "user":
			for _, item := range items {
				switch item.Type {
				case "tool_result":
					outStr := prettyValue(env.ToolUseResult, 16000)
					if outStr == "" {
						outStr = prettyValue(item.Content, 16000)
					}
					if idx, ok := pending[item.ToolUseID]; ok {
						events[idx].Output = outStr
						events[idx].Status = "ok"
						if item.IsError {
							events[idx].Status = "error"
						}
						delete(pending, item.ToolUseID)
					} else if detail {
						add(Event{Kind: KindResult, At: at, Output: outStr, Status: "ok"})
					}
				case "text":
					if env.IsMeta {
						continue
					}
					text := cleanPrompt(item.Text)
					if text == "" {
						continue
					}
					out.Prompts = append(out.Prompts, text)
					if detail {
						meta := ""
						if sidechain {
							meta = "subagent"
						}
						add(Event{Kind: KindPrompt, At: at, Text: truncateRunes(text, 20000), Meta: meta})
					}
				}
			}
		case "assistant":
			in += msg.Usage.InputTokens + msg.Usage.CacheCreationInputTokens + msg.Usage.CacheReadInputTokens
			outTokens += msg.Usage.OutputTokens
			for _, item := range items {
				switch item.Type {
				case "thinking":
					if !detail {
						continue
					}
					txt := item.Thinking
					if txt == "" {
						txt = item.Text
					}
					if strings.TrimSpace(txt) == "" {
						continue
					}
					add(Event{Kind: KindThinking, At: at, Text: truncateRunes(txt, 8000)})
				case "text":
					if strings.TrimSpace(item.Text) == "" {
						continue
					}
					if firstAssistant == "" {
						firstAssistant = item.Text
					}
					if detail {
						meta := ""
						if sidechain {
							meta = "subagent"
						}
						add(Event{Kind: KindAssistant, At: at, Text: truncateRunes(item.Text, 20000), Meta: meta})
					}
				case "tool_use":
					out.Session.Tools++
					if !detail {
						continue
					}
					ev := Event{
						Kind:    KindTool,
						At:      at,
						Tool:    item.Name,
						Input:   prettyValue(item.Input, 8000),
						Summary: summarizeInput(item.Name, nil, string(item.Input)),
						Status:  "running",
					}
					if sidechain {
						ev.Meta = "subagent"
					}
					pending[item.ID] = len(events)
					add(ev)
				}
			}
		}
		return true
	})
	if err != nil {
		return out, err
	}
	if title == "" {
		title = summary
	}
	out.Session.Title = sessionTitle(title, out.Prompts)
	out.Session.Model = model
	out.Session.Models = models
	if len(migratedModels) > 0 {
		out.Session.Models = migratedModels
	}
	out.Session.MigratedFrom = migratedFrom
	out.Session.Start = start
	out.Session.End = end
	out.Session.Prompts = len(out.Prompts)
	out.Session.Steps = len(events)
	out.Session.TokensIn = in
	out.Session.TokensOut = outTokens
	out.Session.Preview = truncateRunes(oneLine(firstAssistant), 200)
	if detail {
		out.Events = events
	}
	return out, nil
}
