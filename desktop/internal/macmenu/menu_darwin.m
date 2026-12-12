//go:build darwin && cgo && !ios && !vivahead

#import <AppKit/AppKit.h>

// Use public AppKit menu objects only. Never capture a window or duplicate
// a callback: the framework retains its own action routing and key bindings.
static NSMenu *topMenu(NSMenu *bar, const char *label) {
    NSString *title = [NSString stringWithUTF8String:label];
    for (NSMenuItem *item in bar.itemArray) {
        if ([item.submenu.title isEqualToString:title]) return item.submenu;
    }
    return nil;
}

static void transfer(NSMenu *source, const char *title, NSMenu *dest, NSInteger *index) {
    NSString *name = [NSString stringWithUTF8String:title];
    NSMenuItem *command = [source itemWithTitle:name];
    if (!command || command.submenu || !command.action || [dest itemWithTitle:name]) return;
    // Keep the original item, including its target, shortcut and command tag.
#if !__has_feature(objc_arc)
    [command retain];
#endif
    [source removeItem:command];
    // The application menu uses AppKit validation. An unavailable action
    // must not accidentally become selectable in its new location.
    if (!command.enabled) command.action = NULL;
    [dest insertItem:command atIndex:(*index)++];
#if !__has_feature(objc_arc)
    [command release];
#endif
    if (source.itemArray.firstObject.isSeparatorItem) [source removeItemAtIndex:0];
    if (source.itemArray.lastObject.isSeparatorItem) [source removeItemAtIndex:source.numberOfItems - 1];
}

void openide_arrange_menu(const char *fileName, const char *helpName, const char *about,
                          const char *updates, const char *settings, const char *services) {
    if (![NSThread isMainThread]) return;
    @autoreleasepool {
        NSMenu *bar = NSApp.mainMenu;
        NSMenu *application = bar.itemArray.firstObject.submenu;
        NSMenu *file = topMenu(bar, fileName);
        NSMenu *help = topMenu(bar, helpName);
        if (!application || application == file || application == help) return;
        NSInteger index = 0;
        transfer(help, about, application, &index);
        transfer(help, updates, application, &index);
        if (index) [application insertItem:[NSMenuItem separatorItem] atIndex:index++];
        NSInteger before = index;
        transfer(file, settings, application, &index);
        if (index > before) [application insertItem:[NSMenuItem separatorItem] atIndex:index++];
        if (index && ![application itemWithTitle:[NSString stringWithUTF8String:services]]) {
            NSString *title = [NSString stringWithUTF8String:services];
            NSMenuItem *entry = [application insertItemWithTitle:title action:NULL keyEquivalent:@"" atIndex:index++];
            NSMenu *submenu = [[NSMenu alloc] initWithTitle:title];
            entry.submenu = submenu;
            NSApp.servicesMenu = submenu;
#if !__has_feature(objc_arc)
            [submenu release];
#endif
            [application insertItem:[NSMenuItem separatorItem] atIndex:index];
        }
        if (help) {
            NSApp.helpMenu = help;
            // AppKit convention puts Help after the system's Window menu.
            NSInteger helpIndex = [bar indexOfItemWithSubmenu:help];
            if (helpIndex >= 0 && helpIndex < bar.numberOfItems - 1) {
                NSMenuItem *entry = [bar itemAtIndex:helpIndex];
#if !__has_feature(objc_arc)
                [entry retain];
#endif
                [bar removeItem:entry];
                [bar addItem:entry];
#if !__has_feature(objc_arc)
                [entry release];
#endif
            }
        }
    }
}
