package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/SeriousGooseDevelopment/todo/internal/parse"
	"github.com/SeriousGooseDevelopment/todo/internal/store"
)

// app drives the model like a person would, on a clock the test controls.
type app struct {
	*Model
	t   *testing.T
	now time.Time
}

func open(t *testing.T, dir string) *app {
	a := &app{t: t, now: time.Date(2026, 6, 10, 14, 30, 0, 0, time.Local)}
	a.Model = newModel(store.New(dir), func() time.Time { return a.now })
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return a
}

var special = map[string]tea.Key{
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
	"space": {Code: tea.KeySpace, Text: " "}, "tab": {Code: tea.KeyTab}, "end": {Code: tea.KeyEnd},
	"ctrl+d": {Code: 'd', Mod: tea.ModCtrl}, "ctrl+z": {Code: 'z', Mod: tea.ModCtrl}, "ctrl+u": {Code: 'u', Mod: tea.ModCtrl},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
}

// press sends named keys. Anything else is typed letter by letter.
func (a *app) press(keys ...string) *app {
	for _, k := range keys {
		if key, ok := special[k]; ok {
			a.Update(tea.KeyPressMsg(key))
			continue
		}
		for _, r := range k {
			key := tea.Key{Code: r, Text: string(r)}
			if r == ' ' {
				key = special["space"]
			}
			a.Update(tea.KeyPressMsg(key))
		}
	}
	return a
}

// wait lets time pass, with animation frames and clock ticks.
func (a *app) wait(d time.Duration) *app {
	for end := a.now.Add(d); a.now.Before(end); {
		a.now = a.now.Add(frameTime)
		if a.animating {
			a.Update(frameMsg{})
		}
	}
	a.Update(secondMsg{})
	return a
}

func (a *app) screen() string { return ansi.Strip(a.View().Content) }

func (a *app) titles() string {
	var out []string
	for _, r := range a.rows {
		out = append(out, r.Title)
	}
	return strings.Join(out, ",")
}

func (a *app) wantTitles(want string) {
	a.t.Helper()
	if got := a.titles(); got != want {
		a.t.Errorf("list is %q, want %q", got, want)
	}
}

func (a *app) wantScreen(parts ...string) {
	a.t.Helper()
	for _, p := range parts {
		if !strings.Contains(a.screen(), p) {
			a.t.Errorf("screen lacks %q:\n%s", p, a.screen())
		}
	}
}

func TestFirstLaunch(t *testing.T) {
	a := open(t, t.TempDir())
	a.wantScreen("A clear page.", "Type a task or command…", "0 days", "/ menu    ? help")
	a.press("space", "enter", "ctrl+d", "up", "down", "esc", "ctrl+z")
	a.wantScreen("A clear page.", "Nothing to undo")
}

func TestAddWithPreview(t *testing.T) {
	a := open(t, t.TempDir())
	a.press("call mom tomorrow 5pm #family !")
	a.wantScreen("call mom   Tomorrow 5pm · #family · ● urgent", "enter add    ↑↓ list")
	a.wantTitles("")
	a.press("enter")
	a.wantTitles("call mom")
	a.wantScreen("▸ ○  call mom", "● urgent family", "Type a task or command…")
	a.press("tomorrow", "enter")
	a.wantScreen("Give the task a name")
	a.press("esc")
	a.wantTitles("call mom")
}

func TestCompleteAndUndo(t *testing.T) {
	dir := t.TempDir()
	a := open(t, dir).press("one today", "enter", "two today", "enter", "three", "enter", "up", "up", "space")
	a.wantTitles("one,two,three") // still there while it animates
	a.wantScreen("1 day ", "Done · ctrl+z to undo")
	a.wait(200 * time.Millisecond)
	if a.percent <= 0 || a.percent >= 1.0/3 {
		t.Errorf("the progress bar is at %v half way", a.percent)
	}
	a.wait(4 * time.Second)
	a.wantTitles("one,two,three")
	a.wantScreen("▸ ✓  one")
	if a.animating {
		t.Error("frames are drawn while nothing moves")
	}
	a.wait(time.Second)
	a.wantTitles("two,three")
	a.wantScreen("▸ ○  two", "33%")
	if a.animating {
		t.Error("the animation never stops")
	}
	if d, _ := store.New(dir).Load(); d.Stats(a.now).TodayDone != 1 {
		t.Error("the completion was not saved")
	}
	a.press("ctrl+z")
	a.wantTitles("one,two,three")
	a.wantScreen("▸ ○  one", "0 days")
	a.wait(time.Second).wantScreen("  0%")
}

func TestCompletingInQuickSuccession(t *testing.T) {
	a := open(t, t.TempDir()).press("a", "enter", "b", "enter", "c", "enter", "up", "up")
	a.press("space", "down", "space", "down").wait(6 * time.Second)
	a.wantTitles("c")
	a.press("space", "space").wait(time.Second) // changed my mind
	a.wantTitles("c")
	a.press("space").wait(6 * time.Second)
	a.wantTitles("")
	a.wantScreen("All done.", "1 day ")
}

func TestUndoEverything(t *testing.T) {
	a := open(t, t.TempDir())
	a.press("milk", "enter", "tab", " tomorrow", "enter")
	a.wantScreen("milk", "Tomorrow")
	a.press("ctrl+d")
	a.wantTitles("")
	a.press("ctrl+z")
	a.wantScreen("milk", "Tomorrow", "Restored")
	a.press("ctrl+z").wait(5 * time.Second)
	if a.rows[0].Due != nil {
		t.Error("undoing the edit kept the date")
	}
	a.press("ctrl+z")
	a.wantTitles("")
	a.press("ctrl+z").wantScreen("Nothing to undo")
}

func TestEdit(t *testing.T) {
	a := open(t, t.TempDir()).press("call mom tomorrow 5pm #family !", "enter", "tab")
	if got := a.input.Value(); got != "call mom tomorrow 5pm #family !" {
		t.Errorf("editing starts with %q", got)
	}
	a.press("ctrl+u", "call dad fri", "esc").wantTitles("call mom")
	a.press("tab", "ctrl+u", "enter").wantScreen("Give the task a name")
	a.press("call dad fri", "enter")
	a.wantTitles("call dad")
	a.wantScreen("Friday", "Saved")
	n := len(a.undo)
	if a.press("tab", "enter"); len(a.undo) != n {
		t.Error("an unchanged edit was recorded")
	}
}

func TestKeysBelongToTheTextWhileTyping(t *testing.T) {
	a := open(t, t.TempDir()).press("a", "enter")
	a.press("b ? / c", "ctrl+d", "enter")
	a.wantTitles("a,b ? / c")
}

func TestMenu(t *testing.T) {
	a := open(t, t.TempDir()).press("old", "enter", "space").wait(6 * time.Second)
	a.press("later 2026-07-30", "enter", "soon wed", "enter", "now today", "enter")
	a.press("/")
	for _, c := range commands {
		a.wantScreen("/" + c.name)
	}
	a.press("up").wantScreen("▸ /quit")
	a.press("xyz").wantScreen("No matching command")
	a.press("enter").wantScreen("No such command")
	a.press("esc")
	for cmd, want := range map[string]string{
		"/today": "now,old", "/week": "now,soon", "/all": "now,soon,later,old", "/done": "old",
		"/tod": "now,old", "/finished tasks": "now,soon,later,old",
	} {
		a.press(cmd, "enter").wantTitles(want)
		a.press("esc").wantTitles("now,soon,later")
	}
	a.press("/th", "tab")
	if a.input.Value() != "/theme" {
		t.Errorf("tab gave %q", a.input.Value())
	}
	a.press("esc", "/help", "enter").wantScreen("Writing tasks")
	a.press("esc", "?").wantScreen("Writing tasks")
	a.press("x").wantScreen("❯ x") // typing goes straight on
	a.press("esc", "/quit")
	if _, cmd := a.Update(tea.KeyPressMsg(special["enter"])); !quits(cmd) {
		t.Error("/quit does not quit")
	}
	if _, cmd := a.Update(tea.KeyPressMsg(special["ctrl+c"])); !quits(cmd) {
		t.Error("ctrl+c does not quit")
	}
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case tea.QuitMsg:
		return true
	case tea.BatchMsg:
		for _, c := range msg {
			if quits(c) {
				return true
			}
		}
	}
	return false
}

func TestListFromTheMiddleOfTyping(t *testing.T) {
	a := open(t, t.TempDir()).press("a", "enter", "b", "enter", "new task fri")
	a.press("up")
	a.wantScreen("❯ new task fri", "▸ ○  b", "enter done    tab edit    esc back")
	if a.View().Cursor != nil {
		t.Error("the text cursor is still in the bar")
	}
	a.press("up", "enter").wait(time.Second).wantScreen("▸ ✓  a", "enter not done", "Done · ctrl+z")
	a.press("tab", " edited", "enter").wantScreen("a edited", "❯ new task fri") // the draft survives
	a.press("esc").wantScreen("enter add")
	a.press("up", "!", "enter").wait(6 * time.Second) // typing returns to the bar
	a.wantTitles("b,new task fri!")                   // "a" was finished, so it left
}

func TestEnterChecksOffFromAnEmptyBar(t *testing.T) {
	dir := t.TempDir()
	open(t, dir).press("a", "enter")
	a := open(t, dir)
	a.wantScreen("enter done")
	a.press("enter").wait(time.Second).wantScreen("▸ ✓  a", "enter not done")
	if a.mode == modeEdit || a.input.Value() != "" {
		t.Error("enter opened the editor")
	}
}

func TestEnterTwiceDoesNotCompleteANewTask(t *testing.T) {
	a := open(t, t.TempDir()).press("a", "enter", "enter").wait(6 * time.Second)
	a.wantTitles("a")
	a.press("enter").wait(time.Second).wantScreen("▸ ✓  a")
	a.press("enter").wait(6 * time.Second).wantTitles("a") // and back
	a.press("enter").wait(6 * time.Second).wantTitles("")
	a.press("up", "enter", "b", "enter").wantTitles("b")
}

func TestFind(t *testing.T) {
	a := open(t, t.TempDir()).press("buy milk #shop", "enter", "buy bread #shop", "enter", "gym", "enter")
	a.press("/find", "enter", "shop mi").wantTitles("buy milk")
	a.press("esc").wantTitles("buy milk,buy bread,gym")
	a.press("/find buy", "down", "down")
	a.wantScreen("Results for “buy”", "▸ ○  buy bread", "enter done")
	a.press("enter").wait(6 * time.Second) // results include finished tasks
	a.wantTitles("buy milk,buy bread")
	a.press("esc", "esc").wantTitles("buy milk,gym")
	a.press("/find zzz").wantScreen("No matches")
}

func TestThemeIsPreviewedAndRemembered(t *testing.T) {
	dir := t.TempDir()
	a := open(t, dir).press("/theme", "enter", "down", "down")
	if themes[a.theme].name != "ice" {
		t.Error("no preview")
	}
	if a.press("esc"); themes[a.theme].name != "gold" {
		t.Error("esc kept the preview")
	}
	a.press("/theme", "enter", "down", "enter").wantScreen("Theme set to sage")
	if b := open(t, dir); themes[b.theme].name != "sage" {
		t.Error("the theme was forgotten")
	}
}

func TestLongListScrolls(t *testing.T) {
	a := open(t, t.TempDir())
	for i := range 40 {
		a.press(fmt.Sprintf("task%02d", i), "enter")
	}
	a.wantScreen("▸ ○  task39", "40 of 40")
	for range 45 {
		a.press("up")
	}
	a.wantScreen("▸ ○  task00", "1 of 40")
	a.press("end").wantScreen("▸ ○  task39")
	a.Update(tea.WindowSizeMsg{Width: 60, Height: 16})
	a.wantScreen("▸ ○  task39")
}

func TestUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	path := store.New(dir).Path()
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("{ broken")
	a := open(t, dir)
	a.wantScreen("can't be read", "r  try again")
	a.press("x", "enter", "space", "ctrl+z", "r").wantScreen("Still can't read it")
	if raw, _ := os.ReadFile(path); string(raw) != "{ broken" {
		t.Fatalf("the file became %q", raw)
	}
	write(`{"version":1,"tasks":[]}`)
	a.press("r", "fine", "enter").wantTitles("fine")

	// It can also break while the app is open.
	write("{ broken again")
	a.press("more", "enter").wantScreen("can't be read")
	a.press("n").wantScreen("Old file kept as tasks.unreadable-20260610-143000.json")
	a.press("ctrl+u", "fresh", "enter").wantTitles("fresh")
	if raw, _ := os.ReadFile(dir + "/tasks.unreadable-20260610-143000.json"); string(raw) != "{ broken again" {
		t.Errorf("the kept file is %q", raw)
	}
}

func TestTwoWindows(t *testing.T) {
	dir := t.TempDir()
	a, b := open(t, dir), open(t, dir)
	a.press("from a", "enter")
	b.press("from b", "enter").wantTitles("from a,from b")
	a.wait(time.Second).wantTitles("from a,from b")
	b.press("up", "ctrl+d").wantTitles("from b")
	a.press("up", "space").wantScreen("removed in another window")
	a.wantTitles("from b")
}

func TestMidnight(t *testing.T) {
	a := open(t, t.TempDir()).press("bill today", "enter", "gym", "enter", "space").wait(time.Second)
	a.wantScreen("50%", "1 day ")
	a.now = a.now.Add(24 * time.Hour)
	a.wait(time.Second).wantScreen("Yesterday", "–", "1 day ")
	a.now = a.now.Add(24 * time.Hour)
	a.wait(time.Second).wantScreen("0 days")
}

func TestNarrowWindowKeepsTheDots(t *testing.T) {
	a := open(t, t.TempDir()).press("milk tomorrow 5pm #shopping", "enter")
	a.Update(tea.WindowSizeMsg{Width: 46, Height: 16})
	a.wantScreen("Tomorrow 5pm   ●")
}

// Whatever the size, the screen has to fit exactly and never crash.
func TestEverySize(t *testing.T) {
	dir := t.TempDir()
	a := open(t, dir)
	for i := range 12 {
		a.press(fmt.Sprintf("a rather long task name 日本語 🎉 number %d fri 5pm #tag%d !", i, i), "enter")
	}
	broken := t.TempDir()
	if err := os.WriteFile(broken+"/tasks.json", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	screens := map[string]*app{
		"list": a, "empty": open(t, t.TempDir()), "broken": open(t, broken),
		"menu": open(t, dir).press("/"), "theme": open(t, dir).press("/theme", "enter"),
		"help": open(t, dir).press("?"), "edit": open(t, dir).press("tab"),
		"find":   open(t, dir).press("/find 日本", "enter"),
		"draft":  open(t, dir).press("a draft", "up"),
		"typing": open(t, dir).press("a very long new task that goes on and on 日本語 until the edge tomorrow 5pm #home !"),
	}
	for name, s := range screens {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for w := 1; w <= 130; w++ {
				for h := 1; h <= 40; h++ {
					s.Update(tea.WindowSizeMsg{Width: w, Height: h})
					v := s.View()
					lines := strings.Split(v.Content, "\n")
					if len(lines) > h {
						t.Fatalf("%dx%d has %d lines", w, h, len(lines))
					}
					for _, l := range lines {
						if n := ansi.StringWidth(l); n > w {
							t.Fatalf("%dx%d is %d wide:\n%s", w, h, n, s.screen())
						}
					}
					if c := v.Cursor; c != nil && (c.X >= w || c.Y >= h) {
						t.Fatalf("%dx%d has its cursor at %v", w, h, c.Position)
					}
				}
			}
		})
	}
}

func TestColorsForEveryTerminal(t *testing.T) {
	a := open(t, t.TempDir()).press("a", "enter")
	for _, p := range []colorprofile.Profile{
		colorprofile.Unknown, colorprofile.NoTTY, colorprofile.ASCII, colorprofile.ANSI, colorprofile.ANSI256, colorprofile.TrueColor,
	} {
		for i := range themes {
			for _, dark := range []bool{true, false} {
				a.theme, a.dark, a.profile = i, dark, p
				a.applyTheme()
				a.wantScreen("▸ ○  a")
			}
		}
	}
}

func TestConfirmation(t *testing.T) {
	now := time.Date(2026, 6, 10, 14, 30, 0, 0, time.Local)
	got := ansi.Strip(Confirmation(parse.Text("milk tomorrow #shop !", now), now))
	if got != "✓ Added  milk  Tomorrow  #shop  urgent" {
		t.Errorf("got %q", got)
	}
}
