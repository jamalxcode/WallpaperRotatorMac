#!/bin/bash
# Every check a Mac can do, side by side: `make check` before pushing. Windows is only
# compiled here; the "Windows check" workflow on GitHub runs its tests before a release.
cd "$(dirname "$0")/.." || exit 1
root=$PWD
logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT
export ANDROID_HOME=${ANDROID_HOME:-$HOME/Library/Android/sdk}
if [ -z "${JAVA_HOME:-}" ]; then
	for j in /opt/homebrew/opt/openjdk@17 /usr/local/opt/openjdk@17; do
		[ -d "$j/libexec/openjdk.jdk" ] && export JAVA_HOME="$j/libexec/openjdk.jdk/Contents/Home"
	done
fi

mac() {
	files=$(gofmt -l *.go tools android/core) || return
	[ -z "$files" ] || { echo "run gofmt -w on: $files"; return 1; }
	make test && make universal
}
windows() {
	export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
	go vet -unsafeptr=false ./... && go test -c -o "$logs/test.exe" . &&
		go build -trimpath -ldflags "-H windowsgui" -o "$logs/app.exe" .
}
android() {
	unset CGO_ENABLED CGO_CFLAGS CGO_LDFLAGS MACOSX_DEPLOYMENT_TARGET # the Makefile's, for Mac builds
	./android/build-core.sh && (cd android/build/core && go vet . && go test .) &&
		(cd android && ./gradlew -q assembleDebug assembleDebugAndroidTest lintDebug)
}

parts="mac windows"
if [ -d "$ANDROID_HOME" ]; then parts="$parts android"; else echo "android  skipped: no Android SDK at $ANDROID_HOME"; fi
for p in $parts; do
	( cd "$root" && if $p; then echo ok >"$logs/$p.ok"; fi ) >"$logs/$p.log" 2>&1 &
done
wait
failed=0
for p in $parts; do
	if [ -f "$logs/$p.ok" ]; then
		echo "$p  ok"
	else
		failed=1
		echo "$p  FAILED"
		tail -40 "$logs/$p.log"
	fi
done
exit $failed
