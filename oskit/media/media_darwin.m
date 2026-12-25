// The Mac's camera, microphone and location permission (media_darwin.h).

#import <AVFoundation/AVFoundation.h>
#import <AppKit/AppKit.h>
#import <CoreLocation/CoreLocation.h>

#include "media_darwin.h"

#include "_cgo_export.h"

static BOOL HasBundle(void) {
  return NSBundle.mainBundle.bundleIdentifier != nil;
}

static AVMediaType TypeOf(int kind) {
  return kind == 0 ? AVMediaTypeVideo : AVMediaTypeAudio;
}

// Whether the Mac has a device of type: a Mac Studio or mini may have no camera, and one with
// none has nothing for macOS to let the app use. Asked then, macOS never answers.
static BOOL HasDevice(AVMediaType type) {
  return [AVCaptureDevice defaultDeviceWithMediaType:type] != nil;
}

// Asks macOS for location, and hears its answer. One for the app's life: macOS takes a question
// down with the manager that asked it.
@interface OSKitLocation : NSObject <CLLocationManagerDelegate>
@end

@implementation OSKitLocation {
  CLLocationManager* _manager;
  void (^_answered)(void);
}

+ (OSKitLocation*)shared {
  static OSKitLocation* shared;
  if (!shared) {
    shared = [[OSKitLocation alloc] init];
  }
  return shared;
}

- (instancetype)init {
  if ((self = [super init])) {
    _manager = [[CLLocationManager alloc] init];
    _manager.delegate = self;
  }
  return self;
}

- (CLAuthorizationStatus)status {
  return _manager.authorizationStatus;
}

- (void)ask:(void (^)(void))answered {
  _answered = answered;
  [_manager requestWhenInUseAuthorization];
}

- (void)locationManagerDidChangeAuthorization:(CLLocationManager*)manager {
  if (_answered && self.status != kCLAuthorizationStatusNotDetermined) {
    void (^answered)(void) = _answered;
    _answered = nil;
    answered();
  }
}

@end

int oskit_media_location_services(void) {
  return CLLocationManager.locationServicesEnabled;
}

int oskit_media_allowed(int kind) {
  if (kind == 2) {
    return !HasBundle() || OSKitLocation.shared.status == kCLAuthorizationStatusAuthorizedAlways;
  }
  if (!HasBundle() || !HasDevice(TypeOf(kind))) {
    return 1;
  }
  return [AVCaptureDevice authorizationStatusForMediaType:TypeOf(kind)] ==
         AVAuthorizationStatusAuthorized;
}

static void Answer(void) {
  dispatch_async(dispatch_get_main_queue(), ^{
    oskitMediaAnswered(oskit_media_allowed(0), oskit_media_allowed(1), oskit_media_allowed(2));
  });
}

// Asks for each kind in turn, location last: macOS shows one question at a time.
static void AskFor(NSArray<AVMediaType>* types, NSUInteger i, BOOL location) {
  if (i == types.count) {
    dispatch_async(dispatch_get_main_queue(), ^{
      if (location && OSKitLocation.shared.status == kCLAuthorizationStatusNotDetermined) {
        [OSKitLocation.shared ask:^{
          Answer();
        }];
      } else {
        Answer();
      }
    });
    return;
  }
  if (!HasDevice(types[i]) ||
      [AVCaptureDevice authorizationStatusForMediaType:types[i]] != AVAuthorizationStatusNotDetermined) {
    AskFor(types, i + 1, location);
    return;
  }
  [AVCaptureDevice requestAccessForMediaType:types[i]
                           completionHandler:^(BOOL granted) {
                             AskFor(types, i + 1, location);
                           }];
}

void oskit_media_ask(int camera, int microphone, int location) {
  if (!HasBundle()) {
    Answer();
    return;
  }
  NSMutableArray<AVMediaType>* types = [NSMutableArray array];
  if (camera) {
    [types addObject:AVMediaTypeVideo];
  }
  if (microphone) {
    [types addObject:AVMediaTypeAudio];
  }
  AskFor(types, 0, location);
}

void oskit_media_open_settings(int kind) {
  NSString* pane = kind == 0 ? @"Privacy_Camera" : kind == 1 ? @"Privacy_Microphone" : @"Privacy_LocationServices";
  NSURL* url = [NSURL
      URLWithString:[@"x-apple.systempreferences:com.apple.preference.security?" stringByAppendingString:pane]];
  dispatch_async(dispatch_get_main_queue(), ^{
    [NSWorkspace.sharedWorkspace openURL:url];
  });
}

void oskit_media_watch_return(void) {
  dispatch_async(dispatch_get_main_queue(), ^{
    static id observer;
    if (observer) {
      return;
    }
    observer = [NSNotificationCenter.defaultCenter
        addObserverForName:NSApplicationDidBecomeActiveNotification
                    object:nil
                     queue:NSOperationQueue.mainQueue
                usingBlock:^(NSNotification* note) {
                  oskitMediaReturned();
                }];
  });
}
