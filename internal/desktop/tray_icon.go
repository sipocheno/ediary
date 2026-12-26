//go:build desktop && !android && !ios

package desktop

import (
	_ "embed"
	"runtime"
)

//go:embed assets/tray-template.png
var trayTemplatePNG []byte

//go:embed assets/tray-template@2x.png
var trayTemplate2xPNG []byte

//go:embed assets/appicon.png
var appIconPNG []byte

//go:embed assets/appicon.ico
var appIconICO []byte

// buildMacTrayIconPNG returns the Retina-ready monochrome template PNG for the macOS menu bar.
func buildMacTrayIconPNG() []byte {
	if len(trayTemplate2xPNG) > 0 {
		return trayTemplate2xPNG
	}
	return trayTemplatePNG
}

// buildTrayIconPNG returns the best raster tray icon for the given OS:
//   - macOS: monochrome transparent black template PNG (for SetTemplateIcon)
//   - Windows: multi-resolution color ICO (visible on both light and dark taskbars)
//   - Linux/other: color PNG (visible on both light and dark panels)
func buildTrayIconPNGForOS(goos string) []byte {
	switch goos {
	case "darwin":
		return buildMacTrayIconPNG()
	case "windows":
		if len(appIconICO) > 0 {
			return appIconICO
		}
		return appIconPNG
	default:
		if len(appIconPNG) > 0 {
			return appIconPNG
		}
		return buildMacTrayIconPNG()
	}
}

func buildTrayIconPNG() []byte {
	return buildTrayIconPNGForOS(runtime.GOOS)
}
