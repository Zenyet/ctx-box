package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"ctx-box/locales"
)

// openMigrate prepares the dialog for the selected session.
func (a *app) openMigrate() {
	sess := a.sessionSummary()
	if sess.ID == "" {
		return
	}
	a.openMigrateSession(sess, false, migrateTargetFor(sess.Agent))
}

// openMigrateSession opens the dialog for one session, or for every
// session of its agent, with a target already chosen.
func (a *app) openMigrateSession(sess Session, all bool, target string) {
	if sess.ID == "" {
		return
	}
	if target == "" || target == sess.Agent {
		target = migrateTargetFor(sess.Agent)
	}
	a.migrateOpen = true
	a.migrateSession = sess
	a.migrateScope = 0
	if all && a.countSessions(sess.Agent) > 1 {
		a.migrateScope = 1
	}
	a.migrateTarget = target
	a.migrateModel = ""
	a.migrating = false
	a.migrateDone = 0
	a.migrateTotal = 0
	a.migrateErr = ""
	a.migrateDetail = SessionDetail{}
	a.migratePromptChecks = map[int]*bool{}
	a.migrateSelReady = false
	a.migrateLoading = false
	a.loadMigrateDetail(sess)
}

// loadMigrateDetail reads the session's turns so the dialog can offer
// prompt-level selection. The selected session may already be loaded.
func (a *app) loadMigrateDetail(sess Session) {
	if a.detail.Session.ID == sess.ID && len(a.detail.Events) > 0 {
		a.migrateDetail = a.detail
		a.initMigrateSelection()
		return
	}
	a.migrateLoading = true
	win := a.win
	if win == nil {
		a.migrateLoading = false
		return
	}
	go func() {
		detail, err := a.lib.Detail(sess.ID)
		win.Update(func() {
			if !a.migrateOpen || a.migrateSession.ID != sess.ID {
				return
			}
			a.migrateLoading = false
			if err != nil {
				a.migrateErr = err.Error()
				return
			}
			a.migrateDetail = detail
			a.initMigrateSelection()
		})
	}()
}

func (a *app) initMigrateSelection() {
	if a.migrateSelReady {
		return
	}
	checks := map[int]*bool{}
	for _, e := range a.migrateDetail.Events {
		if e.Kind == KindPrompt {
			on := true
			checks[e.Seq] = &on
		}
	}
	a.migratePromptChecks = checks
	a.migrateSelReady = true
}

func promptEvents(events []Event) []Event {
	var out []Event
	for _, e := range events {
		if e.Kind == KindPrompt {
			out = append(out, e)
		}
	}
	return out
}

func (a *app) selectedPrompts() int {
	if !a.migrateSelReady {
		return 0
	}
	n := 0
	for _, e := range promptEvents(a.migrateDetail.Events) {
		if ptr := a.migratePromptChecks[e.Seq]; ptr != nil && *ptr {
			n++
		}
	}
	return n
}

func (a *app) selectionMap() map[int]bool {
	out := map[int]bool{}
	for seq, ptr := range a.migratePromptChecks {
		if ptr != nil {
			out[seq] = *ptr
		}
	}
	return out
}

func filterSelectedTurns(events []Event, sel map[int]bool) []Event {
	out := make([]Event, 0, len(events))
	include := false
	for _, e := range events {
		if e.Kind == KindPrompt {
			include = sel[e.Seq]
			if include {
				out = append(out, e)
			}
			continue
		}
		if include {
			out = append(out, e)
		}
	}
	return out
}

// openMigrateAgent opens bulk migration for an agent.
func (a *app) openMigrateAgent(kind, target string) {
	for _, sess := range a.state.Sessions {
		if sess.Agent == kind {
			a.openMigrateSession(sess, true, target)
			return
		}
	}
}

func migrateTargetFor(source string) string {
	switch source {
	case AgentClaude:
		return AgentOMP
	case AgentOMP:
		return AgentCodex
	case AgentCodex:
		return AgentClaude
	}
	return AgentOMP
}

func migrateTargetsFor(source string) []string {
	out := make([]string, 0, len(migrateTargets))
	for _, target := range migrateTargets {
		if target != source {
			out = append(out, target)
		}
	}
	return out
}

func (a *app) migrateDialog(c *ui.Context, s skin) {
	if !a.migrateOpen {
		return
	}
	sess := a.migrateSession
	if sess.ID == "" {
		a.migrateOpen = false
		return
	}
	targets := migrateTargetsFor(sess.Agent)
	if len(targets) == 0 {
		a.migrateOpen = false
		return
	}
	valid := false
	for _, target := range targets {
		if target == a.migrateTarget {
			valid = true
			break
		}
	}
	if !valid {
		a.migrateTarget = targets[0]
	}
	sourceCount := a.countSessions(sess.Agent)
	if sourceCount < 1 {
		sourceCount = 1
	}
	if a.migrateScope == 1 && sourceCount < 2 {
		a.migrateScope = 0
	}
	count, prompts, ops, tokens := a.migrateTotals()
	totalPrompts := len(promptEvents(a.migrateDetail.Events))
	selectedPromptCount := a.selectedPrompts()

	_, winH := c.Size()
	bodyH := min(float32(610), max(float32(320), winH-280))

	ui.DialogBase(c, &a.migrateOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(s.scrim())
		panel.Width(640).MaxWidthPercent(94).Padding(22).Gap(14).Radius(16).Clip().Label(locales.T("Migrate history"))
		a.dialogSurface(panel, s)
		panel.Children(func() {
			head := ui.Row(c).Gap(16).AlignItems(ui.Start)
			head.Children(func() {
				ui.Column(c).Gap(4).Grow(1).Children(func() {
					eyebrowText(c, s, locales.T("PORTABLE HISTORY"))
					ui.Text(c, locales.T("Move history to another agent")).FontSize(21).Bold().LetterSpacing(-0.5)
					ui.Text(c, locales.T("Pick the scope, pick a destination, then review what is written. The source files are read-only.")).
						FontSize(12).TextColor(s.textSoft).LineHeight(1.55)
				})
				if iconButton(c, s, "migrate-close", iconClose, locales.T("Close")) {
					a.migrateOpen = false
				}
			})

			ui.Scroll(c).Height(bodyH).Children(func() {
				ui.Column(c).Gap(20).Children(func() {
					a.migrateSourceSection(c, s, sess, sourceCount, count, prompts, ops, tokens)
					a.migrateTargetSection(c, s, targets)
					a.migrateReviewSection(c, s, sess, count, tokens)
				})
			})

			if a.migrateErr != "" {
				ui.Text(c, a.migrateErr).FontSize(11).TextColor(s.danger).LineHeight(1.45)
			}

			foot := ui.Column(c).Gap(10).Padding(12, 0, 0, 0).
				BorderWidth(1, 0, 0, 0).BorderColor(s.hairline)
			foot.Children(func() {
				if a.migrating {
					pct := 0.0
					if a.migrateTotal > 0 {
						pct = float64(a.migrateDone) / float64(a.migrateTotal)
					}
					ui.Progress(c, pct).Label(locales.T("Writing migrated sessions"))
					ui.Text(c, locales.Tf("%d of %d", a.migrateDone, a.migrateTotal)).
						FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")
				}
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if !a.migrating {
						if ui.Button(c, locales.T("Cancel")).Height(30).Padding(0, 13).Radius(8).Clicked() {
							a.migrateOpen = false
						}
					}
					label := locales.Tf("Migrate %d to %s", count, agentName(a.migrateTarget))
					if count == 1 {
						label = locales.Tf("Migrate to %s", agentName(a.migrateTarget))
					}
					if a.migrateScope == 0 && a.migrateSelReady && totalPrompts > 1 {
						if selectedPromptCount == 0 {
							label = locales.T("Select prompts")
						} else if selectedPromptCount < totalPrompts {
							label = locales.Tf("Migrate %s to %s", plural(selectedPromptCount, "prompt", "prompts"), agentName(a.migrateTarget))
						}
					}
					if a.migrating {
						label = locales.Tf("Migrating %d%%", progressPercent(ScanProgress{Done: a.migrateDone, Total: a.migrateTotal}))
					}
					blocked := a.migrating || a.migrateTarget == sess.Agent || count == 0 || a.migrateLoading
					if a.migrateScope == 0 && a.migrateSelReady && totalPrompts > 0 && selectedPromptCount == 0 {
						blocked = true
					}
					btn := ui.PrimaryButton(c, label).Height(30).Padding(0, 15).Radius(8).
						Disabled(blocked)
					if btn.Clicked() {
						a.startMigrate()
					}
				})
			})
		})
	})
}

func (a *app) migrateSourceSection(c *ui.Context, s skin, sess Session, sourceCount, count int, prompts, ops, tokens int64) {
	ui.Column(c).Gap(8).Children(func() {
		migrateStep(c, s, "1", locales.T("SOURCE"))
		card := ui.Column(c).Padding(10, 12).Gap(10).Radius(10)
		s.raised(card)
		card.Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				badge(c, s, sess.Agent, false)
				ui.Column(c).Gap(1).Grow(1).Children(func() {
					title := sess.Title
					sourceName := sess.AgentName
					if sourceName == "" {
						sourceName = agentName(sess.Agent)
					}
					if a.migrateScope == 1 {
						title = locales.Tf("%s history", sourceName)
					}
					if title == "" {
						title = locales.T("Untitled session")
					}
					ui.Text(c, title).FontSize(12.5).FontWeight(600).SingleLine()
					sub := sourceName
					if a.migrateScope == 1 {
						sub = locales.Tn(sourceCount, "%d session from this agent", "%d sessions from this agent")
					}
					ui.Text(c, sub).FontSize(10.5).TextColor(s.textMuted).SingleLine()
				})
				chip(c, s, locales.T("source"))
			})

			if sourceCount > 1 {
				labels := []string{locales.T("This session"), locales.Tf("All %d sessions", sourceCount)}
				seg := ui.SegmentedBase(c.Key("migrate-scope"), &a.migrateScope, 2)
				seg.Track.Padding(3).Gap(1).Radius(9).FillEqually().
					Background(s.well).Border(1, s.rimWell).Label(locales.T("Migration scope"))
				seg.Track.Children(func() {
					for i, label := range labels {
						item := seg.Segment(i).Padding(4, 8).Radius(7)
						color := s.textSoft
						if i == a.migrateScope {
							item.Background(s.waferActive).Border(1, s.hairline)
							color = s.text
						} else {
							item.Border(1, ui.Transparent)
						}
						item.Children(func() {
							ui.Text(c, label).FontSize(11).TextColor(color).SingleLine()
						})
					}
				})
			}

			ui.Row(c).Wrap().GapX(6).GapY(6).Children(func() {
				migrateMetric(c, s, locales.T("SESSIONS"), fmt.Sprint(count))
				migrateMetric(c, s, locales.T("PROMPTS"), exactNum(prompts))
				migrateMetric(c, s, locales.T("OPERATIONS"), exactNum(ops))
				if tokens > 0 {
					migrateMetric(c, s, locales.T("TOKENS"), exactNum(tokens))
				}
			})

			if a.migrateScope == 0 {
				a.migratePromptPicker(c, s)
			}
		})
	})
}

// migratePromptPicker lets a single-session migration choose whole turns.
func (a *app) migratePromptPicker(c *ui.Context, s skin) {
	prompts := promptEvents(a.migrateDetail.Events)
	if a.migrateLoading {
		row := ui.Row(c).Gap(8).AlignItems(ui.Center)
		row.Children(func() {
			ui.Progress(c, -1).Width(70)
			ui.Text(c, locales.T("Reading prompts…")).FontSize(10.5).TextColor(s.textMuted)
		})
		return
	}
	if !a.migrateSelReady || len(prompts) <= 1 {
		return
	}
	selected := a.selectedPrompts()
	head := ui.Row(c).Gap(8).AlignItems(ui.Center)
	head.Children(func() {
		eyebrowText(c, s, locales.T("PROMPTS"))
		ui.Text(c, locales.Tf("%d of %d", selected, len(prompts))).
			FontSize(9.5).TextColor(s.textMuted).FontFeatures("tnum")
		ui.Spacer(c)
		for _, choice := range []struct {
			label string
			on    bool
		}{{locales.T("Select all"), true}, {locales.T("Clear"), false}} {
			choice := choice
			btn := ui.Button(c, choice.label).FontSize(9.5).Height(18).Padding(0, 5).Radius(4).
				Background(ui.Transparent).Border(1, ui.Transparent).TextColor(s.textMuted)
			if btn.Hovered() {
				btn.Background(s.ghost).Border(1, s.hairline)
			}
			if btn.Clicked() {
				for _, p := range prompts {
					if ptr := a.migratePromptChecks[p.Seq]; ptr != nil {
						*ptr = choice.on
					}
				}
			}
		}
	})
	list := ui.Column(c).Gap(2)
	list.Children(func() {
		for i, p := range prompts {
			p := p
			ptr := a.migratePromptChecks[p.Seq]
			if ptr == nil {
				on := true
				ptr = &on
				a.migratePromptChecks[p.Seq] = ptr
			}
			checked := *ptr
			row := ui.CheckboxBase(c.Key(fmt.Sprintf("migrate-prompt/%d", p.Seq)), ptr).
				Padding(4, 6).Gap(8).Radius(7).AlignItems(ui.Center).
				Label(locales.Tf("Prompt %d: %s", i+1, truncateRunes(oneLine(p.Text), 80)))
			if row.Hovered() {
				row.Background(s.ghost)
			}
			row.Tooltip(p.Text)
			row.Children(func() {
				ui.Text(c, fmt.Sprintf("%02d", i+1)).Font("monospace").FontSize(9).
					TextColor(s.textMuted).Width(18).SingleLine()
				box := ui.Box(c).Size(14, 14).Center().Radius(4)
				if checked {
					box.Background(s.accent).Border(1, s.hairlineHover)
					box.Children(func() {
						ui.Icon(c, iconCheck).FontSize(9).TextColor(ui.RGBA(255, 255, 255, 1))
					})
				} else {
					s.raised(box)
				}
				ui.Column(c).Gap(0).Grow(1).Children(func() {
					ui.Text(c, truncateRunes(oneLine(p.Text), 110)).FontSize(10.5).
						TextColor(s.textSoft).SingleLine()
					ui.Text(c, clock(p.At)).FontSize(9).TextColor(s.textMuted).FontFeatures("tnum")
				})
			})
		}
	})
}

func (a *app) migrateTargetSection(c *ui.Context, s skin, targets []string) {
	ui.Column(c).Gap(8).Children(func() {
		migrateStep(c, s, "2", locales.T("TARGET"))
		row := ui.Row(c).Gap(8).AlignItems(ui.Stretch)
		row.Children(func() {
			for _, target := range targets {
				target := target
				selected := a.migrateTarget == target
				card := ui.ButtonBase(c.Key("migrate-target/"+target)).
					Padding(10, 11).Gap(8).Radius(10).Grow(1).AlignItems(ui.Start).
					Label(locales.Tf("Migrate to %s", agentName(target)))
				if selected {
					s.chosen(card)
					card.Border(1, s.hairlineHover)
				} else {
					card.Background(s.wafer).Border(1, s.hairline)
				}
				card.Disabled(a.migrating)
				card.Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							badge(c, s, target, true)
							ui.Text(c, agentName(target)).FontSize(11.5).FontWeight(600).Grow(1).SingleLine()
							if selected {
								ui.Icon(c, iconCheck).FontSize(11).TextColor(s.accent)
							}
						})
						ui.Text(c, shortHome(migrateTargetRoot(target))).Font("monospace").
							FontSize(9).TextColor(s.textMuted).SingleLine()
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							if a.targetStoreFound(target) {
								led(c, s.success)
								ui.Text(c, locales.T("store detected")).FontSize(9).TextColor(s.textMuted)
							} else {
								led(c, s.warning)
								ui.Text(c, locales.T("will be created")).FontSize(9).TextColor(s.textMuted)
							}
						})
					})
				})
				if card.Clicked() {
					a.migrateTarget = target
				}
			}
		})
	})
}

func (a *app) migrateReviewSection(c *ui.Context, s skin, sess Session, count int, tokens int64) {
	ui.Column(c).Gap(8).Children(func() {
		migrateStep(c, s, "3", locales.T("REVIEW"))
		card := ui.Column(c).Padding(10, 12).Gap(10).Radius(10)
		s.raised(card)
		card.Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				badge(c, s, sess.Agent, true)
				sourceName := sess.AgentName
				if sourceName == "" {
					sourceName = agentName(sess.Agent)
				}
				ui.Text(c, sourceName).FontSize(11.5).FontWeight(600)
				ui.Text(c, "→").FontSize(12).TextColor(s.textMuted)
				badge(c, s, a.migrateTarget, true)
				ui.Text(c, agentName(a.migrateTarget)).FontSize(11.5).FontWeight(600)
				ui.Spacer(c)
				ui.Text(c, locales.Tn(count, "%d new file", "%d new files")).
					FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")
			})

			ui.Row(c).Wrap().GapX(5).GapY(5).Children(func() {
				for _, label := range []string{
					locales.T("Prompts"),
					locales.T("Replies"),
					locales.T("Thinking"),
					locales.T("Tool calls"),
					locales.T("Token counts"),
				} {
					migratePreserved(c, s, label)
				}
			})

			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					eyebrowText(c, s, locales.T("MODEL"))
					ui.Text(c, locales.T("optional")).FontSize(9.5).TextColor(s.textMuted)
				})
				ui.TextInput(c, &a.migrateModel).Height(28).FontSize(12).
					Placeholder(locales.T("Use each session's recorded model")).Disabled(a.migrating).
					Label(locales.T("Model recorded in the migrated session"))
			})

			dest := ui.Row(c).Gap(7).AlignItems(ui.Center)
			dest.Children(func() {
				ui.Icon(c, iconFolder).FontSize(11).TextColor(s.textMuted)
				ui.Text(c, shortHome(migrateTargetRoot(a.migrateTarget))).Font("monospace").
					FontSize(10.5).TextColor(s.textMuted).SingleLine()
				ui.Spacer(c)
				if tokens > 0 {
					ui.Text(c, locales.Tf("%s tokens", exactNum(tokens))).FontSize(10).TextColor(s.textMuted).FontFeatures("tnum")
				}
			})

			ui.Text(c, locales.T("Agent-only metadata such as workspace indexes, file snapshots and UI state is regenerated by the destination. The original session files are never changed.")).
				FontSize(10.5).TextColor(s.textMuted).LineHeight(1.5)
		})
	})
}

func migrateStep(c *ui.Context, s skin, number, title string) {
	row := ui.Row(c).Gap(8).AlignItems(ui.Center)
	row.Children(func() {
		n := ui.Box(c).Size(18, 18).Center().Radius(9).Background(s.wafer).Border(1, s.hairline)
		n.Children(func() {
			ui.Text(c, number).FontSize(9.5).FontWeight(600).TextColor(s.textSoft)
		})
		eyebrowText(c, s, title)
	})
}

func migrateMetric(c *ui.Context, s skin, label, value string) ui.Element {
	pill := ui.Row(c).Height(22).Padding(0, 8).Gap(6).Radius(999).AlignItems(ui.Center)
	s.raised(pill)
	pill.Children(func() {
		eyebrowText(c, s, label)
		ui.Text(c, value).FontSize(10.5).FontWeight(600).TextColor(s.textSoft).FontFeatures("tnum").SingleLine()
	})
	return pill
}

func migratePreserved(c *ui.Context, s skin, label string) ui.Element {
	pill := ui.Row(c).Height(20).Padding(0, 8).Gap(5).Radius(999).AlignItems(ui.Center)
	pill.Background(s.wafer).Border(1, s.hairline)
	pill.Children(func() {
		ui.Icon(c, iconCheck).FontSize(9).TextColor(s.success)
		ui.Text(c, label).FontSize(10).TextColor(s.textMuted).SingleLine()
	})
	return pill
}

func (a *app) countSessions(kind string) int {
	n := 0
	for _, s := range a.state.Sessions {
		if s.Agent == kind {
			n++
		}
	}
	return n
}

func (a *app) migrateTotals() (count int, prompts, ops, tokens int64) {
	count = 1
	if a.migrateScope == 0 {
		prompts = int64(a.migrateSession.Prompts)
		ops = int64(a.migrateSession.Tools)
		tokens = a.migrateSession.TokensIn + a.migrateSession.TokensOut
		if a.migrateSelReady {
			allPrompts := promptEvents(a.migrateDetail.Events)
			if len(allPrompts) > 0 {
				sel := a.selectionMap()
				prompts, ops = 0, 0
				all := true
				for _, p := range allPrompts {
					if !sel[p.Seq] {
						all = false
					}
				}
				include := false
				for _, e := range a.migrateDetail.Events {
					if e.Kind == KindPrompt {
						include = sel[e.Seq]
						if include {
							prompts++
						}
						continue
					}
					if include && (e.Kind == KindTool || e.Kind == KindResult) {
						ops++
					}
				}
				if !all {
					tokens = 0
				}
				return
			}
		}
		return
	}
	count = 0
	prompts, ops, tokens = 0, 0, 0
	for _, s := range a.state.Sessions {
		if s.Agent != a.migrateSession.Agent {
			continue
		}
		count++
		prompts += int64(s.Prompts)
		ops += int64(s.Tools)
		tokens += s.TokensIn + s.TokensOut
	}
	if count == 0 {
		count = 1
	}
	return
}

func (a *app) targetStoreFound(kind string) bool {
	for _, src := range a.sources {
		if src.Kind == kind && src.Found {
			return true
		}
	}
	return false
}

// startMigrate writes new native sessions in the target store off the UI
// thread. The source library is only read.
func (a *app) startMigrate() {
	if a.migrating {
		return
	}
	sess := a.migrateSession
	if sess.ID == "" {
		return
	}
	target := a.migrateTarget
	if target == sess.Agent {
		a.migrateErr = locales.T("Choose an agent other than the source.")
		return
	}
	scope := a.migrateScope
	selReady := a.migrateSelReady && scope == 0
	sel := a.selectionMap()
	if scope == 0 && a.migrateLoading {
		a.migrateErr = locales.T("Wait for the prompts to finish loading.")
		return
	}
	if selReady {
		total := len(promptEvents(a.migrateDetail.Events))
		selected := 0
		for _, p := range promptEvents(a.migrateDetail.Events) {
			if sel[p.Seq] {
				selected++
			}
		}
		if total > 0 && selected == 0 {
			a.migrateErr = locales.T("Select at least one prompt to migrate.")
			return
		}
	}
	ids := []string{sess.ID}
	if scope == 1 {
		ids = nil
		seen := map[string]bool{}
		for _, s := range a.state.Sessions {
			if s.Agent == sess.Agent && !seen[s.ID] {
				seen[s.ID] = true
				ids = append(ids, s.ID)
			}
		}
		if !seen[sess.ID] {
			ids = append(ids, sess.ID)
		}
	}
	if len(ids) == 0 {
		a.migrateErr = locales.T("There are no sessions to migrate.")
		return
	}
	model := strings.TrimSpace(a.migrateModel)
	a.migrating = true
	a.migrateDone = 0
	a.migrateTotal = len(ids)
	a.migrateErr = ""
	win := a.win
	if win == nil {
		a.migrating = false
		return
	}
	go func() {
		failed := 0
		var firstErr error
		for i, id := range ids {
			detail, err := a.lib.Detail(id)
			if err == nil && scope == 0 && selReady {
				prompts := promptEvents(detail.Events)
				if len(prompts) > 0 {
					all := true
					selected := 0
					for _, p := range prompts {
						if sel[p.Seq] {
							selected++
						} else {
							all = false
						}
					}
					filtered := filterSelectedTurns(detail.Events, sel)
					if len(filtered) == 0 {
						err = errors.New(locales.T("no prompts were selected"))
					} else {
						tools := 0
						for _, e := range filtered {
							if e.Kind == KindTool {
								tools++
							}
						}
						detail.Events = filtered
						detail.Session.Prompts = selected
						detail.Session.Tools = tools
						if !all {
							detail.Session.TokensIn = 0
							detail.Session.TokensOut = 0
						}
					}
				}
			}
			if err == nil {
				_, _, err = writeMigratedSession(detail, target, model)
			}
			if err != nil {
				failed++
				if firstErr == nil {
					firstErr = err
				}
			}
			win.Update(func() {
				a.migrateDone = i + 1
			})
		}
		win.Update(func() {
			a.migrating = false
			if failed > 0 {
				a.migrateErr = locales.Tf("%d of %d sessions could not be migrated: %v", failed, len(ids), firstErr)
				a.toastMsg = a.migrateErr
				return
			}
			a.migrateOpen = false
			a.scanChoice[target] = true
			a.toastMsg = locales.Tf("Migrated %s to %s.", plural(len(ids), "session", "sessions"), agentName(target))
			a.startScan()
		})
	}()
}
