// Verify real AppKit menu ownership on the Apple Silicon packaging host.
#import <AppKit/AppKit.h>
#include <assert.h>
#include <stdio.h>

extern void openide_arrange_menu(const char *, const char *, const char *,
                                 const char *, const char *, const char *);

@interface MenuProbe : NSObject
@property(nonatomic) NSInteger calls;
- (void)openSettings:(NSMenuItem *)sender;
@end

@implementation MenuProbe
- (void)openSettings:(NSMenuItem *)sender {
    assert(sender.tag == 42);
    self.calls++;
}
@end

static NSMenu *addMenu(NSMenu *bar, NSString *name) {
    NSMenu *menu = [[NSMenu alloc] initWithTitle:name];
    // Viva supplies a titled submenu on an initially untitled item.
    NSMenuItem *entry = [[NSMenuItem alloc] init];
    entry.submenu = menu;
    [bar addItem:entry];
#if !__has_feature(objc_arc)
    [entry release];
    [menu release];
#endif
    return menu;
}

static NSMenuItem *action(NSMenu *menu, NSString *name, NSString *key) {
    NSMenuItem *item = [menu addItemWithTitle:name action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:key];
    item.target = NSApp;
    return item;
}

static void checkMenus(BOOL chinese) {
    NSMenu *bar = [[NSMenu alloc] initWithTitle:@"OpenIDE"];
    NSMenu *application = addMenu(bar, @"");
    NSMenuItem *quit = action(application, @"Quit OpenIDE", @"q");
    NSMenu *file = addMenu(bar, chinese ? @"文件" : @"File");
    action(file, @"Save", @"s");
    [file addItem:[NSMenuItem separatorItem]];
    NSMenuItem *settings = action(file, chinese ? @"设置" : @"Settings", @",");
    MenuProbe *probe = [[MenuProbe alloc] init];
    settings.target = probe;
    settings.action = @selector(openSettings:);
    settings.tag = 42;
    NSMenu *help = addMenu(bar, chinese ? @"帮助" : @"Help");
    help.autoenablesItems = NO;
    action(help, @"Guide", @"");
    [help addItem:[NSMenuItem separatorItem]];
    NSMenuItem *updates = action(help, @"Check for Updates", @"");
    updates.enabled = NO;
    NSMenuItem *about = action(help, chinese ? @"关于 OpenIDE" : @"About OpenIDE", @"");
    NSMenu *window = addMenu(bar, @"Window");
    NSApp.mainMenu = bar;
    NSApp.windowsMenu = window;
#if !__has_feature(objc_arc)
    [bar release];
#endif

    for (int i = 0; i < 2; ++i) {
        openide_arrange_menu(file.title.UTF8String, help.title.UTF8String, about.title.UTF8String,
                             updates.title.UTF8String, settings.title.UTF8String, "Services");
        [application update];
        assert(application.itemArray.firstObject == about);
        assert([application itemAtIndex:1] == updates && !updates.enabled);
        assert([application itemAtIndex:3] == settings);
        assert([settings.keyEquivalent isEqualToString:@","] && settings.target == probe);
        assert(settings.enabled && settings.action == @selector(openSettings:));
        assert([NSApp sendAction:settings.action to:settings.target from:settings]);
        assert(probe.calls == i + 1);
        assert(application.itemArray.lastObject == quit);
        assert(NSApp.servicesMenu && NSApp.windowsMenu == window && NSApp.helpMenu == help);
        assert(bar.itemArray.lastObject.submenu == help);
        assert(file.numberOfItems == 1 && help.numberOfItems >= 1);
        assert(!help.itemArray.lastObject.isSeparatorItem);
    }
    settings.target = nil;
#if !__has_feature(objc_arc)
    [probe release];
#endif
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
        checkMenus(NO);
        checkMenus(YES);
        puts("Verified OpenIDE AppKit menu placement, enabled state, shortcuts and command identity");
    }
    return 0;
}
