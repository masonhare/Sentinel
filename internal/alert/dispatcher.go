// Package alert provides an operational alert dispatcher that sends event-driven
// notifications to configurable sinks (structured logs, HTTP webhooks) when
// behavioral deviations are detected.
package alert

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/health"
)

// Alert represents an event-driven operational notification dispatched to sinks.
type Alert struct {
	RiskAssessment *core.RiskAssessment `json:"riskAssessment,omitempty"`
	Timestamp      time.Time            `json:"timestamp"`
	DeviceID       string               `json:"deviceId"`
	Risk           core.RiskLevel       `json:"risk"`
	Severity       core.RiskLevel       `json:"severity"`
	Summary        string               `json:"summary"`
	ChangeID       string               `json:"changeId,omitempty"`
	Status         core.ChangeStatus    `json:"status,omitempty"`
	Evidence       []core.Observation   `json:"evidence,omitempty"`
	Text           string               `json:"text,omitempty"`
	Content        string               `json:"content,omitempty"`
	Destination    string               `json:"destination,omitempty"`
	Protocol       string               `json:"protocol,omitempty"`
}

// NewAlert creates a standardized Alert from a core.BehavioralChange.
func NewAlert(change core.BehavioralChange, now time.Time) Alert {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	msg := fmt.Sprintf("[%s] %s: %s", strings.ToUpper(string(change.Risk)), change.DeviceID, change.Summary)
	dest := ""
	proto := ""
	if len(change.Evidence) > 0 {
		dest = change.Evidence[0].Destination
		proto = change.Evidence[0].Protocol
	}
	return Alert{RiskAssessment: change.RiskAssessment,
		Timestamp:   now,
		DeviceID:    change.DeviceID,
		Risk:        change.Risk,
		Severity:    change.Risk,
		Summary:     change.Summary,
		ChangeID:    change.ID,
		Status:      change.Status,
		Evidence:    change.Evidence,
		Text:        msg,
		Content:     msg,
		Destination: dest,
		Protocol:    proto,
	}
}

// Sink defines the destination interface for dispatched alerts.
type Sink interface {
	Send(ctx context.Context, alert Alert) error
}

// LogSink outputs JSON-serialized alerts to an io.Writer.
type LogSink struct {
	mu     sync.Mutex
	writer io.Writer
}

// NewLogSink creates a Sink that writes alerts as JSON lines to w.
func NewLogSink(w io.Writer) *LogSink {
	if w == nil {
		w = io.Discard
	}
	return &LogSink{writer: w}
}

// Send formats the alert as JSON and writes a single line to the underlying writer.
func (l *LogSink) Send(ctx context.Context, alert Alert) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(alert)
	if err != nil {
		return fmt.Errorf("marshal alert log: %w", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.writer.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write alert log: %w", err)
	}
	return nil
}

// dispatchedState tracks historical notification state for deduplication and cooldown.
type dispatchedState struct {
	dispatchedAt time.Time
	risk         core.RiskLevel
	status       core.ChangeStatus
	failed       bool
}

// Dispatcher manages alert filtering, deduplication, cooldown, and dispatching to sinks.
type Dispatcher struct {
	metricsMu  sync.Mutex
	metrics    health.DispatcherDiagnostics
	mu         sync.Mutex
	minRisk    core.RiskLevel
	cooldown   time.Duration
	timeout    time.Duration
	sinks      []Sink
	nowFunc    func() time.Time
	sentAlerts map[string]dispatchedState
	store      core.ChangeStore
}

// ResetHistory clears in-process notification deduplication for a fresh network.
func (d *Dispatcher) ResetHistory() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sentAlerts = map[string]dispatchedState{}
}

// Option configures a Dispatcher instance.
type Option func(*Dispatcher)

// WithMinRisk sets the minimum risk threshold required to trigger an alert.
func WithMinRisk(risk core.RiskLevel) Option {
	return func(d *Dispatcher) {
		if risk.Valid() {
			d.minRisk = risk
		}
	}
}

// WithCooldown sets the cooldown duration for identical findings.
func WithCooldown(cooldown time.Duration) Option {
	return func(d *Dispatcher) {
		d.cooldown = cooldown
	}
}

// WithTimeout sets the strict execution timeout per dispatch operation.
func WithTimeout(timeout time.Duration) Option {
	return func(d *Dispatcher) {
		if timeout > 0 {
			d.timeout = timeout
		}
	}
}

// WithSink adds a notification sink to the dispatcher.
func WithSink(sink Sink) Option {
	return func(d *Dispatcher) {
		if sink != nil {
			d.sinks = append(d.sinks, sink)
		}
	}
}

// WithSinks replaces all notification sinks on the dispatcher.
func WithSinks(sinks ...Sink) Option {
	return func(d *Dispatcher) {
		d.sinks = nil
		for _, s := range sinks {
			if s != nil {
				d.sinks = append(d.sinks, s)
			}
		}
	}
}

// WithNowFunc overrides the clock for deterministic testing.
func WithNowFunc(fn func() time.Time) Option {
	return func(d *Dispatcher) {
		if fn != nil {
			d.nowFunc = fn
		}
	}
}

// WithStore configures the change store for persisting notification delivery status.
func WithStore(store core.ChangeStore) Option {
	return func(d *Dispatcher) {
		d.store = store
	}
}

// WithChangeStore is an alias for WithStore.
func WithChangeStore(store core.ChangeStore) Option {
	return WithStore(store)
}

// NewDispatcher creates a new alert Dispatcher with default settings.
func NewDispatcher(opts ...Option) *Dispatcher {
	d := &Dispatcher{
		minRisk:    core.RiskMedium,
		cooldown:   1 * time.Hour,
		timeout:    5 * time.Second,
		sentAlerts: make(map[string]dispatchedState),
		nowFunc:    time.Now,
	}
	for _, opt := range opts {
		opt(d)
	}
	return d
}

// SetStore sets the change store for recording notification status.
func (d *Dispatcher) SetStore(store core.ChangeStore) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.store = store
}

// Store returns the configured change store.
func (d *Dispatcher) Store() core.ChangeStore {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.store
}

// AddSink attaches a sink to the dispatcher.
func (d *Dispatcher) AddSink(sink Sink) {
	if sink == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sinks = append(d.sinks, sink)
}

// Sinks returns a copy of registered sinks.
func (d *Dispatcher) Sinks() []Sink {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]Sink(nil), d.sinks...)
}

// MinRisk returns the configured minimum risk threshold.
func (d *Dispatcher) MinRisk() core.RiskLevel {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.minRisk
}

// Cooldown returns the configured deduplication cooldown duration.
func (d *Dispatcher) Cooldown() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cooldown
}

// Timeout returns the configured dispatch timeout.
func (d *Dispatcher) Timeout() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.timeout
}

// Reset clears all deduplication history.
func (d *Dispatcher) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sentAlerts = make(map[string]dispatchedState)
}

// Dispatch evaluates changes, applies risk threshold filtering, deduplication,
// and cooldown, and sends qualifying alerts to all registered sinks. Downstream
// sink failures do not block subsequent sinks or alerts.
func (d *Dispatcher) Dispatch(ctx context.Context, changes []core.BehavioralChange) ([]Alert, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	d.mu.Lock()
	now := d.nowFunc().UTC()
	minScore := riskScore(d.minRisk)

	var toDispatch []Alert
	var suppressedIDs []string
	var excludedIDs []string

	for _, change := range changes {
		// Filter by minimum risk threshold
		if riskScore(change.Risk) < minScore {
			if change.ID != "" {
				excludedIDs = append(excludedIDs, change.ID)
			}
			continue
		}

		key := changeKey(change)
		prev, exists := d.sentAlerts[key]

		// Only apply cooldown suppression if previous attempt succeeded (!prev.failed)
		if exists && !prev.failed {
			severityEscalated := riskScore(change.Risk) > riskScore(prev.risk)
			statusReopened := isStatusReopened(prev.status, change.Status)
			cooldownExpired := d.cooldown > 0 && now.Sub(prev.dispatchedAt) >= d.cooldown

			if !severityEscalated && !statusReopened && !cooldownExpired {
				if change.ID != "" {
					suppressedIDs = append(suppressedIDs, change.ID)
				}
				continue
			}
		}

		alert := NewAlert(change, now)
		toDispatch = append(toDispatch, alert)
	}

	sinks := append([]Sink(nil), d.sinks...)
	timeout := d.timeout
	store := d.store
	d.mu.Unlock()

	// Record policy exclusion and cooldown decisions in the same finding store.
	if store != nil {
		for _, id := range excludedIDs {
			if _, err := store.UpdateNotification(ctx, id, core.NotificationExcludedPolicy, now, fmt.Sprintf("risk %s is required by alert policy", d.minRisk)); err != nil {
				return nil, err
			}
		}
		for _, id := range suppressedIDs {
			_, _ = store.UpdateNotification(ctx, id, core.NotificationSuppressedCooldown, now, "suppressed by cooldown")
		}
	}

	if len(toDispatch) == 0 || len(sinks) == 0 {
		return toDispatch, nil
	}

	// Mark qualifying alerts as queued
	if store != nil {
		for _, alert := range toDispatch {
			if alert.ChangeID != "" {
				_, _ = store.UpdateNotification(ctx, alert.ChangeID, core.NotificationQueued, now, "")
			}
		}
	}

	d.metricsMu.Lock()
	d.metrics.Queued += uint64(len(toDispatch))
	d.metricsMu.Unlock()

	// Apply strict dispatch timeout context if configured
	dispatchCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		dispatchCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	var dispatchErrors []error
	for _, alert := range toDispatch {
		if err := dispatchCtx.Err(); err != nil {
			if store != nil && alert.ChangeID != "" {
				_, _ = store.UpdateNotification(ctx, alert.ChangeID, core.NotificationFailed, now, err.Error())
			}
			key := alert.ChangeID
			if key == "" {
				key = fmt.Sprintf("%s:%s", alert.DeviceID, alert.Summary)
			}
			d.mu.Lock()
			d.sentAlerts[key] = dispatchedState{
				dispatchedAt: now,
				risk:         alert.Risk,
				status:       alert.Status,
				failed:       true,
			}
			d.mu.Unlock()

			if errors.Is(ctx.Err(), context.Canceled) {
				return toDispatch, ctx.Err()
			}
			return toDispatch, err
		}

		var alertErrors []error
		for _, sink := range sinks {
			started := time.Now()
			err := sink.Send(dispatchCtx, alert)
			if _, ok := sink.(*WebhookSink); ok {
				d.recordWebhook(started, err)
			}
			if err != nil {
				if errors.Is(ctx.Err(), context.Canceled) {
					return toDispatch, ctx.Err()
				}
				alertErrors = append(alertErrors, err)
				dispatchErrors = append(dispatchErrors, err)
			}
		}

		key := alert.ChangeID
		if key == "" {
			key = fmt.Sprintf("%s:%s", alert.DeviceID, alert.Summary)
		}

		d.mu.Lock()
		if len(alertErrors) > 0 {
			d.sentAlerts[key] = dispatchedState{
				dispatchedAt: now,
				risk:         alert.Risk,
				status:       alert.Status,
				failed:       true,
			}
		} else {
			d.sentAlerts[key] = dispatchedState{
				dispatchedAt: now,
				risk:         alert.Risk,
				status:       alert.Status,
				failed:       false,
			}
		}
		d.mu.Unlock()

		if store != nil && alert.ChangeID != "" {
			if len(alertErrors) > 0 {
				errStr := errors.Join(alertErrors...).Error()
				_, _ = store.UpdateNotification(ctx, alert.ChangeID, core.NotificationFailed, now, errStr)
			} else {
				_, _ = store.UpdateNotification(ctx, alert.ChangeID, core.NotificationDelivered, now, "")
			}
		}
	}

	return toDispatch, errors.Join(dispatchErrors...)
}

// TestAlertResult captures the outcome of sending an operational test alert.
type TestAlertResult struct {
	Success bool   `json:"success"`
	Sinks   int    `json:"sinks"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

// SendTestAlert dispatches an operational test alert to all configured sinks to verify delivery.
func (d *Dispatcher) SendTestAlert(ctx context.Context) (TestAlertResult, error) {
	if err := ctx.Err(); err != nil {
		return TestAlertResult{Success: false, Error: err.Error()}, err
	}

	d.mu.Lock()
	sinks := append([]Sink(nil), d.sinks...)
	timeout := d.timeout
	now := d.nowFunc().UTC()
	d.mu.Unlock()

	if len(sinks) == 0 {
		return TestAlertResult{
			Success: false,
			Sinks:   0,
			Message: "no notification sinks configured",
			Error:   "no notification sinks configured",
		}, errors.New("no notification sinks configured")
	}

	testAlert := Alert{
		ChangeID:    "test-alert-" + strconv.FormatInt(now.UnixNano(), 10),
		DeviceID:    "sentinel-system",
		Summary:     "Operational test alert notification from Project Sentinel",
		Risk:        core.RiskLow,
		Status:      core.StatusDetected,
		Timestamp:   now,
		Destination: "self-test",
		Protocol:    "internal",
		Text:        "[INFO] sentinel-system: Operational test alert notification from Project Sentinel",
		Content:     "[INFO] sentinel-system: Operational test alert notification from Project Sentinel",
	}

	dispatchCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		dispatchCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	var sinkErrors []error
	for _, sink := range sinks {
		started := time.Now()
		err := sink.Send(dispatchCtx, testAlert)
		if _, ok := sink.(*WebhookSink); ok {
			d.recordWebhook(started, err)
		}
		if err != nil {
			sinkErrors = append(sinkErrors, err)
		}
	}

	if len(sinkErrors) > 0 {
		err := errors.Join(sinkErrors...)
		return TestAlertResult{
			Success: false,
			Sinks:   len(sinks),
			Message: fmt.Sprintf("failed to deliver test alert to %d sink(s)", len(sinkErrors)),
			Error:   err.Error(),
		}, err
	}

	return TestAlertResult{
		Success: true,
		Sinks:   len(sinks),
		Message: fmt.Sprintf("test alert successfully delivered to %d sink(s)", len(sinks)),
	}, nil
}

func changeKey(c core.BehavioralChange) string {
	if strings.TrimSpace(c.ID) != "" {
		return strings.TrimSpace(c.ID)
	}
	return fmt.Sprintf("%s:%s", strings.TrimSpace(c.DeviceID), strings.TrimSpace(c.Summary))
}

func riskScore(r core.RiskLevel) int {
	switch strings.ToLower(string(r)) {
	case string(core.RiskLow):
		return 1
	case string(core.RiskMedium):
		return 2
	case string(core.RiskHigh):
		return 3
	case string(core.RiskCritical):
		return 4
	default:
		return 0
	}
}

func isStatusReopened(prevStatus, currentStatus core.ChangeStatus) bool {
	wasClosed := prevStatus == core.StatusExplained || prevStatus == core.StatusDismissed
	isNowActive := currentStatus == core.StatusDetected || currentStatus == core.StatusReviewing
	return wasClosed && isNowActive
}
