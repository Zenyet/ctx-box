package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// detailPane shows one session: its facts and the timeline of what was
// asked and done.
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
				ui.Text(c, "Reading the session…").FontSize(11.5).TextColor(s.textMuted)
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
				if entry.prompt != nil {
					a.turn(c, s, entry)
					return
				}
				if len(entry.events) > 1 {
					a.toolRun(c, s, entry.events)
					return
				}
				a.event(c, s, entry.events[0])
			}).Grow(1).Padding(14, 24, 24, 72).Gap(8).Selectable()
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
	return Session{ID: a.selectedID, Title: "Reading…", AgentName: "…"}
}

func (a *app) emptyDetail(c *ui.Context, s skin) {
	ui.Column(c).Grow(1).FillHeight().Center().Padding(32).Children(func() {
		emptyPlate(c, s, iconMessage, "Every question you asked, every move it made.",
			"Pick a session to inspect its prompts, commands, edits and searches — read straight from the agent's own logs.",
			func() {
				search := ui.Button(c, "").Height(30).Padding(0, 12).Gap(7).Radius(8)
				search.Children(func() {
					ui.Icon(c, iconSearch).FontSize(13)
					ui.Text(c, "Search").FontSize(12)
					kbd(c, s, keyHint())
				})
				if search.Clicked() {
					a.searchOpen = true
					a.searchHandle.Focus(c)
					a.searchHandle.SelectAll(c)
				}
				if !a.state.Settings.Scanned {
					if ui.PrimaryButton(c, "Scan your agents").Height(30).Padding(0, 14).Radius(8).Clicked() {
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
	e := ui.Box(c).Height(18).MaxWidth(300).Padding(0, 6).Radius(5).Center().
		Background(s.wafer).Border(1, s.hairline).Tooltip(model)
	e.Children(func() {
		ui.Text(c, model).Font("monospace").FontSize(10).TextColor(s.textSoft).SingleLine()
	})
	return e
}

// sessionHead is the session's title, its provenance and a single quiet
// strip of readings, so the timeline below carries the detail.
func (a *app) sessionHead(c *ui.Context, s skin, sess Session) {
	head := ui.Column(c).Padding(18, 26, 14, 26).Gap(14).
		BorderWidth(0, 0, 1, 0).BorderColor(s.hairline).
		Gradient(s.glass.Alpha(0.42), s.canvas.Alpha(0), 180)
	head.Children(func() {
		winW, _ := c.Size()
		compact := winW-sidebarWidth-sessionsWidth < 660
		top := ui.Row(c).Gap(12).AlignItems(ui.Center)
		hovered := top.Hovered()
		top.Children(func() {
			p := hoverProgress(top, "head/"+sess.ID, hovered)
			logo := badge(c, s, sess.Agent, false)
			logo.Scale(1+0.04*p, 1+0.04*p)

			ui.Column(c).Gap(3).Grow(1).Children(func() {
				title := sess.Title
				if title == "" {
					title = "Reading…"
				}
				ui.Text(c, title).FontSize(18).Bold().LetterSpacing(-0.4).SingleLine()
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, sess.AgentName).FontSize(11.5).TextColor(s.textSoft).
						SingleLine().Tooltip(strings.Join(sessionModels(sess), ", "))
					project := cwdName(sess.Cwd)
					if project == "" {
						project = "unknown project"
					}
					maxProject := float32(220)
					if compact {
						maxProject = 150
					}
					if sess.Cwd == "" {
						ui.Text(c, project).Font("monospace").FontSize(11).TextColor(s.textMuted).
							SingleLine().MaxWidth(maxProject)
					} else {
						link := ui.ButtonBase(c).Padding(2, 6).Gap(5).Radius(6).AlignItems(ui.Center)
						linkHover := link.Hovered()
						lp := hoverProgress(link, "project/"+sess.ID, linkHover)
						if linkHover {
							link.Background(s.ghost)
						}
						link.Children(func() {
							linkColor := s.accent.Mix(s.text, 0.3)
							if linkHover {
								linkColor = s.accent.Mix(s.text, 0.05)
							}
							ui.Icon(c, iconFolder).FontSize(11).TextColor(linkColor).Scale(1+0.08*lp, 1+0.08*lp)
							ui.Text(c, project).Font("monospace").FontSize(11).TextColor(linkColor).
								SingleLine().MaxWidth(maxProject).Tooltip("Open " + sess.Cwd)
						})
						if link.Clicked() {
							if err := mygo.Shell.OpenPath(sess.Cwd); err != nil {
								a.toastMsg = err.Error()
							}
						}
					}
					if sess.MigratedFrom != "" {
						migratedChip(c, s, sess.MigratedFrom)
					}
				})
				models := sessionModels(sess)
				if len(models) > 0 {
					line := ui.Row(c).Wrap().GapX(5).GapY(4).AlignItems(ui.Center).PaddingY(1)
					line.Children(func() {
						eyebrowText(c, s, "MODELS")
						limit := 3
						if compact {
							limit = 2
						}
						for i, m := range models {
							if i >= limit {
								more := modelChip(c, s, fmt.Sprintf("+%d", len(models)-limit))
								more.Tooltip(strings.Join(models, "\n"))
								break
							}
							modelChip(c, s, m)
						}
					})
				}
			})

			if iconButton(c, s, "migrate", iconMigrate, "Migrate this history ("+migrateHint()+")") {
				a.openMigrate()
			}
			if iconButton(c, s, "copy-path", iconCopy, "Copy the session file path") {
				mygo.Clipboard.WriteText(sess.Path)
			}
			if iconButton(c, s, "reveal", iconFolder, "Show the session file in the file manager") {
				if err := a.lib.Reveal(sess.Path); err != nil {
					a.toastMsg = err.Error()
				}
			}
		})

		pills := ui.Row(c).Wrap().GapX(6).GapY(6).AlignItems(ui.Center)
		pills.Children(func() {
			statPill(c, s, "ASKS", fmt.Sprint(sess.Prompts), true)
			statPill(c, s, "OPERATIONS", fmt.Sprint(sess.Tools), true)
			if span := spanLabel(sess.Start, sess.End); span != "" && span != "—" {
				statPill(c, s, "SPAN", span, true)
			}
			if sess.TokensIn+sess.TokensOut > 0 {
				tokenPill(c, s, sess.TokensIn, sess.TokensOut)
			}
			if started := dateTime(sess.Start); started != "" && started != "—" {
				statPill(c, s, "STARTED", started, false)
			}
		})
	})
}

// statPill is one quiet instrument reading, a wafer pill rather than a
// column of naked numbers.
func statPill(c *ui.Context, s skin, label, value string, strong bool) ui.Element {
	pill := ui.Row(c).Height(26).Padding(0, 10).Gap(7).Radius(999).AlignItems(ui.Center)
	s.raised(pill)
	pill.Children(func() {
		eyebrowText(c, s, label)
		color := s.textMuted
		weight := 500
		if strong {
			color = s.textSoft
			weight = 600
		}
		ui.Text(c, value).FontSize(11.5).FontWeight(weight).TextColor(color).
			FontFeatures("tnum").SingleLine()
	})
	return pill
}

// tokenPill reads input and output tokens as directions, with no dot
// between them.
func tokenPill(c *ui.Context, s skin, in, out int64) ui.Element {
	pill := ui.Row(c).Height(26).Padding(0, 10).Gap(8).Radius(999).AlignItems(ui.Center)
	s.raised(pill)
	pill.Children(func() {
		eyebrowText(c, s, "TOKENS")
		inGroup := ui.Row(c).Gap(3).AlignItems(ui.Center).Tooltip("Input tokens")
		inGroup.Children(func() {
			ui.Text(c, "↑").FontSize(10).TextColor(s.textMuted)
			ui.Text(c, exactNum(in)).FontSize(11.5).FontWeight(600).
				TextColor(s.textSoft).FontFeatures("tnum").SingleLine()
		})
		outGroup := ui.Row(c).Gap(3).AlignItems(ui.Center).Tooltip("Output tokens")
		outGroup.Children(func() {
			ui.Text(c, "↓").FontSize(10).TextColor(s.textMuted)
			ui.Text(c, exactNum(out)).FontSize(11.5).FontWeight(600).
				TextColor(s.textSoft).FontFeatures("tnum").SingleLine()
		})
	})
	return pill
}

// timelineControls filters the timeline by prompts or operations.
func (a *app) timelineControls(c *ui.Context, s skin, shown int) {
	row := ui.Row(c).Padding(12, 24, 4, 24).Gap(12).AlignItems(ui.Center)
	row.Children(func() {
		label := fmt.Sprintf("TIMELINE %d", shown)
		eyebrowText(c, s, strings.ToUpper(label))
		ui.Spacer(c)
		opts := []struct {
			icon  *ui.SVG
			name  string
			value int
		}{
			{iconList, "All", 0},
			{iconAsk, "Asks", 1},
			{iconTerm, "Operations", 2},
		}
		filter := ui.Row(c).Gap(4).AlignItems(ui.Center)
		filter.Children(func() {
			for _, o := range opts {
				o := o
				selected := a.filter == o.value
				tile := tilePlate(c, s, "timeline/"+o.name, o.name, selected, 28, func() {
					if a.filter != o.value {
						a.filter = o.value
						a.timeline = ui.ListState{}
					}
				})
				hovered := tile.Hovered()
				p := hoverProgress(tile, "tile/timeline/"+o.name, hovered)
				color := s.textSoft
				if selected {
					color = s.text
				}
				tile.Children(func() {
					ui.Icon(c, o.icon).FontSize(13).TextColor(color).
						Scale(1+0.08*p, 1+0.08*p)
				})
			}
		})
	})
}

// promptParts gives the scrubber card a title and a description, as the
// reference component's items do, from a prompt that is often one sentence.
func promptParts(text string) (string, string) {
	one := oneLine(text)
	if one == "" {
		return "Untitled prompt", ""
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

// timelineTOC is a ChatGPT-style scrubber beside the conversation: a
// dense rail of ticks that expand around the pointer, while a floating
// preview card springs to the selected prompt. The active tick is always
// visible; the card appears on pointer or keyboard focus.
func (a *app) timelineTOC(c *ui.Context, s skin, entries []timelineEntry, avail float32) {
	type tocItem struct {
		row  int
		seq  int
		text string
		when string
	}
	items := make([]tocItem, 0, len(entries))
	for i, entry := range entries {
		if entry.prompt == nil {
			continue
		}
		text := oneLine(entry.prompt.Text)
		if text == "" {
			text = "Untitled prompt"
		}
		when := clock(entry.prompt.At)
		if when == "" {
			when = "—"
		}
		items = append(items, tocItem{
			row: i, seq: entry.prompt.Seq, text: text, when: when,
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
		cardH  = float32(108)
	)
	// Few prompts keep the small fixed gap; many prompts compress to fit
	// the visible height, so the tail of a long timeline stays reachable.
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
		Absolute().Left(0).Top(0).Width(56).Height(railH).
		Background(ui.Transparent).Border(0, ui.Transparent).
		Label("Timeline contents")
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

	tickH := float32(4)
	if gap < tickH {
		tickH = gap
		if tickH < 1 {
			tickH = 1
		}
	}
	// Beyond a few hundred prompts, draw one tick per bucket: the rail
	// stays a readable density map and the pointer still selects the exact
	// prompt from the full list.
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
		// Only a compressed rail needs the viewport line: at the natural
		// spacing the ticks are short enough to see the whole timeline.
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
				target = 1 + 3.5*float32(influence)
				color = s.textMuted.Alpha(baseAlpha).Mix(s.accent, float32(influence))
			} else if i == activeDraw {
				target = 2
				color = s.accent
			}
			if floatIndex >= 0 && i == selectedDraw {
				color = s.accent
				if target < 4.5 {
					target = 4.5
				}
			}
			scale := rail.Spring(fmt.Sprintf("toc-tick/%d", items[i].seq), target,
				ui.SpringOptions{Stiffness: 845, Damping: 58.5})
			ui.Box(c).Absolute().Left(11).
				Top(tocPad + float32(i)*gap).
				Width(9 * scale).Height(tickH).Radius(min(1.5, tickH/2)).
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
			card := ui.Column(c).Absolute().Left(64).Top(cardY).
				Width(cardW).Height(cardH).Padding(10, 12).Gap(4).
				Radius(10).Clip().PassThrough().Opacity(cardOpacity)
			s.popover(card)
			card.Children(func() {
				head := ui.Row(c).Gap(7).AlignItems(ui.Center)
				head.Children(func() {
					eyebrowText(c, s, fmt.Sprintf("PROMPT %02d", selected+1))
					ui.Spacer(c)
					ui.Text(c, item.when).Font("monospace").FontSize(9).
						TextColor(s.textMuted).FontFeatures("tnum")
				})
				ui.Text(c, title).FontSize(12.5).FontWeight(600).LineHeight(1.4).
					TextColor(s.text).MaxLines(2)
				if description != "" {
					ui.Text(c, description).FontSize(10.5).LineHeight(1.5).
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

// event draws one prompt, reply, thought, operation or system note.
func (a *app) event(c *ui.Context, s skin, e Event) {
	switch e.Kind {
	case KindPrompt:
		a.promptEvent(c, s, e)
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
				text = "System note"
			}
			ui.Text(c, text).FontSize(11).TextColor(s.textMuted).Grow(1).MaxLines(3)
			ui.Text(c, clock(e.At)).FontSize(10).TextColor(s.textMuted).FontFeatures("tnum")
		})
	}
}

// promptEvent is the raised card of something the user asked.
func (a *app) promptEvent(c *ui.Context, s skin, e Event) {
	card := ui.Column(c).Padding(14, 16).Gap(9).Radius(12)
	s.card(card)
	if e.Seq == a.highlightSeq {
		p := card.Loop("match/"+fmt.Sprint(e.Seq), 1600*time.Millisecond, ui.EaseInOut)
		b := float32(1 - math.Abs(2*float64(p)-1))
		card.InsetShadow(0, 0, 0, 1, s.accent.Alpha(0.2+0.35*b))
	}
	card.Children(func() {
		a.promptContent(c, s, e)
	})
}

func (a *app) promptContent(c *ui.Context, s skin, e Event) {
	sess := a.sessionSummary()
	head := ui.Row(c).Gap(8).AlignItems(ui.Center)
	head.Children(func() {
		mark := ui.Box(c).Size(22, 22).Center().Radius(11).
			Background(s.wafer).Border(1, s.hairline).
			InsetShadow(0, 0.5, 0, 0, s.specular).
			Tooltip("You asked")
		mark.Children(func() {
			ui.Icon(c, iconSmile).FontSize(13).TextColor(s.textSoft)
		})
		if e.Meta == "subagent" {
			chip(c, s, "subagent")
		}
		if e.Seq == a.highlightSeq {
			matched := ui.Row(c).Height(18).Padding(0, 6).Gap(5).Radius(5).AlignItems(ui.Center)
			p := matched.Loop("match-chip/"+fmt.Sprint(e.Seq), 1600*time.Millisecond, ui.EaseInOut)
			b := float32(1 - math.Abs(2*float64(p)-1))
			matched.Background(s.accent.Alpha(0.08+0.08*b)).
				Border(1, s.accent.Alpha(0.14+0.2*b))
			matched.Children(func() {
				led(c, s.accent.Alpha(0.5+0.5*b)).Scale(1+0.15*b, 1+0.15*b)
				ui.Text(c, "matched").FontSize(9.5).TextColor(s.accent.Mix(s.text, 0.35)).SingleLine()
			})
		}
		ui.Spacer(c)
		ui.Text(c, whenLabel(e.At)).FontSize(10).TextColor(s.textMuted).FontFeatures("tnum")
		context := a.reuseContext(e.Seq)
		menuOpts := popoverMenuButton(s)
		menuOpts.At, menuOpts.Self = ui.AnchorBottom, ui.AnchorTop
		reuse := ui.PopoverMenuButton(c, "Reuse", func(m *ui.Menu) {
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
		}, menuOpts)
		reuse.Height(26).Padding(0, 10).Radius(7).FontSize(11.5).
			Tooltip("Reuse this prompt: resumes the same agent, or migrates its history to another agent and opens it").Label("Reuse this prompt in an agent")
	})
	a.richText(c, s, e.Text, 13.5, s.text)
}

// turn is a prompt with its replies folded underneath. The prompt is
// always visible; the work it caused opens only when the user asks.
func (a *app) turn(c *ui.Context, s skin, entry timelineEntry) {
	prompt := *entry.prompt
	open := a.openTurns[prompt.Seq]
	if open == nil {
		open = new(bool)
		a.openTurns[prompt.Seq] = open
	}
	card := ui.Column(c).Padding(14, 16).Gap(9).Radius(12)
	s.card(card)
	if prompt.Seq == a.highlightSeq {
		p := card.Loop("match/"+fmt.Sprint(prompt.Seq), 1600*time.Millisecond, ui.EaseInOut)
		b := float32(1 - math.Abs(2*float64(p)-1))
		card.InsetShadow(0, 0, 0, 1, s.accent.Alpha(0.2+0.35*b))
	}
	card.Children(func() {
		a.promptContent(c, s, prompt)
		if len(entry.events) == 0 {
			return
		}
		cb := ui.CollapsibleBase(c.Key(fmt.Sprintf("turn-%d", prompt.Seq)), open)
		trig := cb.Trigger.Height(28).Padding(0, 10).Gap(7).Radius(999).
			AlignItems(ui.Center).AlignSelf(ui.Start).
			Border(1, s.hairline).InsetShadow(0, 0.5, 0, 0, s.specular)
		hovered := trig.Hovered()
		p := hoverProgress(trig, fmt.Sprintf("turn/%d", prompt.Seq), hovered)
		trig.Background(s.wafer.Mix(s.waferHover, p)).
			Border(1, s.hairline.Mix(s.hairlineHover, p))
		trig.Children(func() {
			ui.Icon(c, iconChevron).FontSize(10).
				TextColor(s.textMuted.Mix(s.text, p)).
				Rotate(90 * cb.Progress())
			ui.Text(c, turnSummary(entry.events)).FontSize(10.5).FontWeight(500).
				TextColor(s.textSoft.Mix(s.text, p)).SingleLine()
		})
		cb.Panel(func() {
			panel := ui.Column(c).Padding(2, 0, 0, 0).Gap(8)
			panel.Children(func() {
				for _, row := range timelineEntries(entry.events) {
					if len(row.events) > 1 {
						a.toolRun(c, s, row.events)
						continue
					}
					a.event(c, s, row.events[0])
				}
			})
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
		return "Details"
	}
	return strings.Join(parts, ", ")
}

// assistantEvent is a reply: plain prose with the agent's mark, so the
// user's own prompts stay the raised cards on the page.
func (a *app) assistantEvent(c *ui.Context, s skin, e Event) {
	body := ui.Column(c).Padding(2, 4, 2, 4).Gap(6)
	body.Children(func() {
		head := ui.Row(c).Gap(8).AlignItems(ui.Center)
		head.Children(func() {
			if logo := agentLogo(a.detail.Session.Agent); logo != nil {
				ui.Icon(c, logo).FontSize(12).TextColor(s.textMuted)
			} else {
				ui.Icon(c, iconSpark).FontSize(12).TextColor(s.textMuted)
			}
			ui.Text(c, a.detail.Session.AgentName).FontSize(11).FontWeight(600).TextColor(s.textSoft).SingleLine()
			if e.Meta == "subagent" {
				chip(c, s, "subagent")
			}
			ui.Spacer(c)
			copyKey := "reply/" + fmt.Sprint(e.Seq)
			copied := a.copiedKey == copyKey
			tip := "Copy reply (Markdown)"
			if copied {
				tip = "Copied"
			}
			copy := ui.Button(c.Key("copy-reply/"+fmt.Sprint(e.Seq)), "").Size(20, 20).Padding(0).Radius(5).
				Background(ui.Transparent).Border(1, ui.Transparent).
				Label(tip).Tooltip(tip)
			if copy.Hovered() {
				copy.Background(s.ghost).Border(1, s.hairline)
			}
			copy.Children(func() {
				if copied {
					ui.Icon(c, iconCheck).FontSize(10).TextColor(s.success)
					return
				}
				ui.Icon(c, iconCopy).FontSize(10).TextColor(s.textMuted)
			})
			if copy.Clicked() {
				mygo.Clipboard.WriteText(e.Text)
				a.markCopied(copyKey)
			}
			ui.Text(c, clock(e.At)).FontSize(10).TextColor(s.textMuted).FontFeatures("tnum")
		})
		a.markdownEvent(c, s, e, 12.5, s.textSoft)
	})
}

// thinkingEvent is a reply's reasoning, folded away into one quiet line.
func (a *app) thinkingEvent(c *ui.Context, s skin, e Event) {
	open := a.openTools[e.Seq]
	if open == nil {
		open = new(bool)
		a.openTools[e.Seq] = open
	}
	cb := ui.CollapsibleBase(c.Key(fmt.Sprintf("thinking-%d", e.Seq)), open)
	trig := cb.Trigger.Height(26).Padding(2, 8).Gap(7).Radius(7)
	if trig.Hovered() {
		trig.Background(s.ghost)
	}
	trig.Children(func() {
		ui.Icon(c, iconChevron).FontSize(10).TextColor(s.textMuted).Rotate(90 * cb.Progress())
		ui.Icon(c, iconSpark).FontSize(11).TextColor(s.textMuted)
		eyebrowText(c, s, "Thinking")
		ui.Spacer(c)
		ui.Text(c, clock(e.At)).FontSize(9.5).TextColor(s.textMuted).FontFeatures("tnum")
	})
	cb.Panel(func() {
		ui.Column(c).Padding(0, 8, 10, 26).Children(func() {
			ui.Text(c, e.Text).FontSize(11.5).LineHeight(1.55).TextColor(s.textMuted)
		})
	})
}

// toolRunMin is how many consecutive operations become one folded ledger
// entry, so a long agent loop does not fill the timeline with single rows.
const toolRunMin = 4

// timelineEntry is one row of the timeline: a single event, a run of
// consecutive operations folded together, or a prompt with its replies.
type timelineEntry struct {
	seq    int
	prompt *Event
	events []Event
}

// timelineRows groups a prompt with everything the agent did in response;
// filtered views keep their flat rows.
func (a *app) timelineRows(events []Event) []timelineEntry {
	if a.filter != 0 {
		return timelineEntries(events)
	}
	hasPrompt := false
	for _, e := range events {
		if e.Kind == KindPrompt {
			hasPrompt = true
			break
		}
	}
	if !hasPrompt {
		return timelineEntries(events)
	}
	return conversationTurns(events)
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
		out = append(out, timelineEntry{seq: events[i].Seq, events: events[i : i+1]})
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
	cb := ui.CollapsibleBase(c.Key(fmt.Sprintf("run-%d", first.Seq)), open)
	trig := cb.Trigger.Height(28).Padding(2, 8).Gap(8).Radius(7)
	if trig.Hovered() {
		trig.Background(s.ghost)
	}
	trig.Children(func() {
		ui.Icon(c, iconChevron).FontSize(10).TextColor(s.textMuted).Rotate(90 * cb.Progress())
		ui.Icon(c, iconList).FontSize(12).TextColor(s.textMuted)
		ui.Text(c, fmt.Sprintf("%d operations", len(events))).
			FontSize(10.5).Bold().TextColor(s.textSoft).SingleLine()
		ui.Text(c, toolRunSummary(events)).Font("monospace").FontSize(10.5).
			TextColor(s.textMuted).Grow(1).SingleLine()
		led(c, toolRunStatus(s, events))
	})
	cb.Panel(func() {
		ui.Column(c).Padding(2, 4, 2, 16).Gap(2).Children(func() {
			for _, e := range events {
				a.toolEvent(c, s, e)
			}
		})
	})
}

func toolRunSummary(events []Event) string {
	names := make([]string, 0, 3)
	seen := map[string]bool{}
	for _, e := range events {
		name := e.Tool
		if name == "" {
			name = "tool"
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		if len(names) < 3 {
			names = append(names, name)
		}
	}
	summary := strings.Join(names, ", ")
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

// toolEvent is one operation: a dense ledger line, expanded only when the
// user asks for the arguments or the output.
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
	trig := cb.Trigger.Height(28).Padding(2, 8).Gap(8).Radius(7)
	if trig.Hovered() {
		trig.Background(s.ghost)
	}
	trig.Children(func() {
		toolName := e.Tool
		if toolName == "" {
			toolName = "tool"
		}
		ui.Icon(c, toolIcon(e.Tool)).FontSize(12).TextColor(s.textMuted)
		ui.Text(c, toolName).Font("monospace").FontSize(10.5).Bold().TextColor(s.textSoft).SingleLine()
		ui.Text(c, e.Summary).Font("monospace").FontSize(10.5).TextColor(s.textMuted).Grow(1).SingleLine()
		led(c, statusColor)
		ui.Icon(c, iconChevron).FontSize(10).TextColor(s.textMuted).Rotate(90 * cb.Progress())
	})
	cb.Panel(func() {
		body := ui.Column(c).Padding(2, 8, 10, 30).Gap(10)
		body.Children(func() {
			a.toolSection(c, s, "Arguments", e.Input)
			a.toolSection(c, s, "Output", e.Output)
			if e.Input == "" && e.Output == "" {
				ui.Text(c, "No arguments or output recorded.").FontSize(11).TextColor(s.textMuted)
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
	trig := cb.Trigger.Height(28).Padding(2, 8).Gap(8).Radius(7)
	if trig.Hovered() {
		trig.Background(s.ghost)
	}
	trig.Children(func() {
		ui.Icon(c, iconFile).FontSize(12).TextColor(s.textMuted)
		ui.Text(c, "output").Font("monospace").FontSize(10.5).Bold().TextColor(s.textSoft).SingleLine()
		ui.Text(c, oneLine(e.Output)).Font("monospace").FontSize(10.5).TextColor(s.textMuted).Grow(1).SingleLine()
		ui.Icon(c, iconChevron).FontSize(10).TextColor(s.textMuted).Rotate(90 * cb.Progress())
	})
	cb.Panel(func() {
		ui.Column(c).Padding(2, 8, 10, 30).Children(func() {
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
			code := ui.Text(c, body).Font("monospace").FontSize(11).FontFeatures("tnum").
				LineHeight(1.5).TextColor(s.textSoft).Padding(9, 11).Radius(8)
			s.sunk(code)
			code.MaxLines(48)
			continue
		}
		part = strings.Trim(part, "\n")
		if strings.TrimSpace(part) == "" {
			continue
		}
		ui.Text(c, part).FontSize(size).LineHeight(1.6).TextColor(color)
	}
}

// codeWell is a recessed block of monospace text. The timeline's selection
// scope owns it, so it adds none of its own.
func (a *app) codeWell(c *ui.Context, s skin, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	e := ui.Text(c, text).Font("monospace").FontSize(11).LineHeight(1.5).
		TextColor(s.textSoft).Padding(9, 11).Radius(8).MaxLines(60)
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
			eyebrowText(c, s, label)
			ui.Spacer(c)
			copy := ui.Button(c, "").Size(22, 22).Padding(0).Radius(5).
				Background(ui.Transparent).Border(1, ui.Transparent).Label("Copy " + strings.ToLower(label)).Tooltip("Copy")
			if copy.Hovered() {
				copy.Background(s.ghost).Border(1, s.hairline)
			}
			copy.Children(func() {
				ui.Icon(c, iconCopy).FontSize(11).TextColor(s.textMuted)
			})
			if copy.Clicked() {
				mygo.Clipboard.WriteText(text)
			}
		})
		well := ui.Text(c, text).Font("monospace").FontSize(11).LineHeight(1.5).
			TextColor(s.textSoft).Padding(9, 11).Radius(7).MaxLines(40)
		s.sunk(well)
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
			ui.Text(c, "Nothing here yet.").FontSize(13).Bold()
		})
		if len(a.detail.Events) == 0 {
			ui.Text(c, "This session recorded no messages.").FontSize(11.5).TextColor(s.textMuted)
		} else {
			ui.Text(c, "Switch the filter to see the rest of the conversation.").FontSize(11.5).TextColor(s.textMuted)
		}
	})
}
