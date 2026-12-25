package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SeriousGooseDevelopment/todo/internal/task"
)

func add(title string) func(*task.Data) error {
	return func(d *task.Data) error {
		d.Add(task.Task{ID: task.NewID(), Title: title, CreatedAt: time.Now()})
		return nil
	}
}

func TestSaveAndLoad(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "new", "todo"))
	if d, err := s.Load(); err != nil || len(d.Tasks) != 0 {
		t.Fatalf("a missing file gave %v, %v", d, err)
	}
	if _, err := os.Stat(filepath.Dir(s.Path())); err == nil {
		t.Error("loading alone created the folder")
	}
	at := time.Now().Round(0)
	want := task.Task{
		ID: "1", Title: "naïve café 🎉 <b>&", Tags: []string{"home"}, Urgent: true,
		Due: &task.Due{Date: "2026-06-10", Time: "17:00"}, CreatedAt: at, DoneAt: &at,
	}
	if _, err := s.Update(func(d *task.Data) error { d.Add(want); return nil }); err != nil {
		t.Fatal(err)
	}
	d, err := s.Load()
	if err != nil || len(d.Tasks) != 1 {
		t.Fatal(d, err)
	}
	got := d.Tasks[0]
	if !got.CreatedAt.Equal(at) || !got.DoneAt.Equal(at) || got.DoneDay() != want.DoneDay() {
		t.Errorf("times changed: %v", got)
	}
	got.CreatedAt, got.DoneAt = want.CreatedAt, want.DoneAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if fi, _ := os.Stat(s.Path()); fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode is %v", fi.Mode())
	}
}

// A file that can't be understood has to survive everything byte for byte.
func TestUnreadableFileIsNeverOverwritten(t *testing.T) {
	for name, content := range map[string]string{
		"empty":         "",
		"cut off":       `{"version":1,"tasks":[{"id":"1","ti`,
		"not json":      "my notes",
		"null":          "null",
		"wrong shape":   `{"version":1,"tasks":"x"}`,
		"newer version": `{"version":2,"tasks":[]}`,
		"no version":    `{"tasks":[]}`,
		"unknown field": `{"version":1,"tasks":[],"projects":["a"]}`,
		"trailing data": `{"version":1,"tasks":[]} {"version":1}`,
		"no title":      `{"version":1,"tasks":[{"id":"1","title":"","created_at":"2026-06-10T14:30:00Z"}]}`,
		"same id twice": `{"version":1,"tasks":[{"id":"1","title":"a","created_at":"2026-06-10T14:30:00Z"},{"id":"1","title":"b","created_at":"2026-06-10T14:30:00Z"}]}`,
		"bad due date":  `{"version":1,"tasks":[{"id":"1","title":"a","due":{"date":"soon"},"created_at":"2026-06-10T14:30:00Z"}]}`,
	} {
		s := New(t.TempDir())
		if err := os.WriteFile(s.Path(), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var unreadable *UnreadableError
		if _, err := s.Load(); !errors.As(err, &unreadable) {
			t.Errorf("%s: load gave %v", name, err)
		}
		if _, err := s.Update(add("x")); !errors.As(err, &unreadable) {
			t.Errorf("%s: update gave %v", name, err)
		}
		if raw, _ := os.ReadFile(s.Path()); string(raw) != content {
			t.Errorf("%s: the file was changed to %q", name, raw)
		}

		now := time.Now()
		first, err := s.SetAside(now)
		if err != nil {
			t.Fatal(err)
		}
		if raw, _ := os.ReadFile(first); string(raw) != content {
			t.Errorf("%s: the kept copy is %q", name, raw)
		}
		if _, err := s.Update(add("x")); err != nil {
			t.Errorf("%s: can't start fresh: %v", name, err)
		}
		if second, err := s.SetAside(now); err != nil || second == first {
			t.Errorf("%s: a second copy went to %s, %v", name, second, err)
		}
	}
}

func TestNoPermission(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.Update(add("a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.Path(), 0); err != nil {
		t.Fatal(err)
	}
	var unreadable *UnreadableError
	if _, err := s.Update(add("b")); !errors.As(err, &unreadable) {
		t.Errorf("got %v", err)
	}
}

// If saving fails half way, the old file stays and no debris is left behind.
func TestFailedSaveKeepsTheOldFile(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.Update(add("a")); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(s.Path())

	if _, err := s.Update(func(d *task.Data) error { _ = add("b")(d); return errors.New("no") }); err == nil {
		t.Error("the error got lost")
	}
	dir := filepath.Dir(s.Path())
	if err := os.Chmod(dir, 0o500); err != nil { // no new files, like a full disk
		t.Fatal(err)
	}
	_, err := s.Update(add("c"))
	_ = os.Chmod(dir, 0o700)
	if err == nil {
		t.Error("saving into a read-only folder worked")
	}
	if err := writeJSON(s.Path(), func() {}); err == nil {
		t.Error("saved something that isn't data")
	}
	if after, _ := os.ReadFile(s.Path()); string(after) != string(before) {
		t.Errorf("the file was changed to %s", after)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".saving-*")); len(left) > 0 {
		t.Errorf("left behind %v", left)
	}
}

func TestLeftoversOfACrashAreRemoved(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.Update(add("a")); err != nil {
		t.Fatal(err)
	}
	half := filepath.Join(filepath.Dir(s.Path()), ".saving-123")
	if err := os.WriteFile(half, []byte(`{"vers`), 0o600); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Update(add("b")); err != nil || len(d.Tasks) != 2 {
		t.Errorf("got %v, %v", d, err)
	}
	if _, err := os.Stat(half); err == nil {
		t.Error("the leftover is still there")
	}
}

func TestManyWritersLoseNothing(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 5 {
				if _, err := New(dir).Update(add("x")); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if d, err := New(dir).Load(); err != nil || len(d.Tasks) != 40 {
		t.Errorf("%d tasks, %v", len(d.Tasks), err)
	}
}

func TestSymlinkIsKept(t *testing.T) {
	dir, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "real.json")
	s := New(dir)
	if err := os.Symlink(elsewhere, s.Path()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(add("a")); err == nil {
		t.Error("replaced a link whose target is missing")
	}
	if err := os.WriteFile(elsewhere, []byte(`{"version":1,"tasks":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(add("a")); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(elsewhere); !strings.Contains(string(raw), `"title": "a"`) {
		t.Errorf("the target holds %s", raw)
	}
	if fi, _ := os.Lstat(s.Path()); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
}

func TestStampNoticesEveryChange(t *testing.T) {
	s := New(t.TempDir())
	seen := map[string]bool{s.Stamp(): true}
	for range 5 {
		if _, err := s.Update(add("a")); err != nil {
			t.Fatal(err)
		}
		if seen[s.Stamp()] {
			t.Error("the stamp did not change")
		}
		seen[s.Stamp()] = true
	}
}

func TestSettings(t *testing.T) {
	s := New(t.TempDir())
	if err := s.SaveSettings(Settings{Theme: "sage"}); err != nil {
		t.Fatal(err)
	}
	if got := s.LoadSettings(); got.Theme != "sage" {
		t.Errorf("got %+v", got)
	}
}

func TestDefaultDir(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	t.Setenv("TODO_DIR", "")
	if dir, err := DefaultDir(); err != nil || dir != "/Users/someone/Library/Application Support/todo" {
		t.Errorf("got %q, %v", dir, err)
	}
	t.Setenv("TODO_DIR", "/tmp/x")
	if dir, _ := DefaultDir(); dir != "/tmp/x" {
		t.Errorf("got %q", dir)
	}
}
