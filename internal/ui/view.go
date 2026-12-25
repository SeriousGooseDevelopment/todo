package ui

import (
	"fmt"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/SeriousGooseDevelopment/todo/internal/parse"
	"github.com/SeriousGooseDevelopment/todo/internal/task"
)

const (
	maxWidth  = 110
	minWidth  = 24
	minHeight = 8
	// Below this height the two panels at the top make way for the list.
	statsHeight = 13
)

func (m *Model) contentWidth() int { return min(m.width, maxWidth) }
func (m *Model) showStats() bool   { return m.height >= statsHeight }

// bottomGap leaves a quiet line under the hints when there is room.
func (m *Model) bottomGap() int {
	if m.height >= 20 {
		return 1
	}
	return 0
}

// listHeight is the number of rows inside the list panel.
func (m *Model) listHeight() int {
	h := m.height - 2 - 3 - 1 - m.bottomGap()
	if m.showStats() {
		h -= 3
	}
	return max(h, 0)
}

// View draws the screen.
func (m *Model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.WindowTitle = "todo"
	if m.width == 0 {
		return v
	}
	if m.width < minWidth || m.height < minHeight {
		v.Content = paint(m.pal.muted, ansi.Truncate("Make this window bigger", m.width, "…"))
		return v
	}
	w := m.contentWidth()
	left := (m.width - w) / 2
	var out []string
	if m.showStats() {
		out = append(out, m.statsView(w)...)
	}
	out = append(out, m.mainView(w)...)
	barTop := len(out)
	out = append(out, m.barView(w)...)
	out = append(out, m.footerView(w))
	if left > 0 {
		pad := strings.Repeat(" ", left)
		for i := range out {
			out[i] = pad + out[i]
		}
	}
	v.Content = strings.Join(out, "\n")
	if m.broken == nil && m.mode != modeTheme && !m.onList {
		if c := m.input.Cursor(); c != nil {
			c.X += left + 4
			c.Y = barTop + 1
			v.Cursor = c
		}
	}
	return v
}

// panel draws a rounded box of w by len(lines)+2 with a title in its border.
func (m *Model) panel(title, note string, lines []string, w int) []string {
	edge := func(s string) string { return paint(m.pal.border, s) }
	inner := w - 2
	top := edge("╭" + strings.Repeat("─", inner) + "╮")
	if title != "" {
		title = ansi.Truncate(title, inner-4, "…")
		top = edge("╭─ ") + bold(m.pal.text, title) +
			edge(" "+strings.Repeat("─", inner-3-ansi.StringWidth(title))+"╮")
	}
	bottom := edge("╰" + strings.Repeat("─", inner) + "╯")
	if n := ansi.StringWidth(note); note != "" && n+4 <= inner {
		bottom = edge("╰"+strings.Repeat("─", inner-n-3)+" ") + paint(m.pal.muted, note) + edge(" ─╯")
	}
	out := []string{top}
	for _, l := range lines {
		out = append(out, edge("│")+fit(l, inner)+edge("│"))
	}
	return append(out, bottom)
}

// fit pads or cuts a styled line to exactly w columns.
func fit(s string, w int) string {
	if n := ansi.StringWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	} else if n > w {
		return ansi.Truncate(s, w, "…")
	}
	return s
}

func (m *Model) statsView(w int) []string {
	tw := w * 43 / 100
	if w < 48 {
		tw = max(w-14, 22)
	}
	if w < 36 {
		return m.panel("Today", "", []string{m.progressLine(w - 2)}, w)
	}
	today := m.panel("Today", "", []string{m.progressLine(tw - 2)}, tw)
	streak := m.panel("Streak", "", []string{m.streakLine(w - tw - 2)}, w-tw)
	for i := range today {
		today[i] += streak[i]
	}
	return today
}

func (m *Model) progressLine(w int) string {
	label := "   –"
	if m.stats.TodayTotal > 0 {
		label = fmt.Sprintf("%3.0f%%", m.percent*100)
	}
	cells := min(max(w-9, 1), 30)
	filled := m.percent * float64(cells)
	var b strings.Builder
	b.WriteString(" ")
	for i := range cells {
		at := 0.0
		if cells > 1 {
			at = float64(i) / float64(cells-1)
		}
		lit := math.Min(math.Max(filled-float64(i), 0), 1)
		full := m.pal.mix(m.pal.from, m.pal.to, at)
		if lit <= 0.02 {
			b.WriteString(paint(m.pal.faint, "▱"))
		} else {
			// The cell at the tip fades in, so the bar glides between steps.
			b.WriteString(paint(m.pal.mix(m.pal.faint, full, lit), "▰"))
		}
	}
	color := m.pal.text
	if m.stats.TodayTotal == 0 {
		color = m.pal.muted
	}
	return b.String() + "  " + bold(color, label)
}

func (m *Model) streakLine(w int) string {
	n := plural(m.stats.Streak, "day")
	num, unit, _ := strings.Cut(n, " ")
	color := m.pal.accent
	if m.stats.Streak == 0 {
		color = m.pal.muted
	}
	s := " " + bold(color, num) + paint(m.pal.muted, " "+unit)
	if w < ansi.StringWidth(n)+1+3+7+1 {
		return s
	}
	gap := min(6, w-ansi.StringWidth(n)-1-7-1)
	return s + strings.Repeat(" ", gap) + m.sparkline()
}

func (m *Model) sparkline() string {
	blocks := []rune("▁▂▃▄▅▆▇█")
	top := 4 // a day with one task should not look like a record
	for _, n := range m.stats.Week {
		top = max(top, n)
	}
	var b strings.Builder
	for i, n := range m.stats.Week {
		if n == 0 {
			b.WriteString(paint(m.pal.faint, "▁"))
			continue
		}
		level := (n*7 + top - 1) / top
		b.WriteString(paint(m.pal.mix(m.pal.from, m.pal.to, float64(i)/6), string(blocks[level])))
	}
	return b.String()
}

// mainView is the large panel: tasks, menu, themes, help or a problem.
func (m *Model) mainView(w int) []string {
	h, inner := m.listHeight(), w-2
	title, note := viewTitles[m.view], ""
	var lines []string
	switch {
	case m.broken != nil:
		title, lines = "Can't read your tasks", m.brokenLines(inner)
	case m.mode == modeHelp:
		title = "Help"
		lines = m.helpLines(inner)
		m.helpOffset = max(min(m.helpOffset, len(lines)-h), 0)
		if len(lines) > h {
			note = "↑↓ scroll"
			lines = lines[m.helpOffset:]
		}
	case m.mode == modeTheme:
		title, lines = "Theme", m.themeLines()
		lines = scrollTo(lines, m.theme, h)
	case m.menuOpen():
		title, lines = "Commands", m.menuLines()
		lines = scrollTo(lines, m.menuCursor, h)
	default:
		if m.filter != "" {
			title = "Results for “" + m.filter + "”"
		} else if m.mode == modeFind {
			title = "Find"
		}
		lines = m.taskLines(inner, h)
		if len(m.rows) > h {
			note = fmt.Sprintf("%d of %d", m.cursor+1, len(m.rows))
		}
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return m.panel(title, note, lines[:h], w)
}

func scrollTo(lines []string, cursor, h int) []string {
	return lines[max(min(cursor-h+1, len(lines)-h), 0):]
}

// centered places a few lines in the middle of the panel.
func centered(lines []string, w, h int) []string {
	out := make([]string, max((h-len(lines))/2, 0), h+len(lines))
	for _, l := range lines {
		out = append(out, strings.Repeat(" ", max((w-ansi.StringWidth(l))/2, 0))+l)
	}
	return out
}

func (m *Model) taskLines(w, h int) []string {
	if len(m.rows) == 0 {
		return centered(m.emptyLines(w), w, h)
	}
	rows := m.rows[m.offset:min(m.offset+h, len(m.rows))]

	// Shared column widths keep the dots and dates aligned.
	now := m.clock()
	dueW, tagW := 0, 0
	for _, r := range rows {
		if r.Due != nil {
			dueW = max(dueW, ansi.StringWidth(r.Due.Label(now)))
		}
		tagW = max(tagW, ansi.StringWidth(m.tagText(r.Task)))
	}
	tagW = min(tagW, 20)
	room := func() int {
		n := w - 6 - 2
		if dueW > 0 {
			n -= dueW + 2
		}
		if tagW > 0 {
			n -= tagW + 3
		}
		return n
	}
	if tagW > 1 && room() < 18 {
		tagW = 1 // only the dot
	}
	if room() < 10 {
		dueW = 0
	}
	titleW := max(room(), 4)

	lines := make([]string, 0, h)
	for i, r := range rows {
		lines = append(lines, m.taskLine(r, m.offset+i == m.cursor, titleW, dueW, tagW))
	}
	return lines
}

func (m *Model) tagText(t task.Task) string {
	switch {
	case t.Urgent && len(t.Tags) > 0:
		return "● urgent " + strings.Join(t.Tags, " ")
	case t.Urgent:
		return "● urgent"
	case len(t.Tags) > 0:
		return "● " + strings.Join(t.Tags, " ")
	}
	return ""
}

func (m *Model) taskLine(r row, selected bool, titleW, dueW, tagW int) string {
	p := m.pal
	pointer := "  "
	if selected {
		color := p.accent
		if m.input.Value() != "" && !m.onList {
			color = p.faint // typing: the list keys are off
		}
		pointer = bold(color, "▸ ")
	}

	title := ansi.Truncate(r.Title, titleW, "…")
	circle, dim := paint(p.muted, "○"), r.Done()
	switch {
	case r.completing:
		t := m.progress(m.completing, r.ID, completeTime)
		switch {
		case t < 0.12:
			circle = paint(p.accent, "○")
		case t < 0.28:
			circle = paint(p.accent, "●")
		default:
			circle = bold(p.accent, "✓")
		}
		// A line sweeps across the title. It fades just before it leaves.
		n := ansi.StringWidth(title)
		cut := int(math.Round(float64(n) * min(t/0.5, 1)))
		ink := p.mix(p.accent, p.muted, (t-0.4)/0.6)
		if left := lingerTime - m.clock().Sub(m.completing[r.ID]); left < fadeTime {
			out := 1 - float64(left)/float64(fadeTime)
			ink = p.mix(p.muted, p.border, out)
			circle = paint(p.mix(p.accent, p.border, out), "✓")
		}
		title = strike(ink, ansi.Cut(title, 0, cut)) + paint(p.text, ansi.Cut(title, cut, n))
	case r.Done():
		circle = paint(p.accent, "✓")
		title = strike(p.muted, title)
	case selected && m.mode != modeEdit:
		title = bold(m.flash(r.ID, p.text), title)
	default:
		title = paint(m.flash(r.ID, p.text), title)
	}

	line := " " + pointer + circle + "  " + fit(title, titleW)
	if dueW > 0 {
		label, color := "", p.muted
		if r.Due != nil {
			label = r.Due.Label(m.clock())
			if r.Overdue(m.clock()) {
				color = p.warn
			}
		}
		line += "  " + paint(color, fit(label, dueW))
	}
	if tagW > 0 {
		tag := m.tagText(r.Task)
		if tagW > 1 {
			tag = ansi.Truncate(tag, tagW, "…")
		}
		dot, words := ansi.Cut(tag, 0, 1), ansi.Cut(tag, 1, tagW)
		color := p.accent
		if r.Urgent {
			color = p.warn
		}
		if dim {
			color = p.faint
		}
		line += "   " + paint(color, dot) + paint(p.muted, words)
	}
	return line
}

// flash is the color of a title that was just added or changed.
func (m *Model) flash(id string, to interface{ RGBA() (r, g, b, a uint32) }) interface {
	RGBA() (r, g, b, a uint32)
} {
	if _, ok := m.flashing[id]; !ok {
		return to
	}
	return m.pal.mix(m.pal.accent, to, m.progress(m.flashing, id, flashTime))
}

func (m *Model) emptyLines(w int) []string {
	p := m.pal
	two := func(a, b string) []string { return []string{bold(p.text, a), "", paint(p.muted, b)} }
	switch {
	case m.filter != "":
		return two("No matches", "Try fewer or shorter words.")
	case len(m.data.Tasks) == 0 && len(m.data.History) == 0:
		lines := two("A clear page.", "Type your first task below and press enter.")
		example := "call mom tomorrow 5pm #family !"
		if w >= 44 && m.listHeight() >= 7 {
			lines = append(lines, "", paint(p.muted, "Try  ")+paint(p.accent, example))
		}
		return lines
	case m.view == viewToday:
		return two("Nothing due today.", "Enjoy the space.")
	case m.view == viewWeek:
		return two("A quiet week.", "Nothing is due in the next 7 days.")
	case m.view == viewDone:
		return two("Nothing finished yet.", "Press enter on a task to complete it.")
	}
	return two("All done.", "Nothing left on your list.")
}

func (m *Model) menuLines() []string {
	items := m.menuItems()
	if len(items) == 0 {
		return []string{" " + paint(m.pal.muted, "  No matching command")}
	}
	var out []string
	for i, c := range items {
		pointer, name := "  ", paint(m.pal.text, fit("/"+c.name, 10))
		if i == m.menuCursor {
			pointer, name = bold(m.pal.accent, "▸ "), bold(m.pal.accent, fit("/"+c.name, 10))
		}
		out = append(out, " "+pointer+name+paint(m.pal.muted, c.about))
	}
	return out
}

func (m *Model) themeLines() []string {
	var out []string
	for i, t := range themes {
		p := newPalette(t, m.dark, m.profile)
		pointer, name := "  ", paint(m.pal.text, fit(t.name, 10))
		if i == m.theme {
			pointer, name = bold(m.pal.accent, "▸ "), bold(m.pal.accent, fit(t.name, 10))
		}
		var swatch strings.Builder
		for j := range 8 {
			swatch.WriteString(paint(p.mix(p.from, p.to, float64(j)/7), "▰"))
		}
		out = append(out, " "+pointer+name+swatch.String())
	}
	return out
}

func (m *Model) helpLines(w int) []string {
	p := m.pal
	table := func(title string, rows [][2]string) []string {
		out := []string{bold(p.accent, title)}
		for _, r := range rows {
			out = append(out, paint(p.text, fit(r[0], 13))+paint(p.muted, r[1]))
		}
		return out
	}
	keys := table("Keys", [][2]string{
		{"↑ ↓", "go to the list, move"},
		{"enter", "add, or done in the list"},
		{"tab", "edit the task"},
		{"ctrl+d", "delete"},
		{"ctrl+z", "undo"},
		{"esc", "back to typing"},
		{"/", "all commands"},
		{"ctrl+c", "quit"},
	})
	write := table("Writing tasks", [][2]string{
		{"tomorrow", "or fri, dec 26, 12/26"},
		{"in 3 days", "or next week, in 2h"},
		{"5pm", "or 17:30, noon, tonight"},
		{"#home", "a tag"},
		{"!", "urgent"},
		{`"may 5"`, "quotes keep words as is"},
	})
	shell := paint(p.muted, "From any shell:  ") + paint(p.text, "todo buy milk tomorrow")
	var out []string
	if w >= 76 {
		for i := range max(len(keys), len(write)) {
			l, r := "", ""
			if i < len(keys) {
				l = keys[i]
			}
			if i < len(write) {
				r = write[i]
			}
			out = append(out, "  "+fit(l, 38)+r)
		}
	} else {
		for _, l := range append(append(keys, ""), write...) {
			out = append(out, "  "+l)
		}
	}
	return append(out, "", "  "+shell)
}

func (m *Model) brokenLines(w int) []string {
	p := m.pal
	text := func(s string) []string {
		return strings.Split(ansi.Wrap(s, max(w-4, 10), "/"), "\n")
	}
	var out []string
	add := func(style func(string) string, s string) {
		for _, l := range text(s) {
			out = append(out, "  "+style(l))
		}
	}
	add(func(s string) string { return bold(p.warn, s) }, "Your task file can't be read. It stays as it is until you choose.")
	add(func(s string) string { return paint(p.muted, s) }, m.broken.Error())
	out = append(out, "")
	add(func(s string) string { return paint(p.text, s) }, "r  try again")
	add(func(s string) string { return paint(p.text, s) }, "n  start a new list and keep the old file next to it")
	add(func(s string) string { return paint(p.text, s) }, "q  quit")
	return out
}

func (m *Model) barView(w int) []string {
	st := m.input.Styles()
	st.Focused.Text = st.Focused.Text.Foreground(m.pal.text)
	if m.onList { // the text is waiting
		st.Focused.Text = st.Focused.Text.Foreground(m.pal.muted)
	}
	m.input.SetStyles(st)
	prompt := "❯"
	m.input.Placeholder = "Type a task or command…"
	switch m.mode {
	case modeEdit:
		prompt, m.input.Placeholder = "✎", "Edit the task…"
	case modeFind:
		prompt, m.input.Placeholder = "/", "Find a task or #tag…"
	case modeTheme:
		m.input.Placeholder = "Pick a color…"
	}
	if m.broken != nil {
		m.input.Placeholder = "Waiting for your choice…"
	}
	if ansi.StringWidth(m.input.Placeholder) > w-7 {
		m.input.Placeholder = ""
	}
	return m.panel("", "", []string{" " + bold(m.pal.accent, prompt) + " " + m.input.View()}, w)
}

// footerView is one line: a preview or message on the left, hints beside it.
func (m *Model) footerView(w int) string {
	inner := w - 4
	hints := m.hints()
	var left string
	switch {
	case m.clock().Before(m.toast.until) && (m.toast.always || m.idle()):
		color := m.pal.muted
		if m.toast.bad {
			color = m.pal.warn
		}
		left = paint(color, ansi.Truncate(m.toast.text, inner, "…"))
	case m.previewing():
		return "  " + m.preview(inner, hints)
	default:
		for len(hints) > 1 && ansi.StringWidth(m.hintText(hints)) > inner {
			hints = hints[:len(hints)-1]
		}
		return "  " + m.hintText(hints)
	}
	// Messages sit on the right, and win when there isn't room for both.
	text := m.hintText(hints)
	gap := inner - ansi.StringWidth(text) - ansi.StringWidth(left)
	if gap < 3 {
		return "  " + left
	}
	return "  " + text + strings.Repeat(" ", gap) + left
}

// idle means nothing is being typed.
func (m *Model) idle() bool { return m.onList || m.mode == modeList && m.input.Value() == "" }

func (m *Model) previewing() bool {
	return m.broken == nil && !m.onList && (m.mode == modeEdit || m.mode == modeList && !m.menuOpen()) &&
		strings.TrimSpace(m.input.Value()) != ""
}

// preview shows how the typed text will be understood.
func (m *Model) preview(w int, keys []hint) string {
	p := m.pal
	now := m.clock()
	r := parse.Text(m.input.Value(), now)
	var parts []string
	if r.Due != nil {
		parts = append(parts, paint(p.accent, r.Due.Label(now)))
	}
	for _, t := range r.Tags {
		parts = append(parts, paint(p.accent, "#"+t))
	}
	if r.Urgent {
		parts = append(parts, paint(p.warn, "● urgent"))
	}
	details := strings.Join(parts, paint(p.faint, " · "))
	dw := ansi.StringWidth(details)
	hints := ""
	for ; len(keys) > 0; keys = keys[:len(keys)-1] { // as many as fit
		if n := ansi.StringWidth(m.hintText(keys)) + 3; w-dw-n >= 16 {
			w -= n
			hints = "   " + m.hintText(keys)
			break
		}
	}
	title := paint(p.muted, "Give it a name")
	if r.Title != "" {
		room := w
		if dw > 0 {
			room -= dw + 3
		}
		title = paint(p.text, ansi.Truncate(r.Title, max(room, 8), "…"))
	}
	if dw > 0 {
		title += "   " + details
	}
	return fit(title, w) + hints
}

type hint struct{ key, what string }

func (m *Model) hintText(hs []hint) string {
	parts := make([]string, len(hs))
	for i, h := range hs {
		parts[i] = paint(m.pal.text, h.key) + " " + paint(m.pal.muted, h.what)
	}
	return strings.Join(parts, "    ")
}

// hints lists the keys that do something right now, most useful first.
func (m *Model) hints() []hint {
	cur, any := m.selected()
	switch {
	case m.broken != nil:
		return []hint{{"r", "retry"}, {"n", "new list"}, {"q", "quit"}}
	case m.mode == modeEdit:
		return []hint{{"enter", "save"}, {"esc", "cancel"}}
	case m.onList:
		what := "done"
		if cur.Done() {
			what = "not done"
		}
		return []hint{{"↑↓", "move"}, {"enter", what}, {"tab", "edit"}, {"esc", "back"}}
	case m.mode == modeFind:
		return []hint{{"↑↓", "to results"}, {"enter", "keep results"}, {"esc", "cancel"}}
	case m.mode == modeTheme:
		return []hint{{"↑↓", "preview"}, {"enter", "use"}, {"esc", "cancel"}}
	case m.mode == modeHelp:
		return []hint{{"esc", "back"}}
	case m.menuOpen():
		return []hint{{"↑↓", "move"}, {"enter", "run"}, {"tab", "complete"}, {"esc", "cancel"}}
	case m.input.Value() != "":
		return []hint{{"enter", "add"}, {"↑↓", "list"}, {"esc", "clear"}}
	}
	var hs []hint
	if any {
		what := "done"
		if cur.Done() {
			what = "not done"
		}
		hs = append(hs, hint{"↑↓", "move"}, hint{"enter", what})
	}
	if m.filter != "" || m.view != viewNext {
		hs = append(hs, hint{"esc", "back"})
	}
	hs = append(hs, hint{"/", "menu"}, hint{"?", "help"})
	if any && m.contentWidth() >= 100 {
		hs = append(hs, hint{"tab", "edit"}, hint{"ctrl+d", "delete"})
	}
	return hs
}
