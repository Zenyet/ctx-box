package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ctx-box/locales"
)

// app is the window's state. The view reads it on the main thread; the
// scanner and the session reader change it through Window.Update.
type app struct {
	lib         *Library
	win         *mygo.Window
	settingsWin *mygo.Window

	sources []SourceInfo
	state   AppState
	detail  SessionDetail

	// Filters of the session list.
	agent      string // "all", or an agent kind
	query      string
	sessionTab int // 0 all, 1 recent (7d), 2 starred

	// Timeline filter: 0 all, 1 asks, 2 operations.
	filter      int
	detailsOpen bool

	themeMode string // "dark", "light" or "system"

	localeChoice string // "", "en" or "zh-Hans": the language chosen in Settings

	terminals        []terminalOption
	terminalsLoaded  bool
	auths            []authEntry
	authsLoaded      bool
	authPreviewOpen  bool
	authPreviewTitle string
	authPreviewPath  string
	authPreviewBody  string

	scanOpen   bool
	scanChoice map[string]bool
	scanning   bool
	progress   ScanProgress

	selectedID  string
	selectedRow int
	sessions    ui.ListState
	timeline    ui.ListState

	openTools  map[int]*bool
	openRuns   map[int]*bool
	openTurns  map[int]*bool
	mdDocs     map[int]mdDoc
	tocIndex   int
	tocFocused bool

	searchHandle       ui.Handle
	searchField        ui.Handle
	sessionQueryHandle ui.Handle
	searchOpen         bool
	searchWasFocused bool
	paletteQuery     string
	paletteHits      []SearchHit
	pendingSession   string
	pendingPrompt    string
	pendingScroll    int
	highlightSeq     int
	copiedKey        string
	copiedGen        int

	migrateOpen         bool
	migrateSession      Session
	migrateDetail       SessionDetail
	migratePromptChecks map[int]*bool
	migrateSelReady     bool
	migrateLoading      bool
	migrateScope        int // 0 this session, 1 all sessions from its agent
	migrateTarget       string
	migrateModel        string
	migrating           bool
	migrateDone         int
	migrateTotal        int
	migrateErr          string

	loadingDetail bool
	toastMsg      string
}

func newApp(lib *Library) *app {
	return &app{
		lib:           lib,
		agent:         "all",
		themeMode:     "dark",
		scanChoice:    map[string]bool{},
		openTools:     map[int]*bool{},
		openRuns:      map[int]*bool{},
		openTurns:     map[int]*bool{},
		mdDocs:        map[int]mdDoc{},
		pendingScroll: -1,
		highlightSeq:  -1,
	}
}

// load finds the agents on this machine and shows what was indexed before.
func (a *app) load() {
	sources := a.lib.Detect()
	state := a.lib.State()
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		a.sources = a.applySourceCounts(sources, state.Sessions)
		a.state = state
		if t := state.Settings.Theme; t == "light" || t == "system" || t == "dark" {
			a.themeMode = t
		}
		for _, kind := range state.Settings.Enabled {
			a.scanChoice[kind] = true
		}
		if !state.Settings.Scanned {
			for _, s := range sources {
				if s.Found {
					a.scanChoice[s.Kind] = true
				}
			}
			a.scanOpen = true
			return
		}
		if len(state.Sessions) > 0 {
			a.selectSession(state.Sessions[0].ID)
		}
	})
	a.loadTerminals()
	a.loadAuths()
}

// skinFor picks the material palette of the chosen appearance.
func (a *app) skinFor(c *ui.Context) skin {
	dark := true
	switch a.themeMode {
	case "light":
		dark = false
	case "system":
		dark = c.Theme().Dark
	}
	if dark {
		return smokedQuartz()
	}
	return frostedSilver()
}

// setThemeMode changes the appearance and keeps both windows in step.
func (a *app) setThemeMode(mode string) {
	a.themeMode = mode
	settings := a.state.Settings
	settings.Theme = mode
	a.state.Settings = settings
	_ = a.lib.SaveSettings(settings)
	a.invalidate()
}

// setTerminal remembers which terminal the reuse/open actions open.
func (a *app) setTerminal(id string) {
	settings := a.state.Settings
	settings.Terminal = id
	a.state.Settings = settings
	_ = a.lib.SaveSettings(settings)
	a.invalidate()
}

// localeChanged keeps the window titles and views in the new language.
func (a *app) localeChanged() {
	if a.settingsWin != nil {
		a.settingsWin.SetTitle(locales.T("Settings"))
	}
	a.invalidate()
}

// invalidate redraws the main window and the settings window, if it is open.
func (a *app) invalidate() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
}

// openSettings opens the settings window, or brings it forward.
func (a *app) openSettings() {
	if a.settingsWin != nil {
		a.settingsWin.Focus()
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:                locales.T("Settings"),
		Width:                560,
		Height:               620,
		MinWidth:             480,
		MinHeight:            460,
		BackgroundColor:      "light-dark(#E7EAF0, #0A0C10)",
		TitleBarStyle:        mygo.TitleBarHidden,
		TitleBarHeight:       48,
		TrafficLightPosition: &mygo.Point{X: 18, Y: 17},
		StateKey:             "settings",
		Content:              ui.View(a.settingsView),
	})
	a.settingsWin = win
	win.OnClosed(func() {
		a.settingsWin = nil
		a.authPreviewOpen = false
	})
}

// chosenTerminal is the terminal ID selected in Settings.
func (a *app) chosenTerminal() string {
	term := a.state.Settings.Terminal
	if term == "" {
		term = "system"
	}
	return term
}

// terminalOption is one terminal Settings can pick, with its app icon.
type terminalOption struct {
	ID   string
	Name string
	Icon *ui.Bitmap
}

// loadTerminals finds the terminal apps installed on this machine and their
// icons, so Settings shows the real choices rather than a preset list.
func (a *app) loadTerminals() {
	opts := []terminalOption{{ID: "system", Name: locales.T("System default")}}
	if apps, err := mygo.Shell.InstalledApps(); err == nil {
		for _, def := range terminalApps {
			if def.ID == "system" {
				continue
			}
			for _, app := range apps {
				if !terminalAppMatches(def, app) {
					continue
				}
				var icon *ui.Bitmap
				if png, err := mygo.Shell.FileIcon(app.Path, 64); err == nil {
					icon, _ = ui.DecodeBitmap(png)
				}
				opts = append(opts, terminalOption{ID: def.ID, Name: def.Name, Icon: icon})
				break
			}
		}
	}
	win := a.win
	if win == nil {
		return
	}
	win.Update(func() {
		a.terminals = opts
		a.terminalsLoaded = true
		if a.settingsWin != nil {
			a.settingsWin.Invalidate()
		}
	})
}

// loadAuths reads the local login state of the commercial AI tools.
func (a *app) loadAuths() {
	auths := detectAuths()
	win := a.win
	if win == nil {
		return
	}
	win.Update(func() {
		a.auths = auths
		a.authsLoaded = true
		if a.settingsWin != nil {
			a.settingsWin.Invalidate()
		}
	})
}

// terminalAppMatches reports whether an installed app is a terminal we know.
func terminalAppMatches(def terminalApp, app mygo.InstalledApp) bool {
	if def.Bundle != "" && strings.EqualFold(app.ID, def.Bundle) {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(app.Name), def.Name)
}

// launchCommand builds the CLI command that starts an agent for a session:
// the agent's plain command, plus its resume flag when it is the session's
// own agent.
func (a *app) launchCommand(sess Session, kind string) string {
	cmd := agentCommand(kind)
	if kind == sess.Agent {
		if args := resumeArgs(kind, sess.Path); len(args) > 0 {
			cmd += " " + strings.Join(args, " ")
		}
	}
	return cmd
}

// launchAgent opens the configured terminal with the chosen agent for the
// session, resuming it when it is the session's own agent.
func (a *app) launchAgent(sess Session, kind, context string, copied bool) {
	resumed := kind == sess.Agent && len(resumeArgs(kind, sess.Path)) > 0
	if err := openAgentInTerminal(a.launchCommand(sess, kind), sess.Cwd, a.chosenTerminal()); err != nil {
		a.toastMsg = locales.Tf("Could not open a terminal: %s", err.Error())
		return
	}
	term := terminalName(a.chosenTerminal())
	switch {
	case resumed:
		a.toastMsg = locales.Tf("Resumed %s in %s with its history.", agentName(kind), term)
	case copied:
		a.toastMsg = locales.Tf("Copied the conversation and opened %s in %s. It starts fresh; paste to bring the history.", agentName(kind), term)
	default:
		a.toastMsg = locales.Tf("Opened %s in %s.", agentName(kind), term)
	}
}

// openAgentTerminal opens the configured terminal for the session with the
// chosen agent's CLI, resuming it when it is the session's own agent.
func (a *app) openAgentTerminal(sess Session, kind string) {
	a.launchAgent(sess, kind, "", false)
}

// reuseContext renders the conversation up to the prompt at seq as a plain
// transcript, so a fresh agent resumes with the history that came before.
func (a *app) reuseContext(seq int) string {
	var b strings.Builder
	for _, e := range a.detail.Events {
		if e.Seq > seq {
			break
		}
		switch e.Kind {
		case KindPrompt:
			if s := oneLine(e.Text); s != "" {
				b.WriteString(locales.Tf("User: %s\n", s))
			}
		case KindAssistant:
			if s := oneLine(e.Text); s != "" {
				b.WriteString(locales.Tf("Assistant: %s\n", s))
			}
		case KindTool:
			if s := oneLine(e.Summary); s != "" {
				b.WriteString(locales.Tf("[ran tool: %s]\n", s))
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// reusePrompt feeds a conversation back into the chosen agent: it copies
// the history up to the prompt to the clipboard, then opens that agent's
// CLI in a terminal at the session's project, resuming when it is the
// session's own agent.
func (a *app) reusePrompt(sess Session, kind, context string) {
	if context != "" {
		mygo.Clipboard.WriteText(context)
	}
	a.launchAgent(sess, kind, context, context != "")
}

// eventsUpTo returns the events up to and including the prompt at seq: the
// fine-grained history that precedes reusing that prompt.
func (a *app) eventsUpTo(seq int) []Event {
	var out []Event
	for _, e := range a.detail.Events {
		if e.Seq > seq {
			break
		}
		out = append(out, e)
	}
	return out
}

// migrateAndOpen migrates the conversation up to the prompt at seq into the
// target agent as a new session, then opens the target's terminal resumed
// at that session, so a cross-agent reuse carries its history.
func (a *app) migrateAndOpen(target string, seq int) {
	detail := SessionDetail{Session: a.detail.Session, Events: a.eventsUpTo(seq)}
	for _, e := range a.detail.Events {
		if e.Seq == seq && e.Kind == KindPrompt {
			detail.Session.Title = oneLine(e.Text)
			break
		}
	}
	win := a.win
	if win == nil {
		return
	}
	go func() {
		_, id, err := writeMigratedSession(detail, target, defaultMigrateModel(target))
		win.Update(func() {
			if err != nil {
				a.toastMsg = locales.Tf("Could not migrate to %s: %s", agentName(target), err.Error())
				return
			}
			cmd := agentCommand(target)
			if args := resumeArgsFor(target, id); len(args) > 0 {
				cmd += " " + strings.Join(args, " ")
			}
			if err := openAgentInTerminal(cmd, detail.Session.Cwd, a.chosenTerminal()); err != nil {
				a.toastMsg = locales.Tf("Migrated to %s, but could not open a terminal: %s", agentName(target), err.Error())
				return
			}
			a.toastMsg = locales.Tf("Migrated %s to %s and opened it in %s.",
				locales.Tn(len(detail.Events), "%d event", "%d events"),
				agentName(target), terminalName(a.chosenTerminal()))
		})
	}()
}

// agentChoiceMenu fills a menu with the agents installed on this machine,
// each with its logo and name, and calls action with the chosen kind.
func (a *app) agentChoiceMenu(m *ui.Menu, s skin, action func(kind string)) {
	for _, src := range a.sources {
		if !src.Found {
			continue
		}
		src := src
		item := m.Item(src.Name)
		if icon := agentMenuIcon(src.Kind); icon != nil {
			item.Icon(icon)
			if src.Kind != AgentOMP {
				item.IconColor(s.agentColor(src.Kind))
			}
		}
		if item.Chosen() {
			action(src.Kind)
		}
	}
}

// applySourceCounts shows how many sessions were indexed per agent, rather
// than how many files the store holds.
func (a *app) applySourceCounts(sources []SourceInfo, sessions []Session) []SourceInfo {
	if len(sessions) == 0 {
		return sources
	}
	counts := map[string]int{}
	for _, s := range sessions {
		counts[s.Agent]++
	}
	out := make([]SourceInfo, len(sources))
	copy(out, sources)
	for i := range out {
		if out[i].Found {
			out[i].Sessions = counts[out[i].Kind]
		}
	}
	return out
}

// chooseAgent filters by one agent and keeps the open session in view.
func (a *app) chooseAgent(kind string) {
	a.agent = kind
	if len(a.visibleSessions()) == 0 {
		return
	}
	for _, s := range a.visibleSessions() {
		if s.ID == a.selectedID {
			return
		}
	}
	a.selectedID = ""
	a.selectSession(a.visibleSessions()[0].ID)
}

// visibleSessions filters the archive by agent, tab (All / Recent / Starred),
// and by the text typed in the Session Explorer search bar.
func (a *app) visibleSessions() []Session {
	q := strings.ToLower(strings.TrimSpace(a.query))
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	out := make([]Session, 0, len(a.state.Sessions))
	for _, s := range a.state.Sessions {
		if a.agent != "all" && s.Agent != a.agent {
			continue
		}
		if a.sessionTab == 1 {
			when := s.End
			if when.IsZero() {
				when = s.Start
			}
			if !when.IsZero() && when.Before(cutoff) {
				continue
			}
		}
		if a.sessionTab == 2 && !a.isStarred(s.ID) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(s.Title + "\n" + s.Cwd + "\n" + s.Model + "\n" + s.AgentName)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// isStarred reports whether the user has starred a session.
func (a *app) isStarred(id string) bool {
	for _, s := range a.state.Settings.Starred {
		if s == id {
			return true
		}
	}
	return false
}

// toggleStar stars or unstars a session and persists the change.
func (a *app) toggleStar(id string) {
	if id == "" {
		return
	}
	settings := a.state.Settings
	found := false
	next := make([]string, 0, len(settings.Starred)+1)
	for _, s := range settings.Starred {
		if s == id {
			found = true
			continue
		}
		next = append(next, s)
	}
	if !found {
		next = append(next, id)
	}
	settings.Starred = next
	a.state.Settings = settings
	if a.lib != nil {
		_ = a.lib.SaveSettings(settings)
	}
	a.invalidate()
}

// conversationMarkdown renders the session (or up to upToSeq when >= 0) as
// a structured Markdown document for Copy Conversation and Export Context.
func (a *app) conversationMarkdown(upToSeq int) string {
	sess := a.sessionSummary()
	var b strings.Builder
	title := sess.Title
	if title == "" {
		title = locales.T("Untitled session")
	}
	b.WriteString("# ")
	b.WriteString(title)
	b.WriteString("\n\n")
	if sess.AgentName != "" {
		b.WriteString(fmt.Sprintf("- **Agent:** %s\n", sess.AgentName))
	}
	if sess.Cwd != "" {
		b.WriteString(fmt.Sprintf("- **Project:** `%s`\n", sess.Cwd))
	}
	if !sess.Start.IsZero() {
		b.WriteString(fmt.Sprintf("- **Started:** %s\n", sess.Start.Format(time.RFC3339)))
	}
	b.WriteString("\n---\n\n")
	for _, e := range a.detail.Events {
		if upToSeq >= 0 && e.Seq > upToSeq {
			break
		}
		switch e.Kind {
		case KindPrompt:
			if strings.TrimSpace(e.Text) != "" {
				b.WriteString("## User\n\n")
				b.WriteString(strings.TrimSpace(e.Text))
				b.WriteString("\n\n")
			}
		case KindAssistant:
			if strings.TrimSpace(e.Text) != "" {
				agent := sess.AgentName
				if agent == "" {
					agent = "Assistant"
				}
				b.WriteString("## " + agent + "\n\n")
				b.WriteString(strings.TrimSpace(e.Text))
				b.WriteString("\n\n")
			}
		case KindTool:
			name := e.Tool
			if name == "" {
				name = "tool"
			}
			if s := oneLine(e.Summary); s != "" {
				b.WriteString(fmt.Sprintf("> Tool `%s`: %s\n\n", name, s))
			} else {
				b.WriteString(fmt.Sprintf("> Tool `%s`\n\n", name))
			}
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// exportContext saves the conversation (or up to upToSeq when >= 0) as a
// Markdown file using the native Save dialog.
func (a *app) exportContext(upToSeq int) {
	sess := a.sessionSummary()
	content := a.conversationMarkdown(upToSeq)
	name := sanitizeFilename(sess.Title)
	if name == "" {
		name = "ctx-box-context"
	}
	win := a.win
	if win == nil {
		mygo.Clipboard.WriteText(content)
		a.toastMsg = locales.T("Context copied to clipboard.")
		return
	}
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       locales.T("Export Context"),
			DefaultPath: name + ".md",
		})
		if err != nil || strings.TrimSpace(path) == "" {
			return
		}
		writeErr := os.WriteFile(path, []byte(content), 0o644)
		win.Update(func() {
			if writeErr != nil {
				a.toastMsg = locales.Tf("Could not export context: %s", writeErr.Error())
				return
			}
			a.toastMsg = locales.Tf("Exported context to %s.", cwdName(path))
		})
	}()
}

func sanitizeFilename(s string) string {
	s = strings.TrimSpace(oneLine(s))
	if len(s) > 48 {
		s = string([]rune(s)[:48])
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-_")
}

// selectSession reads one session's timeline off the main thread.
func (a *app) selectSession(id string) {
	if id == "" || id == a.selectedID {
		return
	}
	if id != a.pendingSession {
		a.pendingSession = ""
		a.pendingPrompt = ""
	}
	a.selectedID = id
	a.highlightSeq = -1
	a.detail = SessionDetail{}
	a.loadingDetail = true
	a.timeline = ui.ListState{}
	a.openTools = map[int]*bool{}
	a.openRuns = map[int]*bool{}
	a.openTurns = map[int]*bool{}
	a.mdDocs = map[int]mdDoc{}
	a.tocIndex = 0
	a.tocFocused = false
	win := a.win
	go func() {
		d, err := a.lib.Detail(id)
		if win == nil {
			return
		}
		win.Update(func() {
			if a.selectedID != id {
				return
			}
			a.loadingDetail = false
			if err != nil {
				a.toastMsg = err.Error()
				return
			}
			a.detail = d
			sortEventsChronologically(a.detail.Events)
			if a.pendingSession == id && a.pendingPrompt != "" {
				a.scrollToPrompt(a.pendingPrompt)
				a.pendingSession = ""
				a.pendingPrompt = ""
			}
		})
	}()
}

// scrollToPrompt asks the next timeline build to scroll to the prompt that
// a search matched. The scroll request is applied while the list builds.
func (a *app) scrollToPrompt(text string) {
	a.pendingScroll = -1
	entries := a.timelineRows(a.shownEvents())
	for i, entry := range entries {
		if entry.prompt != nil && entry.prompt.Text == text {
			a.pendingScroll = i
			a.highlightSeq = entry.prompt.Seq
			return
		}
	}
	for i, entry := range entries {
		if entry.prompt == nil {
			continue
		}
		if strings.Contains(entry.prompt.Text, text) || strings.Contains(text, entry.prompt.Text) {
			a.pendingScroll = i
			a.highlightSeq = entry.prompt.Seq
			return
		}
	}
}

// sortEventsChronologically puts a timeline oldest first and renumbers its
// sequence, so every view and the reuse context share one order. It leaves
// a timeline with unknown timestamps in the order its parser wrote it.
func sortEventsChronologically(events []Event) {
	if len(events) < 2 {
		return
	}
	for _, e := range events {
		if e.At.IsZero() {
			return
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].At.Equal(events[j].At) {
			return events[i].Seq < events[j].Seq
		}
		return events[i].At.Before(events[j].At)
	})
	for i := range events {
		events[i].Seq = i
	}
}

// deleteSession moves a session to the Trash and refreshes the archive.
func (a *app) deleteSession(sess Session) {
	win := a.win
	if win == nil {
		return
	}
	go func() {
		err := a.lib.Delete(sess.ID)
		state := a.lib.State()
		win.Update(func() {
			if err != nil {
				a.toastMsg = locales.Tf("Could not delete: %s", err.Error())
				return
			}
			a.state = state
			if a.selectedID == sess.ID {
				a.selectedID = ""
				a.detail = SessionDetail{}
				a.loadingDetail = false
				if visible := a.visibleSessions(); len(visible) > 0 {
					a.selectSession(visible[0].ID)
				}
			}
			a.toastMsg = locales.T("Moved to Trash. A backup is in the backups folder.")
		})
	}()
}

// chosenKinds lists the agents whose sessions the scan reads.
func (a *app) chosenKinds() []string {
	var kinds []string
	for _, def := range agents {
		if a.scanChoice[def.Kind] {
			kinds = append(kinds, def.Kind)
		}
	}
	return kinds
}

// refreshSources re-detects the agent stores without blocking the view.
func (a *app) refreshSources(openModal bool) {
	win := a.win
	go func() {
		sources := a.lib.Detect()
		win.Update(func() {
			a.sources = a.applySourceCounts(sources, a.state.Sessions)
			if openModal {
				a.scanOpen = true
				for _, s := range sources {
					if s.Found && len(a.chosenKinds()) == 0 {
						a.scanChoice[s.Kind] = true
					}
				}
			}
		})
	}()
}

// startScan indexes the chosen agents in the background.
func (a *app) startScan() {
	if a.scanning {
		return
	}
	kinds := a.chosenKinds()
	if len(kinds) == 0 {
		a.toastMsg = locales.T("Choose at least one agent to scan.")
		return
	}
	a.scanning = true
	a.progress = ScanProgress{Phase: "start"}
	win := a.win
	go func() {
		state, err := a.lib.Scan(context.Background(), kinds, func(p ScanProgress) {
			win.Update(func() {
				a.progress = p
				if a.settingsWin != nil {
					a.settingsWin.Invalidate()
				}
			})
		})
		sources := a.lib.Detect()
		win.Update(func() {
			a.scanning = false
			a.sources = a.applySourceCounts(sources, state.Sessions)
			if a.settingsWin != nil {
				a.settingsWin.Invalidate()
			}
			if err != nil {
				a.toastMsg = err.Error()
				return
			}
			a.state = state
			a.scanOpen = false
			a.agent = "all"
			a.query = ""
			if len(state.Sessions) > 0 {
				a.selectedID = ""
				a.selectSession(state.Sessions[0].ID)
			} else {
				a.selectedID = ""
				a.detail = SessionDetail{}
			}
			a.toastMsg = locales.Tf("Indexed %s.", plural(len(state.Sessions), "session", "sessions"))
		})
	}()
}

// runPaletteSearch looks for the query in every prompt.
func (a *app) runPaletteSearch() {
	q := strings.TrimSpace(a.paletteQuery)
	if len(q) < 2 {
		a.paletteHits = nil
		return
	}
	a.paletteHits = a.lib.Search(q, 40)
}

// pickSession opens the session of a search hit or a list row.
func (a *app) pickSession(id string) {
	a.paletteQuery = ""
	a.paletteHits = nil
	a.agent = "all"
	a.query = ""
	a.selectedID = ""
	a.selectSession(id)
}

// openSearchHit opens a result's session and scrolls its timeline to the
// matched prompt once the detail has loaded.
func (a *app) openSearchHit(hit SearchHit) {
	a.pendingSession = hit.SessionID
	a.pendingPrompt = hit.Prompt
	a.filter = 0
	a.pickSession(hit.SessionID)
}

// markCopied shows a check on the copy button keyed key, then puts the
// copy icon back after a moment.
func (a *app) markCopied(key string) {
	a.copiedKey = key
	a.copiedGen++
	gen := a.copiedGen
	win := a.win
	go func() {
		time.Sleep(1200 * time.Millisecond)
		if win == nil {
			return
		}
		win.Update(func() {
			if a.copiedGen == gen {
				a.copiedKey = ""
			}
		})
	}()
}

// shownEvents applies the timeline filter.
func (a *app) shownEvents() []Event {
	if len(a.detail.Events) == 0 {
		return nil
	}
	if a.filter == 0 {
		return a.detail.Events
	}
	out := make([]Event, 0, len(a.detail.Events))
	for _, e := range a.detail.Events {
		if a.filter == 1 && (e.Kind == KindPrompt || e.Kind == KindAssistant) {
			out = append(out, e)
		}
		if a.filter == 2 && (e.Kind == KindTool || e.Kind == KindResult || e.Kind == KindSystem) {
			out = append(out, e)
		}
	}
	return out
}
