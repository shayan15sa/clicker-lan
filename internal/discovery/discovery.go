package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"clicker-lan/internal/protocol"
)

// ServerInfo describes a server discovered on the LAN.
type ServerInfo struct {
	Host         string `json:"host"`
	TCPPort      int    `json:"tcp_port"`
	Name         string `json:"name"`
	OS           string `json:"os"`
	AuthRequired bool   `json:"auth_required"`
	ServerID     string `json:"server_id"`
}

// Address returns host:port for TCP connection.
func (s ServerInfo) Address() string {
	return net.JoinHostPort(s.Host, fmt.Sprintf("%d", s.TCPPort))
}

// NewServerID returns a short random identifier for a server instance.
func NewServerID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// ServeResponder listens for UDP discovery probes and replies with server metadata.
func ServeResponder(ctx context.Context, discoveryPort int, name string, tcpPort int, authRequired bool, serverID string, logger *log.Logger) error {
	if name == "" {
		h, err := os.Hostname()
		if err != nil || h == "" {
			name = "clicker-server"
		} else {
			name = h
		}
	}
	if serverID == "" {
		serverID = NewServerID()
	}

	addr := &net.UDPAddr{IP: net.IPv4zero, Port: discoveryPort}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return fmt.Errorf("listen udp4 discovery on :%d: %w", discoveryPort, err)
	}
	defer conn.Close()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	replyPayload, err := json.Marshal(protocol.DiscoveryPacket{
		Magic:        protocol.DiscoveryMagic,
		Type:         "announce",
		Version:      protocol.ProtocolVersion,
		Name:         name,
		OS:           runtime.GOOS,
		TCPPort:      tcpPort,
		AuthRequired: authRequired,
		ServerID:     serverID,
	})
	if err != nil {
		return err
	}

	buf := make([]byte, 2048)
	for {
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			continue
		}

		var pkt protocol.DiscoveryPacket
		if err := json.Unmarshal(buf[:n], &pkt); err != nil {
			continue
		}
		if pkt.Magic != protocol.DiscoveryMagic || pkt.Type != "discover" {
			continue
		}

		if _, err := conn.WriteToUDP(replyPayload, remote); err != nil && logger != nil {
			logger.Printf("discovery reply to %s failed: %v", remote, err)
		}
	}
}

// Discover searches the LAN for clicker-server instances.
// If stopOnFirstMatch is true, it returns as soon as one matching server responds.
func Discover(ctx context.Context, discoveryPort int, nameFilter string, timeout time.Duration, stopOnFirstMatch bool) ([]ServerInfo, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	dCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, fmt.Errorf("open udp4 discovery socket: %w", err)
	}
	defer conn.Close()

	go func() {
		<-dCtx.Done()
		_ = conn.Close()
	}()

	probe, err := json.Marshal(protocol.DiscoveryPacket{
		Magic:   protocol.DiscoveryMagic,
		Type:    "discover",
		Version: protocol.ProtocolVersion,
	})
	if err != nil {
		return nil, err
	}

	targets := broadcastTargets(discoveryPort)
	sendProbes := func() {
		for _, target := range targets {
			_, _ = conn.WriteToUDP(probe, target)
		}
	}

	// Periodically broadcast discovery probes until context finishes.
	go func() {
		sendProbes()
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-dCtx.Done():
				return
			case <-ticker.C:
				sendProbes()
			}
		}
	}()

	filterLower := strings.ToLower(strings.TrimSpace(nameFilter))
	seen := make(map[string]ServerInfo)
	buf := make([]byte, 2048)

	for {
		_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			if dCtx.Err() != nil || errors.Is(err, net.ErrClosed) {
				break
			}
			// Ignore transient ICMP unreachable / WSAECONNRESET or read timeouts.
			continue
		}

		var pkt protocol.DiscoveryPacket
		if err := json.Unmarshal(buf[:n], &pkt); err != nil {
			continue
		}
		if pkt.Magic != protocol.DiscoveryMagic || pkt.Type != "announce" || pkt.TCPPort <= 0 {
			continue
		}
		if filterLower != "" && !strings.Contains(strings.ToLower(pkt.Name), filterLower) {
			continue
		}

		host := remote.IP.String()
		key := fmt.Sprintf("%s|%s|%d", pkt.ServerID, host, pkt.TCPPort)
		info := ServerInfo{
			Host:         host,
			TCPPort:      pkt.TCPPort,
			Name:         pkt.Name,
			OS:           pkt.OS,
			AuthRequired: pkt.AuthRequired,
			ServerID:     pkt.ServerID,
		}
		seen[key] = info

		if stopOnFirstMatch {
			break
		}
	}

	out := make([]ServerInfo, 0, len(seen))
	for _, info := range seen {
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Host < out[j].Host
	})
	return out, nil
}

func broadcastTargets(port int) []*net.UDPAddr {
	seen := make(map[string]bool)
	var targets []*net.UDPAddr
	add := func(ip net.IP) {
		ip4 := ip.To4()
		if ip4 == nil {
			return
		}
		s := ip4.String()
		if seen[s] {
			return
		}
		seen[s] = true
		targets = append(targets, &net.UDPAddr{IP: ip4, Port: port})
	}

	add(net.IPv4bcast) // 255.255.255.255

	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			if iface.Flags&net.FlagBroadcast == 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				ipNet, ok := addr.(*net.IPNet)
				if !ok {
					continue
				}
				ip4 := ipNet.IP.To4()
				if ip4 == nil || len(ipNet.Mask) != net.IPv4len {
					continue
				}
				bcast := make(net.IP, net.IPv4len)
				for i := 0; i < net.IPv4len; i++ {
					bcast[i] = ip4[i] | ^ipNet.Mask[i]
				}
				add(bcast)
			}
		}
	}

	// Include loopback as a last target for same-host testing.
	add(net.IPv4(127, 0, 0, 1))
	return targets
}
