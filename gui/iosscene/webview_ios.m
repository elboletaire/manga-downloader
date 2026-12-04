// Copyright (C) 2023-2026 Òscar Casajuana Alonso

#import <UIKit/UIKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

// Wails 3.1.0 insets its web view by the safe area, which leaves bands of the window's colour
// around the page. The page pads itself with the safe area (styles.css), so the web view takes
// the whole screen and the page's own surfaces reach the edges.
@interface WailsViewController : UIViewController
@property (nonatomic, strong) WKWebView *webView;
@end

@interface WailsViewController (MangaDownloaderFullScreen)
- (void)md_viewDidLayoutSubviews;
- (void)md_viewSafeAreaInsetsDidChange;
@end

// the document-start script that holds the insets, and its source
static char mdInsetsScriptKey;

// Replaces Wails 3.1.0's viewDidLayoutSubviews, which also lays out the native tab bar the app
// doesn't use, and adds to its viewSafeAreaInsetsDidChange. A category can't override a method
// its class defines, so +load swaps the implementations in; version_test.go fails on a Wails
// upgrade until both are checked again.
@implementation WailsViewController (MangaDownloaderFullScreen)

+ (void)load {
    Method original = class_getInstanceMethod(self, @selector(viewDidLayoutSubviews));
    Method replacement = class_getInstanceMethod(self, @selector(md_viewDidLayoutSubviews));
    method_setImplementation(original, method_getImplementation(replacement));
    // exchanged, not replaced: Wails' own still runs (it emits common:safeArea)
    method_exchangeImplementations(class_getInstanceMethod(self, @selector(viewSafeAreaInsetsDidChange)),
                                   class_getInstanceMethod(self, @selector(md_viewSafeAreaInsetsDidChange)));
}

- (void)md_viewDidLayoutSubviews {
    [super viewDidLayoutSubviews];
    self.webView.frame = self.view.bounds;
    [self md_applyInsets];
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

- (void)md_viewSafeAreaInsetsDidChange {
    [self md_viewSafeAreaInsetsDidChange]; // Wails' implementation, after the exchange
    [self md_applyInsets];
}

// env(safe-area-inset-*) now and then stays 0 for a document although the web view has the
// safe area (seen at launch, when a second load follows the first closely), which left the page
// under the status bar. So the safe area also reaches the page as the CSS variables Android's
// MainActivity sets (--inset-*), on the page shown and on every later document before it paints.
- (void)md_applyInsets {
    WKWebView *webView = self.webView;
    if (webView == nil) {
        return;
    }
    UIEdgeInsets safe = self.view.safeAreaInsets;
    NSString *source = [NSString stringWithFormat:
        @"(function(s){s.setProperty('--inset-top','%.2fpx');s.setProperty('--inset-right','%.2fpx');"
         "s.setProperty('--inset-bottom','%.2fpx');s.setProperty('--inset-left','%.2fpx');})(document.documentElement.style);",
        safe.top, safe.right, safe.bottom, safe.left];
    WKUserScript *current = objc_getAssociatedObject(self, &mdInsetsScriptKey);
    if ([current.source isEqualToString:source]) {
        return;
    }
    WKUserScript *script = [[WKUserScript alloc] initWithSource:source
                                                  injectionTime:WKUserScriptInjectionTimeAtDocumentStart
                                               forMainFrameOnly:YES];
    // a user script can't be taken out alone, so the others are put back
    WKUserContentController *content = webView.configuration.userContentController;
    NSArray<WKUserScript *> *scripts = [content.userScripts copy];
    [content removeAllUserScripts];
    for (WKUserScript *other in scripts) {
        if (![other.source isEqualToString:current.source]) {
            [content addUserScript:other];
        }
    }
    [content addUserScript:script];
    objc_setAssociatedObject(self, &mdInsetsScriptKey, script, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
    [webView evaluateJavaScript:source completionHandler:nil];
}

@end
