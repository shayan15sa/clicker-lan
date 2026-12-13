package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"clicker-lan/internal/capture"
	"clicker-lan/internal/client"
	"clicker-lan/internal/discovery"
	"clicker-lan/internal/protocol"
)

var version = "1.0.0"

func main() {
	var (
		connectAddr      = flag.String("connect", "", "Explicit server host or host:port (skips auto-discovery)")
		serverFilter     = flag.String("server", "", "Filter discovered server by name substring")
		discoveryPort    = flag.Int("discovery-port", protocol.DefaultDiscoveryPort, "UDP port for LAN auto-discovery")
		discoveryTimeout = flag.Duration("discovery-timeout", 3*time.Second, "Timeout per LAN discovery scan")
		listServers      = flag.Bool("list-servers", false, "Discover servers on LAN and exit")
		listDevices      = flag.Bool("list-devices", false, "List available local input devices and exit")
		deviceFilter     = flag.String("device", "", "Filter input device by name substring, VID:PID, or path (e.g. \"USB Receiver\")")
		grab             = flag.Bool("grab", false, "Exclusively grab matched device on Linux (prevents local clicks)")
		presenterOnly    = flag.Bool("presenter-only", false, "Only forward presentation clicker keys and mouse buttons")
		includeScroll    = flag.Bool("scroll", false, "Forward mouse wheel scroll events")
		includeRepeat    = flag.Bool("repeat", false, "Forward key auto-repeat events")
		stdinMode        = flag.Bool("stdin", false, "Read test click commands from stdin instead of hardware input")
		secret           = flag.String("secret", "", "Optional shared secret/PIN matching the server")
		clientName       = flag.String("name", "", "Client name reported to server (defaults to hostname)")
		verbose          = flag.Bool("verbose", false, "Log every forwarded input event")
		showVersion      = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("clicker-client %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return
	}

	if *listDevices {
		devs, err := capture.ListDevices()
		if err != nil {
			log.Fatalf("list devices: %v", err)
		}
		if len(devs) == 0 {
			fmt.Println("No input devices found.")
			return
		}
		for _, d := range devs {
			fmt.Printf("- %-35s  [%s]  type=%-14s  id=%s\n", d.Name, d.VIDPID(), d.Type, d.ID)
		}
		return
	}

	if *listServers {
		ctx, cancel := context.WithTimeout(context.Background(), *discoveryTimeout)
		defer cancel()
		servers, err := discovery.Discover(ctx, *discoveryPort, *serverFilter, *discoveryTimeout, false)
		if err != nil {
			log.Fatalf("discover servers: %v", err)
		}
		if len(servers) == 0 {
			fmt.Println("No clicker-server instances found on LAN.")
			return
		}
		for _, s := range servers {
			fmt.Printf("- %-24s  addr=%-21s  os=%-8s  auth=%v\n", s.Name, s.Address(), s.OS, s.AuthRequired)
		}
		return
	}

	logger := log.New(os.Stdout, "[clicker-client] ", log.LstdFlags)

	targetAddr := normalizeAddr(*connectAddr, protocol.DefaultServerPort)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cl := client.New(client.Config{
		ServerAddr:       targetAddr,
		ServerNameFilter: *serverFilter,
		DiscoveryPort:    *discoveryPort,
		DiscoveryTimeout: *discoveryTimeout,
		ClientName:       *clientName,
		Secret:           *secret,
		Verbose:          *verbose,
		Logger:           logger,
	})

	errCh := make(chan error, 2)
	go func() {
		errCh <- cl.Run(ctx)
	}()

	go func() {
		if *stdinMode {
			errCh <- capture.CaptureStdin(ctx, cl.Enqueue)
			return
		}
		errCh <- capture.Capture(ctx, capture.Options{
			DeviceFilter:  *deviceFilter,
			Grab:          *grab,
			PresenterOnly: *presenterOnly,
			IncludeScroll: *includeScroll,
			IncludeRepeat: *includeRepeat,
			Logger:        logger,
		}, cl.Enqueue)
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		stop()
		if err != nil {
			logger.Fatalf("client stopped with error: %v", err)
		}
	}
	logger.Printf("client stopped")
}

func normalizeAddr(addr string, defaultPort int) string {
	if addr == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	return net.JoinHostPort(addr, fmt.Sprintf("%d", defaultPort))
}
