//go:build !ci && ios

#import <UIKit/UIKit.h>

char *documentsPath() {
#if TARGET_OS_TV
    // tvOS apps cannot write to Documents, the caches directory is the only local storage.
    NSArray *paths = NSSearchPathForDirectoriesInDomains(NSCachesDirectory, NSUserDomainMask, YES);
#else
    NSArray *paths = NSSearchPathForDirectoriesInDomains(NSDocumentDirectory, NSUserDomainMask, YES);
#endif
    NSString *path = paths.firstObject;
    return [path UTF8String];
}