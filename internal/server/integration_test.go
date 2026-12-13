package server_test

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"testing"
	"time"

	"clicker-lan/internal/client"
	"clicker-lan/internal/discovery"
	"clicker-lan/internal/protocol"
	"clicker-lan/internal/server"
)

type recordingInjector struct {
	mu     sync.Mutex
	events []protocol.InputEvent
	ch     chan protocol.InputEvent
}

func newRecordingInjector() *recordingInjector {
	return &recordingInjector{
		ch: make(chan protocol.InputEvent, 32),
	}
}

func (r *recordingInjector) Inject(ev protocol.InputEvent) error {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.mu.Unlock()
	select {
	case r.ch <- ev:
	default:
	}
	return nil
}

func (r *recordingInjector) Close() error { return nil }

func freeUDPPort(t *testing.T) int {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	defer pc.Close()
	return pc.LocalAddr().(*net.UDPAddr).Port
}

func TestEndToEndDiscoveryAuthAndEvents(t *testing.T) {
	discPort := freeUDPPort(t)
	inj := newRecordingInjector()
	discardLog := log.New(io.Discard, "", 0)

	srv := server.New(server.Config{
		ListenAddr:    "127.0.0.1:0",
		DiscoveryPort: discPort,
		Name:          "test-presenter-pc",
		Secret:        "my-lan-pin-1234",
		Injector:      inj,
		Logger:        discardLog,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ready := make(chan struct{})
	srvErr := make(chan error, 1)
	go func() {
		srvErr <- srv.Run(ctx, ready)
	}()

	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not become ready")
	}

	// 1. Verify auto-discovery finds the server.
	found, err := discovery.Discover(ctx, discPort, "presenter", 2*time.Second, true)
	if err != nil {
		t.Fatalf("Discover error: %v", err)
	}
	if len(found) != 1 {
		t.Fatalf("expected 1 discovered server, got %d", len(found))
	}
	if found[0].TCPPort != srv.Port() {
		t.Fatalf("discovered TCPPort=%d, want %d", found[0].TCPPort, srv.Port())
	}
	if !found[0].AuthRequired {
		t.Fatalf("expected AuthRequired=true")
	}

	// 2. Verify wrong secret is rejected.
	badClient := client.New(client.Config{
		ServerAddr: found[0].Address(),
		Secret:     "wrong-secret",
		Logger:     discardLog,
	})
	badCtx, badCancel := context.WithTimeout(ctx, 2*time.Second)
	defer badCancel()
	if err := badClient.Run(badCtx); !errors.Is(err, client.ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed, got %v", err)
	}

	// 3. Verify valid client discovers server, authenticates, sends events, and releases stuck keys on disconnect.
	cCtx, cCancel := context.WithCancel(ctx)
	goodClient := client.New(client.Config{
		ServerNameFilter: "test-presenter",
		DiscoveryPort:    discPort,
		DiscoveryTimeout: 2 * time.Second,
		Secret:           "my-lan-pin-1234",
		Logger:           discardLog,
	})
	clientDone := make(chan error, 1)
	go func() {
		clientDone <- goodClient.Run(cCtx)
	}()

	sent := []protocol.InputEvent{
		{Kind: protocol.EventKey, Key: protocol.KeyPageDown, Action: protocol.ActionTap, Seq: 1},
		{Kind: protocol.EventKey, Key: protocol.KeyPageUp, Action: protocol.ActionTap, Seq: 2},
		{Kind: protocol.EventKey, Key: protocol.KeyMouseLeft, Action: protocol.ActionTap, Seq: 3},
		{Kind: protocol.EventScroll, DeltaY: -1, Seq: 4},
		{Kind: protocol.EventKey, Key: protocol.KeyLeftShift, Action: protocol.ActionDown, Seq: 5},
	}
	for _, ev := range sent {
		goodClient.Enqueue(ev)
	}

	for i, want := range sent {
		select {
		case got := <-inj.ch:
			if got.Kind != want.Kind || got.Key != want.Key || got.Action != want.Action || got.DeltaY != want.DeltaY {
				t.Fatalf("event %d mismatch: got %+v, want %+v", i, got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for event %d (%+v)", i, want)
		}
	}

	// Disconnect client while LeftShift is still down -> server must synthesize ActionUp.
	cCancel()
	<-clientDone

	select {
	case released := <-inj.ch:
		if released.Key != protocol.KeyLeftShift || released.Action != protocol.ActionUp {
			t.Fatalf("expected stuck key release for LeftShift Up, got %+v", released)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stuck key release")
	}

	cancel()
	if err := <-srvErr; err != nil {
		t.Fatalf("server Run error: %v", err)
	}
}
