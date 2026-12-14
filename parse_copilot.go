package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// listCopilot finds GitHub Copilot CLI sessions: one directory with an
// events.jsonl each, or the flat files older builds wrote.
func listCopilot(root string) ([]sessionRef, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var refs []sessionRef
	for _, e := range entries {
		var file string
		if e.IsDir() {
			file = filepath.Join(root, e.Name(), "events.jsonl")
		} else if strings.HasSuffix(e.Name(), ".jsonl") {
			file = filepath.Join(root, e.Name())
		} else {
			continue
		}
		info, err := os.Stat(file)
		if err != nil {
			continue
		}
		refs = append(refs, sessionRef{
			Key:  file,
			Path: file,
			Size: info.Size(),
			Mod:  info.ModTime(),
			Sig:  sigOf(info),
		})
	}
	return refs, nil
}

type copilotEvent struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Data      struct {
		SessionID       string          `json:"sessionId"`
		SelectedModel   string          `json:"selectedModel"`
		Model           string          `json:"model"`
		Content         string          `json:"content"`
		ReasoningText   string          `json:"reasoningText"`
		ToolCallID      string          `json:"toolCallId"`
		ToolName        string          `json:"toolName"`
		Arguments       json.RawMessage `json:"arguments"`
		Success         bool            `json:"success"`
		Error           string          `json:"error"`
		Context         map[string]any  `json:"context"`
		MigrationSource string          `json:"migrationSource"`
		MigrationModels []string        `json:"migrationModels"`
		ToolRequests    []struct {
			ToolCallID string          `json:"toolCallId"`
			Name       string          `json:"name"`
			Arguments  json.RawMessage `json:"arguments"`
		} `json:"toolRequests"`
		Result struct {
			Content json.RawMessage `json:"content"`
			Success bool            `json:"success"`
		} `json:"result"`
	} `json:"data"`
}

// parseCopilot reads a Copilot CLI event log, pairing tool requests and
// executions with their output by tool call ID.
func parseCopilot(ref sessionRef, detail bool) (parsed, error) {
	var (
		out            parsed
		events         []Event
		model          string
		models         []string
		migratedModels []string
		start          time.Time
		end            time.Time
		firstAssistant string
		pending        = map[string]int{}
	)
	out.Session.Cwd = copilotWorkspace(ref.Path)
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	err := eachLine(ref.Path, func(line []byte) bool {
		var env copilotEvent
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
		d := env.Data
		switch env.Type {
		case "session.start":
			if d.SessionID != "" {
				out.Session.Path = ref.Path
			}
			if d.SelectedModel != "" {
				model = d.SelectedModel
				models = addModel(models, d.SelectedModel)
			}
			if d.MigrationSource != "" {
				out.Session.MigratedFrom = d.MigrationSource
			}
			if len(d.MigrationModels) > 0 {
				migratedModels = d.MigrationModels
			}
			if out.Session.Cwd == "" {
				for _, key := range []string{"cwd", "workingDirectory", "working_directory"} {
					if v, ok := d.Context[key].(string); ok && v != "" {
						out.Session.Cwd = v
					}
				}
			}
		case "user.message":
			text := cleanPrompt(d.Content)
			if text == "" {
				return true
			}
			out.Prompts = append(out.Prompts, text)
			if detail {
				add(Event{Kind: KindPrompt, At: at, Text: truncateRunes(text, 20000)})
			}
		case "assistant.message":
			if strings.TrimSpace(d.Content) != "" {
				if firstAssistant == "" {
					firstAssistant = d.Content
				}
				if detail {
					add(Event{Kind: KindAssistant, At: at, Text: truncateRunes(d.Content, 20000)})
				}
			}
			for _, req := range d.ToolRequests {
				out.Session.Tools++
				if !detail {
					continue
				}
				pending[req.ToolCallID] = len(events)
				add(Event{
					Kind:    KindTool,
					At:      at,
					Tool:    req.Name,
					Input:   prettyValue(req.Arguments, 8000),
					Summary: summarizeInput(req.Name, nil, string(req.Arguments)),
					Status:  "running",
				})
			}
		case "assistant.reasoning":
			text := d.Content
			if text == "" {
				text = d.ReasoningText
			}
			if detail && strings.TrimSpace(text) != "" {
				add(Event{Kind: KindThinking, At: at, Text: truncateRunes(text, 8000)})
			}
		case "tool.execution_start":
			if idx, ok := pending[d.ToolCallID]; ok {
				if detail {
					events[idx].Tool = d.ToolName
					events[idx].Input = prettyValue(d.Arguments, 8000)
					events[idx].Summary = summarizeInput(d.ToolName, nil, string(d.Arguments))
				}
				return true
			}
			out.Session.Tools++
			if detail {
				pending[d.ToolCallID] = len(events)
				add(Event{
					Kind:    KindTool,
					At:      at,
					Tool:    d.ToolName,
					Input:   prettyValue(d.Arguments, 8000),
					Summary: summarizeInput(d.ToolName, nil, string(d.Arguments)),
					Status:  "running",
				})
			}
		case "tool.execution_complete":
			output := textOfValue(d.Result.Content)
			if output == "" {
				output = d.Error
			}
			status := "ok"
			if !d.Result.Success && !d.Success {
				status = "error"
			}
			if idx, ok := pending[d.ToolCallID]; ok {
				events[idx].Output = truncateRunes(output, 16000)
				events[idx].Status = status
				delete(pending, d.ToolCallID)
			} else if detail && strings.TrimSpace(output) != "" {
				add(Event{Kind: KindResult, At: at, Output: truncateRunes(output, 16000), Status: status})
			}
		case "session.model_change":
			if d.Model != "" {
				model = d.Model
				models = addModel(models, d.Model)
			}
		case "session.error":
			if detail {
				text := d.Error
				if text == "" {
					text = d.Content
				}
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

// copilotWorkspace reads the working directory beside a session's events.
func copilotWorkspace(eventsPath string) string {
	data := readFileString(filepath.Join(filepath.Dir(eventsPath), "workspace.yaml"))
	for _, line := range strings.Split(data, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "cwd:") {
			return strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "cwd:")), `"'`)
		}
	}
	return ""
}
