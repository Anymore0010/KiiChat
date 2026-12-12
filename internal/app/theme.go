package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/luzov/kiichat/internal/store"
)

var (
	motionFast = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
	motionBase = ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut}
	// motionSilk is a short spring for geometry: tab growth and neighbour
	// gliding keep their velocity if the pointer moves back mid-flight.
	motionSilk = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.02}}

	// fadeMotion is for hover colors and action rows appearing.
	fadeMotion = ui.Animate(&ui.Transition{Colors: true, Opacity: true, Animation: motionFast})
	// growMotion is for a tab revealing its close button.
	growMotion = ui.Animate(&ui.Transition{Size: true, Opacity: true, Animation: motionSilk})
	// tabMotion lets a closing tab collapse while its neighbours glide.
	tabMotion = ui.Animate(&ui.Transition{
		Colors: true, Opacity: true, Pose: true, Position: true, Size: true,
		Animation: motionSilk,
	})
	// pressMotion gives the send/stop circles a small tactile press.
	pressMotion = ui.Animate(&ui.Transition{Pose: true, Colors: true, Animation: motionFast})
	// Overlays share one short fade-and-rise entrance.
	overlayMotion = ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionBase})
	overlayEnter  = s.Enter(s.Opacity(0), s.Scale(0.985), s.Y(6))
	overlayExit   = s.Exit(s.Opacity(0), s.Scale(0.985), s.Y(6))
)

// A theme is one wash of paper: its background, the cards on it, the ink of
// its accent. Each comes in a light and a dark appearance. All app styles
// name s.Palette tokens, so switching a theme recolors the window without
// rebuilding it.
type paletteSpec struct {
	bg, surface, hover, pressed, border, strong, selection s.Color
	accent, accentHover, accentPressed, accentText         s.Color
}

type themeSpec struct {
	name  store.Theme
	light paletteSpec
	dark  paletteSpec
}

var themeSpecs = []themeSpec{
	{
		name: store.ThemePaper,
		light: paletteSpec{
			bg: s.Hex("#F6F1E8"), surface: s.Hex("#FBF8F1"), hover: s.Hex("#EFE8DB"), pressed: s.Hex("#E8E1D4"),
			border: s.Hex("#E3DCCD"), strong: s.Hex("#C9BFAD"), selection: s.Hex("#EDE5D6"),
			accent: s.Hex("#2F4A5A"), accentHover: s.Hex("#263C49"), accentPressed: s.Hex("#1F323D"), accentText: s.Hex("#FBF8F1"),
		},
		dark: paletteSpec{
			bg: s.Hex("#1B1A17"), surface: s.Hex("#23211D"), hover: s.Hex("#2C2924"), pressed: s.Hex("#35312B"),
			border: s.Hex("#35312A"), strong: s.Hex("#4A443A"), selection: s.Hex("#2B2822"),
			accent: s.Hex("#9FB6C0"), accentHover: s.Hex("#B6C9D1"), accentPressed: s.Hex("#C7D7DD"), accentText: s.Hex("#1B1A17"),
		},
	},
	{
		name: store.ThemeMist,
		light: paletteSpec{
			bg: s.Hex("#EDF1F6"), surface: s.Hex("#F7F9FC"), hover: s.Hex("#E4EAF2"), pressed: s.Hex("#DBE3ED"),
			border: s.Hex("#D7DFEA"), strong: s.Hex("#B7C3D3"), selection: s.Hex("#E1E9F3"),
			accent: s.Hex("#3B5B7A"), accentHover: s.Hex("#324E68"), accentPressed: s.Hex("#2A4258"), accentText: s.Hex("#F7FAFD"),
		},
		dark: paletteSpec{
			bg: s.Hex("#141A22"), surface: s.Hex("#1B232E"), hover: s.Hex("#232D3A"), pressed: s.Hex("#2B3644"),
			border: s.Hex("#2A3441"), strong: s.Hex("#3D4A5C"), selection: s.Hex("#1F2A36"),
			accent: s.Hex("#9DB7CE"), accentHover: s.Hex("#B4C9DB"), accentPressed: s.Hex("#C6D6E4"), accentText: s.Hex("#141A22"),
		},
	},
	{
		name: store.ThemeMeadow,
		light: paletteSpec{
			bg: s.Hex("#EEF3EC"), surface: s.Hex("#F7FAF5"), hover: s.Hex("#E4EDE2"), pressed: s.Hex("#DAE6D8"),
			border: s.Hex("#D6E1D3"), strong: s.Hex("#B5C6B1"), selection: s.Hex("#E1EDDD"),
			accent: s.Hex("#3F6047"), accentHover: s.Hex("#365238"), accentPressed: s.Hex("#2E462F"), accentText: s.Hex("#F7FAF5"),
		},
		dark: paletteSpec{
			bg: s.Hex("#151B15"), surface: s.Hex("#1D251D"), hover: s.Hex("#252F25"), pressed: s.Hex("#2D382C"),
			border: s.Hex("#2C362B"), strong: s.Hex("#414E3F"), selection: s.Hex("#202920"),
			accent: s.Hex("#A5C2A4"), accentHover: s.Hex("#B9D1B7"), accentPressed: s.Hex("#CBDEC9"), accentText: s.Hex("#151B15"),
		},
	},
	{
		name: store.ThemeDusk,
		light: paletteSpec{
			bg: s.Hex("#F4EEF3"), surface: s.Hex("#FBF8FA"), hover: s.Hex("#EDE3EA"), pressed: s.Hex("#E3D7E0"),
			border: s.Hex("#E3D8E1"), strong: s.Hex("#C9B8C4"), selection: s.Hex("#EDE1EA"),
			accent: s.Hex("#6A4661"), accentHover: s.Hex("#5B3C53"), accentPressed: s.Hex("#4D3246"), accentText: s.Hex("#FBF8FA"),
		},
		dark: paletteSpec{
			bg: s.Hex("#1D161C"), surface: s.Hex("#261E25"), hover: s.Hex("#30262F"), pressed: s.Hex("#3A2F38"),
			border: s.Hex("#372C35"), strong: s.Hex("#4F3F4B"), selection: s.Hex("#2A2029"),
			accent: s.Hex("#C0A0B7"), accentHover: s.Hex("#D0B5C8"), accentPressed: s.Hex("#DCC5D6"), accentText: s.Hex("#1D161C"),
		},
	},
	{
		name: store.ThemeTide,
		light: paletteSpec{
			bg: s.Hex("#ECF4F3"), surface: s.Hex("#F6FBFA"), hover: s.Hex("#E1EDEC"), pressed: s.Hex("#D6E5E3"),
			border: s.Hex("#D3E2E0"), strong: s.Hex("#B2C8C5"), selection: s.Hex("#E0EEEC"),
			accent: s.Hex("#2E5F63"), accentHover: s.Hex("#275054"), accentPressed: s.Hex("#204346"), accentText: s.Hex("#F6FBFA"),
		},
		dark: paletteSpec{
			bg: s.Hex("#101A1B"), surface: s.Hex("#172324"), hover: s.Hex("#1F2E2F"), pressed: s.Hex("#273839"),
			border: s.Hex("#263637"), strong: s.Hex("#3A4E4F"), selection: s.Hex("#1B2829"),
			accent: s.Hex("#9CC7C9"), accentHover: s.Hex("#B1D4D5"), accentPressed: s.Hex("#C2DFE0"), accentText: s.Hex("#101A1B"),
		},
	},
	{
		name: store.ThemeApricot,
		light: paletteSpec{
			bg: s.Hex("#F7EEE5"), surface: s.Hex("#FCF6EF"), hover: s.Hex("#F2E4D7"), pressed: s.Hex("#EAD9C9"),
			border: s.Hex("#E8DACB"), strong: s.Hex("#CDB8A3"), selection: s.Hex("#F2E3D4"),
			accent: s.Hex("#7A4A32"), accentHover: s.Hex("#693F2B"), accentPressed: s.Hex("#583522"), accentText: s.Hex("#FCF6EF"),
		},
		dark: paletteSpec{
			bg: s.Hex("#1F1712"), surface: s.Hex("#28201A"), hover: s.Hex("#332820"), pressed: s.Hex("#3D3027"),
			border: s.Hex("#3A2E25"), strong: s.Hex("#524334"), selection: s.Hex("#2B221B"),
			accent: s.Hex("#D0A78D"), accentHover: s.Hex("#DDB99F"), accentPressed: s.Hex("#E7C8B0"), accentText: s.Hex("#1F1712"),
		},
	},
}

func specFor(name store.Theme) themeSpec {
	for _, spec := range themeSpecs {
		if spec.name == name {
			return spec
		}
	}
	return themeSpecs[0]
}

// themeFor returns one theme in the chosen appearance.
func themeFor(name store.Theme, dark bool) *ui.Theme {
	spec := specFor(name)
	c := spec.light
	var t ui.Theme
	if dark {
		c = spec.dark
		t = *ui.DarkTheme()
		t.Text = s.Hex("#ECE5D8")
		t.TextMuted = s.Hex("#A79D8E")
		t.Danger = s.Hex("#E0806F")
		t.Inverse = s.Hex("#ECE5D8")
		t.InverseText = s.Hex("#1B1A17")
	} else {
		t = *ui.LightTheme()
		t.Text = s.Hex("#26231E")
		t.TextMuted = s.Hex("#7C7569")
		t.Danger = s.Hex("#AE3B2D")
		t.Inverse = s.Hex("#26231E")
		t.InverseText = s.Hex("#FBF8F1")
	}
	t.Background = c.bg
	t.Surface = c.surface
	t.SurfaceHover = c.hover
	t.SurfacePressed = c.pressed
	t.Border = c.border
	t.BorderStrong = c.strong
	t.Selection = c.selection
	t.Accent = c.accent
	t.AccentHover = c.accentHover
	t.AccentPressed = c.accentPressed
	t.AccentText = c.accentText
	t.Focus = c.accent
	t.Scrollbar = c.strong
	t.Warning = s.Hex("#9A6B1F")
	t.Success = s.Hex("#4F7A5A")
	if dark {
		t.Warning = s.Hex("#D6B36A")
		t.Success = s.Hex("#8FB89A")
	}
	t.FontSize = 14
	t.Radius = 10
	t.Spacing = 4
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	return &t
}

var (
	styleShell = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.TextColor(s.Palette.Text))
	styleMuted = s.TextColor(s.Palette.TextMuted)
	styleSmall = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	styleHair  = s.BorderWidth(1)
)
