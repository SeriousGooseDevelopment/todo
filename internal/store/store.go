// Package store keeps the tasks on disk. Writes are atomic, and a file that
// cannot be read is never overwritten.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/SeriousGooseDevelopment/todo/internal/task"
)

// UnreadableError means the file exists but could not be understood. Nothing
// is written while this is the case.
type UnreadableError struct {
	Path string
	Err  error
}

func (e *UnreadableError) Error() string { return fmt.Sprintf("can't read %s: %v", e.Path, e.Err) }
func (e *UnreadableError) Unwrap() error { return e.Err }

// tempPrefix marks files that are still being written.
const tempPrefix = ".saving-"

// Store reads and writes one data directory.
type Store struct{ dir string }

// DefaultDir is ~/Library/Application Support/todo, unless TODO_DIR is set.
func DefaultDir() (string, error) {
	if dir := os.Getenv("TODO_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", "todo"), nil
}

// New returns a store for dir. Nothing is created until the first save.
func New(dir string) *Store { return &Store{dir: dir} }

// Path is the location of the task file.
func (s *Store) Path() string { return filepath.Join(s.dir, "tasks.json") }

func (s *Store) settingsPath() string { return filepath.Join(s.dir, "settings.json") }

// Load reads the tasks. A missing file is an empty list, not an error.
func (s *Store) Load() (task.Data, error) {
	empty := task.Data{Version: task.Version}
	raw, err := os.ReadFile(s.Path())
	if errors.Is(err, fs.ErrNotExist) {
		// A dangling symlink also reports "not exist". Do not replace it.
		if _, lerr := os.Lstat(s.Path()); lerr == nil {
			return empty, &UnreadableError{s.Path(), err}
		}
		return empty, nil
	}
	if err != nil {
		return empty, &UnreadableError{s.Path(), err}
	}
	var d task.Data
	dec := json.NewDecoder(bytes.NewReader(raw))
	// Unknown fields would be lost on the next save, so refuse them instead.
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return empty, &UnreadableError{s.Path(), err}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return empty, &UnreadableError{s.Path(), errors.New("unexpected content after the end of the data")}
	}
	if err := d.Validate(); err != nil {
		return empty, &UnreadableError{s.Path(), err}
	}
	return d, nil
}

// Update reads the latest tasks, applies fn and saves the result, all under a
// lock so several windows can be used at once. If fn fails, nothing is saved.
func (s *Store) Update(fn func(*task.Data) error) (task.Data, error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return task.Data{}, err
	}
	unlock, err := s.lock()
	if err != nil {
		return task.Data{}, err
	}
	defer unlock()
	s.sweep()
	d, err := s.Load()
	if err != nil {
		return task.Data{}, err
	}
	if err := fn(&d); err != nil {
		return task.Data{}, err
	}
	if d.Tasks == nil {
		d.Tasks = []task.Task{}
	}
	return d, writeJSON(s.Path(), d)
}

// SetAside renames an unreadable file so a fresh one can be started. The old
// file is kept, and its new path is returned.
func (s *Store) SetAside(now time.Time) (string, error) {
	base := filepath.Join(s.dir, "tasks.unreadable-"+now.Format("20060102-150405"))
	dst := base + ".json"
	for i := 2; ; i++ {
		if _, err := os.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
			break
		}
		dst = fmt.Sprintf("%s-%d.json", base, i)
	}
	return dst, os.Rename(s.Path(), dst)
}

// Stamp identifies the current contents of the file, to notice outside edits.
func (s *Store) Stamp() string {
	fi, err := os.Stat(s.Path())
	if err != nil {
		return ""
	}
	var ino uint64
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		ino = st.Ino
	}
	return fmt.Sprint(ino, fi.Size(), fi.ModTime().UnixNano())
}

// Settings are preferences. They live in their own file, apart from the tasks.
type Settings struct {
	Theme string `json:"theme,omitempty"`
}

// LoadSettings returns the preferences, or defaults if there are none.
func (s *Store) LoadSettings() Settings {
	var v Settings
	if raw, err := os.ReadFile(s.settingsPath()); err == nil {
		_ = json.Unmarshal(raw, &v)
	}
	return v
}

// SaveSettings stores the preferences.
func (s *Store) SaveSettings(v Settings) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	return writeJSON(s.settingsPath(), v)
}

// sweep removes half-written files left by a crash. It needs the lock: while
// that is held, nobody else can be in the middle of a save.
func (s *Store) sweep() {
	entries, _ := os.ReadDir(s.dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempPrefix) {
			_ = os.Remove(filepath.Join(s.dir, e.Name()))
		}
	}
}

func (s *Store) lock() (func(), error) {
	f, err := os.OpenFile(filepath.Join(s.dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { f.Close() }, nil // closing releases the lock
		}
		retry := errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR)
		if !retry || time.Now().After(deadline) {
			f.Close()
			return nil, fmt.Errorf("another todo window is busy saving: %w", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// writeJSON replaces path in one step: the new contents are fully on disk
// before they take the old file's place, so a crash leaves one or the other.
func writeJSON(path string, v any) (err error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	// If the file is a symlink, replace what it points to, not the link.
	if real, lerr := filepath.EvalSymlinks(path); lerr == nil {
		path = real
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), tempPrefix+"*") // mode 0600
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(append(raw, '\n')); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	// Make the rename itself durable. The data is already safe if this fails.
	if dir, derr := os.Open(filepath.Dir(path)); derr == nil {
		_ = dir.Sync()
		dir.Close()
	}
	return nil
}
