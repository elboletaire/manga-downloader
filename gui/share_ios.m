// Copyright (C) 2023-2026 Òscar Casajuana Alonso

#import <UIKit/UIKit.h>

// The top view controller of the key window, to present the share sheet from. With
// no key window yet (a scene still coming up), the first active scene's window.
static UIViewController *topViewController(void) {
    UIWindow *window = nil;
    UIWindow *fallback = nil;
    for (UIScene *scene in [UIApplication sharedApplication].connectedScenes) {
        if (![scene isKindOfClass:[UIWindowScene class]]) continue;
        UIWindowScene *windowScene = (UIWindowScene *)scene;
        for (UIWindow *w in windowScene.windows) {
            if (w.isKeyWindow) window = w;
        }
        if (!fallback && windowScene.activationState == UISceneActivationStateForegroundActive) {
            fallback = windowScene.windows.firstObject;
        }
    }
    UIViewController *top = (window ?: fallback).rootViewController;
    while (top.presentedViewController) top = top.presentedViewController;
    return top;
}

// ios_share_files presents UIActivityViewController with a file URL per line of
// paths. It's called from Go on any thread, so the UIKit work runs on the main one.
void ios_share_files(const char *newlineSeparatedPaths) {
    NSString *joined = [NSString stringWithUTF8String:newlineSeparatedPaths];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSMutableArray *items = [NSMutableArray array];
        for (NSString *path in [joined componentsSeparatedByString:@"\n"]) {
            if (path.length) [items addObject:[NSURL fileURLWithPath:path]];
        }
        if (items.count == 0) return;
        UIActivityViewController *avc =
            [[UIActivityViewController alloc] initWithActivityItems:items applicationActivities:nil];
        UIViewController *top = topViewController();
        if (!top) return;
        // iPad needs an anchor for the popover: the centre of the view
        if (avc.popoverPresentationController) {
            avc.popoverPresentationController.sourceView = top.view;
            avc.popoverPresentationController.sourceRect =
                CGRectMake(CGRectGetMidX(top.view.bounds), CGRectGetMidY(top.view.bounds), 0, 0);
            avc.popoverPresentationController.permittedArrowDirections = 0;
        }
        [top presentViewController:avc animated:YES completion:nil];
    });
}
