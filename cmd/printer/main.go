package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"other/go-printer-termal/application"
	"other/go-printer-termal/application/pairing"
	cfg "other/go-printer-termal/infrastructure/config"
	"other/go-printer-termal/infrastructure/localstate"
	"other/go-printer-termal/infrastructure/mqttclient"
	"other/go-printer-termal/infrastructure/pairingapi"
	"other/go-printer-termal/infrastructure/spooler"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/internal/desktop"
	"other/go-printer-termal/internal/monitor"
	"other/go-printer-termal/internal/ui"
)

func main() {
	if err := run(); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("Print Agent stopped", "error", err.Error())
		desktop.ReportError(err)
		os.Exit(1)
	}
}
func run() (runErr error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg.LoadDefaultEnv()
	options, configErr := cfg.LoadAgentConfig()
	version := options.AppVersion
	dataDir := flag.String("data-dir", options.DataDir, "Persistent identity and job data directory")
	deviceName := flag.String("device-name", options.DeviceName, "Display name for this device")
	dryRun := flag.Bool("dry-run", options.DryRun, "Render invoices without accessing a physical printer")
	headless := flag.Bool("headless", false, "Disable interactive dashboard and emit structured JSON logs")
	showIdentity := flag.Bool("show-device-id", false, "Print the persistent Device ID and exit")
	requestExit := flag.Bool("request-exit", false, "Request graceful shutdown of the existing Windows agent")
	flag.Parse()
	if *requestExit {
		return desktop.RequestExit(20 * time.Second)
	}
	var err error
	var window *desktop.Host
	if desktop.Supported() && !*showIdentity {
		var activated bool
		window, activated, err = desktop.Open(!*headless)
		if err != nil {
			return err
		}
		if activated {
			return nil
		}
		defer window.Close()
		go func(shutdownCtx context.Context) {
			select {
			case <-window.ExitRequested():
				stop()
			case <-shutdownCtx.Done():
			}
		}(ctx)
	}
	if configErr != nil {
		return configErr
	}
	store, err := localstate.Open(*dataDir)
	if err != nil {
		return fmt.Errorf("open agent state: %w", err)
	}
	defer store.Close()
	if *showIdentity {
		fmt.Println(store.DeviceID())
		return nil
	}
	if !*dryRun && !spooler.Supported() {
		return fmt.Errorf("physical printing requires Windows; use -dry-run on this platform")
	}
	catalog := spooler.NewCatalog()
	settings, err := cfg.LoadSettings()
	if err != nil {
		return err
	}
	printerSettings, err := application.NewPrinterSettings(store, domain.PrinterSettings{PrinterName: settings.PrinterName, PaperWidth: settings.PaperWidth, Offsite: settings.Offsite}, catalog.Validate)
	if err != nil {
		return fmt.Errorf("load printer settings: %w", err)
	}
	defer printerSettings.Close()
	printerStatus := spooler.NewStatusMonitor(printerSettings, *dryRun)
	printer := spooler.ManagedPrinter{Settings: printerSettings, DryRun: *dryRun, StatusSource: printerStatus}
	hostname, _ := os.Hostname()
	pairingStatus := "unavailable"
	var pairingBackend pairing.BrowserBackend
	if options.WebURL != "" {
		pairingBackend, err = pairingapi.New(options.WebURL, options.PrinterAgentAPIKey, nil)
		if err != nil {
			return err
		}
		pairingStatus = "checking"
	}
	interactive := !*headless && (window != nil || ui.Interactive(os.Stdin, os.Stdout))
	runtime := monitor.New(monitor.Info{
		DeviceName: *deviceName, DeviceID: store.DeviceID(), ClientID: "gmv-printer-" + store.DeviceID(), Version: version, Hostname: hostname,
		BrokerURL: options.BrokerURL, Topic: "gmv/printer/" + store.DeviceID() + "/print", LogPath: filepath.Join(*dataDir, "logs", "agent.log"),
		PrinterStatus: printer.Status(), PairingStatus: pairingStatus, DryRun: *dryRun, Legacy: options.AllowLegacy,
	}, len(store.Pending()), []string{options.Password, options.PrinterAgentAPIKey})
	pairingPoller := &pairing.BrowserPoller{DeviceID: store.DeviceID(), Backend: pairingBackend, Observer: runtime}
	runtime.SetPrinterSettings(printerSettings.Current(), printerSettings.Saved())
	logging := monitor.LogOptions{Directory: filepath.Join(*dataDir, "logs")}
	if !interactive {
		logging.Output = os.Stderr
	}
	logger, err := monitor.NewLogger(runtime, logging)
	if err != nil {
		return fmt.Errorf("initialize agent logs: %w", err)
	}
	originalOutput, originalFlags := log.Writer(), log.Flags()
	log.SetOutput(logger)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(originalOutput)
		log.SetFlags(originalFlags)
		if err := logger.Close(); runErr == nil {
			runErr = err
		}
	}()
	printer.Observer = runtime
	printerStatus.Observer = runtime
	processor := application.NewJobProcessor(store, printer, store.DeviceID(), options.AllowLegacy)
	processor.SetObserver(runtime)
	mqttAgent, err := mqttclient.New(mqttclient.Config{
		BrokerURL: options.BrokerURL, Username: options.Username, Password: options.Password,
		DeviceID: store.DeviceID(), DeviceName: *deviceName, AppVersion: version,
		HeartbeatInterval: options.HeartbeatInterval, RootCAs: options.RootCAs, PrinterStatus: printer.Status, PrinterChanges: printerStatus.Changes(), DryRun: *dryRun,
		Observer: runtime,
	}, store, processor.Accept)
	if err != nil {
		return err
	}
	log.Printf("Print Agent started | version=%s | device_name=%q | device_id=%s | dry_run=%t | printer_status=%s | pairing_status=%s", version, *deviceName, store.DeviceID(), *dryRun, printer.Status(), pairingStatus)
	log.Printf("Print subscription: gmv/printer/%s/print", store.DeviceID())
	mode := "Production"
	if *dryRun {
		mode = "Dry Run; no physical printing"
	}
	runtime.Log("info", "Print Agent started · "+mode)
	if options.AllowLegacy {
		runtime.Log("warn", "Legacy compatibility enabled")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	controls := &agentControls{catalog: catalog, mqtt: mqttAgent, pairing: pairingPoller, printerStatus: printerStatus, monitor: runtime, cancel: cancel, printerSettings: printerSettings, testPrint: func() domain.PrintOutcome { return processor.TestPrint(ctx) }}
	done := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		err := runServices(ctx, controls.Shutdown, processor.Run, mqttAgent.Run, pairingPoller.Run, printerStatus.Run)
		if err != nil {
			runtime.Log("error", fmt.Sprintf("Print Agent stopped: %v", err))
		}
		result <- err
		if window != nil {
			window.ServicesStopped()
		}
		close(done)
	}()
	if window != nil {
		go enforceShutdownDeadline(ctx, done, 15*time.Second, func() {
			// Do not close shared stores under a driver that is still writing.
			// Durable "processing" jobs recover as uncertain on the next launch.
			log.Print("Shutdown deadline exceeded; terminating blocked Windows driver/worker")
			window.Close()
			os.Exit(1)
		})
	}
	if interactive {
		uiCtx, stopUI := context.WithCancel(context.Background())
		defer stopUI()
		model := ui.New(uiCtx, runtime, controls, done)
		var uiErr error
		if window != nil {
			uiErr = ui.RunDesktop(model, window)
		} else {
			uiErr = ui.Run(model)
		}
		controls.Shutdown()
		<-done
		serviceErr := <-result
		if serviceErr != nil {
			return serviceErr
		}
		return uiErr
	}
	<-done
	return <-result
}

func enforceShutdownDeadline(ctx context.Context, done <-chan struct{}, timeout time.Duration, expire func()) {
	select {
	case <-done:
		return
	case <-ctx.Done():
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return
	case <-timer.C:
		expire()
	}
}

type agentControls struct {
	catalog         *spooler.Catalog
	testPrint       func() domain.PrintOutcome
	mqtt            interface{ Reconnect() }
	pairing         interface{ Refresh() }
	printerStatus   interface{ Refresh() }
	monitor         *monitor.Monitor
	cancel          context.CancelFunc
	once            sync.Once
	printerSettings *application.PrinterSettingsService
}

func (c *agentControls) TestPrint() domain.PrintOutcome {
	if c.testPrint == nil {
		return domain.PrintOutcome{Status: domain.JobFailed, Message: "Test print is unavailable"}
	}
	out := c.testPrint()
	if c.printerStatus != nil {
		c.printerStatus.Refresh()
	}
	return out
}

func (c *agentControls) Reconnect() {
	c.mqtt.Reconnect()
	if c.pairing != nil {
		c.pairing.Refresh()
	}
	if c.printerStatus != nil {
		c.printerStatus.Refresh()
	}
}
func (c *agentControls) DiscoverPrinters(ctx context.Context) ([]domain.DiscoveredPrinter, error) {
	printers, err := c.catalog.Discover(ctx)
	if err != nil {
		c.monitor.Log("error", fmt.Sprintf("Printer discovery failed | error=%q", err))
		return nil, err
	}
	c.monitor.Log("info", fmt.Sprintf("Printer discovery completed | total=%d", len(printers)))
	return printers, nil
}
func (c *agentControls) PrinterSettings() domain.PrinterSettings { return c.printerSettings.Current() }
func (c *agentControls) SavePrinterSettings(settings domain.PrinterSettings) error {
	if err := c.printerSettings.Save(settings); err != nil {
		if errors.Is(err, domain.ErrCommitUncertain) {
			c.monitor.SetPrinterSettings(c.printerSettings.Current(), true)
			if c.printerStatus != nil {
				c.printerStatus.Refresh()
			}
			c.monitor.Log("warn", "Printer settings applied; local save durability is unconfirmed. Verify after restart.")
			return err
		}
		c.monitor.Log("error", fmt.Sprintf("Printer selection rejected | printer_name=%q | error=%q | previous profile remains active", settings.PrinterName, err))
		return err
	}
	c.monitor.SetPrinterSettings(c.printerSettings.Current(), true)
	if c.printerStatus != nil {
		c.printerStatus.Refresh()
	}
	c.monitor.Log("info", fmt.Sprintf("Printer selected | printer_name=%q | new jobs use the updated profile", settings.PrinterName))
	return nil
}
func (c *agentControls) Shutdown() {
	c.once.Do(func() { c.monitor.Emit(domain.RuntimeEvent{Kind: domain.ServiceStopping}); c.cancel() })
}

// Service ownership remains outside the UI. Both workers finish before state/logs close.
func runServices(ctx context.Context, shutdown func(), runners ...func(context.Context) error) error {
	results := make(chan error, len(runners))
	for _, run := range runners {
		go func() { results <- run(ctx) }()
	}
	var first error
	select {
	case <-ctx.Done():
	case first = <-results:
		shutdown()
		for i := 1; i < len(runners); i++ {
			if err := <-results; first == nil {
				first = err
			}
		}
		return first
	}
	shutdown()
	for i := 0; i < len(runners); i++ {
		if err := <-results; first == nil {
			first = err
		}
	}
	return first
}
