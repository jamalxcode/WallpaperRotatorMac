#!/bin/bash
# Builds the Go core shared with the Mac and Windows apps into app/libs/core.aar.
set -euo pipefail
cd "$(dirname "$0")"
root=$(cd .. && pwd)
out=build/core
shared="config.go dedupe.go fetch.go filter.go infobox.go secret.go sources.go
	sources_deviantart.go sources_more.go sources_museums.go sources_wildlife.go"

rm -rf "$out" && mkdir -p "$out" app/libs
cp core/*.go core/go.mod "$out/"
[ -f core/go.sum ] && cp core/go.sum "$out/"
for f in $shared; do
	sed 's/^package main$/package core/' "$root/$f" > "$out/shared_$f"
done
cd "$out"
if [ "${1:-}" = tidy ]; then
	go get -tool golang.org/x/mobile/cmd/gobind
	go mod tidy
	cp go.mod go.sum ../../core/
fi
version=$(go list -m -f '{{.Version}}' golang.org/x/mobile)
export GOBIN="$PWD/bin"
export PATH="$GOBIN:$PATH"
go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind 2>/dev/null ||
	go install "golang.org/x/mobile/cmd/gomobile@$version" "golang.org/x/mobile/cmd/gobind@$version"
gomobile bind -target=android/arm64 -androidapi 31 -trimpath -ldflags "-s -w" \
	-javapkg com.jamalxcode.wallpaperrotator -o ../../app/libs/core.aar .
rm -f ../../app/libs/core-sources.jar
ls -la ../../app/libs/core.aar
