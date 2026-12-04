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
// doesn't use, and wraps its viewSafeAreaInsetsDidChange. A category can't override a method
// its class defines, so +load swaps them in; version_test.go pins the Wails version checked.
@implementation WailsViewController (MangaDownloaderFullScreen)

+ (void)load {
    // Only this class's own method tables are written: were Wails to drop an override, swapping
    // the inherited method would change UIViewController's, for every view controller.
    Method layout = class_getInstanceMethod(self, @selector(md_viewDidLayoutSubviews));
    class_replaceMethod(self, @selector(viewDidLayoutSubviews), method_getImplementation(layout),
                        method_getTypeEncoding(layout));
    SEL insets = @selector(viewSafeAreaInsetsDidChange);
    SEL wrapper = @selector(md_viewSafeAreaInsetsDidChange);
    Method original = class_getInstanceMethod(self, insets);
    Method wrapped = class_getInstanceMethod(self, wrapper);
    // the wrapper calls the original under its own name: Wails' (it emits common:safeArea), or
    // UIViewController's when the class has none
    if (class_addMethod(self, insets, method_getImplementation(wrapped), method_getTypeEncoding(wrapped))) {
        class_replaceMethod(self, wrapper, method_getImplementation(original), method_getTypeEncoding(original));
    } else {
        method_exchangeImplementations(original, wrapped);
    }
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
    [self md_viewSafeAreaInsetsDidChange]; // the original, after +load
    [self md_applyInsets];
}

// Sets the safe area on the page as the CSS variables Android's MainActivity sets (--inset-*),
// now and on every later document before it paints, since env() can stay 0 (see the gui skill).
- (void)md_applyInsets {
    WKWebView *webView = self.webView;
    if (webView == nil) {
        return;
    }
    UIEdgeInsets safe = self.view.safeAreaInsets;
    // WKUserScript takes no origin list, so the script itself leaves any page but the app's alone:
    // wails://localhost, with the dev server's port in a dev build
    NSString *source = [NSString stringWithFormat:
        @"(function(){if(location.protocol!=='wails:'||location.hostname!=='localhost')return;"
         "var s=document.documentElement.style;"
         "s.setProperty('--inset-top','%.2fpx');s.setProperty('--inset-right','%.2fpx');"
         "s.setProperty('--inset-bottom','%.2fpx');s.setProperty('--inset-left','%.2fpx');})();",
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
