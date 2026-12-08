package config

import "testing"

func TestPairingAPIEnvironment(t *testing.T) {
	t.Setenv("WEB_URL", "https://gmv.example.test")
	t.Setenv("PRINTER_AGENT_API_KEY", "agent-private-key")
	c, err := LoadAgentConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.WebURL != "https://gmv.example.test" || c.PrinterAgentAPIKey != "agent-private-key" {
		t.Fatal("pairing configuration ignored")
	}
	for _, tc := range []struct {
		url, key string
		valid    bool
	}{
		{"", "", true}, {"https://gmv.example.test", "", false}, {"", "key", false},
		{"http://gmv.example.test", "key", false}, {"http://127.0.0.1:8080", "key", true},
		{"https://user:password@gmv.example.test", "key", false}, {"https://gmv.example.test?token=x", "key", false},
		{"https://gmv.example.test", "key\nInjected", false},
	} {
		t.Setenv("WEB_URL", tc.url)
		t.Setenv("PRINTER_AGENT_API_KEY", tc.key)
		if _, err := LoadAgentConfig(); (err == nil) != tc.valid {
			t.Fatalf("URL %q: unexpected validity: %v", tc.url, err)
		}
	}
}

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
