package main

import "time"

// Agent kinds, the identifiers shared by the backend and the page.
const (
	AgentClaude      = "claude"
	AgentCodex       = "codex"
	AgentGemini      = "gemini"
	AgentCursor      = "cursor"
	AgentOMP         = "omp"
	AgentCopilot     = "copilot"
	AgentOpenCode    = "opencode"
	AgentContinue    = "continue"
	AgentCline       = "cline"
	AgentAntigravity = "antigravity"
)

// SourceInfo describes an agent's session store and how much it holds.
type SourceInfo struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Root     string `json:"root"`
	Found    bool   `json:"found"`
	Sessions int    `json:"sessions"`
	Bytes    int64  `json:"bytes"`
	Note     string `json:"note,omitempty"`
}

// Session is one conversation an agent recorded.
type Session struct {
	ID           string    `json:"id"`
	Agent        string    `json:"agent"`
	AgentName    string    `json:"agentName"`
	Title        string    `json:"title"`
	Preview      string    `json:"preview"`
	Cwd          string    `json:"cwd"`
	Model        string    `json:"model"`
	Models       []string  `json:"models,omitempty"`
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	Prompts      int       `json:"prompts"`
	Tools        int       `json:"tools"`
	Steps        int       `json:"steps"`
	TokensIn     int64     `json:"tokensIn"`
	TokensOut    int64     `json:"tokensOut"`
	Path         string    `json:"path"`
	Paths        []string  `json:"paths,omitempty"`
	MigratedFrom string    `json:"migratedFrom,omitempty"`
}

// Event kinds in a session's timeline.
const (
	KindPrompt    = "prompt"
	KindAssistant = "assistant"
	KindThinking  = "thinking"
	KindTool      = "tool"
	KindResult    = "result"
	KindSystem    = "system"
)

// Event is one prompt, answer, operation or system note in a session.
type Event struct {
	Seq     int       `json:"seq"`
	Kind    string    `json:"kind"`
	At      time.Time `json:"at"`
	Text    string    `json:"text,omitempty"`
	Tool    string    `json:"tool,omitempty"`
	Summary string    `json:"summary,omitempty"`
	Input   string    `json:"input,omitempty"`
	Output  string    `json:"output,omitempty"`
	Status  string    `json:"status,omitempty"`
	Meta    string    `json:"meta,omitempty"`
}

// SessionDetail is a session with its full timeline.
type SessionDetail struct {
	Session Session `json:"session"`
	Events  []Event `json:"events"`
}

// Settings are what the page changes and the app keeps.
type Settings struct {
	Enabled  []string  `json:"enabled"`
	Scanned  bool      `json:"scanned"`
	Theme    string    `json:"theme"`
	Terminal string    `json:"terminal,omitempty"`
	LastScan time.Time `json:"lastScan"`
	Starred  []string  `json:"starred,omitempty"`
}

// ScanProgress is sent to the page while a scan runs.
type ScanProgress struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Current string `json:"current"`
	Phase   string `json:"phase"`
}

// SearchHit is a session whose prompts match a query.
type SearchHit struct {
	SessionID string    `json:"sessionId"`
	Agent     string    `json:"agent"`
	Title     string    `json:"title"`
	Prompt    string    `json:"prompt"`
	Snippet   string    `json:"snippet"`
	At        time.Time `json:"at"`
}

// AppState is what the view needs to draw the library.
type AppState struct {
	Sources   []SourceInfo `json:"sources"`
	Sessions  []Session    `json:"sessions"`
	Settings  Settings     `json:"settings"`
	IndexedAt time.Time    `json:"indexedAt"`
}
