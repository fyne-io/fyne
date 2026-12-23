//go:build !ci && !wasm && !test_web_driver && !mobile && !tinygo

#import <Foundation/Foundation.h>
#if __MAC_OS_X_VERSION_MAX_ALLOWED >= 101400 || TARGET_OS_IPHONE || TARGET_IPHONE_SIMULATOR
#import <UserNotifications/UserNotifications.h>
#endif

static int notifyNum = 0;

extern void fallbackSend(char *cTitle, char *cBody, bool silent);
extern void fallbackSchedule(char *cID, char *cTitle, char *cBody, bool silent, double when);

bool isBundled() {
    return [[NSBundle mainBundle] bundleIdentifier] != nil;
}

#if __MAC_OS_X_VERSION_MAX_ALLOWED >= 101400 || TARGET_OS_IPHONE || TARGET_IPHONE_SIMULATOR
void doSendNotification(UNUserNotificationCenter *center, NSString *title, NSString *body, bool silent) {
    UNMutableNotificationContent *content = [UNMutableNotificationContent new];
    [content autorelease];
    content.title = title;
    content.body = body;
    if (!silent) {
        content.sound = [UNNotificationSound defaultSound];
    }

    notifyNum++;
    NSString *identifier = [NSString stringWithFormat:@"fyne-notify-%d", notifyNum];
    UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:identifier
        content:content trigger:nil];

    [center addNotificationRequest:request withCompletionHandler:^(NSError * _Nullable error) {
        if (error != nil) {
            NSLog(@"Could not send notification: %@", error);
        }
    }];
}

void sendNotification(char *cTitle, char *cBody, bool silent) {
    UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
    NSString *title = [NSString stringWithUTF8String:cTitle];
    NSString *body = [NSString stringWithUTF8String:cBody];

    UNAuthorizationOptions options = UNAuthorizationOptionAlert | UNAuthorizationOptionSound;
    [center requestAuthorizationWithOptions:options
        completionHandler:^(BOOL granted, NSError *_Nullable error) {
            if (!granted) {
                if (error != NULL) {
                    NSLog(@"Error asking for permission to send notifications %@", error);
                    // this happens if our app was not signed, so do it the old way
                    fallbackSend((char *)[title UTF8String], (char *)[body UTF8String], silent);
                } else {
                    NSLog(@"Unable to get permission to send notifications");
                }
            } else {
                doSendNotification(center, title, body, silent);
            }
        }];
}

bool scheduleNotification(char *cID, char *cTitle, char *cBody, bool silent, double seconds) {
    if (seconds <= 0) {
        return false;
    }

    UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
    NSString *identifier = [NSString stringWithUTF8String:cID];
    NSString *title = [NSString stringWithUTF8String:cTitle];
    NSString *body = [NSString stringWithUTF8String:cBody];

    UNMutableNotificationContent *content = [UNMutableNotificationContent new];
    [content autorelease];
    content.title = title;
    content.body = body;
    if (!silent) {
        content.sound = [UNNotificationSound defaultSound];
    }

    UNTimeIntervalNotificationTrigger *trigger =
        [UNTimeIntervalNotificationTrigger triggerWithTimeInterval:seconds repeats:NO];
    UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:identifier
        content:content trigger:trigger];

    // the absolute delivery time, in case we have to hand over to the in-process scheduler
    double when = [[NSDate dateWithTimeIntervalSinceNow:seconds] timeIntervalSince1970];

    UNAuthorizationOptions options = UNAuthorizationOptionAlert | UNAuthorizationOptionSound;
    [center requestAuthorizationWithOptions:options
        completionHandler:^(BOOL granted, NSError *_Nullable error) {
            if (!granted) {
                if (error != NULL) {
                    NSLog(@"Error asking for permission to schedule notifications %@", error);
                    // this happens if our app was not signed, so do it the old way
                    fallbackSchedule((char *)[identifier UTF8String], (char *)[title UTF8String],
                        (char *)[body UTF8String], silent, when);
                } else {
                    NSLog(@"Unable to get permission to schedule notifications");
                }
                return;
            }
            [center addNotificationRequest:request withCompletionHandler:^(NSError * _Nullable err) {
                if (err != nil) {
                    NSLog(@"Could not schedule notification: %@", err);
                }
            }];
        }];
    return true;
}

void cancelScheduledNotification(char *cID) {
    UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
    NSString *identifier = [NSString stringWithUTF8String:cID];
    [center removePendingNotificationRequestsWithIdentifiers:@[identifier]];
}
#else
void sendNotification(char *cTitle, char *cBody, bool silent) {
	fallbackSend(cTitle, cBody, silent);
}

bool scheduleNotification(char *cID, char *cTitle, char *cBody, bool silent, double seconds) {
    return false;
}

void cancelScheduledNotification(char *cID) {
}
#endif
