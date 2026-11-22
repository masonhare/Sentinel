// sentinel-collector runs local analysis and outbound synchronization, without a website.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"project-sentinel/internal/cleanup"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/demo"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/portal"
	"project-sentinel/internal/portalsync"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Collector:", err)
		os.Exit(1)
	}
}
func run() error {
	endpoint := flag.String("portal", "http://127.0.0.1:8083", "shared portal origin")
	credential := flag.String("credential-file", "", "file containing the workspace collector credential")
	credentialStdin := flag.Bool("credential-stdin", false, "read the collector credential from stdin instead of a file")
	guest := flag.Bool("guest", false, "serve this computer's standalone network workspace without account or synchronization")
	guestStatic := flag.String("guest-static", "", "bundled frontend for the local guest workspace")
	guestReady := flag.String("guest-ready-file", "", "write the private local guest API address here")
	guestViewOnly := flag.Bool("guest-view-only", false, "open saved guest history without packet capture")
	backupExport := flag.String("export-backup", "", "export stopped local collection to a portable backup")
	backupImport := flag.String("import-backup", "", "restore a portable backup into a stopped guest collection")
	backupInspect := flag.String("inspect-backup", "", "validate a portable backup and print its manifest")
	backupMode := flag.String("backup-mode", "live", "live or demo backup metadata")
	caFile := flag.String("ca-file", "", "optional trusted private CA PEM file; certificate and hostname verification remain enabled")
	database := flag.String("database", "", "dedicated local source database; defaults separately for simulation and live capture")
	simulated := flag.Bool("demo-seed", false, "progressive synthetic input through real learning and detector")
	pcap := flag.String("pcap", "", "existing growing PCAP; capture readiness is unverified without a managed capture process")
	iface := flag.String("interface", "", "dumpcap capture interface (from dumpcap -D)")
	dumpcap := flag.String("dumpcap", "dumpcap", "installed Wireshark dumpcap executable")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	if *backupExport != "" || *backupImport != "" || *backupInspect != "" {
		return backupCLI(*database, *backupExport, *backupImport, *backupInspect, *backupMode)
	}
	if (*credential == "") == !*credentialStdin {
		return errors.New("choose exactly one of --credential-file or --credential-stdin")
	}
	if *database == "" {
		if *simulated {
			*database = ".sentinel/demo/collector.db"
		} else {
			*database = ".sentinel/live/collector.db"
		}
	}
	if *guestViewOnly && !*guest {
		return errors.New("guest-view-only requires guest mode")
	}
	if !(*guest && *guestViewOnly) && ((*simulated && (*pcap != "" || *iface != "")) || (*pcap != "" && *iface != "") || (!*simulated && *pcap == "" && *iface == "")) {
		return errors.New("choose exactly one of --demo-seed, --pcap, or --interface")
	}
	var key []byte
	var err error
	if *credentialStdin {
		key, err = io.ReadAll(io.LimitReader(os.Stdin, 257))
	} else {
		key, err = os.ReadFile(*credential)
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(key))) < 20 || len(key) > 256 {
		return errors.New("invalid collector credential")
	}
	if err = os.MkdirAll(filepath.Dir(*database), 0700); err != nil {
		return err
	}
	lockPath := *database + ".collector.lock"
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("collector database is in use; do not run two collectors against one source")
	}
	if _, err = fmt.Fprintf(lock, "%d\n", os.Getpid()); err != nil {
		cleanup.Close(lock)
		cleanup.Remove(lockPath)
		return fmt.Errorf("write collector lock: %w", err)
	}
	if err = lock.Close(); err != nil {
		cleanup.Remove(lockPath)
		return fmt.Errorf("close collector lock: %w", err)
	}
	defer cleanup.Remove(lockPath)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var captureDone <-chan error
	var captureAlive atomic.Bool
	if *iface != "" {
		captureDirectory := filepath.Join(filepath.Dir(*database), "captures")
		if err := os.MkdirAll(captureDirectory, 0700); err != nil {
			return err
		}
		path := filepath.Join(captureDirectory, filepath.Base(*database)+".capture-"+rand.Text()+".pcap")
		*pcap = path
		binary := *dumpcap
		if binary == "dumpcap" {
			if _, e := exec.LookPath(binary); e != nil {
				fallback := filepath.Join(os.Getenv("ProgramFiles"), "Wireshark", "dumpcap.exe")
				if _, e = os.Stat(fallback); e == nil {
					binary = fallback
				}
			}
		}
		capture := exec.CommandContext(ctx, binary, "-i", *iface, "-F", "pcap", "-p", "-s", "65535", "-w", path)
		capture.Stderr = os.Stderr
		if err = capture.Start(); err != nil {
			return fmt.Errorf("start installed dumpcap: %w", err)
		}
		captureAlive.Store(true)
		done := make(chan error, 1)
		captureDone = done
		go func() { err := capture.Wait(); captureAlive.Store(false); done <- err }()
		for {
			if fi, e := os.Stat(path); e == nil && fi.Size() >= 24 {
				break
			}
			select {
			case err := <-captureDone:
				return fmt.Errorf("capture stopped before its PCAP header was ready: %v", err)
			case <-ctx.Done():
				return errors.New("capture stopped before its PCAP header was ready")
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	cfg := config.Config{ServiceName: "sentinel-collector", Environment: "collector", Port: 8080, Timeout: 30 * time.Second, DatabasePath: *database, CollectorSource: config.SourceNone, AnalysisInterval: time.Second, StreamFlushInterval: time.Second, RetentionDays: 30}
	var source *demo.Source
	var options []app.Option
	if *guestViewOnly {
		// Initialize saved learning state without a packet source or analysis loop.
		cfg.PCAPStream = true
		cfg.CaptureToken = rand.Text()
	}
	if *simulated {
		cfg.DemoMode = true
		cfg.Environment = "simulation"
		if !*guestViewOnly {
			source = &demo.Source{}
			options = append(options, app.WithCollector(source))
		}
	} else if !*guestViewOnly {
		cfg.CollectorSource = config.SourcePCAP
		cfg.PCAPPath = *pcap
		cfg.PCAPStream = true
		cfg.CaptureToken = rand.Text()
		cfg.CaptureSupervisor = *iface != ""
	}
	a, err := app.New(cfg, options...)
	if err != nil {
		return err
	}
	defer cleanup.Close(a)
	if *iface != "" {
		watchDone := make(chan struct{})
		go func() {
			defer close(watchDone)
			select {
			case <-ctx.Done():
			case captureErr := <-captureDone:
				if ctx.Err() != nil {
					return
				}
				if captureErr != nil {
					log.Printf("Capture process ended: %v", captureErr)
				}
				if supervisor := a.Supervisor(); supervisor != nil {
					supervisor.Pause()
				}
				fmt.Fprintln(os.Stderr, "Capture inactive: managed dumpcap stopped. Collector remains connected for saved metadata; restart it to resume capture.")
			}
		}()
		defer func() { cancel(); <-watchDone }()
	}
	if a.Learning() == nil {
		return errors.New("collector learning service unavailable")
	}
	if source != nil {
		source.Learning = a.Learning()
		source.Baselines = a.BaselineStore()
	}
	if err = a.Run(ctx, os.Stdout); err != nil {
		return err
	}
	var analysis <-chan error
	if *guestViewOnly {
		idle := make(chan error, 1)
		idle <- nil
		analysis = idle
	} else {
		analysis, err = a.StartScheduledAnalysis(ctx, time.Second, os.Stdout)
		if err != nil {
			return err
		}
	}
	analysisStopped := false
	defer func() {
		cancel()
		if !analysisStopped {
			if analysisErr := <-analysis; analysisErr != nil && !errors.Is(analysisErr, context.Canceled) {
				log.Printf("Analysis stopped: %v", analysisErr)
			}
		}
	}()
	retentionDone := make(chan struct{})
	go func() { defer close(retentionDone); a.RunRetention(ctx, os.Stdout) }()
	defer func() { cancel(); <-retentionDone }()
	discoveryDone := make(chan struct{})
	go func() {
		defer close(discoveryDone)
		if *guestViewOnly {
			return
		}
		if source != nil {
			discovery.RunWithInputs(ctx, a.ObservationStore(), a.Learning(), source.DiscoveryInputs())
		} else {
			discovery.Run(ctx, a.ObservationStore(), a.Learning())
		}
	}()
	defer func() { cancel(); <-discoveryDone }()
	api, err := httpapi.New(8080, 30*time.Second, nil)
	if err != nil {
		return err
	}
	api.RegisterLearning(a.Learning(), "")
	api.RegisterNetworkReset(a.ResetNetwork, true)
	api.RegisterRuntime(cfg)
	if *guest {
		return serveGuest(ctx, a, cfg, api, strings.TrimSpace(string(key)), *guestStatic, *guestReady)
	}
	sender, err := portalsync.Open(*database, *endpoint, string(key))
	if err != nil {
		return err
	}
	defer cleanup.Close(sender)
	if *caFile != "" {
		if err = sender.TrustCA(*caFile); err != nil {
			return err
		}
	}
	sender.Snapshot = func(c context.Context) (portal.SyncBatch, error) {
		state, e := a.Learning().Status(c, time.Now())
		if e != nil {
			return portal.SyncBatch{}, e
		}
		raw, e := json.Marshal(state)
		if e != nil {
			return portal.SyncBatch{}, e
		}
		discovered, _ := json.Marshal(a.Learning().DiscoveryReport())
		healthy := state.CaptureHealthy
		reason := ""
		if *iface != "" && !captureAlive.Load() {
			healthy = false
			reason = "Managed dumpcap process stopped"
		}
		diagnostics, e := a.Diagnostics(c)
		if e != nil {
			return portal.SyncBatch{}, e
		}
		// Dispatcher destinations and errors are not required for collector telemetry.
		// Notification configuration belongs to the portal, not this source process.
		diagnostics.Dispatcher.TargetURL = ""
		diagnostics.Dispatcher.LastError = ""
		request := httptest.NewRequest("GET", "http://collector.local/api/runtime", nil).WithContext(c)
		recorder := httptest.NewRecorder()
		api.Handler().ServeHTTP(recorder, request)
		return portal.SyncBatch{Diagnostics: &diagnostics, Runtime: recorder.Body.Bytes(), CaptureReason: reason, Learning: raw, Discovery: discovered, CaptureHealthy: healthy, Demo: *simulated, Reset: a.Learning().ResetAfter().UTC().Format(time.RFC3339Nano)}, nil
	}
	sender.Execute = func(c context.Context, command portal.Control) portal.ControlResult {
		allowed := map[string]bool{"start": true, "review": true, "approve": true, "cancel": true, "label": true, "link": true, "drift-approve": true, "drift-dismiss": true, "discovery-settings": true}
		allowed["network-reset"] = true
		if !allowed[command.Action] || time.Now().After(command.Expires) {
			return portal.ControlResult{Code: 409, Body: json.RawMessage(`{"error":"command expired or forbidden"}`)}
		}
		path := "/api/live/learning/" + command.Action
		if command.Action == "network-reset" {
			path = "/api/network/reset"
		}
		request := httptest.NewRequest("POST", "http://localhost:8080"+path, bytes.NewReader(command.Body))
		request.RemoteAddr = "127.0.0.1:1234"
		if command.Action == "network-reset" {
			request.Header.Set("X-Sentinel-Reset", "network")
		}
		request.Header.Set("Content-Type", "application/json")
		deadline, finish := context.WithDeadline(c, command.Expires)
		defer finish()
		request = request.WithContext(deadline)
		recorder := httptest.NewRecorder()
		api.Handler().ServeHTTP(recorder, request)
		return portal.ControlResult{Code: recorder.Code, Body: recorder.Body.Bytes()}
	}
	if err = sender.PrepareDesktopMode(ctx); err != nil {
		return err
	}
	fmt.Printf("Collector running independently of browser sign-in. Portal: %s\nLocal source: %s\n", *endpoint, *database)
	var lastError string
	delay := time.Second
	lastMetrics := time.Now()
	for {
		err = sender.Once(ctx)
		if err != nil {
			message := err.Error()
			if message != lastError {
				fmt.Fprintln(os.Stderr, message)
				lastError = message
			}
			if delay < 8*time.Second {
				delay *= 2
			}
		} else {
			if lastError != "" {
				fmt.Println("Portal synchronization resumed.")
				lastError = ""
			}
			delay = time.Second
		}
		if time.Since(lastMetrics) >= 15*time.Second {
			encoded, _ := json.Marshal(sender.Metrics)
			if _, err := fmt.Fprintf(os.Stdout, "synchronization metrics: %s\n", encoded); err != nil {
				log.Printf("Synchronization metrics output failed: %v", err)
			}
			lastMetrics = time.Now()
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			if captureDone != nil {
				select {
				case e := <-captureDone:
					if e != nil && !strings.Contains(e.Error(), "killed") {
						return e
					}
				default:
				}
			}
			return nil
		case err = <-analysis:
			analysisStopped = true
			timer.Stop()
			return err
		case <-timer.C:
		}
	}
}
