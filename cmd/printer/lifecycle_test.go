package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

type reconnectCounter struct{ calls int }

func (c *reconnectCounter) Reconnect() { c.calls++ }

type refreshCounter struct{ calls int }

func (c *refreshCounter) Refresh() { c.calls++ }

func TestReconnectAlsoRefreshesPairing(t *testing.T) {
	mqtt, pairing := &reconnectCounter{}, &refreshCounter{}
	printerStatus := &refreshCounter{}
	controls := agentControls{mqtt: mqtt, pairing: pairing, printerStatus: printerStatus}
	controls.Reconnect()
	if mqtt.calls != 1 || pairing.calls != 1 {
		t.Fatal("Reconnect must trigger MQTT and device pairing")
	}
	if printerStatus.calls != 1 {
		t.Fatal("Reconnect must also refresh printer status")
	}
}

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

func TestShutdownWaitsForAllThreeServices(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{}, 3)
	release := make(chan struct{})
	worker := func(ctx context.Context) error { entered <- struct{}{}; <-ctx.Done(); <-release; return nil }
	done := make(chan error, 1)
	go func() { done <- runServices(ctx, cancel, worker, worker, worker) }()
	for i := 0; i < 3; i++ {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("service did not start")
		}
	}
	cancel()
	select {
	case <-done:
		t.Fatal("shutdown abandoned workers")
	default:
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown did not drain all three services")
	}
}

func TestShutdownDeadlineOnlyExpiresForStuckServices(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	expired := false
	enforceShutdownDeadline(ctx, done, time.Millisecond, func() { expired = true })
	if !expired {
		t.Fatal("stuck worker had no shutdown deadline")
	}
	close(done)
	expired = false
	enforceShutdownDeadline(ctx, done, time.Hour, func() { expired = true })
	if expired {
		t.Fatal("clean shutdown treated as failure")
	}
}
