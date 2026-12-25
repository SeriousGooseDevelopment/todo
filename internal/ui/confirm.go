package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/colorprofile"

	"github.com/SeriousGooseDevelopment/todo/internal/parse"
)

// Confirmation is the line printed after adding a task from the shell. It uses
// the terminal's own 16 colors, which suit any background.
func Confirmation(r parse.Result, now time.Time) string {
	p := newPalette(themes[0], true, colorprofile.ANSI)
	parts := []string{r.Title}
	if r.Due != nil {
		parts = append(parts, paint(p.accent, r.Due.Label(now)))
	}
	for _, t := range r.Tags {
		parts = append(parts, paint(p.accent, "#"+t))
	}
	if r.Urgent {
		parts = append(parts, paint(p.warn, "urgent"))
	}
	return paint(p.accent, "✓") + " Added  " + strings.Join(parts, "  ")
}
