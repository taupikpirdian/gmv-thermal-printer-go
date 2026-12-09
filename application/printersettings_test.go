package application

import (
	"errors"
	"other/go-printer-termal/domain"
	"other/go-printer-termal/infrastructure/localstate"
	"sync"
	"testing"
)

type settingsRepo struct {
	writes           int
	fail             bool
	resultErr        error
	entered, release chan struct{}
}

func (*settingsRepo) PrinterSettings() (domain.PrinterSettings, bool) {
	return domain.PrinterSettings{}, false
}
func (r *settingsRepo) SavePrinterSettings(domain.PrinterSettings) error {
	r.writes++
	if r.entered != nil {
		close(r.entered)
		<-r.release
	}
	if r.fail {
		return errors.New("simulated disk failure")
	}
	return r.resultErr
}

func TestUncertainCommitUsesTheAppliedProfileAndReportsWarning(t *testing.T) {
	service, err := NewPrinterSettings(&settingsRepo{resultErr: domain.ErrCommitUncertain}, domain.PrinterSettings{PrinterName: "Original", PaperWidth: 42, Offsite: 8})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	profile := domain.PrinterSettings{PrinterName: "New", PaperWidth: 48, Offsite: 0}
	if err := service.Save(profile); !errors.Is(err, domain.ErrCommitUncertain) {
		t.Fatal("uncertain commit was hidden")
	}
	if service.Current() != profile || !service.Saved() {
		t.Fatal("runtime profile differs from replaced local state")
	}
}
func TestLocalPrinterProfileOverridesFallbackAndSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := localstate.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	fallback := domain.PrinterSettings{PrinterName: "Fallback", PaperWidth: 42, Offsite: 8}
	service, err := NewPrinterSettings(store, fallback)
	if err != nil {
		t.Fatal(err)
	}
	profile := domain.PrinterSettings{PrinterName: "TM-U220IIB", PaperWidth: 48, Offsite: 0}
	if err := service.Save(profile); err != nil {
		t.Fatal(err)
	}
	service.Close()
	store.Close()
	store, err = localstate.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service, err = NewPrinterSettings(store, domain.PrinterSettings{PaperWidth: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if service.Current() != profile {
		t.Fatal("saved settings did not override environment fallback")
	}
}
func TestFailedSaveKeepsRuntimeProfile(t *testing.T) {
	fallback := domain.PrinterSettings{PrinterName: "Original", PaperWidth: 42, Offsite: 8}
	service, err := NewPrinterSettings(&settingsRepo{fail: true}, fallback)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if err := service.Save(domain.PrinterSettings{PrinterName: "New", PaperWidth: 48}); err == nil {
		t.Fatal("failed write ignored")
	}
	if service.Current() != fallback {
		t.Fatal("failed save changed active printer")
	}
}
func TestSaveDoesNotBlockCurrentSnapshotAndCloseRejectsNewWrites(t *testing.T) {
	repo := &settingsRepo{entered: make(chan struct{}), release: make(chan struct{})}
	original := domain.PrinterSettings{PrinterName: "Original", PaperWidth: 42, Offsite: 8}
	service, err := NewPrinterSettings(repo, original)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- service.Save(domain.PrinterSettings{PrinterName: "New", PaperWidth: 48}) }()
	<-repo.entered
	if service.Current() != original {
		t.Fatal("profile changed before disk commit")
	}
	close(repo.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	service.Close()
	if err := service.Save(original); err == nil {
		t.Fatal("write accepted after shutdown")
	}
}
func TestConcurrentPrinterSettingsSnapshots(t *testing.T) {
	service, err := NewPrinterSettings(&settingsRepo{}, domain.PrinterSettings{PrinterName: "A", PaperWidth: 42, Offsite: 8})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := service.Save(domain.PrinterSettings{PrinterName: "B", PaperWidth: 48, Offsite: 4}); err != nil {
				t.Error(err)
			}
			if err := service.Current().Validate(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}

func TestQueueValidationRejectsBeforePersistence(t *testing.T) {
	repo := &settingsRepo{}
	original := domain.PrinterSettings{PrinterName: "Old", PaperWidth: 42}
	service, err := NewPrinterSettings(repo, original, func(name string) error { return errors.New("OpenPrinterW: missing queue") })
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Save(domain.PrinterSettings{PrinterName: "Removed", PaperWidth: 42}); err == nil {
		t.Fatal("missing queue accepted")
	}
	if service.Current() != original || service.Saved() || repo.writes != 0 {
		t.Fatal("validation failure replaced previous profile")
	}
}

func TestExactQueueNameSurvivesSaveAndRestart(t *testing.T) {
	store, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	name := "  Kasir 日本語 🖨  "
	validated := ""
	service, err := NewPrinterSettings(store, domain.PrinterSettings{PaperWidth: 42}, func(n string) error { validated = n; return nil })
	if err != nil {
		t.Fatal(err)
	}
	profile := domain.PrinterSettings{PrinterName: name, PaperWidth: 42}
	if err := service.Save(profile); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPrinterSettings(store, domain.PrinterSettings{})
	if err != nil {
		t.Fatal(err)
	}
	if validated != name || reloaded.Current().PrinterName != name {
		t.Fatal("queue name normalized")
	}
}

func TestInitialUnconfiguredPrinterCanStartButCannotBeSaved(t *testing.T) {
	service, err := NewPrinterSettings(&settingsRepo{}, domain.PrinterSettings{PaperWidth: 42, Offsite: 8})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Save(service.Current()); err == nil {
		t.Fatal("empty selection persisted")
	}
}
