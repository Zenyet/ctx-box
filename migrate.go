package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ctx-box/locales"
)

// migrateTargets are the agents whose native stores ctx-box can write.
// The source is always read, never changed.
var migrateTargets = []string{AgentClaude, AgentCodex, AgentOMP, AgentGemini, AgentCopilot, AgentOpenCode}

func isMigrateTarget(kind string) bool {
	for _, t := range migrateTargets {
		if t == kind {
			return true
		}
	}
	return false
}

// writeMigratedSession writes one session as a new native session in the
// target agent's store and returns its path and native session ID.
func writeMigratedSession(detail SessionDetail, target, model string) (string, string, error) {
	if !isMigrateTarget(target) {
		return "", "", fmt.Errorf(locales.T("%s is not a migration target"), agentName(target))
	}
	if target == detail.Session.Agent {
		return "", "", fmt.Errorf(locales.T("source and target are both %s"), agentName(target))
	}
	if len(detail.Events) == 0 {
		return "", "", errors.New(locales.T("the session has no transcript to migrate"))
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = strings.TrimSpace(detail.Session.Model)
	}
	if model == "" {
		model = defaultMigrateModel(target)
	}
	start := detail.Session.Start
	if start.IsZero() {
		for _, e := range detail.Events {
			if !e.At.IsZero() && (start.IsZero() || e.At.Before(start)) {
				start = e.At
			}
		}
	}
	if start.IsZero() {
		start = time.Now()
	}
	cwd := strings.TrimSpace(detail.Session.Cwd)
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	title := strings.TrimSpace(detail.Session.Title)
	if title == "" {
		var prompts []string
		for _, e := range detail.Events {
			if e.Kind == KindPrompt {
				prompts = append(prompts, e.Text)
			}
		}
		title = sessionTitle("", prompts)
	}
	if title == "" {
		title = "Migrated session"
	}

	for attempt := 0; attempt < 4; attempt++ {
		id := newMigrateID()
		if target == AgentOpenCode {
			path, err := writeOpenCodeSession(detail, id, start, cwd, model, title)
			if err != nil {
				if os.IsExist(err) {
					continue
				}
				return "", "", err
			}
			return path, id, nil
		}
		var path string
		var lines []string
		var err error
		switch target {
		case AgentClaude:
			path, lines, err = buildClaudeSession(detail, id, start, cwd, model, title)
		case AgentCodex:
			path, lines, err = buildCodexSession(detail, id, start, cwd, model, title)
		case AgentOMP:
			path, lines, err = buildOMPSession(detail, id, start, cwd, model, title)
		case AgentGemini:
			path, lines, err = buildGeminiSession(detail, id, start, cwd, model, title)
		case AgentCopilot:
			path, lines, err = buildCopilotSession(detail, id, start, cwd, model, title)
		}
		if err != nil {
			return "", "", err
		}
		if err := writeSessionFile(path, lines); err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", "", err
		}
		return path, id, nil
	}
	return "", "", errors.New(locales.T("could not allocate a unique destination file"))
}

func writeSessionFile(path string, lines []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, line := range lines {
		if _, err := f.WriteString(line + "\n"); err != nil {
			return err
		}
	}
	return f.Sync()
}

func defaultMigrateModel(target string) string {
	switch target {
	case AgentClaude:
		return "claude-sonnet-4-5"
	case AgentCodex:
		return "gpt-5-codex"
	case AgentOMP:
		return "default"
	case AgentGemini:
		return "gemini-2.5-pro"
	case AgentCopilot:
		return "gpt-5"
	case AgentOpenCode:
		return "openai/gpt-5"
	}
	return "default"
}

func migrateTargetRoot(target string) string {
	switch target {
	case AgentClaude:
		return homePath(".claude", "projects")
	case AgentCodex:
		return homePath(".codex", "sessions")
	case AgentOMP:
		return homePath(".omp", "agent", "sessions")
	case AgentGemini:
		return homePath(".gemini", "tmp")
	case AgentCopilot:
		return homePath(".copilot", "session-state")
	case AgentOpenCode:
		return openCodeMigrateRoot()
	}
	return ""
}

func shortHome(path string) string {
	home, err := os.UserHomeDir()
	if err == nil && home != "" && strings.HasPrefix(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

func newMigrateID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func eventAt(e Event, fallback time.Time, i int) time.Time {
	if !e.At.IsZero() {
		return e.At
	}
	return fallback.Add(time.Duration(i) * time.Second)
}

func jsonValue(text string) any {
	text = strings.TrimSpace(text)
	if text == "" {
		return map[string]any{}
	}
	var v any
	if json.Unmarshal([]byte(text), &v) == nil {
		return v
	}
	return map[string]any{"text": text}
}

func jsonArgText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "{}"
	}
	var v any
	if json.Unmarshal([]byte(text), &v) == nil {
		b, _ := json.Marshal(v)
		return string(b)
	}
	b, _ := json.Marshal(text)
	return string(b)
}

func jsonLine(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func claudeProjectSlug(cwd string) string {
	var b strings.Builder
	for _, r := range cwd {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			continue
		}
		b.WriteByte('-')
	}
	return b.String()
}

func ompProjectSlug(cwd string) string {
	home, _ := os.UserHomeDir()
	if home != "" && strings.HasPrefix(cwd, home) {
		cwd = strings.TrimPrefix(cwd, home)
	}
	if cwd == "" {
		cwd = "/"
	}
	return strings.ReplaceAll(cwd, "/", "-")
}

func buildClaudeSession(d SessionDetail, id string, start time.Time, cwd, model, title string) (string, []string, error) {
	path := homePath(".claude", "projects", claudeProjectSlug(cwd), id+".jsonl")
	var lines []string
	add := func(v any) error {
		line, err := jsonLine(v)
		if err != nil {
			return err
		}
		lines = append(lines, line)
		return nil
	}
	if err := add(map[string]any{
		"type": "custom-title", "customTitle": title, "sessionId": id,
		"migrationSource": d.Session.Agent, "migrationSession": d.Session.ID,
		"migrationSourcePath": d.Session.Path, "migrationModels": d.Session.Models,
	}); err != nil {
		return "", nil, err
	}
	parent := ""
	usageAdded := false
	addEntry := func(v map[string]any) error {
		v["sessionId"] = id
		v["cwd"] = cwd
		u := newMigrateID()
		v["uuid"] = u
		if parent != "" {
			v["parentUuid"] = parent
		} else {
			v["parentUuid"] = nil
		}
		parent = u
		return add(v)
	}
	for i, e := range d.Events {
		at := eventAt(e, start, i)
		ts := at.UTC().Format(time.RFC3339Nano)
		switch e.Kind {
		case KindPrompt:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := addEntry(map[string]any{
				"type":      "user",
				"timestamp": ts,
				"promptId":  newMigrateID(),
				"message":   map[string]any{"role": "user", "content": e.Text},
			}); err != nil {
				return "", nil, err
			}
		case KindAssistant, KindThinking:
			content := []any{}
			if e.Kind == KindThinking && strings.TrimSpace(e.Text) != "" {
				content = append(content, map[string]any{"type": "thinking", "thinking": e.Text})
			}
			if e.Kind == KindAssistant && strings.TrimSpace(e.Text) != "" {
				content = append(content, map[string]any{"type": "text", "text": e.Text})
			}
			if len(content) == 0 {
				continue
			}
			msg := map[string]any{
				"id":      "msg_" + strings.ReplaceAll(newMigrateID(), "-", ""),
				"type":    "message",
				"role":    "assistant",
				"model":   model,
				"content": content,
			}
			if !usageAdded && (d.Session.TokensIn > 0 || d.Session.TokensOut > 0) {
				msg["usage"] = map[string]any{
					"input_tokens":                d.Session.TokensIn,
					"output_tokens":               d.Session.TokensOut,
					"cache_creation_input_tokens": 0,
					"cache_read_input_tokens":     0,
				}
				usageAdded = true
			}
			if err := addEntry(map[string]any{
				"type": "assistant", "timestamp": ts, "message": msg,
			}); err != nil {
				return "", nil, err
			}
		case KindTool:
			callID := fmt.Sprintf("call_migrated_%d", i)
			if err := addEntry(map[string]any{
				"type":      "assistant",
				"timestamp": ts,
				"message": map[string]any{
					"id": "msg_" + strings.ReplaceAll(newMigrateID(), "-", ""), "type": "message",
					"role": "assistant", "model": model,
					"content": []any{map[string]any{
						"type": "tool_use", "id": callID, "name": e.Tool, "input": jsonValue(e.Input),
					}},
				},
			}); err != nil {
				return "", nil, err
			}
			if e.Output != "" || e.Status == "ok" || e.Status == "error" {
				if err := addEntry(map[string]any{
					"type":          "user",
					"timestamp":     ts,
					"toolUseResult": e.Output,
					"message": map[string]any{"role": "user", "content": []any{map[string]any{
						"type": "tool_result", "tool_use_id": callID,
						"content": e.Output, "is_error": e.Status == "error",
					}}},
				}); err != nil {
					return "", nil, err
				}
			}
		case KindResult:
			if strings.TrimSpace(e.Output) == "" {
				continue
			}
			if err := addEntry(map[string]any{
				"type":          "user",
				"timestamp":     ts,
				"toolUseResult": e.Output,
				"message": map[string]any{"role": "user", "content": []any{map[string]any{
					"type": "tool_result", "content": e.Output, "is_error": e.Status == "error",
				}}},
			}); err != nil {
				return "", nil, err
			}
		}
	}
	return path, lines, nil
}

func buildCodexSession(d SessionDetail, id string, start time.Time, cwd, model, title string) (string, []string, error) {
	path := homePath(".codex", "sessions", start.Format("2006"), start.Format("01"), start.Format("02"),
		fmt.Sprintf("rollout-%s-%s.jsonl", start.UTC().Format("2006-01-02T15-04-05"), id))
	var lines []string
	ordinal := 0
	add := func(kind string, at time.Time, payload any) error {
		line, err := jsonLine(map[string]any{
			"timestamp": at.UTC().Format(time.RFC3339Nano),
			"ordinal":   ordinal,
			"type":      kind,
			"payload":   payload,
		})
		if err != nil {
			return err
		}
		ordinal++
		lines = append(lines, line)
		return nil
	}
	if err := add("session_meta", start, map[string]any{
		"session_id": id, "id": id, "timestamp": start.UTC().Format(time.RFC3339Nano),
		"cwd": cwd, "originator": "ctx-box", "cli_version": "ctx-box",
		"source": "cli", "model_provider": "openai", "title": title,
		"migrationSource": d.Session.Agent, "migrationSession": d.Session.ID,
		"migrationSourcePath": d.Session.Path, "migrationModels": d.Session.Models,
	}); err != nil {
		return "", nil, err
	}
	if err := add("turn_context", start, map[string]any{"cwd": cwd, "model": model}); err != nil {
		return "", nil, err
	}
	for i, e := range d.Events {
		at := eventAt(e, start, i)
		switch e.Kind {
		case KindPrompt:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := add("response_item", at, map[string]any{
				"type": "message", "role": "user",
				"content": []any{map[string]any{"type": "input_text", "text": e.Text}},
			}); err != nil {
				return "", nil, err
			}
		case KindAssistant:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := add("response_item", at, map[string]any{
				"type": "message", "role": "assistant",
				"content": []any{map[string]any{"type": "output_text", "text": e.Text}},
			}); err != nil {
				return "", nil, err
			}
		case KindThinking:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := add("response_item", at, map[string]any{
				"type": "reasoning", "summary": []any{map[string]any{"type": "summary_text", "text": e.Text}},
			}); err != nil {
				return "", nil, err
			}
		case KindTool:
			callID := fmt.Sprintf("call_migrated_%d", i)
			if err := add("response_item", at, map[string]any{
				"type": "function_call", "name": e.Tool, "call_id": callID,
				"arguments": jsonArgText(e.Input),
			}); err != nil {
				return "", nil, err
			}
			if e.Output != "" || e.Status == "ok" || e.Status == "error" {
				if err := add("response_item", at, map[string]any{
					"type": "function_call_output", "call_id": callID, "output": e.Output,
				}); err != nil {
					return "", nil, err
				}
			}
		case KindResult:
			if strings.TrimSpace(e.Output) == "" {
				continue
			}
			if err := add("response_item", at, map[string]any{
				"type": "function_call_output", "call_id": fmt.Sprintf("orphan_%d", i), "output": e.Output,
			}); err != nil {
				return "", nil, err
			}
		}
	}
	if d.Session.TokensIn > 0 || d.Session.TokensOut > 0 {
		if err := add("event_msg", start, map[string]any{
			"type": "token_count",
			"info": map[string]any{"total_token_usage": map[string]any{
				"input_tokens": d.Session.TokensIn, "output_tokens": d.Session.TokensOut,
			}},
		}); err != nil {
			return "", nil, err
		}
	}
	return path, lines, nil
}

func buildOMPSession(d SessionDetail, id string, start time.Time, cwd, model, title string) (string, []string, error) {
	stamp := start.UTC().Format("2006-01-02T15-04-05-000Z")
	path := homePath(".omp", "agent", "sessions", ompProjectSlug(cwd), stamp+"_"+id+".jsonl")
	var lines []string
	add := func(v any) error {
		line, err := jsonLine(v)
		if err != nil {
			return err
		}
		lines = append(lines, line)
		return nil
	}
	ts := start.UTC().Format(time.RFC3339Nano)
	if err := add(map[string]any{
		"type": "title", "v": 1, "title": title, "source": "migrated", "updatedAt": ts,
		"migrationSource": d.Session.Agent, "migrationSession": d.Session.ID,
		"migrationSourcePath": d.Session.Path, "migrationModels": d.Session.Models,
	}); err != nil {
		return "", nil, err
	}
	if err := add(map[string]any{
		"type": "session", "version": 3, "id": id, "timestamp": ts, "cwd": cwd,
	}); err != nil {
		return "", nil, err
	}
	parent := "migrated-model"
	if err := add(map[string]any{
		"type": "model_change", "id": parent, "parentId": nil, "timestamp": ts,
		"runtime": map[string]any{"version": "ctx-box"}, "model": model,
		"resolvedModelIsFallback": false,
	}); err != nil {
		return "", nil, err
	}
	nextID := 0
	addMessage := func(at time.Time, role string, content []any, extra map[string]any) error {
		nextID++
		mid := fmt.Sprintf("mig%06d", nextID)
		msg := map[string]any{
			"type": "message", "id": mid, "parentId": parent,
			"timestamp": at.UTC().Format(time.RFC3339Nano),
			"runtime":   map[string]any{"version": "ctx-box"},
			"message":   map[string]any{"role": role, "content": content},
		}
		for k, v := range extra {
			msg[k] = v
		}
		if err := add(msg); err != nil {
			return err
		}
		parent = mid
		return nil
	}
	for i, e := range d.Events {
		at := eventAt(e, start, i)
		switch e.Kind {
		case KindPrompt:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := addMessage(at, "user", []any{map[string]any{"type": "text", "text": e.Text}}, nil); err != nil {
				return "", nil, err
			}
		case KindAssistant:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := addMessage(at, "assistant", []any{map[string]any{"type": "text", "text": e.Text}}, nil); err != nil {
				return "", nil, err
			}
		case KindThinking:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := addMessage(at, "assistant", []any{map[string]any{"type": "thinking", "thinking": e.Text}}, nil); err != nil {
				return "", nil, err
			}
		case KindTool:
			callID := fmt.Sprintf("call_migrated_%d", i)
			if err := addMessage(at, "assistant", []any{map[string]any{
				"type": "toolCall", "id": callID, "name": e.Tool,
				"arguments": jsonValue(e.Input), "intent": e.Summary,
			}}, nil); err != nil {
				return "", nil, err
			}
			if e.Output != "" || e.Status == "ok" || e.Status == "error" {
				if err := addMessage(at, "toolResult", []any{map[string]any{"type": "text", "text": e.Output}}, map[string]any{
					"message": map[string]any{
						"role":       "toolResult",
						"toolCallId": callID,
						"toolName":   e.Tool,
						"content":    []any{map[string]any{"type": "text", "text": e.Output}},
					},
				}); err != nil {
					return "", nil, err
				}
			}
		case KindResult:
			if strings.TrimSpace(e.Output) == "" {
				continue
			}
			if err := addMessage(at, "toolResult", []any{map[string]any{"type": "text", "text": e.Output}}, nil); err != nil {
				return "", nil, err
			}
		}
	}
	if d.Session.TokensIn > 0 || d.Session.TokensOut > 0 {
		if err := add(map[string]any{
			"type": "model_usage", "timestamp": ts, "model": model,
			"usage": map[string]any{"input": d.Session.TokensIn, "output": d.Session.TokensOut, "cacheRead": 0, "cacheWrite": 0},
		}); err != nil {
			return "", nil, err
		}
	}
	return path, lines, nil
}

// sessionEnd returns the session's end time for a header field.
func sessionEnd(d SessionDetail, start time.Time) time.Time {
	if !d.Session.End.IsZero() {
		return d.Session.End
	}
	var latest time.Time
	for _, e := range d.Events {
		if e.At.After(latest) {
			latest = e.At
		}
	}
	if !latest.IsZero() {
		return latest
	}
	return start
}

// writeAuxFile writes a side file next to a session, as Gemini's
// .project_root and Copilot's workspace.yaml, which the agent's own CLI
// reads to learn the project directory. It never replaces an existing file:
// a migration must not change a store the agent already wrote.
func writeAuxFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	_, err = f.WriteString(content)
	return err
}

// writeJSONFileExcl writes v as indented JSON to a new file, so a
// multi-file session allocates unique files without overwriting.
func writeJSONFileExcl(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(b); err != nil {
		return err
	}
	return f.Sync()
}

// buildGeminiSession writes one session as a Gemini CLI chat: a header, then
// user, model and tool-call lines, in ~/.gemini/tmp/<project>/chats/<id>.jsonl.
func buildGeminiSession(d SessionDetail, id string, start time.Time, cwd, model, title string) (string, []string, error) {
	dir := homePath(".gemini", "tmp", claudeProjectSlug(cwd))
	if err := writeAuxFile(filepath.Join(dir, ".project_root"), cwd+"\n"); err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "chats", id+".jsonl")
	var lines []string
	add := func(v any) error {
		line, err := jsonLine(v)
		if err != nil {
			return err
		}
		lines = append(lines, line)
		return nil
	}
	if err := add(map[string]any{
		"sessionId":       id,
		"startTime":       start.UTC().Format(time.RFC3339Nano),
		"lastUpdated":     sessionEnd(d, start).UTC().Format(time.RFC3339Nano),
		"migrationSource": d.Session.Agent, "migrationSession": d.Session.ID,
		"migrationSourcePath": d.Session.Path, "migrationModels": d.Session.Models,
	}); err != nil {
		return "", nil, err
	}
	for i, e := range d.Events {
		at := eventAt(e, start, i)
		ts := at.UTC().Format(time.RFC3339Nano)
		switch e.Kind {
		case KindPrompt:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := add(map[string]any{
				"sessionId": id, "type": "user", "timestamp": ts,
				"content": []any{map[string]any{"text": e.Text}},
			}); err != nil {
				return "", nil, err
			}
		case KindAssistant, KindThinking:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := add(map[string]any{
				"sessionId": id, "type": "gemini", "timestamp": ts, "model": model,
				"content": []any{map[string]any{"text": e.Text}},
			}); err != nil {
				return "", nil, err
			}
		case KindTool:
			status := "ok"
			if e.Status == "error" {
				status = "error"
			}
			if err := add(map[string]any{
				"sessionId": id, "type": "gemini", "timestamp": ts, "model": model,
				"toolCalls": []any{map[string]any{
					"id": "tool-" + newMigrateID(), "name": e.Tool,
					"args": json.RawMessage(jsonArgText(e.Input)), "result": jsonValue(e.Output),
					"status": status, "timestamp": ts,
				}},
			}); err != nil {
				return "", nil, err
			}
		}
	}
	return path, lines, nil
}

// buildCopilotSession writes one session as a Copilot CLI event log in
// ~/.copilot/session-state/<id>/events.jsonl, beside its workspace.yaml.
func buildCopilotSession(d SessionDetail, id string, start time.Time, cwd, model, title string) (string, []string, error) {
	dir := homePath(".copilot", "session-state", id)
	if err := writeAuxFile(filepath.Join(dir, "workspace.yaml"), "cwd: "+cwd+"\n"); err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "events.jsonl")
	var lines []string
	add := func(v any) error {
		line, err := jsonLine(v)
		if err != nil {
			return err
		}
		lines = append(lines, line)
		return nil
	}
	if err := add(map[string]any{
		"type": "session.start", "timestamp": start.UTC().Format(time.RFC3339Nano),
		"data": map[string]any{
			"sessionId": id, "selectedModel": model,
			"context":         map[string]any{"cwd": cwd},
			"migrationSource": d.Session.Agent, "migrationSession": d.Session.ID,
			"migrationSourcePath": d.Session.Path, "migrationModels": d.Session.Models,
		},
	}); err != nil {
		return "", nil, err
	}
	for i, e := range d.Events {
		at := eventAt(e, start, i)
		ts := at.UTC().Format(time.RFC3339Nano)
		switch e.Kind {
		case KindPrompt:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := add(map[string]any{"type": "user.message", "timestamp": ts,
				"data": map[string]any{"content": e.Text}}); err != nil {
				return "", nil, err
			}
		case KindAssistant:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := add(map[string]any{"type": "assistant.message", "timestamp": ts,
				"data": map[string]any{"content": e.Text}}); err != nil {
				return "", nil, err
			}
		case KindThinking:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := add(map[string]any{"type": "assistant.reasoning", "timestamp": ts,
				"data": map[string]any{"reasoningText": e.Text}}); err != nil {
				return "", nil, err
			}
		case KindTool:
			callID := "call-" + newMigrateID()
			if err := add(map[string]any{"type": "tool.execution_start", "timestamp": ts,
				"data": map[string]any{
					"toolCallId": callID, "toolName": e.Tool,
					"arguments": json.RawMessage(jsonArgText(e.Input)),
				}}); err != nil {
				return "", nil, err
			}
			if err := add(map[string]any{"type": "tool.execution_complete", "timestamp": ts,
				"data": map[string]any{
					"toolCallId": callID,
					"result": map[string]any{
						"content": json.RawMessage(jsonArgText(e.Output)),
						"success": e.Status != "error",
					},
				}}); err != nil {
				return "", nil, err
			}
		}
	}
	return path, lines, nil
}

// openCodeMigrateRoot returns the OpenCode storage root to write into,
// preferring the macOS location and falling back to the XDG one.
func openCodeMigrateRoot() string {
	for _, r := range openCodeRoots() {
		if r != "" {
			return r
		}
	}
	return homePath("Library", "Application Support", "opencode", "storage")
}

// writeOpenCodeSession writes one session as OpenCode's storage layout:
// a session JSON, one message JSON per turn, and their parts, returning the
// session file path.
func writeOpenCodeSession(d SessionDetail, id string, start time.Time, cwd, model, title string) (string, error) {
	root := openCodeMigrateRoot()
	sessionPath := filepath.Join(root, "session", claudeProjectSlug(cwd), id+".json")
	if err := writeJSONFileExcl(sessionPath, map[string]any{
		"id": id, "title": title, "directory": cwd, "parentID": "",
		"time":            map[string]any{"created": start.UnixMilli(), "updated": sessionEnd(d, start).UnixMilli()},
		"migrationSource": d.Session.Agent, "migrationSession": d.Session.ID,
		"migrationSourcePath": d.Session.Path, "migrationModels": d.Session.Models,
	}); err != nil {
		return "", err
	}
	for i, e := range d.Events {
		at := eventAt(e, start, i)
		msgID := newMigrateID()
		switch e.Kind {
		case KindPrompt:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			if err := writeOpenCodeMessage(root, id, msgID, "user", model, at,
				[]map[string]any{{"id": newMigrateID(), "type": "text", "text": e.Text}}); err != nil {
				return "", err
			}
		case KindAssistant, KindThinking:
			if strings.TrimSpace(e.Text) == "" {
				continue
			}
			partType := "text"
			if e.Kind == KindThinking {
				partType = "reasoning"
			}
			if err := writeOpenCodeMessage(root, id, msgID, "assistant", model, at,
				[]map[string]any{{"id": newMigrateID(), "type": partType, "text": e.Text}}); err != nil {
				return "", err
			}
		case KindTool:
			status := "completed"
			if e.Status == "error" {
				status = "error"
			}
			part := map[string]any{
				"id": newMigrateID(), "type": "tool", "tool": e.Tool,
				"state": map[string]any{
					"status": status,
					"input":  json.RawMessage(jsonArgText(e.Input)),
					"output": json.RawMessage(jsonArgText(e.Output)),
					"title":  e.Summary,
				},
			}
			if err := writeOpenCodeMessage(root, id, msgID, "assistant", model, at, []map[string]any{part}); err != nil {
				return "", err
			}
		}
	}
	return sessionPath, nil
}

// writeOpenCodeMessage writes one OpenCode message and its parts.
func writeOpenCodeMessage(root, sessionID, msgID, role, model string, at time.Time, parts []map[string]any) error {
	if err := writeJSONFileExcl(filepath.Join(root, "message", sessionID, msgID+".json"), map[string]any{
		"id": msgID, "role": role, "providerID": "", "modelID": model,
		"time": map[string]any{"created": at.UnixMilli()},
	}); err != nil {
		return err
	}
	for _, p := range parts {
		if err := writeJSONFileExcl(filepath.Join(root, "part", msgID, p["id"].(string)+".json"), p); err != nil {
			return err
		}
	}
	return nil
}
