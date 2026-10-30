package alert

import (
	"project-sentinel/internal/health"
	"time"
)

func (d *Dispatcher) Diagnostics() health.DispatcherDiagnostics {
	d.metricsMu.Lock()
	defer d.metricsMu.Unlock()
	return d.metrics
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
	}
}
