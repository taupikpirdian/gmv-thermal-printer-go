package localstate

import (
	"errors"
	"other/go-printer-termal/domain"
	"testing"
)

func TestPrinterSettingsPersistWithoutChangingIdentityOrJobs(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	id := s.DeviceID()
	if _, ok := s.PrinterSettings(); ok {
		t.Fatal("new installation already has a saved profile")
	}
	job := domain.PrintJob{JobID: "queued", DeviceID: id, Action: "print"}
	if _, _, err := s.Accept(job); err != nil {
		t.Fatal(err)
	}
	settings := domain.PrinterSettings{PrinterName: "TM-U220IIB", PaperWidth: 42, Offsite: 8}
	if err := s.SavePrinterSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(job.JobID, domain.JobProcessing, "printing"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, ok := s.PrinterSettings()
	if !ok || got != settings || s.DeviceID() != id || len(s.Records()) != 1 {
		t.Fatal("profile save/recovery changed identity or job history")
	}
	other, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, ok := other.PrinterSettings(); ok {
		t.Fatal("profile leaked across installations")
	}
}

func TestDirectorySyncFailureReportsAppliedButUncertainProfile(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	profile := domain.PrinterSettings{PrinterName: "TM-U220IIB", PaperWidth: 42, Offsite: 8}
	s.syncDir = func(string) error { return errors.New("simulated directory flush failure") }
	if err := s.SavePrinterSettings(profile); !errors.Is(err, domain.ErrCommitUncertain) {
		t.Fatalf("ambiguous write not distinguished: %v", err)
	}
	if current, _ := s.PrinterSettings(); current != profile {
		t.Fatal("runtime state differs from the replaced file")
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, _ := s.PrinterSettings(); got != profile {
		t.Fatal("restart lost replaced profile")
	}
}

func TestInvalidPrinterSettingsAreNotSaved(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, settings := range []domain.PrinterSettings{{PrinterName: "", PaperWidth: 42}, {PrinterName: "Printer", PaperWidth: 0}, {PrinterName: "Printer", PaperWidth: 42, Offsite: -1}, {PrinterName: "Printer\nInjected", PaperWidth: 42}} {
		if err := s.SavePrinterSettings(settings); err == nil {
			t.Fatal("saved invalid profile")
		}
	}
	if _, ok := s.PrinterSettings(); ok {
		t.Fatal("validation failure changed local settings")
	}
}
