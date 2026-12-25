package task

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 6, 10, 14, 30, 0, 0, time.Local)

func finished(id string, daysAgo int) Task {
	at := now.AddDate(0, 0, -daysAgo)
	return Task{ID: id, Title: id, DoneAt: &at}
}

func TestStreak(t *testing.T) {
	for _, c := range []struct {
		name    string
		days    []int // days ago with a completion
		history map[string]int
		want    int
	}{
		{"nothing yet", nil, nil, 0},
		{"only today", []int{0}, nil, 1},
		{"today not finished yet", []int{1, 2, 3}, nil, 3},
		{"several on one day", []int{0, 0, 1, 1}, nil, 2},
		{"a gap ends it", []int{0, 1, 3, 4}, nil, 2},
		{"missed yesterday", []int{2, 3}, nil, 0},
		{"deleted tasks still count", []int{0, 2}, map[string]int{"2026-06-09": 1}, 3},
	} {
		d := Data{History: c.history}
		for _, ago := range c.days {
			d.Tasks = append(d.Tasks, finished(NewID(), ago))
		}
		if got := d.Stats(now).Streak; got != c.want {
			t.Errorf("%s: streak %d, want %d", c.name, got, c.want)
		}
	}
}

func TestStreakAcrossDaylightSavingAndMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Skip(err)
	}
	at := func(day, hour, min int) *time.Time { // clocks change on March 8, 2026
		v := time.Date(2026, 3, day, hour, min, 0, 0, loc)
		return &v
	}
	d := Data{Tasks: []Task{{DoneAt: at(7, 23, 59)}, {DoneAt: at(8, 23, 59)}, {DoneAt: at(9, 0, 1)}}}
	if got := d.Stats(*at(9, 0, 2)).Streak; got != 3 {
		t.Errorf("streak %d, want 3", got)
	}
}

func TestTodayAndWeek(t *testing.T) {
	d := Data{Tasks: []Task{
		{ID: "a", Due: &Due{Date: "2026-06-10"}},
		{ID: "b", Due: &Due{Date: "2026-06-10", Time: "09:00"}},
		{ID: "c", Due: &Due{Date: "2026-06-09"}}, // overdue, not today's
		{ID: "d", Due: &Due{Date: "2026-06-11"}},
		finished("e", 0), finished("f", 0), finished("g", 1), finished("h", 6), finished("i", 7),
	}}
	s := d.Stats(now)
	if s.TodayDone != 2 || s.TodayTotal != 4 || s.TodayPercent() != 0.5 {
		t.Errorf("today is %d of %d", s.TodayDone, s.TodayTotal)
	}
	if want := [7]int{1, 0, 0, 0, 0, 1, 2}; s.Week != want {
		t.Errorf("week is %v, want %v", s.Week, want)
	}
	if p := (Stats{}).TodayPercent(); p != 0 {
		t.Errorf("an empty day is %v", p)
	}
}

func TestTodayCountsTasksAddedToday(t *testing.T) {
	yesterday := now.AddDate(0, 0, -1)
	d := Data{Tasks: []Task{
		{ID: "a", CreatedAt: now}, {ID: "b", CreatedAt: now}, {ID: "c", CreatedAt: now},
		{ID: "due later", CreatedAt: now, Due: &Due{Date: "2026-07-01"}},
		{ID: "older", CreatedAt: yesterday},
	}}
	check := func(done, total int) {
		t.Helper()
		if s := d.Stats(now); s.TodayDone != done || s.TodayTotal != total {
			t.Errorf("today is %d of %d, want %d of %d", s.TodayDone, s.TodayTotal, done, total)
		}
	}
	check(0, 4)
	_, _ = d.Toggle("a", now)
	check(1, 4)
	_, _ = d.Toggle("older", now) // finishing an older task counts as well
	check(2, 5)
	_, _ = d.Delete("b")
	check(2, 4)
}

func TestSort(t *testing.T) {
	due := func(date, clock string) *Due { return &Due{Date: date, Time: clock} }
	old := now.Add(-time.Hour)
	ts := []Task{
		finished("done-earlier", 1), finished("done", 0),
		{ID: "someday", CreatedAt: now}, {ID: "someday-older", CreatedAt: old},
		{ID: "tomorrow", Due: due("2026-06-11", "")},
		{ID: "tomorrow-9am", Due: due("2026-06-11", "09:00")},
		{ID: "today", Due: due("2026-06-10", "")},
		{ID: "urgent", Urgent: true},
		{ID: "urgent-friday", Urgent: true, Due: due("2026-06-12", "")},
		{ID: "late", Due: due("2026-06-10", "14:00")},
		{ID: "very-late", Due: due("2026-06-01", "")},
		{ID: "late-urgent", Urgent: true, Due: due("2026-06-09", "")},
	}
	Sort(ts, now)
	var got []string
	for _, v := range ts {
		got = append(got, v.ID)
	}
	want := "late-urgent very-late late urgent-friday urgent today tomorrow-9am tomorrow someday-older someday done done-earlier"
	if s := strings.Join(got, " "); s != want {
		t.Errorf("order\n got %s\nwant %s", s, want)
	}
}

func TestDueLabelNearNewYear(t *testing.T) {
	if got := (Due{Date: "2027-01-03"}).Label(time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)); got != "Jan 3" {
		t.Errorf("got %q", got)
	}
}

func TestDueLabel(t *testing.T) {
	for want, d := range map[string]Due{
		"Today":            {Date: "2026-06-10"},
		"Tomorrow 5pm":     {Date: "2026-06-11", Time: "17:00"},
		"Yesterday 9:05am": {Date: "2026-06-09", Time: "09:05"},
		"Tuesday":          {Date: "2026-06-16"},
		"Jun 17":           {Date: "2026-06-17"},
		"Jan 2, 2027":      {Date: "2027-01-02"},
		"Dec 31, 2025":     {Date: "2025-12-31"},
	} {
		if got := d.Label(now); got != want {
			t.Errorf("%v is %q, want %q", d, got, want)
		}
	}
}

// Every kind of change must be reversible and leave other tasks alone.
func TestRevert(t *testing.T) {
	start := func() Data {
		return Data{Version: Version, Tasks: []Task{
			{ID: "open", Title: "open", Tags: []string{"x"}, Due: &Due{Date: "2026-06-10"}},
			finished("done", 1),
		}}
	}
	for name, change := range map[string]func(*Data) (Change, error){
		"add":         func(d *Data) (Change, error) { return d.Add(Task{ID: "new", Title: "new"}), nil },
		"complete":    func(d *Data) (Change, error) { return d.Toggle("open", now) },
		"reopen":      func(d *Data) (Change, error) { return d.Toggle("done", now) },
		"delete":      func(d *Data) (Change, error) { return d.Delete("open") },
		"delete done": func(d *Data) (Change, error) { return d.Delete("done") },
		"edit": func(d *Data) (Change, error) {
			return d.Modify("open", func(t *Task) { t.Title, t.Tags[0], t.Due.Date = "changed", "y", "2027-01-01" })
		},
	} {
		d := start()
		streak := d.Stats(now).Streak
		c, err := change(&d)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if reflect.DeepEqual(d.Tasks, start().Tasks) {
			t.Errorf("%s changed nothing", name)
		}
		if err := d.Revert(c); err != nil {
			t.Fatalf("undo %s: %v", name, err)
		}
		Sort(d.Tasks, now)
		if !reflect.DeepEqual(d.Tasks, start().Tasks) || len(d.History) != 0 || d.Stats(now).Streak != streak {
			t.Errorf("undo %s left %+v %v", name, d.Tasks, d.History)
		}
	}
}

func TestDeletingAFinishedTaskKeepsTheStreak(t *testing.T) {
	d := Data{Tasks: []Task{finished("a", 0), finished("b", 1)}}
	if _, err := d.Delete("b"); err != nil {
		t.Fatal(err)
	}
	if got := d.Stats(now).Streak; got != 2 {
		t.Errorf("streak %d, want 2", got)
	}
}

func TestMissingTask(t *testing.T) {
	var d Data
	if _, err := d.Toggle("nope", now); err != ErrGone {
		t.Errorf("got %v", err)
	}
	if _, err := d.Delete("nope"); err != ErrGone {
		t.Errorf("got %v", err)
	}
}
