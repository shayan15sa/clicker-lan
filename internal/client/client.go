package client

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"clicker-lan/internal/discovery"
	"clicker-lan/internal/protocol"
)

// ErrAuthFailed is returned when the server rejects the client's secret.
var ErrAuthFailed = errors.New("server rejected authentication secret")

// Config configures the LAN clicker client connection manager.
type Config struct {
	ServerAddr       string // Optional host:port; empty enables auto-discovery.
	ServerNameFilter string // Optional substring filter during auto-discovery.
	DiscoveryPort    int
	DiscoveryTimeout time.Duration
	ClientName       string
	Secret           string
	Verbose          bool
	Logger           *log.Logger
}

// Client manages the connection to a clicker server and sends input events.
type Client struct {
	cfg    Config
	events chan protocol.InputEvent
}

// New creates a Client with the given Config.
func New(cfg Config) *Client {
	if cfg.DiscoveryPort <= 0 {
		cfg.DiscoveryPort = protocol.DefaultDiscoveryPort
	}
	if cfg.DiscoveryTimeout <= 0 {
		cfg.DiscoveryTimeout = 3 * time.Second
	}
	if cfg.ClientName == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			cfg.ClientName = h
		} else {
			cfg.ClientName = "clicker-client"
		}
	}
	if cfg.Logger == nil {
		cfg.Logger = log.Default()
	}
	return &Client{
		cfg:    cfg,
		events: make(chan protocol.InputEvent, 128),
	}
}

// Enqueue queues an InputEvent to be sent to the connected server.
// If the queue is full (e.g. disconnected), the oldest buffered event is dropped.
func (c *Client) Enqueue(ev protocol.InputEvent) {
	select {
	case c.events <- ev:
	default:
		select {
		case <-c.events:
		default:
		}
		select {
		case c.events <- ev:
		default:
		}
	}
}

// Run maintains the connection to the server, automatically discovering and reconnecting until ctx is canceled.
func (c *Client) Run(ctx context.Context) error {
	backoff := 500 * time.Millisecond
	for {
		if ctx.Err() != nil {
			return nil
		}

		target, err := c.resolveTarget(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			c.cfg.Logger.Printf("server lookup: %v; retrying in %s", err, backoff)
			if !sleepCtx(ctx, backoff) {
				return nil
			}
			backoff = nextBackoff(backoff)
			continue
		}

		err = c.runSession(ctx, target)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, ErrAuthFailed) {
			return err
		}
		if err != nil {
			c.cfg.Logger.Printf("disconnected from %s: %v; reconnecting in %s", target, err, backoff)
		}
		if !sleepCtx(ctx, backoff) {
			return nil
		}
		backoff = nextBackoff(backoff)
	}
}

func (c *Client) resolveTarget(ctx context.Context) (string, error) {
	if c.cfg.ServerAddr != "" {
		return c.cfg.ServerAddr, nil
	}
	c.cfg.Logger.Printf("auto-discovering server on LAN (udp :%d)...", c.cfg.DiscoveryPort)
	servers, err := discovery.Discover(ctx, c.cfg.DiscoveryPort, c.cfg.ServerNameFilter, c.cfg.DiscoveryTimeout, true)
	if err != nil {
		return "", err
	}
	if len(servers) == 0 {
		return "", errors.New("no clicker-server found on LAN")
	}
	srv := servers[0]
	c.cfg.Logger.Printf("discovered server %q (%s) at %s (auth=%v)", srv.Name, srv.OS, srv.Address(), srv.AuthRequired)
	return srv.Address(), nil
}

func (c *Client) runSession(ctx context.Context, addr string) error {
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(15 * time.Second)
	}

	sCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		<-sCtx.Done()
		_ = conn.Close()
	}()

	reader := bufio.NewReader(conn)
	if err := c.handshake(conn, reader); err != nil {
		return err
	}

	c.cfg.Logger.Printf("connected to server %s", addr)

	// Drain stale events queued while disconnected? Keep only very recent?
	// Actually flushing queued events on quick reconnect is fine unless old; let's send them.

	readErrCh := make(chan error, 1)
	go func() {
		for {
			_ = conn.SetReadDeadline(time.Now().Add(40 * time.Second))
			msg, err := protocol.ReadMessage(reader)
			if err != nil {
				readErrCh <- err
				return
			}
			if msg.Type == protocol.MsgAuthErr {
				readErrCh <- fmt.Errorf("%w: %s", ErrAuthFailed, msg.Error)
				return
			}
		}
	}()

	var writeMu sync.Mutex
	writeMsg := func(msg protocol.Message) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return protocol.WriteMessage(conn, msg)
	}

	pingTicker := time.NewTicker(15 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-sCtx.Done():
			return nil
		case err := <-readErrCh:
			return err
		case <-pingTicker.C:
			if err := writeMsg(protocol.Message{Type: protocol.MsgPing}); err != nil {
				return err
			}
		case ev := <-c.events:
			if c.cfg.Verbose {
				c.cfg.Logger.Printf("send: kind=%s key=%s action=%s dx=%d dy=%d dev=%q",
					ev.Kind, ev.Key, ev.Action, ev.DeltaX, ev.DeltaY, ev.Device)
			}
			if err := writeMsg(protocol.Message{
				Type:  protocol.MsgEvent,
				Event: &ev,
			}); err != nil {
				return err
			}
		}
	}
}

func (c *Client) handshake(conn net.Conn, reader *bufio.Reader) error {
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	defer func() { _ = conn.SetDeadline(time.Time{}) }()

	if err := protocol.WriteMessage(conn, protocol.Message{
		Type:    protocol.MsgHello,
		Version: protocol.ProtocolVersion,
		Client:  c.cfg.ClientName,
	}); err != nil {
		return fmt.Errorf("send hello: %w", err)
	}

	msg, err := protocol.ReadMessage(reader)
	if err != nil {
		return fmt.Errorf("read handshake response: %w", err)
	}

	switch msg.Type {
	case protocol.MsgAuthOK:
		return nil
	case protocol.MsgAuthErr:
		return fmt.Errorf("%w: %s", ErrAuthFailed, msg.Error)
	case protocol.MsgAuthChallenge:
		if c.cfg.Secret == "" {
			return fmt.Errorf("%w: server requires a shared secret (--secret)", ErrAuthFailed)
		}
		if err := protocol.WriteMessage(conn, protocol.Message{
			Type: protocol.MsgAuthResponse,
			HMAC: protocol.ComputeAuthHMAC(c.cfg.Secret, msg.Nonce),
		}); err != nil {
			return fmt.Errorf("send auth response: %w", err)
		}
		ack, err := protocol.ReadMessage(reader)
		if err != nil {
			return fmt.Errorf("read auth result: %w", err)
		}
		if ack.Type == protocol.MsgAuthOK {
			return nil
		}
		if ack.Type == protocol.MsgAuthErr {
			return fmt.Errorf("%w: %s", ErrAuthFailed, ack.Error)
		}
		return fmt.Errorf("unexpected auth ack %q", ack.Type)
	default:
		return fmt.Errorf("unexpected handshake message %q", msg.Type)
	}
}

func nextBackoff(d time.Duration) time.Duration {
	d *= 2
	if d > 3*time.Second {
		return 3 * time.Second
	}
	return d
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
