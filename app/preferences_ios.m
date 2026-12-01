//go:build ios

#import <Foundation/Foundation.h>

// userDefaultsString returns a copy of the string stored for key that the caller must free,
// or NULL if there is none.
char *userDefaultsString(const char *key) {
    NSString *value = [[NSUserDefaults standardUserDefaults] stringForKey:[NSString stringWithUTF8String:key]];
    if (value == nil) {
        return NULL;
    }
    return strdup([value UTF8String]);
}

void setUserDefaultsString(const char *key, const char *value) {
    [[NSUserDefaults standardUserDefaults] setObject:[NSString stringWithUTF8String:value]
                                              forKey:[NSString stringWithUTF8String:key]];
}
