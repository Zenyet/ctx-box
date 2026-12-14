package main

import (
	"encoding/json"
	"strings"
	"time"
)

type geminiEnvelope struct {
	SessionID   string `json:"sessionId"`
	StartTime   string `json:"startTime"`
	LastUpdated string `json:"lastUpdated"`
	ID          string `json:"id"`
	Timestamp   string `json:"timestamp"`
	Type        string `json:"type"`
	Model       string `json:"model"`
	Content     []struct {
		Text             string          `json:"text"`
		FunctionCall     json.RawMessage `json:"functionCall"`
		FunctionResponse json.RawMessage `json:"functionResponse"`
	} `json:"content"`
	ToolCalls []struct {
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Args      json.RawMessage `json:"args"`
		Result    json.RawMessage `json:"result"`
		Status    string          `json:"status"`
		Timestamp string          `json:"timestamp"`
	} `json:"toolCalls"`
	MigrationSource string   `json:"migrationSource"`
	MigrationModels []string `json:"migrationModels"`
}

// parseGemini reads a Gemini CLI chat recording: a header, then messages
// with text and tool calls.
func parseGemini(ref sessionRef, detail bool) (parsed, error) {
	var (
		out            parsed
		events         []Event
		start          time.Time
		end            time.Time
		model          string
		models         []string
		migratedModels []string
		firstAssistant string
	)
	out.Session.Cwd = ref.CwdHint
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	err := eachLine(ref.Path, func(line []byte) bool {
		var env geminiEnvelope
		if !decodeLine(line, &env) {
			return true
		}
		if env.Type == "" {
			// The session header.
			if start.IsZero() {
				start = parseTimestamp(env.StartTime)
			}
			if env.LastUpdated != "" {
				end = parseTimestamp(env.LastUpdated)
			}
			if env.MigrationSource != "" {
				out.Session.MigratedFrom = env.MigrationSource
			}
			if len(env.MigrationModels) > 0 {
				migratedModels = env.MigrationModels
			}
			return true
		}
		at := parseTimestamp(env.Timestamp)
		if !at.IsZero() {
			if start.IsZero() {
				start = at
			}
			end = at
		}
		if env.Model != "" {
			model = env.Model
			models = addModel(models, env.Model)
		}
		var texts []string
		for _, c := range env.Content {
			if strings.TrimSpace(c.Text) != "" {
				texts = append(texts, c.Text)
			}
		}
		text := strings.Join(texts, "\n\n")
		switch env.Type {
		case "user":
			text = cleanPrompt(text)
			if text == "" {
				return true
			}
			out.Prompts = append(out.Prompts, text)
			if detail {
				add(Event{Kind: KindPrompt, At: at, Text: truncateRunes(text, 20000)})
			}
		case "gemini", "model":
			if strings.TrimSpace(text) != "" {
				if firstAssistant == "" {
					firstAssistant = text
				}
				if detail {
					add(Event{Kind: KindAssistant, At: at, Text: truncateRunes(text, 20000)})
				}
			}
			for _, call := range env.ToolCalls {
				out.Session.Tools++
				if !detail {
					continue
				}
				status := "ok"
				if strings.Contains(strings.ToLower(call.Status), "error") {
					status = "error"
				}
				ev := Event{
					Kind:    KindTool,
					At:      at,
					Tool:    call.Name,
					Input:   prettyValue(call.Args, 8000),
					Output:  prettyValue(call.Result, 16000),
					Summary: summarizeInput(call.Name, nil, string(call.Args)),
					Status:  status,
				}
				add(ev)
			}
		case "error":
			if detail {
				add(Event{Kind: KindSystem, At: at, Text: truncateRunes(text, 2000), Status: "error"})
			}
		}
		return true
	})
	if err != nil {
		return out, err
	}
	out.Session.Title = sessionTitle("", out.Prompts)
	out.Session.Model = model
	out.Session.Models = models
	if len(migratedModels) > 0 {
		out.Session.Models = migratedModels
	}
	out.Session.Start = start
	out.Session.End = end
	out.Session.Prompts = len(out.Prompts)
	out.Session.Steps = len(events)
	out.Session.Preview = truncateRunes(oneLine(firstAssistant), 200)
	if detail {
		out.Events = events
	}
	return out, nil
}
