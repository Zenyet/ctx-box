package main

import (
	"encoding/json"
	"strings"
)

type continueSession struct {
	SessionID          string `json:"sessionId"`
	Title              string `json:"title"`
	WorkspaceDirectory string `json:"workspaceDirectory"`
	DateCreated        string `json:"dateCreated"`
	DateUpdated        string `json:"dateUpdated"`
	History            []struct {
		Message struct {
			Role      string          `json:"role"`
			Content   json.RawMessage `json:"content"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"toolCalls"`
		} `json:"message"`
	} `json:"history"`
}

// parseContinue reads a Continue extension session.
func parseContinue(ref sessionRef, detail bool) (parsed, error) {
	var out parsed
	var s continueSession
	if err := json.Unmarshal([]byte(readFileString(ref.Path)), &s); err != nil {
		return out, err
	}
	out.Session.Cwd = s.WorkspaceDirectory
	out.Session.Start = parseTimestamp(s.DateCreated)
	out.Session.End = parseTimestamp(s.DateUpdated)
	if out.Session.Start.IsZero() {
		out.Session.Start = ref.Mod
	}
	if out.Session.End.IsZero() {
		out.Session.End = ref.Mod
	}
	var events []Event
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	for _, h := range s.History {
		m := h.Message
		text := textOfContinueContent(m.Content)
		switch m.Role {
		case "user":
			text = cleanPrompt(text)
			if text == "" {
				continue
			}
			out.Prompts = append(out.Prompts, text)
			if detail {
				add(Event{Kind: KindPrompt, At: out.Session.Start, Text: truncateRunes(text, 20000)})
			}
		case "assistant":
			if strings.TrimSpace(text) != "" {
				if detail {
					add(Event{Kind: KindAssistant, At: out.Session.Start, Text: truncateRunes(text, 20000)})
				}
				if out.Session.Preview == "" {
					out.Session.Preview = truncateRunes(oneLine(text), 200)
				}
			}
			for _, call := range m.ToolCalls {
				out.Session.Tools++
				if !detail {
					continue
				}
				add(Event{
					Kind:    KindTool,
					At:      out.Session.Start,
					Tool:    call.Function.Name,
					Input:   prettyValue(call.Function.Arguments, 8000),
					Summary: summarizeInput(call.Function.Name, nil, call.Function.Arguments),
				})
			}
		case "tool":
			if detail && strings.TrimSpace(text) != "" {
				add(Event{Kind: KindResult, At: out.Session.Start, Output: truncateRunes(text, 16000), Status: "ok"})
			}
		}
	}
	out.Session.Title = sessionTitle(s.Title, out.Prompts)
	out.Session.Prompts = len(out.Prompts)
	out.Session.Steps = len(events)
	if detail {
		out.Events = events
	}
	return out, nil
}

// textOfContinueContent reads a message's text, whether the content is a
// string or a list of parts.
func textOfContinueContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var texts []string
		for _, p := range parts {
			if strings.TrimSpace(p.Text) != "" {
				texts = append(texts, p.Text)
			}
		}
		return strings.Join(texts, "\n\n")
	}
	return ""
}
