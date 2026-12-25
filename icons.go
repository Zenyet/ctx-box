package main

import (
	"embed"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed resources/brand/*.svg
var brandAssets embed.FS

// brandIcons are the agents' own marks, normalized to currentColor at
// 24×24 (or their native aspect) so a badge can tint them like any line
// icon. See .agents/skills/ctx-iconography for the drawing rules.
var brandIcons = loadBrandIcons()

func loadBrandIcons() map[string]*ui.SVG {
	names := []string{
		"claude", "codex", "gemini", "cursor", "omp",
		"copilot", "opencode", "continue", "cline", "antigravity",
	}
	out := make(map[string]*ui.SVG, len(names))
	for _, name := range names {
		b, err := brandAssets.ReadFile("resources/brand/" + name + ".svg")
		if err != nil {
			continue
		}
		out[name] = ui.MustParseSVG(b)
	}
	return out
}

// agentLogo is the brand mark of an agent, or nil when the agent has no
// mark and a monogram should stand in.
func agentLogo(kind string) *ui.SVG {
	switch kind {
	case AgentClaude:
		return brandIcons["claude"]
	case AgentCodex:
		return brandIcons["codex"]
	case AgentGemini:
		return brandIcons["gemini"]
	case AgentCursor:
		return brandIcons["cursor"]
	case AgentOMP:
		return brandIcons["omp"]
	case AgentCopilot:
		return brandIcons["copilot"]
	case AgentOpenCode:
		return brandIcons["opencode"]
	case AgentContinue:
		return brandIcons["continue"]
	case AgentCline:
		return brandIcons["cline"]
	case AgentAntigravity:
		return brandIcons["antigravity"]
	}
	return nil
}

// menuIconCache holds the menu icon of each agent's logo, drawn once.
var menuIconCache = map[string]*mygo.MenuIcon{}

// agentMenuIcon returns a menu icon for an agent's logo: a template image
// tinted by agentColor for monochrome marks, and OMP's multicolor mark in
// its own gradient. It is drawn once and reused, as menu icons should be.
func agentMenuIcon(kind string) *mygo.MenuIcon {
	if icon, ok := menuIconCache[kind]; ok {
		return icon
	}
	logo := agentLogo(kind)
	if logo == nil {
		return nil
	}
	icon, err := mygo.NewMenuIconSVG(logo, kind != AgentOMP)
	if err != nil {
		return nil
	}
	menuIconCache[kind] = icon
	return icon
}

// hoverProgress animates a 0→1 hover amount over one frame budget; use it
// on the element that owns the state, then scale or tint with the result.
func hoverProgress(e ui.Element, key string, on bool) float32 {
	target := float32(0)
	if on {
		target = 1
	}
	return e.AnimateWith("hover/"+key, target, 140*time.Millisecond, ui.EaseOut)
}

// spinProgress turns a full circle: the refresh affordance spins once as
// the pointer enters, with the same keyed animation as the other icons.
func spinProgress(e ui.Element, key string, on bool) float32 {
	target := float32(0)
	if on {
		target = 1
	}
	return e.AnimateWith("spin/"+key, target, 420*time.Millisecond, ui.EaseInOut)
}

// --- line icons: 16×16, currentColor, 1.3–1.4 stroke ---

var (
	iconSearch  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><circle cx="7" cy="7" r="4.4"/><path d="M10.4 10.4 14 14"/></svg>`))
	iconClose   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><path d="M4 4l8 8M12 4l-8 8"/></svg>`))
	iconChevron = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="m6 4 4 4-4 4"/></svg>`))
	iconFolder  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><path d="M2.5 5.3a1 1 0 0 1 1-1h3l1.4 1.6h4.6a1 1 0 0 1 1 1v5.4a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1z"/></svg>`))
	iconRefresh = ui.MustParseSVG([]byte(`<svg viewBox="0 0 256 256" fill="none" xmlns="http://www.w3.org/2000/svg"><path fill="currentColor" d="M244 56v48a12 12 0 0 1-12 12h-48a12 12 0 1 1 0-24h17.1l-19-17.38c-.13-.12-.26-.24-.38-.37A76 76 0 1 0 127 204h1a75.53 75.53 0 0 0 52.15-20.72a12 12 0 0 1 16.49 17.45A99.45 99.45 0 0 1 128 228h-1.37a100 100 0 1 1 71.88-170.94L220 76.72V56a12 12 0 0 1 24 0"/></svg>`))
	iconSun     = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"><circle cx="8" cy="8" r="3"/><path d="M8 1.5v1.6M8 12.9v1.6M1.5 8h1.6M12.9 8h1.6M3.4 3.4l1.1 1.1M11.5 11.5l1.1 1.1M12.6 3.4l-1.1 1.1M4.5 11.5l-1.1 1.1"/></svg>`))
	iconMoon    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><path d="M13 9.6A5.4 5.4 0 0 1 6.4 3a5.3 5.3 0 1 0 6.6 6.6z"/></svg>`))
	iconTerm    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="12" height="10" rx="1.6"/><path d="m5 7 2 1.6L5 10.2M8.6 10.5h2.4"/></svg>`))
	iconCopy    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><rect x="5" y="5" width="7.5" height="8.5" rx="1.2"/><path d="M10 3.5H4.5a1 1 0 0 0-1 1V10"/></svg>`))
	iconCheck   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m3.5 8.5 3 3 6-6"/></svg>`))
	iconGear    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.6 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.6a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`))
	iconMessage = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><path d="M2.5 3.5h11v7.4H7.4L4 13.3v-2.4H2.5z"/><path d="M5 6.2h6M5 8.4h4" stroke-linecap="round"/></svg>`))
	iconSmile   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"><circle cx="8" cy="8" r="5.9"/><path d="M5.9 6.5h.01M10.1 6.5h.01" stroke-width="1.9"/><path d="M5.5 9.2c.6 1.15 1.45 1.75 2.5 1.75s1.9-.6 2.5-1.75"/></svg>`))
	iconSpark   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.2 9.4 6.6 13.8 8 9.4 9.4 8 13.8 6.6 9.4 2.2 8 6.6 6.6z"/></svg>`))
	iconFile    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><path d="M4 2.5h5l3 3v8H4z"/><path d="M9 2.5v3h3" stroke-linecap="round"/></svg>`))
	iconPencil  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><path d="M10.8 2.6 13.4 5.2 5.9 12.7 2.6 13.4 3.3 10.1z"/><path d="M9.4 4.1 11.9 6.6" stroke-linecap="round"/></svg>`))
	iconGlobe   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><circle cx="8" cy="8" r="5.6"/><path d="M2.4 8h11.2M8 2.4c3.2 3.2 3.2 8 0 11.2M8 2.4c-3.2 3.2-3.2 8 0 11.2"/></svg>`))
	iconInfo    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"><circle cx="8" cy="8" r="5.6"/><path d="M8 7.2v4M8 4.9v.2"/></svg>`))
	iconMigrate = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 5.5h10M9.5 2.5l3 3-3 3M13.5 10.5h-10M6.5 7.5l-3 3 3 3"/></svg>`))
	iconList    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 4h8M5.5 8h8M5.5 12h8"/><path d="M2.8 4h.1M2.8 8h.1M2.8 12h.1"/></svg>`))
	iconMonitor = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><rect x="2" y="3" width="12" height="8.5" rx="1.2"/><path d="M6 14h4M8 11.5V14" stroke-linecap="round"/></svg>`))
	iconAsk        = ui.MustParseSVG([]byte(`<svg width="24" height="24" viewBox="0 0 24 24" fill="none" xmlns="http://www.w3.org/2000/svg"><path d="M17 18.4301H13L8.54999 21.39C7.88999 21.83 7 21.3601 7 20.5601V18.4301C4 18.4301 2 16.4301 2 13.4301V7.42999C2 4.42999 4 2.42999 7 2.42999H17C20 2.42999 22 4.42999 22 7.42999V13.4301C22 16.4301 20 18.4301 17 18.4301Z" stroke="currentColor" stroke-width="1.5" stroke-miterlimit="10" stroke-linecap="round" stroke-linejoin="round"/><path d="M12.0001 11.36V11.15C12.0001 10.47 12.4201 10.11 12.8401 9.82001C13.2501 9.54001 13.66 9.18002 13.66 8.52002C13.66 7.60002 12.9201 6.85999 12.0001 6.85999C11.0801 6.85999 10.3401 7.60002 10.3401 8.52002" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M11.9955 13.75H12.0045" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	iconHammer     = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m15 12-9.373 9.373a1 1 0 0 1-3.001-3L12 9"/><path d="m18 15 4-4"/><path d="m21.5 11.5-1.914-1.914A2 2 0 0 1 19 8.172v-.344a2 2 0 0 0-.586-1.414l-1.657-1.657A6 6 0 0 0 12.516 3H9l1.243 1.243A6 6 0 0 1 12 8.485V10l2 2h1.172a2 2 0 0 1 1.414.586L18.5 14.5"/></svg>`))
	iconStar       = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.2 9.8 5.8l4 .6-2.9 2.8.7 4-3.6-1.9-3.6 1.9.7-4-2.9-2.8 4-.6z"/></svg>`))
	iconStarFill   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="currentColor"><path d="M8 1.8a.6.6 0 0 1 .54.33l1.62 3.28 3.62.53a.6.6 0 0 1 .33 1.02l-2.62 2.55.62 3.6a.6.6 0 0 1-.87.63L8 12.04l-3.24 1.7a.6.6 0 0 1-.87-.63l.62-3.6L1.89 6.96a.6.6 0 0 1 .33-1.02l3.62-.53 1.62-3.28A.6.6 0 0 1 8 1.8z"/></svg>`))
	iconMore       = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="currentColor"><circle cx="3.5" cy="8" r="1.15"/><circle cx="8" cy="8" r="1.15"/><circle cx="12.5" cy="8" r="1.15"/></svg>`))
	iconExport     = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.5v7.5M5.3 5.2 8 2.5l2.7 2.7"/><path d="M3 9.5v3a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1v-3"/></svg>`))
	iconArrowRight = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 8h9M9 4.5 12.5 8 9 11.5"/></svg>`))
	iconBookmark   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><path d="M4 2.5h8a.8.8 0 0 1 .8.8v10.2L8 10.6l-4.8 2.9V3.3a.8.8 0 0 1 .8-.8z"/></svg>`))
)
