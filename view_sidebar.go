package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// sidebar is the narrow rail of agents: a vertical tile selector, so the
// archive and its sources read at a glance without taking a column of text.
func (a *app) sidebar(c *ui.Context, s skin) {
	col := ui.Column(c).Width(sidebarWidth).FillHeight().Padding(12).Gap(8).
		AlignItems(ui.Center).
		BorderWidth(0, 1, 0, 0).BorderColor(s.hairline).
		Gradient(s.glass.Alpha(0.5), s.glass.Alpha(0.06), 165)
	col.Children(func() {
		a.railItem(c, s, "all", "All sessions", "", a.agent == "all", len(a.state.Sessions), func() {
			a.chooseAgent("all")
		})
		for _, src := range a.sources {
			if !src.Found {
				continue
			}
			kind := src.Kind
			count := a.countSessions(kind)
			a.railItem(c, s, kind, src.Name, kind, a.agent == kind, count, func() {
				a.chooseAgent(kind)
			})
		}

		ui.Spacer(c)

		if iconButton(c, s, "sources", iconList, "Manage sources") {
			a.refreshSources(true)
		}
		rescan := ui.Button(c, "").Size(28, 28).Padding(0).Radius(8).
			Background(ui.Transparent).Border(1, ui.Transparent)
		if a.scanning {
			rescan.Background(s.waferActive).Border(1, s.hairline).Tooltip("Indexing sessions")
		} else {
			rescan.Tooltip("Rescan now (" + rescanHint() + ")")
			if rescan.Hovered() {
				rescan.Background(s.ghost).Border(1, s.hairline)
			}
		}
		rescan.Children(func() {
			color := s.textMuted.Mix(s.textSoft, 0.4)
			if a.scanning || rescan.Hovered() {
				color = s.textSoft
			}
			icon := ui.Icon(c, iconRefresh).FontSize(13).TextColor(color)
			if a.scanning {
				icon.Rotate(icon.Loop("rescan-spin", 900*time.Millisecond, ui.Linear) * 360)
			} else {
				p := spinProgress(rescan, "rescan", rescan.Hovered())
				icon.Scale(1+0.05*p, 1+0.05*p).Rotate(360 * p)
			}
		})
		if rescan.Clicked() && !a.scanning {
			a.startScan()
		}
	})
}

// railItem is one agent tile of the sidebar: its mark, the selected wafer,
// and the same context menu the old text rows carried.
func (a *app) railItem(c *ui.Context, s skin, key, label, kind string, active bool, count int, onClick func()) {
	tile := tilePlate(c, s, "rail/"+key, label, active, 44, onClick)
	if count > 0 {
		tile.Tooltip(fmt.Sprintf("%s · %d", label, count))
	}
	hovered := tile.Hovered()
	p := hoverProgress(tile, "tile/rail/"+key, hovered)
	tile.Children(func() {
		if kind == "" {
			ui.Icon(c, iconFolder).FontSize(20).TextColor(s.textMuted.Mix(s.textSoft, p)).
				Scale(1+0.06*p, 1+0.06*p)
			return
		}
		if logo := agentLogo(kind); logo != nil {
			// OMP's mark is a gradient, not a currentColor glyph: show it in
			// its own colors as the agent menus do, not tinted like a line icon.
			if kind == AgentOMP {
				ui.Image(c, logo).Size(22, 22).Scale(1+0.07*p, 1+0.07*p)
				return
			}
			ui.Icon(c, logo).FontSize(22).TextColor(s.agentColor(kind)).
				Scale(1+0.07*p, 1+0.07*p)
			return
		}
		ui.Text(c, codeAgent(kind)).Font("monospace").FontSize(12).Bold().
			TextColor(s.agentColor(kind)).SingleLine()
	})
	tile.PopoverMenu(func(m *ui.Menu) {
		if m.Item("Rescan now").Shortcut(ui.Cmd, ui.KeyR).Chosen() {
			a.startScan()
		}
		if m.Item("Manage sources…").Chosen() {
			a.refreshSources(true)
		}
		if kind == "" {
			return
		}
		m.Separator()
		hasSessions := a.countSessions(kind) > 0
		m.Submenu("Migrate all to", func(m *ui.Menu) {
			for _, target := range migrateTargetsFor(kind) {
				item := m.Item(agentName(target)).Disabled(!hasSessions)
				item.Tooltip("Write new " + agentName(target) + " sessions. Originals stay untouched.")
				if item.Chosen() {
					a.openMigrateAgent(kind, target)
				}
			}
		}).Tooltip("Choose a destination for every session from this agent").Disabled(!hasSessions)
	}, popoverMenu(s))
}

// totalBytes sums the stores of the agents whose sessions are shown.
func (a *app) totalBytes() int64 {
	enabled := map[string]bool{}
	for _, kind := range a.state.Settings.Enabled {
		enabled[kind] = true
	}
	var total int64
	for _, src := range a.sources {
		if src.Found && (len(enabled) == 0 || enabled[src.Kind]) {
			total += src.Bytes
		}
	}
	return total
}
