package portal

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"project-sentinel/internal/cleanup"
	"strings"
	"time"

	"project-sentinel/internal/health"
)

// MaxSyncBytes bounds a collector synchronization payload.
const MaxSyncBytes = 2 << 20

// SyncTables lists the metadata tables allowed in collector synchronization.
var SyncTables = []string{"observations", "baseline_snapshots", "behavioral_changes", "live_learning_state"}

// SyncRow encodes one record from an explicitly supported synchronization table.
type SyncRow struct {
	Table  string                     `json:"table"`
	Values map[string]json.RawMessage `json:"values"`
}

// Control is an expiring owner command scoped to a source generation.
type Control struct {
	Reset   string          `json:"reset"`
	ID      string          `json:"id"`
	Action  string          `json:"action"`
	Body    json.RawMessage `json:"body"`
	Expires time.Time       `json:"expires"`
}

// ControlResult contains a collector command's acknowledged outcome.
type ControlResult struct {
	ID   string          `json:"id"`
	Code int             `json:"code"`
	Body json.RawMessage `json:"body"`
}

// SyncBatch contains a bounded metadata transfer from one source generation.
type SyncBatch struct {
	Diagnostics     *health.Diagnostics `json:"diagnostics,omitempty"`
	Runtime         json.RawMessage     `json:"runtime,omitempty"`
	CaptureReason   string              `json:"captureReason,omitempty"`
	SnapshotAt      time.Time           `json:"snapshotAt"`
	Source          string              `json:"source"`
	Sequence        int64               `json:"sequence"`
	Reset           string              `json:"reset"`
	Rows            []SyncRow           `json:"rows"`
	Learning        json.RawMessage     `json:"learning"`
	Discovery       json.RawMessage     `json:"discovery"`
	CaptureHealthy  bool                `json:"captureHealthy"`
	Demo            bool                `json:"demo"`
	Backlog         int64               `json:"backlog"`
	InitialComplete bool                `json:"initialComplete"`
	LastObservation time.Time           `json:"lastObservation"`
	Results         []ControlResult     `json:"results"`
}

// SyncAck acknowledges a durable batch and returns pending owner controls.
type SyncAck struct {
	Sequence int64     `json:"sequence"`
	Commands []Control `json:"commands"`
}

// CollectorStatus contains synchronized source telemetry and connection state.
type CollectorStatus struct {
	Diagnostics      *health.Diagnostics `json:"diagnostics,omitempty"`
	Runtime          json.RawMessage     `json:"runtime,omitempty"`
	CaptureReason    string              `json:"captureReason,omitempty"`
	CaptureCheckedAt time.Time           `json:"captureCheckedAt"`
	Configured       bool                `json:"configured"`
	Connected        bool                `json:"connected"`
	CaptureHealthy   bool                `json:"captureHealthy"`
	Demo             bool                `json:"demo"`
	Status           string              `json:"status"`
	LastContact      time.Time           `json:"lastContact"`
	LastObservation  time.Time           `json:"lastObservation"`
	Backlog          int64               `json:"backlog"`
	InitialComplete  bool                `json:"initialComplete"`
	Sequence         int64               `json:"sequence"`
	Learning         json.RawMessage     `json:"learning,omitempty"`
	Discovery        json.RawMessage     `json:"discovery,omitempty"`
}
type waitingControl struct {
	workspace string
	command   Control
	result    chan ControlResult
}

func (s *Store) collectorSchema() error {
	_, e := s.db.Exec(`CREATE TABLE IF NOT EXISTS portal_collectors(workspace TEXT PRIMARY KEY,token TEXT NOT NULL,source TEXT NOT NULL DEFAULT '',reset TEXT NOT NULL DEFAULT '',status TEXT NOT NULL DEFAULT '{}')`)
	return e
}

// Pair creates a workspace-scoped collector credential.
func (s *Store) Pair(ctx context.Context, ws string) (string, error) {
	if e := s.collectorSchema(); e != nil {
		return "", e
	}
	token := secret()
	_, e := s.db.ExecContext(ctx, `INSERT INTO portal_collectors(workspace,token) VALUES(?,?) ON CONFLICT(workspace) DO UPDATE SET token=excluded.token,status=json_set(portal_collectors.status,'$.lastContact','0001-01-01T00:00:00Z')`, ws, hash(token))
	return token, e
}

// RevokeCollector invalidates the workspace's collector credential.
func (s *Store) RevokeCollector(ctx context.Context, ws string) error {
	if e := s.collectorSchema(); e != nil {
		return e
	}
	_, e := s.db.ExecContext(ctx, `UPDATE portal_collectors SET token='' WHERE workspace=?`, ws)
	return e
}

// Collector reports the workspace collector's saved status and freshness.
func (s *Store) Collector(ctx context.Context, ws string) (CollectorStatus, error) {
	var result CollectorStatus
	if e := s.collectorSchema(); e != nil {
		return result, e
	}
	var raw, token string
	e := s.db.QueryRowContext(ctx, `SELECT token,status FROM portal_collectors WHERE workspace=?`, ws).Scan(&token, &raw)
	if errors.Is(e, sql.ErrNoRows) {
		result.Status = "No collector configured"
		return result, nil
	}
	if e != nil {
		return result, e
	}
	if e = json.Unmarshal([]byte(raw), &result); e != nil {
		return result, e
	}
	result.Configured = token != ""
	result.Connected = result.Configured && !result.LastContact.IsZero() && s.now().Sub(result.LastContact) < 15*time.Second
	freshCapture := !result.CaptureCheckedAt.IsZero() && s.now().Sub(result.CaptureCheckedAt) >= -time.Minute && s.now().Sub(result.CaptureCheckedAt) < 15*time.Second
	if !result.Connected || !freshCapture {
		result.CaptureHealthy = false
	}
	switch {
	case !result.Configured:
		result.Status = "Collector access revoked"
	case result.LastContact.IsZero():
		result.Status = "Waiting for collector connection"
	case !result.Connected:
		result.Status = "Collector disconnected / live updates unavailable"
	case !result.InitialComplete || result.Backlog > 0:
		result.Status = "Synchronizing saved history"
	case !freshCapture:
		result.Status = "Capture status stale / awaiting fresh collector state"
	case !result.CaptureHealthy:
		result.Status = "Capture inactive"
	default:
		result.Status = "Live collection connected"
	}
	return result, nil
}

// ApplyReplica applies only the four known metadata tables. The observation ID
// belongs to the single paired source. The receipt and all rows commit together.
func ApplyReplica(ctx context.Context, db *sql.DB, b SyncBatch, digest string) error {
	if b.Sequence < 1 || len(b.Rows) > 200 {
		return errors.New("invalid sequence or oversized row batch")
	}
	if _, e := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS portal_sync_receipt(id INTEGER PRIMARY KEY CHECK(id=1),sequence INTEGER NOT NULL,digest TEXT NOT NULL)`); e != nil {
		return e
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer cleanup.Rollback(tx)
	var previous int64
	var oldHash string
	e = tx.QueryRowContext(ctx, `SELECT sequence,digest FROM portal_sync_receipt WHERE id=1`).Scan(&previous, &oldHash)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	if previous == b.Sequence {
		if oldHash == digest {
			return nil
		}
		return errors.New("retry content differs from acknowledged batch")
	}
	if b.Sequence != previous+1 {
		return errors.New("out-of-order synchronization batch")
	}
	for _, row := range b.Rows {
		allowed := false
		for _, name := range SyncTables {
			if name == row.Table {
				allowed = true
			}
		}
		if !allowed {
			return errors.New("unsupported metadata table")
		}
		info, e := tx.QueryContext(ctx, `PRAGMA table_info(`+row.Table+`)`)
		if e != nil {
			return e
		}
		cols := []string{}
		keys := []string{}
		args := []any{}
		updates := []string{}
		marks := []string{}
		for info.Next() {
			var index, notnull, primary int
			var name, typ string
			var defaultValue any
			if e = info.Scan(&index, &name, &typ, &notnull, &defaultValue, &primary); e != nil {
				cleanup.Close(info)
				return e
			}
			raw, ok := row.Values[name]
			if !ok {
				cleanup.Close(info)
				return fmt.Errorf("missing metadata column %s", name)
			}
			var value any
			d := json.NewDecoder(bytes.NewReader(raw))
			d.UseNumber()
			if e = d.Decode(&value); e != nil {
				cleanup.Close(info)
				return e
			}
			if n, ok := value.(json.Number); ok {
				value, e = n.Int64()
				if e != nil {
					cleanup.Close(info)
					return e
				}
			}
			switch value.(type) {
			case string, int64, nil:
			default:
				cleanup.Close(info)
				return errors.New("invalid metadata value")
			}
			quoted := `"` + name + `"`
			cols = append(cols, quoted)
			marks = append(marks, "?")
			args = append(args, value)
			if primary > 0 {
				keys = append(keys, quoted)
			} else {
				updates = append(updates, quoted+"=excluded."+quoted)
			}
		}
		if e = info.Err(); e != nil {
			cleanup.Close(info)
			return e
		}
		cleanup.Close(info)
		if len(cols) != len(row.Values) || len(keys) == 0 {
			return errors.New("metadata schema mismatch")
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO `+row.Table+` (`+strings.Join(cols, ",")+`) VALUES (`+strings.Join(marks, ",")+`) ON CONFLICT (`+strings.Join(keys, ",")+`) DO UPDATE SET `+strings.Join(updates, ","), args...)
		if e != nil {
			return e
		}
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO portal_sync_receipt VALUES(1,?,?) ON CONFLICT(id) DO UPDATE SET sequence=excluded.sequence,digest=excluded.digest`, b.Sequence, digest)
	if e != nil {
		return e
	}
	return tx.Commit()
}

func (s *Server) syncCollector(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		failure(w, 405, "use POST")
		return
	}
	if e := s.Store.collectorSchema(); e != nil {
		failure(w, 503, "collector registration unavailable")
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var ws, source, reset string
	if token == "" || s.Store.db.QueryRowContext(r.Context(), `SELECT workspace,source,reset FROM portal_collectors WHERE token=? AND token<>''`, hash(token)).Scan(&ws, &source, &reset) != nil {
		failure(w, 401, "collector credential rejected")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxSyncBytes)
	raw, e := ioReadBounded(r)
	if e != nil {
		failure(w, 413, "sync batch exceeds limit")
		return
	}
	var batch SyncBatch
	if json.Unmarshal(raw, &batch) != nil || batch.Source == "" || len(batch.Source) > 100 {
		failure(w, 400, "invalid sync payload")
		return
	}
	b, e := s.backend(ws)
	if e != nil || b.Replica == nil {
		failure(w, 503, "workspace replica unavailable")
		return
	}
	if source != "" {
		if e = s.acceptNetworkGeneration(r.Context(), ws, source, reset, batch, b); e != nil {
			failure(w, 409, e.Error())
			return
		}
	}
	if source == "" {
		for _, table := range SyncTables {
			var count int
			if b.Replica.QueryRowContext(r.Context(), `SELECT count(*) FROM `+table).Scan(&count) != nil || count > 0 {
				failure(w, 409, "first pairing requires an empty workspace; imported history is not silently merged")
				return
			}
		}
		_, e = s.Store.db.ExecContext(r.Context(), `UPDATE portal_collectors SET source=?,reset=? WHERE workspace=? AND source=''`, batch.Source, batch.Reset, ws)
		if e != nil {
			failure(w, 503, "cannot bind source")
			return
		}
	}
	var boundSource, boundReset string
	if s.Store.db.QueryRowContext(r.Context(), `SELECT source,reset FROM portal_collectors WHERE workspace=?`, ws).Scan(&boundSource, &boundReset) != nil || boundSource != batch.Source || boundReset != batch.Reset {
		failure(w, 409, "another source is already bound")
		return
	}
	if b.SetDemo != nil {
		b.SetDemo(batch.Demo)
	}
	if e = ApplyReplica(r.Context(), b.Replica, batch, hash(string(raw))); e != nil {
		failure(w, 409, e.Error())
		return
	}
	if b.Reload != nil {
		if e = b.Reload(r.Context()); e != nil {
			failure(w, 503, "replica saved but identity refresh failed; retry safely")
			return
		}
	}
	reason := batch.CaptureReason
	if len(reason) > 500 {
		reason = reason[:500]
	}
	state := CollectorStatus{Diagnostics: batch.Diagnostics, Runtime: batch.Runtime, CaptureReason: reason, CaptureCheckedAt: batch.SnapshotAt, Configured: true, Connected: true, CaptureHealthy: batch.CaptureHealthy, Demo: batch.Demo, LastContact: s.Store.now().UTC(), LastObservation: batch.LastObservation, Backlog: batch.Backlog, InitialComplete: batch.InitialComplete, Sequence: batch.Sequence, Learning: batch.Learning, Discovery: batch.Discovery}
	encoded, _ := json.Marshal(state)
	if _, e = s.Store.db.ExecContext(r.Context(), `UPDATE portal_collectors SET status=? WHERE workspace=?`, string(encoded), ws); e != nil {
		failure(w, 503, "cannot save collector freshness")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, result := range batch.Results {
		if pending, ok := s.controls[result.ID]; ok && pending.workspace == ws {
			select {
			case pending.result <- result:
			default:
			}
			delete(s.controls, result.ID)
		}
	}
	ack := SyncAck{Sequence: batch.Sequence, Commands: []Control{}}
	for id, pending := range s.controls {
		if time.Now().After(pending.command.Expires) {
			delete(s.controls, id)
			continue
		}
		if pending.workspace == ws {
			ack.Commands = append(ack.Commands, pending.command)
		}
	}
	jsonReply(w, 200, ack)
}
func ioReadBounded(r *http.Request) ([]byte, error) {
	var buf bytes.Buffer
	_, e := buf.ReadFrom(r.Body)
	return buf.Bytes(), e
}

func (s *Server) collectorView(w http.ResponseWriter, r *http.Request, ws, role string) bool {
	path := r.URL.Path
	if path == "/api/health/diagnostics" && r.Method == "GET" {
		if role != "owner" {
			failure(w, 403, "Owner access required for collector diagnostics")
			return true
		}
		state, err := s.Store.Collector(r.Context(), ws)
		if err != nil || state.Diagnostics == nil {
			failure(w, 503, "Collector diagnostics have not synchronized yet")
		} else {
			data := *state.Diagnostics
			if !state.Connected || !state.CaptureHealthy {
				data.Collection.Running = false
				data.Collection.SupervisorHealthy = false
				data.Collection.Note = state.Status + "; last synchronized measurements, not current live telemetry"
			}
			jsonReply(w, 200, data)
		}
		return true
	}
	if path == "/api/runtime" && r.Method == "GET" {
		b, e := s.backend(ws)
		if e != nil {
			failure(w, 503, "workspace unavailable")
			return true
		}
		rec := httptest.NewRecorder()
		b.Handler.ServeHTTP(rec, r)
		var value map[string]any
		if json.Unmarshal(rec.Body.Bytes(), &value) != nil {
			failure(w, 503, "runtime unavailable")
			return true
		}
		state, e := s.Store.Collector(r.Context(), ws)
		if e != nil {
			failure(w, 503, "collector state unavailable")
			return true
		}
		value["networkCollectionAvailable"] = state.Configured
		value["collectorStatus"] = state
		value["demoMode"] = state.Demo
		// Provenance survives a portal restart or collector revocation.
		if b.SetDemo != nil {
			b.SetDemo(state.Demo)
		}
		if state.Configured {
			value["collector"] = "portal"
			if state.Demo {
				value["collectorLabel"] = "Synchronized synthetic observations"
			} else {
				value["collectorLabel"] = "Synchronized collector metadata"
			}
		}
		jsonReply(w, 200, value)
		return true
	}
	if path == "/api/collector/status" && r.Method == "GET" {
		state, e := s.Store.Collector(r.Context(), ws)
		if e != nil {
			failure(w, 503, "collector status unavailable")
		} else {
			jsonReply(w, 200, state)
		}
		return true
	}
	if path == "/api/live/learning" && r.Method == "GET" {
		state, e := s.Store.Collector(r.Context(), ws)
		if e != nil {
			failure(w, 503, "collector unavailable")
		} else if len(state.Learning) > 0 {
			var status map[string]any
			if json.Unmarshal(state.Learning, &status) != nil {
				failure(w, 503, "cached learning state unavailable")
				return true
			}
			status["captureHealthy"] = state.Connected && state.CaptureHealthy
			status["collectorConnected"] = state.Connected
			jsonReply(w, 200, status)
		} else {
			jsonReply(w, 200, map[string]any{"enabled": false, "phase": "unavailable"})
		}
		return true
	}
	if path == "/api/discovery" && r.Method == "GET" {
		state, e := s.Store.Collector(r.Context(), ws)
		if e == nil && len(state.Discovery) > 0 {
			w.Header().Set("Content-Type", "application/json")
			if _, err := w.Write(state.Discovery); err != nil {
				return true
			}
		} else {
			jsonReply(w, 200, map[string]any{})
		}
		return true
	}
	if (strings.HasPrefix(path, "/api/live/learning/") || path == "/api/network/reset") && r.Method == "POST" {
		if role != "owner" {
			failure(w, 403, "workspace owner permission required")
			return true
		}
		action := strings.TrimPrefix(path, "/api/live/learning/")
		if path == "/api/network/reset" {
			action = "network-reset"
		}
		allowed := map[string]bool{"start": true, "review": true, "approve": true, "cancel": true, "label": true, "link": true, "drift-approve": true, "drift-dismiss": true, "discovery-settings": true, "network-reset": true}
		if !allowed[action] {
			failure(w, 403, "collector action is not allowed")
			return true
		}
		state, e := s.Store.Collector(r.Context(), ws)
		if e != nil || !state.Connected {
			failure(w, 503, "collector disconnected; command was not queued")
			return true
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		raw, e := ioReadBounded(r)
		if e != nil || !json.Valid(raw) {
			failure(w, 400, "invalid learning request")
			return true
		}
		if action == "network-reset" {
			var req struct {
				Confirmation string `json:"confirmation"`
			}
			if r.Header.Get("X-Sentinel-Reset") != "network" || json.Unmarshal(raw, &req) != nil || req.Confirmation != "RESET NETWORK" {
				failure(w, 400, "type RESET NETWORK to confirm clearing this workspace")
				return true
			}
		}
		var reset string
		if s.Store.db.QueryRowContext(r.Context(), `SELECT reset FROM portal_collectors WHERE workspace=?`, ws).Scan(&reset) != nil {
			failure(w, 503, "collector generation unavailable")
			return true
		}
		command := Control{Reset: reset, ID: secret(), Action: action, Body: raw, Expires: time.Now().Add(10 * time.Second)}
		pending := waitingControl{ws, command, make(chan ControlResult, 1)}
		s.mu.Lock()
		for _, active := range s.controls {
			if active.workspace == ws {
				s.mu.Unlock()
				failure(w, 409, "another owner command is awaiting acknowledgement")
				return true
			}
		}
		if action == "network-reset" {
			if e = s.queueNetworkReset(r.Context(), ws, command); e != nil {
				s.mu.Unlock()
				failure(w, 409, e.Error())
				return true
			}
		}
		s.controls[command.ID] = pending
		s.mu.Unlock()
		defer func() { s.mu.Lock(); delete(s.controls, command.ID); s.mu.Unlock() }()
		timer := time.NewTimer(10 * time.Second)
		defer timer.Stop()
		select {
		case result := <-pending.result:
			if result.Code < 200 || result.Code > 599 || !json.Valid(result.Body) {
				failure(w, 502, "invalid collector acknowledgement")
			} else {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(result.Code)
				if _, err := w.Write(result.Body); err != nil {
					return true
				}
			}
		case <-r.Context().Done():
			failure(w, 503, "command connection ended; inspect current state before retrying")
		case <-timer.C:
			failure(w, 504, "no collector acknowledgement; inspect current state before retrying")
		}
		return true
	}
	return false
}
