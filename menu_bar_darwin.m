#if !__has_feature(objc_arc)
#error "ARC required"
#endif

#import <AppKit/AppKit.h>

extern void ttMenuBarStopClicked(int timerID);

@interface TTStopTarget : NSObject
- (void)stop:(NSMenuItem *)sender;
@end

@implementation TTStopTarget
- (void)stop:(NSMenuItem *)sender {
    ttMenuBarStopClicked((int)sender.tag);
}
@end

// All state below is touched only on the main queue.
static NSMutableDictionary<NSNumber *, NSStatusItem *> *items;
static NSMutableDictionary<NSNumber *, NSString *> *names;
static NSMutableDictionary<NSNumber *, NSColor *> *colors;
static TTStopTarget *stopTarget;

static NSColor *systemColorAt(int index) {
    switch (index) {
        case 0: return NSColor.systemOrangeColor;
        case 1: return NSColor.systemBlueColor;
        case 2: return NSColor.systemGreenColor;
        case 3: return NSColor.systemPinkColor;
        case 4: return NSColor.systemPurpleColor;
        case 5: return NSColor.systemTealColor;
        case 6: return NSColor.systemYellowColor;
        default: return NSColor.systemRedColor;
    }
}

static NSAttributedString *titleFor(NSString *name, NSColor *color, NSString *remaining) {
    NSFont *font = [NSFont monospacedDigitSystemFontOfSize:0 weight:NSFontWeightRegular];
    NSMutableAttributedString *title = [[NSMutableAttributedString alloc]
        initWithString:name
            attributes:@{NSForegroundColorAttributeName: color, NSFontAttributeName: font}];
    [title appendAttributedString:[[NSAttributedString alloc]
        initWithString:[@" " stringByAppendingString:remaining]
            attributes:@{NSForegroundColorAttributeName: NSColor.labelColor, NSFontAttributeName: font}]];
    return title;
}

void ttRunEventLoop(void) {
    [NSApplication sharedApplication];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    items = [NSMutableDictionary dictionary];
    names = [NSMutableDictionary dictionary];
    colors = [NSMutableDictionary dictionary];
    stopTarget = [TTStopTarget new];
    [NSApp run];
}

void ttAddTimerItem(int timerID, const char *name, int colorIndex) {
    NSString *nameString = [NSString stringWithUTF8String:name];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSNumber *key = @(timerID);
        if (items[key]) return;
        NSStatusItem *item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
        NSMenu *menu = [NSMenu new];
        NSMenuItem *stop = [[NSMenuItem alloc] initWithTitle:@"Stop" action:@selector(stop:) keyEquivalent:@""];
        stop.target = stopTarget;
        stop.tag = timerID;
        [menu addItem:stop];
        item.menu = menu;
        items[key] = item;
        names[key] = nameString;
        colors[key] = systemColorAt(colorIndex);
        item.button.attributedTitle = titleFor(nameString, colors[key], @"");
    });
}

void ttShowRemainingTime(int timerID, const char *remainingText) {
    NSString *text = [NSString stringWithUTF8String:remainingText];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSNumber *key = @(timerID);
        NSStatusItem *item = items[key];
        if (!item) return;
        item.button.attributedTitle = titleFor(names[key], colors[key], text);
    });
}

void ttRemoveTimerItem(int timerID) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSNumber *key = @(timerID);
        NSStatusItem *item = items[key];
        if (!item) return;
        [[NSStatusBar systemStatusBar] removeStatusItem:item];
        [items removeObjectForKey:key];
        [names removeObjectForKey:key];
        [colors removeObjectForKey:key];
    });
}
