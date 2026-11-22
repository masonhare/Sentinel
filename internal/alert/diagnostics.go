package alert

import (
	"project-sentinel/internal/health"
	"time"
)

// Diagnostics returns the receiver's measured operational diagnostics.
func (d *Dispatcher) Diagnostics() health.DispatcherDiagnostics {
	d.metricsMu.Lock()
	m := d.metrics
	d.metricsMu.Unlock()

	d.mu.Lock()
	for _, s := range d.sinks {
		if ws, ok := s.(*WebhookSink); ok {
			m.TargetURL = health.SanitizeURL(ws.URL())
			break
		}
	}
	d.mu.Unlock()

	return m
}
func (d *Dispatcher) recordWebhook(start time.Time, err error) {
	d.metricsMu.Lock()
	defer d.metricsMu.Unlock()
	d.metrics.WebhookAttempts++
	d.metrics.LastAttempt = time.Now().UTC()
	d.metrics.LastLatencyMS = float64(time.Since(start)) / float64(time.Millisecond)
	if err == nil {
		d.metrics.Delivered++
		d.metrics.LastDelivery = d.metrics.LastAttempt
	} else {
		d.metrics.Failed++
		d.metrics.LastError = "Webhook request failed; inspect the finding notification details."
	}
}
