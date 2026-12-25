package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/klauspost/compress/zstd"
)

func fakeApp() *app {
	a := newApp(NewLibrary())
	a.themeMode = "dark"
	a.state = AppState{
		Settings:  Settings{Scanned: true, Theme: "dark", Enabled: []string{AgentClaude, AgentCodex, AgentOMP}},
		IndexedAt: time.Now().Add(-3 * time.Minute),
	}
	a.sources = []SourceInfo{
		{Kind: AgentClaude, Name: "Claude Code", Root: "~/.claude/projects", Found: true, Sessions: 41, Bytes: 534793124},
		{Kind: AgentCodex, Name: "Codex", Root: "~/.codex/sessions", Found: true, Sessions: 7, Bytes: 31476583},
		{Kind: AgentOMP, Name: "OMP", Root: "~/.omp/agent/sessions", Found: true, Sessions: 25, Bytes: 89684920},
	}
	start := time.Now().Add(-80 * time.Minute)
	sess := Session{ID: "omp:test", Agent: AgentOMP, AgentName: "OMP", Title: "Build agent session log viewer desktop app",
		Cwd: "/Users/zy/Projects/ctx-box", Model: "workbuddy/workbuddy/deepseek-v4.1-flash",
		Models: []string{"workbuddy/workbuddy/deepseek-v4.1-flash", "claude-opus-4-1"},
		Start:  start, End: start.Add(19 * time.Minute), Prompts: 1, Tools: 3, TokensIn: 10000, TokensOut: 80}
	a.state.Sessions = []Session{sess,
		{ID: "codex:test", Agent: AgentCodex, AgentName: "Codex", Title: "Interview notes", Cwd: "/Users/zy/Projects/_tm", Start: start.Add(-3 * time.Hour), End: start.Add(-2 * time.Hour), Prompts: 11, Tools: 55},
		{ID: "claude:test", Agent: AgentClaude, AgentName: "Claude Code", Title: "Binary rendering", Cwd: "/Users/zy/Projects/banyan", Start: start.Add(-26 * time.Hour), End: start.Add(-25 * time.Hour), Prompts: 5, Tools: 114},
	}
	a.selectedID = sess.ID
	a.detail = SessionDetail{Session: sess, Events: []Event{
		{Seq: 0, Kind: KindPrompt, At: start, Text: "Want a visual log of every agent session on this machine."},
		{Seq: 1, Kind: KindTool, At: start.Add(time.Minute), Tool: "bash", Summary: "Listing project directories", Status: "ok",
			Input: "{\n  \"command\": \"ls -la\"\n}", Output: "total 0\ndrwxr-xr-x  4 zy  staff  128"},
		{Seq: 2, Kind: KindAssistant, At: start.Add(3 * time.Minute), Text: "The native app reads the stores found here."},
	}}
	return a
}

func TestViewShowsArchiveAndTimeline(t *testing.T) {
	a := fakeApp()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	// Continuous timeline shows user prompt, tool row, and assistant reply directly.
	for _, want := range []string{
		"All sessions", "Build agent session log viewer desktop app",
		"Want a visual log of every agent session on this machine.",
		"Listing project directories",
		"The native app reads the stores found here.",
		"Today", "Yesterday",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in\n%v", want, tt.Texts())
		}
	}
	// Overview stats & models are tucked away until the Overview toggle is clicked.
	if tt.HasText("TOKENS") {
		t.Fatal("metrics drawer should be collapsed by default")
	}
	if err := tt.Click("Overview"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"workbuddy/workbuddy/deepseek-v4.1-flash", "claude-opus-4-1", "TOKENS", "10,000"} {
		if !tt.HasText(want) {
			t.Fatalf("overview drawer missing %q in\n%v", want, tt.Texts())
		}
	}
	a.filter = 2
	tt.Frame()
	if tt.HasText("Want a visual log of every agent session") {
		t.Error("the prompt stayed after filtering to operations")
	}
	if !tt.HasText("Listing project directories") {
		t.Error("the operations filter hid a tool")
	}
}

func TestSessionExplorerTabsAndStar(t *testing.T) {
	a := fakeApp()
	a.lib.ready = true
	a.lib.dir = t.TempDir()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})

	// Starred tab starts empty.
	if err := tt.Click("Starred"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("No starred sessions") {
		t.Fatalf("expected empty starred state in\n%v", tt.Texts())
	}

	// Star one session and verify it appears under Starred.
	a.toggleStar("omp:test")
	tt.Frame()
	if !tt.HasText("Build agent session log viewer desktop app") {
		t.Fatalf("starred session missing in\n%v", tt.Texts())
	}
	if tt.HasText("Interview notes") {
		t.Fatal("unstarred session leaked into Starred tab")
	}
}

func TestToolRowExpands(t *testing.T) {
	a := fakeApp()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	box, ok := tt.Find("Listing project directories")
	if !ok {
		t.Fatal("tool row not found")
	}
	tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
	tt.Advance(300 * time.Millisecond)
	open := a.openTools[1]
	if open == nil || !*open {
		t.Fatal("the tool row did not open")
	}
	if !tt.HasText("Arguments") || !tt.HasText("Output") {
		t.Fatalf("the tool body is missing in\n%v", tt.Texts())
	}
}

func TestScanDialogCancel(t *testing.T) {
	a := fakeApp()
	a.scanOpen = true
	for _, s := range a.sources {
		a.scanChoice[s.Kind] = true
	}
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	if !tt.HasText("Scan your agents") || !tt.HasText("Claude Code") {
		t.Fatalf("scan dialog missing in\n%v", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if a.scanOpen {
		t.Error("Cancel left the dialog open")
	}
}

func TestAgentFilter(t *testing.T) {
	a := fakeApp()
	if got := len(a.visibleSessions()); got != 3 {
		t.Fatalf("all agents: %d sessions", got)
	}
	a.agent = AgentCodex
	if got := len(a.visibleSessions()); got != 1 {
		t.Fatalf("codex: %d sessions", got)
	}
	a.query = "missing"
	if got := len(a.visibleSessions()); got != 0 {
		t.Fatalf("filtered: %d sessions", got)
	}
}

func TestSearchPrompts(t *testing.T) {
	l := NewLibrary()
	l.ready = true
	l.dir = t.TempDir()
	l.settings = Settings{Enabled: []string{AgentOMP}}
	l.index = map[string]cacheEntry{
		"omp:a": {
			Session: Session{ID: "omp:a", Agent: AgentOMP, AgentName: "OMP", Title: "Refactor", End: time.Now()},
			Prompts: []string{"Refactor the toolbar", "Use mygo for the desktop shell"},
		},
	}
	l.rebuildLocked(map[string]bool{AgentOMP: true})
	hits := l.Search("mygo", 10)
	if len(hits) != 1 || !strings.Contains(hits[0].Snippet, "mygo") {
		t.Fatalf("hits = %+v", hits)
	}
}

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseClaude(t *testing.T) {
	path := writeTemp(t, "s.jsonl", strings.Join([]string{
		`{"type":"custom-title","customTitle":"Fix the build","sessionId":"s1"}`,
		`{"type":"user","timestamp":"2026-11-18T07:00:00Z","cwd":"/tmp/app","message":{"role":"user","content":"<system-reminder>ctx</system-reminder>\nFix the build please"},"sessionId":"s1"}`,
		`{"type":"assistant","timestamp":"2026-11-18T07:00:01Z","cwd":"/tmp/app","message":{"role":"assistant","model":"claude-opus","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go build ./..."}}]},"sessionId":"s1"}`,
		`{"type":"user","timestamp":"2026-11-18T07:00:02Z","toolUseResult":{"stdout":"ok"},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1"}]},"sessionId":"s1"}`,
	}, "\n"))
	out, err := parseClaude(sessionRef{Kind: AgentClaude, Path: path}, true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session.Title != "Fix the build" || out.Session.Prompts != 1 || out.Session.Tools != 1 {
		t.Fatalf("summary = %+v", out.Session)
	}
	if len(out.Session.Models) != 1 || out.Session.Models[0] != "claude-opus" {
		t.Fatalf("models = %v", out.Session.Models)
	}
	var tool *Event
	for i := range out.Events {
		if out.Events[i].Kind == KindTool {
			tool = &out.Events[i]
		}
	}
	if tool == nil || tool.Status != "ok" || !strings.Contains(tool.Output, "ok") {
		t.Fatalf("tool = %+v", tool)
	}
}

func TestParseCodex(t *testing.T) {
	path := writeTemp(t, "r.jsonl", strings.Join([]string{
		`{"timestamp":"2026-11-18T07:00:00Z","type":"session_meta","payload":{"id":"c1","cwd":"/tmp/app"}}`,
		`{"timestamp":"2026-11-18T07:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Run the tests"}]}}`,
		`{"timestamp":"2026-11-18T07:00:02Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"x1","input":"go test"}}`,
		`{"timestamp":"2026-11-18T07:00:03Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"x1","output":"[{\"type\":\"input_text\",\"text\":\"PASS\"}]"}}`,
	}, "\n"))
	out, err := parseCodex(sessionRef{Kind: AgentCodex, Path: path}, true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session.Prompts != 1 || out.Session.Tools != 1 || out.Session.Cwd != "/tmp/app" {
		t.Fatalf("summary = %+v", out.Session)
	}
	if len(out.Events) != 2 || !strings.Contains(out.Events[1].Output, "PASS") {
		t.Fatalf("events = %+v", out.Events)
	}
}

// Codex renames old rollouts to .jsonl.zst; they must still be listed and read.
func TestParseCompressedCodexRollout(t *testing.T) {
	dir := t.TempDir()
	content := strings.Join([]string{
		`{"timestamp":"2026-04-27T14:53:32Z","type":"session_meta","payload":{"id":"c2","cwd":"/tmp/old"}}`,
		`{"timestamp":"2026-04-27T14:53:33Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Archived session"}]}}`,
		`{"timestamp":"2026-04-27T14:53:34Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Recovered from disk"}]}}`,
	}, "\n")
	if err := os.WriteFile(filepath.Join(dir, "rollout-2026-04-27T14-53-32-c2.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	zst := filepath.Join(dir, "rollout-2026-04-26T13-00-00-c3.jsonl.zst")
	if err := os.WriteFile(zst, enc.EncodeAll([]byte(content), nil), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := listJSONLTree("rollout-*.jsonl", "rollout-*.jsonl.zst")(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("listed %d rollouts, want 2", len(refs))
	}
	out, err := parseCodex(sessionRef{Kind: AgentCodex, Path: zst}, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session.Title != "Archived session" || out.Session.Cwd != "/tmp/old" {
		t.Fatalf("summary = %+v", out.Session)
	}
	if out.Session.Prompts != 1 || !strings.Contains(out.Session.Preview, "Recovered") {
		t.Fatalf("content = %+v", out.Session)
	}
}

func TestParseOMPToolPairing(t *testing.T) {
	path := writeTemp(t, "s.jsonl", strings.Join([]string{
		`{"type":"title","title":"Native viewer"}`,
		`{"type":"session","id":"o1","timestamp":"2026-11-18T07:00:00Z","cwd":"/tmp/app"}`,
		`{"type":"message","timestamp":"2026-11-18T07:00:01Z","message":{"role":"user","content":[{"type":"text","text":"List files"}]}}`,
		`{"type":"message","timestamp":"2026-11-18T07:00:02Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"call1","name":"bash","arguments":{"command":"ls"}}]}}`,
		`{"type":"message","timestamp":"2026-11-18T07:00:03Z","message":{"role":"toolResult","toolCallId":"call1","toolName":"bash","content":[{"type":"text","text":"a.txt"}]}}`,
	}, "\n"))
	out, err := parseOMP(sessionRef{Kind: AgentOMP, Path: path}, true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session.Title != "Native viewer" || out.Session.Cwd != "/tmp/app" || out.Session.Tools != 1 {
		t.Fatalf("summary = %+v", out.Session)
	}
	var found bool
	for _, e := range out.Events {
		if e.Kind == KindTool && e.Status == "ok" && strings.Contains(e.Output, "a.txt") {
			found = true
		}
	}
	if !found {
		t.Fatalf("tool result not paired: %+v", out.Events)
	}
}

func TestParseGeminiContextOnlyPrompt(t *testing.T) {
	path := writeTemp(t, "c.jsonl", strings.Join([]string{
		`{"sessionId":"g1","startTime":"2026-11-18T07:00:00Z","lastUpdated":"2026-11-18T07:00:10Z","kind":"main"}`,
		`{"id":"m1","timestamp":"2026-11-18T07:00:01Z","type":"user","content":[{"text":"<session_context>env</session_context>"}]}`,
		`{"id":"m2","timestamp":"2026-11-18T07:00:02Z","type":"user","content":[{"text":"Explain the build"}]}`,
	}, "\n"))
	out, err := parseGemini(sessionRef{Kind: AgentGemini, Path: path, CwdHint: "/tmp/app"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Prompts) != 1 || out.Prompts[0] != "Explain the build" {
		t.Fatalf("prompts = %q", out.Prompts)
	}
}

func TestParseCopilot(t *testing.T) {
	dir := t.TempDir()
	sessionDir := filepath.Join(dir, "s1")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(sessionDir, "workspace.yaml"), "cwd: /tmp/app\nbranch: main\n")
	write(filepath.Join(sessionDir, "events.jsonl"), strings.Join([]string{
		`{"type":"session.start","timestamp":"2026-11-18T07:00:00Z","data":{"sessionId":"s1","selectedModel":"gpt-5"}}`,
		`{"type":"user.message","timestamp":"2026-11-18T07:00:01Z","data":{"content":"Deploy the app"}}`,
		`{"type":"assistant.message","timestamp":"2026-11-18T07:00:02Z","data":{"content":"I'll run it","toolRequests":[{"toolCallId":"c1","name":"shell","arguments":{"command":"make deploy"}}]}}`,
		`{"type":"tool.execution_complete","timestamp":"2026-11-18T07:00:03Z","data":{"toolCallId":"c1","result":{"success":true,"content":"deployed"}}}`,
	}, "\n"))
	out, err := parseCopilot(sessionRef{Kind: AgentCopilot, Path: filepath.Join(sessionDir, "events.jsonl")}, true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session.Cwd != "/tmp/app" || out.Session.Model != "gpt-5" || out.Session.Prompts != 1 || out.Session.Tools != 1 {
		t.Fatalf("summary = %+v", out.Session)
	}
	if len(out.Events) != 3 || out.Events[2].Output != "deployed" || out.Events[2].Status != "ok" {
		t.Fatalf("events = %+v", out.Events)
	}
}

func TestParseOpenCode(t *testing.T) {
	root := t.TempDir()
	sessionDir := filepath.Join(root, "session", "p1")
	msgDir := filepath.Join(root, "message", "s1")
	partDir := filepath.Join(root, "part", "m1")
	for _, d := range []string{sessionDir, msgDir, partDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(sessionDir, "s1.json"): `{"id":"s1","title":"Ship it","directory":"/tmp/app","time":{"created":1763449200000,"updated":1763449260000}}`,
		filepath.Join(msgDir, "m1.json"):     `{"id":"m1","role":"user","time":{"created":1763449201000}}`,
		filepath.Join(msgDir, "m2.json"):     `{"id":"m2","role":"assistant","time":{"created":1763449202000},"providerID":"openai","modelID":"gpt-5"}`,
		filepath.Join(partDir, "p1.json"):    `{"id":"p1","type":"text","text":"Build the release"}`,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := parseOpenCode(sessionRef{Kind: AgentOpenCode, Path: filepath.Join(sessionDir, "s1.json")}, true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session.Title != "Ship it" || out.Session.Cwd != "/tmp/app" || len(out.Prompts) != 1 || out.Session.Model != "openai/gpt-5" {
		t.Fatalf("session = %+v prompts=%q", out.Session, out.Prompts)
	}
}

func TestParseContinue(t *testing.T) {
	path := writeTemp(t, "s1.json", `{"sessionId":"s1","title":"Refactor","workspaceDirectory":"/tmp/app","dateCreated":"2026-11-18T07:00:00Z","dateUpdated":"2026-11-18T07:10:00Z","history":[{"message":{"role":"user","content":"Refactor the list"}},{"message":{"role":"assistant","content":[{"type":"text","text":"Done"}]}}]}`)
	out, err := parseContinue(sessionRef{Kind: AgentContinue, Path: path}, true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session.Title != "Refactor" || out.Session.Prompts != 1 || len(out.Events) != 2 {
		t.Fatalf("session = %+v events=%+v", out.Session, out.Events)
	}
}

func TestParseCline(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		filepath.Join(dir, "api_conversation_history.json"): `[{"role":"user","content":[{"type":"text","text":"<environment_details>env</environment_details>Fix the bug"}]},{"role":"assistant","content":[{"type":"tool_use","name":"execute_command","input":{"command":"go test"}}]}]`,
		filepath.Join(dir, "ui_messages.json"):              `[{"ts":1763449200000},{"ts":1763449260000}]`,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := parseCline(sessionRef{Kind: AgentCline, Key: dir, Path: filepath.Join(dir, "api_conversation_history.json")}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Prompts) != 1 || out.Prompts[0] != "Fix the bug" || out.Session.Tools != 1 {
		t.Fatalf("prompts=%q session=%+v", out.Prompts, out.Session)
	}
}

func TestParseAntigravity(t *testing.T) {
	base := t.TempDir()
	id := "conv-1"
	logs := filepath.Join(base, "brain", id, ".system_generated", "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "annotations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "conversations"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(base, "annotations", id+".pbtxt"), `title:"Ship the app"  last_user_view_time:{seconds:1}`)
	write(filepath.Join(base, "conversations", id+".db"), "db")
	write(filepath.Join(logs, "transcript.jsonl"), strings.Join([]string{
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-11-18T07:00:00Z","content":"<USER_REQUEST>Build the app</USER_REQUEST>\n<ADDITIONAL_METADATA>time</ADDITIONAL_METADATA>"}`,
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-18T07:00:01Z","model":"gemini-4-neon-medium","input_tokens":100,"cache_read_tokens":50,"output_tokens":20,"thinking":"Read the entrypoint.","tool_calls":[{"name":"read_file","args":{"Path":"\"/tmp/app/main.go\""}}]}`,
		`{"step_index":2,"source":"MODEL","type":"GENERIC","created_at":"2026-11-18T07:00:02Z","content":"package main"}`,
		`{"step_index":3,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-18T07:00:03Z","model":"gemini-4-neon-medium","input_tokens":10,"output_tokens":5,"content":"Done."}`,
	}, "\n"))
	refs, err := listAntigravity(base)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].TitleHint != "Ship the app" || len(refs[0].Paths) != 3 {
		t.Fatalf("refs = %+v", refs)
	}
	out, err := parseAntigravity(refs[0], true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Session.Title != "Ship the app" || out.Session.Model != "gemini-4-neon-medium" ||
		out.Session.Prompts != 1 || out.Session.Tools != 1 || out.Session.TokensIn != 160 ||
		out.Session.TokensOut != 25 {
		t.Fatalf("session = %+v prompts=%q", out.Session, out.Prompts)
	}
	if out.Prompts[0] != "Build the app" {
		t.Fatalf("prompt = %q", out.Prompts[0])
	}
	if len(out.Events) != 4 || out.Events[2].Summary != "/tmp/app/main.go" ||
		out.Events[2].Output != "package main" || out.Events[2].Status != "ok" {
		t.Fatalf("events = %+v", out.Events)
	}
}

func TestAntigravityTitles(t *testing.T) {
	base := t.TempDir()
	brain := filepath.Join(base, "brain")
	parentID := "11111111-1111-1111-1111-111111111111"
	sideID := "22222222-2222-2222-2222-222222222222"
	childID := "33333333-3333-3333-3333-333333333333"
	for _, id := range []string{parentID, sideID, childID} {
		dir := filepath.Join(brain, id, ".system_generated", "logs")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "transcript.jsonl"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(base, "annotations"), 0o755); err != nil {
		t.Fatal(err)
	}
	annotation := `title:"Parent" side_question_titles:{key:"` + sideID + `" value:"Side Chat"}`
	if err := os.WriteFile(filepath.Join(base, "annotations", parentID+".pbtxt"), []byte(annotation), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(brain, parentID, ".system_generated", "subagents")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sub := `{"conversationId":"` + childID + `","subagentDescriptor":{"typeName":"research","role":"Researcher"}}`
	if err := os.WriteFile(filepath.Join(subDir, childID+".json"), []byte(sub), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := listAntigravity(base)
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]string{}
	for _, ref := range refs {
		titles[ref.Key] = ref.TitleHint
	}
	if titles[parentID] != "Parent" || titles[sideID] != "Side Chat" || titles[childID] != "Researcher (research)" {
		t.Fatalf("titles = %v", titles)
	}
}

func TestSessionRowsKeepTheirHeight(t *testing.T) {
	a := fakeApp()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	active, ok := tt.Find("Build agent session log viewer desktop app")
	if !ok {
		t.Fatal("active row not found")
	}
	idle, ok := tt.Find("Interview notes")
	if !ok {
		t.Fatal("idle row not found")
	}
	if active.H != idle.H {
		t.Fatalf("row heights differ: active %.2f, idle %.2f", active.H, idle.H)
	}
}

func TestSettingsView(t *testing.T) {
	a := fakeApp()
	tt := ui.NewTesterWith(a.settingsView, 560, 620, ui.TesterOptions{Dark: true})
	for _, want := range []string{"APPEARANCE", "SOURCES", "DATA", "Open data folder"} {
		if !tt.HasText(want) {
			t.Fatalf("settings misses %q in\n%v", want, tt.Texts())
		}
	}
}

func TestAppearanceSwitch(t *testing.T) {
	a := fakeApp()
	a.themeMode = "dark"
	a.lib.ready = true
	a.lib.dir = t.TempDir()
	tt := ui.NewTesterWith(a.settingsView, 560, 620, ui.TesterOptions{Dark: true})
	if err := tt.Click("Silver"); err != nil {
		t.Fatal(err)
	}
	if a.themeMode != "light" {
		t.Fatalf("theme mode = %q", a.themeMode)
	}
}

func TestInlineSearchOpensBelowField(t *testing.T) {
	a := fakeApp()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	active, _ := tt.TextInputActive()
	if !active {
		t.Fatal("⌘K did not focus the inline prompt field")
	}
	if !tt.HasText("RECENT") {
		t.Fatalf("results did not open under the field:\n%v", tt.Texts())
	}
	tt.Type("xyz")
	tt.Frame()
	if a.paletteQuery != "xyz" {
		t.Fatalf("query = %q", a.paletteQuery)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.paletteQuery != "" {
		t.Fatalf("escape left query %q", a.paletteQuery)
	}
	if tt.HasText("RECENT") {
		t.Fatal("escape left the results open")
	}
}

func TestInlineSearchPicksHit(t *testing.T) {
	a := fakeApp()
	a.paletteQuery = "mygo"
	a.paletteHits = []SearchHit{{
		SessionID: "codex:test", Agent: AgentCodex, Title: "Unique search hit",
		Snippet: "Use mygo for the shell", At: time.Now(),
	}}
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !tt.HasText("Unique search hit") {
		t.Fatalf("hit missing from the panel:\n%v", tt.Texts())
	}
	if err := tt.Click("Unique search hit"); err != nil {
		t.Fatal(err)
	}
	if a.selectedID != "codex:test" {
		t.Fatalf("selected = %q", a.selectedID)
	}
	if a.paletteQuery != "" || len(a.paletteHits) != 0 {
		t.Fatal("picking a hit left the search open")
	}
}

func TestMarkdownRendersAssistantReply(t *testing.T) {
	a := fakeApp()
	a.detail.Events = []Event{{
		Seq: 0, Kind: KindAssistant, At: time.Now(), Text: "# Build notes\n\n" +
			"Use **mygo** and `ui.RichText`.\n\n" +
			"- first item\n- second item\n\n" +
			"```go\nfmt.Println(\"hi\")\n```\n\n" +
			"| A | B |\n| - | - |\n| 1 | 2 |\n",
	}}
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	for _, want := range []string{"Build notes", "mygo", "ui.RichText", "first item", "second item", "fmt.Println", "A", "1"} {
		if !tt.HasText(want) {
			t.Fatalf("markdown misses %q in\n%v", want, tt.Texts())
		}
	}
}

func TestTimelineTOC(t *testing.T) {
	a := fakeApp()
	start := time.Now()
	a.detail.Session.Prompts = 12
	a.detail.Events = nil
	for i := range 12 {
		seq := i * 2
		a.detail.Events = append(a.detail.Events,
			Event{Seq: seq, Kind: KindPrompt, At: start.Add(time.Duration(i) * time.Minute), Text: fmt.Sprintf("Question %d.", i+1)},
			Event{Seq: seq + 1, Kind: KindAssistant, At: start.Add(time.Duration(i)*time.Minute + 30*time.Second), Text: fmt.Sprintf("Answer %d.", i+1)},
		)
	}
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	if !tt.HasText("Timeline contents") {
		t.Fatalf("TOC rail missing in\n%v", tt.Texts())
	}
	box, ok := tt.Find("Timeline contents")
	if !ok {
		t.Fatal("TOC rail has no bounds")
	}
	tt.Move(box.X+box.W/2, box.Y+box.H*0.55)
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("PROMPT") {
		t.Fatalf("scrubber preview missing in\n%v", tt.Texts())
	}
	if err := tt.Click("Timeline contents"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	first, _ := a.timeline.Visible()
	if first == 0 {
		t.Fatalf("TOC did not scroll: first row %d", first)
	}
}

func TestEveryAgentHasALogo(t *testing.T) {
	for _, def := range agents {
		if agentLogo(def.Kind) == nil {
			t.Errorf("%s has no brand mark", def.Kind)
		}
	}
}

func TestSearchReopensOnFieldClick(t *testing.T) {
	a := fakeApp()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("RECENT") {
		t.Fatal("escape left the search open")
	}
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("RECENT") {
		t.Fatalf("clicking the field did not reopen the results:\n%v", tt.Texts())
	}
}

func TestSearchRowHoverKeepsHeight(t *testing.T) {
	a := fakeApp()
	a.paletteQuery = "xy"
	a.paletteHits = []SearchHit{
		{SessionID: "omp:test", Agent: AgentOMP, Title: "Alpha hit", Snippet: "first", At: time.Now()},
		{SessionID: "codex:test", Agent: AgentCodex, Title: "Beta hit", Snippet: "second", At: time.Now()},
	}
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	alpha, ok := tt.Find("Alpha hit")
	if !ok {
		t.Fatal("first hit not found")
	}
	before, ok := tt.Find("Beta hit")
	if !ok {
		t.Fatal("second hit not found")
	}
	tt.Move(alpha.X+8, alpha.Y+alpha.H/2)
	tt.Frame()
	after, ok := tt.Find("Beta hit")
	if !ok {
		t.Fatal("second hit disappeared on hover")
	}
	if after.Y != before.Y {
		t.Fatalf("hover moved the next row: %.2f → %.2f", before.Y, after.Y)
	}
}

func TestExactNum(t *testing.T) {
	cases := map[int64]string{
		0:       "0",
		999:     "999",
		1000:    "1,000",
		10000:   "10,000",
		1234567: "1,234,567",
		-1200:   "-1,200",
	}
	for n, want := range cases {
		if got := exactNum(n); got != want {
			t.Errorf("exactNum(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestTurnSummary(t *testing.T) {
	events := []Event{
		{Kind: KindPrompt, Seq: 0},
		{Kind: KindThinking, Seq: 1},
		{Kind: KindTool, Seq: 2},
		{Kind: KindTool, Seq: 3},
		{Kind: KindAssistant, Seq: 4},
		{Kind: KindPrompt, Seq: 5},
		{Kind: KindAssistant, Seq: 6},
	}
	turns := conversationTurns(events)
	if len(turns) != 2 {
		t.Fatalf("turns = %d", len(turns))
	}
	if turns[0].prompt == nil || len(turns[0].events) != 4 {
		t.Fatalf("first turn = %+v", turns[0])
	}
	if got := turnSummary(turns[0].events); got != "1 reply, 2 operations, 1 thought" {
		t.Fatalf("summary = %q", got)
	}
	if turns[1].prompt == nil || len(turns[1].events) != 1 {
		t.Fatalf("second turn = %+v", turns[1])
	}
}

func TestToolRunFolds(t *testing.T) {
	a := fakeApp()
	start := time.Now()
	a.detail.Events = nil
	for i := range 5 {
		a.detail.Events = append(a.detail.Events, Event{
			Seq: i, Kind: KindTool, At: start.Add(time.Duration(i) * time.Second),
			Tool: "bash", Summary: "Step " + string(rune('A'+i)), Status: "ok",
		})
	}
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	if !tt.HasText("5 operations") {
		t.Fatalf("run not folded:\n%v", tt.Texts())
	}
	if tt.HasText("Step A") {
		t.Fatal("folded run leaked a row summary")
	}
	if err := tt.Click("5 operations"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Step A") {
		t.Fatalf("opening the run did not restore its rows:\n%v", tt.Texts())
	}
}

// The Codex app writes one conversation across rollouts that share its
// thread ID; ctx-box reads them as one session, not several.
func TestCodexThreadGrouping(t *testing.T) {
	dir := t.TempDir()
	const tid = "01a11c56-264d-7530-b783-2a5ef9a001ef"
	home := t.TempDir()
	t.Setenv("HOME", home)
	index := filepath.Join(home, ".codex", "session_index.jsonl")
	if err := os.MkdirAll(filepath.Dir(index), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(index, []byte(`{"id":"`+tid+`","thread_name":"简历回答 生成"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeRollout := func(name, at, marker string) {
		path := filepath.Join(dir, name)
		lines := strings.Join([]string{
			`{"timestamp":"` + at + `","type":"session_meta","payload":{"id":"` + tid + `","cwd":"/tmp/proj"}}`,
			`{"timestamp":"` + at + `","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + marker + `"}]}}`,
			`{"timestamp":"` + at + `","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}}`,
		}, "\n")
		if err := os.WriteFile(path, []byte(lines), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeRollout("rollout-2026-10-09T15-22-47-"+tid+"_01a11f8b-05af-7482-a47c-2259f10e10a4.jsonl", "2026-10-09T15:22:47Z", "OCT_MARKER")
	writeRollout("rollout-2026-11-25T15-43-56-"+tid+"_01a211a9-47ab-72c2-8be0-525c6c658c5b.jsonl", "2026-11-25T15:43:56Z", "NOV_MARKER")

	refs, err := listCodex(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || len(refs[0].Paths) != 2 || refs[0].Key != tid {
		t.Fatalf("grouping = %+v", refs)
	}
	if refs[0].TitleHint != "简历回答 生成" {
		t.Fatalf("title hint = %q", refs[0].TitleHint)
	}
	out, err := parseCodex(refs[0], true)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []string
	for _, e := range out.Events {
		if e.Kind == KindPrompt {
			prompts = append(prompts, e.Text)
		}
	}
	if len(prompts) != 2 || !strings.Contains(strings.Join(prompts, "|"), "OCT_MARKER") || !strings.Contains(strings.Join(prompts, "|"), "NOV_MARKER") {
		t.Fatalf("merged prompts = %v", prompts)
	}
	if out.Session.Prompts != 2 || out.Session.Start.Month() != time.October || out.Session.End.Month() != time.November {
		t.Fatalf("merged session = %+v", out.Session)
	}
	if out.Session.Title != "简历回答 生成" {
		t.Fatalf("merged title = %q", out.Session.Title)
	}
	if out.Session.Cwd != "/tmp/proj" {
		t.Fatalf("merged cwd = %q", out.Session.Cwd)
	}
}

// A long timeline compresses the scrubber to the visible height instead of
// letting its tail fall below the pane.
func TestTimelineTOCFitsManyPrompts(t *testing.T) {
	a := fakeApp()
	start := time.Now().Add(-5 * time.Hour)
	a.detail.Events = nil
	for i := 0; i < 1000; i++ {
		at := start.Add(time.Duration(i) * time.Minute)
		a.detail.Events = append(a.detail.Events,
			Event{Seq: i * 2, Kind: KindPrompt, At: at, Text: "Question about the archive"},
			Event{Seq: i*2 + 1, Kind: KindAssistant, At: at.Add(time.Second), Text: "ok"})
	}
	a.detail.Session.Prompts = 1000
	a.detail.Session.Tools = 0
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	tt.Advance(10000000)
	box, ok := tt.Find("Timeline contents")
	if !ok {
		t.Fatal("TOC rail missing")
	}
	if box.H > 780 {
		t.Fatalf("rail height %v exceeds the pane", box.H)
	}
}

// Picking a search hit scrolls the timeline to the prompt that matched.
func TestSearchScrollsToPrompt(t *testing.T) {
	a := fakeApp()
	start := time.Now().Add(-time.Hour)
	a.detail.Events = nil
	for i := 0; i < 60; i++ {
		at := start.Add(time.Duration(i) * time.Minute)
		text := fmt.Sprintf("Question %d", i)
		if i == 50 {
			text = "TARGET_PROMPT"
		}
		a.detail.Events = append(a.detail.Events,
			Event{Seq: i * 2, Kind: KindPrompt, At: at, Text: text},
			Event{Seq: i*2 + 1, Kind: KindAssistant, At: at.Add(time.Second), Text: "ok"})
	}
	a.filter = 0
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	tt.Advance(10000000)
	a.scrollToPrompt("TARGET_PROMPT")
	tt.Frame()
	first, last := a.timeline.Visible()
	if first > 100 || last < 100 || !tt.HasText("TARGET_PROMPT") {
		t.Fatalf("target prompt not visible: rows %d..%d", first, last)
	}
}

func TestSortEventsChronologically(t *testing.T) {
	base := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	events := []Event{
		{Seq: 0, Kind: KindAssistant, At: base.Add(time.Minute), Text: "later"},
		{Seq: 1, Kind: KindPrompt, At: base, Text: "earlier"},
	}
	sortEventsChronologically(events)
	if events[0].Text != "earlier" || events[1].Text != "later" {
		t.Fatalf("order = %+v", events)
	}
	if events[0].Seq != 0 || events[1].Seq != 1 {
		t.Fatalf("seq = %d, %d", events[0].Seq, events[1].Seq)
	}
}

func TestWhenLabel(t *testing.T) {
	now := time.Now()
	if got := whenLabel(now); len(got) != 5 || !strings.Contains(got, ":") {
		t.Fatalf("today = %q", got)
	}
	past := now.AddDate(0, 0, -2)
	if got := whenLabel(past); strings.Contains(got, ":") || got == "" {
		t.Fatalf("past = %q", got)
	}
}

// A copied reply shows a check (its label says Copied) instead of the copy
// affordance, until the state clears.
func TestCopyShowsCheck(t *testing.T) {
	a := fakeApp()
	a.filter = 1
	a.copiedKey = "reply/2"
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	tt.Advance(10000000)
	if _, ok := tt.Find("Copied"); !ok {
		t.Fatalf("copied check missing:\n%v", tt.Texts())
	}
}

// A delete backs the session up before moving it out of the agent's store.
func TestBackupSession(t *testing.T) {
	src := t.TempDir()
	file := filepath.Join(src, "a.jsonl")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(src, "msgs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "m1.json"), []byte("m"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	path, err := backupSessionTo(out, "codex:thread", []string{file, dir})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["a.jsonl"] || !names["msgs/m1.json"] {
		t.Fatalf("zip entries = %v", names)
	}
}

// A migration never rewrites an auxiliary file the agent already has.
func TestWriteAuxFileKeepsExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".project_root")
	if err := os.WriteFile(path, []byte("/old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeAuxFile(path, "/new\n"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "/old\n" {
		t.Fatalf("aux file = %q", b)
	}
}
