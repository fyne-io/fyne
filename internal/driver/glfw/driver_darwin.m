//go:build darwin

#import <AppKit/AppKit.h>
#import <IOKit/pwr_mgt/IOPMLib.h>

IOPMAssertionID currentDisableID;

void setDisableDisplaySleep(BOOL disable) {
    if (!disable) {
        if (currentDisableID == 0) {
            return;
        }

        IOPMAssertionRelease(currentDisableID);
        currentDisableID = 0;
        return;
    }

    if (currentDisableID != 0) {
        return;
    }
    IOPMAssertionID assertionID;
    IOReturn success = IOPMAssertionCreateWithName(kIOPMAssertionTypeNoDisplaySleep,
        kIOPMAssertionLevelOn, (CFStringRef)@"App disabled screensaver", &assertionID);

    if (success == kIOReturnSuccess) {
        currentDisableID = assertionID;
    }
}

// https://developer.apple.com/documentation/appkit/nsevent/1528384-doubleclickinterval?language=objc
double doubleClickInterval() {
    return [NSEvent doubleClickInterval];
}

extern void systemDidWake();

// watchSystemWake reports when the system, or just its displays, wake from sleep.
// The blocks are delivered on the main thread, from inside the event poll.
void watchSystemWake() {
    NSNotificationCenter *center = [[NSWorkspace sharedWorkspace] notificationCenter];
    for (NSNotificationName name in @[NSWorkspaceDidWakeNotification, NSWorkspaceScreensDidWakeNotification]) {
        [center addObserverForName:name object:nil queue:[NSOperationQueue mainQueue]
            usingBlock:^(NSNotification *note) {
                systemDidWake();
            }];
    }
}

// updateNSGLContext re-attaches an OpenGL context to its view's drawable.
// Must be called on the main thread.
void updateNSGLContext(void *context) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    [(NSOpenGLContext *)context update];
#pragma clang diagnostic pop
}
