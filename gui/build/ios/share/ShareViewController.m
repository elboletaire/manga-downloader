// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// The share sheet's entry point. It hands the first web link to the app as a
// mangadownloader://open URL: the sandbox has no App Group to share it through.
#import <UIKit/UIKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <objc/message.h>

static BOOL MDIsWebURL(NSURL *url) {
    NSString *scheme = url.scheme.lowercaseString;
    return [scheme isEqualToString:@"http"] || [scheme isEqualToString:@"https"];
}

// a URL item, or a string that parses as one, when it is a web link
static NSURL *MDWebURLFromItem(id item) {
    NSURL *url = [item isKindOfClass:NSURL.class] ? item : nil;
    if (url == nil && [item isKindOfClass:NSString.class]) {
        url = [NSURL URLWithString:item];
    }
    return MDIsWebURL(url) ? url : nil;
}

// the first web link NSDataDetector finds in a text item
static NSURL *MDWebLinkInText(id item) {
    if (![item isKindOfClass:NSString.class]) {
        return nil;
    }
    NSString *text = item;
    NSDataDetector *detector = [NSDataDetector dataDetectorWithTypes:NSTextCheckingTypeLink error:nil];
    for (NSTextCheckingResult *match in [detector matchesInString:text options:0 range:NSMakeRange(0, text.length)]) {
        if (MDIsWebURL(match.URL)) {
            return match.URL;
        }
    }
    return nil;
}

@interface MDShareViewController : UIViewController
@end

@implementation MDShareViewController {
    BOOL _handled;
}

- (void)viewDidLoad {
    [super viewDidLoad];
    self.view.backgroundColor = [UIColor clearColor];
}

- (void)viewDidAppear:(BOOL)animated {
    [super viewDidAppear:animated];
    if (_handled) {
        return;
    }
    _handled = YES;
    NSMutableArray<NSItemProvider *> *providers = [NSMutableArray array];
    for (NSExtensionItem *item in self.extensionContext.inputItems) {
        [providers addObjectsFromArray:item.attachments ?: @[]];
    }
    // a URL attachment wins over a link written in the text
    [self loadLinkFrom:providers type:UTTypeURL.identifier index:0 completion:^(NSURL *link) {
        if (link != nil) {
            [self finish:link];
            return;
        }
        [self loadLinkFrom:providers type:UTTypePlainText.identifier index:0 completion:^(NSURL *textLink) {
            [self finish:textLink];
        }];
    }];
}

// the first provider of type that holds a web link, tried in order
- (void)loadLinkFrom:(NSArray<NSItemProvider *> *)providers type:(NSString *)type index:(NSUInteger)index completion:(void (^)(NSURL *))completion {
    if (index >= providers.count) {
        completion(nil);
        return;
    }
    NSItemProvider *provider = providers[index];
    if (![provider hasItemConformingToTypeIdentifier:type]) {
        [self loadLinkFrom:providers type:type index:index + 1 completion:completion];
        return;
    }
    BOOL isURL = [type isEqualToString:UTTypeURL.identifier];
    [provider loadItemForTypeIdentifier:type options:nil completionHandler:^(id item, NSError *__unused error) {
        NSURL *link = isURL ? MDWebURLFromItem(item) : MDWebLinkInText(item);
        if (link != nil) {
            completion(link);
        } else {
            [self loadLinkFrom:providers type:type index:index + 1 completion:completion];
        }
    }];
}

- (void)finish:(NSURL *)link {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (link == nil) {
            [self.extensionContext cancelRequestWithError:[NSError errorWithDomain:NSCocoaErrorDomain code:NSUserCancelledError userInfo:nil]];
            return;
        }
        // the extension ends once the app has been asked to open, not before
        [self openInApp:link completion:^{
            [self.extensionContext completeRequestReturningItems:@[] completionHandler:nil];
        }];
    });
}

// Extensions can't call -[UIApplication openURL:options:completionHandler:] by name,
// so it's reached through the responder chain, where the application object sits.
- (void)openInApp:(NSURL *)link completion:(void (^)(void))completion {
    // only unreserved characters pass unescaped, so the link survives any query parser whole ('+' included)
    NSCharacterSet *unreserved = [NSCharacterSet characterSetWithCharactersInString:@"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"];
    NSString *query = [link.absoluteString stringByAddingPercentEncodingWithAllowedCharacters:unreserved];
    NSURL *target = [NSURL URLWithString:[@"mangadownloader://open?url=" stringByAppendingString:query]];
    Class application = NSClassFromString(@"UIApplication");
    UIResponder *responder = self;
    while (responder != nil && ![responder isKindOfClass:application]) {
        responder = responder.nextResponder;
    }
    // the open's callback and a one-second fallback both run on the main queue, so
    // the first to arrive completes the request and the other does nothing
    __block BOOL finished = NO;
    void (^finishOnce)(void) = ^{
        if (finished) {
            return;
        }
        finished = YES;
        completion();
    };
    if (responder == nil || target == nil) {
        finishOnce();
        return;
    }
    void (^opened)(BOOL) = ^(BOOL __unused success) {
        dispatch_async(dispatch_get_main_queue(), finishOnce);
    };
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(1 * NSEC_PER_SEC)), dispatch_get_main_queue(), finishOnce);
    void (*send)(id, SEL, NSURL *, NSDictionary<NSString *, id> *, void (^)(BOOL)) = (void (*)(id, SEL, NSURL *, NSDictionary<NSString *, id> *, void (^)(BOOL)))objc_msgSend;
    send(responder, NSSelectorFromString(@"openURL:options:completionHandler:"), target, @{}, opened);
}

@end
