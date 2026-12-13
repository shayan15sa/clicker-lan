package inject

import (
	"fmt"
	"log"

	"clicker-lan/internal/protocol"
)

// Injector injects remote input events into the local OS.
type Injector interface {
	Inject(ev protocol.InputEvent) error
	Close() error
}

// DryRunInjector logs received events without modifying OS input state.
type DryRunInjector struct {
	Logger *log.Logger
}

func (d *DryRunInjector) Inject(ev protocol.InputEvent) error {
	if d.Logger != nil {
		d.Logger.Printf("[dry-run] event seq=%d kind=%s key=%s action=%s dx=%d dy=%d device=%q",
			ev.Seq, ev.Kind, ev.Key, ev.Action, ev.DeltaX, ev.DeltaY, ev.Device)
	}
	return nil
}

func (d *DryRunInjector) Close() error {
	return nil
}

// NewDryRun creates a dry-run injector.
func NewDryRun(logger *log.Logger) Injector {
	return &DryRunInjector{Logger: logger}
}

func unsupportedEventErr(ev protocol.InputEvent) error {
	return fmt.Errorf("unsupported event: kind=%q key=%q action=%q", ev.Kind, ev.Key, ev.Action)
}
