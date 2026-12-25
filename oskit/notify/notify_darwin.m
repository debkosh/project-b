// The Mac's notifications (notify_darwin.h), through UNUserNotificationCenter.

#import <AppKit/AppKit.h>
#import <UserNotifications/UserNotifications.h>

#include "notify_darwin.h"

#include "_cgo_export.h"

static void OnMain(dispatch_block_t block) {
  if (NSThread.isMainThread) {
    block();
  } else {
    dispatch_async(dispatch_get_main_queue(), block);
  }
}

// macOS's notification centre needs an app bundle: a bare binary posts nothing.
static BOOL HasBundle(void) {
  return NSBundle.mainBundle.bundleIdentifier != nil;
}

// What the person is asked to allow, all at once. macOS's question names all three whichever
// are asked, and one added later to those allowed needs no second question; but the Dock shows
// no badge of an app that never asked for them (a trial in the VM, 2026-12-15).
static const UNAuthorizationOptions kAllowed =
    UNAuthorizationOptionAlert | UNAuthorizationOptionSound | UNAuthorizationOptionBadge;

static NSString* String(const char* s) {
  return [NSString stringWithUTF8String:s] ?: @"";
}

// The category of a note's buttons, by their ids and words, so notes with the same buttons share one.
static NSString* const kCategoryPrefix = @"oskit.";

// Shows notes while the app is in front too, and takes their clicks.
@interface OskitNotifyDelegate : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation OskitNotifyDelegate

- (void)userNotificationCenter:(UNUserNotificationCenter*)center
       willPresentNotification:(UNNotification*)notification
         withCompletionHandler:
             (void (^)(UNNotificationPresentationOptions))completionHandler {
  completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList |
                    UNNotificationPresentationOptionSound);
}

- (void)userNotificationCenter:(UNUserNotificationCenter*)center
    didReceiveNotificationResponse:(UNNotificationResponse*)response
             withCompletionHandler:(void (^)(void))completionHandler {
  NSString* identifier = response.notification.request.identifier;
  NSString* action = response.actionIdentifier;
  if ([action isEqualToString:UNNotificationDismissActionIdentifier]) {
    action = @"closed";  // Closed: only a note that Closes has a category that tells it.
  } else if ([action isEqualToString:UNNotificationDefaultActionIdentifier]) {
    action = @"";
  }
  dispatch_async(dispatch_get_main_queue(), ^{
    oskitNotifyClicked((char*)identifier.UTF8String, (char*)action.UTF8String);
  });
  completionHandler();
}

@end

static UNUserNotificationCenter* Center(void) {
  static OskitNotifyDelegate* delegate;
  UNUserNotificationCenter* center = UNUserNotificationCenter.currentNotificationCenter;
  if (!delegate) {
    delegate = [[OskitNotifyDelegate alloc] init];
    center.delegate = delegate;
  }
  return center;
}

void oskit_notify_listen(void) {
  if (!HasBundle()) {
    return;
  }
  OnMain(^{
    Center();
  });
}

// Adds category to the centre's own, keeping every other, then runs then. Two notes at once each
// add theirs to what the centre had, so ours are kept here and set together.
static void AddCategory(UNUserNotificationCenter* center,
                        UNNotificationCategory* category,
                        dispatch_block_t then) {
  static NSMutableDictionary<NSString*, UNNotificationCategory*>* ours;
  static dispatch_once_t once;
  dispatch_once(&once, ^{
    ours = [NSMutableDictionary dictionary];
  });
  [center getNotificationCategoriesWithCompletionHandler:^(NSSet<UNNotificationCategory*>* existing) {
    @synchronized(ours) {
      if (!ours[category.identifier]) {
        ours[category.identifier] = category;
        NSMutableDictionary* all = [NSMutableDictionary dictionary];
        for (UNNotificationCategory* c in existing) {
          all[c.identifier] = c;
        }
        [all addEntriesFromDictionary:ours];
        [center setNotificationCategories:[NSSet setWithArray:all.allValues]];
      }
    }
    then();
  }];
}

void oskit_notify_show(const char* id,
                       const char* title,
                       const char* subtitle,
                       const char* body,
                       const char** action_ids,
                       const char** action_labels,
                       int n_actions,
                       int closes) {
  if (!HasBundle()) {
    return;
  }
  UNMutableNotificationContent* content = [[UNMutableNotificationContent alloc] init];
  content.title = String(title);
  content.subtitle = String(subtitle);
  content.body = String(body);
  content.threadIdentifier = String(subtitle);
  UNNotificationCategory* category = nil;
  if (n_actions > 0 || closes) {
    NSMutableArray<UNNotificationAction*>* actions = [NSMutableArray array];
    NSMutableArray<NSString*>* ids = [NSMutableArray array];
    for (int i = 0; i < n_actions; i++) {
      [actions addObject:[UNNotificationAction actionWithIdentifier:String(action_ids[i])
                                                              title:String(action_labels[i])
                                                            options:UNNotificationActionOptionForeground]];
      [ids addObject:String(action_ids[i])];
      [ids addObject:String(action_labels[i])];
    }
    NSString* name = [NSString stringWithFormat:@"%@%d.%@", kCategoryPrefix, closes,
                                                [ids componentsJoinedByString:@"\n"]];
    category = [UNNotificationCategory categoryWithIdentifier:name
                                                      actions:actions
                                            intentIdentifiers:@[]
                                                      options:closes ? UNNotificationCategoryOptionCustomDismissAction
                                                                     : UNNotificationCategoryOptionNone];
    content.categoryIdentifier = name;
  }
  UNNotificationRequest* request = [UNNotificationRequest requestWithIdentifier:String(id)
                                                                        content:content
                                                                        trigger:nil];
  OnMain(^{
    UNUserNotificationCenter* center = Center();
    [center requestAuthorizationWithOptions:kAllowed
                          completionHandler:^(BOOL granted, NSError* error) {
                            if (!granted) {
                              return;
                            }
                            dispatch_block_t add = ^{
                              [center addNotificationRequest:request withCompletionHandler:nil];
                            };
                            if (category) {
                              AddCategory(center, category, add);
                            } else {
                              add();
                            }
                          }];
  });
}

void oskit_notify_remove(const char* id) {
  if (!HasBundle()) {
    return;
  }
  NSArray* ids = @[ String(id) ];
  OnMain(^{
    [Center() removeDeliveredNotificationsWithIdentifiers:ids];
    [Center() removePendingNotificationRequestsWithIdentifiers:ids];
  });
}

void oskit_notify_badge(const char* label) {
  NSString* text = String(label);
  OnMain(^{
    // The label wanted now: an answer may come long after the label that asked has changed.
    static NSString* wanted;
    wanted = text.length ? text : nil;
    if (!wanted || !HasBundle()) {
      NSApp.dockTile.badgeLabel = wanted;
      return;
    }
    [Center() requestAuthorizationWithOptions:kAllowed
                            completionHandler:^(BOOL granted, NSError* error) {
                              OnMain(^{
                                NSApp.dockTile.badgeLabel = wanted;
                              });
                            }];
  });
}

void oskit_notify_answer(void) {
  dispatch_async(dispatch_get_main_queue(), ^{
    oskitNotifyAnswered(1);
  });
}
