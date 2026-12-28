#import <Cocoa/Cocoa.h>

@interface Launcher : NSObject <NSApplicationDelegate>
@property(strong) NSStatusItem *item;
@property(strong) NSTask *server;
@property(strong) NSURL *url;
@property(copy) NSString *build;
@property CFMessagePortRef reopenPort;
@property BOOL openingUpdate;
@property BOOL stopping;
- (void)openGame:(id)sender;
@end

// Finder can send the reopen event to an older copy. Forward only a signal
// to the matching build, which always opens its own local URL.
static NSString *ReopenName(NSString *build) {
    return [NSBundle.mainBundle.bundleIdentifier stringByAppendingFormat:@".reopen.%@", build];
}

static CFDataRef Reopen(CFMessagePortRef port, SInt32 msg, CFDataRef data, void *info) {
    [(__bridge Launcher *)info openGame:nil];
    return NULL;
}

@implementation Launcher
- (void)fail:(NSString *)details {
    if (self.stopping) return;
    self.stopping = YES;
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"Не удалось запустить викторину";
    alert.informativeText = details;
    [alert runModal];
    [NSApp terminate:nil];
}

- (void)openGame:(id)sender {
    if (self.url && ![NSWorkspace.sharedWorkspace openURL:self.url]) {
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"Откройте ссылку в браузере";
        alert.informativeText = self.url.absoluteString;
        [alert runModal];
    }
}

- (void)copyLink:(id)sender {
    NSPasteboard *board = NSPasteboard.generalPasteboard;
    [board clearContents];
    [board setString:self.url.absoluteString forType:NSPasteboardTypeString];
}

- (void)ready:(NSURL *)url {
    if (self.stopping) return;
    self.url = url;
    self.item.button.title = [NSString stringWithFormat:@"Кнопка · %@", url.port];
    NSString *builtAt = NSBundle.mainBundle.infoDictionary[@"KnopkaBuiltAt"];
    NSString *version = [NSString stringWithFormat:@"Сборка %@ · %@", builtAt, self.build];
    NSString *quit = [NSString stringWithFormat:@"Остановить сервер на порту %@ и выйти", url.port];
    NSMenu *menu = self.item.menu;
    [menu removeAllItems];
    [menu addItemWithTitle:version action:nil keyEquivalent:@""];
    [menu addItemWithTitle:@"Открыть в браузере" action:@selector(openGame:) keyEquivalent:@"o"].target = self;
    [menu addItemWithTitle:@"Скопировать ссылку ведущего" action:@selector(copyLink:) keyEquivalent:@"c"].target = self;
    [menu addItem:[NSMenuItem separatorItem]];
    [menu addItemWithTitle:quit action:@selector(terminate:) keyEquivalent:@"q"];
    [self openGame:nil];
}

- (void)applicationDidFinishLaunching:(NSNotification *)note {
    self.build = NSBundle.mainBundle.infoDictionary[@"KnopkaBuild"];
    CFMessagePortContext context = { .info = (__bridge void *)self };
    self.reopenPort = CFMessagePortCreateLocal(NULL, (__bridge CFStringRef)ReopenName(self.build), Reopen, &context, NULL);
    if (self.reopenPort) CFMessagePortSetDispatchQueue(self.reopenPort, dispatch_get_main_queue());

    self.item = [NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
    self.item.button.title = @"Кнопка";
    self.item.menu = [NSMenu new];
    [self.item.menu addItemWithTitle:@"Завершить и остановить сервер" action:@selector(terminate:) keyEquivalent:@"q"];

    NSURL *executable = [NSBundle.mainBundle URLForAuxiliaryExecutable:@"knopka-server"];
    if (!executable) {
        [self fail:@"В приложении отсутствует файл сервера."];
        return;
    }
    NSMutableDictionary *env = NSProcessInfo.processInfo.environment.mutableCopy;
    env[@"PATH"] = [@"/opt/homebrew/bin:/usr/local/bin:" stringByAppendingString:env[@"PATH"] ?: @"/usr/bin:/bin"];
    NSPipe *pipe = [NSPipe pipe];
    self.server = [NSTask new];
    self.server.executableURL = executable;
    self.server.arguments = @[@"-open=false"];
    self.server.environment = env;
    self.server.standardOutput = pipe;
    self.server.standardError = pipe;
    NSError *error;
    if (![self.server launchAndReturnError:&error]) {
        [self fail:error.localizedDescription];
        return;
    }

    // Keep draining the pipe after startup. Only accept the local address
    // printed after the server has actually bound its listening socket.
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
        NSMutableData *startup = [NSMutableData data];
        NSString *message = nil;
        NSData *chunk;
        BOOL ready = NO;
        while ((chunk = pipe.fileHandleForReading.availableData).length) {
            if (ready || startup.length > 16384) continue;
            [startup appendData:chunk];
            message = [[NSString alloc] initWithData:startup encoding:NSUTF8StringEncoding];
            NSRange match = [message rangeOfString:@"http://localhost:[0-9]{1,5}(?=\\s)" options:NSRegularExpressionSearch];
            if (match.length) {
                NSURL *url = [NSURL URLWithString:[message substringWithRange:match]];
                ready = YES;
                dispatch_async(dispatch_get_main_queue(), ^{ [self ready:url]; });
            }
        }
        dispatch_async(dispatch_get_main_queue(), ^{
            [self fail:ready || !message.length ? @"Сервер остановился. Откройте «Кнопку» ещё раз." : message];
        });
    });
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 15 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        if (!self.url) [self fail:@"Сервер не сообщил адрес за 15 секунд."];
    });
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
    // NSBundle caches Info.plist. Read the file itself to detect a rebuild
    // at this path, without changing the server behind this copy's menu.
    NSURL *bundle = NSBundle.mainBundle.bundleURL;
    NSURL *plist = [bundle URLByAppendingPathComponent:@"Contents/Info.plist"];
    NSDictionary *disk = [NSDictionary dictionaryWithContentsOfURL:plist error:nil];
    NSString *target = disk[@"KnopkaBuild"];
    if (![target isKindOfClass:NSString.class] || !target.length || [target isEqual:self.build] ||
        ![disk[@"CFBundleIdentifier"] isEqual:NSBundle.mainBundle.bundleIdentifier]) {
        [self openGame:nil];
        return NO;
    }

    CFMessagePortRef other = CFMessagePortCreateRemote(NULL, (__bridge CFStringRef)ReopenName(target));
    if (other) {
        SInt32 result = CFMessagePortSendRequest(other, 0, NULL, 0.1, 0, NULL, NULL);
        CFRelease(other);
        if (result == kCFMessagePortSuccess) return NO;
    }
    if (self.openingUpdate) return NO;
    self.openingUpdate = YES;
    NSWorkspaceOpenConfiguration *config = NSWorkspaceOpenConfiguration.configuration;
    config.createsNewApplicationInstance = YES;
    [NSWorkspace.sharedWorkspace openApplicationAtURL:bundle configuration:config
        completionHandler:^(NSRunningApplication *running, NSError *error) {
        dispatch_async(dispatch_get_main_queue(), ^{
            self.openingUpdate = NO;
        });
    }];
    return NO;
}

- (void)applicationWillTerminate:(NSNotification *)note {
    self.stopping = YES;
    if (self.reopenPort) {
        CFMessagePortInvalidate(self.reopenPort);
        CFRelease(self.reopenPort);
    }
    if (self.server.running) {
        [self.server terminate];
        [self.server waitUntilExit];
    }
}
@end

int main(void) {
    @autoreleasepool {
        static Launcher *launcher;
        launcher = [Launcher new];
        NSApplication.sharedApplication.delegate = launcher;
        [NSApp run];
    }
    return 0;
}
