package mqttclient

import (
	"errors"
	"strings"
	"testing"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/internal/monitor"
)

func TestDisconnectCannotBeOverwrittenByLateSuback(t *testing.T) {
	m := monitor.New(monitor.Info{}, 0, nil)
	events := &connectionEvents{observer: m}
	events.update(domain.MQTTConnected, nil)
	events.update(domain.MQTTDisconnected, nil)
	if events.update(domain.MQTTSubscribed, nil) {
		t.Fatal("SUBACK activated an already lost connection")
	}
	if s := m.Snapshot(); s.MQTT != "disconnected" || s.Subscription != "inactive" {
		t.Fatal("disconnected service reports active subscription")
	}
}
func TestExpiredSessionCannotOverwriteCurrentConnection(t *testing.T) {
	m := monitor.New(monitor.Info{}, 0, nil)
	old := &connectionEvents{observer: m}
	old.update(domain.MQTTConnected, nil)
	old.close()
	current := &connectionEvents{observer: m}
	current.update(domain.MQTTConnected, nil)
	current.update(domain.MQTTSubscribed, nil)
	invoked := false
	old.update(domain.MQTTDisconnected, func() { invoked = true })
	if invoked || m.Snapshot().Subscription != "active" {
		t.Fatal("old callback overwrote current connection")
	}
}
func TestFailureDiagnosticsAreDistinctAndNeverIncludeRawErrors(t *testing.T) {
	tls := failureReason(errors.New("network Error: tls: failed to verify certificate: secret-value"))
	sub := failureReason(errors.New("broker did not grant QoS 1 subscription"))
	auth := failureReason(errors.New("not Authorized"))
	if tls == sub || sub == auth || strings.Contains(tls, "secret-value") {
		t.Fatal("unsafe or indistinguishable failure diagnostics")
	}
}
