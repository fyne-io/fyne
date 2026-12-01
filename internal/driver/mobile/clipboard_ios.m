//go:build ios

#import <UIKit/UIKit.h>
#import <MobileCoreServices/MobileCoreServices.h>

#if TARGET_OS_TV
// There is no pasteboard on tvOS, so clipboard content is kept inside the app.
static NSString *clipboardContent = nil;

void setClipboardContent(char *content) {
    clipboardContent = [NSString stringWithUTF8String:content];
}

char *getClipboardContent() {
    return (char *) [clipboardContent UTF8String];
}
#else
void setClipboardContent(char *content) {
    NSString *value = [NSString stringWithUTF8String:content];
    [[UIPasteboard generalPasteboard] setString:value];
}

char *getClipboardContent() {
    NSString *str = [[UIPasteboard generalPasteboard] string];

    return (char *) [str UTF8String];
}
#endif
