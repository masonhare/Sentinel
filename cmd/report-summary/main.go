// report-summary exports the running Sentinel service's stored audit data.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"project-sentinel/internal/report"
	"strings"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "report-summary failed:", err)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("report-summary", flag.ContinueOnError)
	flags.SetOutput(stderr)
	endpoint := flags.String("url", "http://localhost:8080", "running Sentinel base URL (uses its current SQLite or memory stores)")
	start := flags.String("start", "", "inclusive RFC3339 start; omit both dates for last 24 hours")
	end := flags.String("end", "", "exclusive RFC3339 end")
	format := flags.String("format", "markdown", "markdown, json or html")
	output := flags.String("out", "", "new output file; omit for stdout; existing files are never overwritten")
	timeout := flags.Duration("timeout", 30*time.Second, "HTTP request timeout")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if *format != "json" && *format != "markdown" && *format != "html" {
		return errors.New("-format must be json, markdown or html")
	}
	if *timeout <= 0 {
		return errors.New("-timeout must be positive")
	}
	base, err := url.Parse(*endpoint)
	if err != nil || base == nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return errors.New("-url must be an HTTP(S) base URL without credentials, query or fragment")
	}
	query := url.Values{}
	if *start != "" || *end != "" {
		a, err := time.Parse(time.RFC3339Nano, *start)
		if err != nil {
			return errors.New("-start and -end must both be RFC3339 timestamps with timezone")
		}
		b, err := time.Parse(time.RFC3339Nano, *end)
		if err != nil {
			return errors.New("-start and -end must both be RFC3339 timestamps with timezone")
		}
		if err = report.ValidatePeriod(a, b); err != nil {
			return err
		}
		query.Set("start", a.UTC().Format(time.RFC3339Nano))
		query.Set("end", b.UTC().Format(time.RFC3339Nano))
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/api/reports/summary"
	base.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return err
	}
	if token := os.Getenv("SENTINEL_AUTH_TOKEN"); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{Timeout: *timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("request summary (start Sentinel with start.cmd first): %w", err)
	}
	defer response.Body.Close()
	const maxBody = 64 << 20
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return err
	}
	if len(body) > maxBody {
		return errors.New("report exceeds 64 MiB export limit; select a shorter period")
	}
	if response.StatusCode != 200 {
		var result struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &result)
		if result.Error == "" {
			result.Error = http.StatusText(response.StatusCode)
		}
		return fmt.Errorf("summary API returned %d: %s", response.StatusCode, result.Error)
	}
	var summary report.Summary
	if err = json.Unmarshal(body, &summary); err != nil {
		return fmt.Errorf("invalid summary response: %w", err)
	}
	if summary.SchemaVersion != 1 {
		return errors.New("unsupported summary schema version")
	}
	var buffer bytes.Buffer
	if *format == "html" {
		err = summary.HTML(&buffer)
	} else if *format == "markdown" {
		err = summary.Markdown(&buffer)
	} else {
		encoder := json.NewEncoder(&buffer)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(summary)
	}
	if err != nil {
		return err
	}
	if *output == "" {
		_, err = stdout.Write(buffer.Bytes())
		return err
	}
	file, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create report (choose a new filename): %w", err)
	}
	_, writeErr := file.Write(buffer.Bytes())
	closeErr := file.Close()
	return errors.Join(writeErr, closeErr)
}
