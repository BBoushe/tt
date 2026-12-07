#if !__has_feature(objc_arc)
#error "ARC required"
#endif

#import <AppKit/AppKit.h>

extern void ttMenuBarStopClicked(int timerID);
extern void ttMenuBarColorPicked(int timerID, int colorIndex);

// Stop menu entry and dialog OK button; both carry the timer id in their tag.
@interface TTStopTarget : NSObject
- (void)stop:(id)sender;
- (void)pickColor:(NSMenuItem *)sender;
@end

@implementation TTStopTarget
- (void)stop:(id)sender {
    ttMenuBarStopClicked((int)[sender tag]);
}
- (void)pickColor:(NSMenuItem *)sender {
    ttMenuBarColorPicked([sender.representedObject intValue], (int)sender.tag);
}
@end

// All state below is touched only on the main queue.
static NSMutableDictionary<NSNumber *, NSStatusItem *> *items;
static NSMutableDictionary<NSNumber *, NSString *> *names;
static NSMutableDictionary<NSNumber *, NSNumber *> *colorIndexes;
static NSMutableDictionary<NSNumber *, NSString *> *texts;      // last remaining or overtime text
static NSMutableSet<NSNumber *> *overtimeIDs;
static NSMutableDictionary<NSNumber *, NSSound *> *sounds;
static NSMutableDictionary<NSNumber *, NSPanel *> *panels;
static TTStopTarget *stopTarget;

// Same order as menuBarColorNames in menu_bar.go.
static NSString *colorTitleAt(int index) {
    static NSArray<NSString *> *titles;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        titles = @[@"Orange", @"Blue", @"Green", @"Pink", @"Purple", @"Teal", @"Yellow", @"Red"];
    });
    return titles[index];
}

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

static NSAttributedString *titleFor(NSString *name, NSColor *color, NSString *text, NSColor *textColor) {
    NSFont *font = [NSFont monospacedDigitSystemFontOfSize:0 weight:NSFontWeightRegular];
    NSMutableAttributedString *title = [[NSMutableAttributedString alloc]
        initWithString:name
            attributes:@{NSForegroundColorAttributeName: color, NSFontAttributeName: font}];
    [title appendAttributedString:[[NSAttributedString alloc]
        initWithString:[@" " stringByAppendingString:text]
            attributes:@{NSForegroundColorAttributeName: textColor, NSFontAttributeName: font}]];
    return title;
}

static void redraw(NSNumber *key) {
    NSStatusItem *item = items[key];
    if (!item) return;
    NSColor *textColor = [overtimeIDs containsObject:key] ? NSColor.systemRedColor : NSColor.labelColor;
    item.button.attributedTitle = titleFor(names[key], systemColorAt(colorIndexes[key].intValue),
                                           texts[key] ?: @"", textColor);
}

static void markColor(NSNumber *key) {
    NSMenu *submenu = [items[key].menu itemAtIndex:0].submenu;
    for (NSMenuItem *entry in submenu.itemArray) {
        entry.state = entry.tag == colorIndexes[key].intValue ? NSControlStateValueOn : NSControlStateValueOff;
    }
}

static NSMenuItem *colorMenuItem(int timerID) {
    NSMenu *submenu = [NSMenu new];
    NSFont *menuFont = [NSFont menuFontOfSize:0];
    for (int index = 0; index < 8; index++) {
        NSMenuItem *entry = [[NSMenuItem alloc] initWithTitle:@"" action:@selector(pickColor:) keyEquivalent:@""];
        NSMutableAttributedString *title = [[NSMutableAttributedString alloc]
            initWithString:@"●"
                attributes:@{NSForegroundColorAttributeName: systemColorAt(index), NSFontAttributeName: menuFont}];
        [title appendAttributedString:[[NSAttributedString alloc]
            initWithString:[@" " stringByAppendingString:colorTitleAt(index)]
                attributes:@{NSFontAttributeName: menuFont}]];
        entry.attributedTitle = title;
        entry.target = stopTarget;
        entry.tag = index;
        entry.representedObject = @(timerID);
        [submenu addItem:entry];
    }
    NSMenuItem *colorItem = [[NSMenuItem alloc] initWithTitle:@"Color" action:nil keyEquivalent:@""];
    colorItem.submenu = submenu;
    return colorItem;
}

void ttRunEventLoop(void) {
    [NSApplication sharedApplication];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    items = [NSMutableDictionary dictionary];
    names = [NSMutableDictionary dictionary];
    colorIndexes = [NSMutableDictionary dictionary];
    texts = [NSMutableDictionary dictionary];
    overtimeIDs = [NSMutableSet set];
    sounds = [NSMutableDictionary dictionary];
    panels = [NSMutableDictionary dictionary];
    stopTarget = [TTStopTarget new];
    [NSApp run];
}

void ttAddTimerItem(int timerID, const char *name, int colorIndex) {
    @autoreleasepool {
        NSString *nameString = [NSString stringWithUTF8String:name];
        dispatch_async(dispatch_get_main_queue(), ^{
            @autoreleasepool {
                NSNumber *key = @(timerID);
                if (items[key]) return;
                NSStatusItem *item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
                NSMenu *menu = [NSMenu new];
                [menu addItem:colorMenuItem(timerID)];
                [menu addItem:[NSMenuItem separatorItem]];
                NSMenuItem *stop = [[NSMenuItem alloc] initWithTitle:@"Stop" action:@selector(stop:) keyEquivalent:@""];
                stop.target = stopTarget;
                stop.tag = timerID;
                [menu addItem:stop];
                item.menu = menu;
                items[key] = item;
                names[key] = nameString;
                colorIndexes[key] = @(colorIndex);
                markColor(key);
                redraw(key);
            }
        });
    }
}

void ttShowRemainingTime(int timerID, const char *remainingText) {
    @autoreleasepool {
        NSString *text = [NSString stringWithUTF8String:remainingText];
        dispatch_async(dispatch_get_main_queue(), ^{
            @autoreleasepool {
                NSNumber *key = @(timerID);
                if (!items[key]) return;
                texts[key] = text;
                redraw(key);
            }
        });
    }
}

void ttShowOvertime(int timerID, const char *overtimeText) {
    @autoreleasepool {
        NSString *text = [NSString stringWithUTF8String:overtimeText];
        dispatch_async(dispatch_get_main_queue(), ^{
            @autoreleasepool {
                NSNumber *key = @(timerID);
                if (!items[key]) return;
                texts[key] = text;
                [overtimeIDs addObject:key];
                [items[key].menu itemArray].lastObject.title = @"Dismiss";
                redraw(key);
            }
        });
    }
}

void ttSetTimerColor(int timerID, int colorIndex) {
    @autoreleasepool {
        dispatch_async(dispatch_get_main_queue(), ^{
            @autoreleasepool {
                NSNumber *key = @(timerID);
                if (!items[key] || colorIndex < 0 || colorIndex > 7) return;
                colorIndexes[key] = @(colorIndex);
                markColor(key);
                redraw(key);
            }
        });
    }
}

void ttShowFinishedDialog(int timerID, const char *name) {
    @autoreleasepool {
        NSString *nameString = [NSString stringWithUTF8String:name];
        dispatch_async(dispatch_get_main_queue(), ^{
            @autoreleasepool {
                NSNumber *key = @(timerID);
                if (panels[key] || !items[key]) return;
                NSSize size = NSMakeSize(280, 96);
                NSPanel *panel = [[NSPanel alloc]
                    initWithContentRect:NSMakeRect(0, 0, size.width, size.height)
                              styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskNonactivatingPanel
                                backing:NSBackingStoreBuffered
                                  defer:NO];
                panel.title = @"tt";
                panel.releasedWhenClosed = NO;
                panel.level = NSFloatingWindowLevel;
                panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
                panel.hidesOnDeactivate = NO;
                panel.becomesKeyOnlyIfNeeded = YES;

                NSTextField *label = [NSTextField labelWithString:[nameString stringByAppendingString:@" finished"]];
                label.font = [NSFont systemFontOfSize:NSFont.systemFontSize + 2 weight:NSFontWeightMedium];
                label.lineBreakMode = NSLineBreakByTruncatingTail;
                label.frame = NSMakeRect(20, 52, size.width - 40, 22);
                [panel.contentView addSubview:label];

                NSButton *ok = [NSButton buttonWithTitle:@"OK" target:stopTarget action:@selector(stop:)];
                ok.tag = timerID;
                ok.frame = NSMakeRect(size.width - 20 - 72, 16, 72, 24);
                [panel.contentView addSubview:ok];

                // Top right of the main screen, each open panel 24pt further down and left.
                NSRect visible = NSScreen.mainScreen.visibleFrame;
                CGFloat offset = 24 * panels.count;
                [panel setFrameOrigin:NSMakePoint(NSMaxX(visible) - size.width - 20 - offset,
                                                  NSMaxY(visible) - size.height - 20 - offset)];
                panels[key] = panel;
                [panel orderFrontRegardless]; // never makeKeyAndOrderFront: must not take focus
            }
        });
    }
}

void ttPlayFinishSound(int timerID, const char *soundName) {
    @autoreleasepool {
        NSString *nameString = [NSString stringWithUTF8String:soundName];
        dispatch_async(dispatch_get_main_queue(), ^{
            @autoreleasepool {
                NSNumber *key = @(timerID);
                if (!items[key]) return;
                NSSound *sound = [[NSSound soundNamed:nameString] copy];
                if (!sound) return;
                [sounds[key] stop];
                sounds[key] = sound;
                [sound play];
            }
        });
    }
}

void ttRemoveTimerItem(int timerID) {
    @autoreleasepool {
        dispatch_async(dispatch_get_main_queue(), ^{
            @autoreleasepool {
                NSNumber *key = @(timerID);
                [sounds[key] stop];
                [sounds removeObjectForKey:key];
                [panels[key] close];
                [panels removeObjectForKey:key];
                NSStatusItem *item = items[key];
                if (!item) return;
                [[NSStatusBar systemStatusBar] removeStatusItem:item];
                [items removeObjectForKey:key];
                [names removeObjectForKey:key];
                [colorIndexes removeObjectForKey:key];
                [texts removeObjectForKey:key];
                [overtimeIDs removeObject:key];
            }
        });
    }
}
