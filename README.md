# todo

A calm, fast to-do list for your macOS terminal.

```
╭─ Today ─────────────╮╭─ Streak ────────────────────╮
│ ▰▰▰▰▰▰▱▱▱▱   60%    ││ 12 days      ▁▃▂▅▄▆█        │
╰─────────────────────╯╰─────────────────────────────╯
╭─ Up next ──────────────────────────────────────────╮
│ ▸ ○  Ship v1.0                           ● urgent  │
│   ○  Gym                                 ● health  │
╰────────────────────────────────────────────────────╯
╭────────────────────────────────────────────────────╮
│ ❯ Type a task or command…                          │
╰────────────────────────────────────────────────────╯
  ↑↓ move    space done    / menu    ? help
```

## Install

You need [Homebrew](https://brew.sh) and Go 1.26 or newer (`brew install go`).

```sh
git clone https://github.com/SeriousGooseDevelopment/todo.git
cd todo
mkdir -p ~/.local/bin
go build -o ~/.local/bin/todo .
```

If `todo` is not found in a new window, add the folder to your path:

```sh
echo 'export PATH="$PATH:$HOME/.local/bin"' >> ~/.zshrc
```

To update, run `git pull` and the `go build` line again.

## Use

Type a task and press enter. A preview shows how it will be read:

| You type | You get |
| --- | --- |
| `call mom tomorrow 5pm #family !` | tomorrow at 5pm, tagged family, urgent |
| `report by fri` | due Friday |
| `taxes dec 26`, `12/26`, `2026-12-26` | due on that date |
| `water plants in 3 days` | also `in 2h`, `next week`, `tonight` |
| `"Read Friday book"` | quotes keep words as they are |

Add a task without opening the app:

```sh
todo buy milk tomorrow
```

## Shortcuts

| Key | When the bar is empty | While typing |
| --- | --- | --- |
| `enter` | edit the task | add or save |
| `↑` `↓` | move | |
| `space` | done or not done | a space |
| `ctrl+d` | delete the task | delete the next letter |
| `esc` | go back | cancel |
| `/` | open the menu | |
| `?` | help | |
| `ctrl+z` | undo | undo |
| `ctrl+c` | quit | quit |

The menu has `/find`, `/today`, `/week`, `/all`, `/done`, `/theme`, `/help` and `/quit`.

## Your data

Tasks are saved after every change to `~/Library/Application Support/todo/tasks.json`.
Nothing leaves your Mac. If that file ever can't be read, todo leaves it alone and
asks what to do. Set `TODO_DIR` to use another folder.

## Develop

```sh
go test ./...
TODO_DIR=$(mktemp -d) go run .   # try it without touching your tasks
```
