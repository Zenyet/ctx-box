package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAuthLine(t *testing.T) {
	if got := authLine(authEntry{}); got != "Not connected" {
		t.Fatalf("empty = %q", got)
	}
	oauth := authEntry{OK: true, Kind: "oauth", Account: "a@b.c", Detail: "Free plan"}
	if got := authLine(oauth); got != "a@b.c · Free plan" {
		t.Fatalf("oauth = %q", got)
	}
	key := authEntry{OK: true, Kind: "api-key", Detail: "KIMI_API_KEY"}
	if got := authLine(key); got != "API key · KIMI_API_KEY" {
		t.Fatalf("api key = %q", got)
	}
}

func TestKeychainAccount(t *testing.T) {
	out := "keychain: \"x\"\n    \"acct\"<blob>=\"zy\"\n    \"svce\"<blob>=\"Claude Code-credentials\""
	if got := keychainAccount(out); got != "zy" {
		t.Fatalf("account = %q", got)
	}
}

func TestJWTClaims(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"x@y.z","exp":123}`))
	claims := jwtClaims("a." + payload + ".c")
	if claims == nil || claims["email"] != "x@y.z" {
		t.Fatalf("claims = %v", claims)
	}
}

func TestSettingsAccountsRenders(t *testing.T) {
	a := fakeApp()
	a.authsLoaded = true
	a.auths = []authEntry{
		{ID: "anthropic", Name: "Anthropic", Product: "Claude Code", OK: true, Account: "zy", Detail: "Claude Code · keychain", Path: "/tmp/auth.json"},
		{ID: "moonshot", Name: "Moonshot", Product: "Kimi", Monogram: "KM", Detail: "Not connected"},
	}
	tt := ui.NewTesterWith(a.settingsView, 560, 900, ui.TesterOptions{Dark: true})
	tt.Advance(10000000)
	for _, want := range []string{"ACCOUNTS", "Anthropic", "Moonshot", "Not connected", "Connected", "View auth file"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in\n%v", want, strings.Join(tt.Texts(), " | "))
		}
	}
}

// openAIAuth reads the Codex auth file, its path, the account from the
// id_token and the plan, without touching the token itself.
func TestOpenAIAuthFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"x@y.z","name":"roy","https://api.openai.com/auth":{"chatgpt_plan_type":"free"}}`))
	token := "a." + payload + ".c"
	doc := `{"auth_mode":"chatgpt","OPENAI_API_KEY":null,"tokens":{"id_token":"` + token + `"}}`
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	e := openAIAuth()
	if !e.OK || e.Account != "x@y.z" || e.Detail != "Free plan" || e.Path == "" {
		t.Fatalf("auth = %+v", e)
	}
}

func TestAuthPreviewRedacts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(path, []byte(`{"access_token":"SECRET_TOKEN","email":"x@y.z"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	body := authPreviewText(authEntry{Path: path})
	if strings.Contains(body, "SECRET_TOKEN") {
		t.Fatalf("token leaked:\n%s", body)
	}
	if !strings.Contains(body, "<redacted>") || !strings.Contains(body, "x@y.z") {
		t.Fatalf("preview = %s", body)
	}
	if y := redactYAML("providers:\n  kimi:\n    apiKey: sk-SECRET\n"); strings.Contains(y, "sk-SECRET") {
		t.Fatalf("yaml leaked:\n%s", y)
	}
}

func TestAuthPreviewModal(t *testing.T) {
	a := fakeApp()
	a.authPreviewOpen = true
	a.authPreviewTitle = "OpenAI · Codex"
	a.authPreviewPath = "/tmp/auth.json"
	a.authPreviewBody = "{\n  \"access_token\": \"<redacted>\"\n}"
	tt := ui.NewTesterWith(a.settingsView, 560, 900, ui.TesterOptions{Dark: true})
	tt.Advance(10000000)
	for _, want := range []string{"AUTH FILE", "Secrets are masked here.", "OpenAI · Codex"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q", want)
		}
	}
}
