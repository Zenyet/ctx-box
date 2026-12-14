package main

import (
	"encoding/json"
	"strings"
)

type cursorEnvelope struct {
	Role    string `json:"role"`
	Message struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

// parseCursor reads a Cursor agent transcript. Its records carry no
// timestamps, so the file's modified time dates the session.
func parseCursor(ref sessionRef, detail bool) (parsed, error) {
	var (
		out            parsed
		events         []Event
		firstAssistant string
	)
	out.Session.Cwd = ref.CwdHint
	out.Session.Start = ref.Mod
	out.Session.End = ref.Mod
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	err := eachLine(ref.Path, func(line []byte) bool {
		var env cursorEnvelope
		if !decodeLine(line, &env) {
			return true
		}
		for _, item := range env.Message.Content {
			switch item.Type {
			case "text":
				text := item.Text
				if strings.TrimSpace(text) == "" {
					continue
				}
				if env.Role == "user" {
					text = cleanPrompt(text)
					if text == "" {
						return true
					}
					out.Prompts = append(out.Prompts, text)
					if detail {
						add(Event{Kind: KindPrompt, At: ref.Mod, Text: truncateRunes(text, 20000)})
					}
				} else {
					if firstAssistant == "" {
						firstAssistant = text
					}
					if detail {
						add(Event{Kind: KindAssistant, At: ref.Mod, Text: truncateRunes(text, 20000)})
					}
				}
			case "tool_use":
				out.Session.Tools++
				if !detail {
					continue
				}
				add(Event{
					Kind:    KindTool,
					At:      ref.Mod,
					Tool:    item.Name,
					Input:   prettyValue(item.Input, 8000),
					Summary: summarizeInput(item.Name, nil, string(item.Input)),
				})
			}
		}
		return true
	})
	if err != nil {
		return out, err
	}
	out.Session.Title = sessionTitle("", out.Prompts)
	out.Session.Prompts = len(out.Prompts)
	out.Session.Steps = len(events)
	out.Session.Preview = truncateRunes(oneLine(firstAssistant), 200)
	if detail {
		out.Events = events
	}
	return out, nil
}
