<h1 align="center">todo</h1>

<p align="center">A calm, fast to-do list for your macOS terminal.</p>

<p align="center">
  <a href="https://github.com/SeriousGooseDevelopment/todo/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/SeriousGooseDevelopment/todo?color=8A6116&label=release"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/github/license/SeriousGooseDevelopment/todo?color=8A6116"></a>
  <img alt="macOS 13 or newer" src="https://img.shields.io/badge/macOS-13%2B-8A6116">
</p>

<p align="center"><img src="assets/demo.svg" width="720" alt="todo in a terminal: a task is typed in plain words and added, another is checked off, and the accent color is changed"></p>

- **Just type.** `call mom tomorrow 5pm #family !` becomes a task with a due date, a tag and an urgent mark. A preview shows how it is read.
- **Never leave the keyboard.** The keys you need next are shown at the bottom.
- **See your day.** Today's progress, your streak and the last 7 days.
- **Safe and private.** Every change is saved at once and can be undone. No account, no network, one readable file.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/SeriousGooseDevelopment/todo/main/install.sh | sh
```

Then type `todo`. It works on Apple silicon and Intel Macs with macOS 13 or newer.
Run the same line again to update.

<details>
<summary>Other ways to install</summary>

### Homebrew

```sh
brew tap SeriousGooseDevelopment/todo https://github.com/SeriousGooseDevelopment/todo
brew install SeriousGooseDevelopment/todo/todo
```

### From source

With Go 1.26 or newer:

```sh
git clone https://github.com/SeriousGooseDevelopment/todo.git
cd todo
mkdir -p ~/.local/bin
go build -o ~/.local/bin/todo .
```

### Uninstall

```sh
rm ~/.local/bin/todo                          # or: brew uninstall todo
rm -r ~/Library/Application\ Support/todo     # also deletes your tasks
```

</details>

## Add tasks

Type in the app, or add one from any shell:

```sh
todo buy milk tomorrow
```

| You type | You get |
| --- | --- |
| `call mom tomorrow 5pm #family !` | tomorrow at 5pm, tagged family, urgent |
| `report by fri` | due Friday |
| `taxes dec 26`, `12/26` or `2026-12-26` | due on that date |
| `water plants in 3 days` | also `in 2h`, `next week`, `tonight` |
| `"Read Friday book"` | quotes keep words as they are |

In a shell, put quotes around `'#tags'` and `'!'`.

## Shortcuts

| Key | In the list | While typing |
| --- | --- | --- |
| `↑` `↓` | move | go to the list; your text waits |
| `enter` | done or not done | add or save |
| `space` | done or not done | a space |
| `tab` | edit the task | |
| `ctrl+d` | delete the task | delete the next letter |
| `esc` | back to typing | cancel |
| `/` | open the menu (empty bar) | |
| `?` | help (empty bar) | |
| `ctrl+z` | undo | undo |
| `ctrl+c` | quit | quit |

The menu has `/find`, `/today`, `/week`, `/all`, `/done`, `/theme`, `/help` and `/quit`.
A finished task stays in place for 5 seconds before it leaves the list. Until then,
`enter` brings it back.

## Your data

Tasks are stored in `~/Library/Application Support/todo/tasks.json`. If that file
ever can't be read, todo leaves it alone and asks what to do. Set `TODO_DIR` to
use another folder.

## Contributing

Bug reports, ideas and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE). Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Bubbles](https://github.com/charmbracelet/bubbles) and
[Lip Gloss](https://github.com/charmbracelet/lipgloss).
