package capture

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync/atomic"

	"clicker-lan/internal/protocol"
)

// DeviceInfo describes an input device available for capture.
type DeviceInfo struct {
	ID        string
	Name      string
	VendorID  uint16
	ProductID uint16
	Type      string
}

// VIDPID returns the formatted lowercase hex vendor:product identifier.
func (d DeviceInfo) VIDPID() string {
	return fmt.Sprintf("%04x:%04x", d.VendorID, d.ProductID)
}

// Options configures input capture behavior.
type Options struct {
	DeviceFilter  string
	Grab          bool
	PresenterOnly bool
	IncludeScroll bool
	IncludeRepeat bool
	Logger        *log.Logger
}

// MatchesDeviceFilter reports whether dev matches a user-supplied filter string.
// Empty filter matches all devices. Matches case-insensitively against Name, VID:PID, or ID.
func MatchesDeviceFilter(dev DeviceInfo, filter string) bool {
	f := strings.ToLower(strings.TrimSpace(filter))
	if f == "" {
		return true
	}
	if strings.Contains(strings.ToLower(dev.Name), f) {
		return true
	}
	if dev.VendorID != 0 || dev.ProductID != 0 {
		if strings.Contains(dev.VIDPID(), f) {
			return true
		}
	}
	if strings.Contains(strings.ToLower(dev.ID), f) {
		return true
	}
	return false
}

// ShouldEmit checks whether a canonical key passes the Options filter.
func (o Options) ShouldEmitKey(k protocol.Key) bool {
	if o.PresenterOnly {
		return protocol.IsPresenterKey(k)
	}
	return true
}

var stdinSeq atomic.Uint64

// CaptureStdin reads simple line commands from stdin for testing without hardware.
func CaptureStdin(ctx context.Context, emit func(protocol.InputEvent)) error {
	fmt.Println("Interactive stdin mode. Commands: next (or Enter), prev, f5, esc, black, space, click, rclick, quit")
	scanner := bufio.NewScanner(os.Stdin)
	lines := make(chan string)
	errs := make(chan error, 1)

	go func() {
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
		if err := scanner.Err(); err != nil {
			errs <- err
		} else {
			close(lines)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-errs:
			return err
		case raw, ok := <-lines:
			if !ok {
				return nil
			}
			cmd := strings.ToLower(strings.TrimSpace(raw))
			var k protocol.Key
			switch cmd {
			case "", "next", "n", "pgdn", "pagedown", "right":
				k = protocol.KeyPageDown
			case "prev", "p", "pgup", "pageup", "left":
				k = protocol.KeyPageUp
			case "up":
				k = protocol.KeyUp
			case "down":
				k = protocol.KeyDown
			case "f5":
				k = protocol.KeyF5
			case "esc", "escape":
				k = protocol.KeyEscape
			case "b", "black":
				k = protocol.KeyB
			case "space":
				k = protocol.KeySpace
			case "enter":
				k = protocol.KeyEnter
			case "click", "lclick":
				k = protocol.KeyMouseLeft
			case "rclick":
				k = protocol.KeyMouseRight
			case "quit", "exit":
				return nil
			default:
				fmt.Printf("Unknown command %q\n", cmd)
				continue
			}
			emit(protocol.InputEvent{
				Kind:   protocol.EventKey,
				Key:    k,
				Action: protocol.ActionTap,
				Seq:    stdinSeq.Add(1),
				Device: "stdin",
			})
		}
	}
}
