//go:build darwin

#import <Foundation/Foundation.h>
#import <AppKit/AppKit.h>

void showShare(void *win, char *text, char *url, char *files, float x, float y, float width, float height) {
    NSWindow *window = (NSWindow*)win;

    NSMutableArray *items = [NSMutableArray array];
    if (text != NULL) {
        [items addObject:[NSString stringWithUTF8String:text]];
    }
    if (url != NULL) {
        NSString *link = [NSString stringWithUTF8String:url];
        NSURL *parsed = [NSURL URLWithString:link];
        if (parsed != nil) {
            [items addObject:parsed];
        } else {
            [items addObject:link];
        }
    }

    if (files != NULL) {
        // the paths of the files are separated by a new line
        NSString *paths = [NSString stringWithUTF8String:files];
        for (NSString *path in [paths componentsSeparatedByString:@"\n"]) {
            if ([path length] > 0) {
                [items addObject:[NSURL fileURLWithPath:path]];
            }
        }
    }

    // the picker tracks the mouse until it is dismissed, so it is opened once the current event has returned
    dispatch_async(dispatch_get_main_queue(), ^{
        NSView *view = [window contentView];
        if (view == nil) {
            return;
        }

        // the anchor is measured from the top left, convert for views that have their origin at the bottom
        NSRect bounds = [view bounds];
        CGFloat rectWidth = MAX(width * bounds.size.width, 1);
        CGFloat rectHeight = MAX(height * bounds.size.height, 1);
        CGFloat top = y * bounds.size.height;
        if (![view isFlipped]) {
            top = bounds.size.height - top - rectHeight;
        }
        NSRect anchor = NSMakeRect(x * bounds.size.width, top, rectWidth, rectHeight);

        NSSharingServicePicker *picker = [[[NSSharingServicePicker alloc] initWithItems:items] autorelease];
        [picker showRelativeToRect:anchor ofView:view preferredEdge:NSMinYEdge];
    });
}
