package bot

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	socks5Version      = 0x05
	socks5AuthNone     = 0x00
	socks5AuthUserPass = 0x02
	socks5AuthNoAccept = 0xFF
	socks5UserPassVer  = 0x01

	socks5CmdConnect = 0x01
	socks5AtypIPv4   = 0x01
	socks5AtypDomain = 0x03
	socks5AtypIPv6   = 0x04

	socks5DefaultHandshakeTimeout = 15 * time.Second
)

// newSOCKS5Dialer builds a zero-dependency RFC 1928 / RFC 1929 SOCKS5 DialContext function
// supporting socks5:// and socks5h:// with optional username/password authentication.
func newSOCKS5Dialer(proxyURL *url.URL) (func(ctx context.Context, network, addr string) (net.Conn, error), error) {
	if proxyURL == nil || proxyURL.Hostname() == "" {
		return nil, fmt.Errorf("socks5 proxy host is empty")
	}
	proxyAddr := proxyURL.Host
	if proxyURL.Port() == "" {
		proxyAddr = net.JoinHostPort(proxyURL.Hostname(), "1080")
	}

	var user, pass string
	hasAuth := false
	if proxyURL.User != nil {
		user = proxyURL.User.Username()
		pass, _ = proxyURL.User.Password()
		hasAuth = true
		if len(user) > 255 || len(pass) > 255 {
			return nil, fmt.Errorf("socks5 credentials exceed 255 bytes")
		}
	}

	baseDialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if !strings.HasPrefix(network, "tcp") {
			return nil, fmt.Errorf("socks5 proxy supports tcp only, got %q", network)
		}
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("socks5 target address %q: %w", addr, err)
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("socks5 invalid target port %q", portStr)
		}

		conn, err := baseDialer.DialContext(ctx, "tcp", proxyAddr)
		if err != nil {
			return nil, fmt.Errorf("socks5 dial proxy %s: %w", proxyAddr, err)
		}

		ok := false
		defer func() {
			if !ok {
				_ = conn.Close()
			}
		}()

		// Enforce context deadline (or safe default) during the handshake, then clear it.
		deadline, hasDeadline := ctx.Deadline()
		if !hasDeadline {
			deadline = time.Now().Add(socks5DefaultHandshakeTimeout)
		}
		_ = conn.SetDeadline(deadline)

		stopCancel := context.AfterFunc(ctx, func() {
			_ = conn.SetDeadline(time.Now())
		})
		defer stopCancel()

		// 1. Method negotiation (RFC 1928 §3).
		methods := []byte{socks5AuthNone}
		if hasAuth {
			methods = []byte{socks5AuthUserPass}
		}
		greeting := make([]byte, 2+len(methods))
		greeting[0] = socks5Version
		greeting[1] = byte(len(methods))
		copy(greeting[2:], methods)
		if _, err := conn.Write(greeting); err != nil {
			return nil, fmt.Errorf("socks5 write greeting: %w", err)
		}

		var methodResp [2]byte
		if _, err := io.ReadFull(conn, methodResp[:]); err != nil {
			return nil, fmt.Errorf("socks5 read method reply: %w", err)
		}
		if methodResp[0] != socks5Version {
			return nil, fmt.Errorf("socks5 unexpected version %d", methodResp[0])
		}

		switch methodResp[1] {
		case socks5AuthNone:
			// No authentication required.
		case socks5AuthUserPass:
			if !hasAuth {
				return nil, fmt.Errorf("socks5 proxy requires username/password authentication")
			}
			// 2. Username/Password subnegotiation (RFC 1929).
			authReq := make([]byte, 0, 3+len(user)+len(pass))
			authReq = append(authReq, socks5UserPassVer, byte(len(user)))
			authReq = append(authReq, user...)
			authReq = append(authReq, byte(len(pass)))
			authReq = append(authReq, pass...)
			if _, err := conn.Write(authReq); err != nil {
				return nil, fmt.Errorf("socks5 write auth: %w", err)
			}
			var authResp [2]byte
			if _, err := io.ReadFull(conn, authResp[:]); err != nil {
				return nil, fmt.Errorf("socks5 read auth reply: %w", err)
			}
			if authResp[0] != socks5UserPassVer {
				return nil, fmt.Errorf("socks5 unexpected auth reply version %d", authResp[0])
			}
			if authResp[1] != 0x00 {
				return nil, fmt.Errorf("socks5 authentication rejected (status=0x%02x)", authResp[1])
			}
		case socks5AuthNoAccept:
			return nil, fmt.Errorf("socks5 proxy rejected all authentication methods")
		default:
			return nil, fmt.Errorf("socks5 proxy selected unsupported auth method 0x%02x", methodResp[1])
		}

		// 3. CONNECT request (RFC 1928 §4).
		req := make([]byte, 0, 7+len(host))
		req = append(req, socks5Version, socks5CmdConnect, 0x00)
		if ip := net.ParseIP(host); ip != nil {
			if ip4 := ip.To4(); ip4 != nil {
				req = append(req, socks5AtypIPv4)
				req = append(req, ip4...)
			} else {
				req = append(req, socks5AtypIPv6)
				req = append(req, ip.To16()...)
			}
		} else {
			if len(host) > 255 {
				return nil, fmt.Errorf("socks5 target hostname too long (%d bytes)", len(host))
			}
			req = append(req, socks5AtypDomain, byte(len(host)))
			req = append(req, host...)
		}
		var portBuf [2]byte
		binary.BigEndian.PutUint16(portBuf[:], uint16(port))
		req = append(req, portBuf[:]...)

		if _, err := conn.Write(req); err != nil {
			return nil, fmt.Errorf("socks5 write connect request: %w", err)
		}

		// 4. Read CONNECT reply (RFC 1928 §6).
		var repHdr [4]byte
		if _, err := io.ReadFull(conn, repHdr[:]); err != nil {
			return nil, fmt.Errorf("socks5 read connect reply: %w", err)
		}
		if repHdr[0] != socks5Version {
			return nil, fmt.Errorf("socks5 invalid reply version %d", repHdr[0])
		}
		if repHdr[1] != 0x00 {
			return nil, fmt.Errorf("socks5 connect failed: %s (0x%02x)", socks5ReplyText(repHdr[1]), repHdr[1])
		}

		var discardLen int
		switch repHdr[3] {
		case socks5AtypIPv4:
			discardLen = 4 + 2
		case socks5AtypIPv6:
			discardLen = 16 + 2
		case socks5AtypDomain:
			var domLen [1]byte
			if _, err := io.ReadFull(conn, domLen[:]); err != nil {
				return nil, fmt.Errorf("socks5 read bound domain length: %w", err)
			}
			discardLen = int(domLen[0]) + 2
		default:
			return nil, fmt.Errorf("socks5 unsupported bound address type 0x%02x", repHdr[3])
		}

		if _, err := io.CopyN(io.Discard, conn, int64(discardLen)); err != nil {
			return nil, fmt.Errorf("socks5 read bound address: %w", err)
		}

		if !stopCancel() {
			return nil, ctx.Err()
		}
		_ = conn.SetDeadline(time.Time{})
		ok = true
		return conn, nil
	}, nil
}

func socks5ReplyText(code byte) string {
	switch code {
	case 0x01:
		return "general SOCKS server failure"
	case 0x02:
		return "connection not allowed by ruleset"
	case 0x03:
		return "network unreachable"
	case 0x04:
		return "host unreachable"
	case 0x05:
		return "connection refused"
	case 0x06:
		return "TTL expired"
	case 0x07:
		return "command not supported"
	case 0x08:
		return "address type not supported"
	default:
		return "unknown error"
	}
}
