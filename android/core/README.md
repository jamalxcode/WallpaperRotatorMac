The Android app's Go core. `../build-core.sh` copies the shared files from the
repository's root (picture sources, family filters, repeat checks, weather and
prices), adds the files here and builds `app/libs/core.aar` with gomobile. The
shared files are never edited for Android: what differs lives in this folder.

`screen.go` holds what a phone wants from the sources (shapes, sizes, scenic
pictures), `update.go` the check for a new version, `mobile.go` the functions
the app calls and `platform.go` the stand-ins for Mac and Windows features.
