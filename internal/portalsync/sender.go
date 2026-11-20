// Package portalsync sends bounded metadata batches; raw PCAP stays local.
package portalsync

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"project-sentinel/internal/cleanup"
	"strings"
	"time"

	"project-sentinel/internal/portal"
)

type position struct {
	Demo     *bool `json:",omitempty"`
	Source   string
	Sequence int64
	Cursors  map[string]int64
	Complete map[string]bool
	Reset    string
}
type pending struct {
	Batch  portal.SyncBatch
	Next   position
	Hashes map[string]string
}

// Sender owns bounded, durable collector-to-portal synchronization.
type Sender struct {
	Metrics         Metrics
	db              *sql.DB
	URL, Credential string
	Client          *http.Client
	Snapshot        func(context.Context) (portal.SyncBatch, error)
	Execute         func(context.Context, portal.Control) portal.ControlResult
}

// Metrics counts application payload bytes and HTTP round-trip time, not TCP/TLS
// overhead. Values belong to the single sender loop and reset on process restart.
type Metrics struct {
	Acknowledged    int64   `json:"acknowledged"`
	RequestBytes    int64   `json:"requestBytes"`
	ResponseBytes   int64   `json:"responseBytes"`
	LastRoundTripMS float64 `json:"lastRoundTripMs"`
	MaxRoundTripMS  float64 `json:"maxRoundTripMs"`
}

// Open opens persistent storage and initializes its required schema.
func Open(path, endpoint, credential string) (*Sender, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return nil, errors.New("portal must be an HTTP(S) origin without credentials or a path")
	}
	ip := net.ParseIP(u.Hostname())
	loopback := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return nil, errors.New("HTTPS required except on loopback")
	}
	if strings.TrimSpace(credential) == "" {
		return nil, errors.New("collector credential is empty")
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`PRAGMA busy_timeout=10000;
CREATE TABLE IF NOT EXISTS portal_sender_state(id INTEGER PRIMARY KEY CHECK(id=1),payload TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS portal_sender_outbox(id INTEGER PRIMARY KEY CHECK(id=1),payload TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS portal_sender_hashes(key TEXT PRIMARY KEY,digest TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS portal_sender_commands(id TEXT PRIMARY KEY,result TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS portal_sender_reset(id TEXT PRIMARY KEY,old_reset TEXT NOT NULL);`)
	if e != nil {
		cleanup.Close(db)
		return nil, e
	}
	return &Sender{db: db, URL: strings.TrimRight(endpoint, "/") + "/api/collector/sync", Credential: strings.TrimSpace(credential), Client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("collector redirects are not allowed") }}}, nil
}

// Close releases the receiver's owned resources.
func (s *Sender) Close() error { return s.db.Close() }
func digest(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
func (s *Sender) prepare(ctx context.Context) (pending, error) {
	var result pending
	if err := s.recoverNetworkReset(ctx); err != nil {
		return result, err
	}
	var raw string
	if e := s.db.QueryRowContext(ctx, `SELECT payload FROM portal_sender_outbox WHERE id=1`).Scan(&raw); e == nil {
		err := json.Unmarshal([]byte(raw), &result)
		return result, err
	} else if !errors.Is(e, sql.ErrNoRows) {
		return result, e
	}
	state := position{Source: rand.Text(), Cursors: map[string]int64{}, Complete: map[string]bool{}}
	e := s.db.QueryRowContext(ctx, `SELECT payload FROM portal_sender_state WHERE id=1`).Scan(&raw)
	if e == nil {
		if e = json.Unmarshal([]byte(raw), &state); e != nil {
			return result, e
		}
	} else if !errors.Is(e, sql.ErrNoRows) {
		return result, e
	}
	status, e := s.Snapshot(ctx)
	if e != nil {
		return result, e
	}
	if state.Sequence > 0 && state.Reset != status.Reset {
		return result, errors.New("local reset generation changed; synchronization stopped to prevent resurrecting cleared data")
	}
	if state.Demo != nil && *state.Demo != status.Demo {
		return result, errors.New("collector database source mode changed; use a separate database and workspace for simulation and live capture")
	}
	mode := status.Demo
	state.Demo = &mode
	state.Reset = status.Reset
	status.SnapshotAt = time.Now().UTC()
	status.Source = state.Source
	status.Sequence = state.Sequence + 1
	status.Rows = []portal.SyncRow{}
	result.Hashes = map[string]string{}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return result, e
	}
	defer cleanup.Rollback(tx)
	rowIDs := []int64{}
	for _, table := range portal.SyncTables {
		rows, e := tx.QueryContext(ctx, `SELECT rowid,* FROM `+table+` WHERE rowid>? ORDER BY rowid LIMIT 40`, state.Cursors[table])
		if e != nil {
			return result, e
		}
		columns, e := rows.Columns()
		if e != nil {
			cleanup.Close(rows)
			return result, e
		}
		count := 0
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if e = rows.Scan(pointers...); e != nil {
				cleanup.Close(rows)
				return result, e
			}
			rowID, ok := values[0].(int64)
			if !ok {
				cleanup.Close(rows)
				return result, errors.New("invalid source row id")
			}
			state.Cursors[table] = rowID
			count++
			record := portal.SyncRow{Table: table, Values: map[string]json.RawMessage{}}
			for i, col := range columns[1:] {
				v := values[i+1]
				if b, ok := v.([]byte); ok {
					v = string(b)
				}
				encoded, e := json.Marshal(v)
				if e != nil {
					cleanup.Close(rows)
					return result, e
				}
				record.Values[col] = encoded
			}
			encoded, _ := json.Marshal(record)
			key := fmt.Sprintf("%s:%d", table, rowID)
			fingerprint := digest(encoded)
			// Defer hash lookups until the read cursor closes (one SQLite connection).
			result.Hashes[key] = fingerprint
			status.Rows = append(status.Rows, record)
			rowIDs = append(rowIDs, rowID)
		}
		if e = rows.Err(); e != nil {
			cleanup.Close(rows)
			return result, e
		}
		cleanup.Close(rows)
		if count < 40 {
			state.Complete[table] = true
			if table != "observations" {
				state.Cursors[table] = 0
			}
		}
	}
	// Mutable tables are scanned in bounded pages. Observations use their monotonic ID.
	filtered := status.Rows[:0]
	for index, record := range status.Rows {
		// Keep the exact rowid read with the record. Device IDs are not unique
		// across baseline versions, so looking it up by device would conflate them.
		rowID := rowIDs[index]
		key := fmt.Sprintf("%s:%d", record.Table, rowID)
		if record.Table == "observations" {
			filtered = append(filtered, record)
			delete(result.Hashes, key)
			continue
		}
		var old string
		err := tx.QueryRowContext(ctx, `SELECT digest FROM portal_sender_hashes WHERE key=?`, key).Scan(&old)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return result, err
		}
		if old != result.Hashes[key] {
			filtered = append(filtered, record)
		}
	}
	status.Rows = filtered
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM observations WHERE id>?`, state.Cursors["observations"]).Scan(&status.Backlog); e != nil {
		return result, e
	}
	status.InitialComplete = true
	for _, table := range portal.SyncTables {
		status.InitialComplete = status.InitialComplete && state.Complete[table]
	}
	var latest sql.NullInt64
	if e = tx.QueryRowContext(ctx, `SELECT max(observed_at_unix_nano) FROM observations`).Scan(&latest); e != nil {
		return result, e
	}
	if latest.Valid {
		status.LastObservation = time.Unix(0, latest.Int64).UTC()
	}
	commands, e := tx.QueryContext(ctx, `SELECT result FROM portal_sender_commands ORDER BY rowid DESC LIMIT 32`)
	if e != nil {
		return result, e
	}
	for commands.Next() {
		var v string
		if e = commands.Scan(&v); e != nil {
			cleanup.Close(commands)
			return result, e
		}
		var r portal.ControlResult
		if json.Unmarshal([]byte(v), &r) == nil {
			status.Results = append(status.Results, r)
		}
	}
	cleanup.Close(commands)
	state.Sequence = status.Sequence
	result.Batch = status
	result.Next = state
	encoded, e := json.Marshal(result)
	if e != nil {
		return result, e
	}
	payload, _ := json.Marshal(status)
	if len(payload) > portal.MaxSyncBytes || len(encoded) > portal.MaxSyncBytes {
		return result, errors.New("metadata batch exceeds 2 MiB; source needs a smaller supported evidence/state payload")
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO portal_sender_outbox VALUES(1,?)`, string(encoded)); e != nil {
		return result, e
	}
	return result, tx.Commit()
}

// Once sends the next durable metadata batch and processes its acknowledgement.
func (s *Sender) Once(ctx context.Context) error {
	p, e := s.prepare(ctx)
	if e != nil {
		return e
	}
	raw, _ := json.Marshal(p.Batch)
	current, e := s.Snapshot(ctx)
	if e != nil {
		return e
	}
	if current.Reset != p.Batch.Reset {
		return errors.New("reset generation changed; pending old batch will not be replayed")
	}
	req, e := http.NewRequestWithContext(ctx, "POST", s.URL, bytes.NewReader(raw))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.Credential)
	started := time.Now()
	s.Metrics.RequestBytes += int64(len(raw))
	response, e := s.Client.Do(req)
	if e != nil {
		return errors.New("portal connection unavailable; metadata retained locally")
	}
	defer cleanup.Close(response.Body)
	body, e := io.ReadAll(io.LimitReader(response.Body, portal.MaxSyncBytes))
	s.Metrics.ResponseBytes += int64(len(body))
	s.Metrics.LastRoundTripMS = float64(time.Since(started).Microseconds()) / 1000
	if s.Metrics.LastRoundTripMS > s.Metrics.MaxRoundTripMS {
		s.Metrics.MaxRoundTripMS = s.Metrics.LastRoundTripMS
	}
	if e != nil {
		return e
	}
	if response.StatusCode != 200 {
		var detail struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(body, &detail); err != nil {
			return fmt.Errorf("portal rejected synchronization (%d) with invalid error response: %w", response.StatusCode, err)
		}
		return fmt.Errorf("portal synchronization rejected (%d): %s", response.StatusCode, detail.Error)
	}
	var ack portal.SyncAck
	if json.Unmarshal(body, &ack) != nil || ack.Sequence != p.Batch.Sequence {
		return errors.New("invalid portal acknowledgement")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer cleanup.Rollback(tx)
	encoded, _ := json.Marshal(p.Next)
	if _, e = tx.ExecContext(ctx, `INSERT INTO portal_sender_state VALUES(1,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`, string(encoded)); e != nil {
		return e
	}
	for key, h := range p.Hashes {
		if _, e = tx.ExecContext(ctx, `INSERT INTO portal_sender_hashes VALUES(?,?) ON CONFLICT(key) DO UPDATE SET digest=excluded.digest`, key, h); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM portal_sender_outbox WHERE id=1`); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	s.Metrics.Acknowledged++
	for _, command := range ack.Commands {
		if e = s.execute(ctx, command); e != nil {
			return e
		}
	}
	return nil
}
func (s *Sender) execute(ctx context.Context, c portal.Control) error {
	if time.Now().After(c.Expires) {
		return nil
	}
	current, err := s.Snapshot(ctx)
	if err != nil {
		return err
	}
	var existing string
	e := s.db.QueryRowContext(ctx, `SELECT result FROM portal_sender_commands WHERE id=?`, c.ID).Scan(&existing)
	if e == nil {
		return nil
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	uncertain := portal.ControlResult{ID: c.ID, Code: 409, Body: json.RawMessage(`{"error":"collector restarted during command; inspect current state before retrying"}`)}
	raw, _ := json.Marshal(uncertain)
	if _, e = s.db.ExecContext(ctx, `INSERT INTO portal_sender_commands VALUES(?,?)`, c.ID, string(raw)); e != nil {
		return e
	}
	result := portal.ControlResult{Code: 409, Body: json.RawMessage(`{"error":"collector generation changed; command was not executed"}`)}
	if c.Reset == current.Reset {
		if c.Action == "network-reset" {
			if _, e = s.db.ExecContext(ctx, `INSERT INTO portal_sender_reset VALUES(?,?)`, c.ID, current.Reset); e != nil {
				return e
			}
		}
		result = s.Execute(ctx, c)
	}
	result.ID = c.ID
	raw, _ = json.Marshal(result)
	if _, e = s.db.ExecContext(ctx, `UPDATE portal_sender_commands SET result=? WHERE id=?`, string(raw), c.ID); e != nil {
		return e
	}
	if e = s.recoverNetworkReset(ctx); e != nil {
		return e
	}
	_, e = s.db.ExecContext(ctx, `DELETE FROM portal_sender_commands WHERE rowid NOT IN (SELECT rowid FROM portal_sender_commands ORDER BY rowid DESC LIMIT 32)`)
	return e
}
