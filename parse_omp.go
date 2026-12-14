package main

import (
	"encoding/json"
	"strings"
	"time"
)

type ompEnvelope struct {
	Type            string   `json:"type"`
	Timestamp       string   `json:"timestamp"`
	ID              string   `json:"id"`
	Cwd             string   `json:"cwd"`
	Title           string   `json:"title"`
	Model           string   `json:"model"`
	MigrationSource string   `json:"migrationSource"`
	MigrationModels []string `json:"migrationModels"`
	Usage           struct {
		Input      int64 `json:"input"`
		Output     int64 `json:"output"`
		CacheRead  int64 `json:"cacheRead"`
		CacheWrite int64 `json:"cacheWrite"`
	} `json:"usage"`
	Message struct {
		Role       string `json:"role"`
		ToolCallID string `json:"toolCallId"`
		ToolName   string `json:"toolName"`
		Content    []struct {
			Type      string          `json:"type"`
			Text      string          `json:"text"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
			Intent    string          `json:"intent"`
		} `json:"content"`
	} `json:"message"`
}

// parseOMP reads an OMP session: a title, session metadata, then messages
// and model usage records.
func parseOMP(ref sessionRef, detail bool) (parsed, error) {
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
		var env ompEnvelope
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
		switch env.Type {
		case "title":
			if strings.TrimSpace(env.Title) != "" {
				title = env.Title
			}
			if env.MigrationSource != "" {
				out.Session.MigratedFrom = env.MigrationSource
			}
			if len(env.MigrationModels) > 0 {
				migratedModels = env.MigrationModels
			}
		case "session":
			if env.Cwd != "" {
				out.Session.Cwd = env.Cwd
			}
		case "model_change":
			if env.Model != "" {
				model = env.Model
				models = addModel(models, env.Model)
			}
		case "model_usage":
			if env.Model != "" {
				model = env.Model
				models = addModel(models, env.Model)
			}
			tokensIn += env.Usage.Input + env.Usage.CacheRead + env.Usage.CacheWrite
			tokensOut += env.Usage.Output
		case "message":
			msg := env.Message
			switch msg.Role {
			case "user":
				var parts []string
				for _, c := range msg.Content {
					if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
						parts = append(parts, c.Text)
					}
				}
				text := cleanPrompt(strings.Join(parts, "\n\n"))
				if text == "" {
					return true
				}
				out.Prompts = append(out.Prompts, text)
				if detail {
					add(Event{Kind: KindPrompt, At: at, Text: truncateRunes(text, 20000)})
				}
			case "assistant":
				for _, c := range msg.Content {
					switch c.Type {
					case "thinking":
						if detail && strings.TrimSpace(c.Text) != "" {
							add(Event{Kind: KindThinking, At: at, Text: truncateRunes(c.Text, 8000)})
						}
					case "text":
						if strings.TrimSpace(c.Text) == "" {
							continue
						}
						if firstAssistant == "" {
							firstAssistant = c.Text
						}
						if detail {
							add(Event{Kind: KindAssistant, At: at, Text: truncateRunes(c.Text, 20000)})
						}
					case "toolCall":
						out.Session.Tools++
						if !detail {
							continue
						}
						summary := c.Intent
						if summary == "" {
							summary = summarizeInput(c.Name, nil, string(c.Arguments))
						}
						idx := len(events)
						pending[c.ID] = idx
						add(Event{
							Kind:    KindTool,
							At:      at,
							Tool:    c.Name,
							Input:   prettyValue(c.Arguments, 8000),
							Summary: truncateRunes(oneLine(summary), 140),
							Status:  "running",
						})
					}
				}
			case "toolResult":
				var parts []string
				for _, c := range msg.Content {
					if strings.TrimSpace(c.Text) != "" {
						parts = append(parts, c.Text)
					}
				}
				output := truncateRunes(strings.Join(parts, "\n"), 16000)
				if idx, ok := pending[msg.ToolCallID]; ok {
					events[idx].Output = output
					events[idx].Status = "ok"
					delete(pending, msg.ToolCallID)
				} else if detail && strings.TrimSpace(output) != "" {
					add(Event{Kind: KindResult, At: at, Output: output, Status: "ok"})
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
