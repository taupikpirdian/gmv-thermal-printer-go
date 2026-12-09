package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestXMLPrinterFallbackAndEnvironmentPrecedence(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range []string{"PRINTER_NAME", "PAPER_WIDTH", "OFFSITE"} {
		t.Setenv(key, "")
	}
	t.Setenv("ID_MERCHANT", "env-merchant")
	t.Setenv("NAME_MERCHANT", "GMV")
	if err := os.WriteFile(filepath.Join("setting.xml"), []byte(`<root><printer_name>XML Printer</printer_name><size>48</size><offsite>4</offsite></root>`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.PrinterName != "XML Printer" || s.PaperWidth != 48 || s.Offsite != 4 {
		t.Fatal("XML printer settings were shadowed by defaults")
	}
	t.Setenv("PRINTER_NAME", "Env Printer")
	t.Setenv("PAPER_WIDTH", "42")
	t.Setenv("OFFSITE", "8")
	s, err = LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.PrinterName != "Env Printer" || s.PaperWidth != 42 || s.Offsite != 8 {
		t.Fatal("environment settings did not override XML")
	}
}

func TestOffsiteDefaultAndExplicitZero(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("OFFSITE", "")
	settings, err := LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Offsite != 8 {
		t.Fatalf("default OFFSITE=%d", settings.Offsite)
	}
	if err := os.WriteFile("setting.xml", []byte(`<root><offsite>4</offsite></root>`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OFFSITE", "0")
	settings, err = LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Offsite != 0 {
		t.Fatal("explicit OFFSITE=0 was replaced by XML")
	}
}

func TestNewInstallationHasNoImplicitQueue(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PRINTER_NAME", "")
	s, err := LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.PrinterName != "" {
		t.Fatalf("auto-selected %q", s.PrinterName)
	}
}
