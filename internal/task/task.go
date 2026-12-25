// Package task holds the to-do model: tasks, ordering and statistics.
package task

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"
)

// DateLayout is how calendar days are written everywhere in the data.
const DateLayout = "2006-01-02"

// TimeLayout is how a time of day is written in the data.
const TimeLayout = "15:04"

// Due is a wall-clock deadline. It has no time zone on purpose: "Friday 5pm"
// stays Friday 5pm when you travel.
type Due struct {
	Date string `json:"date"`
	Time string `json:"time,omitempty"`
}

// Validate reports whether the date and time are well formed.
func (d Due) Validate() error {
	if _, err := time.Parse(DateLayout, d.Date); err != nil {
		return fmt.Errorf("bad due date %q", d.Date)
	}
	if d.Time != "" {
		if _, err := time.Parse(TimeLayout, d.Time); err != nil {
			return fmt.Errorf("bad due time %q", d.Time)
		}
	}
	return nil
}

// Overdue reports whether the deadline has passed. A day without a time only
// becomes overdue once that day is over.
func (d Due) Overdue(now time.Time) bool {
	today := Day(now)
	if d.Date != today {
		return d.Date < today
	}
	return d.Time != "" && d.Time < now.Format(TimeLayout)
}

// Label describes the deadline relative to now, e.g. "Tomorrow 5pm".
func (d Due) Label(now time.Time) string {
	day, err := time.Parse(DateLayout, d.Date)
	if err != nil {
		return d.Date
	}
	today, _ := time.Parse(DateLayout, Day(now))
	var s string
	switch diff := int(day.Sub(today).Hours() / 24); {
	case diff == 0:
		s = "Today"
	case diff == 1:
		s = "Tomorrow"
	case diff == -1:
		s = "Yesterday"
	case diff > 1 && diff < 7:
		s = day.Format("Monday")
	case day.Year() == today.Year() || diff > 0 && diff < 180:
		s = day.Format("Jan 2")
	default:
		s = day.Format("Jan 2, 2006")
	}
	if d.Time != "" {
		s += " " + ClockLabel(d.Time)
	}
	return s
}

// ClockLabel turns "17:00" into "5pm" and "17:30" into "5:30pm".
func ClockLabel(hhmm string) string {
	t, err := time.Parse(TimeLayout, hhmm)
	if err != nil {
		return hhmm
	}
	if t.Minute() == 0 {
		return t.Format("3pm")
	}
	return t.Format("3:04pm")
}

// Task is a single to-do item.
type Task struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Tags      []string   `json:"tags,omitempty"`
	Urgent    bool       `json:"urgent,omitempty"`
	Due       *Due       `json:"due,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	DoneAt    *time.Time `json:"done_at,omitempty"`
}

// Done reports whether the task is completed.
func (t Task) Done() bool { return t.DoneAt != nil }

// DoneDay is the local calendar day the task was completed on, or "".
func (t Task) DoneDay() string {
	if t.DoneAt == nil {
		return ""
	}
	return Day(*t.DoneAt)
}

// Overdue reports whether an open task is past its deadline.
func (t Task) Overdue(now time.Time) bool {
	return !t.Done() && t.Due != nil && t.Due.Overdue(now)
}

// Matches reports whether every word of the query appears in the task.
func (t Task) Matches(query string) bool {
	hay := strings.ToLower(t.Title)
	for _, tag := range t.Tags {
		hay += " #" + strings.ToLower(tag)
	}
	if t.Urgent {
		hay += " ! urgent"
	}
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// Clone returns a copy that shares no memory with t.
func (t Task) Clone() Task {
	t.Tags = slices.Clone(t.Tags)
	if t.Due != nil {
		d := *t.Due
		t.Due = &d
	}
	if t.DoneAt != nil {
		d := *t.DoneAt
		t.DoneAt = &d
	}
	return t
}

// Day returns the calendar day of t in t's own time zone.
func Day(t time.Time) string { return t.Format(DateLayout) }

// AddDays moves a calendar day by n days. It is immune to daylight saving.
func AddDays(day string, n int) string {
	t, err := time.Parse(DateLayout, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, n).Format(DateLayout)
}

// NewID returns a random task identifier.
func NewID() string {
	var b [8]byte
	_, _ = rand.Read(b[:]) // never fails on macOS
	return hex.EncodeToString(b[:])
}

// Sort orders tasks for display: open before done; then overdue, urgent, due
// date and age. Finished tasks are listed most recent first.
func Sort(ts []Task, now time.Time) {
	slices.SortStableFunc(ts, func(a, b Task) int {
		if a.Done() != b.Done() {
			return boolFirst(!a.Done(), !b.Done())
		}
		if a.Done() {
			return b.DoneAt.Compare(*a.DoneAt)
		}
		if c := boolFirst(a.Overdue(now), b.Overdue(now)); c != 0 {
			return c
		}
		if c := boolFirst(a.Urgent, b.Urgent); c != 0 {
			return c
		}
		if c := strings.Compare(dueKey(a), dueKey(b)); c != 0 {
			return c
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
}

func boolFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}

// dueKey sorts timed tasks before all-day ones on the same day, and tasks
// without a deadline last.
func dueKey(t Task) string {
	if t.Due == nil {
		return "~"
	}
	if t.Due.Time == "" {
		return t.Due.Date + " ~"
	}
	return t.Due.Date + " " + t.Due.Time
}
