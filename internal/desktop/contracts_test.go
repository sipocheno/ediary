//go:build desktop && !android && !ios

package desktop

import (
	"runtime"
	"testing"
)

func TestAccessibilityContract(t *testing.T) {
	// Ensure IsAccessibilityTrusted never panics on any desktop OS.
	_ = IsAccessibilityTrusted()
	if runtime.GOOS == "darwin" {
		// On macOS, calling OpenAccessibilitySettings is NOT executed in CI/unit tests,
		// just verify symbol contract compiles cleanly.
		_ = OpenAccessibilitySettings
	}
}

func TestPortalCookieContracts(t *testing.T) {
	// Verify cookie helper signatures compile cleanly with desktop build tag.
	_ = ReadPortalCookies
	_ = ClearPortalCookies
}
