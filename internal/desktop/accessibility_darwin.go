//go:build desktop && darwin

package desktop

/*
#cgo CFLAGS: -mmacosx-version-min=10.13
#cgo LDFLAGS: -framework ApplicationServices

#include <ApplicationServices/ApplicationServices.h>

static int checkAccessibilityTrusted() {
	return AXIsProcessTrusted() ? 1 : 0;
}
*/
import "C"

import "ediary/internal/notify"

// AccessibilitySupported reports whether OS-level accessibility trust checks apply on this platform.
func AccessibilitySupported() bool {
	return true
}

// IsAccessibilityTrusted returns true if macOS has granted Accessibility permission to this process.
func IsAccessibilityTrusted() bool {
	return C.checkAccessibilityTrusted() != 0
}

// OpenAccessibilitySettings opens macOS Privacy & Security -> Accessibility settings pane.
func OpenAccessibilitySettings() error {
	return notify.OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility")
}
