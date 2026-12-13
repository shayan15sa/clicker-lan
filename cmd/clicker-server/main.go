package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"clicker-lan/internal/inject"
	"clicker-lan/internal/protocol"
	"clicker-lan/internal/server"
)

var version = "1.0.0"

func main() {
	var (
		port          = flag.Int("port", protocol.DefaultServerPort, "TCP port to listen on (0 for ephemeral)")
		bind          = flag.String("bind", "", "TCP bind IP address (empty listens on all interfaces)")
		discoveryPort = flag.Int("discovery-port", protocol.DefaultDiscoveryPort, "UDP port for LAN auto-discovery (<=0 disables)")
		name          = flag.String("name", "", "Server name advertised on LAN (defaults to hostname)")
		secret        = flag.String("secret", "", "Optional shared secret/PIN required from clients")
		dryRun        = flag.Bool("dry-run", false, "Log received events without injecting OS input")
		verbose       = flag.Bool("verbose", false, "Log every received input event")
		showVersion   = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("clicker-server %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return
	}

	logger := log.New(os.Stdout, "[clicker-server] ", log.LstdFlags)

	var inj inject.Injector
	var err error
	if *dryRun {
		inj = inject.NewDryRun(logger)
		logger.Printf("running in --dry-run mode (no OS input injection)")
	} else {
		inj, err = inject.NewSystem()
		if err != nil {
			logger.Fatalf("failed to initialize input injector: %v", err)
		}
	}
	defer inj.Close()

	listenAddr := fmt.Sprintf("%s:%d", *bind, *port)
	srv := server.New(server.Config{
		ListenAddr:    listenAddr,
		DiscoveryPort: *discoveryPort,
		Name:          *name,
		Secret:        *secret,
		Verbose:       *verbose,
		Injector:      inj,
		Logger:        logger,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Run(ctx, nil); err != nil {
		logger.Fatalf("server error: %v", err)
	}
	logger.Printf("server stopped")
}
