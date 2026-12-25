// Package ui is the terminal interface.
package ui

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/SeriousGooseDevelopment/todo/internal/parse"
	"github.com/SeriousGooseDevelopment/todo/internal/store"
	"github.com/SeriousGooseDevelopment/todo/internal/task"
)

const (
	frameTime    = time.Second / 60
	completeTime = 450 * time.Millisecond
	lingerTime   = 5 * time.Second // a finished task stays visible this long
	fadeTime     = 300 * time.Millisecond
	doublePress  = 400 * time.Millisecond
	flashTime    = 500 * time.Millisecond
	toastTime    = 4 * time.Second
	maxUndo      = 200
)

// view is a selection of tasks.
type view int

const (
	viewNext view = iota
	viewToday
	viewWeek
	viewAll
	viewDone
)

var viewTitles = [...]string{"Up next", "Today", "This week", "All tasks", "Done"}

// mode is what the command bar is being used for.
type mode int

const (
	modeList mode = iota
	modeEdit
	modeFind
	modeTheme
	modeHelp
)

// row is one line of the task list.
type row struct {
	task.Task
	completing bool // finished moments ago and still in its old place
}

type toast struct {
	text   string
	bad    bool
	always bool // show it even while there is text in the command bar
	until  time.Time
}

// Model is the Bubble Tea model for the whole app.
type Model struct {
	store *store.Store
	clock func() time.Time

	data    task.Data
	stats   task.Stats
	stamp   string
	broken  error // the data file can't be read; nothing may be saved
	undo    []task.Change
	rows    []row
	view    view
	filter  string // active search, kept after the bar is cleared
	cursor  int
	offset  int
	mode    mode
	onList  bool   // the list has the keys, not the command bar
	editing string // id of the task in the command bar
	addedAt time.Time
	draft   string // unfinished text to put back after editing
	input   textinput.Model

	menuCursor int
	helpOffset int
	theme      int
	savedTheme int
	toast      toast

	// animation state
	completing map[string]time.Time
	flashing   map[string]time.Time
	percent    float64 // what the progress bar shows on its way to the target
	lastFrame  time.Time
	animating  bool

	width, height int
	dark          bool
	profile       colorprofile.Profile
	pal           palette
}

// New builds the app on top of a store.
func New(s *store.Store) *Model { return newModel(s, time.Now) }

func newModel(s *store.Store, clock func() time.Time) *Model {
	m := &Model{
		store: s, clock: clock, dark: true, input: textinput.New(),
		completing: map[string]time.Time{}, flashing: map[string]time.Time{},
	}
	m.input.Prompt = ""
	m.input.SetVirtualCursor(false)
	m.input.Focus()
	m.theme = themeIndex(s.LoadSettings().Theme)
	m.savedTheme = m.theme
	m.applyTheme()
	m.load()
	m.percent = m.stats.TodayPercent()
	return m
}

type (
	frameMsg  struct{}
	secondMsg struct{}
	fadeMsg   struct{} // a finished task is about to leave
)

func everySecond() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return secondMsg{} })
}

func nextFrame() tea.Cmd {
	return tea.Tick(frameTime, func(time.Time) tea.Msg { return frameMsg{} })
}

// Init starts the clock and asks for the background color.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, everySecond())
}

// Update handles one event.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
	case tea.BackgroundColorMsg:
		m.dark = msg.IsDark()
		m.applyTheme()
	case tea.ColorProfileMsg:
		m.profile = msg.Profile
		m.applyTheme()
	case secondMsg:
		m.expire()
		// Notice edits from other windows, midnight and passing deadlines.
		if m.broken == nil && m.store.Stamp() != m.stamp {
			m.load()
		} else {
			m.refresh()
		}
		return m, tea.Batch(everySecond(), m.animate())
	case fadeMsg:
		return m, m.animate()
	case frameMsg:
		return m, m.frame()
	case tea.PasteMsg:
		if m.broken != nil {
			return m, nil
		}
		m.closePanel()
		return m, m.typeInto(msg)
	case tea.KeyPressMsg:
		cmd := m.key(msg)
		m.layout()
		return m, tea.Batch(cmd, m.animate())
	default:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if k == "ctrl+c" {
		return tea.Quit
	}
	if m.toast.always {
		m.toast = toast{} // it has been read once you carry on
	}
	if m.broken != nil {
		return m.brokenKey(k)
	}
	if k == "ctrl+z" {
		m.undoLast()
		return nil
	}
	switch m.mode {
	case modeHelp:
		switch k {
		case "up":
			m.helpOffset--
			return nil
		case "down":
			m.helpOffset++
			return nil
		case "esc", "enter", "?", "space":
			m.closePanel()
			return nil
		}
		m.closePanel() // start typing right away
	case modeTheme:
		switch k {
		case "up", "down":
			step := 1
			if k == "up" {
				step = -1
			}
			m.theme = (m.theme + step + len(themes)) % len(themes)
			m.applyTheme()
			return nil
		case "enter", "space":
			m.saveTheme()
			return nil
		case "esc":
			m.closePanel()
			return nil
		}
		m.closePanel()
	case modeEdit:
		switch k {
		case "enter":
			m.saveEdit()
			return nil
		case "esc":
			m.endEdit()
			return nil
		case "up", "down":
			return nil
		}
		return m.typeInto(msg)
	case modeFind:
		if m.onList {
			return m.listKey(k, msg)
		}
		switch k {
		case "enter":
			m.setMode(modeList, "")
			m.focusList()
			return nil
		case "up", "down":
			m.focusList()
			return nil
		case "esc":
			m.filter = ""
			m.setMode(modeList, "")
			return nil
		}
		return m.typeInto(msg)
	}
	if m.menuOpen() {
		return m.menuKey(k, msg)
	}
	if m.input.Value() != "" && !m.onList {
		switch k {
		case "enter":
			m.add()
			return nil
		case "esc":
			m.input.Reset()
			return nil
		case "up", "down":
			m.focusList() // the text waits in the bar
			return nil
		}
		return m.typeInto(msg)
	}
	return m.listKey(k, msg)
}

// focusList hands the keys to the list, if there is anything in it.
func (m *Model) focusList() { m.onList = len(m.rows) > 0 }

// listKey handles a key for the list. Anything it has no use for is typed.
func (m *Model) listKey(k string, msg tea.KeyPressMsg) tea.Cmd {
	empty := m.input.Value() == "" && m.mode == modeList
	switch k {
	case "enter":
		// An accidental double press while adding must not complete the task.
		if !m.onList && m.clock().Sub(m.addedAt) < doublePress {
			return nil
		}
		m.focusList()
		return m.toggle()
	case "space":
		return m.toggle()
	case "tab":
		m.startEdit()
	case "ctrl+d":
		m.remove()
	case "?":
		if !empty {
			return m.typeInto(msg)
		}
		m.mode, m.helpOffset = modeHelp, 0
	case "esc":
		m.onList = false
		if !empty {
			return nil // back to the text
		}
		if m.filter != "" {
			m.filter = ""
		} else {
			m.view = viewNext
		}
		m.refresh()
	default:
		if !m.move(k) {
			return m.typeInto(msg)
		}
		m.focusList()
	}
	return nil
}

// typeInto sends an event to the command bar.
func (m *Model) typeInto(msg tea.Msg) tea.Cmd {
	m.onList = false
	before := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	v := m.input.Value()
	if v == before {
		return cmd
	}
	m.menuCursor = 0
	if q, ok := strings.CutPrefix(v, "/find "); ok && m.mode == modeList {
		m.setMode(modeFind, q)
		v = q
	}
	if m.mode == modeFind {
		m.filter = v
		m.cursor, m.offset = 0, 0
		m.refresh()
	}
	return cmd
}

// setMode switches what the command bar is for and fills it with text.
func (m *Model) setMode(md mode, text string) {
	m.mode, m.onList = md, false
	if md != modeEdit {
		m.editing = ""
	}
	m.input.SetValue(text)
	m.input.CursorEnd()
	m.menuCursor = 0
	m.refresh()
}

// closePanel leaves the help or theme panel without keeping a previewed theme.
func (m *Model) closePanel() {
	if m.mode == modeTheme && m.theme != m.savedTheme {
		m.theme = m.savedTheme
		m.applyTheme()
	}
	if m.mode == modeTheme || m.mode == modeHelp {
		m.mode = modeList
	}
}

// --- data -------------------------------------------------------------------

func (m *Model) load() {
	m.stamp = m.store.Stamp()
	d, err := m.store.Load()
	m.broken = err
	if err == nil {
		m.data = d
	}
	m.refresh()
}

// change saves one edit. It reports whether that worked.
func (m *Model) change(fn func(*task.Data) (task.Change, error)) (task.Change, bool) {
	var c task.Change
	d, err := m.store.Update(func(d *task.Data) (err error) {
		c, err = fn(d)
		return err
	})
	var unreadable *store.UnreadableError
	switch {
	case err == nil:
		m.data = d
		m.stamp = m.store.Stamp()
		m.refresh()
		return c, true
	case errors.As(err, &unreadable):
		m.broken = err
	case errors.Is(err, task.ErrGone):
		m.load()
		m.say(true, "That task was removed in another window")
	default:
		m.say(true, "Not saved: "+err.Error())
	}
	return c, false
}

func (m *Model) remember(c task.Change) {
	m.undo = append(m.undo, c)
	if len(m.undo) > maxUndo {
		m.undo = m.undo[1:]
	}
}

func (m *Model) add() {
	r := parse.Text(m.input.Value(), m.clock())
	if r.Title == "" {
		m.say(true, "Give the task a name")
		return
	}
	t := r.Task(m.clock())
	c, ok := m.change(func(d *task.Data) (task.Change, error) { return d.Add(t), nil })
	if !ok {
		return // the text stays in the bar, so nothing is lost
	}
	m.remember(c)
	m.input.Reset()
	m.addedAt = m.clock()
	m.flashing[t.ID] = m.addedAt
	if !m.selectID(t.ID) {
		m.say(false, "Added to Up next")
	}
}

func (m *Model) toggle() tea.Cmd {
	t, ok := m.selected()
	if !ok {
		return nil
	}
	now := m.clock()
	if t.completing || !t.Done() {
		delete(m.completing, t.ID)
	}
	if !t.Done() {
		m.completing[t.ID] = now
	}
	c, ok := m.change(func(d *task.Data) (task.Change, error) { return d.Toggle(t.ID, now) })
	if !ok {
		delete(m.completing, t.ID)
		m.refresh()
		return nil
	}
	m.remember(c)
	if c.After.Done() {
		m.say(false, "Done · ctrl+z to undo")
		return tea.Tick(lingerTime-fadeTime, func(time.Time) tea.Msg { return fadeMsg{} })
	}
	delete(m.completing, t.ID)
	m.flashing[t.ID] = now
	m.refresh()
	m.say(false, "Back on the list")
	return nil
}

func (m *Model) startEdit() {
	t, ok := m.selected()
	if !ok {
		return
	}
	m.draft = ""
	if m.mode == modeList {
		m.draft = m.input.Value()
	}
	m.setMode(modeEdit, parse.Format(t.Task, m.clock()))
	m.editing = t.ID
}

// endEdit returns to the list, with any unfinished text back in the bar.
func (m *Model) endEdit() {
	m.setMode(modeList, m.draft)
	m.draft = ""
	m.focusList()
}

func (m *Model) saveEdit() {
	now, id := m.clock(), m.editing
	r := parse.Text(m.input.Value(), now)
	if r.Title == "" {
		m.say(true, "Give the task a name, or press esc")
		return
	}
	if old, ok := m.data.Find(id); ok && parse.Format(old, now) == m.input.Value() {
		m.endEdit()
		return
	}
	c, ok := m.change(func(d *task.Data) (task.Change, error) { return d.Modify(id, r.Apply) })
	if !ok {
		return
	}
	m.remember(c)
	m.flashing[id] = now
	m.endEdit()
	m.selectID(id)
	m.say(false, "Saved")
}

func (m *Model) remove() {
	t, ok := m.selected()
	if !ok {
		return
	}
	delete(m.completing, t.ID)
	c, ok := m.change(func(d *task.Data) (task.Change, error) { return d.Delete(t.ID) })
	if ok {
		m.remember(c)
		m.say(false, "Deleted · ctrl+z to undo")
	}
}

func (m *Model) undoLast() {
	if len(m.undo) == 0 {
		m.say(false, "Nothing to undo")
		return
	}
	last := m.undo[len(m.undo)-1]
	if last.Before != nil {
		delete(m.completing, last.Before.ID)
	}
	_, ok := m.change(func(d *task.Data) (task.Change, error) { return last, d.Revert(last) })
	if !ok && m.broken != nil {
		return
	}
	m.undo = m.undo[:len(m.undo)-1]
	if !ok {
		return
	}
	switch {
	case last.Before == nil:
		m.say(false, "Undid adding “"+last.After.Title+"”")
		if m.editing == last.After.ID {
			m.endEdit()
		}
		return
	case last.After == nil:
		m.say(false, "Restored “"+last.Before.Title+"”")
	default:
		m.say(false, "Undid the change to “"+last.Before.Title+"”")
	}
	if m.mode == modeEdit {
		return
	}
	m.flashing[last.Before.ID] = m.clock()
	m.selectID(last.Before.ID)
}

func (m *Model) brokenKey(k string) tea.Cmd {
	switch k {
	case "q", "esc":
		return tea.Quit
	case "r":
		m.load()
		if m.broken != nil {
			m.say(true, "Still can't read it")
		}
	case "n":
		// The file may have been repaired since. Look again before moving it.
		if m.load(); m.broken == nil {
			return nil
		}
		dst, err := m.store.SetAside(m.clock())
		if err != nil {
			m.say(true, "Couldn't move the file: "+err.Error())
			return nil
		}
		m.undo = nil
		m.load()
		m.say(false, "Old file kept as "+filepath.Base(dst))
		m.toast.always = true
	}
	return nil
}

// --- list -------------------------------------------------------------------

func (m *Model) refresh() {
	now := m.clock()
	today := task.Day(now)
	selected := ""
	if m.cursor < len(m.rows) {
		selected = m.rows[m.cursor].ID
	}
	m.stats = m.data.Stats(now)

	weekEnd := task.AddDays(today, 7)
	var ts []task.Task
	done := map[string]*time.Time{}
	for _, t := range m.data.Tasks {
		if _, ok := m.completing[t.ID]; ok && t.Done() {
			// Keep its place in the list until the animation is over.
			done[t.ID], t.DoneAt = t.DoneAt, nil
		}
		dueBy := func(day string) bool { return t.Due != nil && t.Due.Date <= day }
		var show bool
		switch m.view {
		case viewNext:
			show = !t.Done()
		case viewToday:
			show = !t.Done() && dueBy(today) || t.DoneDay() == today ||
				t.Done() && t.Due != nil && t.Due.Date == today || done[t.ID] != nil
		case viewWeek:
			show = !t.Done() && dueBy(weekEnd)
		case viewAll:
			show = true
		case viewDone:
			show = t.Done()
		}
		if m.filter != "" {
			show = t.Matches(m.filter) // search looks everywhere
		}
		if show {
			ts = append(ts, t)
		}
	}
	task.Sort(ts, now)
	m.rows = m.rows[:0]
	for _, t := range ts {
		r := row{Task: t}
		if d := done[t.ID]; d != nil {
			r.DoneAt, r.completing = d, true
		}
		m.rows = append(m.rows, r)
	}
	if !m.selectID(selected) {
		m.cursor = max(min(m.cursor, len(m.rows)-1), 0)
	}
	m.onList = m.onList && len(m.rows) > 0
	m.layout()
}

func (m *Model) selected() (row, bool) {
	if m.cursor >= len(m.rows) {
		return row{}, false
	}
	return m.rows[m.cursor], true
}

func (m *Model) selectID(id string) bool {
	i := slices.IndexFunc(m.rows, func(r row) bool { return r.ID == id })
	if i < 0 {
		return false
	}
	m.cursor = i
	m.layout()
	return true
}

func (m *Model) move(k string) bool {
	page := max(m.listHeight()-1, 1)
	switch k {
	case "up":
		m.cursor--
	case "down":
		m.cursor++
	case "pgup":
		m.cursor -= page
	case "pgdown":
		m.cursor += page
	case "home":
		m.cursor = 0
	case "end":
		m.cursor = len(m.rows)
	default:
		return false
	}
	m.cursor = max(min(m.cursor, len(m.rows)-1), 0)
	return true
}

// layout keeps the selection inside the window and sizes the command bar.
func (m *Model) layout() {
	h := max(m.listHeight(), 1)
	m.offset = max(min(m.offset, m.cursor, len(m.rows)-h), m.cursor-h+1, 0)
	m.input.SetWidth(max(m.contentWidth()-7, 1))
}

func (m *Model) say(bad bool, text string) {
	m.toast = toast{text: text, bad: bad, always: bad, until: m.clock().Add(toastTime)}
}

func (m *Model) saveTheme() {
	m.savedTheme = m.theme
	m.mode = modeList
	if err := m.store.SaveSettings(store.Settings{Theme: themes[m.theme].name}); err != nil {
		m.say(true, "Theme not saved: "+err.Error())
		return
	}
	m.say(false, "Theme set to "+themes[m.theme].name)
}

func (m *Model) applyTheme() {
	m.pal = newPalette(themes[m.theme], m.dark, m.profile)
	st := m.input.Styles()
	st.Focused.Text = st.Focused.Text.Foreground(m.pal.text)
	st.Focused.Placeholder = st.Focused.Placeholder.Foreground(m.pal.muted)
	st.Cursor.Color = m.pal.accent
	st.Cursor.Shape = tea.CursorBar
	st.Cursor.Blink = true
	m.input.SetStyles(st)
}

// --- animation ----------------------------------------------------------------

// animate starts the frame clock if something is moving and it isn't running.
func (m *Model) animate() tea.Cmd {
	if m.animating || !m.moving() {
		return nil
	}
	m.animating, m.lastFrame = true, m.clock()
	return nextFrame()
}

func (m *Model) moving() bool {
	now := m.clock()
	for _, start := range m.completing {
		// Nothing moves between the check mark and the fade at the end.
		if age := now.Sub(start); age < completeTime || age >= lingerTime-fadeTime {
			return true
		}
	}
	return len(m.flashing) > 0 || m.percent != m.stats.TodayPercent()
}

func (m *Model) frame() tea.Cmd {
	now := m.clock()
	dt := now.Sub(m.lastFrame).Seconds()
	m.lastFrame = now

	target := m.stats.TodayPercent()
	m.percent += (target - m.percent) * (1 - math.Exp(-10*dt))
	if math.Abs(target-m.percent) < 0.004 {
		m.percent = target
	}
	for id, start := range m.flashing {
		if now.Sub(start) >= flashTime {
			delete(m.flashing, id)
		}
	}
	m.expire()
	if !m.moving() {
		m.animating = false
		return nil
	}
	return nextFrame()
}

// expire lets go of tasks that were finished a while ago.
func (m *Model) expire() {
	for id, start := range m.completing {
		if m.clock().Sub(start) < lingerTime {
			continue
		}
		// The row is about to leave or move down. If it is selected, let the
		// selection pass to its neighbor instead of following it.
		if cur, ok := m.selected(); ok && cur.ID == id && cur.completing && len(m.rows) > 1 {
			if m.cursor+1 < len(m.rows) {
				m.cursor++
			} else {
				m.cursor--
			}
		}
		delete(m.completing, id)
		m.refresh()
	}
}

// progress is how far an animation has come, from 0 to 1. Without one it is 1.
func (m *Model) progress(set map[string]time.Time, id string, length time.Duration) float64 {
	start, ok := set[id]
	if !ok {
		return 1
	}
	return min(max(float64(m.clock().Sub(start))/float64(length), 0), 1)
}

func plural(n int, one string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %ss", n, one)
}
