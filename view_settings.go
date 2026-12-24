package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const appVersion = "0.1.1"

// settingsView is the settings window: appearance, sources, data, about.
func (a *app) settingsView(c *ui.Context) {
	s := a.skinFor(c)
	c.SetTheme(s.theme())
	bar := c.TitleBar()
	height := max(bar.Height, float32(48))

	root := ui.Column(c).Fill().Gradient(s.canvas.Mix(s.glassHigh, 0.2), s.canvas, 180)
	root.Children(func() {
		ui.Row(c).Height(height).
			Padding(0, bar.Right+16, 0, bar.Left+18).
			Gap(9).
			BorderWidth(0, 0, 1, 0).BorderColor(s.hairline).
			Gradient(s.glass.Mix(ui.RGBA(255, 255, 255, 0.06), 0.4).Alpha(0.62), s.glass.Alpha(0.3), 165).
			DragWindow().Children(func() {
			ui.Icon(c, iconGear).FontSize(14).TextColor(s.textSoft)
			ui.Text(c, "Settings").FontSize(13).Bold()
			ui.Text(c, "ctx-box").FontSize(10.5).TextColor(s.textMuted)
		})

		ui.Scroll(c).Grow(1).Padding(20, 20, 32, 20).Children(func() {
			ui.Column(c).Gap(16).Children(func() {
				a.settingsAppearance(c, s)
				if runtime.GOOS == "darwin" {
					a.settingsTerminal(c, s)
				}
				a.settingsAccounts(c, s)
				a.settingsSources(c, s)
				a.settingsData(c, s)
				a.settingsAbout(c, s)
			})
		})
	})
	a.authPreviewModal(c, s)
}

func (a *app) settingsSection(c *ui.Context, s skin, title string, body func()) {
	ui.Column(c).Gap(6).Children(func() {
		eyebrowText(c, s, strings.ToUpper(title))
		card := ui.Column(c).Padding(14).Gap(10).Radius(12)
		s.card(card)
		card.Children(body)
	})
}

func (a *app) settingsAppearance(c *ui.Context, s skin) {
	a.settingsSection(c, s, "Appearance", func() {
		modes := []string{"dark", "light", "system"}
		idx := 0
		for i, m := range modes {
			if m == a.themeMode {
				idx = i
			}
		}
		before := idx
		seg := ui.SegmentedBase(c.Key("appearance"), &idx, len(modes))
		seg.Track.Padding(3).Gap(1).Radius(10).FillEqually().
			Background(s.well).Border(1, s.rimWell).Label("Appearance")
		seg.Track.Children(func() {
			icons := []*ui.SVG{iconMoon, iconSun, iconMonitor}
			labels := []string{"Obsidian", "Silver", "System"}
			for i := range modes {
				item := seg.Segment(i).Padding(4, 8).Radius(7)
				color := s.textSoft
				if i == idx {
					item.Background(s.waferActive).Border(1, s.hairline)
					color = s.text
				} else {
					item.Border(1, ui.Transparent)
				}
				icon := icons[i]
				label := labels[i]
				item.Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icon).FontSize(12).TextColor(color)
						ui.Text(c, label).FontSize(11.5).TextColor(color).SingleLine()
					})
				})
			}
		})
		if idx != before {
			a.setThemeMode(modes[idx])
		}
		ui.Text(c, "Obsidian and Silver are the app's own materials; System follows macOS.").
			FontSize(11).TextColor(s.textMuted).LineHeight(1.5)
	})
}

func (a *app) settingsTerminal(c *ui.Context, s skin) {
	a.settingsSection(c, s, "Terminal", func() {
		current := a.state.Settings.Terminal
		if current == "" {
			current = "system"
		}
		if !a.terminalsLoaded {
			ui.Text(c, "Detecting installed terminals…").FontSize(11).TextColor(s.textMuted)
			return
		}
		row := ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center)
		row.Children(func() {
			for _, t := range a.terminals {
				t := t
				selected := t.ID == current
				tile := tilePlate(c, s, "terminal/"+t.ID, t.Name, selected, 42, func() {
					a.setTerminal(t.ID)
				})
				hovered := tile.Hovered()
				p := hoverProgress(tile, "tile/terminal/"+t.ID, hovered)
				tile.Children(func() {
					if t.Icon != nil {
						ui.Image(c, t.Icon).Size(24+2*p, 24+2*p)
						return
					}
					ui.Icon(c, iconTerm).FontSize(20).TextColor(s.textSoft).
						Scale(1+0.06*p, 1+0.06*p)
				})
			}
		})
		ui.Text(c, "The terminal that opens when you reuse a prompt or open an agent.").
			FontSize(11).TextColor(s.textMuted).LineHeight(1.5)
	})
}

func (a *app) settingsAccounts(c *ui.Context, s skin) {
	a.settingsSection(c, s, "Accounts", func() {
		if !a.authsLoaded {
			ui.Text(c, "Checking accounts…").FontSize(11).TextColor(s.textMuted)
			return
		}
		ui.Column(c).Gap(2).Children(func() {
			for _, e := range a.auths {
				e := e
				row := ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(3, 0)
				row.Children(func() {
					authMark(c, s, e)
					ui.Column(c).Gap(1).Grow(1).Children(func() {
						ui.Text(c, e.Name).FontSize(11.5).FontWeight(600).TextColor(s.text).SingleLine()
						ui.Text(c, authLine(e)).FontSize(10.5).TextColor(s.textMuted).SingleLine()
					})
					if e.Path != "" {
						show := ui.Button(c.Key("auth-file/"+e.ID), "").Size(22, 22).Padding(0).Radius(5).
							Background(ui.Transparent).Border(1, ui.Transparent).
							Label("View auth file").Tooltip("View " + shortHome(e.Path))
						if show.Hovered() {
							show.Background(s.ghost).Border(1, s.hairline)
						}
						show.Children(func() {
							ui.Icon(c, iconFile).FontSize(11).TextColor(s.textMuted)
						})
						if show.Clicked() {
							a.openAuthPreview(e)
						}
					}
					if e.OK {
						ui.Text(c, "Connected").FontSize(9.5).FontWeight(500).
							TextColor(s.success).SingleLine()
						led(c, s.success)
					} else {
						led(c, s.textMuted.Alpha(0.4))
					}
				})
			}
		})
		if ui.Button(c, "Refresh accounts").Height(27).Padding(0, 11).Radius(7).Clicked() {
			go a.loadAuths()
		}
		ui.Text(c, "Read from local auth files, the macOS Keychain, OMP provider config and provider API-key environment variables. Tokens are never shown.").
			FontSize(10.5).TextColor(s.textMuted).LineHeight(1.5)
	})
}

// authMark shows the provider's own mark where the app has one, or a
// monogram plate for a provider without a brand asset.
func authMark(c *ui.Context, s skin, e authEntry) ui.Element {
	switch e.ID {
	case "anthropic":
		return badge(c, s, AgentClaude, true)
	case "openai":
		return badge(c, s, AgentCodex, true)
	case "google":
		return badge(c, s, AgentGemini, true)
	case "github":
		return badge(c, s, AgentCopilot, true)
	}
	mark := ui.Box(c).Size(22, 22).Center().Radius(6)
	s.raised(mark)
	mark.Children(func() {
		ui.Text(c, e.Monogram).Font("monospace").FontSize(8.5).Bold().
			TextColor(s.textSoft).SingleLine()
	})
	return mark
}

// authLine says what identifies the account, without a token or a key.
func authLine(e authEntry) string {
	if !e.OK {
		return "Not connected"
	}
	parts := make([]string, 0, 2)
	if e.Account != "" {
		parts = append(parts, e.Account)
	}
	if e.Kind == "api-key" && e.Detail != "" {
		parts = append(parts, "API key · "+e.Detail)
	} else if e.Detail != "" {
		parts = append(parts, e.Detail)
	}
	if len(parts) == 0 {
		return "Connected"
	}
	return strings.Join(parts, " · ")
}

func (a *app) settingsSources(c *ui.Context, s skin) {
	a.settingsSection(c, s, "Sources", func() {
		ui.Column(c).Gap(2).Children(func() {
			for _, src := range a.sources {
				if src.Found {
					a.sourceRow(c, s, src)
				}
			}
			missing := 0
			for _, src := range a.sources {
				if !src.Found {
					missing++
				}
			}
			if missing > 0 {
				ui.Text(c, fmt.Sprintf("%d other agents were not found on this machine.", missing)).
					FontSize(10.5).TextColor(s.textMuted).Padding(6, 8, 0, 8)
			}
		})

		count, sessions, bytes := a.scanTotals()
		summary := fmt.Sprintf("%d %s, %s, %s", count, pluralNoun(count, "agent", "agents"),
			plural(sessions, "session", "sessions"), formatBytes(bytes))
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, summary).FontSize(11).TextColor(s.textSoft).FontFeatures("tnum").Grow(1)
			label := "Scan selected"
			if a.scanning {
				label = fmt.Sprintf("Indexing %d%%", progressPercent(a.progress))
			}
			btn := ui.PrimaryButton(c, label).Height(28).Padding(0, 12).Radius(7).
				Disabled(a.scanning || count == 0)
			if btn.Clicked() {
				a.startScan()
			}
		})
		if a.scanning {
			value := -1.0
			if a.progress.Total > 0 {
				value = float64(a.progress.Done) / float64(a.progress.Total)
			}
			ui.Progress(c, value).Label("Indexing sessions")
			current := a.progress.Name + " — " + a.progress.Current
			ui.Text(c, current).FontSize(10.5).TextColor(s.textMuted).SingleLine()
		}
	})
}

func (a *app) settingsData(c *ui.Context, s skin) {
	a.settingsSection(c, s, "Data", func() {
		rows := []struct{ label, value string }{
			{"Sessions", fmt.Sprint(len(a.state.Sessions))},
			{"Indexed", relTime(a.state.IndexedAt)},
			{"On disk", formatBytes(a.totalBytes())},
		}
		for _, row := range rows {
			line := ui.Row(c).Gap(10).AlignItems(ui.Center)
			line.Children(func() {
				ui.Text(c, row.label).FontSize(11.5).TextColor(s.textSoft).Grow(1)
				ui.Text(c, row.value).FontSize(11.5).Bold().TextColor(s.text).FontFeatures("tnum")
			})
		}
		ui.Row(c).Gap(8).Padding(6, 0, 0, 0).Children(func() {
			if ui.Button(c, "Open data folder").Height(27).Padding(0, 11).Radius(7).Clicked() {
				if err := mygo.Shell.OpenPath(appDataDir()); err != nil {
					a.toastMsg = err.Error()
				}
			}
			if ui.Button(c, "Rescan now").Height(27).Padding(0, 11).Radius(7).
				Disabled(a.scanning || len(a.chosenKinds()) == 0).Clicked() {
				a.startScan()
			}
			if ui.Button(c, "Open backups").Height(27).Padding(0, 11).Radius(7).Clicked() {
				dir := backupDir()
				if err := os.MkdirAll(dir, 0o755); err != nil {
					a.toastMsg = err.Error()
				} else if err := mygo.Shell.OpenPath(dir); err != nil {
					a.toastMsg = err.Error()
				}
			}
		})
		ui.Text(c, "The index cache holds session summaries and prompts. Session logs stay where the agents wrote them; a backup is kept in the backups folder before a session is deleted.").
			FontSize(10.5).TextColor(s.textMuted).LineHeight(1.5)
	})
}

func (a *app) settingsAbout(c *ui.Context, s skin) {
	a.settingsSection(c, s, "About", func() {
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			mark := ui.Box(c).Size(28, 28).Center().Radius(8)
			s.raised(mark)
			mark.Children(func() {
				ui.Icon(c, iconSpark).FontSize(13).TextColor(s.textSoft)
			})
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, "ctx-box "+appVersion).FontSize(12).Bold()
				ui.Text(c, "A local archive of agent sessions, built with mygo.").
					FontSize(10.5).TextColor(s.textMuted)
			})
		})
	})
}
