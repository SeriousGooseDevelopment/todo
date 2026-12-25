// Command todo is a calm to-do list for the terminal.
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"

	"github.com/SeriousGooseDevelopment/todo/internal/parse"
	"github.com/SeriousGooseDevelopment/todo/internal/store"
	"github.com/SeriousGooseDevelopment/todo/internal/task"
	"github.com/SeriousGooseDevelopment/todo/internal/ui"
)

const usage = `todo - a calm to-do list for your terminal

  todo                          open the app
  todo buy milk tomorrow        add a task without opening it
  todo call mom fri 5pm '#family' '!'

  --help      show this
  --version   show the version

Tasks are stored in ~/Library/Application Support/todo.
Set TODO_DIR to use another folder.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "todo:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	literal := len(args) > 0 && args[0] == "--"
	if literal {
		args = args[1:]
	} else if len(args) > 0 && strings.HasPrefix(args[0], "-") && len(args[0]) > 1 {
		switch args[0] {
		case "-h", "--help":
			fmt.Print(usage)
			return nil
		case "-v", "--version":
			fmt.Println("todo", version())
			return nil
		}
		return fmt.Errorf("unknown option %s (see todo --help)", args[0])
	}
	if len(args) == 1 && args[0] == "help" && !literal {
		fmt.Print(usage)
		return nil
	}

	dir, err := store.DefaultDir()
	if err != nil {
		return err
	}
	s := store.New(dir)
	if len(args) > 0 {
		return add(s, strings.Join(args, " "), time.Now())
	}
	if !term.IsTerminal(os.Stdout.Fd()) {
		return errors.New("the app needs a terminal window; to add a task, run: todo buy milk")
	}
	_, err = tea.NewProgram(ui.New(s)).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return nil
	}
	return err
}

func add(s *store.Store, text string, now time.Time) error {
	r := parse.Text(text, now)
	if r.Title == "" {
		return errors.New("the task needs a name")
	}
	if _, err := s.Update(func(d *task.Data) error {
		d.Add(r.Task(now))
		return nil
	}); err != nil {
		return err
	}
	_, err := lipgloss.Println(ui.Confirmation(r, now)) // drops colors if needed
	return err
}

// release is set to the version number when building a release.
var release string

func version() string {
	if release != "" {
		return release
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
