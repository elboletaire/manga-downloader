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

// Wails 3.1.0 creates its window in didFinishLaunching, with no scene, and the iOS 27 SDK
// kills such apps (wailsapp/wails#6377). This delegate adopts that window into the scene and
// forwards the scene lifecycle to the app delegate, so Wails' app events still fire.
@interface MangaDownloaderSceneDelegate : UIResponder <UIWindowSceneDelegate>
@property (strong, nonatomic) UIWindow *window;
@end

@implementation MangaDownloaderSceneDelegate

- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session options:(UISceneConnectionOptions *)connectionOptions {
    if (![scene isKindOfClass:[UIWindowScene class]]) {
        return;
    }
    UIWindowScene *windowScene = (UIWindowScene *)scene;
    id appDelegate = [UIApplication sharedApplication].delegate;
    UIWindow *window = [appDelegate respondsToSelector:@selector(window)] ? [appDelegate window] : nil;
    if (window == nil) {
        window = [[UIWindow alloc] initWithWindowScene:windowScene];
        window.backgroundColor = [UIColor systemBackgroundColor];
        window.rootViewController = [[UIViewController alloc] init];
        if ([appDelegate respondsToSelector:@selector(setWindow:)]) {
            [appDelegate setWindow:window];
        }
    }
    window.windowScene = windowScene;
    window.frame = windowScene.coordinateSpace.bounds;
    self.window = window;
    [window makeKeyAndVisible];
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

- (void)sceneDidBecomeActive:(UIScene *)scene {
    id app = [UIApplication sharedApplication];
    id delegate = [app delegate];
    if ([delegate respondsToSelector:@selector(applicationDidBecomeActive:)]) {
        [delegate applicationDidBecomeActive:app];
    }
}

- (void)sceneWillResignActive:(UIScene *)scene {
    id app = [UIApplication sharedApplication];
    id delegate = [app delegate];
    if ([delegate respondsToSelector:@selector(applicationWillResignActive:)]) {
        [delegate applicationWillResignActive:app];
    }
}

- (void)sceneWillEnterForeground:(UIScene *)scene {
    id app = [UIApplication sharedApplication];
    id delegate = [app delegate];
    if ([delegate respondsToSelector:@selector(applicationWillEnterForeground:)]) {
        [delegate applicationWillEnterForeground:app];
    }
}

- (void)sceneDidEnterBackground:(UIScene *)scene {
    id app = [UIApplication sharedApplication];
    id delegate = [app delegate];
    if ([delegate respondsToSelector:@selector(applicationDidEnterBackground:)]) {
        [delegate applicationDidEnterBackground:app];
    }
}

@end
