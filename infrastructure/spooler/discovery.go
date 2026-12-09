package spooler

import (
	"context"
	"errors"
	"fmt"
	"other/go-printer-termal/domain"
	"time"
)

var ErrDiscoveryUnsupported = errors.New("printer discovery is available on Windows only; dry-run remains available")
var ErrPrinterBusy = errors.New("a printer API call is still running; retry after it completes")

// Catalog limits native work to one call at a time, even after a caller times out.
// Windows calls cannot be forcibly cancelled; late results never update settings.
type Catalog struct {
	busy     chan struct{}
	discover func() ([]domain.DiscoveredPrinter, error)
	validate func(string) error
}

func NewCatalog() *Catalog {
	return &Catalog{busy: make(chan struct{}, 1), discover: discoverPrinters, validate: validatePrinter}
}
func (c *Catalog) Discover(ctx context.Context) ([]domain.DiscoveredPrinter, error) {
	var printers []domain.DiscoveredPrinter
	err := c.call(ctx, func() error { var err error; printers, err = c.discover(); return err })
	// call only exposes results after completion; a timed-out goroutine owns its result.
	if err != nil {
		return nil, err
	}
	return printers, nil
}
func (c *Catalog) Validate(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return c.call(ctx, func() error { return c.validate(name) })
}
func (c *Catalog) call(ctx context.Context, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case c.busy <- struct{}{}:
	default:
		return ErrPrinterBusy
	}
	done := make(chan error, 1)
	go func() { err := fn(); <-c.busy; done <- err }()
	select {
	case <-ctx.Done():
		return fmt.Errorf("printer API: %w", ctx.Err())
	case err := <-done:
		// A buffered result and deadline can both be ready after scheduling delay.
		// Never authorize a settings write from a cancelled/expired validation.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("printer API: %w", ctxErr)
		}
		return err
	}
}
