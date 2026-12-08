package config

import "testing"

func TestApplicationVersionComesFromEnvironment(t *testing.T) {
	for _, key := range []string{"MQTT_CREDENTIAL_TARGET", "MQTT_PASSWORD_FILE", "MQTT_CA_FILE", "HEARTBEAT_INTERVAL", "DRY_RUN", "ALLOW_LEGACY_PAYLOAD"} {
		t.Setenv(key, "")
	}
	t.Setenv("APP_VERSION", "v2.3.4")
	config, err := LoadAgentConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.AppVersion != "v2.3.4" {
		t.Fatal("APP_VERSION was ignored")
	}
	t.Setenv("APP_VERSION", "")
	config, err = LoadAgentConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.AppVersion != "v1.0.0" {
		t.Fatal("incorrect default version")
	}
	t.Setenv("APP_VERSION", "v1.0.0\nInjected")
	if _, err := LoadAgentConfig(); err == nil {
		t.Fatal("accepted unsafe version")
	}
}

func TestAgentDefaultsAndValidation(t *testing.T) {
	for _, key := range []string{"APP_VERSION", "AGENT_DATA_DIR", "HEARTBEAT_INTERVAL", "DEVICE_NAME", "DRY_RUN", "ALLOW_LEGACY_PAYLOAD", "MQTT_BROKER_URL", "MQTT_HOST", "MQTT_PORT", "MQTT_PASSWORD_FILE", "MQTT_CREDENTIAL_TARGET"} {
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
