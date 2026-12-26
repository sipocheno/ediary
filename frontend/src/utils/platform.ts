interface EdiaryAndroidBridge {
  isNativeAndroid?: () => boolean;
  scanQR?: () => void;
  setOfflineMode?: (enabled: boolean) => void;
  clearPortalCookies?: () => void;
  hasOfflineOCR?: () => boolean;
  recognizeOCR?: (imageB64: string, callbackId: string) => void;
}

function getAndroidBridge(): EdiaryAndroidBridge | undefined {
  if (typeof window === "undefined") return undefined;
  return (window as { ediaryAndroid?: EdiaryAndroidBridge }).ediaryAndroid;
}

export function isAndroid(): boolean {
  if (typeof navigator === "undefined") return false;
  return /android/i.test(navigator.userAgent);
}

export function isMobileNative(): boolean {
  if (typeof window === "undefined") return false;
  const w = window as { wails?: unknown; __EDIARY_PLATFORM__?: string };
  if (w.__EDIARY_PLATFORM__ === "android" || w.__EDIARY_PLATFORM__ === "ios") {
    return true;
  }
  return Boolean(getAndroidBridge()?.isNativeAndroid?.()) || (isAndroid() && Boolean(w.wails));
}

export function hasNativeQRScanner(): boolean {
  return Boolean(getAndroidBridge()?.scanQR);
}

export function triggerNativeQRScan(onResult: (value: string) => void): boolean {
  const bridge = getAndroidBridge();
  if (!bridge?.scanQR) return false;
  const w = window as { __ediaryOnQRScanned?: (value: string) => void };
  w.__ediaryOnQRScanned = (val: string) => {
    delete w.__ediaryOnQRScanned;
    if (val) onResult(val);
  };
  bridge.scanQR();
  return true;
}

export function syncNativeOfflineMode(enabled: boolean): void {
  try {
    getAndroidBridge()?.setOfflineMode?.(enabled);
  } catch {
    // ignore bridge mismatch
  }
}

export function clearNativePortalCookies(): void {
  try {
    getAndroidBridge()?.clearPortalCookies?.();
  } catch {
    // ignore bridge mismatch
  }
}

export function hasNativeOfflineOCR(): boolean {
  try {
    return Boolean(getAndroidBridge()?.hasOfflineOCR?.());
  } catch {
    return false;
  }
}

export function runNativeOfflineOCR(
  imageB64: string,
): Promise<{ text: string; engine: string }> {
  return new Promise((resolve, reject) => {
    const bridge = getAndroidBridge();
    if (!bridge?.recognizeOCR) {
      reject(new Error("Native OCR unavailable"));
      return;
    }
    const cbId = `ocr_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`;
    const w = window as {
      __ediaryOCRCBs?: Record<string, (res: { ok: boolean; text?: string; engine?: string; error?: string }) => void>;
      __ediaryOnOCR?: (id: string, res: { ok: boolean; text?: string; engine?: string; error?: string }) => void;
    };
    if (!w.__ediaryOCRCBs) w.__ediaryOCRCBs = {};
    if (!w.__ediaryOnOCR) {
      w.__ediaryOnOCR = (id, res) => {
        const fn = w.__ediaryOCRCBs?.[id];
        if (fn) {
          delete w.__ediaryOCRCBs![id];
          fn(res);
        }
      };
    }
    w.__ediaryOCRCBs[cbId] = (res) => {
      if (res.ok) {
        resolve({ text: res.text ?? "", engine: res.engine ?? "Tesseract4Android (Offline)" });
      } else {
        reject(new Error(res.error || "OCR error"));
      }
    };
    bridge.recognizeOCR(imageB64, cbId);
  });
}
