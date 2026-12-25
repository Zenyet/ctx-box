package main

import (
	"github.com/egoist/mygo/ui"
)

// skin is the color and surface palette of one appearance: refined dark
// graphite in dark mode, crisp neutral light surfaces in light mode.
type skin struct {
	dark bool

	canvas      ui.Color // main reader canvas
	panel       ui.Color // middle session explorer surface
	sidebar     ui.Color // left navigation rail surface
	glass       ui.Color // elevated chrome / titlebar
	glassHigh   ui.Color // popover / dialog surface
	menu        ui.Color
	well        ui.Color // recessed inputs & code wells
	userSurface ui.Color // subtle tint for user messages
	wafer       ui.Color
	waferHover  ui.Color
	waferActive ui.Color

	text      ui.Color
	textSoft  ui.Color
	textMuted ui.Color

	hairline      ui.Color
	hairlineHover ui.Color
	rimWell       ui.Color
	specular      ui.Color

	accent  ui.Color
	success ui.Color
	warning ui.Color
	danger  ui.Color
	ghost   ui.Color
}

func smokedQuartz() skin {
	return skin{
		dark:          true,
		canvas:        ui.Hex("#0E1015"),
		panel:         ui.Hex("#12151C"),
		sidebar:       ui.Hex("#0C0E13"),
		glass:         ui.Hex("#13161E"),
		glassHigh:     ui.Hex("#191D27"),
		menu:          ui.Hex("#1A1D24"),
		well:          ui.RGBA(255, 255, 255, 0.036),
		userSurface:   ui.RGBA(255, 255, 255, 0.042),
		wafer:         ui.RGBA(255, 255, 255, 0.052),
		waferHover:    ui.RGBA(255, 255, 255, 0.085),
		waferActive:   ui.RGBA(255, 255, 255, 0.10),
		text:          ui.Hex("#ECEFF4"),
		textSoft:      ui.Hex("#9EA6B6"),
		textMuted:     ui.Hex("#6C7486"),
		hairline:      ui.RGBA(255, 255, 255, 0.072),
		hairlineHover: ui.RGBA(255, 255, 255, 0.135),
		rimWell:       ui.RGBA(255, 255, 255, 0.06),
		specular:      ui.RGBA(255, 255, 255, 0.09),
		accent:        ui.Hex("#4E90F8"),
		success:       ui.Hex("#47BE86"),
		warning:       ui.Hex("#E0A24F"),
		danger:        ui.Hex("#EB6069"),
		ghost:         ui.RGBA(255, 255, 255, 0.048),
	}
}

func frostedSilver() skin {
	return skin{
		dark:          false,
		canvas:        ui.Hex("#FFFFFF"),
		panel:         ui.Hex("#F6F7F9"),
		sidebar:       ui.Hex("#EFF1F5"),
		glass:         ui.Hex("#F6F7F9"),
		glassHigh:     ui.Hex("#FFFFFF"),
		menu:          ui.Hex("#FFFFFF"),
		well:          ui.RGBA(15, 23, 42, 0.04),
		userSurface:   ui.Hex("#F5F7FA"),
		wafer:         ui.RGBA(15, 23, 42, 0.045),
		waferHover:    ui.RGBA(15, 23, 42, 0.07),
		waferActive:   ui.Hex("#FFFFFF"),
		text:          ui.Hex("#151922"),
		textSoft:      ui.Hex("#4E5668"),
		textMuted:     ui.Hex("#7D8596"),
		hairline:      ui.RGBA(15, 23, 42, 0.085),
		hairlineHover: ui.RGBA(15, 23, 42, 0.145),
		rimWell:       ui.RGBA(15, 23, 42, 0.075),
		specular:      ui.RGBA(255, 255, 255, 0.85),
		accent:        ui.Hex("#1B6FE8"),
		success:       ui.Hex("#1A9560"),
		warning:       ui.Hex("#B7771B"),
		danger:        ui.Hex("#C9404A"),
		ghost:         ui.RGBA(15, 23, 42, 0.055),
	}
}

// scrim dims the window behind a dialog.
func (s skin) scrim() ui.Color {
	if s.dark {
		return ui.RGBA(4, 5, 8, 0.2)
	}
	return ui.RGBA(15, 23, 42, 0.24)
}

// ambient is the quiet shadow under a floating panel.
func (s skin) ambient() ui.Color {
	if s.dark {
		return ui.RGBA(0, 0, 0, 0.42)
	}
	return ui.RGBA(15, 23, 42, 0.08)
}

// grazing is the 170deg hairline that catches light along the top-left
// edge and fades out. It replaces solid borders on floating surfaces.
func (s skin) grazing() ui.LinearGradient {
	if s.dark {
		return ui.LinearGradient{Angle: 170, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.18), At: 0},
			{Color: ui.RGBA(255, 255, 255, 0.05), At: 0.38},
			{Color: ui.RGBA(255, 255, 255, 0.015), At: 1},
		}}
	}
	return ui.LinearGradient{Angle: 170, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0.92), At: 0},
		{Color: ui.RGBA(15, 23, 42, 0.05), At: 0.48},
		{Color: ui.RGBA(15, 23, 42, 0.08), At: 1},
	}}
}

// theme turns the skin into the widget theme, so native controls follow the
// same materials as the parts drawn here.
func (s skin) theme() *ui.Theme {
	var t *ui.Theme
	if s.dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = s.canvas
	t.Surface = s.wafer
	t.SurfaceHover = s.waferHover
	t.SurfacePressed = s.waferActive
	t.Border = s.hairline
	t.Text = s.text
	t.TextMuted = s.textSoft
	t.Accent = s.accent
	t.AccentHover = s.accent.Mix(ui.RGBA(255, 255, 255, 0.16), 0.22)
	t.AccentPressed = s.accent.Mix(ui.RGBA(0, 0, 0, 0.3), 0.22)
	t.AccentText = ui.RGBA(255, 255, 255, 1)
	t.InactiveAccent = s.accent
	t.Danger = s.danger
	t.Warning = s.warning
	t.Success = s.success
	t.Selection = s.accent.Alpha(0.24)
	t.Focus = s.accent.Alpha(0.35)
	t.Inverse = s.glassHigh
	t.InverseText = s.text
	t.Radius = 9
	t.Spacing = 4
	t.FontSize = 13
	t.Scrollbar = s.hairlineHover
	t.ScrollbarWidth = 9
	t.ScrollbarStyle = ui.ScrollbarStyle{TrackWidth: 9, ThumbWidth: 9, MinLength: 24}
	return t
}

// raised is a featherlight wafer: a translucent tint and a sub-pixel
// catchlight, with no drop shadow.
func (s skin) raised(e ui.Element) ui.Element {
	return e.Background(s.wafer).Border(1, s.hairline).
		InsetShadow(0, 0.5, 0, 0, s.specular)
}

// pane styles a floating panel as frosted glass with a grazing rim.
func (s skin) pane(e ui.Element) ui.Element {
	top, bottom := s.glass.Mix(ui.RGBA(255, 255, 255, 0.08), 0.5), s.glass
	alphaTop, alphaBottom := float32(0.8), float32(0.72)
	if !s.dark {
		top, bottom = ui.Hex("#FFFFFF"), ui.Hex("#F6F8FC")
		alphaTop, alphaBottom = 0.84, 0.78
	}
	e = e.
		Gradient(top.Alpha(alphaTop), bottom.Alpha(alphaBottom), 165).
		Border(1, ui.Transparent).
		BorderLinearGradient(s.grazing())
	if !s.dark {
		e = e.Shadow(0, 18, 42, -12, ui.RGBA(15, 23, 42, 0.08))
	}
	return e
}

// card is an inline frosted surface, lighter than a floating panel, with
// the same grazing rim and a quiet shadow in the light theme.
func (s skin) card(e ui.Element) ui.Element {
	top, bottom := s.glass.Mix(ui.RGBA(255, 255, 255, 0.07), 0.5), s.glass
	alphaTop, alphaBottom := float32(0.64), float32(0.54)
	if !s.dark {
		top, bottom = ui.Hex("#FFFFFF"), ui.Hex("#F8FAFD")
		alphaTop, alphaBottom = 0.72, 0.62
	}
	e = e.
		Gradient(top.Alpha(alphaTop), bottom.Alpha(alphaBottom), 165).
		Border(1, ui.Transparent).
		BorderLinearGradient(s.grazing())
	if !s.dark {
		e = e.Shadow(0, 6, 18, -8, ui.RGBA(15, 23, 42, 0.06))
	}
	return e
}

// sunk styles an element as a soft optical recess.
func (s skin) sunk(e ui.Element) ui.Element {
	return e.Background(s.well)
}

// chosen is the clean selection highlight of a row or pill.
func (s skin) chosen(e ui.Element) ui.Element {
	return e.Background(s.waferActive).Border(1, s.hairline)
}

// popover is a floating, opaque surface for content that must stay
// readable over the page: anchored results and menus, not dialogs.
func (s skin) popover(e ui.Element) ui.Element {
	return e.
		Background(s.glassHigh).
		Border(1, s.hairlineHover).
		Shadow(0, 12, 32, -8, s.ambient())
}

// eyebrow is a small etched uppercase label.
func eyebrow(c *ui.Context, s skin, text string) ui.Element {
	return ui.Text(c, text).
		FontSize(9.5).
		LetterSpacing(1.1).
		TextColor(s.textMuted).
		SingleLine()
}

func led(c *ui.Context, color ui.Color) ui.Element {
	return ui.Box(c).Size(6, 6).Radius(3).Background(color)
}

// agentColor is the mark's own color, tuned for the current material.
// Monochrome brands stay near the text so they still read as themselves.
func (s skin) agentColor(kind string) ui.Color {
	switch kind {
	case AgentClaude:
		if s.dark {
			return ui.Hex("#E28A6F")
		}
		return ui.Hex("#C96442")
	case AgentCodex:
		if s.dark {
			return ui.Hex("#3DCFA6")
		}
		return ui.Hex("#0E8C6D")
	case AgentGemini:
		if s.dark {
			return ui.Hex("#8FA7FF")
		}
		return ui.Hex("#4F6FE0")
	case AgentCursor:
		if s.dark {
			return ui.Hex("#E9EBF1")
		}
		return ui.Hex("#1B2030")
	case AgentOMP:
		return s.textSoft
	case AgentCopilot:
		if s.dark {
			return ui.Hex("#C4CCDA")
		}
		return ui.Hex("#3D4555")
	case AgentOpenCode:
		if s.dark {
			return ui.Hex("#E9EBF1")
		}
		return ui.Hex("#14181F")
	case AgentContinue:
		if s.dark {
			return ui.Hex("#45D6B0")
		}
		return ui.Hex("#0F9A7C")
	case AgentCline:
		if s.dark {
			return ui.Hex("#EE7C63")
		}
		return ui.Hex("#C6533D")
	case AgentAntigravity:
		if s.dark {
			return ui.Hex("#6FA8FF")
		}
		return ui.Hex("#3186FF")
	}
	return s.textSoft
}

// badge is the plate of an agent, carrying its own mark when one exists.
func badge(c *ui.Context, s skin, kind string, small bool) ui.Element {
	size := float32(26)
	radius := float32(7)
	if small {
		size, radius = 22, 6
	}
	color := s.agentColor(kind)
	e := ui.Box(c).Size(size, size).Center().Background(s.wafer).
		Radius(radius).InsetShadow(0, 0.5, 0, 0, s.specular)
	e.Children(func() {
		if logo := agentLogo(kind); logo != nil {
			ui.Icon(c, logo).FontSize(size * 0.6).TextColor(color)
			return
		}
		font := float32(9.5)
		if small {
			font = 8.5
		}
		ui.Text(c, codeAgent(kind)).Font("monospace").FontSize(font).Bold().TextColor(color).SingleLine()
	})
	return e
}

// Icons and agent marks live in icons.go.
