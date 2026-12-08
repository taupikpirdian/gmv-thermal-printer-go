package config

import (
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"other/go-printer-termal/infrastructure/credentials"
	"other/go-printer-termal/infrastructure/pairingapi"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type AgentConfig struct {
	DataDir, DeviceName, BrokerURL, Username, Password string
	HeartbeatInterval                                  time.Duration
	DryRun, AllowLegacy                                bool
	RootCAs                                            *x509.CertPool
	AppVersion                                         string
	WebURL, PrinterAgentAPIKey                         string
}

var versionPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

func LoadAgentConfig() (AgentConfig, error) {
	c := AgentConfig{DataDir: os.Getenv("AGENT_DATA_DIR"), DeviceName: os.Getenv("DEVICE_NAME"), BrokerURL: os.Getenv("MQTT_BROKER_URL"), HeartbeatInterval: 15 * time.Second, AllowLegacy: true}
	c.WebURL = strings.TrimSpace(os.Getenv("WEB_URL"))
	c.PrinterAgentAPIKey = os.Getenv("PRINTER_AGENT_API_KEY")
	if err := pairingapi.ValidateConfig(c.WebURL, c.PrinterAgentAPIKey); err != nil {
		return c, err
	}
	c.AppVersion = strings.TrimSpace(os.Getenv("APP_VERSION"))
	if c.AppVersion == "" {
		c.AppVersion = "v1.0.0"
	}
	if len(c.AppVersion) > 64 || !versionPattern.MatchString(c.AppVersion) {
		return c, errors.New("APP_VERSION must be a version such as v1.0.0")
	}
	if c.DataDir == "" {
		root, err := os.UserConfigDir()
		if err != nil {
			return c, errors.New("cannot locate user configuration directory; set AGENT_DATA_DIR")
		}
		c.DataDir = filepath.Join(root, "GMVPrintAgent")
	}
	if c.DeviceName == "" {
		c.DeviceName, _ = os.Hostname()
	}
	if c.BrokerURL == "" {
		c.BrokerURL = "wss://mqtt-gmv.rancangapp.com:443/mqtt"
	}
	c.Username = os.Getenv("MQTT_USERNAME")
	if c.Username == "" {
		c.Username = os.Getenv("MQTT_AUTH_USERNAME")
	}
	c.Password = os.Getenv("MQTT_PASSWORD")
	if c.Password == "" {
		c.Password = os.Getenv("MQTT_AUTH_PASSWORD")
	}
	if path := os.Getenv("MQTT_PASSWORD_FILE"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return c, errors.New("cannot read MQTT_PASSWORD_FILE")
		}
		c.Password = strings.TrimRight(string(b), "\r\n")
	}
	if target := os.Getenv("MQTT_CREDENTIAL_TARGET"); target != "" {
		user, pass, err := credentials.Read(target)
		if err != nil {
			return c, err
		}
		c.Username, c.Password = user, pass
	}
	if value := os.Getenv("HEARTBEAT_INTERVAL"); value != "" {
		interval, err := time.ParseDuration(value)
		if err != nil || interval < time.Second || interval > time.Hour {
			return c, errors.New("HEARTBEAT_INTERVAL must be between 1s and 1h")
		}
		c.HeartbeatInterval = interval
	}
	for key, dst := range map[string]*bool{"DRY_RUN": &c.DryRun, "ALLOW_LEGACY_PAYLOAD": &c.AllowLegacy} {
		if value := os.Getenv(key); value != "" {
			b, err := strconv.ParseBool(value)
			if err != nil {
				return c, fmt.Errorf("%s must be true or false", key)
			}
			*dst = b
		}
	}
	if path := os.Getenv("MQTT_CA_FILE"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return c, errors.New("cannot read MQTT_CA_FILE")
		}
		c.RootCAs, err = x509.SystemCertPool()
		if err != nil {
			c.RootCAs = x509.NewCertPool()
		}
		if !c.RootCAs.AppendCertsFromPEM(b) {
			return c, errors.New("MQTT_CA_FILE contains no valid CA certificates")
		}
	}
	return c, nil
}
