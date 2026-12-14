package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type codexEnvelope struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type codexPayload struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Role      string          `json:"role"`
	Model     string          `json:"model"`
	Cwd       string          `json:"cwd"`
	Title     string          `json:"title"`
	Name      string          `json:"name"`
	CallID    string          `json:"call_id"`
	Input     json.RawMessage `json:"input"`
	Arguments json.RawMessage `json:"arguments"`
	Output    json.RawMessage `json:"output"`
	Content   []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Summary []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"summary"`
	Info struct {
		TotalTokenUsage struct {
			InputTokens  int64 `json:"input_tokens"`
			OutputTokens int64 `json:"output_tokens"`
		} `json:"total_token_usage"`
	} `json:"info"`
	MigrationSource       string   `json:"migrationSource"`
	MigrationSourceLegacy string   `json:"migration_source"`
	MigrationModels       []string `json:"migrationModels"`
}

func textOfValue(v json.RawMessage) string {
	if len(v) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	var items []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(v, &items) == nil {
		var parts []string
		for _, it := range items {
			if it.Text != "" {
				parts = append(parts, it.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// parseCodex reads one conversation: the Codex app writes a thread across
// several rollout files that share its thread ID, so they are read in time
// order and merged into one history.
func parseCodex(ref sessionRef, detail bool) (parsed, error) {
	paths := ref.Paths
	if len(paths) == 0 {
		paths = []string{ref.Path}
	}
	if len(paths) == 1 {
		out, err := parseCodexFile(ref, detail)
		if err == nil {
			out.Session.Paths = append([]string(nil), paths...)
			if ref.TitleHint != "" {
				out.Session.Title = ref.TitleHint
			}
		}
		return out, err
	}
	var merged parsed
	var events []Event
	seen := map[string]bool{}
	var start, end time.Time
	for _, p := range paths {
		sub, err := parseCodexFile(sessionRef{Kind: ref.Kind, Path: p, Key: ref.Key, CwdHint: ref.CwdHint}, detail)
		if err != nil {
			continue
		}
		merged.Prompts = append(merged.Prompts, sub.Prompts...)
		for _, m := range sub.Session.Models {
			merged.Session.Models = addModel(merged.Session.Models, m)
		}
		merged.Session.Prompts += sub.Session.Prompts
		merged.Session.Tools += sub.Session.Tools
		merged.Session.TokensIn += sub.Session.TokensIn
		merged.Session.TokensOut += sub.Session.TokensOut
		if merged.Session.Title == "" {
			merged.Session.Title = sub.Session.Title
		}
		if merged.Session.Preview == "" {
			merged.Session.Preview = sub.Session.Preview
		}
		if merged.Session.Model == "" {
			merged.Session.Model = sub.Session.Model
		}
		if merged.Session.Cwd == "" {
			merged.Session.Cwd = sub.Session.Cwd
		}
		if merged.Session.MigratedFrom == "" {
			merged.Session.MigratedFrom = sub.Session.MigratedFrom
		}
		if start.IsZero() || (!sub.Session.Start.IsZero() && sub.Session.Start.Before(start)) {
			start = sub.Session.Start
		}
		if sub.Session.End.After(end) {
			end = sub.Session.End
		}
		for _, e := range sub.Events {
			k := eventDedupKey(e)
			if seen[k] {
				continue
			}
			seen[k] = true
			events = append(events, e)
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })
	for i := range events {
		events[i].Seq = i
	}
	merged.Session.Start = start
	merged.Session.End = end
	merged.Session.Steps = len(events)
	merged.Session.Paths = append([]string(nil), paths...)
	if ref.TitleHint != "" {
		merged.Session.Title = ref.TitleHint
	}
	merged.Events = events
	return merged, nil
}

func eventDedupKey(e Event) string {
	return e.Kind + "\x00" + fmt.Sprint(e.At.UnixNano()) + "\x00" + e.Text + "\x00" +
		e.Tool + "\x00" + e.Summary + "\x00" + e.Input + "\x00" + e.Output
}

// parseCodex reads a Codex rollout: session metadata, response items and
// token usage records.
func parseCodexFile(ref sessionRef, detail bool) (parsed, error) {
	var (
		out            parsed
		events         []Event
		title          string
		model          string
		models         []string
		migratedModels []string
		start          time.Time
		end            time.Time
		tokensIn       int64
		tokensOut      int64
		firstAssistant string
		pending        = map[string]int{}
	)
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	err := eachLine(ref.Path, func(line []byte) bool {
		var env codexEnvelope
		if !decodeLine(line, &env) {
			return true
		}
		at := parseTimestamp(env.Timestamp)
		if !at.IsZero() {
			if start.IsZero() {
				start = at
			}
			end = at
		}
		var p codexPayload
		_ = json.Unmarshal(env.Payload, &p)
		if p.Model != "" {
			model = p.Model
			models = addModel(models, p.Model)
		}
		switch env.Type {
		case "session_meta":
			if p.Cwd != "" {
				out.Session.Cwd = p.Cwd
			}
			if p.Title != "" {
				title = p.Title
			}
			src := p.MigrationSource
			if src == "" {
				src = p.MigrationSourceLegacy
			}
			if src != "" {
				out.Session.MigratedFrom = src
			}
			if len(p.MigrationModels) > 0 {
				migratedModels = p.MigrationModels
			}
		case "turn_context":
			if p.Cwd != "" {
				out.Session.Cwd = p.Cwd
			}
		case "compacted":
			if detail {
				add(Event{Kind: KindSystem, At: at, Text: "Context compacted"})
			}
		case "event_msg":
			if p.Type == "token_count" {
				if p.Info.TotalTokenUsage.InputTokens > 0 {
					tokensIn = p.Info.TotalTokenUsage.InputTokens
				}
				if p.Info.TotalTokenUsage.OutputTokens > 0 {
					tokensOut = p.Info.TotalTokenUsage.OutputTokens
				}
			}
		case "response_item":
			switch p.Type {
			case "message":
				if p.Role == "developer" || p.Role == "system" {
					return true
				}
				var parts []string
				for _, c := range p.Content {
					if strings.TrimSpace(c.Text) != "" {
						parts = append(parts, c.Text)
					}
				}
				text := strings.Join(parts, "\n\n")
				if p.Role == "user" {
					text = cleanPrompt(text)
					if text == "" {
						return true
					}
					out.Prompts = append(out.Prompts, text)
					if detail {
						add(Event{Kind: KindPrompt, At: at, Text: truncateRunes(text, 20000)})
					}
				} else if p.Role == "assistant" {
					if strings.TrimSpace(text) == "" {
						return true
					}
					if firstAssistant == "" {
						firstAssistant = text
					}
					if detail {
						add(Event{Kind: KindAssistant, At: at, Text: truncateRunes(text, 20000)})
					}
				}
			case "reasoning":
				var parts []string
				for _, s := range p.Summary {
					if strings.TrimSpace(s.Text) != "" {
						parts = append(parts, s.Text)
					}
				}
				if detail && len(parts) > 0 {
					add(Event{Kind: KindThinking, At: at, Text: truncateRunes(strings.Join(parts, "\n\n"), 8000)})
				}
			case "custom_tool_call", "function_call", "local_shell_call":
				out.Session.Tools++
				if !detail {
					return true
				}
				input := p.Input
				if len(input) == 0 {
					input = p.Arguments
				}
				ev := Event{
					Kind:    KindTool,
					At:      at,
					Tool:    p.Name,
					Input:   prettyValue(input, 8000),
					Summary: summarizeInput(p.Name, nil, string(input)),
					Status:  "running",
				}
				if ev.Tool == "" {
					ev.Tool = p.Type
				}
				pending[p.CallID] = len(events)
				add(ev)
			case "custom_tool_call_output", "function_call_output":
				output := textOfValue(p.Output)
				if idx, ok := pending[p.CallID]; ok {
					events[idx].Output = truncateRunes(output, 16000)
					events[idx].Status = "ok"
					delete(pending, p.CallID)
				} else if detail && strings.TrimSpace(output) != "" {
					add(Event{Kind: KindResult, At: at, Output: truncateRunes(output, 16000), Status: "ok"})
				}
			}
		}
		return true
	})
	if err != nil {
		return out, err
	}
	out.Session.Title = sessionTitle(title, out.Prompts)
	out.Session.Model = model
	out.Session.Models = models
	if len(migratedModels) > 0 {
		out.Session.Models = migratedModels
	}
	out.Session.Start = start
	out.Session.End = end
	out.Session.Prompts = len(out.Prompts)
	out.Session.Steps = len(events)
	out.Session.TokensIn = tokensIn
	out.Session.TokensOut = tokensOut
	out.Session.Preview = truncateRunes(oneLine(firstAssistant), 200)
	if detail {
		out.Events = events
	}
	return out, nil
}
