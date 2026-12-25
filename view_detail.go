package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ctx-box/locales"
)

const readerMaxWidth float32 = 780

// detailPane is the right-hand Context Reader: compact session header with
// expandable overview, context transfer actions, and a continuous, readable
// conversation timeline.
func (a *app) detailPane(c *ui.Context, s skin) {
	if a.selectedID == "" {
		a.emptyDetail(c, s)
		return
	}
	sess := a.sessionSummary()
	pane := ui.Column(c).Grow(1).FillHeight().Background(s.canvas)
	pane.Children(func() {
		a.sessionHead(c, s, sess)
		if a.loadingDetail && len(a.detail.Events) == 0 {
			ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
				ui.Progress(c, -1).Width(140)
				ui.Text(c, locales.T("Reading the session…")).FontSize(11.5).TextColor(s.textMuted)
			})
			return
		}
		entries := a.timelineRows(a.shownEvents())
		if a.pendingScroll >= 0 {
			row := a.pendingScroll
			if row >= len(entries) {
				row = len(entries) - 1
			}
			if row >= 0 {
				a.timeline.ScrollTo(row, ui.Start)
			}
			a.pendingScroll = -1
		}
		a.timelineControls(c, s, len(entries))
		a.timeline.Key = func(i int) any { return entries[i].seq }
		a.timeline.Selected = nil
		body := ui.Row(c).Grow(1).AlignItems(ui.Stretch)
		body.Children(func() {
			list := ui.List(c, &a.timeline, len(entries), func(i int) {
				entry := entries[i]
				// Keep a comfortable reading measure centered within the reader.
				ui.Row(c).Justify(ui.Center).FillWidth().Children(func() {
					ui.Column(c).Grow(1).MaxWidth(readerMaxWidth).Children(func() {
						if len(entry.events) > 1 {
							a.toolRun(c, s, entry.events)
							return
						}
						if len(entry.events) == 1 {
							a.event(c, s, entry.events[0], i > 0)
						}
					})
				})
			}).Grow(1).Padding(14, 28, 36, 56).Gap(6).Selectable()
			list.Children(func() {
				a.emptyTimeline(c, s)
			})
			if a.filter == 0 {
				a.timelineTOC(c, s, entries, body.Bounds().H)
			}
		})
	})
}

// sessionSummary returns the header facts of the session shown.
func (a *app) sessionSummary() Session {
	if a.detail.Session.ID != "" {
		return a.detail.Session
	}
	for _, s := range a.state.Sessions {
		if s.ID == a.selectedID {
			return s
		}
	}
	return Session{ID: a.selectedID, Title: locales.T("Reading…"), AgentName: "…"}
}

func (a *app) emptyDetail(c *ui.Context, s skin) {
	ui.Column(c).Grow(1).FillHeight().Center().Padding(32).Children(func() {
		emptyPlate(c, s, iconMessage, locales.T("Every question you asked, every move it made."),
			locales.T("Pick a session to inspect its prompts, commands, edits and searches — read straight from the agent's own logs."),
			func() {
				search := ui.Button(c, "").Height(30).Padding(0, 12).Gap(7).Radius(7)
				search.Children(func() {
					ui.Icon(c, iconSearch).FontSize(13)
					ui.Text(c, locales.T("Search")).FontSize(12)
					kbd(c, s, keyHint())
				})
				if search.Clicked() {
					a.searchOpen = true
					a.searchHandle.Focus(c)
					a.searchHandle.SelectAll(c)
				}
				if !a.state.Settings.Scanned {
					if ui.PrimaryButton(c, locales.T("Scan your agents")).Height(30).Padding(0, 14).Radius(7).Clicked() {
						a.refreshSources(true)
					}
				}
			})
	})
}

// sessionModels lists the models used, falling back to the single model
// recorded by the older cache entries.
func sessionModels(sess Session) []string {
	if len(sess.Models) > 0 {
		return sess.Models
	}
	if strings.TrimSpace(sess.Model) != "" {
		return []string{sess.Model}
	}
	return nil
}

// modelChip is a small, quiet plate naming one model.
func modelChip(c *ui.Context, s skin, model string) ui.Element {
	e := ui.Box(c).Height(20).MaxWidth(300).Padding(0, 6).Radius(5).Center().
		Background(s.well).Border(1, s.hairline).Tooltip(model)
	e.Children(func() {
		ui.Text(c, model).Font("monospace").FontSize(10.5).TextColor(s.textSoft).SingleLine()
	})
	return e
}

// sessionHead is the streamlined Context Reader header: title, provenance,
// primary context transfer CTA, and an expandable Overview / Details drawer.
func (a *app) sessionHead(c *ui.Context, s skin, sess Session) {
	head := ui.Column(c).Padding(14, 24, 12, 24).Gap(8).
		BorderWidth(0, 0, 1, 0).BorderColor(s.hairline).
		Background(s.canvas)
	head.Children(func() {
		winW, _ := c.Size()
		compact := winW-sidebarWidth-sessionsWidth < 680

		// Row 1: Agent mark + Title + Context Actions.
		top := ui.Row(c).Gap(10).AlignItems(ui.Center)
		hovered := top.Hovered()
		top.Children(func() {
			p := hoverProgress(top, "head/"+sess.ID, hovered)
			agentGlyph(c, s, sess.Agent, 18, p)

			title := sess.Title
			if title == "" {
				title = locales.T("Reading…")
			}
			ui.Text(c, title).FontSize(16).FontWeight(650).LetterSpacing(-0.3).
				TextColor(s.text).SingleLine().Grow(1)

			// Context Actions: Continue in… (primary), Copy, Details toggle, More.
			a.headerContextActions(c, s, sess, compact)
		})

		// Row 2: Quiet provenance strip — Agent · Project · Started time.
		meta := ui.Row(c).Padding(0, 0, 0, 28).Gap(6).AlignItems(ui.Center)
		meta.Children(func() {
			agentLabel := sess.AgentName
			if agentLabel == "" {
				agentLabel = agentName(sess.Agent)
			}
			ui.Text(c, agentLabel).FontSize(11.5).FontWeight(500).TextColor(s.textSoft).SingleLine()

			project := cwdName(sess.Cwd)
			if project != "" {
				ui.Text(c, "·").FontSize(11.5).TextColor(s.textMuted)
				maxProject := float32(240)
				if compact {
					maxProject = 140
				}
				if sess.Cwd == "" {
					ui.Text(c, project).Font("monospace").FontSize(11).TextColor(s.textMuted).
						SingleLine().MaxWidth(maxProject)
				} else {
					link := ui.ButtonBase(c.Key("head-project/"+sess.ID)).
						Padding(1, 5).Gap(4).Radius(5).AlignItems(ui.Center)
					linkHover := link.Hovered()
					if linkHover {
						link.Background(s.ghost)
					}
					link.Children(func() {
						col := s.textSoft
						if linkHover {
							col = s.text
						}
						ui.Icon(c, iconFolder).FontSize(11).TextColor(col)
						ui.Text(c, project).Font("monospace").FontSize(11).TextColor(col).
							SingleLine().MaxWidth(maxProject).Tooltip(locales.Tf("Open %s", sess.Cwd))
					})
					if link.Clicked() {
						if err := mygo.Shell.OpenPath(sess.Cwd); err != nil {
							a.toastMsg = err.Error()
						}
					}
				}
			}

			when := sess.Start
			if when.IsZero() {
				when = sess.End
			}
			if started := dateTime(when); started != "" && started != "—" {
				ui.Text(c, "·").FontSize(11.5).TextColor(s.textMuted)
				ui.Text(c, started).FontSize(11).TextColor(s.textMuted).FontFeatures("tnum").SingleLine()
			}

			if sess.MigratedFrom != "" {
				migratedChip(c, s, sess.MigratedFrom)
			}
		})

		// Expandable Overview / Details drawer (collapsed by default).
		if a.detailsOpen {
			a.sessionOverviewDrawer(c, s, sess)
		}
	})
}

// headerContextActions gives Context Transfer clear visual priority while
// keeping Copy, Details, and Export/More quietly accessible.
func (a *app) headerContextActions(c *ui.Context, s skin, sess Session, compact bool) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		// Primary Context Action: Continue in Another Agent / Resume.
		menuOpts := popoverMenuButton(s)
		menuOpts.At, menuOpts.Self = ui.AnchorBottomEnd, ui.AnchorTopEnd
		label := locales.T("Continue in…")
		if compact {
			label = locales.T("Continue")
		}
		fg := ui.RGBA(255, 255, 255, 1)
		cont := ui.PopoverMenuButton(c.Key("continue-in"), label, func(m *ui.Menu) {
			a.agentChoiceMenu(m, s, func(kind string) {
				switch {
				case kind == sess.Agent:
					a.openAgentTerminal(sess, kind)
				case isMigrateTarget(kind):
					a.openMigrateSession(sess, false, kind)
				default:
					a.reusePrompt(sess, kind, a.conversationMarkdown(-1))
				}
			})
			m.Separator()
			if m.Item(locales.T("Select prompts & migrate…")).Shortcut(ui.Cmd|ui.Shift, ui.KeyM).Chosen() {
				a.openMigrate()
			}
		}, menuOpts).Height(28).Padding(0, 11).Radius(7).FontSize(12).FontWeight(550).
			Background(s.accent).Border(1, s.accent).TextColor(fg).
			Label(locales.T("Continue in another agent")).
			Tooltip(locales.T("Continue this conversation in another agent or resume it in terminal"))
		if cont.Hovered() {
			cont.Background(s.accent.Mix(ui.RGBA(255, 255, 255, 1), 0.12))
		}

		// Copy full conversation as Markdown.
		copyKey := "session-md/" + sess.ID
		copied := a.copiedKey == copyKey
		copyTip := locales.T("Copy conversation")
		if copied {
			copyTip = locales.T("Copied")
		}
		copyIcon := iconCopy
		if copied {
			copyIcon = iconCheck
		}
		if iconButton(c, s, "copy-conversation", copyIcon, copyTip) {
			mygo.Clipboard.WriteText(a.conversationMarkdown(-1))
			a.markCopied(copyKey)
			a.toastMsg = locales.T("Copied conversation as Markdown.")
		}

		// Overview / Details drawer toggle.
		detailsBtn := ui.Button(c.Key("toggle-details"), "").Size(28, 28).Padding(0).Radius(7).
			Background(ui.Transparent).Border(1, ui.Transparent).
			Label(locales.T("Overview")).Tooltip(locales.T("Toggle session overview & metrics"))
		if a.detailsOpen {
			detailsBtn.Background(s.waferActive).Border(1, s.hairline)
		} else if detailsBtn.Hovered() {
			detailsBtn.Background(s.ghost).Border(1, s.hairline)
		}
		detailsBtn.Children(func() {
			col := s.textSoft
			if a.detailsOpen {
				col = s.text
			}
			ui.Icon(c, iconInfo).FontSize(14).TextColor(col)
		})
		if detailsBtn.Clicked() {
			a.detailsOpen = !a.detailsOpen
		}

		// Secondary Context Actions popover menu.
		more := ui.PopoverMenuButton(c.Key("session-more"), locales.T("More"), func(m *ui.Menu) {
			if m.Item(locales.T("Export Context…")).Chosen() {
				a.exportContext(-1)
			}
			if m.Item(locales.T("Save Context to Clipboard")).Chosen() {
				mygo.Clipboard.WriteText(a.conversationMarkdown(-1))
				a.toastMsg = locales.T("Context copied to clipboard.")
			}
			if m.Item(locales.T("Migrate history…")).Shortcut(ui.Cmd|ui.Shift, ui.KeyM).Chosen() {
				a.openMigrate()
			}
			m.Separator()
			starLabel := locales.T("Star session")
			if a.isStarred(sess.ID) {
				starLabel = locales.T("Unstar session")
			}
			if m.Item(starLabel).Chosen() {
				a.toggleStar(sess.ID)
			}
			if m.Item(locales.T("Copy session path")).Disabled(sess.Path == "").Chosen() {
				mygo.Clipboard.WriteText(sess.Path)
			}
			if m.Item(locales.T("Reveal in file manager")).Disabled(sess.Path == "").Chosen() {
				if err := a.lib.Reveal(sess.Path); err != nil {
					a.toastMsg = err.Error()
				}
			}
			m.Separator()
			if m.Item(locales.T("Delete session")).Tooltip(locales.T("Back up the session, then move it to the Trash")).Chosen() {
				a.deleteSession(sess)
			}
		}, menuOpts).Height(28).Padding(0, 9).Radius(7).FontSize(11.5).
			Background(ui.Transparent).Border(1, s.hairline).TextColor(s.textSoft).
			Label(locales.T("More actions")).Tooltip(locales.T("More actions"))
		if more.Hovered() {
			more.Background(s.ghost).TextColor(s.text)
		}
	})
}

// sessionOverviewDrawer reveals metrics (Asks, Operations, Span, Tokens, Models)
// on demand without crowding the main reading area.
func (a *app) sessionOverviewDrawer(c *ui.Context, s skin, sess Session) {
	box := ui.Column(c).Padding(10, 14).Gap(8).Radius(8).
		Background(s.well).Border(1, s.hairline)
	box.Children(func() {
		metrics := ui.Row(c).Wrap().GapX(20).GapY(8).AlignItems(ui.Center)
		metrics.Children(func() {
			overviewStat(c, s, locales.T("ASKS"), fmt.Sprint(sess.Prompts))
			overviewStat(c, s, locales.T("OPERATIONS"), fmt.Sprint(sess.Tools))
			if span := spanLabel(sess.Start, sess.End); span != "" && span != "—" {
				overviewStat(c, s, locales.T("SPAN"), span)
			}
			if sess.TokensIn+sess.TokensOut > 0 {
				ui.Column(c).Gap(2).Children(func() {
					eyebrowText(c, s, locales.T("TOKENS"))
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "↑ "+exactNum(sess.TokensIn)).FontSize(11.5).FontWeight(600).
							TextColor(s.text).FontFeatures("tnum").SingleLine().Tooltip(locales.T("Input tokens"))
						ui.Text(c, "↓ "+exactNum(sess.TokensOut)).FontSize(11.5).FontWeight(600).
							TextColor(s.text).FontFeatures("tnum").SingleLine().Tooltip(locales.T("Output tokens"))
					})
				})
			}
		})

		models := sessionModels(sess)
		if len(models) > 0 {
			line := ui.Row(c).Wrap().GapX(6).GapY(4).AlignItems(ui.Center)
			line.Children(func() {
				eyebrowText(c, s, locales.T("MODELS"))
				for _, m := range models {
					modelChip(c, s, m)
				}
			})
		}
	})
}

func overviewStat(c *ui.Context, s skin, label, value string) {
	ui.Column(c).Gap(2).Children(func() {
		eyebrowText(c, s, label)
		ui.Text(c, value).FontSize(12).FontWeight(600).TextColor(s.text).FontFeatures("tnum").SingleLine()
	})
}

// timelineControls provides a quiet segmented filter bar for the conversation stream.
func (a *app) timelineControls(c *ui.Context, s skin, shown int) {
	row := ui.Row(c).Padding(8, 24, 8, 24).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(s.hairline)
	row.Children(func() {
		opts := []struct {
			name  string
			value int
		}{
			{"All", 0},
			{"Asks", 1},
			{"Operations", 2},
		}
		for _, o := range opts {
			o := o
			selected := a.filter == o.value
			btn := ui.ButtonBase(c.Key("timeline/"+o.name)).
				Height(24).Padding(0, 9).Radius(6).AlignItems(ui.Center)
			if selected {
				btn.Background(s.waferActive).Border(1, s.hairline)
			} else if btn.Hovered() {
				btn.Background(s.ghost).Border(1, ui.Transparent)
			} else {
				btn.Background(ui.Transparent).Border(1, ui.Transparent)
			}
			col := s.textMuted
			weight := 500
			if selected {
				col = s.text
				weight = 600
			} else if btn.Hovered() {
				col = s.textSoft
			}
			btn.Children(func() {
				ui.Text(c, locales.T(o.name)).FontSize(11.5).FontWeight(weight).TextColor(col).SingleLine()
			})
			if btn.Clicked() && a.filter != o.value {
				a.filter = o.value
				a.timeline = ui.ListState{}
			}
		}
		ui.Spacer(c)
		ui.Text(c, locales.Tn(shown, "%d item", "%d items")).FontSize(11).TextColor(s.textMuted).FontFeatures("tnum").SingleLine()
	})
}

// promptParts gives the scrubber card a title and a description from a prompt.
func promptParts(text string) (string, string) {
	one := oneLine(text)
	if one == "" {
		return locales.T("Untitled prompt"), ""
	}
	runes := []rune(one)
	for i, r := range runes {
		if r != '.' && r != '?' && r != '!' {
			continue
		}
		if i+1 >= len(runes) || runes[i+1] != ' ' {
			continue
		}
		title := strings.TrimSpace(string(runes[:i+1]))
		desc := strings.TrimSpace(string(runes[i+2:]))
		if len([]rune(title)) >= 24 && desc != "" {
			return title, desc
		}
	}
	return one, ""
}

// timelineTOC is a scrubber rail beside the conversation for rapid jump
// navigation across prompts in long sessions.
func (a *app) timelineTOC(c *ui.Context, s skin, entries []timelineEntry, avail float32) {
	type tocItem struct {
		row  int
		seq  int
		text string
		when string
	}
	items := make([]tocItem, 0, len(entries))
	for i, entry := range entries {
		var p *Event
		if entry.prompt != nil {
			p = entry.prompt
		} else if len(entry.events) == 1 && entry.events[0].Kind == KindPrompt {
			p = &entry.events[0]
		}
		if p == nil {
			continue
		}
		text := oneLine(p.Text)
		if text == "" {
			text = locales.T("Untitled prompt")
		}
		when := clock(p.At)
		if when == "" {
			when = "—"
		}
		items = append(items, tocItem{
			row: i, seq: p.Seq, text: text, when: when,
		})
	}
	if len(items) < 2 {
		return
	}
	first, lastVisible := a.timeline.Visible()
	active := 0
	for i, item := range items {
		if item.row <= first {
			active = i
		} else {
			break
		}
	}

	const (
		tocPad = float32(14)
		tocGap = float32(18)
		cardW  = float32(270)
		cardH  = float32(104)
	)
	gap := tocGap
	railH := tocPad*2 + float32(len(items)-1)*gap
	if avail > 0 && railH > avail && len(items) > 1 {
		railH = avail
		gap = (avail - tocPad*2) / float32(len(items)-1)
	}
	if railH < cardH {
		railH = cardH
	}
	rail := ui.ButtonBase(c.Key("toc-rail")).
		Absolute().Left(0).Top(0).Width(48).Height(railH).
		Background(ui.Transparent).Border(0, ui.Transparent).
		Label(locales.T("Timeline contents"))
	h := railH
	focused := rail.Focused()
	if !focused {
		a.tocIndex = active
	}
	if focused && !a.tocFocused {
		a.tocIndex = active
	}
	if a.tocIndex < 0 {
		a.tocIndex = 0
	}
	if a.tocIndex >= len(items) {
		a.tocIndex = len(items) - 1
	}
	if focused {
		step := 0
		if rail.Shortcut(0, ui.KeyDown) {
			step = 1
		}
		if rail.Shortcut(0, ui.KeyUp) {
			step = -1
		}
		if rail.Shortcut(0, ui.KeyHome) {
			a.tocIndex = 0
			step = 0
		}
		if rail.Shortcut(0, ui.KeyEnd) {
			a.tocIndex = len(items) - 1
			step = 0
		}
		if step != 0 {
			a.tocIndex += step
			if a.tocIndex < 0 {
				a.tocIndex = 0
			}
			if a.tocIndex >= len(items) {
				a.tocIndex = len(items) - 1
			}
		}
	}
	a.tocFocused = focused

	floatIndex := float32(-1)
	pointerY := float32(-1)
	hovered := rail.Hovered()
	if hovered && h > 0 {
		if _, py, ok := rail.PointerPosition(); ok {
			pointerY = py
			top := tocPad
			bottom := tocPad + float32(len(items)-1)*gap
			f := (py - top) / (bottom - top)
			if f < 0 {
				f = 0
			}
			if f > 1 {
				f = 1
			}
			floatIndex = f * float32(len(items)-1)
		}
	}
	if floatIndex < 0 && focused {
		floatIndex = float32(a.tocIndex)
	}
	selected := active
	if focused {
		selected = a.tocIndex
	}
	if floatIndex >= 0 {
		idx := int(math.Round(float64(floatIndex)))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(items) {
			idx = len(items) - 1
		}
		selected = idx
	}
	visible := (hovered || focused) && h > 0

	tickH := float32(3.5)
	if gap < tickH {
		tickH = gap
		if tickH < 1 {
			tickH = 1
		}
	}
	const tocMaxTicks = 320
	step := 1
	draw := make([]int, 0, len(items))
	if len(items) <= tocMaxTicks {
		for i := range items {
			draw = append(draw, i)
		}
	} else {
		step = (len(items) + tocMaxTicks - 1) / tocMaxTicks
		for i := 0; i < len(items); i += step {
			draw = append(draw, i)
		}
		if draw[len(draw)-1] != len(items)-1 {
			draw = append(draw, len(items)-1)
		}
	}
	nearestDraw := func(idx int) int {
		best := draw[0]
		bestD := best - idx
		if bestD < 0 {
			bestD = -bestD
		}
		for _, i := range draw {
			d := i - idx
			if d < 0 {
				d = -d
			}
			if d < bestD {
				best, bestD = i, d
			}
		}
		return best
	}
	selectedDraw := nearestDraw(selected)
	activeDraw := nearestDraw(active)

	rail.Children(func() {
		if gap < tocGap && lastVisible >= first {
			lo, hi := -1, -1
			for i := range items {
				if items[i].row >= first {
					lo = i
					break
				}
			}
			for i := len(items) - 1; i >= 0; i-- {
				if items[i].row <= lastVisible {
					hi = i
					break
				}
			}
			if lo >= 0 && hi >= lo {
				topY := tocPad + float32(lo)*gap - 2
				botY := tocPad + float32(hi)*gap + tickH + 2
				if topY < 0 {
					topY = 0
				}
				if botY > railH {
					botY = railH
				}
				if hgt := botY - topY; hgt > 0 {
					ui.Box(c).Absolute().Left(5).Top(topY).Width(2).Height(hgt).
						Radius(1).Background(s.textMuted.Alpha(0.35)).PassThrough()
				}
			}
		}
		for _, i := range draw {
			influence := 0.0
			if floatIndex >= 0 {
				d := float64(i) - float64(floatIndex)
				influence = math.Exp(-(d * d) / (2 * 1.12 * 1.12))
			}
			target := float32(1)
			baseAlpha := float32(0.3)
			if step > 1 {
				count := step
				if i+step > len(items) {
					count = len(items) - i
				}
				baseAlpha += 0.2 * min(1, float32(math.Log2(float64(count)))/4)
			}
			color := s.textMuted.Alpha(baseAlpha)
			if floatIndex >= 0 {
				target = 1 + 3.2*float32(influence)
				color = s.textMuted.Alpha(baseAlpha).Mix(s.accent, float32(influence))
			} else if i == activeDraw {
				target = 2
				color = s.accent
			}
			if floatIndex >= 0 && i == selectedDraw {
				color = s.accent
				if target < 4 {
					target = 4
				}
			}
			scale := rail.Spring(fmt.Sprintf("toc-tick/%d", items[i].seq), target,
				ui.SpringOptions{Stiffness: 845, Damping: 58.5})
			ui.Box(c).Absolute().Left(10).
				Top(tocPad + float32(i)*gap).
				Width(8 * scale).Height(tickH).Radius(min(1.5, tickH/2)).
				Background(color).PassThrough()
		}
		if visible {
			top := tocPad
			bottom := tocPad + float32(len(items)-1)*gap
			anchorY := top + float32(selected)/float32(len(items)-1)*(bottom-top)
			if hovered && pointerY >= 0 {
				anchorY = pointerY
				if anchorY < top {
					anchorY = top
				}
				if anchorY > bottom {
					anchorY = bottom
				}
			}
			targetTop := anchorY - cardH/2
			if targetTop < 0 {
				targetTop = 0
			}
			if targetTop > h-cardH {
				targetTop = h - cardH
			}
			cardY := rail.Spring("toc-card-y", targetTop,
				ui.SpringOptions{Stiffness: 430, Damping: 41})
			cardOpacity := rail.AnimateWith("toc-card-op", 1, 140*time.Millisecond, ui.EaseOut)
			item := items[selected]
			title, description := promptParts(item.text)
			card := ui.Column(c).Absolute().Left(56).Top(cardY).
				Width(cardW).Height(cardH).Padding(10, 12).Gap(4).
				Radius(9).Clip().PassThrough().Opacity(cardOpacity)
			s.popover(card)
			card.Children(func() {
				head := ui.Row(c).Gap(7).AlignItems(ui.Center)
				head.Children(func() {
					eyebrowText(c, s, locales.Tf("PROMPT %02d", selected+1))
					ui.Spacer(c)
					ui.Text(c, item.when).Font("monospace").FontSize(9.5).
						TextColor(s.textMuted).FontFeatures("tnum")
				})
				ui.Text(c, title).FontSize(12.5).FontWeight(600).LineHeight(1.38).
					TextColor(s.text).MaxLines(2)
				if description != "" {
					ui.Text(c, description).FontSize(10.5).LineHeight(1.45).
						TextColor(s.textMuted).MaxLines(2)
				}
			})
		}
	})
	if rail.Clicked() {
		a.tocIndex = selected
		a.timeline.ScrollTo(items[selected].row, ui.Start)
	}
}

// event draws one prompt, reply, thought, operation, output, or system note
// in the continuous conversation stream.
func (a *app) event(c *ui.Context, s skin, e Event, hasPrev bool) {
	switch e.Kind {
	case KindPrompt:
		a.promptEvent(c, s, e, hasPrev)
	case KindAssistant:
		a.assistantEvent(c, s, e)
	case KindThinking:
		a.thinkingEvent(c, s, e)
	case KindTool:
		a.toolEvent(c, s, e)
	case KindResult:
		a.outputEvent(c, s, e)
	default:
		row := ui.Row(c).Padding(4, 6).Gap(8).AlignItems(ui.Center)
		row.Children(func() {
			ui.Icon(c, iconInfo).FontSize(12).TextColor(s.textMuted)
			text := e.Text
			if text == "" {
				text = locales.T("System note")
			}
			ui.Text(c, text).FontSize(11.5).TextColor(s.textMuted).Grow(1).MaxLines(3)
			ui.Text(c, clock(e.At)).FontSize(10).TextColor(s.textMuted).FontFeatures("tnum")
		})
	}
}

// promptEvent renders a user message as a lightweight, subtly tinted block
// (no heavy rounded card or drop shadow) with hover actions for copying and
// continuing context from this exact point in the conversation.
func (a *app) promptEvent(c *ui.Context, s skin, e Event, hasPrev bool) {
	sess := a.sessionSummary()
	topPad := float32(0)
	if hasPrev {
		topPad = 12
	}
	wrap := ui.Column(c).Padding(topPad, 0, 4, 0)
	wrap.Children(func() {
		if hasPrev {
			ui.Box(c).Height(1).FillWidth().Background(s.hairline)
			ui.Box(c).Height(12)
		}
		block := ui.Column(c).Padding(12, 16).Gap(7).Radius(8).
			Background(s.userSurface).Border(1, s.hairline)
		hovered := block.Hovered()
		if e.Seq == a.highlightSeq {
			p := block.Loop("match/"+fmt.Sprint(e.Seq), 1600*time.Millisecond, ui.EaseInOut)
			b := float32(1 - math.Abs(2*float64(p)-1))
			block.Border(1, s.accent.Alpha(0.35+0.35*b))
		}
		block.Children(func() {
			head := ui.Row(c).Gap(7).AlignItems(ui.Center)
			head.Children(func() {
				ui.Icon(c, iconSmile).FontSize(13).TextColor(s.textMuted)
				ui.Text(c, locales.T("You")).FontSize(11.5).FontWeight(600).TextColor(s.textSoft).SingleLine()
				if e.Meta == "subagent" {
					chip(c, s, locales.T("subagent"))
				}
				if e.Seq == a.highlightSeq {
					matched := ui.Row(c).Height(18).Padding(0, 6).Gap(5).Radius(5).AlignItems(ui.Center).
						Background(s.accent.Alpha(0.12)).Border(1, s.accent.Alpha(0.28))
					matched.Children(func() {
						led(c, s.accent)
						ui.Text(c, locales.T("matched")).FontSize(9.5).TextColor(s.accent).SingleLine()
					})
				}
				ui.Spacer(c)
				ui.Text(c, whenLabel(e.At)).FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")

				// Message-level hover actions: Copy prompt & Continue from here.
				copyKey := "prompt/" + fmt.Sprint(e.Seq)
				copied := a.copiedKey == copyKey
				if hovered || copied {
					tip := locales.T("Copy prompt")
					if copied {
						tip = locales.T("Copied")
					}
					copyBtn := ui.Button(c.Key("copy-prompt/"+fmt.Sprint(e.Seq)), "").Size(22, 22).Padding(0).Radius(5).
						Background(ui.Transparent).Border(1, ui.Transparent).
						Label(tip).Tooltip(tip)
					if copyBtn.Hovered() {
						copyBtn.Background(s.waferHover).Border(1, s.hairline)
					}
					copyBtn.Children(func() {
						if copied {
							ui.Icon(c, iconCheck).FontSize(10.5).TextColor(s.success)
							return
						}
						ui.Icon(c, iconCopy).FontSize(10.5).TextColor(s.textSoft)
					})
					if copyBtn.Clicked() {
						mygo.Clipboard.WriteText(e.Text)
						a.markCopied(copyKey)
					}
				}

				context := a.reuseContext(e.Seq)
				menuOpts := popoverMenuButton(s)
				menuOpts.At, menuOpts.Self = ui.AnchorBottomEnd, ui.AnchorTopEnd
				reuse := ui.PopoverMenuButton(c.Key("reuse/"+fmt.Sprint(e.Seq)), locales.T("Continue"), func(m *ui.Menu) {
					a.agentChoiceMenu(m, s, func(kind string) {
						switch {
						case kind == sess.Agent:
							a.reusePrompt(sess, kind, context)
						case isMigrateTarget(kind):
							a.migrateAndOpen(kind, e.Seq)
						default:
							a.reusePrompt(sess, kind, context)
						}
					})
					m.Separator()
					if m.Item(locales.T("Copy context up to here")).Chosen() {
						mygo.Clipboard.WriteText(a.conversationMarkdown(e.Seq))
						a.toastMsg = locales.T("Context copied to clipboard.")
					}
					if m.Item(locales.T("Export context up to here…")).Chosen() {
						a.exportContext(e.Seq)
					}
				}, menuOpts).Height(22).Padding(0, 8).Radius(5).FontSize(11).
					Background(ui.Transparent).Border(1, ui.Transparent).TextColor(s.textMuted).
					Tooltip(locales.T("Continue from here: resumes the same agent, or migrates history up to this prompt to another agent")).
					Label(locales.T("Continue from here"))
				if hovered || reuse.Hovered() {
					reuse.Background(s.wafer).Border(1, s.hairline).TextColor(s.textSoft)
				}
			})
			a.richText(c, s, e.Text, 13.5, s.text)
		})
	})
}

func turnSummary(events []Event) string {
	replies, ops, thoughts := 0, 0, 0
	for _, e := range events {
		switch e.Kind {
		case KindAssistant:
			replies++
		case KindTool, KindResult:
			ops++
		case KindThinking:
			thoughts++
		}
	}
	var parts []string
	if replies > 0 {
		parts = append(parts, plural(replies, "reply", "replies"))
	}
	if ops > 0 {
		parts = append(parts, plural(ops, "operation", "operations"))
	}
	if thoughts > 0 {
		parts = append(parts, plural(thoughts, "thought", "thoughts"))
	}
	if len(parts) == 0 {
		return locales.T("Details")
	}
	return strings.Join(parts, locales.T(", "))
}

// assistantEvent renders an agent reply as open, continuous prose directly on
// the reading canvas, with zero card chrome and quiet hover actions.
func (a *app) assistantEvent(c *ui.Context, s skin, e Event) {
	body := ui.Column(c).Padding(8, 6, 10, 6).Gap(7)
	hovered := body.Hovered()
	body.Children(func() {
		head := ui.Row(c).Gap(7).AlignItems(ui.Center)
		head.Children(func() {
			agentGlyph(c, s, a.detail.Session.Agent, 13, 0)
			agentLabel := a.detail.Session.AgentName
			if agentLabel == "" {
				agentLabel = agentName(a.detail.Session.Agent)
			}
			ui.Text(c, agentLabel).FontSize(11.5).FontWeight(600).TextColor(s.text).SingleLine()
			if e.Meta == "subagent" {
				chip(c, s, locales.T("subagent"))
			}
			ui.Spacer(c)
			copyKey := "reply/" + fmt.Sprint(e.Seq)
			copied := a.copiedKey == copyKey
			if hovered || copied {
				tip := locales.T("Copy reply (Markdown)")
				if copied {
					tip = locales.T("Copied")
				}
				copyBtn := ui.Button(c.Key("copy-reply/"+fmt.Sprint(e.Seq)), "").Size(22, 22).Padding(0).Radius(5).
					Background(ui.Transparent).Border(1, ui.Transparent).
					Label(tip).Tooltip(tip)
				if copyBtn.Hovered() {
					copyBtn.Background(s.ghost).Border(1, s.hairline)
				}
				copyBtn.Children(func() {
					if copied {
						ui.Icon(c, iconCheck).FontSize(10.5).TextColor(s.success)
						return
					}
					ui.Icon(c, iconCopy).FontSize(10.5).TextColor(s.textSoft)
				})
				if copyBtn.Clicked() {
					mygo.Clipboard.WriteText(e.Text)
					a.markCopied(copyKey)
				}
			}
			ui.Text(c, clock(e.At)).FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")
		})
		a.markdownEvent(c, s, e, 13, s.text.Mix(s.textSoft, 0.12))
	})
}

// thinkingEvent is a reply's reasoning, folded into a quiet collapsible module.
func (a *app) thinkingEvent(c *ui.Context, s skin, e Event) {
	open := a.openTools[e.Seq]
	if open == nil {
		open = new(bool)
		a.openTools[e.Seq] = open
	}
	cb := ui.CollapsibleBase(c.Key(fmt.Sprintf("thinking-%d", e.Seq)), open)
	trig := cb.Trigger.Height(28).Padding(0, 10).Gap(7).Radius(7).AlignItems(ui.Center).
		Border(1, ui.Transparent)
	if trig.Hovered() || *open {
		trig.Background(s.well).Border(1, s.hairline)
	}
	trig.Children(func() {
		ui.Icon(c, iconChevron).FontSize(10).TextColor(s.textMuted).Rotate(90 * cb.Progress())
		ui.Icon(c, iconSpark).FontSize(11).TextColor(s.textMuted)
		ui.Text(c, locales.T("Thinking")).FontSize(11).FontWeight(500).TextColor(s.textMuted).SingleLine()
		ui.Spacer(c)
		ui.Text(c, clock(e.At)).FontSize(10).TextColor(s.textMuted).FontFeatures("tnum")
	})
	cb.Panel(func() {
		ui.Column(c).Padding(8, 12, 10, 26).Children(func() {
			ui.Text(c, e.Text).FontSize(12).LineHeight(1.6).TextColor(s.textMuted)
		})
	})
}

// toolRunMin is how many consecutive operations become one folded ledger
// entry, so a long agent loop does not flood the reading flow.
const toolRunMin = 4

// timelineEntry is one row of the timeline: a single event or a run of
// consecutive operations folded together.
type timelineEntry struct {
	seq    int
	prompt *Event
	events []Event
}

// timelineRows builds the continuous conversation timeline, folding runs of
// consecutive tool operations into compact expandable groups.
func (a *app) timelineRows(events []Event) []timelineEntry {
	return timelineEntries(events)
}

// conversationTurns binds each prompt to the replies, thoughts and
// operations that followed it, leaving events before the first prompt as
// standalone rows.
func conversationTurns(events []Event) []timelineEntry {
	out := make([]timelineEntry, 0, len(events))
	current := -1
	for i := range events {
		e := events[i]
		if e.Kind == KindPrompt {
			out = append(out, timelineEntry{seq: e.Seq, prompt: &events[i]})
			current = len(out) - 1
			continue
		}
		if current < 0 {
			out = append(out, timelineEntry{seq: e.Seq, events: events[i : i+1]})
			continue
		}
		out[current].events = append(out[current].events, e)
	}
	return out
}

func timelineEntries(events []Event) []timelineEntry {
	out := make([]timelineEntry, 0, len(events))
	for i := 0; i < len(events); {
		if events[i].Kind == KindTool {
			j := i
			for j < len(events) && events[j].Kind == KindTool {
				j++
			}
			if j-i >= toolRunMin {
				out = append(out, timelineEntry{seq: events[i].Seq, events: events[i:j]})
				i = j
				continue
			}
		}
		entry := timelineEntry{seq: events[i].Seq, events: events[i : i+1]}
		if events[i].Kind == KindPrompt {
			entry.prompt = &events[i]
		}
		out = append(out, entry)
		i++
	}
	return out
}

// toolRun is a folded run of operations. Its summary names the tools, and
// opening it restores the individual ledger lines for inspection.
func (a *app) toolRun(c *ui.Context, s skin, events []Event) {
	first := events[0]
	open := a.openRuns[first.Seq]
	if open == nil {
		open = new(bool)
		a.openRuns[first.Seq] = open
	}
	box := ui.Column(c).Radius(7).Border(1, s.hairline).Background(s.well)
	box.Children(func() {
		cb := ui.CollapsibleBase(c.Key(fmt.Sprintf("run-%d", first.Seq)), open)
		trig := cb.Trigger.Height(30).Padding(0, 10).Gap(8).Radius(7).AlignItems(ui.Center)
		if trig.Hovered() {
			trig.Background(s.ghost)
		}
		trig.Children(func() {
			ui.Icon(c, iconChevron).FontSize(10).TextColor(s.textMuted).Rotate(90 * cb.Progress())
			ui.Icon(c, iconList).FontSize(12).TextColor(s.textMuted)
			ui.Text(c, locales.Tf("%d operations", len(events))).
				FontSize(11).FontWeight(600).TextColor(s.textSoft).SingleLine()
			ui.Text(c, toolRunSummary(events)).Font("monospace").FontSize(10.5).
				TextColor(s.textMuted).Grow(1).SingleLine()
			led(c, toolRunStatus(s, events))
		})
		cb.Panel(func() {
			ui.Column(c).Padding(4, 6, 6, 14).Gap(2).
				BorderWidth(1, 0, 0, 0).BorderColor(s.hairline).
				Children(func() {
					for _, e := range events {
						a.toolEvent(c, s, e)
					}
				})
		})
	})
}

func toolRunSummary(events []Event) string {
	names := make([]string, 0, 3)
	seen := map[string]bool{}
	for _, e := range events {
		name := e.Tool
		if name == "" {
			name = locales.T("tool")
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		if len(names) < 3 {
			names = append(names, name)
		}
	}
	summary := strings.Join(names, locales.T(", "))
	if extra := len(seen) - len(names); extra > 0 {
		summary += fmt.Sprintf(" +%d", extra)
	}
	return summary
}

func toolRunStatus(s skin, events []Event) ui.Color {
	status := "ok"
	for _, e := range events {
		if e.Status == "error" {
			status = "error"
			break
		}
		if e.Status == "running" {
			status = "running"
		}
	}
	switch status {
	case "error":
		return s.danger
	case "running":
		return s.accent
	}
	return s.success
}

// toolEvent is one operation: a compact collapsible module showing tool name,
// summary/file reference, and status dot; expands to inspect arguments/output.
func (a *app) toolEvent(c *ui.Context, s skin, e Event) {
	open := a.openTools[e.Seq]
	if open == nil {
		open = new(bool)
		a.openTools[e.Seq] = open
	}
	statusColor := s.accent
	switch e.Status {
	case "ok":
		statusColor = s.success
	case "error":
		statusColor = s.danger
	}
	cb := ui.CollapsibleBase(c.Key(fmt.Sprintf("tool-%d", e.Seq)), open)
	trig := cb.Trigger.Height(29).Padding(0, 10).Gap(8).Radius(7).AlignItems(ui.Center).
		Border(1, s.hairline).Background(s.well)
	if trig.Hovered() {
		trig.Background(s.waferHover)
	}
	trig.Children(func() {
		toolName := e.Tool
		if toolName == "" {
			toolName = locales.T("tool")
		}
		ui.Icon(c, toolIcon(e.Tool)).FontSize(12).TextColor(s.textMuted)
		ui.Text(c, toolName).Font("monospace").FontSize(11).FontWeight(600).TextColor(s.textSoft).SingleLine()
		ui.Text(c, e.Summary).Font("monospace").FontSize(10.5).TextColor(s.textMuted).Grow(1).SingleLine()
		led(c, statusColor)
		ui.Icon(c, iconChevron).FontSize(10).TextColor(s.textMuted).Rotate(90 * cb.Progress())
	})
	cb.Panel(func() {
		body := ui.Column(c).Padding(8, 12, 10, 26).Gap(10)
		body.Children(func() {
			a.toolSection(c, s, "Arguments", e.Input)
			a.toolSection(c, s, "Output", e.Output)
			if e.Input == "" && e.Output == "" {
				ui.Text(c, locales.T("No arguments or output recorded.")).FontSize(11).TextColor(s.textMuted)
			}
		})
	})
}

// outputEvent is an unpaired tool result, kept as compact as a tool line.
func (a *app) outputEvent(c *ui.Context, s skin, e Event) {
	open := a.openTools[e.Seq]
	if open == nil {
		open = new(bool)
		a.openTools[e.Seq] = open
	}
	cb := ui.CollapsibleBase(c.Key(fmt.Sprintf("output-%d", e.Seq)), open)
	trig := cb.Trigger.Height(29).Padding(0, 10).Gap(8).Radius(7).AlignItems(ui.Center).
		Border(1, s.hairline).Background(s.well)
	if trig.Hovered() {
		trig.Background(s.waferHover)
	}
	trig.Children(func() {
		ui.Icon(c, iconFile).FontSize(12).TextColor(s.textMuted)
		ui.Text(c, locales.T("output")).Font("monospace").FontSize(11).FontWeight(600).TextColor(s.textSoft).SingleLine()
		ui.Text(c, oneLine(e.Output)).Font("monospace").FontSize(10.5).TextColor(s.textMuted).Grow(1).SingleLine()
		ui.Icon(c, iconChevron).FontSize(10).TextColor(s.textMuted).Rotate(90 * cb.Progress())
	})
	cb.Panel(func() {
		ui.Column(c).Padding(8, 12, 10, 26).Children(func() {
			a.codeWell(c, s, e.Output)
		})
	})
}

// richText shows text with fenced code blocks as recessed wells.
func (a *app) richText(c *ui.Context, s skin, text string, size float32, color ui.Color) {
	if strings.TrimSpace(text) == "" {
		return
	}
	parts := strings.Split(text, "```")
	for i, part := range parts {
		if i%2 == 1 {
			body := part
			if nl := strings.IndexByte(body, '\n'); nl >= 0 {
				lang := strings.TrimSpace(body[:nl])
				body = body[nl+1:]
				_ = lang
			}
			body = strings.TrimSuffix(body, "\n")
			if strings.TrimSpace(body) == "" {
				continue
			}
			a.codeWell(c, s, body)
			continue
		}
		part = strings.Trim(part, "\n")
		if strings.TrimSpace(part) == "" {
			continue
		}
		ui.Text(c, part).FontSize(size).LineHeight(1.62).TextColor(color)
	}
}

// codeWell is a recessed block of monospace text. The timeline's selection
// scope owns it, so it adds none of its own.
func (a *app) codeWell(c *ui.Context, s skin, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	e := ui.Text(c, text).Font("monospace").FontSize(11.5).LineHeight(1.52).
		TextColor(s.textSoft).Padding(10, 12).Radius(7).MaxLines(60)
	s.sunk(e)
	e.Border(1, s.hairline)
}

// toolSection is a labeled block of a tool's arguments or output.
func (a *app) toolSection(c *ui.Context, s skin, label, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	sec := ui.Column(c).Gap(4)
	sec.Children(func() {
		head := ui.Row(c).Gap(8).AlignItems(ui.Center)
		head.Children(func() {
			label := locales.T(label)
			eyebrowText(c, s, label)
			ui.Spacer(c)
			copyBtn := ui.Button(c, "").Size(22, 22).Padding(0).Radius(5).
				Background(ui.Transparent).Border(1, ui.Transparent).
				Label(locales.Tf("Copy %s", strings.ToLower(label))).Tooltip(locales.T("Copy"))
			if copyBtn.Hovered() {
				copyBtn.Background(s.ghost).Border(1, s.hairline)
			}
			copyBtn.Children(func() {
				ui.Icon(c, iconCopy).FontSize(11).TextColor(s.textMuted)
			})
			if copyBtn.Clicked() {
				mygo.Clipboard.WriteText(text)
			}
		})
		a.codeWell(c, s, text)
	})
}

// toolIcon picks a line icon for an operation by its name.
func toolIcon(name string) *ui.SVG {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "web"), strings.Contains(n, "fetch"), strings.Contains(n, "http"), strings.Contains(n, "browse"):
		return iconGlobe
	case strings.Contains(n, "grep"), strings.Contains(n, "search"), strings.Contains(n, "glob"), strings.Contains(n, "find"):
		return iconSearch
	case strings.Contains(n, "write"), strings.Contains(n, "edit"), strings.Contains(n, "apply"), strings.Contains(n, "patch"), strings.Contains(n, "create"):
		return iconPencil
	case strings.Contains(n, "read"), strings.Contains(n, "view"), strings.Contains(n, "open"), strings.Contains(n, "cat"), strings.Contains(n, "file"):
		return iconFile
	case strings.Contains(n, "plan"), strings.Contains(n, "todo"), strings.Contains(n, "task"):
		return iconList
	}
	return iconTerm
}

func (a *app) emptyTimeline(c *ui.Context, s skin) {
	ui.Column(c).Padding(24, 4).Gap(4).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconInfo).FontSize(12).TextColor(s.textMuted)
			ui.Text(c, locales.T("Nothing here yet.")).FontSize(13).Bold()
		})
		if len(a.detail.Events) == 0 {
			ui.Text(c, locales.T("This session recorded no messages.")).FontSize(11.5).TextColor(s.textMuted)
		} else {
			ui.Text(c, locales.T("Switch the filter to see the rest of the conversation.")).FontSize(11.5).TextColor(s.textMuted)
		}
	})
}
