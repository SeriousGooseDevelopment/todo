# Contributing

Thanks for helping to make todo better.

## Ideas and bugs

Open an [issue](https://github.com/SeriousGooseDevelopment/todo/issues/new/choose).
For anything larger than a small fix, please do that before writing code, so we
can agree on the direction. todo aims to stay small and calm, so not every good
idea will fit.

## Code

You need macOS and Go 1.26 or newer.

```sh
git clone https://github.com/SeriousGooseDevelopment/todo.git
cd todo
TODO_DIR=$(mktemp -d) go run .   # never touches your own tasks
go test ./...
```

| Folder | What it does |
| --- | --- |
| `internal/task` | tasks, sorting, streaks and undoable changes |
| `internal/parse` | turns text into a task, and back for editing |
| `internal/store` | reads and saves the data file |
| `internal/ui` | the interface, built on [Bubble Tea](https://github.com/charmbracelet/bubbletea) |

Before opening a pull request:

- Run `gofmt -w .`, `go vet ./...` and `go test ./...`.
- Add a test for what you changed.
- Add a line to `CHANGELOG.md` under `## [Unreleased]` if people will notice the change.
- Keep one topic per pull request.

Changes to the data format need special care: older files must keep working, and
a file that can't be read must never be overwritten.

## Releasing

For maintainers. Rename the `Unreleased` section in `CHANGELOG.md` to the new
version, commit, push, then run:

```sh
scripts/release.sh 0.2.0
```

This runs the tests, builds the universal binary, updates the Homebrew formula,
tags the commit and publishes the release.
