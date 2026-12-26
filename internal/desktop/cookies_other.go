//go:build desktop && !darwin && !android && !ios

package desktop

// ReadPortalCookies is a placeholder hook on non-macOS builds; users can also sign in
// via the built-in alternative token / cURL dialog if WebView cookie extraction is unavailable.
func ReadPortalCookies(_ string) (string, error) {
	return "", nil
}

// ClearPortalCookies is a no-op on non-macOS builds.
func ClearPortalCookies(_ string) {}
