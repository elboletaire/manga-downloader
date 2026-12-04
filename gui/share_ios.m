// Copyright (C) 2023-2026 Òscar Casajuana Alonso

#import <UIKit/UIKit.h>
#include "_cgo_export.h"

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

// fileURLsFromPaths turns newline-separated paths into file URLs, which handles
// directories too.
static NSArray<NSURL *> *fileURLsFromPaths(NSString *newlineSeparatedPaths) {
    NSMutableArray *items = [NSMutableArray array];
    for (NSString *path in [newlineSeparatedPaths componentsSeparatedByString:@"\n"]) {
        if (path.length) [items addObject:[NSURL fileURLWithPath:path]];
    }
    return items;
}

// presentShareSheet presents UIActivityViewController with the items. It must run on
// the main thread. With an id other than 0 the outcome goes to mdShareFinished.
static void presentShareSheet(NSArray<NSURL *> *items, unsigned long long id) {
    if (items.count == 0) return;
    UIActivityViewController *avc =
        [[UIActivityViewController alloc] initWithActivityItems:items applicationActivities:nil];
    UIViewController *top = topViewController();
    if (!top) return;
    if (id != 0) {
        avc.completionWithItemsHandler = ^(UIActivityType activityType, BOOL completed,
                                           NSArray *returnedItems, NSError *error) {
            NSLog(@"share sheet finished: activity=%@ completed=%d", activityType, completed);
            mdShareFinished(id, (char *)(activityType.UTF8String ?: ""), completed ? 1 : 0);
        };
    }
    // iPad needs an anchor for the popover: the centre of the view
    if (avc.popoverPresentationController) {
        avc.popoverPresentationController.sourceView = top.view;
        avc.popoverPresentationController.sourceRect =
            CGRectMake(CGRectGetMidX(top.view.bounds), CGRectGetMidY(top.view.bounds), 0, 0);
        avc.popoverPresentationController.permittedArrowDirections = 0;
    }
    [top presentViewController:avc animated:YES completion:nil];
}

// ios_share_files presents UIActivityViewController with a file URL per line of
// paths. It's called from Go on any thread, so the UIKit work runs on the main one.
// An id other than 0 asks for the outcome through mdShareFinished.
void ios_share_files(const char *newlineSeparatedPaths, unsigned long long id) {
    NSString *joined = [NSString stringWithUTF8String:newlineSeparatedPaths];
    dispatch_async(dispatch_get_main_queue(), ^{
        presentShareSheet(fileURLsFromPaths(joined), id);
    });
}

// ios_open_files opens folderURL (a shareddocuments:// URL) in the Files app. When
// Files refuses it, or there is no URL, the share sheet gets the paths instead, so
// the saved files can still be sent somewhere. Called from Go on any thread.
void ios_open_files(const char *folderURL, const char *newlineSeparatedPaths) {
    NSString *folder = [NSString stringWithUTF8String:folderURL];
    NSString *joined = [NSString stringWithUTF8String:newlineSeparatedPaths];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSArray<NSURL *> *items = fileURLsFromPaths(joined);
        NSURL *url = folder.length ? [NSURL URLWithString:folder] : nil;
        if (!url) {
            if (folder.length) NSLog(@"ios_open_files: invalid URL %@, showing the share sheet", folder);
            presentShareSheet(items, 0);
            return;
        }
        // The completion runs on the main thread, so it can present directly.
        [[UIApplication sharedApplication] openURL:url
                                           options:@{}
                                 completionHandler:^(BOOL ok) {
            if (ok) return;
            NSLog(@"ios_open_files: Files refused %@, showing the share sheet", folder);
            presentShareSheet(items, 0);
        }];
    });
}
