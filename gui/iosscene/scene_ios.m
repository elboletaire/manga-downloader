// Copyright (C) 2023-2026 Òscar Casajuana Alonso

#import <UIKit/UIKit.h>
#include "_cgo_export.h"

// Hands the link a share extension or another app opened, mangadownloader://open?url=…,
// to the app as text. Anything else is ignored.
static void MDHandleOpenURL(NSURL *url) {
    if ([url.scheme caseInsensitiveCompare:@"mangadownloader"] != NSOrderedSame ||
        url.host == nil || [url.host caseInsensitiveCompare:@"open"] != NSOrderedSame) {
        return;
    }
    NSURLComponents *parts = [NSURLComponents componentsWithURL:url resolvingAgainstBaseURL:NO];
    for (NSURLQueryItem *item in parts.queryItems) {
        if ([item.name isEqualToString:@"url"] && item.value.length > 0) {
            mdSharedText((char *)item.value.UTF8String);
            return;
        }
    }
}

// Wails 3.2 owns the scene lifecycle (WailsSceneDelegate creates the window, starts Go and emits
// the app events), but it takes no links. This subclass adds them and leaves the rest to Wails.
@interface WailsSceneDelegate : UIResponder <UIWindowSceneDelegate>
@end

@interface MangaDownloaderSceneDelegate : WailsSceneDelegate
@end

@implementation MangaDownloaderSceneDelegate

- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session options:(UISceneConnectionOptions *)connectionOptions {
    [super scene:scene willConnectToSession:session options:connectionOptions];
    for (UIOpenURLContext *context in connectionOptions.URLContexts) {
        MDHandleOpenURL(context.URL);
    }
}

// A link opened while the app runs, e.g. from a share extension.
- (void)scene:(UIScene *)scene openURLContexts:(NSSet<UIOpenURLContext *> *)URLContexts {
    for (UIOpenURLContext *context in URLContexts) {
        MDHandleOpenURL(context.URL);
    }
}

@end

// Wails' app delegate names WailsSceneDelegate for every new scene, whatever Info.plist says,
// so this one (named in build/ios/main.m) names ours.
@interface WailsAppDelegate : UIResponder <UIApplicationDelegate>
@end

@interface MangaDownloaderAppDelegate : WailsAppDelegate
@end

@implementation MangaDownloaderAppDelegate

- (UISceneConfiguration *)application:(UIApplication *)application configurationForConnectingSceneSession:(UISceneSession *)connectingSceneSession options:(UISceneConnectionOptions *)options {
    UISceneConfiguration *config = [[UISceneConfiguration alloc] initWithName:@"Default Configuration" sessionRole:connectingSceneSession.role];
    config.delegateClass = [MangaDownloaderSceneDelegate class];
    return config;
}

@end
