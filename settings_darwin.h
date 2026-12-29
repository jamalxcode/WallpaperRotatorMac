// Native Settings window. Implemented in settings_darwin.m; callbacks go to
// the Go functions goSettingsAction / goSettingsDeviantKeys (settings_darwin.go).
#pragma once

// Action codes passed to goSettingsAction(action, index, value).
enum {
	WCActionNext = 1,
	WCActionOpenPage = 2,
	WCActionSave = 3,
	WCActionInterval = 4,    // index = interval index
	WCActionWeight = 5,      // index = source index, value = 0..5
	WCActionPause = 6,       // value = paused
	WCActionLogin = 7,       // value = start at login
	WCActionQuit = 8,
	WCActionSkipAI = 9,      // value = skip AI-generated DeviantArt art
	WCActionPrevious = 10,
	WCActionBan = 11,        // never show the current picture again
	WCActionKeepRunning = 12, // value = keep changing on Low Power Mode / hotspot
	WCActionCheckUpdates = 13,
	WCActionPresence = 14,   // index = show in menu bar, value = show in Dock
	WCActionRemoveDeviantKeys = 15,
	WCActionInfoBox = 16,    // value = show the desktop info box
	WCActionPrayers = 18,    // value = show prayer times in the info box
	WCActionInfoOpacity = 19, // value = the info box's opacity, in percent
	WCActionInfoReset = 20,   // the info box back in the middle, at its usual size and opacity
	WCActionToggleAwake = 17, // the info box's coffee cup: Keep Screen On
	WCActionToggleVPN = 21,   // the info box's shield: ExpressVPN
};

// Labels are newline-separated. All functions are safe to call from any thread.
void wcInit(const char *sourceLabels, const char *intervalLabels);
// pane: 0 = current picture, -1 = the settings tab used last.
void wcShow(int pane);
// Picture grid in the menu-bar menu, inserted below the item titled anchor.
// paths and titles are newline-separated, newest first.
void wcSetRecent(const char *anchor, const char *paths, const char *titles);
// Show or hide the menu-bar icon and the Dock icon (at least one should be on).
void wcSetPresence(int menuBar, int dock);
// Desktop info box: shown when on, with data as JSON (see infoData in infobox.go).
void wcSetInfoBox(int on, const char *data);
// Where the info box is (its middle's distance from the display's, as shares of
// the display; y grows downwards), its size and opacity (1 = as designed).
void wcSetInfoLook(double x, double y, double size, double opacity);
// Shows the frame for moving and resizing the box; 0 if the box is off. Main thread.
int wcStartMovingInfoBox(void);
// Whether the prayer times are on, for the General tab.
void wcSetPrayers(int on);
void wcWatchLaunch(void);
// Modal alert with up to three buttons (pass NULL for unused ones); returns 1..3.
// Must not be called on the main thread.
int wcAlert(const char *title, const char *message, const char *b1, const char *b2, const char *b3);
// CFBundleShortVersionString and the bundle path; the caller frees the strings.
char *wcAppVersion(void);
char *wcBundlePath(void);
void wcSetStatus(const char *title, const char *credit, const char *imagePath, int hasImage, int busy,
                 int canGoBack);
// A few lines about the current picture (Now Showing); empty hides them.
void wcSetDescription(const char *text);
// Sources resting after errors, one per line (Sources tab); empty hides it.
void wcSetSourceHealth(const char *text);
// weights: comma-separated 0..5 per source. login: 0 off, 1 on, 2 needs approval, 3 unavailable.
void wcSetState(int intervalIndex, const char *weights, int paused, int login, int keepRunning,
                const char *note);
void wcSetDeviantArt(const char *clientID, int hasSecret, int skipAI, const char *status);
void wcSetDeviantStatus(const char *status);
// Show the window when the app is opened again (Finder, Launchpad, Spotlight).
void wcInstallReopenHandlers(void);
// --next / --previous: tell the running copy ("next" or "previous").
void wcPostCommandToRunningInstance(const char *command);
// Used by a second copy of the app to ask the running one to show its window.
void wcPostShowToRunningInstance(void);
// Ends an open alert (so quitting isn't swallowed by it). Any thread.
void wcAbortModal(void);
