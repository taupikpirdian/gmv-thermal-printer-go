package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledGarudaConfigurationOverridesLegacyFiles(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("APPDATA", filepath.Join(root, "user"))
	t.Setenv("ProgramData", filepath.Join(root, "machine"))
	t.Setenv("MQTT_USERNAME", "")
	t.Setenv("MQTT_PASSWORD", "")
	t.Setenv("MQTT_CREDENTIAL_TARGET", "")
	t.Setenv("MQTT_PASSWORD_FILE", "")
	oldEmbedded := EmbeddedEnvBase64
	EmbeddedEnvBase64 = ""
	t.Cleanup(func() { EmbeddedEnvBase64 = oldEmbedded })
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, ".env"), "MQTT_USERNAME=working-directory\n")
	write(filepath.Join(os.Getenv("APPDATA"), "MidasPrinter", ".env"), "MQTT_USERNAME=legacy-user\n")
	write(filepath.Join(os.Getenv("ProgramData"), "MidasPrinter", ".env"), "MQTT_USERNAME=legacy-machine\nMQTT_CREDENTIAL_TARGET=obsolete\nMQTT_PASSWORD_FILE=missing\n")
	legacyPath := filepath.Join(os.Getenv("APPDATA"), "GarudaPrintAgent", ".env")
	write(legacyPath, "MQTT_USERNAME=older-garuda-user\n")
	LoadDefaultEnv()
	if os.Getenv("MQTT_USERNAME") != "older-garuda-user" {
		t.Fatal("older Garuda installation no longer loads")
	}
	// The wizard quotes each value; the dotenv reader strips only the outer pair.
	password := "  p@ss\"'=$#\\雪  "
	write(filepath.Join(os.Getenv("APPDATA"), "GMVPrintAgent", ".env"),
		"MQTT_USERNAME=\"garuda-user\"\r\nMQTT_PASSWORD=\""+password+"\"\r\nMQTT_CREDENTIAL_TARGET=\"\"\r\nMQTT_PASSWORD_FILE=\"\"\r\n")
	LoadDefaultEnv()
	if got := os.Getenv("MQTT_USERNAME"); got != "garuda-user" {
		t.Fatalf("installed configuration ignored: username=%q", got)
	}
	if os.Getenv("MQTT_PASSWORD") != password {
		t.Fatal("installed password did not round-trip")
	}
	if os.Getenv("MQTT_CREDENTIAL_TARGET") != "" || os.Getenv("MQTT_PASSWORD_FILE") != "" {
		t.Fatal("legacy credential sources override installer credentials")
	}
	// Moving to another working directory must not lose installed credentials.
	other := filepath.Join(root, "moved")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(other)
	LoadDefaultEnv()
	if os.Getenv("MQTT_USERNAME") != "garuda-user" || os.Getenv("MQTT_PASSWORD") != password {
		t.Fatal("moving working directory lost installed credentials")
	}
}

func TestLegacyConfigurationStillLoadsWithoutGarudaInstallation(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("APPDATA", root)
	t.Setenv("ProgramData", "")
	t.Setenv("MQTT_USERNAME", "")
	path := filepath.Join(root, "MidasPrinter")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, ".env"), []byte("MQTT_USERNAME=existing-installation\n"), 0600); err != nil {
		t.Fatal(err)
	}
	LoadDefaultEnv()
	if os.Getenv("MQTT_USERNAME") != "existing-installation" {
		t.Fatal("legacy installation no longer loads")
	}
}
