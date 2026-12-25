#!/bin/sh
# Builds dist/todo-macos.tar.gz, a universal binary for Apple silicon and Intel.
#   scripts/build.sh 0.1.0
set -eu
cd "$(dirname "$0")/.."
version="${1:?usage: scripts/build.sh VERSION}"

rm -rf dist
mkdir -p dist/pkg
for arch in arm64 amd64; do
	# -trimpath keeps folder names of the build machine out of the binary.
	CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath -buildvcs=false \
		-ldflags "-s -w -X main.release=$version" -o "dist/todo-$arch" .
done
lipo -create -output dist/pkg/todo dist/todo-arm64 dist/todo-amd64
codesign --force --sign - --identifier todo dist/pkg/todo

cp LICENSE README.md dist/pkg/
# The licenses of the libraries inside the binary have to come along.
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' . |
	sort -u | while IFS='|' read -r name dir; do
	[ -n "$name" ] || continue
	printf '=== %s ===\n\n' "$name"
	cat "$dir"/LICENSE*
	printf '\n\n'
done >dist/pkg/THIRD_PARTY_LICENSES

COPYFILE_DISABLE=1 tar --no-xattrs --uid 0 --gid 0 --uname root --gname wheel \
	-czf dist/todo-macos.tar.gz -C dist/pkg todo LICENSE README.md THIRD_PARTY_LICENSES
(cd dist && shasum -a 256 todo-macos.tar.gz >todo-macos.tar.gz.sha256)
cat dist/todo-macos.tar.gz.sha256
