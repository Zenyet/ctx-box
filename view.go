package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

const (
	sidebarWidth  float32 = 72
	sessionsWidth float32 = 342
)

// view builds the window from the app's state, for every frame.
func (a *app) view(c *ui.Context) {
	s := a.skinFor(c)
	c.SetTheme(s.theme())
	if a.toastMsg != "" {
		c.Toast(a.toastMsg)
		a.toastMsg = ""
	}

	bar := c.TitleBar()
	titleH := max(bar.Height, float32(52))

	root := ui.Column(c).Fill().Gradient(s.canvas.Mix(s.glassHigh, 0.22), s.canvas, 180)

	// A quiet wash of LED light above the window, under everything else.
	w, _ := c.Size()
	ui.Box(c).Absolute().Top(-220).Left(w/2-360).Size(720, 400).PassThrough().
		RadialGradient(ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: 0.5},
			Stops: []ui.GradientStop{
				{Color: s.accent.Alpha(0.03), At: 0},
				{Color: s.accent.Alpha(0), At: 1},
			},
		})

	root.Children(func() {
		a.titlebar(c, s, bar, titleH)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			a.sidebar(c, s)
			a.sessionPane(c, s)
			a.detailPane(c, s)
		})
		a.searchResults(c, s, titleH)
	})

	a.scanModal(c, s)
	a.migrateDialog(c, s)

	if c.Shortcut(ui.Cmd, ui.KeyR) {
		a.startScan()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyM) {
		a.openMigrate()
	}
}

// titlebar draws the window's own bar under the system window controls.
func (a *app) titlebar(c *ui.Context, s skin, bar ui.TitleBar, height float32) {
	row := ui.Row(c).Height(height).
		Padding(0, bar.Right+14, 0, bar.Left+16).
		Gap(10).
		BorderWidth(0, 0, 1, 0).
		BorderColor(s.hairline).
		Gradient(s.glass.Mix(ui.RGBA(255, 255, 255, 0.06), 0.4).Alpha(0.62), s.glass.Alpha(0.34), 165).
		DragWindow()
	row.Children(func() {
		ui.Spacer(c)

		pill := ui.Row(c).Height(22).Padding(0, 8).Gap(6).Radius(999).
			Background(s.wafer).Border(1, s.hairline)
		pill.Children(func() {
			led(c, s.accent)
			ui.Text(c, "local only").FontSize(10).TextColor(s.textMuted).SingleLine()
		})

		if iconButton(c, s, "settings", iconGear, "Settings") || c.Shortcut(ui.Cmd, ui.KeyComma) {
			a.openSettings()
		}

		// The search field centers on the window, not on the room the
		// right-hand controls leave.
		width, _ := c.Size()
		searchW := searchWidth(c)
		left := (width - searchW) / 2
		ui.Box(c).Absolute().Left(left).Top((height-30)/2).Size(searchW, 30).
			Children(func() { a.searchBar(c, s) })
	})
}

// menuTheme is the theme menus open with: the same materials, but a
// wafer highlight instead of the system-like solid accent bar.
func (s skin) menuTheme() *ui.Theme {
	t := s.theme()
	active := s.waferHover
	if !s.dark {
		active = ui.RGBA(15, 23, 42, 0.07)
	}
	t.Accent = active
	t.AccentText = s.text
	t.Selection = active
	return t
}

// menuPanel is the material of a drawn menu: a neutral graphite slab, so
// the wafer items read without the blue cast of the window glass.
func menuPanel(panel ui.Element, s skin) {
	panel.MinWidth(0).Background(s.menu).Border(1, s.hairline).Radius(11).
		NoShadow().Shadow(0, 16, 36, -10, s.ambient())
}

func menuItemRow(item ui.Element) {
	item.Padding(4, 8).Radius(6).FontSize(12)
}

// popoverMenu is the app's own menu presentation: the same wafer, hairline
// and ambient shadow used by the rest of the interface, not the system's
// menu chrome.
func popoverMenu(s skin) ui.PopoverMenuOptions {
	return ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) {
			menuPanel(panel, s)
		},
		Item: menuItemRow,
	}
}

// popoverMenuButton is popoverMenu for a menu opened by a button, in the
// same materials so inline menus read as the app's own chrome.
func popoverMenuButton(s skin) ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{
		Panel: func(panel ui.Element) {
			menuPanel(panel, s)
		},
		Item: menuItemRow,
	}
}

// searchBar is the titlebar's own prompt field: results open beneath it,
// in place, with no dialog between the question and the archive.
func (a *app) searchBar(c *ui.Context, s skin) {
	width := searchWidth(c)
	focused := a.searchHandle.Focused(c)
	// A focus gained by clicking or Tab opens the results; Escape closes
	// them while the field keeps the keyboard, as a find bar does.
	if focused && !a.searchWasFocused {
		a.searchOpen = true
	}
	if !focused {
		a.searchOpen = false
	}
	a.searchWasFocused = focused

	field := ui.Row(c).Height(30).Padding(0, 9).Gap(8).Radius(8).Width(width).
		Background(s.well).Border(1, s.rimWell).Bind(&a.searchField)
	if focused {
		field.Border(1, s.accent.Alpha(0.3))
	}
	field.Children(func() {
		searchColor := s.textMuted
		if focused || a.paletteQuery != "" {
			searchColor = s.textSoft
		}
		ui.Icon(c, iconSearch).FontSize(13).TextColor(searchColor)
		input := ui.TextInput(c, &a.paletteQuery).Bind(&a.searchHandle).
			Placeholder("Search").Label("Search").
			Search().FontSize(12).Background(ui.Transparent).Border(0, ui.Transparent).
			Padding(0).Grow(1)
		if input.Changed() {
			a.searchOpen = true
			a.runPaletteSearch()
		}
		if input.Clicked() {
			a.searchOpen = true
		}
		if input.Submitted() && len(a.paletteHits) > 0 {
			a.searchOpen = false
			a.openSearchHit(a.paletteHits[0])
		}
		if a.paletteQuery == "" {
			hint := keyHint()
			if focused {
				hint = "esc"
			}
			kbd(c, s, hint)
			return
		}
		clear := ui.Button(c, "").Size(18, 18).Padding(0).Radius(5).KeepFocus().
			Background(ui.Transparent).Border(0, ui.Transparent).
			Label("Clear search").Tooltip("Clear search")
		clear.Children(func() {
			ui.Icon(c, iconClose).FontSize(10).TextColor(s.textMuted)
		})
		if clear.Clicked() {
			a.paletteQuery = ""
			a.paletteHits = nil
			a.searchHandle.Focus(c)
		}
	})

	if c.Shortcut(ui.Cmd, ui.KeyK) {
		a.searchOpen = true
		a.searchHandle.Focus(c)
		a.searchHandle.SelectAll(c)
	}
	if focused && c.Shortcut(0, ui.KeyEscape) {
		a.paletteQuery = ""
		a.paletteHits = nil
		a.searchOpen = false
	}
}

func searchWidth(c *ui.Context) float32 {
	if w, _ := c.Size(); w < 1120 {
		return 240
	}
	return 340
}

// iconButton is a ghost button of one icon.
func iconButton(c *ui.Context, s skin, key string, icon *ui.SVG, tip string) bool {
	e := ui.Button(c.Key(key), "").Size(28, 28).Padding(0).Radius(8).
		Background(ui.Transparent).Border(1, ui.Transparent).Tooltip(tip).Label(tip)
	hovered := e.Hovered()
	if hovered {
		e.Background(s.ghost).Border(1, s.hairline)
	}
	e.Children(func() {
		p := hoverProgress(e, "icon/"+key, hovered)
		ui.Icon(c, icon).FontSize(14).
			TextColor(s.textSoft.Mix(s.text, p)).
			Scale(1+0.1*p, 1+0.1*p)
	})
	return e.Clicked()
}

// tilePlate is one icon-only choice of a tile selector: the resting,
// hovered and selected wafer, the tooltip, and the click. Callers fill it
// with an app image or a line icon. It is the same tile used by Settings'
// terminal picker, the timeline filter and the sidebar rail.
func tilePlate(c *ui.Context, s skin, key, label string, selected bool, size float32, onClick func()) ui.Element {
	e := ui.ButtonBase(c.Key(key)).Size(size, size).Center().Radius(size * 0.25)
	hovered := e.Hovered()
	switch {
	case selected:
		e.Background(s.waferActive).Border(1, s.hairline).
			InsetShadow(0, 0.5, 0, 0, s.specular)
	case hovered:
		e.Background(s.ghost).Border(1, s.hairline)
	default:
		e.Background(s.wafer.Alpha(0.5)).Border(1, ui.Transparent)
	}
	e.Tooltip(label).Label(label)
	if e.Clicked() && onClick != nil {
		onClick()
	}
	return e
}

// kbd is a hardware-looking shortcut cap.
func kbd(c *ui.Context, s skin, label string) ui.Element {
	plate := ui.Box(c).Height(17).Padding(0, 5).Radius(4.5).Center()
	s.raised(plate)
	plate.Children(func() {
		ui.Text(c, label).Font("monospace").FontSize(9.5).TextColor(s.textMuted).SingleLine()
	})
	return plate
}

// keyHint is the app's search shortcut on this platform.
func keyHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘K"
	}
	return "Ctrl K"
}

func rescanHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘R"
	}
	return "Ctrl+R"
}

func migrateHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘⇧M"
	}
	return "Ctrl+Shift+M"
}

// eyebrowText is a tiny etched label.
func eyebrowText(c *ui.Context, s skin, text string) ui.Element {
	return eyebrow(c, s, text)
}

// chip is a small etched plate of metadata.
func chip(c *ui.Context, s skin, text string) ui.Element {
	e := ui.Box(c).Height(18).Padding(0, 6).Radius(5).Center().
		Background(s.wafer).Border(1, s.hairline)
	e.Children(func() {
		ui.Text(c, text).FontSize(10).TextColor(s.textSoft).SingleLine()
	})
	return e
}

// migratedChip marks a session that a migration wrote, with the source
// agent's own mark so it reads at a glance which agent it came from.
func migratedChip(c *ui.Context, s skin, from string) ui.Element {
	e := ui.Row(c).Height(18).Padding(0, 6).Gap(4).Radius(5).AlignItems(ui.Center).
		Background(s.wafer).Border(1, s.hairline).
		Tooltip("Migrated from " + agentName(from))
	e.Children(func() {
		if logo := agentLogo(from); logo != nil {
			ui.Icon(c, logo).FontSize(10).TextColor(s.agentColor(from))
		} else {
			ui.Text(c, codeAgent(from)).FontSize(8.5).TextColor(s.textMuted)
		}
		ui.Text(c, "migrated").FontSize(9.5).TextColor(s.textMuted).SingleLine()
	})
	return e
}

// emptyPlate is the centered invitation of a pane with nothing in it.
func emptyPlate(c *ui.Context, s skin, icon *ui.SVG, title, body string, actions func()) {
	plate := ui.Column(c).Width(460).MaxWidthPercent(92).Padding(28).Gap(9).Radius(16)
	s.pane(plate)
	plate.Children(func() {
		mark := ui.Box(c).Size(34, 34).Center().Radius(9)
		s.raised(mark)
		mark.Children(func() {
			ui.Icon(c, icon).FontSize(16).TextColor(s.textSoft)
		})
		eyebrowText(c, s, "ctx-box")
		ui.Text(c, title).FontSize(20).Bold().LetterSpacing(-0.5).LineHeight(1.2)
		ui.Text(c, body).FontSize(12).TextColor(s.textSoft).LineHeight(1.55)
		if actions != nil {
			ui.Row(c).Gap(8).PaddingY(6).Children(actions)
		}
	})
}
