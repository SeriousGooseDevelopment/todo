#!/bin/sh
# Tests, builds and publishes a release.
#   scripts/release.sh 0.1.0
set -eu
cd "$(dirname "$0")/.."
version="${1:?usage: scripts/release.sh VERSION}"
tag="v$version"

die() {
	echo "$1" >&2
	exit 1
}

[ "$(git branch --show-current)" = "main" ] || die "Switch to main first."
[ -z "$(git status --porcelain)" ] || die "Commit your changes first."
git fetch -q --tags origin
[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)" ] || die "Push or pull first."
if git rev-parse -q --verify "refs/tags/$tag" >/dev/null; then die "$tag already exists."; fi

notes="$(awk -v v="$version" '/^## /{on=index($0, "## [" v "]")==1; next} /^\[/{on=0} on' CHANGELOG.md)"
[ -n "$notes" ] || die "CHANGELOG.md has no section for $version."

go vet ./...
go test ./...
scripts/build.sh "$version"
sum="$(cut -d' ' -f1 dist/todo-macos.tar.gz.sha256)"

sed -i '' \
	-e "s|releases/download/v[^/]*/|releases/download/$tag/|" \
	-e "s|sha256 \".*\"|sha256 \"$sum\"|" Formula/todo.rb
git add Formula/todo.rb
git commit -m "Release $tag"
git tag -a "$tag" -m "$tag"
git push --atomic origin main "$tag"
printf '%s\n' "$notes" | gh release create "$tag" --verify-tag --title "todo $version" --notes-file - \
	dist/todo-macos.tar.gz dist/todo-macos.tar.gz.sha256
