package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"ctx-box/locales"
)

// authEntry is one commercial AI account as ctx-box can see it on this
// machine: whether a CLI or app holds a login, and the non-secret facts it
// shows (account, plan, which key source).
type authEntry struct {
	ID       string
	Name     string
	Product  string
	Monogram string
	Kind     string // "oauth", "api-key", or ""
	Account  string
	Detail   string
	Path     string
	OK       bool
}

// detectAuths reads the local login state of the commercial AI tools this
// machine can carry. It never returns or prints a token or key.
func detectAuths() []authEntry {
	omp := ompProviders()
	return []authEntry{
		anthropicAuth(),
		openAIAuth(),
		googleAuth(),
		moonshotAuth(omp),
		zhipuAuth(omp),
		deepseekAuth(omp),
		qwenAuth(omp),
		openRouterAuth(omp),
		xaiAuth(omp),
		githubAuth(),
	}
}

// envOrOMP finds a provider key in the environment, else in the providers
// OMP was configured with (models.yml). It never reads the key's value.
func envOrOMP(id, name, product, monogram string, omp map[string]string, names ...string) authEntry {
	e := newAuth(id, name, product, monogram)
	if n := envKey(names...); n != "" {
		e.OK, e.Kind, e.Detail = true, "api-key", n
		return e
	}
	if p, ok := omp[id]; ok {
		e.OK, e.Kind, e.Detail = true, "api-key", "OMP · "+p
		e.Path = homePath(".omp", "agent", "models.yml")
	}
	return e
}

// ompProviders lists the OMP providers that carry an apiKey, keyed by the
// commercial AI id they serve.
func ompProviders() map[string]string {
	out := map[string]string{}
	data := readFileString(homePath(".omp", "agent", "models.yml"))
	if data == "" {
		return out
	}
	inProviders := false
	provider := ""
	hasKey := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		trim := strings.TrimRight(line, " ")
		if strings.TrimSpace(trim) == "providers:" {
			inProviders = true
			continue
		}
		if !inProviders {
			continue
		}
		if strings.HasPrefix(trim, "  ") && !strings.HasPrefix(trim, "    ") && strings.HasSuffix(strings.TrimSpace(trim), ":") {
			provider = strings.TrimSuffix(strings.TrimSpace(trim), ":")
			continue
		}
		if provider != "" && strings.HasPrefix(strings.TrimSpace(trim), "apiKey:") {
			v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(trim), "apiKey:"))
			if v != "" && !strings.HasPrefix(v, "#") && v != "''" && v != `""` && v != "null" {
				hasKey[provider] = true
			}
		}
	}
	for p, ok := range hasKey {
		if !ok {
			continue
		}
		if id := ompProviderID(p); id != "" {
			out[id] = p
		}
	}
	return out
}

func ompProviderID(p string) string {
	n := strings.ToLower(p)
	switch {
	case strings.Contains(n, "moonshot") || strings.Contains(n, "kimi"):
		return "moonshot"
	case strings.Contains(n, "zhipu") || strings.Contains(n, "glm"):
		return "zhipu"
	case strings.Contains(n, "deepseek"):
		return "deepseek"
	case strings.Contains(n, "dashscope") || strings.Contains(n, "qwen"):
		return "qwen"
	case strings.Contains(n, "openrouter"):
		return "openrouter"
	case strings.Contains(n, "xai") || strings.Contains(n, "grok"):
		return "xai"
	}
	return ""
}

func newAuth(id, name, product, monogram string) authEntry {
	return authEntry{ID: id, Name: name, Product: product, Monogram: monogram, Detail: "Not connected"}
}

func anthropicAuth() authEntry {
	e := newAuth("anthropic", "Anthropic", "Claude Code", "CL")
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("security", "find-generic-password", "-s", "Claude Code-credentials").Output()
		if err == nil {
			e.OK = true
			e.Kind = "oauth"
			e.Account = keychainAccount(string(out))
			e.Detail = "Claude Code · keychain"
			return e
		}
	}
	if path := homePath(".claude", ".credentials.json"); readFileString(path) != "" {
		e.OK = true
		e.Kind = "oauth"
		e.Detail = "Claude Code"
		e.Path = path
	}
	return e
}

func openAIAuth() authEntry {
	e := newAuth("openai", "OpenAI", "Codex", "OA")
	path := homePath(".codex", "auth.json")
	data := readFileString(path)
	if data == "" {
		return e
	}
	e.Path = path
	var doc struct {
		AuthMode string  `json:"auth_mode"`
		APIKey   *string `json:"OPENAI_API_KEY"`
		Tokens   struct {
			IDToken string `json:"id_token"`
		} `json:"tokens"`
	}
	if json.Unmarshal([]byte(data), &doc) != nil {
		return e
	}
	if doc.APIKey != nil && strings.TrimSpace(*doc.APIKey) != "" {
		e.OK, e.Kind, e.Detail = true, "api-key", "OPENAI_API_KEY"
		return e
	}
	if claims := jwtClaims(doc.Tokens.IDToken); claims != nil {
		e.OK = true
		e.Kind = "oauth"
		if v, ok := claims["email"].(string); ok {
			e.Account = v
		}
		if v, ok := claims["name"].(string); ok && e.Account == "" {
			e.Account = v
		}
		if auth, ok := claims["https://api.openai.com/auth"].(map[string]any); ok {
			if plan, ok := auth["chatgpt_plan_type"].(string); ok && plan != "" {
				e.Detail = titleCase(plan) + " plan"
			}
		}
		if e.Detail == "Not connected" && doc.AuthMode != "" {
			e.Detail = titleCase(doc.AuthMode)
		}
		return e
	}
	if doc.AuthMode != "" {
		e.OK, e.Kind, e.Detail = true, "oauth", titleCase(doc.AuthMode)
	}
	return e
}

func googleAuth() authEntry {
	e := newAuth("google", "Google", "Gemini CLI", "GM")
	if path := homePath(".gemini", "oauth_creds.json"); readFileString(path) != "" {
		var doc struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		}
		if data := readFileString(path); json.Unmarshal([]byte(data), &doc) == nil && (doc.AccessToken != "" || doc.RefreshToken != "") {
			e.OK, e.Kind, e.Detail = true, "oauth", "Gemini CLI"
			e.Path = path
			return e
		}
	}
	if name := envKey("GEMINI_API_KEY", "GOOGLE_API_KEY"); name != "" {
		e.OK, e.Kind, e.Detail = true, "api-key", name
	}
	return e
}

func moonshotAuth(omp map[string]string) authEntry {
	return envOrOMP("moonshot", "Moonshot", "Kimi", "KM", omp, "MOONSHOT_API_KEY", "KIMI_API_KEY")
}

func zhipuAuth(omp map[string]string) authEntry {
	return envOrOMP("zhipu", "Zhipu", "GLM", "GL", omp, "ZHIPUAI_API_KEY", "ZHIPU_API_KEY", "GLM_API_KEY")
}

func deepseekAuth(omp map[string]string) authEntry {
	return envOrOMP("deepseek", "DeepSeek", "DeepSeek", "DS", omp, "DEEPSEEK_API_KEY")
}

func qwenAuth(omp map[string]string) authEntry {
	return envOrOMP("qwen", "Alibaba", "Qwen", "QW", omp, "DASHSCOPE_API_KEY", "QWEN_API_KEY")
}

func openRouterAuth(omp map[string]string) authEntry {
	return envOrOMP("openrouter", "OpenRouter", "OpenRouter", "OR", omp, "OPENROUTER_API_KEY")
}

func xaiAuth(omp map[string]string) authEntry {
	return envOrOMP("xai", "xAI", "Grok", "xAI", omp, "XAI_API_KEY")
}

func githubAuth() authEntry {
	e := newAuth("github", "GitHub", "Copilot CLI", "GH")
	if name := envKey("COPILOT_GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"); name != "" {
		e.OK, e.Kind, e.Detail = true, "api-key", name
	}
	return e
}

// jwtClaims decodes the payload of a JWT, which is all the login metadata
// ctx-box reads: no signature check, no token echoed.
func jwtClaims(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims map[string]any
	if json.Unmarshal(payload, &claims) != nil {
		return nil
	}
	return claims
}

// keychainAccount reads the account name from `security`'s item metadata,
// which prints attributes, not the password.
func keychainAccount(out string) string {
	const marker = `"acct"<blob>=`
	i := strings.Index(out, marker)
	if i < 0 {
		return ""
	}
	rest := strings.TrimPrefix(out[i+len(marker):], `"`)
	if j := strings.IndexByte(rest, '"'); j >= 0 {
		return rest[:j]
	}
	return ""
}

func envKey(names ...string) string {
	for _, n := range names {
		if strings.TrimSpace(os.Getenv(n)) != "" {
			return n
		}
	}
	return ""
}

func titleCase(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// openAuthPreview shows the local auth file with its secrets masked, so
// its shape is legible without leaking a token or key.
func (a *app) openAuthPreview(e authEntry) {
	a.authPreviewOpen = true
	a.authPreviewTitle = e.Name + " · " + e.Product
	a.authPreviewPath = e.Path
	a.authPreviewBody = authPreviewText(e)
}

func authPreviewText(e authEntry) string {
	if e.Path == "" {
		if strings.Contains(strings.ToLower(e.Detail), "keychain") {
			return locales.T("Stored in the macOS Keychain as \"Claude Code-credentials\".\n\nThe login is held by the system; ctx-box reads only its account metadata.")
		}
		if e.Kind == "api-key" && e.Detail != "" {
			return locales.Tf("The key comes from %s.\n\nIts value is never shown.", e.Detail)
		}
		return locales.T("This login is held by the app itself; there is no local file ctx-box can read.")
	}
	data := readFileString(e.Path)
	if data == "" {
		return locales.T("The auth file is no longer readable.")
	}
	var v any
	if json.Unmarshal([]byte(data), &v) == nil {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(redactJSON(v)); err == nil {
			return capPreview(strings.TrimRight(buf.String(), "\n"))
		}
	}
	return capPreview(redactYAML(data))
}

func capPreview(s string) string {
	const limit = 12000
	if len(s) > limit {
		return s[:limit] + "\n…"
	}
	return s
}

func redactJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			switch val.(type) {
			case map[string]any, []any:
				// Keep the structure of a token bag; redact its leaves.
				out[k] = redactJSON(val)
			default:
				if secretKey(k) {
					out[k] = "<redacted>"
				} else {
					out[k] = val
				}
			}
		}
		return out
	case []any:
		for i := range x {
			x[i] = redactJSON(x[i])
		}
		return x
	}
	return v
}

func secretKey(k string) bool {
	k = strings.ToLower(k)
	for _, s := range []string{"token", "key", "secret", "password", "cookie", "credential", "session"} {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// redactYAML masks key/token/secret values in a YAML file, keeping the
// structure and all other lines.
func redactYAML(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		lower := strings.ToLower(trim)
		if !(strings.HasPrefix(lower, "apikey:") || strings.HasPrefix(lower, "token:") ||
			strings.HasPrefix(lower, "secret:") || strings.HasPrefix(lower, "password:")) {
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
		key := strings.TrimSpace(strings.SplitN(trim, ":", 2)[0])
		lines[i] = indent + key + ": <redacted>"
	}
	return strings.Join(lines, "\n")
}
