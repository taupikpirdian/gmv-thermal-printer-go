package config

import "testing"

func TestAgentDefaultsAndValidation(t *testing.T) {
	for _, key := range []string{"AGENT_DATA_DIR", "HEARTBEAT_INTERVAL", "DEVICE_NAME", "DRY_RUN", "ALLOW_LEGACY_PAYLOAD", "MQTT_BROKER_URL", "MQTT_HOST", "MQTT_PORT", "MQTT_PASSWORD_FILE", "MQTT_CREDENTIAL_TARGET"} {
		t.Setenv(key, "")
	}
	c, err := LoadAgentConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.BrokerURL != "wss://mqtt-gmv.rancangapp.com:443/mqtt" || c.HeartbeatInterval.Seconds() != 15 || c.DataDir == "" {
		t.Fatal("unexpected agent defaults")
	}
	t.Setenv("HEARTBEAT_INTERVAL", "0s")
	if _, err := LoadAgentConfig(); err == nil {
		t.Fatal("accepted invalid interval")
	}
	t.Setenv("HEARTBEAT_INTERVAL", "15s")
	t.Setenv("DRY_RUN", "garbage")
	if _, err := LoadAgentConfig(); err == nil {
		t.Fatal("accepted invalid boolean")
	}
}
