// The app behind birdcp's notifications on macOS, which shows the name and the
// icon of the app that sends one. birdcp starts it with the text in the
// environment. A click on a notification starts it without, and it shows the
// file in Finder.
#import <AppKit/AppKit.h>
#import <UserNotifications/UserNotifications.h>

static void quitAfter(double seconds) {
  dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(seconds * NSEC_PER_SEC)),
                 dispatch_get_main_queue(), ^{ exit(0); });
}

@interface Delegate : NSObject <NSApplicationDelegate, UNUserNotificationCenterDelegate>
@end

@implementation Delegate
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
    didReceiveNotificationResponse:(UNNotificationResponse *)response
             withCompletionHandler:(void (^)(void))done {
  NSString *path = response.notification.request.content.userInfo[@"path"];
  dispatch_async(dispatch_get_main_queue(), ^{
    if (path.length > 0 && [NSFileManager.defaultManager fileExistsAtPath:path]) {
      [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[ [NSURL fileURLWithPath:path] ]];
    }
    done();
    quitAfter(1);
  });
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))done {
  done(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList);
}

- (void)applicationDidFinishLaunching:(NSNotification *)unused {
  NSDictionary<NSString *, NSString *> *env = NSProcessInfo.processInfo.environment;
  NSString *title = env[@"BIRDCP_TITLE"];
  if (title.length == 0) {
    quitAfter(5);  // the click arrives first
    return;
  }
  UNMutableNotificationContent *content = [UNMutableNotificationContent new];
  content.title = title;
  content.body = env[@"BIRDCP_MESSAGE"] ?: @"";
  content.userInfo = @{@"path" : env[@"BIRDCP_PATH"] ?: @""};
  UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
  // The first time, macOS asks the user, and this waits for the answer.
  [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert
                        completionHandler:^(BOOL granted, NSError *error) {
    if (!granted) {
      fprintf(stderr, "not allowed: %s\n", error.localizedDescription.UTF8String ?: "");
      exit(0);
    }
    UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:NSUUID.UUID.UUIDString
                                                                          content:content
                                                                          trigger:nil];
    [center addNotificationRequest:request withCompletionHandler:^(NSError *failed) {
      if (failed) {
        fprintf(stderr, "%s\n", failed.localizedDescription.UTF8String);
      }
      quitAfter(1);
    }];
  }];
}
@end

// The system keeps only weak references to it.
static Delegate *delegate;

int main(void) {
  @autoreleasepool {
    delegate = [Delegate new];
    NSApplication.sharedApplication.delegate = delegate;
    UNUserNotificationCenter.currentNotificationCenter.delegate = delegate;
    [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    [NSApp run];
  }
}
