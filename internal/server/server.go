package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"clicker-lan/internal/discovery"
	"clicker-lan/internal/inject"
	"clicker-lan/internal/protocol"
)

// Config configures a clicker LAN server.
type Config struct {
	ListenAddr    string
	DiscoveryPort int
	Name          string
	Secret        string
	Verbose       bool
	Injector      inject.Injector
	Logger        *log.Logger
}

// Server accepts remote clicker connections and injects received events locally.
type Server struct {
	cfg      Config
	serverID string

	mu       sync.Mutex
	listener net.Listener
	tcpPort  int
}

// New creates a Server with the given configuration.
func New(cfg Config) *Server {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = fmt.Sprintf(":%d", protocol.DefaultServerPort)
	}
	if cfg.Name == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			cfg.Name = h
		} else {
			cfg.Name = "clicker-server"
		}
	}
	if cfg.Logger == nil {
		cfg.Logger = log.Default()
	}
	return &Server{
		cfg:      cfg,
		serverID: discovery.NewServerID(),
	}
}

// Port returns the bound TCP port after ListenAndServe has started.
func (s *Server) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tcpPort
}

// Run starts the TCP server and optional UDP auto-discovery responder until ctx is canceled.
// If ready is non-nil, it is closed once the TCP listener is bound.
func (s *Server) Run(ctx context.Context, ready chan<- struct{}) error {
	ln, err := net.Listen("tcp", s.cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen tcp %s: %w", s.cfg.ListenAddr, err)
	}
	tcpAddr, _ := ln.Addr().(*net.TCPAddr)
	tcpPort := 0
	if tcpAddr != nil {
		tcpPort = tcpAddr.Port
	}

	s.mu.Lock()
	s.listener = ln
	s.tcpPort = tcpPort
	s.mu.Unlock()

	if ready != nil {
		close(ready)
	}

	s.cfg.Logger.Printf("server %q listening on %s (auth=%v)", s.cfg.Name, ln.Addr().String(), s.cfg.Secret != "")

	var wg sync.WaitGroup

	if s.cfg.DiscoveryPort > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := discovery.ServeResponder(
				ctx,
				s.cfg.DiscoveryPort,
				s.cfg.Name,
				tcpPort,
				s.cfg.Secret != "",
				s.serverID,
				s.cfg.Logger,
			); err != nil && ctx.Err() == nil {
				s.cfg.Logger.Printf("auto-discovery error: %v", err)
			}
		}()
		s.cfg.Logger.Printf("auto-discovery responder active on udp :%d", s.cfg.DiscoveryPort)
	}

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				break
			}
			s.cfg.Logger.Printf("accept error: %v", err)
			continue
		}
		wg.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			s.handleConn(ctx, c)
		}(conn)
	}

	wg.Wait()
	return nil
}

func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()

	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(15 * time.Second)
	}

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	remote := conn.RemoteAddr().String()
	reader := bufio.NewReader(conn)

	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	hello, err := protocol.ReadMessage(reader)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, io.EOF) {
			s.cfg.Logger.Printf("client %s handshake failed: %v", remote, err)
		}
		return
	}
	if hello.Type != protocol.MsgHello {
		_ = protocol.WriteMessage(conn, protocol.Message{
			Type:  protocol.MsgAuthErr,
			Error: "expected hello message",
		})
		return
	}

	if s.cfg.Secret != "" {
		nonce, err := protocol.GenerateNonce()
		if err != nil {
			return
		}
		if err := protocol.WriteMessage(conn, protocol.Message{
			Type:    protocol.MsgAuthChallenge,
			Version: protocol.ProtocolVersion,
			Nonce:   nonce,
		}); err != nil {
			return
		}
		resp, err := protocol.ReadMessage(reader)
		if err != nil || resp.Type != protocol.MsgAuthResponse || !protocol.VerifyAuthHMAC(s.cfg.Secret, nonce, resp.HMAC) {
			_ = protocol.WriteMessage(conn, protocol.Message{
				Type:  protocol.MsgAuthErr,
				Error: "authentication failed",
			})
			s.cfg.Logger.Printf("client %s (%q) failed authentication", remote, hello.Client)
			return
		}
	}

	if err := protocol.WriteMessage(conn, protocol.Message{
		Type:    protocol.MsgAuthOK,
		Version: protocol.ProtocolVersion,
	}); err != nil {
		return
	}

	clientLabel := hello.Client
	if clientLabel == "" {
		clientLabel = remote
	}
	s.cfg.Logger.Printf("client connected: %s (%s)", clientLabel, remote)

	heldKeys := make(map[protocol.Key]bool)
	defer func() {
		for k := range heldKeys {
			_ = s.cfg.Injector.Inject(protocol.InputEvent{
				Kind:   protocol.EventKey,
				Key:    k,
				Action: protocol.ActionUp,
			})
		}
		s.cfg.Logger.Printf("client disconnected: %s (%s)", clientLabel, remote)
	}()

	_ = conn.SetDeadline(time.Time{})

	for {
		_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
		msg, err := protocol.ReadMessage(reader)
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				s.cfg.Logger.Printf("client %s read error: %v", clientLabel, err)
			}
			return
		}

		switch msg.Type {
		case protocol.MsgPing:
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := protocol.WriteMessage(conn, protocol.Message{Type: protocol.MsgPong}); err != nil {
				return
			}
		case protocol.MsgEvent:
			if msg.Event == nil {
				continue
			}
			ev := *msg.Event
			if ev.Kind == protocol.EventKey {
				switch ev.Action {
				case protocol.ActionDown:
					heldKeys[ev.Key] = true
				case protocol.ActionUp:
					delete(heldKeys, ev.Key)
				}
			}
			if s.cfg.Verbose {
				s.cfg.Logger.Printf("inject from %s: kind=%s key=%s action=%s dx=%d dy=%d dev=%q",
					clientLabel, ev.Kind, ev.Key, ev.Action, ev.DeltaX, ev.DeltaY, ev.Device)
			}
			if err := s.cfg.Injector.Inject(ev); err != nil {
				s.cfg.Logger.Printf("inject error: %v", err)
			}
		}
	}
}
