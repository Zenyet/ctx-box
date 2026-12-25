package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"ctx-box/locales"
)

// scanModal confirms which agents to read, the first time and on a rescan.
func (a *app) scanModal(c *ui.Context, s skin) {
	if !a.scanOpen {
		return
	}
	firstRun := !a.state.Settings.Scanned
	ui.DialogBase(c, &a.scanOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(s.scrim())
		panel.Width(680).MaxWidthPercent(94).Padding(22).Gap(14).Radius(16).Clip().Label(locales.T("Scan your agents"))
		a.dialogSurface(panel, s)
		panel.Children(func() {
			head := ui.Row(c).Gap(16).AlignItems(ui.Start)
			head.Children(func() {
				ui.Column(c).Gap(4).Grow(1).Children(func() {
					label := locales.T("Sources")
					if firstRun {
						label = locales.T("First run")
					}
					eyebrowText(c, s, label)
					ui.Text(c, locales.T("Scan your agents")).FontSize(21).Bold().LetterSpacing(-0.5)
					ui.Text(c, locales.T("ctx-box reads local session files to build a searchable archive of questions and operations. It never uploads anything.")).
						FontSize(12).TextColor(s.textSoft).LineHeight(1.55)
				})
				if !firstRun {
					if iconButton(c, s, "scan-close", iconClose, locales.T("Close")) {
						a.scanOpen = false
					}
				}
			})

			_, height := c.Size()
			listHeight := float32(len(a.sources)*54 + 12)
			if limit := height - 280; listHeight > limit {
				listHeight = limit
			}
			if listHeight > 430 {
				listHeight = 430
			}
			if listHeight < 52 {
				listHeight = 52
			}
			ui.Scroll(c).Height(listHeight).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					for _, src := range a.sources {
						a.sourceRow(c, s, src)
					}
					if len(a.sources) == 0 {
						ui.Text(c, locales.T("Looking for known agent stores…")).FontSize(12).TextColor(s.textMuted).Padding(8)
					}
				})
			})

			if len(a.foundSources()) == 0 && !a.scanning {
				note := ui.Column(c).Padding(9, 12).Radius(8).Background(s.wafer.Alpha(0.6)).Border(1, s.hairline)
				note.Children(func() {
					ui.Text(c, locales.T("No supported agent stores were found. Sessions appear here once an agent has written one on this machine.")).
						FontSize(11.5).TextColor(s.textSoft).LineHeight(1.5)
				})
			}

			foot := ui.Column(c).Gap(10).Padding(14, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(s.hairline)
			foot.Children(func() {
				count, sessions, bytes := a.scanTotals()
				summary := locales.Tf("%d %s, %s, %s", count, pluralNoun(count, locales.T("agent"), locales.T("agents")), plural(sessions, "session", "sessions"), formatBytes(bytes))
				ui.Text(c, summary).FontSize(11.5).TextColor(s.text).FontFeatures("tnum")

				if a.scanning {
					pct := 0.0
					if a.progress.Total > 0 {
						pct = float64(a.progress.Done) / float64(a.progress.Total)
					}
					ui.Progress(c, pct).Label(locales.T("Indexing sessions"))
					current := a.progress.Current
					line := fmt.Sprintf("%s — %s", a.progress.Name, current)
					if a.progress.Phase == "done" {
						line = locales.T("Finishing…")
					}
					ui.Text(c, line).FontSize(10.5).TextColor(s.textMuted).SingleLine()
				} else {
					ui.Text(c, locales.T("You can change sources later.")).FontSize(11).TextColor(s.textMuted)
				}

				actions := ui.Row(c).Gap(8).Justify(ui.End)
				actions.Children(func() {
					if !firstRun {
						if ui.Button(c, locales.T("Cancel")).Height(30).Padding(0, 13).Radius(8).Clicked() {
							a.scanOpen = false
						}
					}
					label := locales.T("Scan & build archive")
					if !firstRun {
						label = locales.T("Rescan selected")
					}
					if a.scanning {
						label = locales.Tf("Indexing %d%%", progressPercent(a.progress))
					}
					btn := ui.PrimaryButton(c, label).Height(30).Padding(0, 15).Radius(8).
						Disabled(a.scanning || count == 0)
					if btn.Clicked() {
						a.startScan()
					}
				})
			})
		})
	})
}

// dialogSurface is frosted glass over the dimmed window. Native UI cannot
// blur a backdrop itself, so the glass plugin frosts it for dialogs.
func (a *app) dialogSurface(panel ui.Element, s skin) {
	material := glass.Glass{Tint: s.glassHigh.Alpha(0.55)}
	if !s.dark {
		material.Clarity = 0.3
		material.Tint = s.glassHigh.Alpha(0.2)
	}
	panel.Material(material).
		Border(1, ui.Transparent).
		BorderLinearGradient(s.grazing()).
		Shadow(0, 22, 48, -12, s.ambient())
}

func progressPercent(p ScanProgress) int {
	if p.Total <= 0 {
		return 0
	}
	n := p.Done * 100 / p.Total
	if n > 100 {
		n = 100
	}
	return n
}

func pluralNoun(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// scanTotals sums the chosen stores.
func (a *app) scanTotals() (count, sessions int, bytes int64) {
	for _, src := range a.sources {
		if a.scanChoice[src.Kind] {
			count++
			sessions += src.Sessions
			bytes += src.Bytes
		}
	}
	return
}

func (a *app) foundSources() []SourceInfo {
	var out []SourceInfo
	for _, src := range a.sources {
		if src.Found {
			out = append(out, src)
		}
	}
	return out
}

// sourceRow is one agent in the scan dialog. Found agents toggle with
// their own check box; missing ones are shown at full contrast but inert.
func (a *app) sourceRow(c *ui.Context, s skin, src SourceInfo) {
	chosen := a.scanChoice[src.Kind]
	if !src.Found {
		row := ui.Row(c).Padding(8, 10).Gap(12).Radius(10)
		if !s.dark {
			row.Background(s.wafer.Alpha(0.55))
		}
		row.Children(func() {
			a.sourceContent(c, s, src, chosen)
		})
		return
	}

	row := ui.CheckboxBase(c, &chosen).Padding(8, 10).Gap(12).Radius(10)
	row.Disabled(a.scanning)
	if chosen {
		row.Background(s.waferActive)
	} else if row.Hovered() {
		row.Background(s.ghost)
	}
	row.Children(func() {
		a.sourceContent(c, s, src, chosen)
	})
	a.scanChoice[src.Kind] = chosen
}

func (a *app) sourceContent(c *ui.Context, s skin, src SourceInfo, chosen bool) {
	box := ui.Box(c).Size(17, 17).Center().Radius(5)
	if chosen {
		box.Background(s.accent).Border(1, s.hairlineHover)
		box.Children(func() {
			ui.Icon(c, iconCheck).FontSize(10).TextColor(ui.RGBA(255, 255, 255, 1))
		})
	} else {
		s.raised(box)
	}

	badge(c, s, src.Kind, false)

	ui.Column(c).Gap(1).Grow(1).Children(func() {
		line := ui.Row(c).Gap(7).AlignItems(ui.Center)
		line.Children(func() {
			ui.Text(c, src.Name).FontSize(12.5).FontWeight(550).TextColor(s.text).SingleLine()
			if !src.Found {
				chip(c, s, locales.T("Not found"))
			}
		})
		path := src.Root
		if !src.Found {
			path = locales.T(src.Note)
		}
		ui.Text(c, path).Font("monospace").FontSize(10.5).TextColor(s.textMuted).SingleLine()
	})

	ui.Column(c).Gap(1).AlignItems(ui.End).Children(func() {
		if !src.Found {
			ui.Text(c, "—").FontSize(11).TextColor(s.textMuted)
			return
		}
		ui.Text(c, plural(src.Sessions, "session", "sessions")).FontSize(10.5).TextColor(s.textSoft).FontFeatures("tnum")
		ui.Text(c, formatBytes(src.Bytes)).FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")
	})
}

// searchResults is the panel that opens beneath the titlebar's prompt
// field. It is not a dialog: the archive stays visible behind it.
func (a *app) searchResults(c *ui.Context, s skin, titleH float32) {
	if !a.searchOpen || !a.searchHandle.Focused(c) {
		return
	}
	winW, winH := c.Size()
	width := min(searchWidth(c), winW-32)
	left := (winW - width) / 2
	top := titleH + 4
	if r := a.searchField.Bounds(c); r.W > 0 {
		width = min(r.W, winW-32)
		left = r.X
		top = r.Y + r.H + 6
	}
	query := strings.TrimSpace(a.paletteQuery)

	rows := 0
	if query == "" {
		rows = min(len(a.state.Sessions), 8)
	} else {
		rows = min(len(a.paletteHits), 8)
	}
	listH := float32(rows*47 + 8)
	if limit := winH - top - 92; listH > limit {
		listH = limit
	}
	if listH < 54 {
		listH = 54
	}

	panel := ui.Column(c).Absolute().Left(left).Top(top).
		Width(width).Radius(13).Clip().Label(locales.T("Prompt search results"))
	s.popover(panel)
	panel.Children(func() {
		head := ui.Row(c).Height(28).Padding(0, 12).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(s.hairline)
		head.Children(func() {
			label := locales.T("RECENT")
			count := len(a.state.Sessions)
			if query != "" {
				label = locales.T("MATCHES")
				count = len(a.paletteHits)
			}
			eyebrowText(c, s, label)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprint(count)).FontSize(9.5).TextColor(s.textMuted).FontFeatures("tnum")
		})

		ui.Scroll(c).Height(listH).Padding(4).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				switch {
				case query == "":
					for i, sess := range a.state.Sessions {
						if i >= 8 {
							break
						}
						project := cwdName(sess.Cwd)
						if project == "" {
							project = sess.AgentName
						}
						a.searchRow(c, s, sess.Agent, sess.Title, project, shortRel(sess.End), func() {
							a.searchOpen = false
							a.pickSession(sess.ID)
						})
					}
					if len(a.state.Sessions) == 0 {
						emptySearch(c, s, locales.T("No sessions indexed yet."), locales.T("Scan your agents to build the archive."))
					}
				case len(query) < 2:
					emptySearch(c, s, locales.T("Keep typing…"), locales.T("Two characters search every prompt in the archive."))
				case len(a.paletteHits) == 0:
					emptySearch(c, s, locales.Tf("No prompts match “%s”.", query), locales.T("Try a shorter phrase or the session title."))
				default:
					for _, hit := range a.paletteHits {
						hit := hit
						a.searchRow(c, s, hit.Agent, hit.Title, hit.Snippet, shortRel(hit.At), func() {
							a.searchOpen = false
							a.openSearchHit(hit)
						})
					}
				}
			})
		})

		if query != "" {
			foot := ui.Row(c).Height(24).Padding(0, 12).Gap(8).AlignItems(ui.Center).
				BorderWidth(1, 0, 0, 0).BorderColor(s.hairline)
			foot.Children(func() {
				ui.Text(c, "↵").Font("monospace").FontSize(9.5).TextColor(s.textMuted)
				ui.Text(c, locales.T("opens the first match")).FontSize(10).TextColor(s.textMuted)
				ui.Spacer(c)
				ui.Text(c, locales.T("esc closes")).FontSize(10).TextColor(s.textMuted)
			})
		}
	})
}

func emptySearch(c *ui.Context, s skin, title, body string) {
	col := ui.Column(c).Padding(16, 12).Gap(3)
	col.Children(func() {
		ui.Text(c, title).FontSize(12).FontWeight(550).TextColor(s.textSoft).SingleLine()
		ui.Text(c, body).FontSize(10.5).TextColor(s.textMuted).SingleLine()
	})
}

func (a *app) searchRow(c *ui.Context, s skin, kind, title, sub, when string, open func()) {
	if title == "" {
		title = locales.T("Untitled session")
	}
	row := ui.ButtonBase(c.Key("search/"+kind+"/"+title)).
		Height(46).Padding(0, 8).Gap(10).Radius(8).
		AlignItems(ui.Center).Border(1, ui.Transparent).KeepFocus()
	hovered := row.Hovered()
	if hovered {
		s.chosen(row)
	}
	row.Children(func() {
		p := hoverProgress(row, "search/"+kind+"/"+title, hovered)
		logo := badge(c, s, kind, true)
		logo.Scale(1+0.04*p, 1+0.04*p)
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			ui.Text(c, title).FontSize(12.5).FontWeight(550).SingleLine()
			if sub != "" {
				ui.Text(c, sub).FontSize(10.5).TextColor(s.textMuted).SingleLine()
			}
		})
		ui.Text(c, when).FontSize(10.5).TextColor(s.textMuted).FontFeatures("tnum")
	})
	if row.Clicked() {
		open()
	}
}

// authPreviewModal shows an auth file with its secrets masked.
func (a *app) authPreviewModal(c *ui.Context, s skin) {
	if !a.authPreviewOpen {
		return
	}
	ui.DialogBase(c, &a.authPreviewOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(s.scrim())
		panel.Width(680).MaxWidthPercent(94).Padding(22).Gap(14).Radius(16).Clip().Label(locales.T("Auth file preview"))
		a.dialogSurface(panel, s)
		panel.Children(func() {
			head := ui.Row(c).Gap(16).AlignItems(ui.Start)
			head.Children(func() {
				ui.Column(c).Gap(4).Grow(1).Children(func() {
					eyebrowText(c, s, locales.T("AUTH FILE"))
					ui.Text(c, a.authPreviewTitle).FontSize(18).Bold().LetterSpacing(-0.4)
					path := a.authPreviewPath
					if path == "" {
						path = locales.T("No local file")
					} else {
						path = shortHome(path)
					}
					ui.Text(c, path).Font("monospace").FontSize(10.5).TextColor(s.textMuted).SingleLine()
				})
				if iconButton(c, s, "auth-preview-close", iconClose, locales.T("Close")) {
					a.authPreviewOpen = false
				}
			})
			lines := strings.Count(a.authPreviewBody, "\n") + 1
			bodyH := float32(lines)*17 + 24
			if bodyH > 460 {
				bodyH = 460
			}
			_, height := c.Size()
			if limit := height - 260; bodyH > limit {
				bodyH = limit
			}
			if bodyH < 120 {
				bodyH = 120
			}
			ui.Scroll(c).Height(bodyH).Children(func() {
				body := ui.Text(c, a.authPreviewBody).Font("monospace").FontSize(11).
					LineHeight(1.55).TextColor(s.textSoft).Selectable().Padding(10, 12).Radius(8)
				s.sunk(body)
			})
			foot := ui.Row(c).Gap(8).Padding(14, 0, 0, 0).
				BorderWidth(1, 0, 0, 0).BorderColor(s.hairline)
			foot.Children(func() {
				ui.Text(c, locales.T("Secrets are masked here.")).FontSize(10.5).TextColor(s.textMuted).Grow(1)
				if a.authPreviewPath != "" {
					if ui.Button(c, locales.T("Open raw file")).Height(28).Padding(0, 12).Radius(7).Clicked() {
						if err := mygo.Shell.OpenPath(a.authPreviewPath); err != nil {
							a.toastMsg = err.Error()
						}
					}
				}
				if ui.Button(c, locales.T("Close")).Height(28).Padding(0, 12).Radius(7).Clicked() {
					a.authPreviewOpen = false
				}
			})
			ui.Text(c, locales.T("The raw file may contain live tokens; it opens outside ctx-box.")).
				FontSize(10).TextColor(s.textMuted)
		})
	})
}
