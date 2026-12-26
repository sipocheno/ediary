//go:build desktop && !darwin && !android && !ios

package desktop

// AccessibilitySupported reports whether OS-level accessibility trust checks apply on this platform.
func AccessibilitySupported() bool {
	return false
}

// IsAccessibilityTrusted always returns true on non-macOS platforms where global shortcuts do not require AX trust.
func IsAccessibilityTrusted() bool {
	return true
}

// OpenAccessibilitySettings is a no-op outside macOS.
func OpenAccessibilitySettings() error {
	return nil
}
