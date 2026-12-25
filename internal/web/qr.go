package web

import (
	"encoding/base64"
	"net"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// EncodeQRDataURL generates a PNG data URL suitable for rendering inline inside <img> tags.
func EncodeQRDataURL(content string, size int) (string, error) {
	if size <= 0 {
		size = 240
	}
	png, err := qrcode.Encode(content, qrcode.Medium, size)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// DetectLANIP returns the first non-loopback IPv4 address suitable for opening the Web UI from a phone.
// Falls back to empty string if no LAN interface is found.
func DetectLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}
	return ""
}

// IsLoopbackListenAddr reports whether addr binds strictly to localhost/loopback.
func IsLoopbackListenAddr(addr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return false
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// FormatTerminalQR renders a compact Unicode half-block QR code for terminal display.
func FormatTerminalQR(content string) (string, error) {
	qr, err := qrcode.New(content, qrcode.Low)
	if err != nil {
		return "", err
	}
	qr.DisableBorder = false
	bm := qr.Bitmap()
	if len(bm) == 0 {
		return "", nil
	}
	var b strings.Builder
	// Render two vertical rows per terminal line using upper/lower half blocks.
	// White = light terminal module (inverted so dark modules print cleanly on dark/light terminals).
	for y := 0; y < len(bm); y += 2 {
		for x := 0; x < len(bm[y]); x++ {
			top := bm[y][x]
			bot := false
			if y+1 < len(bm) {
				bot = bm[y+1][x]
			}
			switch {
			case top && bot:
				b.WriteRune(' ')
			case top && !bot:
				b.WriteRune('▄')
			case !top && bot:
				b.WriteRune('▀')
			default:
				b.WriteRune('█')
			}
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}
