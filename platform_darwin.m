#import <AppKit/AppKit.h>
#import <Network/Network.h>
#import <Security/Security.h>
#import <ServiceManagement/ServiceManagement.h>
#import <Vision/Vision.h>
#import <ImageIO/ImageIO.h>
#include <stdlib.h>
#include "platform_darwin.h"
#include "_cgo_export.h"

static NSString *const kService = @"com.jamalxcode.wallpaperrotator";

// ------------------------------------------------------------------ wallpaper

static NSURL *gCurrent = nil; // latest wallpaper, re-applied on Space switches
static id gSpaceObs = nil, gScreenObs = nil;
static int gMainOnly = 0;

void wpSetMainDisplayOnly(int on) { gMainOnly = on; }

// Main thread only. Applies url to every screen (or just the main one),
// skipping ones already showing it.
static NSString *applyToAllScreens(NSURL *url) {
	NSString *errMsg = nil;
	NSWorkspace *ws = [NSWorkspace sharedWorkspace];
	NSDictionary *opts = @{
		NSWorkspaceDesktopImageScalingKey : @(NSImageScaleProportionallyUpOrDown),
		NSWorkspaceDesktopImageAllowClippingKey : @YES,
	};
	NSArray<NSScreen *> *screens = [NSScreen screens];
	// screens[0] is always the display with the menu bar
	if (gMainOnly && screens.count > 1) screens = @[ screens.firstObject ];
	for (NSScreen *s in screens) {
		if ([[ws desktopImageURLForScreen:s] isEqual:url]) continue;
		NSError *e = nil;
		if (![ws setDesktopImageURL:url forScreen:s options:opts error:&e]) {
			errMsg = e.localizedDescription ?: @"unknown error";
		}
	}
	return errMsg;
}

char *wpSetWallpaper(const char *path) {
	@autoreleasepool {
	__block NSString *errMsg = nil;
	NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
	void (^work)(void) = ^{
		gCurrent = url;
		errMsg = applyToAllScreens(url);
	};
	if ([NSThread isMainThread]) work();
	else dispatch_sync(dispatch_get_main_queue(), work);
	return errMsg ? strdup(errMsg.UTF8String) : NULL;
	}
}

void wpStartSpaceWatcher(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gSpaceObs) return;
		void (^reapply)(NSNotification *) = ^(NSNotification *n) {
			// small delay: changes made mid-transition sometimes don't stick
			dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.3 * NSEC_PER_SEC)),
			               dispatch_get_main_queue(), ^{
				               if (gCurrent) applyToAllScreens(gCurrent);
			               });
		};
		gSpaceObs = [[[NSWorkspace sharedWorkspace] notificationCenter]
		    addObserverForName:NSWorkspaceActiveSpaceDidChangeNotification
		                object:nil
		                 queue:[NSOperationQueue mainQueue]
		            usingBlock:reapply];
		gScreenObs = [[NSNotificationCenter defaultCenter]
		    addObserverForName:NSApplicationDidChangeScreenParametersNotification
		                object:nil
		                 queue:[NSOperationQueue mainQueue]
		            usingBlock:reapply];
	});
}

// ------------------------------------------------------------------ system state

static int sLocked, sScreensAsleep, sLowPower, sExpensive, sOnline = 1;
static NSMutableArray *gMonitorObservers;
static nw_path_monitor_t gPathMonitor;

static void report(void) {
	goSystemState(sLocked, sScreensAsleep, sLowPower, sExpensive, sOnline);
}

void wpStartSystemMonitor(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gMonitorObservers) return;
		gMonitorObservers = [NSMutableArray array];
		NSNotificationCenter *ws = [[NSWorkspace sharedWorkspace] notificationCenter];
		NSDistributedNotificationCenter *dn = [NSDistributedNotificationCenter defaultCenter];
		NSOperationQueue *q = [NSOperationQueue mainQueue];
		void (^watch)(NSNotificationCenter *, NSString *, void (^)(void)) =
		    ^(NSNotificationCenter *c, NSString *name, void (^fn)(void)) {
			    [gMonitorObservers addObject:[c addObserverForName:name
			                                               object:nil
			                                                queue:q
			                                           usingBlock:^(NSNotification *n) {
				                                           fn();
				                                           report();
			                                           }]];
		    };
		watch(dn, @"com.apple.screenIsLocked", ^{ sLocked = 1; });
		watch(dn, @"com.apple.screenIsUnlocked", ^{ sLocked = 0; });
		watch(ws, NSWorkspaceScreensDidSleepNotification, ^{ sScreensAsleep = 1; });
		watch(ws, NSWorkspaceScreensDidWakeNotification, ^{ sScreensAsleep = 0; });
		watch(ws, NSWorkspaceWillSleepNotification, ^{ sScreensAsleep = 1; });
		watch(ws, NSWorkspaceDidWakeNotification, ^{ sScreensAsleep = 0; });
		watch([NSNotificationCenter defaultCenter], NSProcessInfoPowerStateDidChangeNotification, ^{
			sLowPower = NSProcessInfo.processInfo.lowPowerModeEnabled;
		});
		sLowPower = NSProcessInfo.processInfo.lowPowerModeEnabled;

		gPathMonitor = nw_path_monitor_create();
		nw_path_monitor_set_queue(gPathMonitor, dispatch_get_main_queue());
		nw_path_monitor_set_update_handler(gPathMonitor, ^(nw_path_t path) {
			sOnline = nw_path_get_status(path) == nw_path_status_satisfied;
			// "expensive" = cellular or a phone hotspot; "constrained" = Low Data Mode
			sExpensive = nw_path_is_expensive(path) || nw_path_is_constrained(path);
			report();
		});
		nw_path_monitor_start(gPathMonitor);
		report();
	});
}

// ------------------------------------------------------------------ login item

int wpLoginStatus(void) {
	@autoreleasepool {
	if (@available(macOS 13.0, *)) {
		switch (SMAppService.mainAppService.status) {
		case SMAppServiceStatusEnabled: return 1;
		case SMAppServiceStatusRequiresApproval: return 2;
		case SMAppServiceStatusNotFound: return 3;
		default: return 0;
		}
	}
	return 3;
	}
}

char *wpLoginSet(int on) {
	@autoreleasepool {
	if (@available(macOS 13.0, *)) {
		NSError *e = nil;
		BOOL ok = on ? [SMAppService.mainAppService registerAndReturnError:&e]
		             : [SMAppService.mainAppService unregisterAndReturnError:&e];
		if (!ok) return strdup((e.localizedDescription ?: @"unknown error").UTF8String);
		return NULL;
	}
	return strdup("Start at login needs macOS 13 or later");
	}
}

void wpOpenLoginItemsSettings(void) {
	if (@available(macOS 13.0, *)) {
		[SMAppService openSystemSettingsLoginItems];
	}
}

// ------------------------------------------------------------------ keychain

static NSMutableDictionary *kcQuery(const char *account) {
	return [@{
		(__bridge id)kSecClass : (__bridge id)kSecClassGenericPassword,
		(__bridge id)kSecAttrService : kService,
		(__bridge id)kSecAttrAccount : [NSString stringWithUTF8String:account],
	} mutableCopy];
}

int wpKeychainSet(const char *account, const char *secret) {
	@autoreleasepool {
	NSData *data = [[NSString stringWithUTF8String:secret] dataUsingEncoding:NSUTF8StringEncoding];
	NSMutableDictionary *q = kcQuery(account);
	OSStatus st = SecItemUpdate((__bridge CFDictionaryRef)q,
	                            (__bridge CFDictionaryRef) @{(__bridge id)kSecValueData : data});
	if (st == errSecItemNotFound) {
		q[(__bridge id)kSecValueData] = data;
		q[(__bridge id)kSecAttrLabel] = @"Wallpaper Rotator: DeviantArt client secret";
		st = SecItemAdd((__bridge CFDictionaryRef)q, NULL);
	}
	return (int)st;
	}
}

char *wpKeychainGet(const char *account) {
	@autoreleasepool {
	NSMutableDictionary *q = kcQuery(account);
	q[(__bridge id)kSecReturnData] = @YES;
	q[(__bridge id)kSecMatchLimit] = (__bridge id)kSecMatchLimitOne;
	CFTypeRef out = NULL;
	if (SecItemCopyMatching((__bridge CFDictionaryRef)q, &out) != errSecSuccess || !out) return NULL;
	NSData *data = (__bridge_transfer NSData *)out;
	NSString *s = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
	return s ? strdup(s.UTF8String) : NULL;
	}
}

void wpKeychainDelete(const char *account) {
	@autoreleasepool {
	SecItemDelete((__bridge CFDictionaryRef)kcQuery(account));
	}
}

// ------------------------------------------------------------------ Vision check

int wpVisionCheck(const char *path, double *humanArea, double *swimsuit, double *skull) {
	@autoreleasepool {
		*humanArea = *swimsuit = *skull = 0;
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		// Work on a ~1024px thumbnail: fast and plenty for this.
		CGImageSourceRef src = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
		if (!src) return 0;
		NSDictionary *opts = @{
			(__bridge id)kCGImageSourceCreateThumbnailFromImageAlways : @YES,
			(__bridge id)kCGImageSourceThumbnailMaxPixelSize : @1024,
			(__bridge id)kCGImageSourceCreateThumbnailWithTransform : @YES,
		};
		CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (__bridge CFDictionaryRef)opts);
		CFRelease(src);
		if (!img) return 0;

		VNDetectHumanRectanglesRequest *humans = [VNDetectHumanRectanglesRequest new];
		humans.upperBodyOnly = NO;
		VNClassifyImageRequest *classify = [VNClassifyImageRequest new];
		VNImageRequestHandler *h = [[VNImageRequestHandler alloc] initWithCGImage:img options:@{}];
		NSError *e = nil;
		BOOL ok = [h performRequests:@[ humans, classify ] error:&e];
		CGImageRelease(img);
		if (!ok) return 0;

		double area = 0;
		for (VNHumanObservation *o in humans.results) {
			if (o.confidence < 0.5) continue;
			area += o.boundingBox.size.width * o.boundingBox.size.height;
		}
		*humanArea = MIN(area, 1.0);
		for (VNClassificationObservation *c in classify.results) {
			if ([c.identifier isEqualToString:@"swimsuit"]) *swimsuit = c.confidence;
			if ([c.identifier isEqualToString:@"skull"]) *skull = c.confidence;
		}
		return 1;
	}
}

// ------------------------------------------------------------------ small copies

unsigned char *wpThumbRGBA(const char *path, int maxPx, int *w, int *h) {
	@autoreleasepool {
		*w = *h = 0;
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		CGImageSourceRef src = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
		if (!src) return NULL;
		NSDictionary *opts = @{
			(__bridge id)kCGImageSourceCreateThumbnailFromImageAlways : @YES,
			(__bridge id)kCGImageSourceThumbnailMaxPixelSize : @(maxPx),
			(__bridge id)kCGImageSourceCreateThumbnailWithTransform : @YES,
			(__bridge id)kCGImageSourceShouldCacheImmediately : @NO,
		};
		CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (__bridge CFDictionaryRef)opts);
		CFRelease(src);
		if (!img) return NULL;
		size_t iw = CGImageGetWidth(img), ih = CGImageGetHeight(img);
		unsigned char *buf = (iw && ih) ? calloc(iw * ih, 4) : NULL;
		if (buf) {
			CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
			CGContextRef ctx = CGBitmapContextCreate(buf, iw, ih, 8, iw * 4, cs,
			                                         kCGImageAlphaNoneSkipLast | kCGBitmapByteOrder32Big);
			CGColorSpaceRelease(cs);
			if (ctx) {
				CGContextDrawImage(ctx, CGRectMake(0, 0, iw, ih), img);
				CGContextRelease(ctx);
				*w = (int)iw;
				*h = (int)ih;
			} else {
				free(buf);
				buf = NULL;
			}
		}
		CGImageRelease(img);
		return buf;
	}
}

// ------------------------------------------------------------------ fit to the display

// The largest active display's size in pixels. CoreGraphics can answer from
// any thread (AppKit's NSScreen needs the main one).
static CGSize largestScreenPixels(void) {
	CGDirectDisplayID ids[16];
	uint32_t n = 0;
	CGSize best = CGSizeZero;
	if (CGGetActiveDisplayList(16, ids, &n) != kCGErrorSuccess) return best;
	for (uint32_t i = 0; i < n; i++) {
		CGDisplayModeRef m = CGDisplayCopyDisplayMode(ids[i]);
		if (!m) continue;
		CGSize px = CGSizeMake(CGDisplayModeGetPixelWidth(m), CGDisplayModeGetPixelHeight(m));
		CGDisplayModeRelease(m);
		if (px.width * px.height > best.width * best.height) best = px;
	}
	return best;
}

int wpFitToScreens(const char *path) {
	@autoreleasepool {
		CGSize scr = largestScreenPixels();
		if (scr.width < 1 || scr.height < 1) return 0;
		NSString *p = [NSString stringWithUTF8String:path];
		NSURL *url = [NSURL fileURLWithPath:p];
		CGImageSourceRef src = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
		if (!src) return -1;
		NSDictionary *props = (__bridge_transfer NSDictionary *)CGImageSourceCopyPropertiesAtIndex(src, 0, NULL);
		double w = [props[(__bridge id)kCGImagePropertyPixelWidth] doubleValue];
		double h = [props[(__bridge id)kCGImagePropertyPixelHeight] doubleValue];
		NSInteger orient = [props[(__bridge id)kCGImagePropertyOrientation] integerValue];
		if (orient >= 5 && orient <= 8) { double t = w; w = h; h = t; } // stored rotated
		// The wallpaper is scaled to fill the screen (cropping the overflow), so
		// the picture needs to cover it: scale by the larger of the two ratios.
		double scale = (w > 0 && h > 0) ? MAX(scr.width / w, scr.height / h) : 1;
		if (scale > 0.85) { // already about screen size (or smaller): leave it
			CFRelease(src);
			return 0;
		}
		NSDictionary *opts = @{
			(__bridge id)kCGImageSourceCreateThumbnailFromImageAlways : @YES,
			(__bridge id)kCGImageSourceThumbnailMaxPixelSize : @(ceil(MAX(w, h) * scale)),
			(__bridge id)kCGImageSourceCreateThumbnailWithTransform : @YES,
		};
		CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (__bridge CFDictionaryRef)opts);
		CFRelease(src);
		if (!img) return -1;
		NSString *tmp = [p stringByAppendingString:@".fit"];
		CGImageDestinationRef dst = CGImageDestinationCreateWithURL(
		    (__bridge CFURLRef)[NSURL fileURLWithPath:tmp], CFSTR("public.jpeg"), 1, NULL);
		BOOL ok = NO;
		if (dst) {
			CGImageDestinationAddImage(dst, img, (__bridge CFDictionaryRef) @{
				(__bridge id)kCGImageDestinationLossyCompressionQuality : @0.9
			});
			ok = CGImageDestinationFinalize(dst);
			CFRelease(dst);
		}
		CGImageRelease(img);
		if (!ok || rename(tmp.fileSystemRepresentation, path) != 0) {
			unlink(tmp.fileSystemRepresentation);
			return -1;
		}
		return 1;
	}
}

// The temperature unit the user chose, read the way the system formats one:
// 0 °C written for the current locale comes out in °F when that's the choice.
int wpUseFahrenheit(void) {
	@autoreleasepool {
		NSMeasurementFormatter *f = [NSMeasurementFormatter new];
		f.locale = NSLocale.autoupdatingCurrentLocale;
		NSMeasurement *zero = [[NSMeasurement alloc] initWithDoubleValue:0 unit:NSUnitTemperature.celsius];
		return [[f stringFromMeasurement:zero] containsString:@"F"];
	}
}

int wpUses12Hour(void) {
	@autoreleasepool {
		NSString *p = [NSDateFormatter dateFormatFromTemplate:@"j:mm" options:0 locale:NSLocale.autoupdatingCurrentLocale];
		return [p containsString:@"a"] || [p containsString:@"b"] || [p containsString:@"B"];
	}
}
