// Copyright (C) 2023-2026 Òscar Casajuana Alonso

#import <UIKit/UIKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

// Wails 3.1.0 insets its web view by the safe area, which leaves bands of the window's colour
// around the page. The page pads itself with env(safe-area-inset-*) (styles.css), so the web
// view takes the whole screen and the page's own surfaces reach the edges.
@interface WailsViewController : UIViewController
@property (nonatomic, strong) WKWebView *webView;
@end

@interface WailsViewController (MangaDownloaderFullScreen)
- (void)md_viewDidLayoutSubviews;
@end

// Replaces Wails 3.1.0's viewDidLayoutSubviews, which also lays out the native tab bar the app
// doesn't use. A category can't override a method its class defines, so +load swaps the
// implementation in; version_test.go fails on a Wails upgrade until it's checked again.
@implementation WailsViewController (MangaDownloaderFullScreen)

+ (void)load {
    Method original = class_getInstanceMethod(self, @selector(viewDidLayoutSubviews));
    Method replacement = class_getInstanceMethod(self, @selector(md_viewDidLayoutSubviews));
    method_setImplementation(original, method_getImplementation(replacement));
}

- (void)md_viewDidLayoutSubviews {
    [super viewDidLayoutSubviews];
    self.webView.frame = self.view.bounds;
    // Wails colours these once, at startup. The launch screen's colour follows the appearance,
    // so what shows behind the page (the edge under the status bar) is never the other scheme's.
    UIColor *background = [UIColor colorNamed:@"LaunchBackground"];
    if (background != nil) {
        self.view.backgroundColor = background;
        self.webView.backgroundColor = background;
        self.webView.scrollView.backgroundColor = background;
        self.webView.underPageBackgroundColor = background;
        self.view.window.backgroundColor = background;
    }
}

@end
