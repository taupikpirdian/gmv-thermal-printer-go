package mqttclient

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"github.com/eclipse/paho.mqtt.golang/packets"
	"github.com/gorilla/websocket"
	"io"
	"net/http"
	"net/http/httptest"
	"other/go-printer-termal/application"
	"other/go-printer-termal/domain"
	"other/go-printer-termal/infrastructure/localstate"
	"other/go-printer-termal/internal/monitor"
	"strings"
	"sync"
	"testing"
	"time"
)

// A real TLS/WebSocket MQTT peer. No production network or physical printer.
type testPeer struct {
	conn   *websocket.Conn
	mu     sync.Mutex
	reader io.Reader
	topic  string
}

func (p *testPeer) Read(b []byte) (int, error) {
	for {
		if p.reader == nil {
			_, r, err := p.conn.NextReader()
			if err != nil {
				return 0, err
			}
			p.reader = r
		}
		n, err := p.reader.Read(b)
		if err == io.EOF {
			p.reader = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}
func (p *testPeer) write(packet packets.ControlPacket) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var b bytes.Buffer
	if err := packet.Write(&b); err != nil {
		return err
	}
	return p.conn.WriteMessage(websocket.BinaryMessage, b.Bytes())
}

type testBroker struct {
	ackDelay            time.Duration
	rejectSubscriptions bool
	server              *httptest.Server
	connects            chan *packets.ConnectPacket
	subscriptions       chan *testPeer
	publishes           chan *packets.PublishPacket
	mu                  sync.Mutex
	peers               []*testPeer
}

func startBroker(t *testing.T) *testBroker {
	t.Helper()
	b := &testBroker{connects: make(chan *packets.ConnectPacket, 32), subscriptions: make(chan *testPeer, 32), publishes: make(chan *packets.PublishPacket, 256)}
	b.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{Subprotocols: []string{"mqtt"}}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		p := &testPeer{conn: c}
		b.mu.Lock()
		b.peers = append(b.peers, p)
		b.mu.Unlock()
		for {
			cp, err := packets.ReadPacket(p)
			if err != nil {
				return
			}
			switch q := cp.(type) {
			case *packets.ConnectPacket:
				b.connects <- q
				p.write(packets.NewControlPacket(packets.Connack))
			case *packets.SubscribePacket:
				if len(q.Topics) != 1 || q.Qoss[0] != 1 {
					t.Error("invalid subscription")
				}
				b.mu.Lock()
				p.topic = q.Topics[0]
				b.mu.Unlock()
				ack := packets.NewControlPacket(packets.Suback).(*packets.SubackPacket)
				ack.MessageID = q.MessageID
				ack.ReturnCodes = []byte{1}
				if b.rejectSubscriptions {
					ack.ReturnCodes = []byte{0x80}
				}
				p.write(ack)
				b.subscriptions <- p
			case *packets.PublishPacket:
				b.publishes <- q
				if q.Qos == 1 {
					ack := packets.NewControlPacket(packets.Puback).(*packets.PubackPacket)
					ack.MessageID = q.MessageID
					if b.ackDelay > 0 && strings.HasSuffix(q.TopicName, "/ack") {
						time.AfterFunc(b.ackDelay, func() { p.write(ack) })
					} else {
						p.write(ack)
					}
				}
			case *packets.PingreqPacket:
				p.write(packets.NewControlPacket(packets.Pingresp))
			case *packets.DisconnectPacket:
				return
			}
		}
	}))
	t.Cleanup(func() {
		b.mu.Lock()
		for _, p := range b.peers {
			p.conn.Close()
		}
		b.mu.Unlock()
		b.server.Close()
	})
	return b
}
func (b *testBroker) config(device string) Config {
	roots := x509.NewCertPool()
	roots.AddCert(b.server.Certificate())
	return Config{BrokerURL: "wss" + strings.TrimPrefix(b.server.URL, "https") + "/mqtt", DeviceID: device, DeviceName: "test", Username: "user", Password: "secret", HeartbeatInterval: 50 * time.Millisecond, AppVersion: "test", RootCAs: roots}
}
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
		var zero T
		return zero
	}
}
func TestWSSLifecycleResubscribeHeartbeatAndOutbox(t *testing.T) {
	b := startBroker(t)
	store, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	job := domain.PrintJob{JobID: "one", DeviceID: store.DeviceID(), Action: "print"}
	if _, _, err := store.Accept(job); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 8)
	runtime := monitor.New(monitor.Info{}, 0, nil)
	cfg := b.config(store.DeviceID())
	cfg.Observer = runtime
	agent, err := New(cfg, store, func(raw []byte, retained bool) error { got <- string(raw); return nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- agent.Run(ctx) }()
	defer cancel()
	conn := receive(t, b.connects)
	if conn.ClientIdentifier != "gmv-printer-"+store.DeviceID() || !conn.CleanSession || conn.Keepalive != 30 || !conn.WillFlag || !conn.WillRetain || conn.WillQos != 1 {
		t.Fatal("incorrect MQTT CONNECT contract")
	}
	peer := receive(t, b.subscriptions)
	if peer.topic != "gmv/printer/"+store.DeviceID()+"/print" {
		t.Fatal(peer.topic)
	}
	sawAck, sawHeartbeat, sawOnline := false, false, false
	for !sawAck || !sawHeartbeat || !sawOnline {
		msg := receive(t, b.publishes)
		switch {
		case strings.HasSuffix(msg.TopicName, "/ack"):
			sawAck = true
			if msg.Qos != 1 || msg.Retain {
				t.Fatal("invalid ACK publish")
			}
		case strings.HasSuffix(msg.TopicName, "/status"):
			sawOnline = true
			if !msg.Retain {
				t.Fatal("status not retained")
			}
		case strings.HasSuffix(msg.TopicName, "/heartbeat"):
			sawHeartbeat = true
			var h map[string]any
			if err := json.Unmarshal(msg.Payload, &h); err != nil {
				t.Fatal(err)
			}
			if h["printer_status"] != "unknown" || h["mqtt_connected"] != true {
				t.Fatal(h)
			}
		}
	}
	if s := runtime.Snapshot(); s.MQTT != "connected" || s.Subscription != "active" {
		t.Fatal("dashboard state differs from actual SUBACK")
	}
	send := packets.NewControlPacket(packets.Publish).(*packets.PublishPacket)
	send.TopicName = peer.topic
	send.Qos = 1
	send.MessageID = 99
	send.Payload = []byte("command")
	if err := peer.write(send); err != nil {
		t.Fatal(err)
	}
	if receive(t, got) != "command" {
		t.Fatal("message not delivered")
	}
	peer.conn.Close()
	receive(t, b.connects)
	again := receive(t, b.subscriptions)
	if again.topic != peer.topic {
		t.Fatal("resubscribe missing")
	}
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
	sawOffline := false
	for len(b.publishes) > 0 {
		m := <-b.publishes
		if strings.HasSuffix(m.TopicName, "/status") && bytes.Contains(m.Payload, []byte(`"offline"`)) {
			sawOffline = true
		}
	}
	if !sawOffline {
		t.Fatal("graceful offline missing")
	}
	if s := runtime.Snapshot(); s.MQTT != "disconnected" || s.Subscription != "inactive" || s.ReconnectAttempts != 1 {
		t.Fatal("dashboard state did not follow reconnect/shutdown")
	}
}

func TestTLSVerificationIsRequired(t *testing.T) {
	b := startBroker(t)
	store, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cfg := b.config(store.DeviceID())
	cfg.RootCAs = nil
	agent, err := New(cfg, store, func([]byte, bool) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	if err := agent.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if agent.Ready() {
		t.Fatal("untrusted certificate accepted")
	}
	select {
	case <-b.connects:
		t.Fatal("MQTT CONNECT sent over untrusted TLS")
	default:
	}
}

func TestBackoffIsBounded(t *testing.T) {
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, 60 * time.Second, 60 * time.Second}
	for i, w := range want {
		if got := retryDelay(i); got != w {
			t.Fatalf("attempt %d: %s", i, got)
		}
	}
}

type countingPrinter struct {
	mu    sync.Mutex
	calls int
}

func (p *countingPrinter) Print(domain.Payload) domain.PrintOutcome {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return domain.PrintOutcome{Status: domain.JobSubmitted}
}

func TestTwoDevicesOnlyProcessTheirOwnCommands(t *testing.T) {
	b := startBroker(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var stores []*localstate.Store
	var workers []*application.JobProcessor
	var printers []*countingPrinter
	accepted := make(chan string, 8)
	done := make(chan error, 2)
	for i := 0; i < 2; i++ {
		s, err := localstate.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		stores = append(stores, s)
		printer := &countingPrinter{}
		printers = append(printers, printer)
		processor := application.NewJobProcessor(s, printer, s.DeviceID(), false)
		workers = append(workers, processor)
		a, err := New(b.config(s.DeviceID()), s, func(raw []byte, retained bool) error {
			err := processor.Accept(raw, retained)
			if err == nil {
				accepted <- s.DeviceID()
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		go func() { done <- a.Run(ctx) }()
		receive(t, b.connects)
		receive(t, b.subscriptions)
	}
	target := stores[0].DeviceID()
	raw := []byte(`{"job_id":"isolation-job","device_id":"` + target + `","action":"print","payload":{"merchant_name":"GMV","no_order":"INV-1"}}`)
	for round := 0; round < 2; round++ {
		b.mu.Lock()
		peers := append([]*testPeer(nil), b.peers...)
		b.mu.Unlock()
		for _, peer := range peers {
			// MQTT broker routing only delivers to subscriptions matching this topic.
			if peer.topic != "gmv/printer/"+target+"/print" {
				continue
			}
			m := packets.NewControlPacket(packets.Publish).(*packets.PublishPacket)
			m.TopicName = peer.topic
			m.Qos = 1
			m.MessageID = uint16(90 + round)
			m.Payload = raw
			if err := peer.write(m); err != nil {
				t.Fatal(err)
			}
		}
		if receive(t, accepted) != target {
			t.Fatal("wrong device accepted command")
		}
		for _, w := range workers {
			if _, err := w.ProcessNext(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if printers[0].calls != 1 || printers[1].calls != 0 {
		t.Fatal("duplicate or cross-device print")
	}
	cancel()
	for i := 0; i < 2; i++ {
		if err := receive(t, done); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOfflineStartupKeepsRunningUntilShutdown(t *testing.T) {
	b := startBroker(t)
	cfg := b.config("offline-device")
	b.server.Close()
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, err := New(cfg, s, func([]byte, bool) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	select {
	case err := <-done:
		t.Fatalf("agent exited during outage: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
	if a.Ready() {
		t.Fatal("offline agent reports ready")
	}
}

func TestRejectsInsecureBrokerURLs(t *testing.T) {
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, scheme := range []string{"tcp", "ws", "ssl", "tls"} {
		if _, err := New(Config{BrokerURL: scheme + "://localhost:1883", DeviceID: s.DeviceID(), HeartbeatInterval: time.Second}, s, func([]byte, bool) error { return nil }); err == nil {
			t.Fatalf("accepted %s transport", scheme)
		}
	}
}

func TestPersistenceFailureSurvivesConcurrentConnectionLoss(t *testing.T) {
	b := startBroker(t)
	b.ackDelay = 300 * time.Millisecond
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, _, err := s.Accept(domain.PrintJob{JobID: "backlog", DeviceID: s.DeviceID()}); err != nil {
		t.Fatal(err)
	}
	diskError := errors.New("simulated persistence failure")
	handlerEntered := make(chan struct{}, 1)
	a, err := New(b.config(s.DeviceID()), s, func([]byte, bool) error { handlerEntered <- struct{}{}; return diskError })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	receive(t, b.connects)
	peer := receive(t, b.subscriptions)
	for {
		if strings.HasSuffix(receive(t, b.publishes).TopicName, "/ack") {
			break
		}
	}
	msg := packets.NewControlPacket(packets.Publish).(*packets.PublishPacket)
	msg.TopicName = peer.topic
	msg.Qos = 1
	msg.MessageID = 80
	msg.Payload = []byte("command")
	if err := peer.write(msg); err != nil {
		t.Fatal(err)
	}
	receive(t, handlerEntered)
	peer.conn.Close()
	if err := receive(t, done); !errors.Is(err, diskError) {
		t.Fatalf("fatal storage error lost: %v", err)
	}
}

func TestSlowOutboxDoesNotStarveHeartbeat(t *testing.T) {
	b := startBroker(t)
	b.ackDelay = 300 * time.Millisecond
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := 0; i < 10; i++ {
		if _, _, err := s.Accept(domain.PrintJob{JobID: string(rune('a' + i)), DeviceID: s.DeviceID()}); err != nil {
			t.Fatal(err)
		}
	}
	a, err := New(b.config(s.DeviceID()), s, func([]byte, bool) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	receive(t, b.connects)
	receive(t, b.subscriptions)
	for {
		if strings.HasSuffix(receive(t, b.publishes).TopicName, "/heartbeat") {
			break
		}
	}
	if len(s.Acks()) < 9 {
		t.Fatal("heartbeat was starved by outbox")
	}
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestRefusedSubscriptionNeverReportsOnline(t *testing.T) {
	b := startBroker(t)
	b.rejectSubscriptions = true
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, err := New(b.config(s.DeviceID()), s, func([]byte, bool) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	receive(t, b.connects)
	receive(t, b.subscriptions)
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
	for len(b.publishes) > 0 {
		m := <-b.publishes
		if bytes.Contains(m.Payload, []byte(`"online"`)) {
			t.Fatal("online without active subscription")
		}
	}
}

func TestPrinterChangePublishesExistingHeartbeatWhileMQTTStaysConnected(t *testing.T) {
	b := startBroker(t)
	store, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	changes := make(chan struct{}, 1)
	cfg := b.config(store.DeviceID())
	cfg.HeartbeatInterval = time.Hour
	cfg.PrinterChanges = changes
	cfg.PrinterStatus = func() string { return "offline" }
	agent, err := New(cfg, store, func([]byte, bool) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- agent.Run(ctx) }()
	defer func() { cancel(); receive(t, done) }()
	receive(t, b.subscriptions)
	for {
		if strings.HasSuffix(receive(t, b.publishes).TopicName, "/status") {
			break
		}
	}
	changes <- struct{}{}
	msg := receive(t, b.publishes)
	if msg.TopicName != "gmv/printer/"+store.DeviceID()+"/heartbeat" || msg.Retain {
		t.Fatal("changed heartbeat contract")
	}
	var payload map[string]any
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["printer_status"] != "offline" || payload["mqtt_connected"] != true || !agent.Ready() {
		t.Fatal("printer fault disconnected MQTT", payload)
	}
}
