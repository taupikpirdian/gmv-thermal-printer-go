package mqttclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"log"
	"net"
	"net/url"
	"os"
	"other/go-printer-termal/application"
	"other/go-printer-termal/domain"
	"strings"
	"sync"
	"time"
)

type Config struct {
	BrokerURL, Username, Password    string
	DeviceID, DeviceName, AppVersion string
	HeartbeatInterval                time.Duration
	DryRun                           bool
	RootCAs                          *x509.CertPool
	PrinterStatus                    func() string
	PrinterChanges                   <-chan struct{}
	Observer                         domain.RuntimeObserver
}
type Outbox interface {
	Acks() []domain.Acknowledgement
	ConfirmAck(string) error
}
type Agent struct {
	cfg           Config
	outbox        Outbox
	handle        func([]byte, bool) error
	mu            sync.RWMutex
	ready         bool
	lastHeartbeat time.Time
	reconnect     chan struct{}
}

func New(cfg Config, outbox Outbox, handler func([]byte, bool) error) (*Agent, error) {
	u, err := url.Parse(cfg.BrokerURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid MQTT broker URL; credentials must be configured separately")
	}
	if u.Scheme != "wss" {
		return nil, errors.New("MQTT_BROKER_URL must use wss:// with verified TLS")
	}
	if cfg.DeviceID == "" || strings.ContainsAny(cfg.DeviceID, "/+#") {
		return nil, errors.New("invalid device identity")
	}
	if cfg.HeartbeatInterval <= 0 {
		return nil, errors.New("heartbeat interval must be positive")
	}
	if handler == nil || outbox == nil {
		return nil, errors.New("MQTT handler and outbox are required")
	}
	return &Agent{cfg: cfg, outbox: outbox, handle: handler, reconnect: make(chan struct{}, 1)}, nil
}
func (a *Agent) topic(suffix string) string { return "gmv/printer/" + a.cfg.DeviceID + "/" + suffix }
func (a *Agent) Ready() bool                { a.mu.RLock(); defer a.mu.RUnlock(); return a.ready }
func (a *Agent) LastHeartbeat() time.Time   { a.mu.RLock(); defer a.mu.RUnlock(); return a.lastHeartbeat }
func (a *Agent) setReady(v bool)            { a.mu.Lock(); defer a.mu.Unlock(); a.ready = v }
func (a *Agent) Reconnect() {
	select {
	case a.reconnect <- struct{}{}:
	default:
	}
}

type deviceStatus struct {
	DeviceID  string    `json:"device_id"`
	Status    string    `json:"status"`
	Timestamp time.Time `json:"timestamp"`
}

func (a *Agent) status(status string) []byte {
	b, _ := json.Marshal(deviceStatus{DeviceID: a.cfg.DeviceID, Status: status, Timestamp: time.Now().UTC()})
	return b
}
func (a *Agent) heartbeat() []byte {
	hostname, _ := os.Hostname()
	printer := "unknown"
	if a.cfg.PrinterStatus != nil {
		printer = a.cfg.PrinterStatus()
	}
	b, _ := json.Marshal(struct {
		DeviceID      string    `json:"device_id"`
		DeviceName    string    `json:"device_name"`
		Hostname      string    `json:"hostname"`
		MQTTConnected bool      `json:"mqtt_connected"`
		PrinterStatus string    `json:"printer_status"`
		AppVersion    string    `json:"app_version"`
		DryRun        bool      `json:"dry_run"`
		Timestamp     time.Time `json:"timestamp"`
	}{a.cfg.DeviceID, a.cfg.DeviceName, hostname, a.Ready(), printer, a.cfg.AppVersion, a.cfg.DryRun, time.Now().UTC()})
	return b
}
func retryDelay(attempt int) time.Duration {
	if attempt >= 6 {
		return 60 * time.Second
	}
	return time.Second * time.Duration(1<<uint(attempt))
}

type storageFailure struct{ err error }

func (e *storageFailure) Error() string { return "local persistence failed" }

// Run is the only connection owner. Paho's independent retry loops are disabled.
func (a *Agent) Run(ctx context.Context) error {
	attempt := 0
	for ctx.Err() == nil {
		started := time.Now()
		err := a.session(ctx)
		a.setReady(false)
		if ctx.Err() != nil {
			return nil
		}
		var storage *storageFailure
		if errors.As(err, &storage) {
			return storage.err
		}
		if time.Since(started) > time.Minute {
			attempt = 0
		}
		delay := retryDelay(attempt)
		if attempt < 6 {
			attempt++
		}
		if a.cfg.Observer == nil {
			log.Printf("MQTT disconnected or unavailable; retrying in %s", delay)
		}
		domain.Observe(a.cfg.Observer, domain.RuntimeEvent{Kind: domain.MQTTReconnecting, Value: failureReason(err)})
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		case <-a.reconnect:
			timer.Stop()
		}
	}
	return nil
}
func waitToken(ctx context.Context, t mqtt.Token, timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errors.New("MQTT operation timeout")
	case <-t.Done():
		return t.Error()
	}
}
func (a *Agent) session(ctx context.Context) (sessionErr error) {
	events := &connectionEvents{observer: a.cfg.Observer}
	events.update(domain.MQTTConnecting, nil)
	defer events.close()
	fault := make(chan error, 1)
	var fatalMu, admissionMu sync.Mutex
	var fatalErr error
	accepting := true
	signal := func(err error) {
		var storage *storageFailure
		if errors.As(err, &storage) {
			fatalMu.Lock()
			if fatalErr == nil {
				fatalErr = err
			}
			fatalMu.Unlock()
		}
		select {
		case fault <- err:
		default:
		}
	}
	// Latch fatal storage errors independently of lossy transport notifications.
	// This runs after disconnect and waits for any admission already in progress.
	defer func() {
		admissionMu.Lock()
		accepting = false
		admissionMu.Unlock()
		fatalMu.Lock()
		defer fatalMu.Unlock()
		if fatalErr != nil {
			sessionErr = fatalErr
		}
	}()
	opts := mqtt.NewClientOptions().AddBroker(a.cfg.BrokerURL).
		SetClientID("gmv-printer-" + a.cfg.DeviceID).SetUsername(a.cfg.Username).SetPassword(a.cfg.Password).
		SetCleanSession(true).SetAutoReconnect(false).SetConnectRetry(false).
		SetKeepAlive(30 * time.Second).SetPingTimeout(10 * time.Second).SetConnectTimeout(10 * time.Second).
		SetWriteTimeout(5 * time.Second).SetAutoAckDisabled(true).SetOrderMatters(true).
		SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12, RootCAs: a.cfg.RootCAs})
	opts.SetDialer(&net.Dialer{Timeout: 10 * time.Second})
	opts.SetWill(a.topic("status"), string(a.status("offline")), 1, true)
	opts.SetConnectionLostHandler(func(_ mqtt.Client, _ error) {
		events.update(domain.MQTTDisconnected, func() { a.setReady(false) })
		signal(errors.New("connection lost"))
	})
	c := mqtt.NewClient(opts)
	defer func() { a.setReady(false); c.Disconnect(250) }()
	// Await bounded transport completion before creating another client with this ID.
	connect := c.Connect()
	<-connect.Done()
	if err := connect.Error(); err != nil {
		return err
	}
	if !events.update(domain.MQTTConnected, nil) {
		return errors.New("connection lost before subscription")
	}
	defer func() {
		if c.IsConnectionOpen() {
			shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := a.publish(shutdown, c, "status", true, a.status("offline")); err != nil {
				log.Print("MQTT offline status could not be confirmed")
			}
		}
	}()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	sub := c.Subscribe(a.topic("print"), 1, func(_ mqtt.Client, m mqtt.Message) {
		admissionMu.Lock()
		defer admissionMu.Unlock()
		fatalMu.Lock()
		blocked := fatalErr != nil
		fatalMu.Unlock()
		if !accepting || blocked {
			return
		}
		if m.Topic() != a.topic("print") {
			m.Ack()
			return
		}
		err := a.handle(m.Payload(), m.Retained())
		var invalid *application.InvalidCommand
		if err != nil && !errors.As(err, &invalid) {
			signal(&storageFailure{err})
			return
		}
		if err != nil && a.cfg.Observer == nil {
			log.Printf("Rejected MQTT print command: %s", invalid.Reason)
		}
		m.Ack()
	})
	if err := waitToken(ctx, sub, 10*time.Second); err != nil {
		return err
	}
	if result, ok := sub.(*mqtt.SubscribeToken); ok {
		if qos, ok := result.Result()[a.topic("print")]; !ok || qos != 1 {
			return errors.New("broker did not grant QoS 1 subscription")
		}
	}
	if !events.update(domain.MQTTSubscribed, func() { a.setReady(true) }) {
		return errors.New("connection lost after SUBACK")
	}
	if err := a.publish(ctx, c, "status", true, a.status("online")); err != nil {
		return err
	}
	if a.cfg.Observer == nil {
		log.Printf("MQTT online | client_id=gmv-printer-%s | subscription=%s", a.cfg.DeviceID, a.topic("print"))
	}
	workerCtx, cancelWorkers := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancelWorkers(); workers.Wait() }()
	workers.Add(2)
	go func() {
		defer workers.Done()
		ticker := time.NewTicker(a.cfg.HeartbeatInterval)
		defer ticker.Stop()
		var lastSent time.Time
		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
			case <-a.cfg.PrinterChanges:
				// Coalesce rapid transitions. Only this heartbeat worker waits;
				// connection management, admission and printing remain independent.
				if delay := time.Second - time.Since(lastSent); delay > 0 {
					timer := time.NewTimer(delay)
					select {
					case <-workerCtx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
				}
			}
			if err := a.publish(workerCtx, c, "heartbeat", false, a.heartbeat()); err != nil {
				signal(err)
				return
			}
			lastSent = time.Now()
			a.mu.Lock()
			a.lastHeartbeat = time.Now().UTC()
			at := a.lastHeartbeat
			a.mu.Unlock()
			domain.Observe(a.cfg.Observer, domain.RuntimeEvent{Kind: domain.HeartbeatSent, At: at})
		}
	}()
	go func() {
		defer workers.Done()
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			if err := a.flush(workerCtx, c); err != nil {
				signal(err)
				return
			}
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-a.reconnect:
			return errors.New("manual reconnect")
		case err := <-fault:
			return err
		}
	}
}
func (a *Agent) publish(ctx context.Context, c mqtt.Client, suffix string, retained bool, payload []byte) error {
	return waitToken(ctx, c.Publish(a.topic(suffix), 1, retained, payload), 5*time.Second)
}
func (a *Agent) flush(ctx context.Context, c mqtt.Client) error {
	acks := a.outbox.Acks()
	if len(acks) > 25 {
		acks = acks[:25]
	}
	for _, ack := range acks {
		b, err := json.Marshal(ack)
		if err != nil {
			return &storageFailure{err}
		}
		if err := a.publish(ctx, c, "ack", false, b); err != nil {
			return err
		}
		if err := a.outbox.ConfirmAck(ack.EventID); err != nil {
			return &storageFailure{fmt.Errorf("persist acknowledgement delivery: %w", err)}
		}
	}
	return nil
}
