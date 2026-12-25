//go:build desktop && darwin

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework WebKit -framework Foundation
#import <Foundation/Foundation.h>
#import <WebKit/WebKit.h>
#include <stdlib.h>

static BOOL ediaryDomainMatches(NSString *cookieDomain, NSString *filter) {
    if (filter.length == 0) return YES;
    NSString *d = [[cookieDomain lowercaseString] stringByTrimmingCharactersInSet:[NSCharacterSet characterSetWithCharactersInString:@" "]];
    NSString *f = [filter lowercaseString];
    if ([d hasPrefix:@"."]) d = [d substringFromIndex:1];
    if ([f hasPrefix:@"."]) f = [f substringFromIndex:1];
    return [d isEqualToString:f] || [d hasSuffix:[@"." stringByAppendingString:f]];
}

static char* ediaryReadWKCookies(const char* domainFilter) {
    __block NSString *result = @"";
    __block BOOL done = NO;
    dispatch_semaphore_t sem = dispatch_semaphore_create(0);
    NSString *filter = domainFilter ? [NSString stringWithUTF8String:domainFilter] : @"";

    dispatch_async(dispatch_get_main_queue(), ^{
        WKHTTPCookieStore *store = [[WKWebsiteDataStore defaultDataStore] httpCookieStore];
        [store getAllCookies:^(NSArray<NSHTTPCookie *> *cookies) {
            NSMutableArray<NSString *> *pairs = [NSMutableArray array];
            for (NSHTTPCookie *c in cookies) {
                if (ediaryDomainMatches(c.domain, filter)) {
                    [pairs addObject:[NSString stringWithFormat:@"%@=%@", c.name, c.value]];
                }
            }
            @synchronized(sem) {
                if (!done) {
                    result = [pairs componentsJoinedByString:@"; "];
                    done = YES;
                }
            }
            dispatch_semaphore_signal(sem);
        }];
    });

    dispatch_time_t timeout = dispatch_time(DISPATCH_TIME_NOW, (int64_t)(3 * NSEC_PER_SEC));
    if (dispatch_semaphore_wait(sem, timeout) != 0) {
        @synchronized(sem) {
            done = YES;
        }
        return strdup("");
    }
    NSString *snap = @"";
    @synchronized(sem) {
        snap = result ?: @"";
    }
    return strdup([snap UTF8String]);
}

static void ediaryClearWKCookies(const char* domainFilter) {
    dispatch_semaphore_t sem = dispatch_semaphore_create(0);
    NSString *filter = domainFilter ? [NSString stringWithUTF8String:domainFilter] : @"";

    dispatch_async(dispatch_get_main_queue(), ^{
        WKHTTPCookieStore *store = [[WKWebsiteDataStore defaultDataStore] httpCookieStore];
        [store getAllCookies:^(NSArray<NSHTTPCookie *> *cookies) {
            dispatch_group_t grp = dispatch_group_create();
            for (NSHTTPCookie *c in cookies) {
                if (ediaryDomainMatches(c.domain, filter)) {
                    dispatch_group_enter(grp);
                    [store deleteCookie:c completionHandler:^{
                        dispatch_group_leave(grp);
                    }];
                }
            }
            dispatch_group_notify(grp, dispatch_get_main_queue(), ^{
                dispatch_semaphore_signal(sem);
            });
        }];
    });

    dispatch_time_t timeout = dispatch_time(DISPATCH_TIME_NOW, (int64_t)(3 * NSEC_PER_SEC));
    dispatch_semaphore_wait(sem, timeout);
}
*/
import "C"

import "unsafe"

// ReadPortalCookies reads all cookies (including HttpOnly X-JWT-Token) matching domainSubstring
// from the persistent macOS WKWebsiteDataStore.
func ReadPortalCookies(domainSubstring string) (string, error) {
	cDomain := C.CString(domainSubstring)
	defer C.free(unsafe.Pointer(cDomain))
	cRes := C.ediaryReadWKCookies(cDomain)
	if cRes == nil {
		return "", nil
	}
	defer C.free(unsafe.Pointer(cRes))
	return C.GoString(cRes), nil
}

// ClearPortalCookies deletes cookies matching domainSubstring from WKWebsiteDataStore
// so users can intentionally sign in with a different portal/ESIA account.
func ClearPortalCookies(domainSubstring string) {
	cDomain := C.CString(domainSubstring)
	defer C.free(unsafe.Pointer(cDomain))
	C.ediaryClearWKCookies(cDomain)
}
