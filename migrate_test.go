package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func migrationFixture() SessionDetail {
	start := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	return SessionDetail{
		Session: Session{
			ID: "cursor:fixture", Agent: AgentCursor, AgentName: "Cursor",
			Title: "Port the history", Cwd: "/Users/zy/Projects/sample",
			Model: "gemini-2.5-pro", Start: start, End: start.Add(3 * time.Minute),
			Prompts: 1, Tools: 1, TokensIn: 1200, TokensOut: 80,
		},
		Events: []Event{
			{Seq: 0, Kind: KindPrompt, At: start, Text: "Move this history to another agent."},
			{Seq: 1, Kind: KindThinking, At: start.Add(time.Second), Text: "Keep the tool trace."},
			{Seq: 2, Kind: KindTool, At: start.Add(2 * time.Second), Tool: "bash",
				Input: `{"command":"ls"}`, Output: "a.txt", Status: "ok", Summary: "Listing files"},
			{Seq: 3, Kind: KindAssistant, At: start.Add(3 * time.Minute), Text: "Done."},
		},
	}
}

func TestMigrateRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, target := range migrateTargets {
		t.Run(target, func(t *testing.T) {
			detail := migrationFixture()
			path, _, err := writeMigratedSession(detail, target, "target-model")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(path, homePath()) {
				t.Fatalf("path %q is outside the test home", path)
			}
			ref := sessionRef{Kind: target, Path: path, CwdHint: detail.Session.Cwd}
			var out parsed
			switch target {
			case AgentClaude:
				out, err = parseClaude(ref, true)
			case AgentCodex:
				out, err = parseCodex(ref, true)
			case AgentOMP:
				out, err = parseOMP(ref, true)
			case AgentGemini:
				out, err = parseGemini(ref, true)
			case AgentCopilot:
				out, err = parseCopilot(ref, true)
			case AgentOpenCode:
				out, err = parseOpenCode(ref, true)
			}
			if err != nil {
				t.Fatal(err)
			}
			if target == AgentGemini || target == AgentCopilot {
				// These formats derive the title from the first prompt.
				if out.Session.Title == "" {
					t.Fatalf("title empty for %s", target)
				}
			} else if out.Session.Title != "Port the history" {
				t.Fatalf("title = %q", out.Session.Title)
			}
			if out.Session.Prompts != 1 || out.Session.Tools != 1 {
				t.Fatalf("summary = %+v", out.Session)
			}
			switch target {
			case AgentClaude, AgentCodex, AgentOMP:
				if out.Session.TokensIn != 1200 || out.Session.TokensOut != 80 {
					t.Fatalf("tokens = %d in / %d out", out.Session.TokensIn, out.Session.TokensOut)
				}
			}
			var prompt, assistant, tool, output bool
			for _, e := range out.Events {
				switch e.Kind {
				case KindPrompt:
					prompt = strings.Contains(e.Text, "Move this history")
				case KindAssistant:
					assistant = strings.Contains(e.Text, "Done.")
				case KindTool:
					tool = e.Tool == "bash" && e.Status == "ok"
					output = strings.Contains(e.Output, "a.txt")
				}
			}
			if !prompt || !assistant || !tool || !output {
				t.Fatalf("round trip lost content: %+v", out.Events)
			}
		})
	}
}

func TestMigrationContextMenus(t *testing.T) {
	a := fakeApp()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	if err := tt.RightClick("Claude Code"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hasMenuItem(tt.Menu(), "Migrate all to") {
		t.Fatalf("agent menu misses migration: %v", tt.Menu())
	}
	if err := tt.RightClick("Interview notes"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	menu := tt.Menu()
	if !hasMenuItem(menu, "Migrate to") || !hasMenuItem(menu, "Open session") {
		t.Fatalf("session menu misses migration: %v", menu)
	}
	if !hasMenuItem(menu, "Delete session") {
		t.Fatalf("session menu misses delete: %v", menu)
	}
}

func hasMenuItem(menu []string, label string) bool {
	for _, item := range menu {
		if item == label {
			return true
		}
	}
	return false
}

func TestMigrateDialog(t *testing.T) {
	a := fakeApp()
	a.state.Sessions = append(a.state.Sessions, Session{
		ID: "omp:test-2", Agent: AgentOMP, AgentName: "OMP", Title: "Another session",
		Cwd: "/Users/zy/Projects/ctx-box", Start: time.Now(),
	})
	a.openMigrate()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	for _, want := range []string{
		"Move history to another agent", "Claude Code", "Codex",
		"All 2 sessions", "PORTABLE HISTORY", "REVIEW",
	} {
		if !tt.HasText(want) {
			t.Fatalf("migration dialog misses %q in\n%v", want, tt.Texts())
		}
	}
	if a.migrateTarget != AgentCodex {
		t.Fatalf("default target = %q", a.migrateTarget)
	}
	if err := tt.Click("All 2 sessions"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.migrateScope != 1 {
		t.Fatalf("scope = %d", a.migrateScope)
	}
	if err := tt.Click("Migrate to Claude Code"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.migrateTarget != AgentClaude {
		t.Fatalf("selected target = %q", a.migrateTarget)
	}
}

func TestPromptSelectionUI(t *testing.T) {
	a := fakeApp()
	start := time.Now()
	a.detail.Session.Prompts = 3
	a.detail.Session.Tools = 1
	a.detail.Events = []Event{
		{Seq: 0, Kind: KindPrompt, At: start, Text: "First question."},
		{Seq: 1, Kind: KindAssistant, At: start.Add(time.Minute), Text: "First answer."},
		{Seq: 2, Kind: KindPrompt, At: start.Add(2 * time.Minute), Text: "Second question."},
		{Seq: 3, Kind: KindTool, At: start.Add(3 * time.Minute), Tool: "bash", Summary: "Listing", Status: "ok"},
		{Seq: 4, Kind: KindPrompt, At: start.Add(4 * time.Minute), Text: "Third question."},
	}
	a.openMigrate()
	tt := ui.NewTesterWith(a.view, 1440, 900, ui.TesterOptions{Dark: true})
	if !tt.HasText("3 of 3") || !tt.HasText("Third question.") {
		t.Fatalf("prompt picker missing in\n%v", tt.Texts())
	}
	if a.selectedPrompts() != 3 {
		t.Fatalf("selected = %d", a.selectedPrompts())
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.selectedPrompts() != 0 || !tt.HasText("0 of 3") || !tt.HasText("Select prompts") {
		t.Fatalf("clearing prompts: selected %d\n%v", a.selectedPrompts(), tt.Texts())
	}
	if _, prompts, _, _ := a.migrateTotals(); prompts != 0 {
		t.Fatalf("cleared totals: prompts %d", prompts)
	}
	if err := tt.Click("Select all"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.selectedPrompts() != 3 {
		t.Fatalf("selecting all: %d", a.selectedPrompts())
	}
	if _, prompts, ops, tokens := a.migrateTotals(); prompts != 3 || ops != 1 || tokens == 0 {
		t.Fatalf("selected totals: prompts %d ops %d tokens %d", prompts, ops, tokens)
	}
}

func TestFilterSelectedTurns(t *testing.T) {
	events := []Event{
		{Seq: 0, Kind: KindPrompt, Text: "keep"},
		{Seq: 1, Kind: KindAssistant, Text: "kept answer"},
		{Seq: 2, Kind: KindPrompt, Text: "drop"},
		{Seq: 3, Kind: KindTool, Tool: "bash"},
		{Seq: 4, Kind: KindPrompt, Text: "keep too"},
		{Seq: 5, Kind: KindAssistant, Text: "kept answer too"},
	}
	got := filterSelectedTurns(events, map[int]bool{0: true, 4: true})
	if len(got) != 4 {
		t.Fatalf("filtered = %+v", got)
	}
	for _, e := range got {
		if e.Seq == 2 || e.Seq == 3 {
			t.Fatalf("dropped turn leaked: %+v", e)
		}
	}
}

func TestMigrationPaths(t *testing.T) {
	t.Setenv("HOME", "/Users/zy")
	if got := claudeProjectSlug("/Users/zy/Projects/_tm"); got != "-Users-zy-Projects--tm" {
		t.Fatalf("claude slug = %q", got)
	}
	if got := ompProjectSlug("/Users/zy/Projects/ctx-box"); got != "-Projects-ctx-box" {
		t.Fatalf("omp slug = %q", got)
	}
}

// A migrated session keeps its provenance and its source models, so the
// list can mark it and the header keeps the model chips.
func TestMigrateMetadataRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	start := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	detail := SessionDetail{
		Session: Session{
			ID: "cursor:src", Agent: AgentCursor, AgentName: "Cursor", Title: "Provenance",
			Cwd: "/tmp/prov", Model: "m1", Models: []string{"m1", "m2"},
			Start: start, End: start.Add(time.Minute),
		},
		Events: []Event{
			{Seq: 0, Kind: KindPrompt, At: start, Text: "hello"},
			{Seq: 1, Kind: KindAssistant, At: start.Add(time.Second), Text: "hi"},
		},
	}
	for _, target := range migrateTargets {
		t.Run(target, func(t *testing.T) {
			path, _, err := writeMigratedSession(detail, target, "target-model")
			if err != nil {
				t.Fatal(err)
			}
			ref := sessionRef{Kind: target, Path: path, CwdHint: detail.Session.Cwd}
			var out parsed
			switch target {
			case AgentClaude:
				out, err = parseClaude(ref, true)
			case AgentCodex:
				out, err = parseCodex(ref, true)
			case AgentOMP:
				out, err = parseOMP(ref, true)
			case AgentGemini:
				out, err = parseGemini(ref, true)
			case AgentCopilot:
				out, err = parseCopilot(ref, true)
			case AgentOpenCode:
				out, err = parseOpenCode(ref, true)
			}
			if err != nil {
				t.Fatal(err)
			}
			if out.Session.MigratedFrom != AgentCursor {
				t.Fatalf("migratedFrom = %q", out.Session.MigratedFrom)
			}
			if len(out.Session.Models) != 2 || out.Session.Models[0] != "m1" || out.Session.Models[1] != "m2" {
				t.Fatalf("models = %v", out.Session.Models)
			}
		})
	}
}
