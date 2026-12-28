//go:build darwin

#import <AppKit/AppKit.h>
#import <objc/runtime.h>

extern void openedURLs(char **urls, int count);

// The application delegate belongs to GLFW, which does not handle requests to open files or URLs.
// This is added to its class so that macOS will send them to us, a file arrives as a file URL.
static void fyneOpenURLs(id self, SEL _cmd, NSApplication *application, NSArray<NSURL *> *urls) {
    int count = (int) urls.count;
    if (count == 0) {
        return;
    }

    char **list = malloc(sizeof(char *) * count);
    for (int i = 0; i < count; i++) {
        list[i] = (char *) [[urls[i] absoluteString] UTF8String];
    }
    openedURLs(list, count);
    free(list);
}

void listenForOpenedURLs() {
    // AppKit would otherwise treat a command line argument as a file to open, but the
    // arguments are already read by Fyne in the same way on every desktop system.
    [[NSUserDefaults standardUserDefaults] registerDefaults:@{@"NSTreatUnknownArgumentsAsOpen": @"NO"}];

    Class delegate = objc_getClass("GLFWApplicationDelegate");
    if (delegate == nil) {
        return;
    }
    class_addMethod(delegate, @selector(application:openURLs:), (IMP) fyneOpenURLs, "v@:@@");
}
