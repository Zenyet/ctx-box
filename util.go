package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
)

// homePath joins parts under the user's home directory.
func homePath(parts ...string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(append([]string{home}, parts...)...)
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// truncateRunes cuts s to n runes, marking that it was cut.
func truncateRunes(s string, n int) string {
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}

// oneLine collapses whitespace into single spaces.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// addModel records a model once, in the order it was first used.
func addModel(models []string, model string) []string {
	model = strings.TrimSpace(model)
	if model == "" {
		return models
	}
	for _, m := range models {
		if m == model {
			return models
		}
	}
	return append(models, model)
}

// parseTimestamp reads the timestamps agents write: RFC 3339, numeric
// milliseconds or seconds.
func parseTimestamp(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z07:00",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	var n int64
	if _, err := fmt.Sscanf(s, "%d", &n); err == nil && n > 0 {
		if n > 1e12 {
			return time.UnixMilli(n)
		}
		return time.Unix(n, 0)
	}
	return time.Time{}
}

// decodeLine parses one JSON line into v, ignoring malformed lines.
func decodeLine(line []byte, v any) bool {
	line = bytesTrim(line)
	if len(line) == 0 || line[0] != '{' {
		return false
	}
	return json.Unmarshal(line, v) == nil
}

func bytesTrim(b []byte) []byte {
	return bytes.TrimSpace(b)
}

// eachLine streams a file's lines, stopping when fn returns false.
func eachLine(path string, fn func([]byte) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var src io.Reader = f
	// Codex compresses old rollouts in place; read them as plain JSONL.
	if strings.HasSuffix(path, ".zst") {
		zr, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1))
		if err != nil {
			return err
		}
		defer zr.Close()
		src = zr
	}
	r := bufio.NewReaderSize(src, 256*1024)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			if !fn(line) {
				return nil
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

// dropTag removes a tag and everything between its opening and closing
// occurrence, leaving the rest of the text.
func dropTag(s, tag string) string {
	open := "<" + tag
	close := "</" + tag + ">"
	for {
		i := strings.Index(s, open)
		if i < 0 {
			return s
		}
		gt := strings.IndexByte(s[i:], '>')
		if gt < 0 {
			return s[:i]
		}
		end := i + gt + 1
		if end <= len(s) && s[end-2] == '/' {
			s = s[:i] + s[end:]
			continue
		}
		j := strings.Index(s[end:], close)
		if j < 0 {
			s = s[:i] + s[end:]
			continue
		}
		s = s[:i] + s[end+j+len(close):]
	}
}

// unwrapTag removes a tag's brackets but keeps its content.
func unwrapTag(s, tag string) string {
	s = strings.ReplaceAll(s, "<"+tag+">", "")
	return strings.ReplaceAll(s, "</"+tag+">", "")
}

var dropTagNames = []string{
	"system-reminder",
	"local-command-caveat",
	"local-command-stdout",
	"local-command-stderr",
	"environment_context",
	"environment_details",
	"session_context",
	"codex_apps_client_time_context",
	"codex_internal_context",
	"ide_opened_file",
	"ide_selection",
	"user_info",
	"command-name",
	"command-message",
	"command-args",
	"external_codex_apps_open_page",
	"attached_files",
	"available_skills",
	"context_window",
}

var unwrapTagNames = []string{"user_query", "plan_mode", "review_request"}

// cleanPrompt strips the context agents wrap around a user's words and
// reports whether a prompt is left.
func cleanPrompt(s string) string {
	for _, tag := range dropTagNames {
		s = dropTag(s, tag)
	}
	for _, tag := range unwrapTagNames {
		s = unwrapTag(s, tag)
	}
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	for _, prefix := range []string{
		"caveat: the messages below were generated",
		"<local-command",
		"# environment",
	} {
		if strings.HasPrefix(lower, prefix) {
			return ""
		}
	}
	return s
}

// sessionTitle picks a readable name for a session.
func sessionTitle(custom string, prompts []string) string {
	if t := strings.TrimSpace(custom); t != "" {
		return truncateRunes(oneLine(t), 120)
	}
	if len(prompts) > 0 {
		return truncateRunes(oneLine(prompts[0]), 120)
	}
	return "Untitled session"
}

// summarizeInput turns a tool call's arguments into a one-line summary.
func summarizeInput(tool string, input any, raw string) string {
	var m map[string]any
	switch v := input.(type) {
	case map[string]any:
		m = v
	case string:
		_ = json.Unmarshal([]byte(v), &m)
	}
	if m == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	if m != nil {
		lower := make(map[string]any, len(m))
		for k, v := range m {
			lower[strings.ToLower(k)] = v
		}
		for _, key := range []string{
			"command", "cmd", "commandline", "file_path", "filepath", "path",
			"pattern", "query", "url", "description", "prompt", "task",
			"toolsummary", "focus", "intention", "message", "recipient",
			"action", "role", "typename",
		} {
			if v, ok := lower[key]; ok {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					return truncateRunes(oneLine(s), 140)
				}
			}
		}
	}
	if raw != "" {
		return truncateRunes(oneLine(raw), 140)
	}
	return truncateRunes(oneLine(tool), 140)
}

// prettyValue renders a tool argument or result for a detail pane.
func prettyValue(v any, limit int) string {
	if v == nil {
		return ""
	}
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case json.RawMessage:
		s = string(t)
	case []byte:
		s = string(t)
	default:
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return ""
		}
		s = string(b)
	}
	if strings.HasPrefix(strings.TrimSpace(s), "{") || strings.HasPrefix(strings.TrimSpace(s), "[") {
		var buf bytes.Buffer
		if json.Indent(&buf, []byte(s), "", "  ") == nil {
			s = buf.String()
		}
	}
	return truncateRunes(s, limit)
}
