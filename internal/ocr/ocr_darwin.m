//go:build darwin && desktop

#import <Foundation/Foundation.h>
#import <Vision/Vision.h>
#import <ImageIO/ImageIO.h>
#import <CoreGraphics/CoreGraphics.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    char *text;
    double x;
    double y;
    double w;
    double h;
    double confidence;
} ediary_ocr_item;

typedef struct {
    ediary_ocr_item *items;
    size_t count;
    char *error;
} ediary_ocr_result;

void ediary_ocr_free(ediary_ocr_result *res) {
    if (!res) return;
    if (res->items) {
        for (size_t i = 0; i < res->count; i++) {
            free(res->items[i].text);
        }
        free(res->items);
        res->items = NULL;
    }
    res->count = 0;
    if (res->error) {
        free(res->error);
        res->error = NULL;
    }
}

static char *ediary_strdup_ns(NSString *s) {
    if (!s) return strdup("");
    const char *utf8 = [s UTF8String];
    if (!utf8) return strdup("");
    return strdup(utf8);
}

ediary_ocr_result ediary_vision_ocr(const void *bytes, size_t len) {
    ediary_ocr_result out;
    memset(&out, 0, sizeof(out));

    if (!bytes || len == 0) {
        out.error = strdup("empty image data");
        return out;
    }

    @autoreleasepool {
        CFDataRef cfData = CFDataCreateWithBytesNoCopy(kCFAllocatorDefault, (const UInt8 *)bytes, (CFIndex)len, kCFAllocatorNull);
        if (!cfData) {
            out.error = strdup("failed to wrap image buffer");
            return out;
        }

        CGImageSourceRef imgSrc = CGImageSourceCreateWithData(cfData, NULL);
        if (!imgSrc) {
            CFRelease(cfData);
            out.error = strdup("unsupported or corrupted image data");
            return out;
        }

        CGImagePropertyOrientation orientation = kCGImagePropertyOrientationUp;
        CFDictionaryRef props = CGImageSourceCopyPropertiesAtIndex(imgSrc, 0, NULL);
        if (props) {
            CFTypeRef orientVal = CFDictionaryGetValue(props, kCGImagePropertyOrientation);
            if (orientVal && CFGetTypeID(orientVal) == CFNumberGetTypeID()) {
                int o = 1;
                if (CFNumberGetValue((CFNumberRef)orientVal, kCFNumberIntType, &o) && o >= 1 && o <= 8) {
                    orientation = (CGImagePropertyOrientation)o;
                }
            }
            CFRelease(props);
        }

        CGImageRef cgImg = CGImageSourceCreateImageAtIndex(imgSrc, 0, NULL);
        CFRelease(imgSrc);
        CFRelease(cfData);

        if (!cgImg) {
            out.error = strdup("failed to decode image frame");
            return out;
        }

        VNRecognizeTextRequest *req = [[VNRecognizeTextRequest alloc] init];
        req.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
        req.usesLanguageCorrection = YES;
        req.recognitionLanguages = @[@"ru-RU", @"en-US"];
        if (@available(macOS 13.0, *)) {
            req.automaticallyDetectsLanguage = YES;
        }

        NSError *err = nil;
        VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:cgImg orientation:orientation options:@{}];
        BOOL ok = [handler performRequests:@[req] error:&err];
        CGImageRelease(cgImg);

        if (!ok) {
            out.error = ediary_strdup_ns(err ? err.localizedDescription : @"vision request failed");
            return out;
        }

        NSArray<VNRecognizedTextObservation *> *obs = req.results;
        if (!obs || obs.count == 0) {
            return out;
        }

        size_t cap = obs.count;
        ediary_ocr_item *items = (ediary_ocr_item *)calloc(cap, sizeof(ediary_ocr_item));
        if (!items) {
            out.error = strdup("out of memory");
            return out;
        }

        size_t n = 0;
        for (VNRecognizedTextObservation *ob in obs) {
            NSArray<VNRecognizedText *> *cands = [ob topCandidates:1];
            if (!cands || cands.count == 0) continue;
            VNRecognizedText *best = cands[0];
            NSString *txt = best.string;
            if (!txt || txt.length == 0) continue;
            CGRect bb = ob.boundingBox;
            items[n].text = ediary_strdup_ns(txt);
            items[n].x = (double)bb.origin.x;
            items[n].y = (double)bb.origin.y;
            items[n].w = (double)bb.size.width;
            items[n].h = (double)bb.size.height;
            items[n].confidence = (double)best.confidence;
            n++;
        }

        if (n == 0) {
            free(items);
            return out;
        }

        out.items = items;
        out.count = n;
        return out;
    }
}
