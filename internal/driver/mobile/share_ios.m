//go:build ios

#import <UIKit/UIKit.h>

void showShare(char *title, char *text, char *url, char *files, float x, float y, float width, float height) {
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
    NSString *subject = nil;
    if (title != NULL) {
        subject = [NSString stringWithUTF8String:title];
    }

    dispatch_async(dispatch_get_main_queue(), ^{
        UIViewController *root = [[[UIApplication sharedApplication] delegate] window].rootViewController;
        if (root == nil) {
            return;
        }

        UIActivityViewController *share = [[[UIActivityViewController alloc]
            initWithActivityItems:items applicationActivities:nil] autorelease];
        if (subject != nil) {
            [share setValue:subject forKey:@"subject"];
        }

        // on iPad the options are shown in a popover which must be attached to an area of the view
        UIPopoverPresentationController *popover = share.popoverPresentationController;
        if (popover != nil) {
            CGRect bounds = root.view.bounds;
            popover.sourceView = root.view;
            popover.sourceRect = CGRectMake(x * bounds.size.width, y * bounds.size.height,
                width * bounds.size.width, height * bounds.size.height);
        }

        [root presentViewController:share animated:YES completion:nil];
    });
}
