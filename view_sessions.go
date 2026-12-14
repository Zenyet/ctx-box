package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// sessionPane is the list of conversations between the agents and the user.
func (a *app) sessionPane(c *ui.Context, s skin) {
	pane := ui.Column(c).Width(sessionsWidth).FillHeight().
		BorderWidth(0, 1, 0, 0).BorderColor(s.hairline).
		Gradient(s.glass.Alpha(0.32), s.glass.Alpha(0.08), 165)
	pane.Children(func() {
		head := ui.Row(c).Padding(14, 12, 8, 12).Gap(8).AlignItems(ui.Center)
		head.Children(func() {
			ui.Text(c, "Sessions").FontSize(13).Bold().LetterSpacing(-0.1)
			countChip := ui.Box(c).Height(18).Padding(0, 6).Radius(20).Center().
				Background(s.wafer).Border(1, s.hairline)
			countChip.Children(func() {
				ui.Text(c, fmt.Sprint(len(a.visibleSessions()))).FontSize(10).TextColor(s.textMuted).FontFeatures("tnum")
			})
			ui.Spacer(c)
		})

		// ui.Column(c).Padding(0, 12, 8, 12).Children(func() {
		// 	search := ui.Row(c).Height(30).Padding(0, 9).Gap(7).Radius(8).
		// 		Background(s.well).Border(1, s.rimWell)
		// 	search.Children(func() {
		// 		ui.Icon(c, iconSearch).FontSize(13).TextColor(s.textMuted)
		// 		ui.TextInput(c, &a.query).Placeholder("Filter sessions").Label("Filter sessions").
		// 			Search().FontSize(12).Background(ui.Transparent).Border(0, ui.Transparent).
		// 			Padding(0).Grow(1)
		// 		if a.query != "" {
		// 			clear := ui.Button(c, "").Size(20, 20).Padding(0).Radius(5).
		// 				Background(ui.Transparent).Border(0, ui.Transparent).
		// 				Label("Clear filter").Tooltip("Clear filter")
		// 			clear.Children(func() {
		// 				ui.Icon(c, iconClose).FontSize(11).TextColor(s.textMuted)
		// 			})
		// 			if clear.Clicked() {
		// 				a.query = ""
		// 			}
		// 		}
		// 	})
		// })

		sessions := a.visibleSessions()
		a.selectedRow = -1
		for i := range sessions {
			if sessions[i].ID == a.selectedID {
				a.selectedRow = i
				break
			}
		}
		a.sessions.Key = func(i int) any { return sessions[i].ID }
		a.sessions.Selected = &a.selectedRow

		// The list paints its choice in the accent color; give it a
		// machined steel one, so a chosen session stays neutral.
		listTheme := s.theme()
		listTheme.Accent = s.waferActive
		listTheme.AccentText = s.text
		listTheme.InactiveAccent = listTheme.Accent
		ui.Themed(c, listTheme).Grow(1).Background(ui.Transparent).Children(func() {
			list := ui.List(c, &a.sessions, len(sessions), func(i int) {
				a.sessionRow(c, s, sessions[i], i == a.selectedRow)
			}).Grow(1).Padding(6, 8, 24, 8).Gap(1)
			list.Children(func() {
				a.emptySessions(c, s, sessions)
			})
			if list.Changed() && a.selectedRow >= 0 && a.selectedRow < len(sessions) {
				a.selectSession(sessions[a.selectedRow].ID)
			}
			if list.Submitted() && a.selectedRow >= 0 && a.selectedRow < len(sessions) {
				a.selectSession(sessions[a.selectedRow].ID)
			}
		})
	})
}

// sessionRow is one conversation: its agent, title, project and activity.
func (a *app) sessionRow(c *ui.Context, s skin, sess Session, active bool) {
	ui.Themed(c, s.menuTheme()).Background(ui.Transparent).Children(func() {
		row := ui.Row(c).Padding(8, 9).Gap(9).Radius(9).Border(1, ui.Transparent).
			AlignItems(ui.Center)
		hovered := row.Hovered()
		if active {
			s.chosen(row)
		} else {
			row.Background(ui.Transparent)
			if hovered {
				row.Background(s.ghost)
			}
		}
		row.Children(func() {
			p := hoverProgress(row, "session/"+sess.ID, hovered)
			logo := badge(c, s, sess.Agent, true)
			logo.Scale(1+0.06*p, 1+0.06*p)
			ui.Column(c).Gap(1).Grow(1).Children(func() {
				title := sess.Title
				if title == "" {
					title = "Untitled session"
				}
				ui.Text(c, title).FontSize(12.5).FontWeight(550).SingleLine().TextColor(s.text)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					project := cwdName(sess.Cwd)
					if project == "" {
						project = sess.AgentName
					}
					statColor := s.textMuted.Mix(s.textSoft, p)
					ui.Icon(c, iconFolder).FontSize(11).TextColor(s.textMuted)
					ui.Text(c, project).FontSize(10.5).TextColor(s.textMuted).SingleLine().MaxWidth(84)
					ui.Icon(c, iconAsk).FontSize(11).TextColor(statColor).Scale(1+0.08*p, 1+0.08*p)
					ui.Textf(c, "%d", sess.Prompts).FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")
					ui.Icon(c, iconHammer).FontSize(11).TextColor(statColor).Scale(1+0.08*p, 1+0.08*p)
					ui.Textf(c, "%d", sess.Tools).FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")
				})
			})
			if sess.MigratedFrom != "" {
				migratedChip(c, s, sess.MigratedFrom)
			}
			when := sess.End
			if when.IsZero() {
				when = sess.Start
			}
			ui.Text(c, shortRel(when)).FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")
		})
		row.PopoverMenu(func(m *ui.Menu) {
			if m.Item("Open session").Chosen() {
				a.selectSession(sess.ID)
			}
			m.Separator()
			if m.Item("Copy session path").Disabled(sess.Path == "").Chosen() {
				mygo.Clipboard.WriteText(sess.Path)
			}
			if m.Item("Reveal in file manager").Disabled(sess.Path == "").Chosen() {
				if err := a.lib.Reveal(sess.Path); err != nil {
					a.toastMsg = err.Error()
				}
			}
			m.Submenu("Open in agent terminal", func(m *ui.Menu) {
				a.agentChoiceMenu(m, s, func(kind string) {
					a.openAgentTerminal(sess, kind)
				})
			})
			m.Separator()
			if m.Item("Migrate history…").Shortcut(ui.Cmd|ui.Shift, ui.KeyM).Chosen() {
				a.openMigrateSession(sess, false, migrateTargetFor(sess.Agent))
			}
			m.Submenu("Migrate to", func(m *ui.Menu) {
				for _, target := range migrateTargetsFor(sess.Agent) {
					item := m.Item(agentName(target))
					item.Tooltip("Write a new " + agentName(target) + " session. The original stays untouched.")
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
				if m.Item("Migrate all from " + sourceName + "…").Chosen() {
					a.openMigrateSession(sess, true, "")
				}
			}
			m.Separator()
			if m.Item("Delete session").Tooltip("Back up the session, then move it to the Trash").Chosen() {
				a.deleteSession(sess)
			}
		}, popoverMenu(s))
	})
}

// shortRel is the compact relative age of a session.
func shortRel(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	d := time.Since(at)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
	return at.Format("Jan 2")
}

// emptySessions tells what to do when the list has no rows.
func (a *app) emptySessions(c *ui.Context, s skin, sessions []Session) {
	col := ui.Column(c).Padding(24, 12).Gap(8)
	col.Children(func() {
		if !a.state.Settings.Scanned {
			ui.Text(c, "No archive yet").FontSize(13).Bold()
			ui.Text(c, "ctx-box reads the session logs your agents keep on this machine. Nothing leaves the device.").
				FontSize(11.5).TextColor(s.textMuted).LineHeight(1.5)
			ui.Button(c, "Choose agents").FontSize(12).Height(28).Padding(0, 12).Radius(7).OnClick(func() {
				a.refreshSources(true)
			})
			return
		}
		ui.Text(c, "No sessions match").FontSize(13).Bold()
		ui.Text(c, "Clear the filter, or scan more agents.").FontSize(11.5).TextColor(s.textMuted)
		if strings.TrimSpace(a.query) != "" {
			ui.Button(c, "Clear filter").FontSize(12).Height(28).Padding(0, 12).Radius(7).OnClick(func() {
				a.query = ""
			})
		}
	})
}
