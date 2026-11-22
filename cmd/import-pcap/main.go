package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"project-sentinel/internal/cleanup"
	"strings"
	"syscall"
	"time"

	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

type stringList []string

func (s *stringList) String() string {
	return strings.Join(*s, ",")
}

func (s *stringList) Set(val string) error {
	for _, item := range strings.Split(val, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			*s = append(*s, item)
		}
	}
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "import-pcap failed: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("import-pcap", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		filePath string
		dbPath   string
		subnets  stringList
		ipMaps   stringList
		macMaps  stringList
	)

	fs.StringVar(&filePath, "file", "", "path to classic PCAP file to import (required)")
	fs.StringVar(&dbPath, "db", os.Getenv("SENTINEL_DATABASE_PATH"), "path to SQLite database (defaults to SENTINEL_DATABASE_PATH)")
	fs.Var(&subnets, "subnet", "local subnet CIDR (can be comma-separated or repeated, e.g. 192.168.1.0/24)")
	fs.Var(&ipMaps, "ip-map", "IP-to-device mapping as IP=DEVICE_ID (can be comma-separated or repeated)")
	fs.Var(&macMaps, "mac-map", "MAC-to-device mapping as MAC=DEVICE_ID (can be comma-separated or repeated)")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if strings.TrimSpace(filePath) == "" {
		fs.Usage()
		return errors.New("flag -file is required")
	}

	mapper := collect.NewDeviceMapper()
	for _, subnet := range subnets {
		if _, _, err := net.ParseCIDR(subnet); err != nil {
			return fmt.Errorf("invalid subnet CIDR %q: %w", subnet, err)
		}
		if err := mapper.AddLocalSubnet(subnet); err != nil {
			return fmt.Errorf("add subnet %q: %w", subnet, err)
		}
	}

	for _, entry := range ipMaps {
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return fmt.Errorf("invalid IP mapping %q: expected format IP=DEVICE_ID", entry)
		}
		ip := strings.TrimSpace(parts[0])
		if net.ParseIP(ip) == nil {
			return fmt.Errorf("invalid IP in mapping %q: %q is not a valid IP address", entry, ip)
		}
		mapper.MapIP(ip, strings.TrimSpace(parts[1]))
	}

	for _, entry := range macMaps {
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return fmt.Errorf("invalid MAC mapping %q: expected format MAC=DEVICE_ID", entry)
		}
		mac := strings.TrimSpace(parts[0])
		if _, err := net.ParseMAC(mac); err != nil {
			return fmt.Errorf("invalid MAC in mapping %q: %w", entry, err)
		}
		mapper.MapMAC(mac, strings.TrimSpace(parts[1]))
	}

	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open pcap file: %w", err)
	}
	defer cleanup.Close(file)

	collector := collect.NewPacketCollectorFromReader(file, collect.WithDeviceMapper(mapper))

	observations, err := collector.Collect(ctx)
	if err != nil {
		if errors.Is(err, collect.ErrNoObservations) {
			_, writeErr := fmt.Fprintln(stdout, "no observations collected")
			return writeErr
		}
		return fmt.Errorf("collect observations: %w", err)
	}

	var obsStore core.ObservationStore
	var closer io.Closer
	dbPath = strings.TrimSpace(dbPath)
	isDurable := dbPath != ""

	if isDurable {
		sqliteStore, err := store.OpenSQLiteObservationStore(ctx, dbPath)
		if err != nil {
			return fmt.Errorf("open SQLite observation store at %q: %w", dbPath, err)
		}
		obsStore = sqliteStore
		closer = sqliteStore
	} else {
		obsStore = store.NewObservationMemoryStore()
	}

	if closer != nil {
		defer cleanup.Close(closer)
	}

	save := obsStore.SaveObservations
	if imports, ok := obsStore.(core.ImportObservationStore); ok {
		save = imports.SaveImportedObservations
	}
	if err := save(ctx, observations); err != nil {
		return fmt.Errorf("save observations: %w", err)
	}

	deviceSet := make(map[string]struct{})
	for _, obs := range observations {
		deviceSet[obs.DeviceID] = struct{}{}
	}

	var rendered strings.Builder
	if !isDurable {
		fmt.Fprintln(&rendered, "warning: no database path configured (SENTINEL_DATABASE_PATH); results are not durable")
		fmt.Fprintf(&rendered, "parsed %d observation(s) across %d device(s):\n", len(observations), len(deviceSet))
	} else {
		fmt.Fprintf(&rendered, "imported %d observation(s) across %d device(s) into database: %s\n", len(observations), len(deviceSet), dbPath)
	}

	for _, obs := range observations {
		fmt.Fprintf(&rendered, "  - [%s] -> %s (%s, %d bytes, %d conns, %s)\n",
			obs.DeviceID, obs.Destination, obs.Protocol, obs.Bytes, obs.Connections, obs.ObservedAt.Format(time.RFC3339))
	}

	_, err = io.WriteString(stdout, rendered.String())
	return err
}
