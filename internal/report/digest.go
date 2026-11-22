package report

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	_ "modernc.org/sqlite"
	"net/http"
	"net/url"
	"project-sentinel/internal/cleanup"
	"sync"
	"time"
)

// DigestGenerator builds a report for an explicit time interval.
type DigestGenerator func(context.Context, time.Time, time.Time, time.Time) (Summary, error)

// DigestStatus describes the saved digest schedule and delivery state.
type DigestStatus struct {
	Enabled     bool      `json:"enabled"`
	NextDue     time.Time `json:"nextDue"`
	RetryAt     time.Time `json:"retryAt"`
	LastAttempt time.Time `json:"lastAttempt"`
	LastSent    time.Time `json:"lastSent"`
	Failures    int64     `json:"failures"`
	LastError   string    `json:"lastError,omitempty"`
}

// Digest manages persisted report-digest scheduling and delivery.
type Digest struct {
	db          *sql.DB
	key, target string
	interval    time.Duration
	generate    DigestGenerator
	client      *http.Client
	mu          sync.Mutex
}

// ValidateDigest checks a digest endpoint and scheduling interval.
func ValidateDigest(target string, interval time.Duration) error {
	if target == "" {
		return nil
	}
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("digest webhook must be an HTTP(S) URL without user credentials or fragment")
	}
	if interval < time.Minute || interval > MaxPeriod {
		return errors.New("digest interval must be between 1m and 366 days")
	}
	return nil
}

// NewDigest opens a durable digest scheduler with its report generator.
func NewDigest(ctx context.Context, path, target string, interval time.Duration, generate DigestGenerator, now time.Time) (*Digest, error) {
	if target == "" {
		return nil, nil
	}
	if err := ValidateDigest(target, interval); err != nil {
		return nil, err
	}
	if generate == nil {
		return nil, errors.New("digest report generator is required")
	}
	if path == "" {
		path = ":memory:"
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	d := &Digest{db: db, key: fmt.Sprintf("%x", sha256.Sum256([]byte(target+interval.String()))), target: target, interval: interval, generate: generate, client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	for _, q := range []string{`PRAGMA busy_timeout=5000`, `CREATE TABLE IF NOT EXISTS digest_schedule (id TEXT PRIMARY KEY, due INTEGER NOT NULL, retry INTEGER NOT NULL DEFAULT 0, lease INTEGER NOT NULL DEFAULT 0, attempted INTEGER NOT NULL DEFAULT 0, sent INTEGER NOT NULL DEFAULT 0, failures INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '')`} {
		if _, err = db.ExecContext(ctx, q); err != nil {
			cleanup.Close(db)
			return nil, err
		}
	}
	_, err = db.ExecContext(ctx, `INSERT OR IGNORE INTO digest_schedule(id,due) VALUES (?,?)`, d.key, now.Add(interval).UnixNano())
	if err != nil {
		cleanup.Close(db)
		return nil, err
	}
	return d, nil
}

// Close releases the receiver's owned resources.
func (d *Digest) Close() error {
	if d == nil {
		return nil
	}
	return d.db.Close()
}

// Status returns the current receiver state and measured progress.
func (d *Digest) Status(ctx context.Context) (DigestStatus, error) {
	if d == nil {
		return DigestStatus{}, nil
	}
	r := DigestStatus{Enabled: true}
	var due, retry, attempt, sent int64
	err := d.db.QueryRowContext(ctx, `SELECT due,retry,attempted,sent,failures,error FROM digest_schedule WHERE id=?`, d.key).Scan(&due, &retry, &attempt, &sent, &r.Failures, &r.LastError)
	convert := func(n int64) time.Time {
		if n == 0 {
			return time.Time{}
		}
		return time.Unix(0, n).UTC()
	}
	r.NextDue = convert(due)
	r.RetryAt = convert(retry)
	r.LastAttempt = convert(attempt)
	r.LastSent = convert(sent)
	return r, err
}

// Run processes scheduled work until the context ends.
func (d *Digest) Run(ctx context.Context) {
	if d == nil {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		_ = d.Tick(ctx, time.Now().UTC())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Tick leases one due report across processes sharing the database. Failed sends
// retry the same period; an Idempotency-Key permits receiver-side deduplication.
func (d *Digest) Tick(ctx context.Context, now time.Time) error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	status, err := d.Status(ctx)
	if err != nil {
		return err
	}
	if now.Before(status.NextDue) || now.Before(status.RetryAt) {
		return nil
	}
	result, err := d.db.ExecContext(ctx, `UPDATE digest_schedule SET lease=?,attempted=? WHERE id=? AND due=? AND retry<=? AND lease<=?`, now.Add(5*time.Minute).UnixNano(), now.UnixNano(), d.key, status.NextDue.UnixNano(), now.UnixNano(), now.UnixNano())
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	sendCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	err = d.deliver(sendCtx, status.NextDue, now)
	// A canceled send releases its lease using a short independent cleanup context.
	save, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err != nil {
		_, saveErr := d.db.ExecContext(save, `UPDATE digest_schedule SET lease=0,retry=?,failures=failures+1,error='Digest generation or delivery failed; retry scheduled.' WHERE id=?`, now.Add(15*time.Minute).UnixNano(), d.key)
		return errors.Join(errors.New("digest generation or delivery failed"), saveErr)
	}
	_, err = d.db.ExecContext(save, `UPDATE digest_schedule SET lease=0,retry=0,due=?,sent=?,error='' WHERE id=?`, now.Add(d.interval).UnixNano(), now.UnixNano(), d.key)
	return err
}
func (d *Digest) deliver(ctx context.Context, end, now time.Time) error {
	summary, err := d.generate(ctx, end.Add(-d.interval), end, now)
	if err != nil {
		return err
	}
	var html bytes.Buffer
	if err = summary.HTML(&html); err != nil {
		return err
	}
	id := fmt.Sprintf("%s-%d", d.key, end.UnixNano())
	raw, err := json.Marshal(struct {
		ID      string  `json:"id"`
		Summary Summary `json:"summary"`
		HTML    string  `json:"html"`
	}{id, summary, html.String()})
	if err != nil {
		return err
	}
	if len(raw) > 8<<20 {
		return errors.New("digest exceeds delivery size limit")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", d.target, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", id)
	res, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer cleanup.Close(res.Body)
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New("digest receiver rejected request")
	}
	return nil
}
