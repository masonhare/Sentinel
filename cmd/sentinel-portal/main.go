// sentinel-portal serves accounts and workspace data without opening a capture adapter.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/domaincert"
	"strconv"
	"strings"
	"syscall"
	"time"

	"project-sentinel/internal/config"
	"project-sentinel/internal/explain"
	"project-sentinel/internal/health"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/portal"
	"project-sentinel/internal/store"
)

type ready struct{}

func (ready) Health(context.Context) health.Report {
	return health.Report{Service: "Sentinel portal", Ready: true, Message: "Portal available; collector status is shown separately", Checked: time.Now().UTC()}
}

func workspaceBackend(dir, ws string) (portal.Backend, error) {
	// IDs are server-generated, but reject separators before constructing any path.
	if strings.ContainsAny(ws, "/\\.") || ws == "" {
		return portal.Backend{}, errors.New("invalid workspace")
	}
	path := filepath.Join(dir, ws+".db")
	ctx := context.Background()
	obs, e := store.OpenSQLiteObservationStore(ctx, path)
	if e != nil {
		return portal.Backend{}, e
	}
	base, e := store.OpenSQLiteBaselineStore(ctx, path)
	if e != nil {
		cleanup.Close(obs)
		return portal.Backend{}, e
	}
	changes, e := store.OpenSQLiteChangeStore(ctx, path)
	if e != nil {
		cleanup.Close(obs)
		cleanup.Close(base)
		return portal.Backend{}, e
	}
	return portal.Backend{Changes: changes, Close: func() error { return errors.Join(obs.Close(), base.Close(), changes.Close()) }}, nil
}

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "Sentinel portal:", e)
		os.Exit(1)
	}
}
func run() error {
	address := flag.String("listen", "127.0.0.1:8080", "portal listen address; HTTPS required beyond loopback")
	lanAddress := flag.String("lan-listen", "", "optional additional private LAN HTTPS listener sharing the same portal and database")
	portalHostname := flag.String("portal-hostname", "", "browser-trusted DuckDNS hostname for this private LAN portal")
	probeAddress := flag.String("lan-probe-listen", "", "optional temporary private-LAN HTTP connectivity check; serves no portal data or accounts")
	dir := flag.String("data-dir", ".sentinel-portal", "new dedicated portal data directory; never automatically imports sentinel.db")
	senderDir := flag.String("email-sender-dir", ".sentinel/email", "operator-owned Sentinel sender credential directory")
	static := flag.String("static-dir", "frontend/dist", "built website directory")
	cert := flag.String("tls-cert", "", "TLS certificate for LAN access")
	key := flag.String("tls-key", "", "TLS private key for LAN access")
	desktopCredential := flag.String("desktop-credential-file", "", "launcher-managed local collector pairing file")
	desktopMode := flag.String("desktop-mode", "live", "launcher collection mode: live or demo")
	demoAccounts := flag.Bool("demo-accounts", false, "initialize dedicated demo accounts; only valid with desktop-mode demo")
	recoverEmail := flag.String("recover-account", "", "offline operator recovery; read new password from SENTINEL_RECOVERY_PASSWORD and revoke sessions")
	disableEmail := flag.String("disable-account", "", "offline operator action to disable an account")
	importDatabase := flag.String("import-database", "", "offline explicit snapshot import; source remains unchanged")
	importWorkspace := flag.String("workspace", "", "existing empty workspace ID for explicit import")
	importOwner := flag.String("owner-email", "", "owner email for explicit import verification")
	flag.Parse()
	if *desktopMode != "live" && *desktopMode != "demo" {
		return errors.New("desktop-mode must be live or demo")
	}
	_, portText, addressError := net.SplitHostPort(*address)
	if addressError != nil {
		return fmt.Errorf("invalid portal listen address: %w", addressError)
	}
	portalPort, addressError := strconv.Atoi(portText)
	if addressError != nil {
		return fmt.Errorf("invalid portal listen port: %w", addressError)
	}
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	if e := os.MkdirAll(*dir, 0700); e != nil {
		return e
	}
	lockPath := filepath.Join(*dir, "portal.lock")
	lock, e := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return errors.New("portal data directory is locked; stop its portal before running another server, recovery or import. After an abnormal termination, confirm it is stopped before removing portal.lock")
	}
	_, e = fmt.Fprintf(lock, "%d\n", os.Getpid())
	cleanup.Close(lock)
	if e != nil {
		cleanup.Remove(lockPath)
		return e
	}
	defer cleanup.Remove(lockPath)
	s, e := portal.Open(filepath.Join(*dir, "portal.db"))
	if e != nil {
		return e
	}
	defer cleanup.Close(s)
	if *demoAccounts {
		if *desktopMode != "demo" {
			return errors.New("demo-accounts requires desktop-mode demo")
		}
		if e := s.SeedDemoAccounts(context.Background(), *dir, *desktopCredential); e != nil {
			return e
		}
	}
	if *disableEmail != "" {
		return s.Disable(context.Background(), *disableEmail)
	}
	if *importDatabase != "" {
		return s.ImportSnapshot(context.Background(), *importDatabase, *dir, *importWorkspace, *importOwner)
	}
	if *recoverEmail != "" {
		return s.Recover(context.Background(), *recoverEmail, os.Getenv("SENTINEL_RECOVERY_PASSWORD"))
	}
	host, _, e := net.SplitHostPort(*address)
	if e != nil {
		return e
	}
	ip := net.ParseIP(host)
	loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
	if !loopback && (*cert == "" || *key == "") {
		return errors.New("LAN access requires --tls-cert and --tls-key")
	}
	if (*cert == "") != (*key == "") {
		return errors.New("supply both TLS certificate and key")
	}
	if *lanAddress != "" {
		lanHost, _, err := net.SplitHostPort(*lanAddress)
		lanIP := net.ParseIP(lanHost)
		if !loopback || err != nil || lanIP == nil || !lanIP.IsPrivate() || *cert == "" {
			return errors.New("--lan-listen requires a private LAN IP, a loopback primary listener, and TLS certificate/key")
		}
	}
	if *portalHostname != "" && (*lanAddress == "" || !domaincert.ValidHostname(*portalHostname)) {
		return errors.New("portal-hostname requires a private LAN HTTPS listener and registered DuckDNS hostname")
	}
	if *probeAddress != "" {
		host, _, err := net.SplitHostPort(*probeAddress)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsPrivate() {
			return errors.New("LAN connectivity probe requires a private LAN IP")
		}
	}
	if *cert != "" {
		if _, err := tls.LoadX509KeyPair(*cert, *key); err != nil {
			return err
		}
	}
	setupPath := filepath.Join(*dir, "registration-key.txt")
	setup, e := os.ReadFile(setupPath)
	if errors.Is(e, os.ErrNotExist) {
		setup = []byte(rand.Text())
		f, err := os.OpenFile(setupPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(setup)
		closeErr := f.Close()
		if err = errors.Join(err, closeErr); err != nil {
			return err
		}
	} else if e != nil {
		return e
	}
	if len(strings.TrimSpace(string(setup))) < 20 {
		return errors.New("invalid registration key file")
	}
	files := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "method not allowed", 405)
			return
		}
		p := filepath.Join(*static, filepath.Clean("/"+r.URL.Path))
		if fi, e := os.Stat(p); e == nil && !fi.IsDir() {
			http.ServeFile(w, r, p)
			return
		}
		http.ServeFile(w, r, filepath.Join(*static, "index.html"))
	})
	var p *portal.Server
	p = portal.New(s, strings.TrimSpace(string(setup)), func(ws string) (portal.Backend, error) {
		b, e := workspaceBackend(*dir, ws)
		if e != nil {
			return b, e
		}
		// Only this workspace's managed stores are supplied to network handlers.
		obs, e := store.OpenSQLiteObservationStore(context.Background(), filepath.Join(*dir, ws+".db"))
		if e != nil {
			cleanup.Report(b.Close())
			return portal.Backend{}, e
		}
		base, e := store.OpenSQLiteBaselineStore(context.Background(), filepath.Join(*dir, ws+".db"))
		if e != nil {
			cleanup.Close(obs)
			cleanup.Report(b.Close())
			return portal.Backend{}, e
		}
		closeBase := b.Close
		b.Close = func() error { return errors.Join(obs.Close(), base.Close(), closeBase()) }
		identities, e := learning.New(context.Background(), filepath.Join(*dir, ws+".db"), obs, base)
		if e != nil {
			cleanup.Report(b.Close())
			return portal.Backend{}, e
		}
		closeStores := b.Close
		b.Close = func() error { return errors.Join(identities.Close(), closeStores()) }
		api, e := httpapi.New(8080, 30*time.Second, nil)
		if e != nil {
			cleanup.Report(b.Close())
			return portal.Backend{}, e
		}
		reader := portal.Reader{Source: b.Changes, Store: s, Workspace: ws}
		reportReader := reader
		reportReader.IncludeHistory = true
		cfg := config.Config{ServiceName: "sentinel-portal", Environment: "portal", Port: portalPort, Timeout: 30 * time.Second, CollectorSource: config.SourceNone, DatabasePath: filepath.Join(*dir, ws+".db")}
		api.RegisterHealth(ready{}, "portal")
		api.RegisterRuntime(cfg)
		api.RegisterChanges(reader)
		api.RegisterDevices(obs, reader, identities)
		api.RegisterBaselines(base)
		api.RegisterObservations(obs)
		api.RegisterOverview(obs, base, reader)
		api.RegisterReports(obs, base, reportReader, identities)
		api.RegisterLearning(nil, "")
		// AI provider settings are explicit and remain server-side; local fallback works without a key.
		llm := config.LoadFromEnv()
		engine, e := explain.New(explain.Config{APIKey: llm.LLMAPIKey, Endpoint: llm.LLMEndpoint, Model: llm.LLMModel, Timeout: 10 * time.Second})
		if e != nil {
			cleanup.Report(b.Close())
			return portal.Backend{}, e
		}
		api.RegisterExplanations(reader, base, engine)
		api.Router.HandleFunc("GET /api/health/diagnostics", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "Detailed diagnostics are not available for this collector; see workspace service status", 503)
		})
		api.RegisterDigest(nil)
		b.Handler = api.Handler()
		replica, e := sql.Open("sqlite", filepath.Join(*dir, ws+".db"))
		if e != nil {
			cleanup.Report(b.Close())
			return portal.Backend{}, e
		}
		replica.SetMaxOpenConns(1)
		if _, e = replica.Exec(`PRAGMA busy_timeout=10000`); e != nil {
			cleanup.Close(replica)
			cleanup.Report(b.Close())
			return portal.Backend{}, e
		}
		b.Replica = replica
		b.Reload = identities.ReloadStoredState
		b.SetDemo = api.SetSimulation
		closePrevious := b.Close
		b.Close = func() error { return errors.Join(replica.Close(), closePrevious()) }
		return b, nil
	}, files)
	defer cleanup.Close(p)
	p.DesktopCredentialFile = *desktopCredential
	p.DesktopMode = *desktopMode
	p.DemoAccounts = *demoAccounts
	if *lanAddress != "" {
		p.PublicURL = "https://" + *lanAddress
		if *portalHostname != "" {
			_, port, _ := net.SplitHostPort(*lanAddress)
			p.PublicURL = "https://" + net.JoinHostPort(*portalHostname, port)
		}
	} else if !loopback && *cert != "" {
		p.PublicURL = "https://" + *address
	}
	server := &http.Server{Addr: *address, Handler: p, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	emails, e := portal.OpenEmailService(p, filepath.Join(*dir, "email-encryption.key"))
	if e != nil {
		return fmt.Errorf("email service: %w", e)
	}
	if e = emails.ConfigureManagedSender(*senderDir, ".sentinel-portal", ".sentinel/demo/portal", *dir); e != nil {
		return fmt.Errorf("service sender: %w", e)
	}
	if !emails.SenderReady() {
		fmt.Println("Sentinel email sender needs operator setup; workspace preferences remain available.")
	}
	p.Email = emails
	if *desktopCredential != "" && !*demoAccounts {
		if e = p.ConsolidateDesktopWorkspaces(context.Background()); e != nil {
			return fmt.Errorf("desktop workspace: %w", e)
		}
	}
	emailDone := make(chan struct{})
	go func() { defer close(emailDone); emails.Run(ctx) }()
	defer func() { stop(); <-emailDone }()
	var lan *http.Server
	if *lanAddress != "" {
		lan = &http.Server{Addr: *lanAddress, Handler: p, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second, TLSConfig: portal.ReloadingTLSConfig(*cert, *key)}
	}
	scheme := "http"
	if *cert != "" && lan == nil {
		scheme = "https"
	}
	fmt.Printf("Sentinel account portal: %s://%s\nNo capture started. Local operator registration key: %s\n", scheme, *address, setupPath)
	if lan != nil {
		fmt.Printf("Same portal over LAN HTTPS: https://%s\n", *lanAddress)
	}
	var probes []*http.Server
	if *probeAddress != "" {
		probes = append(probes, &http.Server{Addr: *probeAddress, Handler: connectivityProbe(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second})
		fmt.Printf("Temporary connectivity check only: http://%s/healthz\n", *probeAddress)
	}
	return servePortal(ctx, server, lan, *cert, *key, probes...)
}

func connectivityProbe() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if r.URL.Path != "/healthz" || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := fmt.Fprintln(w, "Sentinel LAN reachable. This is only a connectivity check; no sign-in or network data is served here."); err != nil {
			return
		}
	})
}

func servePortal(ctx context.Context, primary, lan *http.Server, cert, key string, probes ...*http.Server) error {
	servers := []*http.Server{primary}
	if lan != nil {
		servers = append(servers, lan)
	}
	servers = append(servers, probes...)
	results := make(chan error, len(servers))
	for i, s := range servers {
		go func(i int, s *http.Server) {
			if cert != "" && ((s == primary && lan == nil) || s == lan) {
				results <- s.ListenAndServeTLS(cert, key)
			} else {
				results <- s.ListenAndServe()
			}
		}(i, s)
	}
	remaining := len(servers)
	var result error
	select {
	case <-ctx.Done():
	case result = <-results:
		remaining--
	}
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range servers {
		if err := s.Shutdown(stop); err != nil {
			_ = s.Close()
			result = errors.Join(result, err)
		}
	}
	for ; remaining > 0; remaining-- {
		err := <-results
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			result = errors.Join(result, err)
		}
	}
	if errors.Is(result, http.ErrServerClosed) {
		return nil
	}
	return result
}
