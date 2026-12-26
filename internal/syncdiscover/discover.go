package syncdiscover

import (
	"context"
	"encoding/json/v2"
	"net"
	"strings"
	"time"
)

const (
	// DefaultPort is the UDP broadcast discovery port for _ediary-sync peers on local Wi-Fi.
	DefaultPort = 47821
	serviceName = "ediary-sync"
)

// Peer describes an ediary desktop instance discovered on the local Wi-Fi network.
type Peer struct {
	Service  string `json:"service"`
	Name     string `json:"name"`
	URL      string `json:"url"` // base URL without secret token (e.g. http://192.168.1.10:8765)
	Version  string `json:"version"`
	LastSeen string `json:"last_seen,omitempty"`
}

// StartBeacon periodically broadcasts the desktop peer presence over LAN UDP while ctx is alive.
// It never broadcasts authentication tokens — only hostname, base URL, and version.
func StartBeacon(ctx context.Context, p Peer) {
	p.Service = serviceName
	if strings.TrimSpace(p.URL) == "" {
		return
	}
	go func() {
		addr, err := net.ResolveUDPAddr("udp4", "255.255.255.255:47821")
		if err != nil {
			return
		}
		conn, err := net.DialUDP("udp4", nil, addr)
		if err != nil {
			return
		}
		defer conn.Close()

		payload, err := json.Marshal(p)
		if err != nil {
			return
		}
		_, _ = conn.Write(payload)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = conn.Write(payload)
			}
		}
	}()
}

// Discover listens for local LAN ediary-sync UDP beacons for up to timeout.
func Discover(ctx context.Context, timeout time.Duration) []Peer {
	if timeout <= 0 {
		timeout = 2200 * time.Millisecond
	}
	pc, err := net.ListenPacket("udp4", ":47821")
	if err != nil {
		return nil
	}
	defer pc.Close()

	deadline := time.Now().Add(timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = pc.SetReadDeadline(deadline)

	seen := make(map[string]Peer)
	buf := make([]byte, 2048)
	for {
		select {
		case <-ctx.Done():
			return mapToSlice(seen)
		default:
		}
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			break
		}
		var p Peer
		if uErr := json.Unmarshal(buf[:n], &p); uErr != nil {
			continue
		}
		if p.Service != serviceName || (!strings.HasPrefix(p.URL, "http://") && !strings.HasPrefix(p.URL, "https://")) {
			continue
		}
		p.LastSeen = time.Now().Format(time.RFC3339)
		seen[p.URL] = p
	}
	return mapToSlice(seen)
}

func mapToSlice(m map[string]Peer) []Peer {
	out := make([]Peer, 0, len(m))
	for _, p := range m {
		out = append(out, p)
	}
	return out
}
