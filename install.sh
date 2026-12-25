#!/bin/sh
# Installs the latest release of todo for macOS.
#   curl -fsSL https://raw.githubusercontent.com/SeriousGooseDevelopment/todo/main/install.sh | sh
# Set TODO_INSTALL_DIR to install somewhere other than ~/.local/bin.
set -eu

main() {
	repo="https://github.com/SeriousGooseDevelopment/todo"
	dir="${TODO_INSTALL_DIR:-$HOME/.local/bin}"
	file="todo-macos.tar.gz"

	[ "$(uname -s)" = "Darwin" ] || fail "todo runs on macOS only."
	major="$(sw_vers -productVersion | cut -d. -f1)"
	[ "$major" -ge 13 ] || fail "todo needs macOS 13 or newer."

	tmp="$(mktemp -d)"
	trap 'rm -rf "$tmp"' EXIT
	trap 'exit 1' HUP INT TERM

	echo "Downloading todo..."
	curl -fL --progress-bar "$repo/releases/latest/download/$file" -o "$tmp/$file"
	curl -fsSL "$repo/releases/latest/download/$file.sha256" -o "$tmp/$file.sha256"
	(cd "$tmp" && shasum -a 256 -c "$file.sha256" >/dev/null 2>&1) ||
		fail "The download is damaged. Nothing was installed."
	tar -xzf "$tmp/$file" -C "$tmp"

	mkdir -p "$dir"
	# Copy next to the target first, so an open todo is never cut off.
	cp "$tmp/todo" "$dir/.todo-new"
	chmod 755 "$dir/.todo-new"
	mv -f "$dir/.todo-new" "$dir/todo"
	echo "Installed $("$dir/todo" --version) in $dir"

	found="$(command -v todo || true)"
	if [ -z "$found" ]; then
		echo
		echo "One more step: add it to your path, then open a new window."
		echo "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.zshrc"
	elif [ "$found" != "$dir/todo" ]; then
		echo
		echo "Note: another todo comes first in your path: $found"
	else
		echo "Type todo to start."
	fi
}

fail() {
	echo "$1" >&2
	exit 1
}

main
