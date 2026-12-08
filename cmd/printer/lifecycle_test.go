package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestServiceShutdownWaitsForWorkersWithoutUI(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	processing := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	wanted := errors.New("worker failed")
	go func() {
		done <- runServices(ctx, cancel, func(context.Context) error { return wanted }, func(ctx context.Context) error { <-ctx.Done(); close(processing); <-release; return nil })
	}()
	select {
	case <-processing:
	case <-time.After(time.Second):
		t.Fatal("services were not canceled")
	}
	select {
	case <-done:
		t.Fatal("UI-independent lifecycle abandoned active worker")
	default:
	}
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, wanted) {
			t.Fatal("worker error lost")
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown did not finish")
	}
}
