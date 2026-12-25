package task

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Version is the data format this build reads and writes.
const Version = 1

// ErrGone means the task was removed in the meantime, e.g. in another window.
var ErrGone = errors.New("that task no longer exists")

// Data is everything that is saved to disk.
type Data struct {
	Version int    `json:"version"`
	Tasks   []Task `json:"tasks"`
	// History counts completions per day for finished tasks that were deleted,
	// so tidying up never breaks a streak.
	History map[string]int `json:"history,omitempty"`
}

// Change records one edit so it can be undone. A nil Before means the task was
// added; a nil After means it was deleted.
type Change struct {
	Before, After *Task
}

// Validate checks that the data is complete enough to be trusted.
func (d Data) Validate() error {
	if d.Version != Version {
		return fmt.Errorf("unknown data version %d (this app understands version %d)", d.Version, Version)
	}
	seen := make(map[string]bool, len(d.Tasks))
	for i, t := range d.Tasks {
		if t.ID == "" || t.Title == "" {
			return fmt.Errorf("task %d has no id or title", i+1)
		}
		if seen[t.ID] {
			return fmt.Errorf("task id %q appears twice", t.ID)
		}
		seen[t.ID] = true
		if t.Due != nil {
			if err := t.Due.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *Data) index(id string) int {
	return slices.IndexFunc(d.Tasks, func(t Task) bool { return t.ID == id })
}

// Find returns a copy of the task with the given id.
func (d *Data) Find(id string) (Task, bool) {
	if i := d.index(id); i >= 0 {
		return d.Tasks[i].Clone(), true
	}
	return Task{}, false
}

// Add appends a new task.
func (d *Data) Add(t Task) Change {
	d.Tasks = append(d.Tasks, t.Clone())
	return Change{After: ptr(t)}
}

// Toggle flips a task between open and done.
func (d *Data) Toggle(id string, now time.Time) (Change, error) {
	return d.Modify(id, func(t *Task) {
		if t.Done() {
			t.DoneAt = nil
		} else {
			t.DoneAt = &now
		}
	})
}

// Modify applies fn to a task.
func (d *Data) Modify(id string, fn func(*Task)) (Change, error) {
	i := d.index(id)
	if i < 0 {
		return Change{}, ErrGone
	}
	before := ptr(d.Tasks[i])
	fn(&d.Tasks[i])
	return Change{Before: before, After: ptr(d.Tasks[i])}, nil
}

// Delete removes a task. If it was done, its completion stays in History.
func (d *Data) Delete(id string) (Change, error) {
	i := d.index(id)
	if i < 0 {
		return Change{}, ErrGone
	}
	before := ptr(d.Tasks[i])
	d.Tasks = slices.Delete(d.Tasks, i, i+1)
	d.bump(before.DoneDay(), 1)
	return Change{Before: before}, nil
}

// Revert undoes a change without touching any other task.
func (d *Data) Revert(c Change) error {
	switch {
	case c.Before == nil && c.After != nil: // undo add
		_, err := d.Delete(c.After.ID)
		return err
	case c.After == nil && c.Before != nil: // undo delete
		if d.index(c.Before.ID) >= 0 {
			return nil
		}
		d.Tasks = append(d.Tasks, c.Before.Clone())
		d.bump(c.Before.DoneDay(), -1)
		return nil
	case c.Before != nil: // undo edit or toggle
		_, err := d.Modify(c.Before.ID, func(t *Task) { *t = c.Before.Clone() })
		return err
	}
	return nil
}

func (d *Data) bump(day string, n int) {
	if day == "" {
		return
	}
	if d.History == nil {
		d.History = map[string]int{}
	}
	d.History[day] += n
	if d.History[day] <= 0 {
		delete(d.History, day)
	}
}

func ptr(t Task) *Task {
	c := t.Clone()
	return &c
}
