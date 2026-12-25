package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// theme is one accent color. Everything else stays neutral.
type theme struct {
	name string
	// from and to are the ends of the gradient; accent is used on its own.
	dark, light struct{ from, accent, to string }
}

type shades = struct{ from, accent, to string }

var themes = []theme{
	{"gold", shades{"#8F6A35", "#D8B26E", "#F3DDAA"}, shades{"#C79A4B", "#8A6116", "#6B4A0E"}},
	{"sage", shades{"#4F7A62", "#93C2A4", "#CFE8D6"}, shades{"#7FB295", "#33704F", "#1F5338"}},
	{"ice", shades{"#47708F", "#8FBBDB", "#CFE5F5"}, shades{"#7FAFD0", "#2B6590", "#1A4A6E"}},
	{"rose", shades{"#91566A", "#DDA0B2", "#F6D5DE"}, shades{"#D08CA0", "#99405B", "#742A42"}},
	{"mono", shades{"#6E6E6E", "#D0D0D0", "#FFFFFF"}, shades{"#A0A0A0", "#3A3A3A", "#101010"}},
}

func themeIndex(name string) int {
	for i, t := range themes {
		if t.name == name {
			return i
		}
	}
	return 0
}

// palette holds the colors for one theme on one kind of terminal.
type palette struct {
	text, muted, faint, border color.Color
	from, accent, to, warn     color.Color
	basic                      bool // 16 colors or fewer: no blending
}

func newPalette(t theme, dark bool, profile colorprofile.Profile) palette {
	if profile != colorprofile.Unknown && profile <= colorprofile.ANSI {
		// Use the terminal's own colors, which its user chose to be readable.
		c := lipgloss.Color
		accent := map[string]string{"sage": "2", "ice": "6", "rose": "5", "mono": "7"}[t.name]
		if accent == "" {
			accent = "3"
		}
		if t.name == "mono" && !dark {
			accent = "0"
		}
		return palette{
			text: lipgloss.NoColor{}, muted: c("8"), faint: c("8"), border: c("8"),
			from: c(accent), accent: c(accent), to: c(accent), warn: c("1"), basic: true,
		}
	}
	c := lipgloss.Color
	if dark {
		return palette{
			text: c("#ECEAE4"), muted: c("#96938B"), faint: c("#605D57"), border: c("#4A4843"),
			from: c(t.dark.from), accent: c(t.dark.accent), to: c(t.dark.to), warn: c("#E58A76"),
		}
	}
	return palette{
		text: c("#22211F"), muted: c("#6B6861"), faint: c("#A5A199"), border: c("#CBC7BE"),
		from: c(t.light.from), accent: c(t.light.accent), to: c(t.light.to), warn: c("#B3412B"),
	}
}

// mix blends from a to b as t goes from 0 to 1.
func (p palette) mix(a, b color.Color, t float64) color.Color {
	t = min(max(t, 0), 1)
	if p.basic {
		if t < 0.5 {
			return a
		}
		return b
	}
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	lerp := func(x, y uint32) uint8 { return uint8((float64(x) + (float64(y)-float64(x))*t) / 257) }
	return color.RGBA{lerp(ar, br), lerp(ag, bg), lerp(ab, bb), 255}
}

func paint(c color.Color, s string) string { return lipgloss.NewStyle().Foreground(c).Render(s) }
func bold(c color.Color, s string) string {
	return lipgloss.NewStyle().Foreground(c).Bold(true).Render(s)
}
func strike(c color.Color, s string) string {
	return lipgloss.NewStyle().Foreground(c).Strikethrough(true).Render(s)
}
