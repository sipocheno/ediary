//go:build darwin && desktop

#import <Foundation/Foundation.h>
#import <Vision/Vision.h>
#import <ImageIO/ImageIO.h>
#import <CoreGraphics/CoreGraphics.h>
#import <CoreImage/CoreImage.h>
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

static double ediary_score_obs(NSArray<VNRecognizedTextObservation *> *obs) {
    if (!obs || obs.count == 0) return 0.0;
    double score = 0.0;
    for (VNRecognizedTextObservation *ob in obs) {
        NSArray<VNRecognizedText *> *cands = [ob topCandidates:1];
        if (!cands || cands.count == 0) continue;
        VNRecognizedText *best = cands[0];
        NSString *s = best.string;
        double conf = (double)best.confidence;
        if (!s || s.length == 0 || conf < 0.28) continue;
        double w = 0.0;
        for (NSUInteger i = 0; i < s.length; i++) {
            unichar ch = [s characterAtIndex:i];
            if ((ch >= 0x0410 && ch <= 0x044F) || ch == 0x0401 || ch == 0x0451) {
                w += 1.35; // Russian Cyrillic priority
            } else if ((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')) {
                w += 0.9;
            } else if (ch >= '0' && ch <= '9') {
                w += 0.75;
            } else if (ch == ' ' || ch == '.' || ch == ',' || ch == ';' || ch == ':' ||
                       ch == '-' || ch == '(' || ch == ')' || ch == 0x2116 || ch == 0x00A7 ||
                       ch == '/' || ch == '!' || ch == '?' || ch == 0x00AB || ch == 0x00BB) {
                // normal punctuation
            } else {
                w -= 1.8; // heavily penalize stray non-RU/EN hallucinated glyphs
            }
        }
        if (w > 0) {
            score += w * (0.35 + 0.65 * conf);
        }
    }
    return score;
}

static NSArray<VNRecognizedTextObservation *> *ediary_run_vision_cg(
    CGImageRef cgImg,
    CGImagePropertyOrientation orientation,
    NSArray<NSString *> *langs,
    NSError **outErr
) {
    VNRecognizeTextRequest *req = [[VNRecognizeTextRequest alloc] init];
    req.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
    req.usesLanguageCorrection = YES;
    req.minimumTextHeight = 0.008f;
    req.recognitionLanguages = langs;
    if (@available(macOS 13.0, *)) {
        req.revision = VNRecognizeTextRequestRevision3;
        req.automaticallyDetectsLanguage = NO;
    }

    VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:cgImg orientation:orientation options:@{}];
    BOOL ok = [handler performRequests:@[req] error:outErr];
    if (!ok) return nil;
    return req.results;
}

static double ediary_avg_brightness(CIImage *ci, CIContext *ctx) {
    CIVector *extent = [CIVector vectorWithCGRect:ci.extent];
    CIFilter *avg = [CIFilter filterWithName:@"CIAreaAverage"];
    [avg setValue:ci forKey:kCIInputImageKey];
    [avg setValue:extent forKey:kCIInputExtentKey];
    CIImage *out = avg.outputImage;
    if (!out) return 0.6;
    unsigned char px[4] = {128, 128, 128, 255};
    [ctx render:out toBitmap:px rowBytes:4 bounds:CGRectMake(0, 0, 1, 1) format:kCIFormatRGBA8 colorSpace:NULL];
    return (0.299 * px[0] + 0.587 * px[1] + 0.114 * px[2]) / 255.0;
}

static CGImageRef ediary_preprocess_ci(CIImage *src, CIContext *ctx, BOOL invert, double brightness) {
    CIImage *cur = src;
    CIFilter *cc = [CIFilter filterWithName:@"CIColorControls"];
    [cc setValue:cur forKey:kCIInputImageKey];
    [cc setValue:@(0.0) forKey:kCIInputSaturationKey];
    [cc setValue:@(1.38) forKey:kCIInputContrastKey];
    if (cc.outputImage) cur = cc.outputImage;

    if (brightness < 0.35 && !invert) {
        CIFilter *exp = [CIFilter filterWithName:@"CIExposureAdjust"];
        [exp setValue:cur forKey:kCIInputImageKey];
        [exp setValue:@(0.65) forKey:kCIInputEVKey];
        if (exp.outputImage) cur = exp.outputImage;
    }

    if (invert) {
        CIFilter *inv = [CIFilter filterWithName:@"CIColorInvert"];
        [inv setValue:cur forKey:kCIInputImageKey];
        if (inv.outputImage) cur = inv.outputImage;
    }

    CIFilter *sharp = [CIFilter filterWithName:@"CIUnsharpMask"];
    [sharp setValue:cur forKey:kCIInputImageKey];
    [sharp setValue:@(2.0) forKey:kCIInputRadiusKey];
    [sharp setValue:@(0.65) forKey:kCIInputIntensityKey];
    if (sharp.outputImage) cur = sharp.outputImage;

    return [ctx createCGImage:cur fromRect:cur.extent];
}

static ediary_ocr_result ediary_pack_obs(NSArray<VNRecognizedTextObservation *> *obs) {
    ediary_ocr_result out;
    memset(&out, 0, sizeof(out));
    if (!obs || obs.count == 0) return out;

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
        double conf = (double)best.confidence;
        // Skip very low-confidence hallucinations (garbled chalk strokes).
        if (!txt || txt.length == 0 || conf < 0.28) continue;
        CGRect bb = ob.boundingBox;
        items[n].text = ediary_strdup_ns(txt);
        items[n].x = (double)bb.origin.x;
        items[n].y = (double)bb.origin.y;
        items[n].w = (double)bb.size.width;
        items[n].h = (double)bb.size.height;
        items[n].confidence = conf;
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

        NSArray<NSString *> *ruEn = @[@"ru-RU", @"en-US"];
        NSArray<NSString *> *ruOnly = @[@"ru-RU"];

        // Pass 1: original image with RU+EN.
        NSError *err1 = nil;
        NSArray<VNRecognizedTextObservation *> *bestObs = ediary_run_vision_cg(cgImg, orientation, ruEn, &err1);
        double bestScore = ediary_score_obs(bestObs);

        // Pass 2: original image with strict RU-only (prevents weird Latin/diacritic drift on Russian chalk).
        NSError *errRu = nil;
        NSArray<VNRecognizedTextObservation *> *obsRu = ediary_run_vision_cg(cgImg, orientation, ruOnly, &errRu);
        double scRu = ediary_score_obs(obsRu);
        if (scRu > bestScore * 1.02) {
            bestObs = obsRu;
            bestScore = scRu;
        }

        CIContext *ciCtx = [CIContext contextWithOptions:@{kCIContextUseSoftwareRenderer: @NO}];
        CIImage *baseCI = [CIImage imageWithCGImage:cgImg];
        CGImageRelease(cgImg);

        if (baseCI && ciCtx) {
            double brightness = ediary_avg_brightness(baseCI, ciCtx);
            // Pass 3: enhanced grayscale + exposure lift for dim boards.
            CGImageRef enhCG = ediary_preprocess_ci(baseCI, ciCtx, NO, brightness);
            if (enhCG) {
                NSError *e3 = nil;
                NSArray<VNRecognizedTextObservation *> *obs3 = ediary_run_vision_cg(enhCG, orientation, ruOnly, &e3);
                CGImageRelease(enhCG);
                double sc3 = ediary_score_obs(obs3);
                if (sc3 > bestScore * 1.02) {
                    bestObs = obs3;
                    bestScore = sc3;
                }
            }
            // Pass 4: inverted chalkboard pass (dark green/slate/black boards).
            if (brightness < 0.55 || bestScore < 16.0) {
                CGImageRef invCG = ediary_preprocess_ci(baseCI, ciCtx, YES, brightness);
                if (invCG) {
                    NSError *e4 = nil;
                    NSArray<VNRecognizedTextObservation *> *obs4 = ediary_run_vision_cg(invCG, orientation, ruOnly, &e4);
                    CGImageRelease(invCG);
                    double sc4 = ediary_score_obs(obs4);
                    if (sc4 > bestScore * 1.02) {
                        bestObs = obs4;
                    }
                }
            }
        }

        if (!bestObs && err1) {
            out.error = ediary_strdup_ns(err1.localizedDescription ?: @"vision request failed");
            return out;
        }
        return ediary_pack_obs(bestObs);
    }
}
