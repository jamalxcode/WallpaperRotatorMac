#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#import <objc/runtime.h>
#include "settings_darwin.h"
#include "_cgo_export.h"

#import <ImageIO/ImageIO.h>

// A copy of an image file no larger than maxPx on its longest side, decoded by
// ImageIO without loading the whole picture (a wallpaper can be 50+ MB decoded).
static NSImage *smallCopy(NSString *path, CGFloat maxPx) {
	CGImageSourceRef src = CGImageSourceCreateWithURL((__bridge CFURLRef)[NSURL fileURLWithPath:path], NULL);
	if (!src) return nil;
	NSDictionary *opts = @{
		(__bridge id)kCGImageSourceCreateThumbnailFromImageAlways : @YES,
		(__bridge id)kCGImageSourceThumbnailMaxPixelSize : @(maxPx),
		(__bridge id)kCGImageSourceCreateThumbnailWithTransform : @YES,
	};
	CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (__bridge CFDictionaryRef)opts);
	CFRelease(src);
	if (!img) return nil;
	NSImage *out = [[NSImage alloc] initWithCGImage:img size:NSZeroSize];
	CGImageRelease(img);
	return out;
}

static NSString *const kShowNotification = @"com.jamalxcode.wallpaperrotator.showSettings";
// --next / --previous from another copy: the object is "next" or "previous".
static NSString *const kCommandNotification = @"com.jamalxcode.wallpaperrotator.command";
// The global shortcuts in use, shown on the General tab ("" until registered).
static NSString *gHotkeyText = @"";
static NSArray<NSString *> *weightNames(void) {
	return @[ @"Off", @"Rarely", @"Sometimes", @"Normal", @"Often", @"Very often" ];
}

// Without a Dock icon the app's main menu isn't on screen, so make sure the
// standard shortcuts still work in the window.
@interface WCWindow : NSWindow
@end
@implementation WCWindow
- (BOOL)performKeyEquivalent:(NSEvent *)e {
	NSEventModifierFlags m = e.modifierFlags & NSEventModifierFlagDeviceIndependentFlagsMask;
	if (m == (NSEventModifierFlagCommand | NSEventModifierFlagShift) &&
	    [e.charactersIgnoringModifiers.lowercaseString isEqualToString:@"z"] &&
	    [NSApp sendAction:@selector(redo:) to:nil from:self]) {
		return YES;
	}
	if (m == NSEventModifierFlagCommand) {
		NSString *k = e.charactersIgnoringModifiers.lowercaseString;
		SEL sel = NULL;
		if ([k isEqualToString:@"w"]) { [self performClose:nil]; return YES; }
		if ([k isEqualToString:@"q"]) { goSettingsAction(WCActionQuit, 0, 0); return YES; }
		if ([k isEqualToString:@"x"]) sel = @selector(cut:);
		if ([k isEqualToString:@"c"]) sel = @selector(copy:);
		if ([k isEqualToString:@"v"]) sel = @selector(paste:);
		if ([k isEqualToString:@"a"]) sel = @selector(selectAll:);
		if ([k isEqualToString:@"z"]) sel = @selector(undo:);
		if ([k isEqualToString:@","]) sel = @selector(openSettings:); // reaches the window's delegate
		if (sel && [NSApp sendAction:sel to:nil from:self]) return YES;
	}
	return [super performKeyEquivalent:e];
}
@end

@interface WCController : NSObject <NSWindowDelegate>
@property(strong) NSArray<NSString *> *sourceLabels, *intervalLabels;
@property(strong) WCWindow *window;
@property(strong) NSImageView *thumb;
@property(strong) NSTextField *titleLabel, *creditLabel, *noteLabel, *descLabel, *healthLabel, *hotkeyLabel;
@property(strong) NSButton *prevButton, *nextButton, *banButton, *openButton, *saveButton;
@property(strong) NSButton *pauseBox, *keepRunningBox, *loginBox, *infoBoxBox, *prayersBox;
@property(strong) NSButton *moveBoxButton, *resetBoxButton;
@property(strong) NSSlider *opacitySlider;
@property(strong) NSPopUpButton *intervalPopup;
@property(strong) NSMutableArray<NSSlider *> *weightSliders;
@property(strong) NSMutableArray<NSTextField *> *weightLabels;
@property(strong) NSTextField *daIDField, *daStatusLabel;
@property(strong) NSSecureTextField *daSecretField;
@property(strong) NSButton *daSkipAIBox, *daRemoveButton;
@property(strong) NSButton *menuBarBox, *dockBox;
@property(strong) NSSegmentedControl *paneControl;
@property(strong) NSArray<NSStackView *> *panes;
@property NSInteger lastSettingsPane;
@property int showMenuBar, showDock, prayers, infoOn;
@property double infoOpacity;
// last known state, applied whenever the window is (re)built or updated
@property(copy) NSString *statusTitle, *statusCredit, *imagePath, *shownImagePath, *note, *pictureDescription, *health;
@property(copy) NSArray<NSNumber *> *weights;
@property int hasImage, busy, canGoBack, intervalIndex, paused, login, keepRunning;
@property(copy) NSString *daID, *daStatus;
@property int daHasSecret, daSkipAI;
@end

static WCController *gController;

static NSTextField *label(NSString *s, CGFloat size, BOOL bold, NSColor *color) {
	NSTextField *t = [NSTextField wrappingLabelWithString:s ?: @""];
	t.font = bold ? [NSFont boldSystemFontOfSize:size] : [NSFont systemFontOfSize:size];
	t.textColor = color;
	t.selectable = NO;
	return t;
}

static NSView *separator(void) {
	NSBox *b = [[NSBox alloc] init];
	b.boxType = NSBoxSeparator;
	return b;
}

static NSStackView *row(NSArray<NSView *> *views) {
	NSStackView *s = [NSStackView stackViewWithViews:views];
	s.orientation = NSUserInterfaceLayoutOrientationHorizontal;
	s.spacing = 8;
	return s;
}

static void fixedWidth(NSView *v, CGFloat w) { [v.widthAnchor constraintEqualToConstant:w].active = YES; }

static NSStackView *pane(NSArray<NSView *> *views) {
	NSStackView *s = [NSStackView stackViewWithViews:views];
	s.orientation = NSUserInterfaceLayoutOrientationVertical;
	s.alignment = NSLayoutAttributeLeading;
	s.spacing = 10;
	s.edgeInsets = NSEdgeInsetsMake(0, 20, 0, 20);
	return s;
}

@implementation WCController

- (NSButton *)button:(NSString *)title action:(SEL)sel {
	NSButton *b = [NSButton buttonWithTitle:title target:self action:sel];
	b.bezelStyle = NSBezelStyleRounded;
	return b;
}

- (NSButton *)checkbox:(NSString *)title action:(SEL)sel {
	return [NSButton checkboxWithTitle:title target:self action:sel];
}

- (void)buildWindow {
	const CGFloat width = 480, pad = 20, inner = width - 2 * pad;

	// ---- Now Showing
	self.thumb = [[NSImageView alloc] init];
	self.thumb.imageScaling = NSImageScaleProportionallyUpOrDown;
	self.thumb.wantsLayer = YES;
	self.thumb.layer.cornerRadius = 8;
	self.thumb.layer.masksToBounds = YES;
	self.thumb.layer.backgroundColor = NSColor.quaternaryLabelColor.CGColor;
	self.thumb.accessibilityLabel = @"Current wallpaper";
	fixedWidth(self.thumb, inner);
	[self.thumb.heightAnchor constraintEqualToConstant:round(inner * 9 / 16)].active = YES;

	self.titleLabel = label(@"", 15, YES, NSColor.labelColor);
	self.titleLabel.preferredMaxLayoutWidth = inner;
	self.creditLabel = label(@"", 12, NO, NSColor.secondaryLabelColor);
	self.creditLabel.preferredMaxLayoutWidth = inner;
	// A few lines from the source about the picture, when it gave any.
	self.descLabel = label(@"", 12, NO, NSColor.secondaryLabelColor);
	self.descLabel.preferredMaxLayoutWidth = inner;
	self.descLabel.maximumNumberOfLines = 4;
	self.descLabel.lineBreakMode = NSLineBreakByWordWrapping;
	self.descLabel.cell.truncatesLastVisibleLine = YES;
	self.descLabel.hidden = YES;

	self.prevButton = [self button:@"◀ Previous" action:@selector(previous:)];
	self.prevButton.accessibilityLabel = @"Previous Wallpaper";
	self.nextButton = [self button:@"Next ▶" action:@selector(next:)];
	self.nextButton.accessibilityLabel = @"Next Wallpaper";
	self.nextButton.keyEquivalent = @"\r";
	self.banButton = [self button:@"Never Show This Again" action:@selector(ban:)];
	self.openButton = [self button:@"Open Image Page" action:@selector(openPage:)];
	self.saveButton = [self button:@"Save to Pictures" action:@selector(save:)];
	self.pauseBox = [self checkbox:@"Pause automatic changes" action:@selector(pause:)];
	self.noteLabel = label(@"", 11, NO, NSColor.systemOrangeColor);
	self.noteLabel.preferredMaxLayoutWidth = inner;

	NSStackView *nowPane = pane(@[
		self.thumb,
		self.titleLabel,
		self.creditLabel,
		self.descLabel,
		row(@[ self.prevButton, self.nextButton, self.banButton ]),
		row(@[ self.openButton, self.saveButton ]),
		self.pauseBox,
		self.noteLabel,
	]);
	[nowPane setCustomSpacing:4 afterView:self.titleLabel];
	[nowPane setCustomSpacing:8 afterView:self.creditLabel];
	[nowPane setCustomSpacing:12 afterView:self.descLabel];

	// ---- Sources
	self.intervalPopup = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
	[self.intervalPopup addItemsWithTitles:self.intervalLabels];
	self.intervalPopup.target = self;
	self.intervalPopup.action = @selector(interval:);
	self.intervalPopup.accessibilityLabel = @"Change every";

	self.weightSliders = [NSMutableArray array];
	self.weightLabels = [NSMutableArray array];
	NSMutableArray<NSView *> *sourceViews = [NSMutableArray arrayWithArray:@[
		row(@[ label(@"Change every", 13, NO, NSColor.labelColor), self.intervalPopup ]),
		label(@"How often each source appears", 13, YES, NSColor.labelColor),
	]];
	for (NSUInteger i = 0; i < self.sourceLabels.count; i++) {
		NSTextField *name = label(self.sourceLabels[i], 12, NO, NSColor.labelColor);
		name.maximumNumberOfLines = 1;
		name.lineBreakMode = NSLineBreakByTruncatingTail;
		name.toolTip = self.sourceLabels[i];
		fixedWidth(name, 230);
		NSSlider *s = [NSSlider sliderWithValue:0 minValue:0 maxValue:5 target:self action:@selector(weight:)];
		s.numberOfTickMarks = 6;
		s.allowsTickMarkValuesOnly = YES;
		s.continuous = NO;
		s.tag = (NSInteger)i;
		s.accessibilityLabel = [NSString stringWithFormat:@"How often %@ appears", self.sourceLabels[i]];
		fixedWidth(s, 120);
		NSTextField *val = label(@"", 11, NO, NSColor.secondaryLabelColor);
		fixedWidth(val, 70);
		[self.weightSliders addObject:s];
		[self.weightLabels addObject:val];
		[sourceViews addObject:row(@[ name, s, val ])];
	}
	// Sources resting after errors, and until when (empty and hidden when all are fine).
	self.healthLabel = label(@"", 11, NO, NSColor.systemOrangeColor);
	self.healthLabel.preferredMaxLayoutWidth = inner;
	self.healthLabel.hidden = YES;
	[sourceViews addObject:self.healthLabel];
	NSStackView *sourcesPane = pane(sourceViews);

	// ---- DeviantArt
	self.daIDField = [NSTextField textFieldWithString:@""];
	self.daIDField.placeholderString = @"Client ID";
	self.daIDField.accessibilityLabel = @"DeviantArt client ID";
	fixedWidth(self.daIDField, 110);
	self.daSecretField = [[NSSecureTextField alloc] init];
	self.daSecretField.accessibilityLabel = @"DeviantArt client secret";
	fixedWidth(self.daSecretField, 200);
	NSButton *daConnect = [self button:@"Connect" action:@selector(daConnect:)];
	self.daRemoveButton = [self button:@"Remove Keys…" action:@selector(daRemove:)];
	self.daStatusLabel = label(@"", 11, NO, NSColor.secondaryLabelColor);
	self.daStatusLabel.preferredMaxLayoutWidth = inner;
	self.daSkipAIBox = [self checkbox:@"Skip AI-generated DeviantArt art" action:@selector(skipAI:)];
	NSTextField *daHelp = label(@"Art on DeviantArt belongs to its artists (not public domain). Get free keys at "
	                            @"deviantart.com/developers → Register Application (Client type: Confidential). "
	                            @"You enter them once per Mac.",
	                            11, NO, NSColor.secondaryLabelColor);
	daHelp.preferredMaxLayoutWidth = inner;
	NSStackView *daPane = pane(@[
		daHelp,
		row(@[ self.daIDField, self.daSecretField, daConnect ]),
		self.daStatusLabel,
		self.daSkipAIBox,
		self.daRemoveButton,
	]);

	// ---- General
	self.loginBox = [self checkbox:@"Start Wallpaper Rotator at login" action:@selector(login:)];
	self.loginBox.allowsMixedState = YES; // shown half-on when macOS needs approval
	self.keepRunningBox = [self checkbox:@"Keep changing on Low Power Mode and phone hotspots"
	                              action:@selector(keepRunning:)];
	self.menuBarBox = [self checkbox:@"Show in menu bar" action:@selector(presence:)];
	self.dockBox = [self checkbox:@"Show in Dock" action:@selector(presence:)];
	NSTextField *presenceHelp =
	    label(@"At least one stays on. Without the Dock icon the app is also left out of ⌘-Tab and Force Quit; "
	          @"open it from the menu bar or by opening the app again.",
	          11, NO, NSColor.secondaryLabelColor);
	presenceHelp.preferredMaxLayoutWidth = inner;
	self.infoBoxBox = [self checkbox:@"Show the info box on the desktop" action:@selector(infoBox:)];
	self.prayersBox = [self checkbox:@"Prayer times in the info box" action:@selector(prayers:)];
	self.moveBoxButton = [self button:@"Move or Resize…" action:@selector(moveBox:)];
	self.resetBoxButton = [self button:@"Reset" action:@selector(resetBox:)];
	self.resetBoxButton.toolTip = @"Back to the middle, at its usual size and opacity";
	self.opacitySlider = [NSSlider sliderWithValue:100 minValue:40 maxValue:100 target:self action:@selector(opacity:)];
	self.opacitySlider.continuous = NO;
	self.opacitySlider.accessibilityLabel = @"Info box opacity";
	fixedWidth(self.opacitySlider, 110);
	NSTextField *infoHelp =
	    label(@"A clock, weather, world times, the month and market moves from heat.sala.company, "
	          @"on the main display over every wallpaper. Windows and desktop icons stay on top.",
	          11, NO, NSColor.secondaryLabelColor);
	infoHelp.preferredMaxLayoutWidth = inner;
	self.hotkeyLabel = label(gHotkeyText, 11, NO, NSColor.secondaryLabelColor);
	self.hotkeyLabel.preferredMaxLayoutWidth = inner;
	self.hotkeyLabel.hidden = gHotkeyText.length == 0;
	NSStackView *generalPane = pane(@[
		self.loginBox,
		self.keepRunningBox,
		separator(),
		self.menuBarBox,
		self.dockBox,
		presenceHelp,
		separator(),
		self.infoBoxBox,
		infoHelp,
		row(@[ self.moveBoxButton, self.resetBoxButton, label(@"Opacity", 12, NO, NSColor.labelColor), self.opacitySlider ]),
		self.prayersBox,
		separator(),
		self.hotkeyLabel,
	]);

	self.panes = @[ nowPane, sourcesPane, daPane, generalPane ];
	self.paneControl = [NSSegmentedControl segmentedControlWithLabels:@[ @"Now Showing", @"Sources", @"DeviantArt", @"General" ]
	                                                     trackingMode:NSSegmentSwitchTrackingSelectOne
	                                                           target:self
	                                                           action:@selector(pane:)];
	self.paneControl.accessibilityLabel = @"Section";

	NSMutableArray<NSView *> *views = [NSMutableArray arrayWithObject:self.paneControl];
	[views addObjectsFromArray:self.panes];
	NSStackView *stack = [NSStackView stackViewWithViews:views];
	stack.orientation = NSUserInterfaceLayoutOrientationVertical;
	stack.alignment = NSLayoutAttributeCenterX;
	stack.spacing = 16;
	stack.edgeInsets = NSEdgeInsetsMake(14, 0, pad, 0);
	stack.translatesAutoresizingMaskIntoConstraints = NO;
	[stack.widthAnchor constraintEqualToConstant:width].active = YES;
	for (NSStackView *p in self.panes) {
		[p.widthAnchor constraintEqualToAnchor:stack.widthAnchor].active = YES;
		for (NSView *v in p.arrangedSubviews) {
			if ([v isKindOfClass:[NSBox class]]) {
				[v.widthAnchor constraintEqualToAnchor:p.widthAnchor constant:-2 * pad].active = YES;
			}
		}
	}

	self.window = [[WCWindow alloc] initWithContentRect:NSMakeRect(0, 0, width, 500)
	                                          styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
	                                                    NSWindowStyleMaskMiniaturizable
	                                            backing:NSBackingStoreBuffered
	                                              defer:NO];
	self.window.title = @"Wallpaper Rotator";
	self.window.releasedWhenClosed = NO;
	// Always open on the desktop (Space) the user is looking at, not the one it was last on.
	self.window.collectionBehavior = NSWindowCollectionBehaviorMoveToActiveSpace;
	self.window.delegate = self;
	self.window.contentView = stack;
	[self selectPane:0];
	[self apply];
	// Reopen where the user last put it; centre the very first time.
	if (![self.window setFrameUsingName:@"MainWindow"]) [self.window center];
	self.window.frameAutosaveName = @"MainWindow";
	[self fitWindow];
}

- (void)selectPane:(NSInteger)i {
	if (i < 0 || i >= (NSInteger)self.panes.count) i = 0;
	self.paneControl.selectedSegment = i;
	for (NSInteger j = 0; j < (NSInteger)self.panes.count; j++) self.panes[j].hidden = j != i;
	if (i > 0) self.lastSettingsPane = i;
	[self fitWindow];
}

- (void)pane:(NSSegmentedControl *)c { [self selectPane:c.selectedSegment]; }

// Size the window to the visible pane, keeping its top edge in place and the
// whole window on screen.
- (void)fitWindow {
	if (!self.window) return;
	[self.window.contentView layoutSubtreeIfNeeded];
	NSSize s = self.window.contentView.fittingSize;
	NSRect old = self.window.frame;
	NSRect f = [self.window frameRectForContentRect:NSMakeRect(0, 0, s.width, s.height)];
	f.origin.x = old.origin.x;
	f.origin.y = NSMaxY(old) - f.size.height;
	NSScreen *screen = self.window.screen ?: NSScreen.mainScreen;
	if (screen) {
		NSRect vis = screen.visibleFrame;
		if (NSMaxY(f) > NSMaxY(vis)) f.origin.y = NSMaxY(vis) - f.size.height;
		if (f.origin.y < vis.origin.y) f.origin.y = vis.origin.y;
	}
	if (!NSEqualRects(f, old)) [self.window setFrame:f display:YES animate:self.window.visible];
}

// Push the last known state into the controls.
- (void)apply {
	if (!self.window) return;
	self.titleLabel.stringValue = self.statusTitle ?: @"Starting…";
	self.creditLabel.stringValue = self.statusCredit ?: @"";
	NSString *descWas = self.descLabel.stringValue, *healthWas = self.healthLabel.stringValue;
	self.descLabel.stringValue = self.pictureDescription ?: @"";
	self.descLabel.toolTip = self.pictureDescription.length ? self.pictureDescription : nil;
	self.descLabel.hidden = self.pictureDescription.length == 0;
	self.healthLabel.stringValue = self.health.length ? [@"Resting after errors:\n" stringByAppendingString:self.health] : @"";
	self.healthLabel.hidden = self.health.length == 0;
	// Their height changes with the text, so refit the window when it does.
	if (![descWas isEqualToString:self.descLabel.stringValue] || ![healthWas isEqualToString:self.healthLabel.stringValue])
		dispatch_async(dispatch_get_main_queue(), ^{ [self fitWindow]; });
	// Decoded only while the window is on screen (show calls apply again); it used
	// to decode every new picture on the main thread even with the window closed.
	if (self.window.visible && ![self.shownImagePath isEqualToString:self.imagePath ?: @""]) {
		self.shownImagePath = self.imagePath ?: @"";
		self.thumb.image = self.imagePath.length ? smallCopy(self.imagePath, 1200) : nil; // 2× the 440pt view
	}
	self.nextButton.enabled = !self.busy;
	self.prevButton.enabled = !self.busy && self.canGoBack;
	self.banButton.enabled = !self.busy && self.hasImage;
	self.openButton.enabled = self.hasImage;
	self.saveButton.enabled = self.hasImage;
	if (self.intervalIndex >= 0 && self.intervalIndex < (int)self.intervalLabels.count)
		[self.intervalPopup selectItemAtIndex:self.intervalIndex];
	for (NSUInteger i = 0; i < self.weightSliders.count; i++) {
		int w = i < self.weights.count ? self.weights[i].intValue : 0;
		self.weightSliders[i].integerValue = w;
		self.weightLabels[i].stringValue = weightNames()[MAX(0, MIN(5, w))];
	}
	self.pauseBox.state = self.paused ? NSControlStateValueOn : NSControlStateValueOff;
	self.keepRunningBox.state = self.keepRunning ? NSControlStateValueOn : NSControlStateValueOff;
	self.infoBoxBox.state = self.infoOn ? NSControlStateValueOn : NSControlStateValueOff;
	self.moveBoxButton.enabled = self.resetBoxButton.enabled = self.opacitySlider.enabled = self.infoOn != 0;
	self.opacitySlider.doubleValue = self.infoOpacity * 100;
	self.prayersBox.state = self.prayers ? NSControlStateValueOn : NSControlStateValueOff;
	self.loginBox.state = self.login == 1   ? NSControlStateValueOn
	                      : self.login == 2 ? NSControlStateValueMixed
	                                        : NSControlStateValueOff;
	self.loginBox.enabled = self.login != 3;
	self.noteLabel.stringValue = self.note ?: @"";
	self.noteLabel.hidden = self.note.length == 0;
	if (self.daIDField.currentEditor == nil) self.daIDField.stringValue = self.daID ?: @"";
	self.daSecretField.placeholderString = self.daHasSecret ? @"Saved on this Mac" : @"Client secret";
	self.daStatusLabel.stringValue = self.daStatus ?: @"";
	self.daSkipAIBox.state = self.daSkipAI ? NSControlStateValueOn : NSControlStateValueOff;
	self.daRemoveButton.enabled = self.daID.length > 0 || self.daHasSecret;
	self.menuBarBox.state = self.showMenuBar ? NSControlStateValueOn : NSControlStateValueOff;
	self.dockBox.state = self.showDock ? NSControlStateValueOn : NSControlStateValueOff;
	// the box that is the only way left to reach the app can't be turned off
	self.menuBarBox.enabled = !(self.showMenuBar && !self.showDock);
	self.dockBox.enabled = !(self.showDock && !self.showMenuBar);
	self.thumb.accessibilityLabel = self.statusTitle.length
	    ? [@"Current wallpaper: " stringByAppendingString:self.statusTitle] : @"Current wallpaper";
	// keep the window snug as text wraps or notes appear
	[self fitWindow];
}

// pane: 0 shows the current picture, -1 the settings tab used last.
- (void)showPane:(NSInteger)pane {
	if (!self.window) [self buildWindow];
	[self selectPane:pane < 0 ? MAX(1, self.lastSettingsPane) : pane];
	[self show];
}

- (void)show {
	if (!self.window) [self buildWindow];
	if (@available(macOS 14.0, *)) {
		[NSApp activate];
	} else {
		[NSApp activateIgnoringOtherApps:YES];
	}
	[self.window makeKeyAndOrderFront:nil];
	[self.window orderFrontRegardless]; // menu-bar apps aren't always allowed to come forward
	[self apply];                        // the picture isn't loaded while the window is hidden
}

- (void)next:(id)s { goSettingsAction(WCActionNext, 0, 0); }
- (void)previous:(id)s { goSettingsAction(WCActionPrevious, 0, 0); }
- (void)ban:(id)s { goSettingsAction(WCActionBan, 0, 0); }
- (void)openPage:(id)s { goSettingsAction(WCActionOpenPage, 0, 0); }
- (void)save:(id)s { goSettingsAction(WCActionSave, 0, 0); }
- (void)quit:(id)s { goSettingsAction(WCActionQuit, 0, 0); }
- (void)openSettings:(id)s { [self showPane:-1]; }
- (void)showMain:(id)s { [self showPane:0]; }
- (void)presence:(NSButton *)b {
	int menuBar = self.menuBarBox.state == NSControlStateValueOn;
	int dock = self.dockBox.state == NSControlStateValueOn;
	if (!menuBar && !dock) { // never leave the app unreachable
		if (b == self.menuBarBox) dock = 1; else menuBar = 1;
	}
	goSettingsAction(WCActionPresence, menuBar, dock);
}
- (void)help:(id)s {
	[NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://github.com/jamalxcode/WallpaperRotatorMac#readme"]];
}
- (void)checkUpdates:(id)s { goSettingsAction(WCActionCheckUpdates, 0, 0); }
- (void)about:(id)s {
	[NSApp orderFrontStandardAboutPanel:nil];
	[NSApp activateIgnoringOtherApps:YES];
}
- (void)interval:(NSPopUpButton *)p { goSettingsAction(WCActionInterval, (int)p.indexOfSelectedItem, 0); }
- (void)weight:(NSSlider *)s {
	int w = (int)s.integerValue;
	self.weightLabels[s.tag].stringValue = weightNames()[MAX(0, MIN(5, w))];
	goSettingsAction(WCActionWeight, (int)s.tag, w);
}
- (BOOL)on:(NSButton *)b { return b.state == NSControlStateValueOn; }
- (void)pause:(NSButton *)b { goSettingsAction(WCActionPause, 0, [self on:b]); }
- (void)keepRunning:(NSButton *)b { goSettingsAction(WCActionKeepRunning, 0, [self on:b]); }
- (void)infoBox:(NSButton *)b { goSettingsAction(WCActionInfoBox, 0, [self on:b]); }
- (void)prayers:(NSButton *)b { goSettingsAction(WCActionPrayers, 0, [self on:b]); }
- (void)moveBox:(id)s {
	if (wcStartMovingInfoBox()) [self.window orderOut:nil]; // back when it's done
}
- (void)resetBox:(id)s {
	goSettingsAction(WCActionInfoReset, 0, 0);
}
- (void)opacity:(NSSlider *)s { goSettingsAction(WCActionInfoOpacity, 0, (int)s.integerValue); }
- (void)login:(NSButton *)b {
	// Decided from the real state, not the box's own cycling: on → off; off or
	// "needs approval" → on (which opens Login Items for approval).
	goSettingsAction(WCActionLogin, 0, self.login != 1);
	[self apply];
}
- (void)skipAI:(NSButton *)b { goSettingsAction(WCActionSkipAI, 0, [self on:b]); }
- (void)daRemove:(id)s { goSettingsAction(WCActionRemoveDeviantKeys, 0, 0); }
- (void)daConnect:(id)s {
	[self.window makeFirstResponder:nil]; // commit any in-progress edit
	NSCharacterSet *ws = NSCharacterSet.whitespaceAndNewlineCharacterSet;
	NSString *cid = [self.daIDField.stringValue stringByTrimmingCharactersInSet:ws];
	NSString *sec = [self.daSecretField.stringValue stringByTrimmingCharactersInSet:ws];
	if (cid.length == 0) { // keep what was typed; removing keys is Remove Keys…
		self.daStatus = @"❌ Enter the client ID too.";
		self.daStatusLabel.stringValue = self.daStatus;
		return;
	}
	self.daSecretField.stringValue = @""; // the secret is saved to its own file, not kept in the window
	self.daID = cid;
	self.daStatus = @"Connecting…";
	self.daStatusLabel.stringValue = self.daStatus;
	goSettingsDeviantKeys((char *)cid.UTF8String, (char *)sec.UTF8String);
}

// Apple Event sent when the user opens the app while it is already running.
- (void)handleReopen:(NSAppleEventDescriptor *)event withReplyEvent:(NSAppleEventDescriptor *)reply {
	[self show];
}
- (void)showFromNotification:(NSNotification *)n { [self show]; }
- (void)commandFromNotification:(NSNotification *)n {
	if ([n.object isEqual:@"next"]) goSettingsAction(WCActionNext, 0, 0);
	else if ([n.object isEqual:@"previous"]) goSettingsAction(WCActionPrevious, 0, 0);
}
// Main window of the app: zooming isn't offered because it has a fixed size.
- (BOOL)windowShouldZoom:(NSWindow *)w toFrame:(NSRect)f { return NO; }
@end

static void onMain(dispatch_block_t b) {
	if ([NSThread isMainThread]) b();
	else dispatch_async(dispatch_get_main_queue(), b);
}

static NSString *str(const char *s) { return s ? [NSString stringWithUTF8String:s] : @""; }

// ---- launch: show Settings when the user starts the app, not at login ----

static BOOL gShowWhenReady;

static NSString *gQuitDetail;

// Describe who asked the app to quit, from the Apple Event being handled (the
// Dock's Quit, another app, logging out, restarting or shutting down).
static NSString *quitDetail(NSAppleEventDescriptor *e) {
	if (!e) return @"";
	NSString *why = nil;
	NSAppleEventDescriptor *r = [e attributeDescriptorForKeyword:kAEQuitReason];
	switch (r ? r.enumCodeValue : 0) {
	case kAELogOut: case kAEReallyLogOut: why = @"logging out"; break;
	case kAERestart: case kAEShowRestartDialog: why = @"restarting"; break;
	case kAEShutDown: case kAEShowShutdownDialog: why = @"shutting down"; break;
	}
	NSString *who = nil;
	NSAppleEventDescriptor *pid = [e attributeDescriptorForKeyword:keySenderPIDAttr];
	if (pid) {
		NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid.int32Value];
		who = app.localizedName ?: [NSString stringWithFormat:@"process %d", pid.int32Value];
	}
	if (why && who) return [NSString stringWithFormat:@"macOS is %@; asked by %@", why, who];
	if (why) return [@"macOS is " stringByAppendingString:why];
	if (who) return [@"asked to quit by " stringByAppendingString:who];
	return @"asked to quit by another app";
}

@interface WCLaunchHandler : NSObject
@end
@implementation WCLaunchHandler
// Quit request from outside (the Dock, another app, logging out, restarting or
// shutting down): note who asked, then quit as AppKit would.
- (void)handleQuit:(NSAppleEventDescriptor *)event withReplyEvent:(NSAppleEventDescriptor *)reply {
	gQuitDetail = quitDetail(event);
	[NSApp terminate:nil];
}
- (void)handleOpen:(NSAppleEventDescriptor *)event withReplyEvent:(NSAppleEventDescriptor *)reply {
	NSAppleEventDescriptor *prop = [event paramDescriptorForKeyword:keyAEPropData];
	BOOL atLogin = prop && prop.enumCodeValue == keyAELaunchedAsLogInItem;
	goLaunchKind(atLogin ? 1 : 0);
	if (atLogin) return;
	if (gController) [gController showPane:0];
	else gShowWhenReady = YES; // the window is built once the app has finished setting up
}
@end

static WCLaunchHandler *gLaunchHandler;

// Called from main() before the event loop starts. AppKit installs its own
// launch handler while starting up, so ours goes in right after that, before
// the launch event is delivered.
void wcWatchLaunch(void) {
	gLaunchHandler = [[WCLaunchHandler alloc] init];
	[[NSNotificationCenter defaultCenter] addObserverForName:NSApplicationWillTerminateNotification
	                                                  object:nil
	                                                   queue:nil
	                                              usingBlock:^(NSNotification *n) {
		                                              goQuitting((char *)(gQuitDetail ?: @"").UTF8String);
	                                              }];
	[[NSNotificationCenter defaultCenter]
	    addObserverForName:NSApplicationWillFinishLaunchingNotification
	                object:nil
	                 queue:nil
	            usingBlock:^(NSNotification *n) {
		            [[NSAppleEventManager sharedAppleEventManager] setEventHandler:gLaunchHandler
		                                                               andSelector:@selector(handleOpen:withReplyEvent:)
		                                                             forEventClass:kCoreEventClass
		                                                                andEventID:kAEOpenApplication];
		            [[NSAppleEventManager sharedAppleEventManager] setEventHandler:gLaunchHandler
		                                                               andSelector:@selector(handleQuit:withReplyEvent:)
		                                                             forEventClass:kCoreEventClass
		                                                                andEventID:kAEQuitApplication];
	            }];
}

// ---- menus: the app menu at the top of the screen and the Dock icon menu ----

static NSMenuItem *menuItem(NSString *title, SEL action, NSString *key, id target) {
	NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:key ?: @""];
	it.target = target;
	return it;
}

static NSMenu *gDockMenu;

// The app delegate belongs to the systray library, so the Dock menu method is
// added to its class at runtime.
static NSMenu *dockMenuIMP(id self, SEL _cmd, NSApplication *app) { return gDockMenu; }

static void installMenus(WCController *c) {
	NSString *name = @"Wallpaper Rotator";
	NSMenu *main = [[NSMenu alloc] init];
	NSMenuItem *(^top)(NSMenu *) = ^NSMenuItem *(NSMenu *m) {
		NSMenuItem *it = [[NSMenuItem alloc] init];
		it.submenu = m;
		[main addItem:it];
		return it;
	};

	NSMenu *appMenu = [[NSMenu alloc] initWithTitle:name];
	[appMenu addItem:menuItem([@"About " stringByAppendingString:name], @selector(about:), nil, c)];
	[appMenu addItem:menuItem(@"Check for Updates…", @selector(checkUpdates:), nil, c)];
	[appMenu addItem:NSMenuItem.separatorItem];
	[appMenu addItem:menuItem(@"Settings…", @selector(openSettings:), @",", c)];
	[appMenu addItem:NSMenuItem.separatorItem];
	NSMenu *services = [[NSMenu alloc] initWithTitle:@"Services"];
	NSMenuItem *servicesItem = menuItem(@"Services", nil, nil, nil);
	servicesItem.submenu = services;
	[appMenu addItem:servicesItem];
	NSApp.servicesMenu = services;
	[appMenu addItem:NSMenuItem.separatorItem];
	[appMenu addItem:menuItem([@"Hide " stringByAppendingString:name], @selector(hide:), @"h", nil)];
	NSMenuItem *others = menuItem(@"Hide Others", @selector(hideOtherApplications:), @"h", nil);
	others.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagOption;
	[appMenu addItem:others];
	[appMenu addItem:menuItem(@"Show All", @selector(unhideAllApplications:), nil, nil)];
	[appMenu addItem:NSMenuItem.separatorItem];
	[appMenu addItem:menuItem([@"Quit " stringByAppendingString:name], @selector(quit:), @"q", c)];
	top(appMenu);

	NSMenu *file = [[NSMenu alloc] initWithTitle:@"File"];
	[file addItem:menuItem(@"Close", @selector(performClose:), @"w", nil)];
	top(file);

	NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
	[edit addItem:menuItem(@"Undo", @selector(undo:), @"z", nil)];
	[edit addItem:menuItem(@"Redo", @selector(redo:), @"Z", nil)];
	[edit addItem:NSMenuItem.separatorItem];
	[edit addItem:menuItem(@"Cut", @selector(cut:), @"x", nil)];
	[edit addItem:menuItem(@"Copy", @selector(copy:), @"c", nil)];
	[edit addItem:menuItem(@"Paste", @selector(paste:), @"v", nil)];
	[edit addItem:menuItem(@"Select All", @selector(selectAll:), @"a", nil)];
	top(edit);

	NSMenu *win = [[NSMenu alloc] initWithTitle:@"Window"];
	[win addItem:menuItem(@"Minimize", @selector(performMiniaturize:), @"m", nil)];
	[win addItem:menuItem(@"Zoom", @selector(performZoom:), nil, nil)];
	[win addItem:NSMenuItem.separatorItem];
	[win addItem:menuItem(name, @selector(showMain:), @"0", c)];
	[win addItem:NSMenuItem.separatorItem];
	[win addItem:menuItem(@"Bring All to Front", @selector(arrangeInFront:), nil, nil)];
	top(win);
	NSApp.windowsMenu = win;

	NSMenu *help = [[NSMenu alloc] initWithTitle:@"Help"];
	[help addItem:menuItem([name stringByAppendingString:@" Help"], @selector(help:), @"?", c)];
	top(help);
	NSApp.helpMenu = help;

	NSApp.mainMenu = main;

	gDockMenu = [[NSMenu alloc] init];
	[gDockMenu addItem:menuItem(@"Next Wallpaper", @selector(next:), nil, c)];
	[gDockMenu addItem:NSMenuItem.separatorItem];
	[gDockMenu addItem:menuItem(@"Settings…", @selector(openSettings:), nil, c)];
	[gDockMenu addItem:menuItem(@"Check for Updates…", @selector(checkUpdates:), nil, c)];
	id delegate = NSApp.delegate;
	if (delegate) {
		class_addMethod([delegate class], @selector(applicationDockMenu:), (IMP)dockMenuIMP, "@@:@");
	}
}

void wcInit(const char *sourceLabels, const char *intervalLabels) {
	@autoreleasepool {
	NSArray *src = [str(sourceLabels) componentsSeparatedByString:@"\n"];
	NSArray *iv = [str(intervalLabels) componentsSeparatedByString:@"\n"];
	onMain(^{
		if (gController) return;
		gController = [[WCController alloc] init];
		gController.sourceLabels = src;
		gController.intervalLabels = iv;
		gController.intervalIndex = -1;
		installMenus(gController);
		if (gShowWhenReady) dispatch_async(dispatch_get_main_queue(), ^{ [gController showPane:0]; });
	});
	}
}

void wcShow(int pane) {
	onMain(^{ [gController showPane:pane]; });
}

// The menu-bar icon belongs to the systray library; reach its status item.
static NSStatusItem *statusItem(void) {
	id d = NSApp.delegate;
	if (!d) return nil;
	Ivar iv = class_getInstanceVariable([d class], "statusItem");
	return iv ? object_getIvar(d, iv) : nil;
}

void wcSetPresence(int menuBar, int dock) {
	onMain(^{
		gController.showMenuBar = menuBar;
		gController.showDock = dock;
		statusItem().visible = menuBar ? YES : NO;
		NSApplicationActivationPolicy want = dock ? NSApplicationActivationPolicyRegular
		                                          : NSApplicationActivationPolicyAccessory;
		if (NSApp.activationPolicy != want) {
			BOOL wasVisible = gController.window.visible;
			[NSApp setActivationPolicy:want];
			// switching hides the app's windows; bring the window back if it was open
			if (wasVisible) dispatch_async(dispatch_get_main_queue(), ^{ [gController show]; });
		}
		[gController apply];
	});
}

void wcSetStatus(const char *title, const char *credit, const char *imagePath, int hasImage, int busy,
                 int canGoBack) {
	@autoreleasepool {
	NSString *t = str(title), *c = str(credit), *p = str(imagePath);
	onMain(^{
		gController.statusTitle = t;
		gController.statusCredit = c;
		gController.imagePath = p;
		gController.hasImage = hasImage;
		gController.busy = busy;
		gController.canGoBack = canGoBack;
		[gController apply];
	});
	}
}

void wcSetDescription(const char *text) {
	@autoreleasepool {
	NSString *t = str(text);
	onMain(^{
		gController.pictureDescription = t;
		[gController apply];
	});
	}
}

void wcSetSourceHealth(const char *text) {
	@autoreleasepool {
	NSString *t = str(text);
	onMain(^{
		gController.health = t;
		[gController apply];
	});
	}
}

void wcSetState(int intervalIndex, const char *weights, int paused, int login, int keepRunning,
                const char *note) {
	@autoreleasepool {
	NSMutableArray<NSNumber *> *ws = [NSMutableArray array];
	for (NSString *part in [str(weights) componentsSeparatedByString:@","]) {
		if (part.length) [ws addObject:@(part.intValue)];
	}
	NSString *n = str(note);
	onMain(^{
		gController.intervalIndex = intervalIndex;
		gController.weights = ws;
		gController.paused = paused;
		gController.login = login;
		gController.keepRunning = keepRunning;
		gController.note = n;
		[gController apply];
	});
	}
}

void wcSetDeviantArt(const char *clientID, int hasSecret, int skipAI, const char *status) {
	@autoreleasepool {
	NSString *i = str(clientID), *st = str(status);
	onMain(^{
		gController.daID = i;
		gController.daHasSecret = hasSecret;
		gController.daSkipAI = skipAI;
		gController.daStatus = st;
		[gController apply];
	});
	}
}

void wcSetDeviantStatus(const char *status) {
	@autoreleasepool {
	NSString *st = str(status);
	onMain(^{
		gController.daStatus = st;
		[gController apply];
	});
	}
}

// ---- Global shortcuts: next and previous picture from anywhere (Carbon hot keys
// need no Accessibility permission). Each takes the first combination no other app
// holds; macOS's own shortcuts aren't reported, so the first choices avoid them.
static OSStatus hotkeyPressed(EventHandlerCallRef next, EventRef e, void *data) {
	EventHotKeyID hk;
	if (GetEventParameter(e, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof hk, NULL, &hk) == noErr)
		goSettingsAction(hk.id == 2 ? WCActionPrevious : WCActionNext, 0, 0);
	return noErr;
}

static void registerHotkeys(void) {
	static BOOL done;
	if (done) return;
	done = YES;
	EventTypeSpec type = {kEventClassKeyboard, kEventHotKeyPressed};
	InstallApplicationEventHandler(&hotkeyPressed, 1, &type, NULL, NULL);
	const UInt32 cao = controlKey | optionKey | cmdKey, ca = controlKey | optionKey;
	struct combo { UInt32 key, mods; NSString *name; };
	NSString * (^try)(UInt32, const struct combo *, int) = ^NSString *(UInt32 id, const struct combo *c, int n) {
		for (int i = 0; i < n; i++) {
			EventHotKeyRef ref;
			EventHotKeyID hk = {'WRot', id};
			if (RegisterEventHotKey(c[i].key, c[i].mods, hk, GetApplicationEventTarget(), 0, &ref) == noErr) return c[i].name;
		}
		return @"";
	};
	struct combo nexts[] = {{kVK_RightArrow, cao, @"⌃⌥⌘→"}, {kVK_ANSI_RightBracket, cao, @"⌃⌥⌘]"}, {kVK_PageDown, ca, @"⌃⌥Page Down"}};
	struct combo prevs[] = {{kVK_LeftArrow, cao, @"⌃⌥⌘←"}, {kVK_ANSI_LeftBracket, cao, @"⌃⌥⌘["}, {kVK_PageUp, ca, @"⌃⌥Page Up"}};
	NSString *n = try(1, nexts, 3), *p = try(2, prevs, 3);
	NSMutableArray *parts = [NSMutableArray array];
	if (n.length) [parts addObject:[n stringByAppendingString:@" next picture"]];
	if (p.length) [parts addObject:[p stringByAppendingString:@" previous"]];
	gHotkeyText = parts.count ? [@"Shortcuts from anywhere: " stringByAppendingString:[parts componentsJoinedByString:@", "]] : @"";
	goHotkeysRegistered((char *)n.UTF8String, (char *)p.UTF8String);
	if (gController.hotkeyLabel) {
		gController.hotkeyLabel.stringValue = gHotkeyText;
		gController.hotkeyLabel.hidden = gHotkeyText.length == 0;
	}
}

void wcInstallReopenHandlers(void) {
	onMain(^{
		[[NSAppleEventManager sharedAppleEventManager] setEventHandler:gController
		                                                   andSelector:@selector(handleReopen:withReplyEvent:)
		                                                 forEventClass:kCoreEventClass
		                                                    andEventID:kAEReopenApplication];
		[[NSDistributedNotificationCenter defaultCenter] addObserver:gController
		                                                    selector:@selector(showFromNotification:)
		                                                        name:kShowNotification
		                                                      object:nil];
		[[NSDistributedNotificationCenter defaultCenter] addObserver:gController
		                                                    selector:@selector(commandFromNotification:)
		                                                        name:kCommandNotification
		                                                      object:nil];
		registerHotkeys();
	});
}

void wcPostCommandToRunningInstance(const char *command) {
	@autoreleasepool {
	[[NSDistributedNotificationCenter defaultCenter] postNotificationName:kCommandNotification
	                                                               object:str(command)
	                                                             userInfo:nil
	                                                   deliverImmediately:YES];
	}
}

void wcPostShowToRunningInstance(void) {
	@autoreleasepool {
	[[NSDistributedNotificationCenter defaultCenter] postNotificationName:kShowNotification
	                                                               object:nil
	                                                             userInfo:nil
	                                                   deliverImmediately:YES];
	}
}

int wcAlert(const char *title, const char *message, const char *b1, const char *b2, const char *b3) {
	NSString *t = str(title), *m = str(message);
	NSMutableArray<NSString *> *buttons = [NSMutableArray array];
	if (b1) [buttons addObject:str(b1)];
	if (b2) [buttons addObject:str(b2)];
	if (b3) [buttons addObject:str(b3)];
	__block NSModalResponse r = NSAlertFirstButtonReturn;
	void (^show)(void) = ^{
		NSAlert *a = [[NSAlert alloc] init];
		a.messageText = t;
		a.informativeText = m;
		for (NSString *b in buttons) [a addButtonWithTitle:b];
		// the last button (Later, Cancel…) also answers to the Escape key
		if (buttons.count > 1) a.buttons.lastObject.keyEquivalent = @"\033";
		[NSApp activateIgnoringOtherApps:YES];
		r = [a runModal];
	};
	if ([NSThread isMainThread]) {
		show();
	} else {
		// Not a block on the main dispatch queue: while a main-queue block runs its
		// modal loop, the queue stalls, and with it every UI update and wallpaper
		// change until the alert is closed. A run-loop block doesn't have that problem.
		dispatch_semaphore_t done = dispatch_semaphore_create(0);
		CFRunLoopPerformBlock(CFRunLoopGetMain(), kCFRunLoopCommonModes, ^{
			show();
			dispatch_semaphore_signal(done);
		});
		CFRunLoopWakeUp(CFRunLoopGetMain());
		dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
	}
	if (r < NSAlertFirstButtonReturn) return (int)buttons.count; // closed another way (quit): the last button
	return (int)(r - NSAlertFirstButtonReturn) + 1;
}

// Ends an open alert so the app can quit (stopping the app during a modal loop
// would only stop the alert). Safe to call from any thread.
void wcAbortModal(void) {
	if (NSApp.modalWindow) [NSApp abortModal];
}

char *wcAppVersion(void) {
	NSString *v = [NSBundle.mainBundle objectForInfoDictionaryKey:@"CFBundleShortVersionString"];
	return strdup((v ?: @"").UTF8String);
}

char *wcBundlePath(void) { return strdup(NSBundle.mainBundle.bundlePath.UTF8String ?: ""); }

// ---- picture grid in the menu-bar menu ----

static const CGFloat kTileW = 86, kTileH = 54, kTileGap = 6, kGridPad = 14;
static const int kCols = 3;

@interface WCTile : NSButton
@property NSInteger index;
@end
@implementation WCTile
- (void)updateTrackingAreas {
	[super updateTrackingAreas];
	for (NSTrackingArea *t in self.trackingAreas) [self removeTrackingArea:t];
	[self addTrackingArea:[[NSTrackingArea alloc] initWithRect:self.bounds
	                                                   options:NSTrackingMouseEnteredAndExited | NSTrackingActiveAlways
	                                                     owner:self
	                                                  userInfo:nil]];
}
- (void)setHover:(BOOL)on {
	self.layer.borderWidth = on ? 2 : 0.5;
	self.layer.borderColor = (on ? NSColor.controlAccentColor : NSColor.separatorColor).CGColor;
}
- (void)mouseEntered:(NSEvent *)e { [self setHover:YES]; }
- (void)mouseExited:(NSEvent *)e { [self setHover:NO]; }
@end

@interface WCRecentGrid : NSView
@property(strong) NSMutableArray<WCTile *> *tiles;
@property(strong) NSMutableDictionary<NSString *, NSImage *> *thumbs;
@end

@implementation WCRecentGrid
- (instancetype)init {
	CGFloat w = kGridPad * 2 + kCols * kTileW + (kCols - 1) * kTileGap;
	CGFloat h = 3 * kTileH + 2 * kTileGap + 8;
	self = [super initWithFrame:NSMakeRect(0, 0, w, h)];
	self.tiles = [NSMutableArray array];
	self.thumbs = [NSMutableDictionary dictionary];
	for (int i = 0; i < 9; i++) {
		int r = i / kCols, c = i % kCols;
		NSRect f = NSMakeRect(kGridPad + c * (kTileW + kTileGap), h - 4 - (r + 1) * kTileH - r * kTileGap, kTileW, kTileH);
		WCTile *t = [[WCTile alloc] initWithFrame:f];
		t.index = i;
		t.bordered = NO;
		t.title = @"";
		t.imageScaling = NSImageScaleAxesIndependently;
		t.wantsLayer = YES;
		t.layer.cornerRadius = 5;
		t.layer.masksToBounds = YES;
		[t setHover:NO];
		t.target = self;
		t.action = @selector(clicked:);
		[self addSubview:t];
		[self.tiles addObject:t];
	}
	return self;
}

// A small aspect-filled copy, so the menu opens instantly and stays light.
- (NSImage *)thumbFor:(NSString *)path {
	NSImage *t = self.thumbs[path];
	if (t) return t;
	NSImage *src = smallCopy(path, 400);
	if (!src || src.size.width <= 0 || src.size.height <= 0) return nil;
	NSSize s = NSMakeSize(kTileW * 2, kTileH * 2);
	t = [[NSImage alloc] initWithSize:s];
	[t lockFocus];
	CGFloat scale = MAX(s.width / src.size.width, s.height / src.size.height);
	NSSize d = NSMakeSize(src.size.width * scale, src.size.height * scale);
	[src drawInRect:NSMakeRect((s.width - d.width) / 2, (s.height - d.height) / 2, d.width, d.height)
	       fromRect:NSZeroRect
	      operation:NSCompositingOperationCopy
	       fraction:1];
	[t unlockFocus];
	t.size = NSMakeSize(kTileW, kTileH);
	self.thumbs[path] = t;
	return t;
}

- (void)setPaths:(NSArray<NSString *> *)paths titles:(NSArray<NSString *> *)titles {
	NSMutableDictionary *keep = [NSMutableDictionary dictionary];
	for (NSUInteger i = 0; i < self.tiles.count; i++) {
		WCTile *t = self.tiles[i];
		NSString *p = i < paths.count ? paths[i] : nil;
		NSImage *img = p.length ? [self thumbFor:p] : nil;
		if (img) keep[p] = img;
		t.image = img;
		t.hidden = img == nil;
		NSString *title = i < titles.count ? titles[i] : @"";
		t.toolTip = i == 0 ? [title stringByAppendingString:@" (on your desktop now)"] : title;
		t.accessibilityLabel = t.toolTip;
		[t setHover:NO];
	}
	self.thumbs = keep; // forget pictures that left the grid
}

- (void)clicked:(WCTile *)t {
	BOOL option = (NSEvent.modifierFlags & NSEventModifierFlagOption) != 0;
	[self.enclosingMenuItem.menu cancelTracking];
	goRecentClicked((int)t.index, option ? 1 : 0);
}
@end

static WCRecentGrid *gRecentGrid;
static NSMenuItem *gRecentItem;

void wcSetRecent(const char *anchor, const char *paths, const char *titles) {
	@autoreleasepool {
	NSString *a = str(anchor);
	NSArray *ps = [str(paths) componentsSeparatedByString:@"\n"];
	NSArray *ts = [str(titles) componentsSeparatedByString:@"\n"];
	if (ps.count == 1 && [ps[0] length] == 0) ps = @[];
	onMain(^{
		id d = NSApp.delegate;
		Ivar iv = d ? class_getInstanceVariable([d class], "menu") : NULL;
		NSMenu *menu = iv ? object_getIvar(d, iv) : nil;
		if (!menu) return;
		NSMenuItem *label = nil;
		for (NSMenuItem *it in menu.itemArray) {
			if ([it.title isEqualToString:a]) { label = it; break; }
		}
		if (!label) return; // the menu isn't built yet; the next update will add the grid
		if (!gRecentItem) {
			gRecentGrid = [[WCRecentGrid alloc] init];
			gRecentItem = [[NSMenuItem alloc] init];
			gRecentItem.view = gRecentGrid;
		}
		if (gRecentItem.menu == nil) {
			[menu insertItem:gRecentItem atIndex:[menu indexOfItem:label] + 1];
		}
		[gRecentGrid setPaths:ps titles:ts];
		gRecentItem.hidden = ps.count == 0;
		label.hidden = ps.count == 0;
	});
	}
}

void wcSetPrayers(int on) {
	onMain(^{
		gController.prayers = on;
		[gController apply];
	});
}

// Keeps the General tab's info box checkbox in step (called by infobox_darwin.m on the main thread).
void wcInfoBoxChecked(int on) {
	if (gController.infoOn == on) return;
	gController.infoOn = on; // kept, as the window may not be built yet
	[gController apply];
}

// The box was moved: show the General tab again (called on the main thread).
void wcInfoMoveDone(void) { [gController showPane:(NSInteger)gController.panes.count - 1]; }

void wcInfoOpacity(double opacity) {
	gController.infoOpacity = opacity;
	[gController apply];
}
