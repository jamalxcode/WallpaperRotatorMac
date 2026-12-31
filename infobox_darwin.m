// Desktop info box: a borderless window on the main display (in the middle, unless moved),
// just above the wallpaper (below desktop icons and every app window). It
// draws the clocks and the month itself and gets weather and prices as JSON
// from Go (infobox.go).
#import <Accelerate/Accelerate.h>
#import <Cocoa/Cocoa.h>
#import <ImageIO/ImageIO.h>
#include "settings_darwin.h"

void wcInfoBoxChecked(int on); // settings_darwin.m
void wcInfoMoveDone(void);
void wcInfoOpacity(double opacity);
extern void goInfoBoxMoved(double x, double y, double size);
extern void goSettingsAction(int action, int index, int value);

// Everything is drawn in this design size and scaled to the window.
static const CGFloat kW = 740, kH = 633, kPad = 28;
// The prayer line, under the time and weather; everything below it moves down by this much.
static const CGFloat kPrayerY = 106, kPrayerH = 64;
// Market rows: how many, their spacing, and where the footer starts below them.
static const NSUInteger kRows = 11;
static const CGFloat kRowY = 226, kRowPitch = 27, kFootRule = kRowY + kRows * kRowPitch + 14;
// Width the scale is worked out from (the box's first, wider design), so the narrower box is also smaller on screen.
static const CGFloat kScaleRefW = 828;
// Share of the display's width the box takes, and how dark the panel's shade is: over the blurred
// wallpaper, and on its own when the wallpaper can't be read.
static const CGFloat kScreenShare = 0.44, kPanelAlpha = 0.30, kPlainAlpha = 0.40;

// Parts of the box that open something when clicked.
typedef NS_ENUM(NSInteger, WCLink) { WCLinkClock, WCLinkWeather, WCLinkHeat, WCLinkVideo, WCLinkRadio, WCLinkReader, WCLinkNews, WCLinkChart, WCLinkAwake, WCLinkPrayer, WCLinkVPN };

@interface WCInfoView : NSView
@property(copy) NSDictionary *data;
// Click areas from the last draw, in design coordinates: @[ @(WCLink), NSValue(rect) ], plus the URL for a chart or the shield's tooltip.
@property(copy) NSArray *links;
@end

static void updateLinkWindows(void);

// A mini chart of the day's prices: a faint box and one line, scaled to the
// day's low and high, in the colour of the day's change. Nothing if no data.
static void drawSpark(id spark, NSRect box, NSColor *color) {
	if (![spark isKindOfClass:NSArray.class] || [spark count] < 2) return;
	NSArray *pts = spark;
	double lo = INFINITY, hi = -INFINITY;
	for (id v in pts) {
		if (![v isKindOfClass:NSNumber.class]) return;
		lo = MIN(lo, [v doubleValue]);
		hi = MAX(hi, [v doubleValue]);
	}
	[[NSColor colorWithWhite:0 alpha:0.25] setFill];
	NSBezierPath *frame = [NSBezierPath bezierPathWithRoundedRect:box xRadius:3 yRadius:3];
	[frame fill];
	[[NSColor colorWithWhite:1 alpha:0.35] setStroke];
	frame.lineWidth = 1;
	[frame stroke];
	NSRect in = NSInsetRect(box, 4, 3);
	double span = hi - lo;
	NSBezierPath *line = [NSBezierPath bezierPath];
	for (NSUInteger i = 0; i < pts.count; i++) {
		double f = span > 0 ? ([pts[i] doubleValue] - lo) / span : 0.5;
		// flipped view: higher prices are nearer the top (smaller y)
		NSPoint p = NSMakePoint(NSMinX(in) + in.size.width * i / (pts.count - 1), NSMaxY(in) - in.size.height * f);
		if (i == 0) [line moveToPoint:p];
		else [line lineToPoint:p];
	}
	line.lineWidth = 1.6;
	line.lineJoinStyle = NSLineJoinStyleRound;
	line.lineCapStyle = NSLineCapStyleRound;
	[NSGraphicsContext saveGraphicsState];
	NSShadow *sh = [NSShadow new]; // a dark edge so the line reads on bright pictures
	sh.shadowColor = [NSColor colorWithWhite:0 alpha:0.8];
	sh.shadowBlurRadius = 2;
	sh.shadowOffset = NSZeroSize;
	[sh set];
	[color setStroke];
	[line stroke];
	[NSGraphicsContext restoreGraphicsState];
}

@implementation WCInfoView
- (BOOL)isFlipped { return YES; }

static NSColor *primary(void) { return NSColor.whiteColor; }
static NSColor *secondary(void) { return [NSColor colorWithWhite:0.9 alpha:1]; } // solid, just a little greyer
static NSColor *upColor(void) { return [NSColor colorWithSRGBRed:0.42 green:0.66 blue:1.0 alpha:1]; }
static NSColor *downColor(void) { return [NSColor colorWithSRGBRed:0.96 green:0.70 blue:0.29 alpha:1]; }

static NSFont *font(CGFloat size, NSFontWeight w) { return [NSFont monospacedDigitSystemFontOfSize:size weight:w]; }

// A soft dark shadow under every character so text stands out on bright or busy wallpapers.
static NSShadow *textShadow(void) {
	static NSShadow *s;
	if (!s) {
		s = [NSShadow new];
		s.shadowColor = [NSColor colorWithWhite:0 alpha:0.95];
		s.shadowOffset = NSMakeSize(0, -1.5); // down (shadow offsets ignore the flipped view)
		s.shadowBlurRadius = 4;
	}
	return s;
}

static NSDictionary *attrs(NSFont *f, NSColor *c, CGFloat kern) {
	return @{
		NSFontAttributeName : f,
		NSForegroundColorAttributeName : c,
		NSKernAttributeName : @(kern),
		NSShadowAttributeName : textShadow()
	};
}

// Text is drawn twice so it reads on any picture: first a dark outline with a soft glow around it,
// then the solid fill on top. The outline is about 1 pt outside each letter whatever the font size.
static NSShadow *glow(void) {
	static NSShadow *s;
	if (!s) {
		s = [NSShadow new];
		s.shadowColor = [NSColor colorWithWhite:0 alpha:0.9];
		s.shadowOffset = NSMakeSize(0, -1);
		s.shadowBlurRadius = 6;
	}
	return s;
}

static NSDictionary *outlined(NSDictionary *a) {
	NSMutableDictionary *o = [a mutableCopy];
	CGFloat size = [(NSFont *)a[NSFontAttributeName] pointSize];
	o[NSStrokeColorAttributeName] = [NSColor colorWithWhite:0 alpha:0.8];
	o[NSStrokeWidthAttributeName] = @(MIN(14, 220 / MAX(size, 1))); // positive = outline only, % of size
	o[NSShadowAttributeName] = glow();
	return o;
}

static NSDictionary *filled(NSDictionary *a) {
	NSMutableDictionary *f = [a mutableCopy];
	[f removeObjectForKey:NSShadowAttributeName]; // the outline pass already casts it
	return f;
}

static void drawOutlined(NSString *s, NSRect r, NSDictionary *a) {
	NSStringDrawingOptions o = NSStringDrawingUsesLineFragmentOrigin | NSStringDrawingTruncatesLastVisibleLine;
	[s drawWithRect:r options:o attributes:outlined(a)];
	[s drawWithRect:r options:o attributes:filled(a)];
}

// Draws s with its top at y; align -1 left of x, 0 centred on x, 1 right of x. Returns its width.
static CGFloat text(NSString *s, CGFloat x, CGFloat y, int align, NSDictionary *a) {
	if (!s.length) return 0;
	NSSize sz = [s sizeWithAttributes:a];
	CGFloat left = align < 0 ? x : align == 0 ? x - sz.width / 2 : x - sz.width;
	[s drawAtPoint:NSMakePoint(left, y) withAttributes:outlined(a)];
	[s drawAtPoint:NSMakePoint(left, y) withAttributes:filled(a)];
	return sz.width;
}

// A soft white aura around a clickable emoji, following its shape, so it reads as a
// button on any picture: the emoji's own blurred shadow in white, laid down three times.
// (The coffee cup's is amber while the screen is kept on.)
static void aura(NSString *e, CGFloat cx, CGFloat y, NSDictionary *a, NSColor *color) {
	NSShadow *sh = [NSShadow new];
	sh.shadowColor = color;
	sh.shadowOffset = NSZeroSize;
	sh.shadowBlurRadius = 20;
	NSMutableDictionary *m = [a mutableCopy];
	m[NSShadowAttributeName] = sh;
	CGFloat left = cx - [e sizeWithAttributes:a].width / 2;
	for (int i = 0; i < 3; i++) [e drawAtPoint:NSMakePoint(left, y) withAttributes:m];
}

static NSString *str(NSDictionary *d, NSString *k);

// An emoji in shades of one colour instead of its own (white gives greys), sharp on Retina.
static NSImage *tinted(NSString *e, NSDictionary *a, NSColor *color) {
	static NSImage *last;
	static NSString *lastKey;
	NSSize sz = [e sizeWithAttributes:a];
	NSString *key = [NSString stringWithFormat:@"%@ %@ %@", e, NSStringFromSize(sz), color];
	if ([key isEqualToString:lastKey]) return last;
	const CGFloat k = 4;
	NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL
	                                                                pixelsWide:(NSInteger)ceil(sz.width * k)
	                                                                pixelsHigh:(NSInteger)ceil(sz.height * k)
	                                                             bitsPerSample:8
	                                                           samplesPerPixel:4
	                                                                  hasAlpha:YES
	                                                                  isPlanar:NO
	                                                            colorSpaceName:NSDeviceRGBColorSpace
	                                                               bytesPerRow:0
	                                                              bitsPerPixel:32];
	if (!rep) return nil;
	rep.size = sz;
	[NSGraphicsContext saveGraphicsState];
	NSGraphicsContext.currentContext = [NSGraphicsContext graphicsContextWithBitmapImageRep:rep];
	[e drawAtPoint:NSZeroPoint withAttributes:filled(a)];
	[NSGraphicsContext restoreGraphicsState];
	CGFloat c[3] = {color.redComponent, color.greenComponent, color.blueComponent};
	for (NSInteger y = 0; y < rep.pixelsHigh; y++) {
		unsigned char *p = rep.bitmapData + y * rep.bytesPerRow;
		for (NSInteger x = 0; x < rep.pixelsWide; x++, p += 4) {
			CGFloat light = 0.30 * p[0] + 0.59 * p[1] + 0.11 * p[2]; // never more than the alpha, as the colours are premultiplied
			for (int i = 0; i < 3; i++) p[i] = light * c[i];
		}
	}
	NSImage *img = [[NSImage alloc] initWithSize:sz];
	[img addRepresentation:rep];
	last = img, lastKey = key;
	return img;
}

// The VPN shield: grey with a white glow while off, amber with three dots while it's
// changing, green with a tick while on. Without ExpressVPN: grey with a blue download arrow.
static void drawShield(NSString *e, CGFloat cx, CGFloat top, NSDictionary *a, NSString *state) {
	BOOL on = [state isEqualToString:@"on"], missing = [state isEqualToString:@"missing"], off = missing || [state isEqualToString:@"off"];
	NSColor *green = [NSColor colorWithSRGBRed:0.13 green:0.70 blue:0.34 alpha:1], *amber = [NSColor colorWithSRGBRed:0.95 green:0.60 blue:0.10 alpha:1];
	NSSize sz = [e sizeWithAttributes:a];
	NSImage *shield = tinted(e, a, on ? [NSColor colorWithSRGBRed:0.45 green:1 blue:0.62 alpha:1] : off ? [NSColor colorWithSRGBRed:1 green:1 blue:1 alpha:1] : [NSColor colorWithSRGBRed:1 green:0.80 blue:0.40 alpha:1]);
	[NSGraphicsContext saveGraphicsState];
	NSShadow *glow = [NSShadow new];
	glow.shadowColor = on ? green : off ? NSColor.whiteColor : amber;
	glow.shadowOffset = NSZeroSize;
	glow.shadowBlurRadius = 20;
	[glow set];
	for (int i = 0; i < 3; i++)
		[shield drawInRect:NSMakeRect(cx - sz.width / 2, top, sz.width, sz.height) fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1 respectFlipped:YES hints:nil];
	[NSGraphicsContext restoreGraphicsState];
	if (off && !missing) return;
	CGFloat u = sz.width / 50, r = 10 * u; // the badge at its lower right
	NSPoint c = NSMakePoint(cx + 13 * u, top + sz.height - 17 * u);
	NSBezierPath *disc = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(c.x - r, c.y - r, 2 * r, 2 * r)];
	[(on ? green : missing ? [NSColor colorWithSRGBRed:0.16 green:0.47 blue:0.96 alpha:1] : amber) setFill];
	[disc fill];
	[NSColor.whiteColor set];
	disc.lineWidth = 1.5 * u;
	[disc stroke];
	if (on) {
		NSBezierPath *tick = [NSBezierPath bezierPath];
		[tick moveToPoint:NSMakePoint(c.x - 4.6 * u, c.y + 0.2 * u)];
		[tick lineToPoint:NSMakePoint(c.x - 1.4 * u, c.y + 3.6 * u)];
		[tick lineToPoint:NSMakePoint(c.x + 4.8 * u, c.y - 3.6 * u)];
		tick.lineWidth = 2.6 * u;
		tick.lineCapStyle = NSLineCapStyleRound;
		tick.lineJoinStyle = NSLineJoinStyleRound;
		[tick stroke];
	} else if (missing) { // a download arrow
		NSBezierPath *arrow = [NSBezierPath bezierPath];
		[arrow moveToPoint:NSMakePoint(c.x, c.y - 5 * u)];
		[arrow lineToPoint:NSMakePoint(c.x, c.y + 4.6 * u)];
		[arrow moveToPoint:NSMakePoint(c.x - 4.2 * u, c.y + 0.6 * u)];
		[arrow lineToPoint:NSMakePoint(c.x, c.y + 4.8 * u)];
		[arrow lineToPoint:NSMakePoint(c.x + 4.2 * u, c.y + 0.6 * u)];
		arrow.lineWidth = 2.6 * u;
		arrow.lineCapStyle = NSLineCapStyleRound;
		arrow.lineJoinStyle = NSLineJoinStyleRound;
		[arrow stroke];
	} else {
		for (int i = -1; i <= 1; i++) [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(c.x + 5 * i * u - 1.6 * u, c.y - 1.6 * u, 3.2 * u, 3.2 * u)] fill];
	}
}

static NSString *vpnTip(NSDictionary *d) {
	NSString *state = str(d, @"vpn"), *place = str(d, @"vpnPlace");
	if ([state isEqualToString:@"missing"]) return @"ExpressVPN isn't installed. Click to download it";
	if ([state isEqualToString:@"off"]) return @"ExpressVPN is off. Click to connect";
	if ([state isEqualToString:@"connecting"]) return @"ExpressVPN is connecting. Click to stop";
	if ([state isEqualToString:@"disconnecting"]) return @"ExpressVPN is disconnecting";
	return [NSString stringWithFormat:@"ExpressVPN is on%@%@. Click to disconnect", place.length ? @" · " : @"", place];
}

// The coffee cup emoji without its coffee and steam, for Keep Screen On being off: the
// inside of the cup is painted over the coffee. Places are in points of the 46 pt
// emoji (50 wide), from its top left. Drawn once per size, sharp on Retina.
static NSImage *emptyCup(NSDictionary *a) {
	static NSImage *last;
	static NSSize lastSize;
	NSString *e = @"☕";
	NSSize sz = [e sizeWithAttributes:a];
	if (last && NSEqualSizes(sz, lastSize)) return last;
	const CGFloat k = 4, u = sz.width / 50;
	NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL
	                                                                pixelsWide:(NSInteger)ceil(sz.width * k)
	                                                                pixelsHigh:(NSInteger)ceil(sz.height * k)
	                                                             bitsPerSample:8
	                                                           samplesPerPixel:4
	                                                                  hasAlpha:YES
	                                                                  isPlanar:NO
	                                                            colorSpaceName:NSDeviceRGBColorSpace
	                                                               bytesPerRow:0
	                                                              bitsPerPixel:32];
	if (!rep) return nil;
	rep.size = sz;
	NSRect (^oval)(CGFloat, CGFloat, CGFloat, CGFloat) = ^(CGFloat x, CGFloat y, CGFloat rx, CGFloat ry) {
		return NSMakeRect((x - rx) * u, sz.height - (y + ry) * u, 2 * rx * u, 2 * ry * u);
	};
	[NSGraphicsContext saveGraphicsState];
	NSGraphicsContext.currentContext = [NSGraphicsContext graphicsContextWithBitmapImageRep:rep];
	[e drawAtPoint:NSZeroPoint withAttributes:filled(a)];

	// the steam above the rim
	[NSGraphicsContext saveGraphicsState];
	NSBezierPath *above = [NSBezierPath bezierPathWithRect:NSMakeRect(12 * u, sz.height - 19 * u, 24 * u, 19 * u)];
	[above appendBezierPathWithOvalInRect:oval(24.3, 20.2, 15.6, 6.1)];
	above.windingRule = NSWindingRuleEvenOdd;
	[above addClip];
	NSRectFillUsingOperation(NSMakeRect(0, sz.height - 19 * u, sz.width, 19 * u), NSCompositingOperationClear);
	[NSGraphicsContext restoreGraphicsState];

	// the inside: a wall that darkens towards the bottom, and the bottom itself
	NSBezierPath *inside = [NSBezierPath bezierPathWithOvalInRect:oval(24.1, 20.4, 13.9, 5.35)];
	[inside addClip];
	[[[NSGradient alloc] initWithStartingColor:[NSColor colorWithSRGBRed:0.66 green:0.65 blue:0.63 alpha:1]
	                               endingColor:[NSColor colorWithSRGBRed:0.30 green:0.29 blue:0.28 alpha:1]] drawInBezierPath:inside angle:-90];
	NSBezierPath *bottom = [NSBezierPath bezierPathWithOvalInRect:oval(24.1, 25.2, 8.6, 3.4)];
	[[[NSGradient alloc] initWithStartingColor:[NSColor colorWithSRGBRed:0.50 green:0.49 blue:0.48 alpha:1]
	                               endingColor:[NSColor colorWithSRGBRed:0.66 green:0.65 blue:0.63 alpha:1]] drawInBezierPath:bottom angle:-90];
	[NSGraphicsContext restoreGraphicsState];
	NSImage *img = [[NSImage alloc] initWithSize:sz];
	[img addRepresentation:rep];
	last = img;
	lastSize = sz;
	return img;
}

// Three wisps of steam rising from the coffee, fading out at the top. x is the middle,
// y the coffee's surface, u the size (1 = the 46 pt emoji).
static void steam(CGFloat x, CGFloat y, CGFloat u) {
	static const CGFloat wisps[3][3] = {{-6.5, 22, 0.4}, {0, 29, 2.6}, {6.5, 23, 0.9}}; // place, height, phase
	NSBezierPath *path = [NSBezierPath bezierPath];
	path.windingRule = NSWindingRuleNonZero;
	for (int w = 0; w < 3; w++) {
		for (int i = 0; i <= 60; i++) {
			CGFloat t = i / 60.0, rad = (0.5 + 1.1 * sin(M_PI * MIN(1, t * 1.1))) * u;
			CGFloat px = x + (wisps[w][0] + 2.1 * sin(2 * M_PI * t * 1.15 + wisps[w][2])) * u, py = y - wisps[w][1] * t * u;
			[path appendBezierPathWithOvalInRect:NSMakeRect(px - rad, py - rad, 2 * rad, 2 * rad)];
		}
	}
	[NSGraphicsContext saveGraphicsState];
	NSShadow *soft = [NSShadow new];
	soft.shadowColor = [NSColor colorWithWhite:1 alpha:0.7];
	soft.shadowOffset = NSZeroSize;
	soft.shadowBlurRadius = 3;
	[soft set];
	CGContextRef cx = NSGraphicsContext.currentContext.CGContext;
	CGContextBeginTransparencyLayer(cx, NULL); // one shadow for the faded wisps
	[path addClip];
	NSGradient *fade = [[NSGradient alloc] initWithColorsAndLocations:[NSColor colorWithWhite:1 alpha:0], 0.0,
	                                                                  [NSColor colorWithWhite:1 alpha:0.9], 0.45,
	                                                                  [NSColor colorWithWhite:1 alpha:0.55], 1.0, nil];
	[fade drawInRect:NSMakeRect(x - 12 * u, y - 31 * u, 24 * u, 33 * u) angle:90];
	CGContextEndTransparencyLayer(cx);
	[NSGraphicsContext restoreGraphicsState];
}

// Values from the JSON, ignoring nulls and wrong types.
static NSString *str(NSDictionary *d, NSString *k) {
	id v = d[k];
	return [v isKindOfClass:NSString.class] ? v : @"";
}

static NSArray *prayers(NSDictionary *d) {
	NSArray *p = d[@"prayers"];
	return [p isKindOfClass:NSArray.class] && p.count ? p : nil;
}

// The box's height: taller with the prayer line.
static CGFloat boxHeight(NSDictionary *d) { return prayers(d) ? kH + kPrayerH : kH; }

// The day's prayers in one row. The one whose time it is sits on a blue highlight whose
// edge is a Gaussian blur (the next one's time turns amber in its last minutes); the others get a wide dark
// shadow, on top of the usual outline, so they read on any picture.
static void drawPrayers(NSArray *list, NSString *place) {
	NSShadow *shade = [NSShadow new];
	shade.shadowColor = [NSColor colorWithWhite:0 alpha:1];
	shade.shadowOffset = NSMakeSize(0, -2);
	shade.shadowBlurRadius = 14;
	// a see-through green band behind the whole row
	[[NSColor colorWithSRGBRed:0.16 green:0.70 blue:0.38 alpha:0.30] setFill];
	[[NSBezierPath bezierPathWithRoundedRect:NSMakeRect(kPad - 8, kPrayerY + 3, kW - 2 * kPad + 16, kPrayerH - 6) xRadius:8 yRadius:8] fill];
	CGFloat colW = (kW - 2 * kPad) / list.count, y = kPrayerY + 13;
	for (NSUInteger i = 0; i < list.count; i++) {
		NSDictionary *p = list[i];
		if (![p isKindOfClass:NSDictionary.class]) continue;
		BOOL current = [p[@"now"] boolValue], soon = [p[@"soon"] boolValue];
		NSString *name = str(p, @"name"), *time = str(p, @"time");
		NSDictionary *na = attrs(font(18, current ? NSFontWeightSemibold : NSFontWeightRegular), current ? primary() : secondary(), 0.3);
		NSDictionary *ta = attrs(font(18, current ? NSFontWeightBold : NSFontWeightSemibold),
		                         soon ? [NSColor colorWithSRGBRed:1 green:0.80 blue:0.36 alpha:1] : primary(), 0.3);
		CGFloat nameW = [name sizeWithAttributes:na].width, timeW = [time sizeWithAttributes:ta].width, gap = 7;
		CGFloat w = nameW + gap + timeW, x = kPad + colW * (i + 0.5) - w / 2;
		if (current) {
			NSColor *blue = [NSColor colorWithSRGBRed:0.24 green:0.45 blue:0.78 alpha:1];
			NSBezierPath *spot = [NSBezierPath bezierPathWithRoundedRect:NSMakeRect(x - 7, y - 1, w + 14, 24) xRadius:12 yRadius:12];
			[NSGraphicsContext saveGraphicsState];
			[shade set]; // lifts it off the picture
			[blue setFill];
			[spot fill];
			NSShadow *blur = [NSShadow new];
			blur.shadowColor = blue;
			blur.shadowOffset = NSZeroSize;
			blur.shadowBlurRadius = 16;
			[blur set];
			for (int n = 0; n < 3; n++) [spot fill]; // stacked, so the blur is dense at the edge before it fades
			[NSGraphicsContext restoreGraphicsState];
		} else {
			NSMutableDictionary *ns = [filled(na) mutableCopy], *ts = [filled(ta) mutableCopy];
			ns[NSShadowAttributeName] = ts[NSShadowAttributeName] = shade;
			for (int n = 0; n < 2; n++) {
				[name drawAtPoint:NSMakePoint(x, y) withAttributes:ns];
				[time drawAtPoint:NSMakePoint(x + nameW + gap, y) withAttributes:ts];
			}
		}
		text(name, x, y, -1, na);
		text(time, x + nameW + gap, y, -1, ta);
	}
	// where the times are for and its flag, small underneath
	if (place.length > 2)
		text([@"Prayer times · " stringByAppendingString:place], kW / 2, kPrayerY + 41, 0, attrs(font(12, NSFontWeightRegular), secondary(), 0.3));
}

static void rule(CGFloat y) {
	[NSGraphicsContext saveGraphicsState];
	[textShadow() set];
	[[NSColor colorWithWhite:1 alpha:0.55] setFill];
	NSRectFillUsingOperation(NSMakeRect(kPad, y, kW - 2 * kPad, 1), NSCompositingOperationSourceOver);
	[NSGraphicsContext restoreGraphicsState];
}

// The clocks and date follow the Mac's region settings (System Settings → General →
// Date & Time and Language & Region): 12- or 24-hour time and the date's order. Names
// stay in English to match the rest of the box. Read at each drawing, so a change
// shows within a minute.
int wpUses12Hour(void); // platform_darwin.m
static BOOL uses12Hour(void) { return wpUses12Hour() != 0; }

static NSString *datePattern(void) {
	// Only the order of day, month and year is taken from the region (its own
	// punctuation and characters such as 年 wouldn't fit the English names).
	NSString *p = [NSDateFormatter dateFormatFromTemplate:@"dMMMyyyy" options:0 locale:NSLocale.autoupdatingCurrentLocale];
	NSUInteger d = [p rangeOfString:@"d"].location, m = [p rangeOfString:@"M"].location, y = [p rangeOfString:@"y"].location;
	if (d == NSNotFound || m == NSNotFound || y == NSNotFound) return @"EEE d MMM yyyy";
	if (y < m && y < d) return @"EEE yyyy MMM d";
	if (m < d) return @"EEE MMM d yyyy";
	return @"EEE d MMM yyyy";
}

static NSString *timeIn(NSTimeZone *tz, NSDate *now) {
	NSDateFormatter *f = [NSDateFormatter new];
	f.locale = [NSLocale localeWithLocaleIdentifier:@"en_US_POSIX"];
	f.timeZone = tz;
	f.dateFormat = uses12Hour() ? @"h:mm a" : @"HH:mm";
	return [f stringFromDate:now];
}

// One month as a compact grid: name, weekday letters, then six rows of days,
// separated by faint dotted lines. today = day to highlight (0 = none).
static void drawMonth(NSCalendar *cal, NSDate *first, NSInteger today, CGFloat x0, CGFloat width, NSDateFormatter *df) {
	const CGFloat top = 196, headY = 222, gridTop = 218, headH = 24, rowH = 31.5;
	CGFloat cellW = width / 7;
	df.dateFormat = @"MMMM yyyy";
	text([df stringFromDate:first].uppercaseString, x0, top, -1, attrs(font(13, NSFontWeightMedium), primary(), 0.8));

	// Grid: dotted lines between columns, under the weekday row (a little
	// stronger) and between weeks. A soft dark edge keeps them visible on
	// bright pictures.
	CGFloat bottom = gridTop + headH + 6 * rowH;
	NSBezierPath *grid = [NSBezierPath bezierPath];
	for (int col = 1; col < 7; col++) {
		[grid moveToPoint:NSMakePoint(round(x0 + col * cellW) + 0.5, gridTop)];
		[grid lineToPoint:NSMakePoint(round(x0 + col * cellW) + 0.5, bottom)];
	}
	for (int row = 1; row < 6; row++) {
		CGFloat y = round(gridTop + headH + row * rowH) + 0.5;
		[grid moveToPoint:NSMakePoint(x0, y)];
		[grid lineToPoint:NSMakePoint(x0 + width, y)];
	}
	NSBezierPath *head = [NSBezierPath bezierPath];
	[head moveToPoint:NSMakePoint(x0, round(gridTop + headH) + 0.5)];
	[head lineToPoint:NSMakePoint(x0 + width, round(gridTop + headH) + 0.5)];
	CGFloat dots[] = {1, 2.5};
	[NSGraphicsContext saveGraphicsState];
	NSShadow *edge = [NSShadow new];
	edge.shadowColor = [NSColor colorWithWhite:0 alpha:0.6];
	edge.shadowBlurRadius = 1.5;
	edge.shadowOffset = NSZeroSize;
	[edge set];
	for (NSBezierPath *p in @[ grid, head ]) {
		p.lineWidth = 1;
		[p setLineDash:dots count:2 phase:0];
		[[NSColor colorWithWhite:1 alpha:p == head ? 0.6 : 0.38] setStroke];
		[p stroke];
	}
	[NSGraphicsContext restoreGraphicsState];

	NSArray *days = @[ @"S", @"M", @"T", @"W", @"T", @"F", @"S" ];
	for (int i = 0; i < 7; i++)
		text(days[i], x0 + cellW * (i + 0.5), headY + 2, 0, attrs(font(12, NSFontWeightRegular), secondary(), 0));
	NSInteger offset = [cal component:NSCalendarUnitWeekday fromDate:first] - 1;
	NSInteger count = [cal rangeOfUnit:NSCalendarUnitDay inUnit:NSCalendarUnitMonth forDate:first].length;
	for (NSInteger day = 1; day <= count; day++) {
		NSInteger slot = offset + day - 1, col = slot % 7, row = slot / 7;
		CGFloat cellX = x0 + cellW * col, cellY = gridTop + headH + rowH * row;
		BOOL isToday = day == today;
		if (isToday) {
			[[NSColor colorWithSRGBRed:0.30 green:0.50 blue:0.78 alpha:0.95] setFill];
			[[NSBezierPath bezierPathWithRoundedRect:NSInsetRect(NSMakeRect(cellX, cellY, cellW, rowH), 1.5, 2.5) xRadius:5 yRadius:5] fill];
		}
		text([NSString stringWithFormat:@"%ld", (long)day], cellX + cellW / 2, cellY + (rowH - 17) / 2, 0,
		     attrs(font(13, isToday ? NSFontWeightBold : NSFontWeightRegular), primary(), 0));
	}
}

// How bright the wallpaper is behind a part of the screen, 0 (black) to 1 (white), or -1 if
// unknown. The wallpaper is set to fill the display (cropped, not stretched), so the screen rect
// maps back onto the picture the same way. Kept per picture and rect, as it only changes with them.
static CGFloat wallpaperBrightness(NSString *file, NSScreen *screen, NSRect onScreen) {
	static NSString *lastKey;
	static CGFloat last = -1;
	// The file Go just set is used first: macOS may not report the new wallpaper yet when the box redraws.
	NSURL *url = file.length ? [NSURL fileURLWithPath:file]
	                         : (screen ? [[NSWorkspace sharedWorkspace] desktopImageURLForScreen:screen] : nil);
	if (!screen) return -1;
	if (!url.isFileURL) return -1;
	NSString *key = [NSString stringWithFormat:@"%@|%@|%@", url.path, NSStringFromRect(onScreen), NSStringFromRect(screen.frame)];
	if ([key isEqualToString:lastKey]) return last;

	CGFloat result = -1;
	CGImageSourceRef src = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
	if (src) {
		NSDictionary *o = @{
			(id)kCGImageSourceCreateThumbnailFromImageAlways : @YES,
			(id)kCGImageSourceCreateThumbnailWithTransform : @YES,
			(id)kCGImageSourceThumbnailMaxPixelSize : @512,
		};
		CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (__bridge CFDictionaryRef)o);
		CFRelease(src);
		if (img) {
			size_t iw = CGImageGetWidth(img), ih = CGImageGetHeight(img);
			NSRect sf = screen.frame;
			// picture pixels per screen point when filling: the smaller ratio (the other side is cropped)
			CGFloat k = MIN(iw / sf.size.width, ih / sf.size.height);
			if (k > 0) {
				CGFloat ox = (iw - sf.size.width * k) / 2, oy = (ih - sf.size.height * k) / 2;
				CGRect crop = CGRectMake(ox + (NSMinX(onScreen) - NSMinX(sf)) * k,
				                         // CGImage rows run top-down; screen y runs bottom-up
				                         oy + (NSMaxY(sf) - NSMaxY(onScreen)) * k, onScreen.size.width * k,
				                         onScreen.size.height * k);
				crop = CGRectIntersection(CGRectIntegral(crop), CGRectMake(0, 0, iw, ih));
				CGImageRef part = CGRectIsEmpty(crop) ? NULL : CGImageCreateWithImageInRect(img, crop);
				if (part) {
					size_t w = MAX(1, MIN(64, (size_t)crop.size.width)), h = MAX(1, MIN(16, (size_t)crop.size.height));
					CGColorSpaceRef gray = CGColorSpaceCreateDeviceGray();
					CGContextRef cx = CGBitmapContextCreate(NULL, w, h, 8, w, gray, (CGBitmapInfo)kCGImageAlphaNone);
					CGColorSpaceRelease(gray);
					if (cx) {
						CGContextSetInterpolationQuality(cx, kCGInterpolationMedium);
						CGContextDrawImage(cx, CGRectMake(0, 0, w, h), part);
						const uint8_t *px = CGBitmapContextGetData(cx);
						double sum = 0;
						for (size_t i = 0; i < w * h; i++) sum += px[i];
						result = sum / (w * h) / 255.0;
						CGContextRelease(cx);
					}
					CGImageRelease(part);
				}
			}
			CGImageRelease(img);
		}
	}
	lastKey = key;
	last = result;
	return result;
}

// The whole wallpaper, small and blurred like frosted glass, for the panel's cloudy background; nil if
// it can't be read. Kept until the picture changes.
static CGImageRef cloudyWallpaper(NSString *file, NSScreen *screen) {
	static NSString *lastPath;
	static CGImageRef last;
	NSURL *url = file.length ? [NSURL fileURLWithPath:file]
	                         : (screen ? [[NSWorkspace sharedWorkspace] desktopImageURLForScreen:screen] : nil);
	if (!url.isFileURL) return NULL;
	if (last && [url.path isEqualToString:lastPath]) return last;
	CGImageRelease(last);
	last = NULL;
	lastPath = url.path;
	CGImageSourceRef src = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
	if (!src) return NULL;
	NSDictionary *o = @{
		(id)kCGImageSourceCreateThumbnailFromImageAlways : @YES,
		(id)kCGImageSourceCreateThumbnailWithTransform : @YES,
		(id)kCGImageSourceThumbnailMaxPixelSize : @512,
	};
	CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (__bridge CFDictionaryRef)o);
	CFRelease(src);
	if (!img) return NULL;
	size_t w = CGImageGetWidth(img), h = CGImageGetHeight(img);
	CGColorSpaceRef rgb = CGColorSpaceCreateWithName(kCGColorSpaceDisplayP3); // keeps a wide-colour picture's colours
	CGContextRef cx = CGBitmapContextCreate(NULL, w, h, 8, w * 4, rgb, (CGBitmapInfo)kCGImageAlphaNoneSkipLast);
	CGColorSpaceRelease(rgb);
	if (cx) {
		CGContextDrawImage(cx, CGRectMake(0, 0, w, h), img);
		uint32_t k = 2 * (uint32_t)round(MAX(w, h) * 0.013) + 1; // two tents this wide come close to a Gaussian blur
		void *px = CGBitmapContextGetData(cx), *tmp = malloc(w * h * 4);
		vImage_Buffer a = {px, h, w, w * 4}, b = {tmp, h, w, w * 4};
		if (tmp && vImageTentConvolve_ARGB8888(&a, &b, NULL, 0, 0, k, k, NULL, kvImageEdgeExtend) == kvImageNoError &&
		    vImageTentConvolve_ARGB8888(&b, &a, NULL, 0, 0, k, k, NULL, kvImageEdgeExtend) == kvImageNoError)
			last = CGBitmapContextCreateImage(cx);
		free(tmp);
		CGContextRelease(cx);
	}
	CGImageRelease(img);
	return last;
}

// Fills the panel with the blurred wallpaper that lies behind it (at onScreen); NO if it isn't known.
static BOOL drawCloud(NSBezierPath *panel, NSString *file, NSScreen *screen, NSRect onScreen) {
	CGImageRef img = screen ? cloudyWallpaper(file, screen) : NULL;
	NSRect sf = screen.frame, box = panel.bounds;
	if (!img || sf.size.width <= 0 || sf.size.height <= 0 || onScreen.size.width <= 0) return NO;
	// The wallpaper fills the display, cropped: place all of it where it is on screen, in the box's own units.
	CGFloat iw = CGImageGetWidth(img), ih = CGImageGetHeight(img);
	CGFloat grow = MAX(sf.size.width / iw, sf.size.height / ih), unit = box.size.width / onScreen.size.width;
	CGFloat w = iw * grow, h = ih * grow;
	NSRect at = NSMakeRect((NSMidX(sf) - w / 2 - NSMinX(onScreen)) * unit, (NSMaxY(onScreen) - NSMidY(sf) - h / 2) * unit, w * unit, h * unit);
	[NSGraphicsContext saveGraphicsState];
	NSGraphicsContext.currentContext.imageInterpolation = NSImageInterpolationHigh;
	[panel addClip];
	NSImage *cloud = [[NSImage alloc] initWithCGImage:img size:NSMakeSize(iw, ih)];
	[cloud drawInRect:at fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1 respectFlipped:YES hints:nil];
	[NSGraphicsContext restoreGraphicsState];
	return YES;
}

- (void)drawRect:(NSRect)dirty {
	NSDate *now = [NSDate date];
	NSDictionary *d = self.data ?: @{};

	NSBezierPath *panel = [NSBezierPath bezierPathWithRoundedRect:NSMakeRect(0, 0, kW, boxHeight(d)) xRadius:26 yRadius:26];
	BOOL cloud = drawCloud(panel, str(d, @"pictureFile"), self.window.screen, self.window.frame);
	[[NSColor colorWithSRGBRed:0.07 green:0.075 blue:0.09 alpha:cloud ? kPanelAlpha : kPlainAlpha] setFill];
	[panel fill];
	NSBezierPath *rim = [NSBezierPath bezierPathWithRoundedRect:NSInsetRect(panel.bounds, 0.5, 0.5) xRadius:25.5 yRadius:25.5];
	[[NSColor colorWithWhite:1 alpha:0.22] setStroke]; // a glassy edge
	[rim stroke];

	// ---- Local time, date and weather
	NSMutableArray *links = [NSMutableArray array];
	__block CGFloat down = 0; // how far the rest has moved down, for the prayer line
	void (^link)(WCLink, NSRect) = ^(WCLink kind, NSRect r) {
		[links addObject:@[ @(kind), [NSValue valueWithRect:NSOffsetRect(NSInsetRect(r, -8, -4), 0, down)] ]];
	};
	CGFloat timeW =
	    text(timeIn(NSTimeZone.localTimeZone, now), kPad - 2, 18, -1, attrs(font(46, NSFontWeightSemibold), primary(), 0.5));
	NSDateFormatter *df = [NSDateFormatter new];
	df.locale = [NSLocale localeWithLocaleIdentifier:@"en_GB"];
	df.dateFormat = datePattern();
	NSString *city = str(d, @"city");
	NSString *date = [df stringFromDate:now].uppercaseString;
	CGFloat dateW = text([NSString stringWithFormat:@"%@ · %@", city, date], kPad, 72, -1,
	                     attrs(font(17, NSFontWeightRegular), secondary(), 1));
	link(WCLinkClock, NSMakeRect(kPad - 2, 20, MAX(timeW, dateW) + 2, 76));

	NSString *temp = str(d, @"temp"), *range = str(d, @"range"), *icon = str(d, @"icon");
	CGFloat right = kW - kPad;
	CGFloat tempW = temp.length ? text(temp, right, 24, 1, attrs(font(32, NSFontWeightSemibold), primary(), 0)) : 0;
	CGFloat rangeW = range.length ? text(range, right, 70, 1, attrs(font(17, NSFontWeightRegular), secondary(), 0)) : 0;
	CGFloat weatherLeft = right - MAX(tempW, rangeW); // left edge of the weather, for placing the TV and radio
	if (icon.length) {
		NSImageSymbolConfiguration *cfg = [[NSImageSymbolConfiguration configurationWithPointSize:26 weight:NSFontWeightRegular]
		    configurationByApplyingConfiguration:[NSImageSymbolConfiguration configurationWithPaletteColors:@[
			    [NSColor colorWithSRGBRed:0.98 green:0.78 blue:0.35 alpha:1]
		    ]]];
		NSImage *img = [[NSImage imageWithSystemSymbolName:icon accessibilityDescription:nil] imageWithSymbolConfiguration:cfg];
		if (img) {
			[NSGraphicsContext saveGraphicsState];
			[textShadow() set];
			// Just left of the temperature, so it stays clear of the 📰 however long the forecast line is.
			CGFloat iconRight = right - tempW - 14;
			link(WCLinkWeather, NSMakeRect(iconRight - img.size.width, 24, right - iconRight + img.size.width, 70));
			weatherLeft = MIN(iconRight - img.size.width, right - rangeW);
			[img drawInRect:NSMakeRect(iconRight - img.size.width, 44 - img.size.height / 2, img.size.width, img.size.height) fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1 respectFlipped:YES hints:nil];
			[NSGraphicsContext restoreGraphicsState];
		}
	}
	if (temp.length && !icon.length) link(WCLinkWeather, NSMakeRect(right - MAX(tempW, rangeW), 24, MAX(tempW, rangeW), 70));

	// ---- Coffee cup (Keep Screen On), then large TV, radio, heat, book and newspaper, centred in the gap between the time and the weather:
	// video.sala.company, radio.sala.company, heat.sala.company, reader.sala.company, news.sala.company
	BOOL awake = [d[@"awake"] isKindOfClass:NSNumber.class] && [d[@"awake"] boolValue];
	NSArray *media = @[ @[ @"☕", @(WCLinkAwake) ], @[ @"📺", @(WCLinkVideo) ], @[ @"📻", @(WCLinkRadio) ], @[ @"🔥", @(WCLinkHeat) ], @[ @"📖", @(WCLinkReader) ], @[ @"📰", @(WCLinkNews) ] ];
	NSString *vpn = str(d, @"vpn"); // ExpressVPN's shield comes first
	if (vpn.length) media = [@[ @[ @"🛡️", @(WCLinkVPN) ] ] arrayByAddingObjectsFromArray:media];
	CGFloat timeRight = kPad + MAX(timeW, dateW);
	CGFloat gapEnd = weatherLeft > timeRight ? weatherLeft - 14 : right; // a little air before the weather
	CGFloat gapMid = (timeRight + gapEnd) / 2;
	CGFloat n = media.count;
	CGFloat step = MAX(56, MIN(80, (gapEnd - timeRight - 56) / (n - 1))); // centre-to-centre, tighter when space is short
	// Long city names (or the shield) leave less than the full-size emoji need: draw them smaller instead of over the text.
	CGFloat fit = MAX(vpn.length ? 0.47 : 0.54, MIN(1, (gapEnd - timeRight) / (56 * n)));
	if (fit < 1) step = 56 * fit;
	CGFloat top = 26 + (1 - fit) * 27; // same middle line at any size
	NSDictionary *emoji = attrs([NSFont systemFontOfSize:46 * fit], primary(), 0);
	for (NSUInteger i = 0; i < media.count; i++) {
		NSString *e = media[i][0];
		NSSize sz = [e sizeWithAttributes:emoji];
		CGFloat cx = gapMid + (i - (n - 1) / 2) * step;
		WCLink kind = [media[i][1] integerValue];
		NSRect at = NSMakeRect(cx - sz.width / 2, top, sz.width, sz.height);
		NSImage *empty = kind == WCLinkAwake && !awake ? emptyCup(emoji) : nil;
		if (empty) {
			[NSGraphicsContext saveGraphicsState];
			NSShadow *white = [NSShadow new];
			white.shadowColor = NSColor.whiteColor;
			white.shadowOffset = NSZeroSize;
			white.shadowBlurRadius = 20;
			[white set];
			for (int n = 0; n < 3; n++)
				[empty drawInRect:at fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1 respectFlipped:YES hints:nil];
			[NSGraphicsContext restoreGraphicsState];
		} else if (kind == WCLinkVPN) {
			drawShield(e, cx, top, emoji, vpn);
		} else {
			BOOL on = kind == WCLinkAwake;
			aura(e, cx, top, emoji, on ? [NSColor colorWithSRGBRed:1 green:0.62 blue:0.1 alpha:1] : NSColor.whiteColor);
			text(e, cx, top, 0, emoji);
			if (on) steam(cx - 0.9 * fit, top + 20 * fit, fit);
		}
		CGFloat lw = MIN(sz.width, step - 16); // link() adds 8 a side: no overlap, so an icon's edge never opens its neighbour
		link(kind, NSMakeRect(cx - lw / 2, top, lw, sz.height));
		if (kind == WCLinkVPN) [links addObject:[links.lastObject arrayByAddingObject:vpnTip(d)]], [links removeObjectAtIndex:links.count - 2];
	}
	rule(106);

	// ---- Prayer times, when they're on: the rest of the box is drawn below them
	[NSGraphicsContext saveGraphicsState];
	NSArray *today = prayers(d);
	if (today) {
		drawPrayers(today, [NSString stringWithFormat:@"%@  %@", str(d, @"prayerPlace"), str(d, @"prayerFlag")]);
		link(WCLinkPrayer, NSMakeRect(kPad, kPrayerY + 7, kW - 2 * kPad, kPrayerH - 14)); // the green band
		down = kPrayerH;
		NSAffineTransform *move = [NSAffineTransform transform];
		[move translateXBy:0 yBy:down];
		[move concat];
		rule(106);
	}

	// ---- World clocks
	NSArray *clocks = @[
		@[ @"NEW YORK", @"America/New_York" ], @[ @"LONDON", @"Europe/London" ], @[ @"SINGAPORE", @"Asia/Singapore" ],
		@[ @"TOKYO", @"Asia/Tokyo" ]
	];
	CGFloat colW = (kW - 2 * kPad) / clocks.count;
	for (NSUInteger i = 0; i < clocks.count; i++) {
		CGFloat cx = kPad + colW * (i + 0.5);
		text(clocks[i][0], cx, 114, 0, attrs(font(16, NSFontWeightRegular), secondary(), 1));
		text(timeIn([NSTimeZone timeZoneWithName:clocks[i][1]], now), cx, 134, 0,
		     attrs(font(25, NSFontWeightSemibold), primary(), 0.5));
	}
	link(WCLinkClock, NSMakeRect(kPad, 113, kW - 2 * kPad, 53));
	rule(175);

	// ---- Month
	NSCalendar *cal = [NSCalendar calendarWithIdentifier:NSCalendarIdentifierGregorian];
	cal.firstWeekday = 1;
	NSDateComponents *c = [cal components:NSCalendarUnitYear | NSCalendarUnitMonth | NSCalendarUnitDay fromDate:now];
	// This month and next, side by side, on a dotted grid.
	CGFloat calW = 7 * 46; // the calendar column's width (the markets start after it)
	NSDateComponents *first = [c copy];
	first.day = 1;
	NSDate *thisMonth = [cal dateFromComponents:first];
	NSDate *nextMonth = [cal dateByAddingUnit:NSCalendarUnitMonth value:1 toDate:thisMonth options:0];
	CGFloat monthGap = 14, monthW = (calW - monthGap) / 2;
	for (int m = 0; m < 2; m++) {
		drawMonth(cal, m == 0 ? thisMonth : nextMonth, m == 0 ? c.day : 0, kPad + m * (monthW + monthGap), monthW, df);
	}

	// ---- Markets (from heat.sala.company)
	CGFloat mx = kPad + calW + 36, mr = kW - kPad;
	text(@"MARKETS", mx, 196, -1, attrs(font(17, NSFontWeightMedium), primary(), 1));
	text(@"DAY %", mr, 196, 1, attrs(font(17, NSFontWeightRegular), secondary(), 1));
	NSArray *markets = [d[@"markets"] isKindOfClass:NSArray.class] ? d[@"markets"] : @[];
	for (NSUInteger i = 0; i < markets.count && i < kRows; i++) {
		NSDictionary *m = markets[i];
		if (![m isKindOfClass:NSDictionary.class]) continue;
		CGFloat y = kRowY + kRowPitch * i;
		// Alternating row shades, so the eye follows each ticker across to its price and change.
		[(i % 2 == 0 ? [NSColor colorWithWhite:0 alpha:0.32] : [NSColor colorWithWhite:1 alpha:0.07]) setFill];
		[[NSBezierPath bezierPathWithRoundedRect:NSMakeRect(mx - 8, y - 2, mr - mx + 16, kRowPitch - 1) xRadius:6 yRadius:6] fill];
		text(str(m, @"sym"), mx, y, -1, attrs(font(17, NSFontWeightMedium), primary(), 0.5));
		if (![m[@"ok"] boolValue]) {
			text(@"—", mr, y, 1, attrs(font(17, NSFontWeightRegular), secondary(), 0));
			continue;
		}
		double chg = [m[@"chg"] doubleValue];
		BOOL up = chg >= 0;
		// A yield that moved less than half a basis point is shown flat: "0 bp", no arrow or colour.
		BOOL flat = [m[@"yield"] boolValue] && round(chg * 100) == 0;
		NSRect sparkBox = NSMakeRect(mx + 70, y + 2, 62, 18);
		drawSpark(m[@"spark"], sparkBox, flat ? secondary() : up ? upColor() : downColor());
		// clicking the mini chart opens the asset's chart on TradingView
		NSString *chart = str(m, @"chart");
		if (chart.length && [m[@"spark"] isKindOfClass:NSArray.class] && [m[@"spark"] count] >= 2)
			[links addObject:@[ @(WCLinkChart), [NSValue valueWithRect:NSOffsetRect(NSInsetRect(sparkBox, -4, -3), 0, down)], chart ]];
		// A yield's move is shown in basis points (0.01 of a percentage point), as bond desks quote it.
		NSString *pct = flat ? @"0 bp"
		                : [m[@"yield"] boolValue]
		                    ? [NSString stringWithFormat:@"%@ %@%.0f bp", up ? @"▲" : @"▼", up ? @"+" : @"−", fabs(round(chg * 100))]
		                    : [NSString stringWithFormat:@"%@ %@%.2f%%", up ? @"▲" : @"▼", up ? @"+" : @"−", fabs(chg)];
		CGFloat pctW = text(pct, mr, y, 1, attrs(font(17, NSFontWeightRegular), flat ? secondary() : up ? upColor() : downColor(), 0));
		text(str(m, @"price"), mr - MAX(112, pctW + 16), y + 1, 1, attrs(font(15, NSFontWeightRegular), secondary(), 0));
	}
	rule(kFootRule);

	// ---- Footer
	text(str(d, @"status"), kPad, kFootRule + 16, -1, attrs(font(16, NSFontWeightRegular), secondary(), 0));
	NSString *updated = str(d, @"updated");
	CGFloat heatW =
	    text(updated.length ? [NSString stringWithFormat:@"Prices %@ · heat.sala.company", updated] : @"Loading prices…", mr,
	         kFootRule + 16, 1, attrs(font(16, NSFontWeightRegular), secondary(), 0));
	link(WCLinkHeat, NSMakeRect(mr - heatW, kFootRule + 16, heatW, 22));

	// ---- The wallpaper on the desktop now: a picture icon, its title, then its credit, cut short with … to fit.
	// It sits on a solid tab with a soft shadow: white with black letters over a bright part of the
	// picture, black with white letters over a dark one.
	NSString *picture = str(d, @"picture"), *credit = str(d, @"credit");
	if (picture.length || credit.length) {
		CGFloat y = kFootRule + 48, x = kPad;
		NSRect band = NSMakeRect(kPad - 10, y - 5, kW - 2 * kPad + 20, 34);
		NSRect bandOnScreen = self.window ? [self.window convertRectToScreen:[self convertRect:NSOffsetRect(band, 0, down) toView:nil]] : NSZeroRect;
		CGFloat lum = wallpaperBrightness(str(d, @"pictureFile"), self.window.screen, bandOnScreen);
		BOOL light = lum > 0.55;
		NSColor *ink = light ? [NSColor colorWithWhite:0.05 alpha:1] : [NSColor colorWithWhite:1 alpha:1];
		NSColor *inkSoft = light ? [NSColor colorWithWhite:0.30 alpha:1] : [NSColor colorWithWhite:0.80 alpha:1];
		NSColor *tab = light ? [NSColor colorWithWhite:1 alpha:1] : [NSColor colorWithWhite:0.06 alpha:1];

		NSImageSymbolConfiguration *pcfg = [[NSImageSymbolConfiguration configurationWithPointSize:15 weight:NSFontWeightRegular]
		    configurationByApplyingConfiguration:[NSImageSymbolConfiguration configurationWithPaletteColors:@[ inkSoft ]]];
		NSImage *pic = [[NSImage imageWithSystemSymbolName:@"photo" accessibilityDescription:nil] imageWithSymbolConfiguration:pcfg];
		CGFloat textX = x + (pic ? pic.size.width + 10 : 0);
		NSMutableParagraphStyle *ps = [NSMutableParagraphStyle new];
		ps.lineBreakMode = NSLineBreakByTruncatingTail;
		NSDictionary *ta = @{
			NSFontAttributeName : font(16, NSFontWeightMedium),
			NSForegroundColorAttributeName : ink,
			NSParagraphStyleAttributeName : ps
		};
		NSDictionary *ca = @{
			NSFontAttributeName : font(15, NSFontWeightRegular),
			NSForegroundColorAttributeName : inkSoft,
			NSParagraphStyleAttributeName : ps
		};
		// The credit is always shown in full; a long title is the part cut short.
		NSString *tail = credit.length ? [NSString stringWithFormat:@"%@%@", picture.length ? @"  ·  " : @"", credit] : @"";
		CGFloat room = kW - kPad - textX; // measured from the left; the tab is centred afterwards
		CGFloat tailW = MIN(ceil([tail sizeWithAttributes:ca].width), room * 0.6);
		CGFloat titleW = MIN(ceil([picture sizeWithAttributes:ta].width), room - tailW);

		// The tab hugs its contents and is centred in the box; everything inside moves with it.
		CGFloat tabW = MIN(textX + titleW + tailW + 12, kW - kPad + 10) - (x - 10);
		CGFloat shift = floor((kW - tabW) / 2) - (x - 10);
		x += shift, textX += shift;
		NSRect tabRect = NSMakeRect(x - 10, y - 5, tabW, 34);
		NSBezierPath *tabPath = [NSBezierPath bezierPathWithRoundedRect:tabRect xRadius:9 yRadius:9];
		// A soft dark shadow lifts it, then a Gaussian halo in the tab's own colour feathers the border
		// into the picture instead of a hard edge.
		[NSGraphicsContext saveGraphicsState];
		NSShadow *lift = [NSShadow new];
		lift.shadowColor = [NSColor colorWithWhite:0 alpha:light ? 0.35 : 0.55];
		lift.shadowOffset = NSMakeSize(0, -2); // flipped view: negative is down
		lift.shadowBlurRadius = 10;
		[lift set];
		[tab setFill];
		[tabPath fill];
		[NSGraphicsContext restoreGraphicsState];
		[NSGraphicsContext saveGraphicsState];
		NSShadow *halo = [NSShadow new];
		halo.shadowColor = tab;
		halo.shadowOffset = NSZeroSize;
		halo.shadowBlurRadius = 18;
		[halo set];
		[tab setFill];
		for (int i = 0; i < 3; i++) [tabPath fill]; // stacked, so the halo is dense at the edge before it fades
		[NSGraphicsContext restoreGraphicsState];

		if (pic)
			[pic drawInRect:NSMakeRect(x, y + 12 - pic.size.height / 2, pic.size.width, pic.size.height)
			       fromRect:NSZeroRect
			      operation:NSCompositingOperationSourceOver
			       fraction:1
			 respectFlipped:YES
			          hints:nil];
		NSStringDrawingOptions o = NSStringDrawingUsesLineFragmentOrigin | NSStringDrawingTruncatesLastVisibleLine;
		if (picture.length) [picture drawWithRect:NSMakeRect(textX, y + 2, titleW, 24) options:o attributes:ta];
		if (tail.length) [tail drawWithRect:NSMakeRect(textX + titleW, y + 3, tailW, 24) options:o attributes:ca];
	}

	[NSGraphicsContext restoreGraphicsState];

	if (![links isEqualToArray:self.links ?: @[]]) {
		self.links = links;
		dispatch_async(dispatch_get_main_queue(), ^{ updateLinkWindows(); }); // not while drawing
	}
}
@end

// ---- Click areas
// The box itself lets every click through to the desktop. Each link gets its
// own small, invisible window just above the desktop icons, so only those
// spots catch the mouse (with a pointing hand and a soft highlight).

static void openLink(WCLink kind, NSString *url) {
	NSWorkspace *ws = NSWorkspace.sharedWorkspace;
	NSURL *app = nil;
	switch (kind) {
	case WCLinkChart:
		if (url.length && [url hasPrefix:@"https://www.tradingview.com/"]) [ws openURL:[NSURL URLWithString:url]];
		return;
	case WCLinkAwake:
		goSettingsAction(WCActionToggleAwake, 0, 0);
		return;
	case WCLinkVPN:
		goSettingsAction(WCActionToggleVPN, 0, 0);
		return;
	case WCLinkVideo:
		[ws openURL:[NSURL URLWithString:@"https://video.sala.company/"]];
		return;
	case WCLinkRadio:
		[ws openURL:[NSURL URLWithString:@"https://radio.sala.company/"]];
		return;
	case WCLinkReader:
		[ws openURL:[NSURL URLWithString:@"https://reader.sala.company/"]];
		return;
	case WCLinkNews:
		[ws openURL:[NSURL URLWithString:@"https://news.sala.company/"]];
		return;
	case WCLinkPrayer:
		[ws openURL:[NSURL URLWithString:@"https://rahmahinstitute.com/prayer-times"]];
		return;
	case WCLinkHeat:
		[ws openURL:[NSURL URLWithString:@"https://heat.sala.company/"]];
		return;
	case WCLinkWeather:
		app = [ws URLForApplicationWithBundleIdentifier:@"com.apple.weather"];
		break;
	case WCLinkClock:
		app = [ws URLForApplicationWithBundleIdentifier:@"com.apple.clock"];
		if (!app) { // no Clock app before macOS 14: Date & Time settings instead
			[ws openURL:[NSURL URLWithString:@"x-apple.systempreferences:com.apple.Date-Time-Settings.extension"]];
			return;
		}
		break;
	}
	if (app)
		[ws openApplicationAtURL:app configuration:[NSWorkspaceOpenConfiguration configuration] completionHandler:nil];
}

@interface WCLinkView : NSView
@property WCLink kind;
@property(copy) NSString *url; // a chart's TradingView page
@property BOOL hover, pressed;
@end

@implementation WCLinkView
- (BOOL)acceptsFirstMouse:(NSEvent *)e { return YES; }
- (void)drawRect:(NSRect)r {
	// Nearly clear: the window must have some paint to catch clicks.
	[[NSColor colorWithWhite:1 alpha:self.pressed ? 0.22 : self.hover ? 0.12 : 0.01] setFill];
	[[NSBezierPath bezierPathWithRoundedRect:self.bounds xRadius:10 yRadius:10] fill];
}
- (void)updateTrackingAreas {
	for (NSTrackingArea *t in self.trackingAreas) [self removeTrackingArea:t];
	[self addTrackingArea:[[NSTrackingArea alloc]
	                          initWithRect:NSZeroRect
	                               options:NSTrackingMouseEnteredAndExited | NSTrackingActiveAlways | NSTrackingInVisibleRect
	                                 owner:self
	                              userInfo:nil]];
	[super updateTrackingAreas];
}
- (void)mouseEntered:(NSEvent *)e {
	self.hover = YES;
	[NSCursor.pointingHandCursor set];
	self.needsDisplay = YES;
}
- (void)mouseExited:(NSEvent *)e {
	self.hover = self.pressed = NO;
	[NSCursor.arrowCursor set];
	self.needsDisplay = YES;
}
- (void)mouseDown:(NSEvent *)e {
	self.pressed = YES;
	self.needsDisplay = YES;
}
- (void)mouseUp:(NSEvent *)e {
	BOOL inside = NSPointInRect([self convertPoint:e.locationInWindow fromView:nil], self.bounds);
	self.pressed = NO;
	self.needsDisplay = YES;
	if (inside) openLink(self.kind, self.url);
}
@end

static NSWindow *gInfoWindow;
static WCInfoView *gInfoView;
static NSTimer *gInfoTimer;
static id gScreenObserver, gWakeObserver;
// While the display sleeps or the screen is locked nobody can see the box, so
// it isn't redrawn; it catches up when the screen is back.
static BOOL gScreenOff;
static NSMutableArray<NSPanel *> *gLinkWindows;

// How the box is shown: see wcSetInfoLook.
typedef struct { double x, y, size, opacity; } WCLook;
static WCLook gLook = {0, 0, 1, 1};
static const double kMinSize = 0.6, kMaxSize = 1.6; // as in infobox_look.go
static NSPanel *gMoveWindow; // the frame for moving the box; nil = not moving

static NSPanel *makeLinkWindow(void) {
	NSPanel *p = [[NSPanel alloc] initWithContentRect:NSZeroRect
	                                        styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
	                                          backing:NSBackingStoreBuffered
	                                            defer:YES];
	p.releasedWhenClosed = NO;
	p.opaque = NO;
	p.backgroundColor = NSColor.clearColor;
	p.hasShadow = NO;
	p.level = CGWindowLevelForKey(kCGDesktopIconWindowLevelKey) + 1; // above Finder's desktop, below apps
	p.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorStationary |
	                       NSWindowCollectionBehaviorIgnoresCycle | NSWindowCollectionBehaviorFullScreenNone;
	p.excludedFromWindowsMenu = YES;
	p.hidesOnDeactivate = NO;
	p.becomesKeyOnlyIfNeeded = YES;
	p.contentView = [[WCLinkView alloc] initWithFrame:NSZeroRect];
	return p;
}

// Puts one click window over each link drawn in the box (hides them with the box).
static void updateLinkWindows(void) {
	if (!gLinkWindows) gLinkWindows = [NSMutableArray array];
	NSArray *links = gInfoWindow.visible && !gMoveWindow ? gInfoView.links : @[];
	for (NSUInteger i = 0; i < links.count; i++) {
		if (i == gLinkWindows.count) [gLinkWindows addObject:makeLinkWindow()];
		NSPanel *p = gLinkWindows[i];
		NSRect inWindow = [gInfoView convertRect:[links[i][1] rectValue] toView:nil];
		[p setFrame:[gInfoWindow convertRectToScreen:inWindow] display:NO];
		WCLinkView *lv = (WCLinkView *)p.contentView;
		lv.kind = [links[i][0] integerValue];
		lv.url = [links[i] count] > 2 ? links[i][2] : nil;
		lv.toolTip = lv.kind == WCLinkVPN ? lv.url
		             : lv.url ? @"Open the chart on TradingView"
		             : lv.kind == WCLinkAwake ? @"Keep the screen on, or let it sleep again"
		             : lv.kind == WCLinkPrayer ? @"Open prayer times on rahmahinstitute.com" : nil;
		p.contentView.needsDisplay = YES;
		[p orderFront:nil];
	}
	for (NSUInteger i = links.count; i < gLinkWindows.count; i++) [gLinkWindows[i] orderOut:nil];
}

// boxRect works out the box's rectangle on a display f, for a box `tall` design
// units high. It always stays whole on the display.
static NSRect boxRect(NSRect f, CGFloat tall, WCLook l) {
	CGFloat scale = MIN(1, f.size.width * kScreenShare / kScaleRefW) * l.size;
	scale = MIN(scale, MIN(f.size.width / kW, f.size.height / tall));
	CGFloat w = round(kW * scale), h = round(tall * scale);
	CGFloat x = round(NSMidX(f) - w / 2 + l.x * f.size.width), y = round(NSMidY(f) - h / 2 - l.y * f.size.height);
	x = MAX(MIN(x, NSMaxX(f) - w), NSMinX(f));
	y = MAX(MIN(y, NSMaxY(f) - h), NSMinY(f));
	return NSMakeRect(x, y, w, h);
}

// lookAt is l with the box's middle where r's is.
static WCLook lookAt(WCLook l, NSRect f, NSRect r) {
	l.x = (NSMidX(r) - NSMidX(f)) / f.size.width;
	l.y = (NSMidY(f) - NSMidY(r)) / f.size.height;
	return l;
}

// resizedTo is the look when the frame's bottom right corner is dragged by
// (dx, dy) from the rectangle `from`, its top left corner staying where it is.
static WCLook resizedTo(NSRect f, CGFloat tall, WCLook l, NSRect from, double fromSize, CGFloat dx, CGFloat dy) {
	double grow = MAX((from.size.width + dx) / from.size.width, (from.size.height - dy) / from.size.height);
	l.size = MIN(MAX(fromSize * grow, kMinSize), kMaxSize);
	NSRect r = boxRect(f, tall, l);
	r.origin = NSMakePoint(NSMinX(from), NSMaxY(from) - r.size.height);
	return lookAt(l, f, r);
}

static void placeInfoWindow(void) {
	NSScreen *screen = NSScreen.screens.firstObject; // the display with the menu bar
	if (!screen || !gInfoWindow) return;
	CGFloat tall = boxHeight(gInfoView.data);
	gInfoWindow.alphaValue = gLook.opacity;
	[gInfoWindow setFrame:boxRect(screen.frame, tall, gLook) display:YES];
	[gInfoView setBoundsSize:NSMakeSize(kW, tall)];
	gInfoView.needsDisplay = YES;
	[gMoveWindow setFrame:gInfoWindow.frame display:YES];
	updateLinkWindows(); // the box moved or changed size
}

// ---- Moving and resizing
// Clicks pass through the box, so General → Move or Resize… puts a see-through
// frame over it that can be dragged; the box follows.

static void stopMoving(BOOL keep);

@interface WCMovePanel : NSPanel
@end
@implementation WCMovePanel
- (BOOL)canBecomeKeyWindow { return YES; }
// Another window was clicked: keep what was done.
- (void)resignKeyWindow {
	[super resignKeyWindow];
	dispatch_async(dispatch_get_main_queue(), ^{ if (gMoveWindow == self) stopMoving(YES); });
}
@end

@interface WCMoveView : NSView
@property NSPoint from; // the pointer when the drag began
@property NSRect fromRect;
@property double fromSize;
@property BOOL sizing;
@end

@implementation WCMoveView
static const CGFloat kGrip = 30;
- (BOOL)acceptsFirstResponder { return YES; }
- (BOOL)acceptsFirstMouse:(NSEvent *)e { return YES; }
- (NSRect)grip { return NSMakeRect(NSMaxX(self.bounds) - kGrip, 0, kGrip, kGrip); }
- (void)drawRect:(NSRect)r {
	NSBezierPath *p = [NSBezierPath bezierPathWithRoundedRect:NSInsetRect(self.bounds, 1.5, 1.5) xRadius:20 yRadius:20];
	[[NSColor colorWithWhite:0 alpha:0.45] setFill];
	[p fill];
	[[NSColor colorWithWhite:1 alpha:0.9] setStroke];
	p.lineWidth = 2;
	[p stroke];
	NSRect g = NSInsetRect(self.grip, 8, 8); // two strokes in the corner
	NSBezierPath *l = [NSBezierPath bezierPath];
	for (int i = 0; i < 2; i++) {
		[l moveToPoint:NSMakePoint(NSMinX(g) + i * 7, NSMinY(g))];
		[l lineToPoint:NSMakePoint(NSMaxX(g), NSMaxY(g) - i * 7)];
	}
	l.lineWidth = 2.5;
	l.lineCapStyle = NSLineCapStyleRound;
	[l stroke];
}
- (void)resetCursorRects {
	[self addCursorRect:self.bounds cursor:NSCursor.openHandCursor];
	[self addCursorRect:self.grip cursor:NSCursor.crosshairCursor];
}
- (NSRect)mainDisplay { return NSScreen.screens.firstObject.frame; }
- (void)show:(WCLook)l {
	l.size = MIN(MAX(l.size, kMinSize), kMaxSize);
	gLook = lookAt(l, self.mainDisplay, boxRect(self.mainDisplay, boxHeight(gInfoView.data), l)); // where it ended up, kept on the display
	placeInfoWindow();
	[self.window invalidateCursorRectsForView:self];
}
- (void)pressedAt:(NSPoint)screen {
	self.from = screen;
	self.fromRect = self.window.frame;
	self.fromSize = gLook.size;
	NSRect grip = NSOffsetRect(self.grip, NSMinX(self.fromRect), NSMinY(self.fromRect));
	self.sizing = NSPointInRect(screen, grip);
}
- (void)draggedTo:(NSPoint)p {
	CGFloat dx = p.x - self.from.x, dy = p.y - self.from.y;
	if (self.sizing) [self show:resizedTo(self.mainDisplay, boxHeight(gInfoView.data), gLook, self.fromRect, self.fromSize, dx, dy)];
	else [self show:lookAt(gLook, self.mainDisplay, NSOffsetRect(self.fromRect, dx, dy))];
}
- (void)mouseDown:(NSEvent *)e { [self pressedAt:NSEvent.mouseLocation]; }
- (void)mouseDragged:(NSEvent *)e { [self draggedTo:NSEvent.mouseLocation]; }
- (void)grow:(double)by {
	WCLook l = gLook;
	l.size += by;
	[self show:l];
}
- (void)scrollWheel:(NSEvent *)e {
	if (e.momentumPhase != NSEventPhaseNone) return; // it would keep growing after the fingers lift
	[self grow:e.scrollingDeltaY * (e.hasPreciseScrollingDeltas ? 0.002 : 0.03)];
}
- (void)magnifyWithEvent:(NSEvent *)e { [self grow:e.magnification * gLook.size]; }
- (void)keyDown:(NSEvent *)e {
	WCLook l = gLook;
	unichar k = e.charactersIgnoringModifiers.length ? [e.charactersIgnoringModifiers characterAtIndex:0] : 0;
	switch (k) {
	case '\r': case NSEnterCharacter: stopMoving(YES); return;
	case 0x1B: stopMoving(NO); return;
	case NSHomeFunctionKey: l.x = l.y = 0; break;
	case NSLeftArrowFunctionKey: l.x -= 0.01; break;
	case NSRightArrowFunctionKey: l.x += 0.01; break;
	case NSUpArrowFunctionKey: l.y -= 0.01; break;
	case NSDownArrowFunctionKey: l.y += 0.01; break;
	case '+': case '=': l.size += 0.05; break;
	case '-': l.size -= 0.05; break;
	default: [super keyDown:e]; return;
	}
	[self show:l];
}
- (void)done:(id)s { stopMoving(YES); }
@end

static WCLook gLookBefore; // to go back to with Esc

static NSTextField *moveLabel(NSString *s, CGFloat size, NSFontWeight w) {
	NSTextField *t = [NSTextField labelWithString:s];
	t.font = [NSFont systemFontOfSize:size weight:w];
	t.textColor = NSColor.whiteColor;
	return t;
}

// wcStartMovingInfoBox shows the frame over the box; NO if the box is off.
int wcStartMovingInfoBox(void) {
	if (gMoveWindow || !gInfoWindow.visible) return NO;
	gLookBefore = gLook;
	WCMovePanel *p = [[WCMovePanel alloc] initWithContentRect:gInfoWindow.frame
	                                                styleMask:NSWindowStyleMaskBorderless
	                                                  backing:NSBackingStoreBuffered
	                                                    defer:NO];
	p.releasedWhenClosed = NO;
	p.opaque = NO;
	p.backgroundColor = NSColor.clearColor;
	p.hasShadow = NO;
	p.hidesOnDeactivate = NO;
	p.level = NSFloatingWindowLevel;
	p.collectionBehavior = NSWindowCollectionBehaviorMoveToActiveSpace;
	p.title = @"Move the info box";
	p.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua]; // for the button on the dark hint
	WCMoveView *v = [[WCMoveView alloc] initWithFrame:NSZeroRect];
	p.contentView = v;
	NSButton *done = [NSButton buttonWithTitle:@"Done" target:v action:@selector(done:)];
	done.keyEquivalent = @"\r";
	done.bezelColor = NSColor.controlAccentColor;
	NSStackView *hint = [NSStackView stackViewWithViews:@[
		moveLabel(@"Drag to move", 18, NSFontWeightSemibold),
		moveLabel(@"Drag the corner or scroll to resize", 13, NSFontWeightRegular),
		moveLabel(@"Return keeps it, Esc puts it back, Home centres it", 13, NSFontWeightRegular),
		done,
	]];
	hint.orientation = NSUserInterfaceLayoutOrientationVertical;
	hint.spacing = 6;
	[hint setCustomSpacing:14 afterView:hint.arrangedSubviews[2]];
	hint.edgeInsets = NSEdgeInsetsMake(16, 22, 16, 22);
	hint.wantsLayer = YES;
	hint.layer.backgroundColor = [NSColor colorWithWhite:0 alpha:0.8].CGColor; // readable over the box
	hint.layer.cornerRadius = 12;
	hint.translatesAutoresizingMaskIntoConstraints = NO;
	[v addSubview:hint];
	[NSLayoutConstraint activateConstraints:@[
		[hint.centerXAnchor constraintEqualToAnchor:v.centerXAnchor],
		[hint.centerYAnchor constraintEqualToAnchor:v.centerYAnchor],
		[hint.widthAnchor constraintEqualToAnchor:hint.arrangedSubviews[2].widthAnchor constant:44],
	]];
	gMoveWindow = p;
	updateLinkWindows(); // away while moving
	[NSApp activateIgnoringOtherApps:YES];
	[p makeKeyAndOrderFront:nil];
	[p makeFirstResponder:v];
	return YES;
}

// stopMoving takes the frame away, keeping the new place or going back.
static void stopMoving(BOOL keep) {
	NSPanel *p = gMoveWindow;
	if (!p) return;
	gMoveWindow = nil; // first: closing it makes it resign as the key window
	[p orderOut:nil];
	if (keep) goInfoBoxMoved(gLook.x, gLook.y, gLook.size);
	else gLook = gLookBefore;
	placeInfoWindow(); // also brings the click areas back
	wcInfoMoveDone();
}

void wcSetInfoLook(double x, double y, double size, double opacity) {
	dispatch_async(dispatch_get_main_queue(), ^{
		wcInfoOpacity(opacity);
		if (gMoveWindow) {
			gLook.opacity = gInfoWindow.alphaValue = opacity;
			return;
		}
		gLook = (WCLook){x, y, size, opacity};
		placeInfoWindow();
	});
}

// Redraws on each new minute so the clocks stay right.
static void scheduleTick(void) {
	[gInfoTimer invalidate];
	gInfoTimer = nil;
	if (gScreenOff) return;
	NSTimeInterval t = NSDate.date.timeIntervalSinceReferenceDate;
	NSDate *next = [NSDate dateWithTimeIntervalSinceReferenceDate:floor(t / 60) * 60 + 60.2];
	gInfoTimer = [[NSTimer alloc] initWithFireDate:next interval:0 repeats:NO block:^(NSTimer *_) {
		gInfoView.needsDisplay = YES;
		scheduleTick();
	}];
	gInfoTimer.tolerance = 0.5;
	[NSRunLoop.mainRunLoop addTimer:gInfoTimer forMode:NSRunLoopCommonModes];
}

static void makeInfoWindow(void) {
	gInfoWindow = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, kW, kH)
	                                          styleMask:NSWindowStyleMaskBorderless
	                                            backing:NSBackingStoreBuffered
	                                              defer:NO];
	gInfoWindow.releasedWhenClosed = NO;
	gInfoWindow.opaque = NO;
	gInfoWindow.backgroundColor = NSColor.clearColor;
	gInfoWindow.hasShadow = NO;
	gInfoWindow.ignoresMouseEvents = YES;
	gInfoWindow.level = CGWindowLevelForKey(kCGDesktopWindowLevelKey) + 1;
	gInfoWindow.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorStationary |
	                                 NSWindowCollectionBehaviorIgnoresCycle | NSWindowCollectionBehaviorFullScreenNone;
	gInfoWindow.excludedFromWindowsMenu = YES;
	gInfoWindow.title = @"Info Box";
	gInfoView = [[WCInfoView alloc] initWithFrame:NSMakeRect(0, 0, kW, kH)];
	gInfoWindow.contentView = gInfoView;
	gScreenObserver = [NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidChangeScreenParametersNotification
	                                                                  object:nil
	                                                                   queue:NSOperationQueue.mainQueue
	                                                              usingBlock:^(NSNotification *n) { placeInfoWindow(); }];
	void (^screenOff)(NSNotification *) = ^(NSNotification *n) {
		gScreenOff = YES;
		[gInfoTimer invalidate];
		gInfoTimer = nil;
	};
	void (^screenOn)(NSNotification *) = ^(NSNotification *n) {
		gScreenOff = NO;
		if (gInfoWindow.visible) {
			gInfoView.needsDisplay = YES;
			scheduleTick();
		}
	};
	NSNotificationCenter *ws = NSWorkspace.sharedWorkspace.notificationCenter;
	NSDistributedNotificationCenter *dc = NSDistributedNotificationCenter.defaultCenter;
	NSOperationQueue *q = NSOperationQueue.mainQueue;
	[ws addObserverForName:NSWorkspaceScreensDidSleepNotification object:nil queue:q usingBlock:screenOff];
	[dc addObserverForName:@"com.apple.screenIsLocked" object:nil queue:q usingBlock:screenOff];
	[ws addObserverForName:NSWorkspaceScreensDidWakeNotification object:nil queue:q usingBlock:screenOn];
	[dc addObserverForName:@"com.apple.screenIsUnlocked" object:nil queue:q usingBlock:screenOn];
	gWakeObserver = [ws addObserverForName:NSWorkspaceDidWakeNotification object:nil queue:q usingBlock:screenOn];
}

void wcSetInfoBox(int on, const char *data) {
	@autoreleasepool {
	NSData *json = [NSData dataWithBytes:data length:strlen(data)];
	dispatch_async(dispatch_get_main_queue(), ^{
		wcInfoBoxChecked(on);
		if (!on) {
			[gInfoTimer invalidate];
			gInfoTimer = nil;
			stopMoving(YES);
			[gInfoWindow orderOut:nil];
			updateLinkWindows();
			return;
		}
		if (!gInfoWindow) makeInfoWindow();
		NSDictionary *d = [NSJSONSerialization JSONObjectWithData:json options:0 error:nil];
		CGFloat before = boxHeight(gInfoView.data);
		if ([d isKindOfClass:NSDictionary.class]) gInfoView.data = d;
		if (gInfoWindow.visible && boxHeight(gInfoView.data) != before) placeInfoWindow(); // the prayer line came or went
		if (!gInfoWindow.visible) {
			placeInfoWindow();
			[gInfoWindow orderFront:nil];
			scheduleTick();
			updateLinkWindows();
		}
		if (!gScreenOff) gInfoView.needsDisplay = YES; // otherwise drawn when the screen is back
	});
	}
}
