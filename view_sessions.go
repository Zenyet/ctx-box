package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ctx-box/locales"
)

// sessionListItem is either a date-group header or a session row in the
// virtualized Session Explorer list.
type sessionListItem struct {
	header  string
	session *Session
}

// groupSessionsByDate buckets sessions into Today, Yesterday, Previous 7 Days,
// and Older while preserving each bucket's order and ensuring every header is unique.
func groupSessionsByDate(sessions []Session, now time.Time) []sessionListItem {
	if len(sessions) == 0 {
		return nil
	}
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	yesterdayStart := todayStart.AddDate(0, 0, -1)
	weekStart := todayStart.AddDate(0, 0, -7)

	labels := []string{
		locales.T("Today"),
		locales.T("Yesterday"),
		locales.T("Previous 7 Days"),
		locales.T("Older"),
	}
	buckets := make([][]*Session, len(labels))
	for i := range sessions {
		when := sessions[i].End
		if when.IsZero() {
			when = sessions[i].Start
		}
		idx := 3
		if !when.IsZero() {
			local := when.In(now.Location())
			switch {
			case !local.Before(todayStart):
				idx = 0
			case !local.Before(yesterdayStart):
				idx = 1
			case !local.Before(weekStart):
				idx = 2
			}
		}
		buckets[idx] = append(buckets[idx], &sessions[i])
	}

	items := make([]sessionListItem, 0, len(sessions)+len(labels))
	for i, group := range buckets {
		if len(group) == 0 {
			continue
		}
		items = append(items, sessionListItem{header: labels[i]})
		for _, s := range group {
			items = append(items, sessionListItem{session: s})
		}
	}
	return items
}

// sessionPane is the middle-column Session Explorer: header, inline filter,
// quick tabs (All / Recent / Starred), and date-grouped session list.
func (a *app) sessionPane(c *ui.Context, s skin) {
	sessions := a.visibleSessions()
	items := groupSessionsByDate(sessions, time.Now())

	pane := ui.Column(c).Width(sessionsWidth).FillHeight().
		BorderWidth(0, 1, 0, 0).BorderColor(s.hairline).
		Background(s.panel)
	pane.Children(func() {
		// 1. Header: Sessions title + quiet tabular total count.
		head := ui.Row(c).Padding(12, 14, 8, 14).Gap(6).AlignItems(ui.Center)
		head.Children(func() {
			title := locales.T("Sessions")
			if a.agent != "all" {
				title = agentName(a.agent)
			}
			ui.Text(c, title).FontSize(13).FontWeight(650).LetterSpacing(-0.15).TextColor(s.text).SingleLine()
			ui.Text(c, fmt.Sprint(len(sessions))).FontSize(11.5).TextColor(s.textMuted).FontFeatures("tnum").SingleLine()
			ui.Spacer(c)
		})

		// 2. Inline search input for rapid session filtering.
		ui.Column(c).Padding(0, 12, 8, 12).Children(func() {
			focused := a.sessionQueryHandle.Focused(c)
			search := ui.Row(c).Height(28).Padding(0, 8).Gap(6).Radius(7).
				Background(s.well).Border(1, s.rimWell).AlignItems(ui.Center)
			if focused {
				search.Border(1, s.accent.Alpha(0.45))
			}
			search.Children(func() {
				iconColor := s.textMuted
				if focused || a.query != "" {
					iconColor = s.textSoft
				}
				ui.Icon(c, iconSearch).FontSize(12).TextColor(iconColor)
				ui.TextInput(c, &a.query).Bind(&a.sessionQueryHandle).
					Placeholder(locales.T("Filter sessions…")).Label(locales.T("Filter sessions")).
					Search().FontSize(12).Background(ui.Transparent).Border(0, ui.Transparent).
					Padding(0).Grow(1)
				if a.query != "" {
					clear := ui.Button(c.Key("clear-session-filter"), "").Size(18, 18).Padding(0).Radius(4).
						Background(ui.Transparent).Border(0, ui.Transparent).
						Label(locales.T("Clear filter")).Tooltip(locales.T("Clear filter"))
					clear.Children(func() {
						ui.Icon(c, iconClose).FontSize(10).TextColor(s.textMuted)
					})
					if clear.Clicked() {
						a.query = ""
					}
				}
			})
		})

		// 3. Quick filter tabs: All, Recent, Starred.
		ui.Row(c).Padding(0, 12, 8, 12).Gap(4).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(s.hairline).
			Children(func() {
				tabs := []struct {
					label string
					val   int
				}{
					{locales.T("All"), 0},
					{locales.T("Recent"), 1},
					{locales.T("Starred"), 2},
				}
				for _, tab := range tabs {
					tab := tab
					active := a.sessionTab == tab.val
					btn := ui.ButtonBase(c.Key(fmt.Sprintf("session-tab-%d", tab.val))).
						Height(24).Padding(0, 9).Radius(6).AlignItems(ui.Center)
					if active {
						btn.Background(s.waferActive).Border(1, s.hairline)
					} else if btn.Hovered() {
						btn.Background(s.ghost).Border(1, ui.Transparent)
					} else {
						btn.Background(ui.Transparent).Border(1, ui.Transparent)
					}
					color := s.textMuted
					weight := 500
					if active {
						color = s.text
						weight = 600
					} else if btn.Hovered() {
						color = s.textSoft
					}
					btn.Children(func() {
						ui.Text(c, tab.label).FontSize(11.5).FontWeight(weight).TextColor(color).SingleLine()
					})
					if btn.Clicked() {
						a.sessionTab = tab.val
					}
				}
				ui.Spacer(c)
			})

		// 4. Date-grouped virtualized session list.
		a.selectedRow = -1
		for i, item := range items {
			if item.session != nil && item.session.ID == a.selectedID {
				a.selectedRow = i
				break
			}
		}
		a.sessions.Selected = &a.selectedRow

		listTheme := s.theme()
		listTheme.Accent = ui.Transparent
		listTheme.AccentText = s.text
		listTheme.InactiveAccent = ui.Transparent
		ui.Themed(c, listTheme).Grow(1).Background(ui.Transparent).Children(func() {
			list := ui.List(c, &a.sessions, len(items)).
				ItemKey(func(i int) any {
					if items[i].session != nil {
						return items[i].session.ID
					}
					return "group/" + items[i].header
				}).
				Grow(1).Padding(6, 8, 24, 8).Gap(1).
				Rows(func(r ui.ListRow) {
					item := items[r.Index]
					if item.session == nil {
						a.sessionGroupHeader(c, s, item.header, r.Index == 0)
						return
					}
					a.sessionRow(c, s, *item.session, item.session.ID == a.selectedID, r.Hovered())
				})
			list.Children(func() {
				a.emptySessions(c, s, sessions)
			})
			if (list.Changed() || list.Submitted()) && a.selectedRow >= 0 && a.selectedRow < len(items) {
				if sess := items[a.selectedRow].session; sess != nil {
					a.selectSession(sess.ID)
				}
			}
		})
	})
}

func (a *app) sessionGroupHeader(c *ui.Context, s skin, label string, first bool) {
	topPad := float32(10)
	if first {
		topPad = 4
	}
	ui.Row(c).Padding(topPad, 8, 4, 8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(s.textMuted).SingleLine()
	})
}

// sessionRow renders a compact, scannable two-line session entry with hover actions.
func (a *app) sessionRow(c *ui.Context, s skin, sess Session, active, rowHovered bool) {
	starred := a.isStarred(sess.ID)
	ui.Themed(c, s.menuTheme()).Background(ui.Transparent).Children(func() {
		row := ui.Row(c).Padding(7, 8).Gap(8).Radius(7).Border(1, ui.Transparent).
			AlignItems(ui.Center)
		hovered := rowHovered || row.Hovered()
		if active {
			row.Background(s.waferActive).Border(1, s.hairline)
		} else if hovered {
			row.Background(s.ghost)
		}
		row.Children(func() {
			p := hoverProgress(row, "session/"+sess.ID, hovered)
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				// Line 1: Agent brand mark + Session title (primary visual weight).
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					agentGlyph(c, s, sess.Agent, 14, p)
					title := sess.Title
					if title == "" {
						title = locales.T("Untitled session")
					}
					titleColor := s.textSoft
					if active || hovered {
						titleColor = s.text
					} else {
						titleColor = s.text.Mix(s.textSoft, 0.12)
					}
					ui.Text(c, title).FontSize(12.5).FontWeight(550).SingleLine().
						TextColor(titleColor).Grow(1)

					// Hover action (Star) or persistent subtle Star if starred.
					if hovered || starred {
						starTip := locales.T("Star session")
						if starred {
							starTip = locales.T("Unstar session")
						}
						starBtn := ui.Button(c.Key("star/"+sess.ID), "").Size(20, 20).Padding(0).Radius(4).
							Background(ui.Transparent).Border(0, ui.Transparent).
							Label(starTip).Tooltip(starTip)
						if starBtn.Hovered() {
							starBtn.Background(s.waferHover)
						}
						starBtn.Children(func() {
							if starred {
								ui.Icon(c, iconStarFill).FontSize(11).TextColor(s.warning)
							} else {
								ui.Icon(c, iconStar).FontSize(11).TextColor(s.textMuted)
							}
						})
						if starBtn.Clicked() {
							a.toggleStar(sess.ID)
						}
					}
				})

				// Line 2: Quiet metadata — Agent · Project · Msg count · Relative time.
				ui.Row(c).Gap(5).Padding(0, 0, 0, 21).AlignItems(ui.Center).Children(func() {
					agentLabel := sess.AgentName
					if agentLabel == "" {
						agentLabel = agentName(sess.Agent)
					}
					project := cwdName(sess.Cwd)
					metaParts := make([]string, 0, 3)
					if agentLabel != "" {
						metaParts = append(metaParts, agentLabel)
					}
					if project != "" && !strings.EqualFold(project, agentLabel) {
						metaParts = append(metaParts, project)
					}
					msgs := sess.Prompts
					if msgs > 0 {
						metaParts = append(metaParts, plural(msgs, "ask", "asks"))
					}
					ui.Text(c, strings.Join(metaParts, " · ")).
						FontSize(11).TextColor(s.textMuted).SingleLine().Grow(1)

					when := sess.End
					if when.IsZero() {
						when = sess.Start
					}
					ui.Text(c, shortRel(when)).FontSize(10.5).TextColor(s.textMuted).
						FontFeatures("tnum").SingleLine()
				})
			})
		})
		row.PopoverMenu(func(m *ui.Menu) {
			a.sessionContextMenu(m, s, sess)
		}, popoverMenu(s))
	})
}

// agentGlyph draws an agent's brand mark directly without a heavy box plate.
func agentGlyph(c *ui.Context, s skin, kind string, size, hover float32) {
	if logo := agentLogo(kind); logo != nil {
		if kind == AgentOMP {
			ui.Image(c, logo).Size(size, size).Scale(1+0.05*hover, 1+0.05*hover)
			return
		}
		ui.Icon(c, logo).FontSize(size).TextColor(s.agentColor(kind)).Scale(1+0.05*hover, 1+0.05*hover)
		return
	}
	ui.Text(c, codeAgent(kind)).Font("monospace").FontSize(size * 0.65).Bold().
		TextColor(s.agentColor(kind)).SingleLine()
}

func (a *app) sessionContextMenu(m *ui.Menu, s skin, sess Session) {
	if m.Item(locales.T("Open session")).Chosen() {
		a.selectSession(sess.ID)
	}
	starLabel := locales.T("Star session")
	if a.isStarred(sess.ID) {
		starLabel = locales.T("Unstar session")
	}
	if m.Item(starLabel).Chosen() {
		a.toggleStar(sess.ID)
	}
	m.Separator()
	if m.Item(locales.T("Copy session path")).Disabled(sess.Path == "").Chosen() {
		mygo.Clipboard.WriteText(sess.Path)
	}
	if m.Item(locales.T("Reveal in file manager")).Disabled(sess.Path == "").Chosen() {
		if err := a.lib.Reveal(sess.Path); err != nil {
			a.toastMsg = err.Error()
		}
	}
	m.Submenu(locales.T("Continue in another agent"), func(m *ui.Menu) {
		a.agentChoiceMenu(m, s, func(kind string) {
			a.openAgentTerminal(sess, kind)
		})
	})
	m.Separator()
	if m.Item(locales.T("Migrate history…")).Shortcut(ui.Cmd|ui.Shift, ui.KeyM).Chosen() {
		a.openMigrateSession(sess, false, migrateTargetFor(sess.Agent))
	}
	m.Submenu(locales.T("Migrate to"), func(m *ui.Menu) {
		for _, target := range migrateTargetsFor(sess.Agent) {
			item := m.Item(agentName(target))
			item.Tooltip(locales.Tf("Write a new %s session. The original stays untouched.", agentName(target)))
			if item.Chosen() {
				a.openMigrateSession(sess, false, target)
			}
		}
	})
	if a.countSessions(sess.Agent) > 1 {
		sourceName := sess.AgentName
		if sourceName == "" {
			sourceName = agentName(sess.Agent)
		}
		if m.Item(locales.Tf("Migrate all from %s…", sourceName)).Chosen() {
			a.openMigrateSession(sess, true, "")
		}
	}
	m.Separator()
	if m.Item(locales.T("Delete session")).Tooltip(locales.T("Back up the session, then move it to the Trash")).Chosen() {
		a.deleteSession(sess)
	}
}

// shortRel is the compact relative age of a session.
func shortRel(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	d := time.Since(at)
	switch {
	case d < time.Minute:
		return locales.T("now")
	case d < time.Hour:
		return locales.Tf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return locales.Tf("%dh", int(d.Hours()))
	case d < 7*24*time.Hour:
		return locales.Tf("%dd", int(d.Hours()/24))
	}
	return shortDate(at)
}

// emptySessions tells what to do when the list has no rows.
func (a *app) emptySessions(c *ui.Context, s skin, sessions []Session) {
	col := ui.Column(c).Padding(24, 12).Gap(8)
	col.Children(func() {
		if !a.state.Settings.Scanned {
			ui.Text(c, locales.T("No archive yet")).FontSize(13).Bold()
			ui.Text(c, locales.T("ctx-box reads the session logs your agents keep on this machine. Nothing leaves the device.")).
				FontSize(11.5).TextColor(s.textMuted).LineHeight(1.5)
			ui.Button(c, locales.T("Choose agents")).FontSize(12).Height(28).Padding(0, 12).Radius(7).OnClick(func() {
				a.refreshSources(true)
			})
			return
		}
		if a.sessionTab == 2 && strings.TrimSpace(a.query) == "" {
			ui.Text(c, locales.T("No starred sessions")).FontSize(13).Bold()
			ui.Text(c, locales.T("Star sessions you want to return to quickly.")).FontSize(11.5).TextColor(s.textMuted)
			ui.Button(c, locales.T("Show all")).FontSize(12).Height(28).Padding(0, 12).Radius(7).OnClick(func() {
				a.sessionTab = 0
			})
			return
		}
		ui.Text(c, locales.T("No sessions match")).FontSize(13).Bold()
		ui.Text(c, locales.T("Clear the filter, or scan more agents.")).FontSize(11.5).TextColor(s.textMuted)
		if strings.TrimSpace(a.query) != "" || a.sessionTab != 0 {
			ui.Button(c, locales.T("Clear filter")).FontSize(12).Height(28).Padding(0, 12).Radius(7).OnClick(func() {
				a.query = ""
				a.sessionTab = 0
			})
		}
	})
}
