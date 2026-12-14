package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// antigravityRecord is one line of an Antigravity conversation transcript.
// The IDE keeps the same records in transcript.jsonl (trimmed) and
// transcript_full.jsonl (untruncated) under each conversation's brain
// directory.
type antigravityRecord struct {
	StepIndex       int                   `json:"step_index"`
	Source          string                `json:"source"`
	Type            string                `json:"type"`
	Status          string                `json:"status"`
	CreatedAt       string                `json:"created_at"`
	Content         string                `json:"content"`
	Thinking        string                `json:"thinking"`
	Error           string                `json:"error"`
	Model           string                `json:"model"`
	InputTokens     int64                 `json:"input_tokens"`
	CacheReadTokens int64                 `json:"cache_read_tokens"`
	OutputTokens    int64                 `json:"output_tokens"`
	ToolCalls       []antigravityToolCall `json:"tool_calls"`
}

type antigravityToolCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

// listAntigravity finds the conversations of the Antigravity IDE. Under
// ~/.gemini/antigravity it keeps one <id>.db per conversation in
// conversations/, the readable transcript in brain/<id>/.system_generated/
// logs/, and the title in annotations/<id>.pbtxt. Either the Antigravity
// root or its brain directory is accepted.
func listAntigravity(root string) ([]sessionRef, error) {
	base, brain := antigravityLayout(root)
	entries, err := os.ReadDir(brain)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	if conv, err := os.ReadDir(filepath.Join(base, "conversations")); err == nil {
		for _, e := range conv {
			if strings.HasSuffix(e.Name(), ".db") {
				ids[strings.TrimSuffix(e.Name(), ".db")] = true
			}
		}
	}
	for _, e := range entries {
		if e.IsDir() && antigravityID(e.Name()) {
			ids[e.Name()] = true
		}
	}
	titles := antigravityTitles(base, brain)
	var refs []sessionRef
	for _, id := range sortedIDs(ids) {
		brainDir := filepath.Join(brain, id)
		path := filepath.Join(brainDir, ".system_generated", "logs", "transcript.jsonl")
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		title := antigravityTitle(base, id)
		if title == "" {
			title = titles[id]
		}
		ref := sessionRef{
			Key:       id,
			Path:      path,
			TitleHint: title,
			Size:      info.Size(),
			Mod:       info.ModTime(),
			Sig:       sigOf(info),
		}
		ref.Paths = append(ref.Paths, brainDir)
		for _, p := range []string{
			filepath.Join(base, "conversations", id+".db"),
			filepath.Join(base, "annotations", id+".pbtxt"),
		} {
			if pathExists(p) {
				ref.Paths = append(ref.Paths, p)
			}
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

// antigravityLayout accepts either ~/.gemini/antigravity or its brain
// directory and returns the root and the brain directory.
func antigravityLayout(root string) (base, brain string) {
	if filepath.Base(root) == "brain" {
		return filepath.Dir(root), root
	}
	return root, filepath.Join(root, "brain")
}

// antigravityID reports whether a brain entry is a conversation UUID.
func antigravityID(name string) bool {
	if len(name) != 36 {
		return false
	}
	for i := range len(name) {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if name[i] != '-' {
				return false
			}
			continue
		}
		c := name[i]
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return false
		}
	}
	return true
}

func sortedIDs(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// antigravityTitles names the conversations that have no annotation of
// their own: side questions, whose titles the parent annotation keeps, and
// subagents, whose role the parent's subagent registry records.
func antigravityTitles(base, root string) map[string]string {
	out := map[string]string{}
	if entries, err := os.ReadDir(filepath.Join(base, "annotations")); err == nil {
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".pbtxt") {
				continue
			}
			data := readFileString(filepath.Join(base, "annotations", e.Name()))
			for id, title := range pbtxtSideQuestionTitles(data) {
				out[id] = title
			}
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name(), ".system_generated", "subagents")
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			var sub struct {
				ConversationID string `json:"conversationId"`
				Descriptor     struct {
					TypeName string `json:"typeName"`
					Role     string `json:"role"`
				} `json:"subagentDescriptor"`
			}
			if !decodeLine([]byte(readFileString(filepath.Join(dir, f.Name()))), &sub) {
				continue
			}
			title := strings.TrimSpace(sub.Descriptor.Role)
			if title == "" {
				title = strings.TrimSpace(sub.Descriptor.TypeName)
			} else if kind := strings.TrimSpace(sub.Descriptor.TypeName); kind != "" {
				title += " (" + kind + ")"
			}
			if sub.ConversationID != "" && title != "" {
				out[sub.ConversationID] = title
			}
		}
	}
	return out
}

// pbtxtSideQuestionTitles reads the map of side-question IDs to titles
// kept in a parent conversation's annotation.
func pbtxtSideQuestionTitles(data string) map[string]string {
	out := map[string]string{}
	for {
		i := strings.Index(data, "side_question_titles")
		if i < 0 {
			return out
		}
		data = strings.TrimLeft(data[i+len("side_question_titles"):], " \t\r\n")
		if strings.HasPrefix(data, ":") {
			data = strings.TrimLeft(data[1:], " \t\r\n")
		}
		if !strings.HasPrefix(data, "{") {
			return out
		}
		end := strings.IndexByte(data, '}')
		if end < 0 {
			return out
		}
		block := data[1:end]
		id := pbtxtString(block, "key")
		title := pbtxtString(block, "value")
		if id != "" && title != "" {
			out[id] = title
		}
		data = data[end+1:]
	}
}

// antigravityTitle reads the title from a conversation's annotation, a
// protobuf text file whose first fields are title and last view time.
func antigravityTitle(base, id string) string {
	data := readFileString(filepath.Join(base, "annotations", id+".pbtxt"))
	return pbtxtString(data, "title")
}

// pbtxtString returns the quoted value of key in protobuf text.
func pbtxtString(data, key string) string {
	i := strings.Index(data, key+":")
	if i < 0 {
		return ""
	}
	rest := strings.TrimLeft(data[i+len(key)+1:], " \t\r\n")
	if !strings.HasPrefix(rest, `"`) {
		return ""
	}
	rest = rest[1:]
	escaped := false
	for j := range len(rest) {
		switch {
		case escaped:
			escaped = false
		case rest[j] == '\\':
			escaped = true
		case rest[j] == '"':
			if s, err := strconv.Unquote(`"` + rest[:j] + `"`); err == nil {
				return s
			}
			return rest[:j]
		}
	}
	return ""
}

// parseAntigravity reads a conversation transcript. User inputs, planner
// answers, thoughts, tool calls and tool results are separate records;
// a tool's result is the next generic record after its call.
func parseAntigravity(ref sessionRef, detail bool) (parsed, error) {
	path := ref.Path
	if detail {
		full := filepath.Join(filepath.Dir(path), "transcript_full.jsonl")
		if pathExists(full) {
			path = full
		}
	}
	var (
		out            parsed
		events         []Event
		models         []string
		start          time.Time
		end            time.Time
		in, outTokens  int64
		firstAssistant string
		pending        []int
	)
	out.Session.Cwd = ref.CwdHint
	seq := 0
	add := func(ev Event) {
		ev.Seq = seq
		seq++
		events = append(events, ev)
	}
	err := eachLine(path, func(line []byte) bool {
		var rec antigravityRecord
		if !decodeLine(line, &rec) {
			return true
		}
		at := parseTimestamp(rec.CreatedAt)
		if !at.IsZero() {
			if start.IsZero() {
				start = at
			}
			end = at
		}
		switch rec.Type {
		case "USER_INPUT":
			text := antigravityPrompt(rec.Content)
			if text == "" {
				return true
			}
			out.Prompts = append(out.Prompts, text)
			if detail {
				add(Event{Kind: KindPrompt, At: at, Text: truncateRunes(text, 20000)})
			}
		case "PLANNER_RESPONSE":
			if rec.Model != "" {
				models = addModel(models, rec.Model)
			}
			in += rec.InputTokens + rec.CacheReadTokens
			outTokens += rec.OutputTokens
			if detail {
				if text := strings.TrimSpace(rec.Thinking); text != "" {
					add(Event{Kind: KindThinking, At: at, Text: truncateRunes(text, 8000)})
				}
			}
			if text := strings.TrimSpace(rec.Content); text != "" {
				if firstAssistant == "" {
					firstAssistant = text
				}
				if detail {
					add(Event{Kind: KindAssistant, At: at, Text: truncateRunes(text, 20000)})
				}
			}
			out.Session.Tools += len(rec.ToolCalls)
			if !detail {
				return true
			}
			for _, call := range rec.ToolCalls {
				input, summary := antigravityTool(call)
				add(Event{
					Kind:    KindTool,
					At:      at,
					Tool:    call.Name,
					Input:   input,
					Summary: summary,
					Status:  "running",
				})
				pending = append(pending, len(events)-1)
			}
		case "GENERIC":
			text := strings.TrimSpace(rec.Content)
			if text == "" || !detail {
				return true
			}
			if len(pending) > 0 {
				idx := pending[0]
				pending = pending[1:]
				events[idx].Output = truncateRunes(text, 16000)
				events[idx].Status = "ok"
				return true
			}
			add(Event{Kind: KindResult, At: at, Output: truncateRunes(text, 16000), Status: "ok"})
		case "ERROR_MESSAGE":
			if detail && strings.TrimSpace(rec.Error) != "" {
				add(Event{Kind: KindSystem, At: at, Text: truncateRunes(rec.Error, 4000), Status: "error"})
			}
		case "SYSTEM_MESSAGE":
			if !detail {
				return true
			}
			text := antigravitySystem(rec.Content)
			if text != "" {
				add(Event{Kind: KindSystem, At: at, Text: truncateRunes(text, 8000)})
			}
		}
		return true
	})
	if err != nil {
		return out, err
	}
	out.Session.Title = sessionTitle(ref.TitleHint, out.Prompts)
	if len(models) > 0 {
		out.Session.Model = models[len(models)-1]
	}
	out.Session.Models = models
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

// antigravityPrompt unwraps the request the IDE embeds in a user record.
func antigravityPrompt(s string) string {
	request := false
	if i := strings.Index(s, "<USER_REQUEST>"); i >= 0 {
		body := s[i+len("<USER_REQUEST>"):]
		if j := strings.Index(body, "</USER_REQUEST>"); j >= 0 {
			body = body[:j]
		}
		if strings.TrimSpace(body) != "" {
			request = true
			s = body
		}
	}
	for _, tag := range []string{
		"ADDITIONAL_METADATA",
		"USER_SETTINGS_CHANGE",
		"USER_INFORMATION",
		"SYSTEM_MESSAGE",
	} {
		s = dropTag(s, tag)
	}
	if !request {
		if c := strings.Index(s, "Comment:"); c >= 0 {
			s = s[c+len("Comment:"):]
		}
	}
	return cleanPrompt(s)
}

// antigravitySystem unwraps the system notice the IDE embeds in a
// SYSTEM_MESSAGE record.
func antigravitySystem(s string) string {
	if i := strings.Index(s, "<SYSTEM_MESSAGE>"); i >= 0 {
		s = s[i+len("<SYSTEM_MESSAGE>"):]
		if j := strings.LastIndex(s, "</SYSTEM_MESSAGE>"); j >= 0 {
			s = s[:j]
		}
	}
	return cleanPrompt(s)
}

// antigravityTool renders a tool call and its one-line summary. The IDE
// stores argument values as JSON-encoded strings, so unquote them first.
func antigravityTool(call antigravityToolCall) (string, string) {
	args := antigravityArgs(call.Args)
	input := prettyValue(args, 8000)
	if summary := antigravityToolSummary(args); summary != "" {
		return input, summary
	}
	return input, summarizeInput(call.Name, args, "")
}

func antigravityArgs(args map[string]any) map[string]any {
	if len(args) == 0 {
		return nil
	}
	out := make(map[string]any, len(args))
	for k, v := range args {
		out[k] = antigravityValue(v)
	}
	return out
}

func antigravityValue(v any) any {
	switch t := v.(type) {
	case string:
		var s string
		if json.Unmarshal([]byte(t), &s) == nil {
			return s
		}
		return t
	case map[string]any:
		return antigravityArgs(t)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = antigravityValue(item)
		}
		return out
	}
	return v
}

// antigravityToolSummary prefers the arguments Antigravity itself uses to
// describe an operation, then falls back to the shared summarizer.
func antigravityToolSummary(args map[string]any) string {
	for _, key := range []string{"toolSummary", "Path", "CommandLine", "intention", "focus", "query", "Action"} {
		if s, ok := args[key].(string); ok && strings.TrimSpace(s) != "" {
			return truncateRunes(oneLine(s), 140)
		}
	}
	if to, ok := args["Recipient"].(string); ok {
		if msg, ok := args["Message"].(string); ok && strings.TrimSpace(msg) != "" {
			return truncateRunes(oneLine("to "+to+": "+msg), 140)
		}
		return truncateRunes(oneLine("to "+to), 140)
	}
	return ""
}
