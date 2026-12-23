The Android app's Go core. `../build-core.sh` copies the shared files from the
repository's root (picture sources, family filters, repeat checks, weather and
prices), adds the files here and builds `app/libs/core.aar` with gomobile. The
shared files are never edited for Android: what differs lives in this folder.
