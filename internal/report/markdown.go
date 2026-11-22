package report

import (
	"fmt"
	"html"
	"io"
	"project-sentinel/internal/timeutil"
	"strings"
	"time"
)

// Cell escapes untrusted network names and analyst text for Markdown tables.
func cell(s string) string {
	return strings.NewReplacer("\\", "\\\\", "|", "\\|", "`", "\\`", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "\r", " ", "\n", " ").Replace(html.EscapeString(s))
}
func timestamp(t time.Time) string { return timeutil.Timestamp(t) }

// Markdown writes the audit summary in Markdown format.
func (r Summary) Markdown(w io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Sentinel behavioral audit\n\nPeriod: %s to %s (end excluded, UTC)  \nGenerated: %s\n\n%s\n\n", timestamp(r.Start), timestamp(r.End), timestamp(r.GeneratedAt), r.ExecutiveSummary)
	fmt.Fprintf(&b, "Findings scope: %s. Findings created in overview period: %d. Open across all dates: %d.\n\n", cell(r.FindingsScope), r.Totals.FindingsInPeriod, r.Totals.OpenFindingsAllDates)
	fmt.Fprintf(&b, "## Review outcomes\n\n| Detected | Reviewing | Explained | Dismissed | With notes | Closed %% |\n| --- | --- | --- | --- | --- | --- |\n| %d | %d | %d | %d | %d | %.1f |\n\n", r.Resolution.Detected, r.Resolution.Reviewing, r.Resolution.Explained, r.Resolution.Dismissed, r.Resolution.Annotated, r.Resolution.ClosedPercent)
	fmt.Fprintf(&b, "Findings by risk: low %d, medium %d, high %d, critical %d.  \nStored observations: %d; collector-reported connections: %d.\n\n", r.Totals.ByRisk["low"], r.Totals.ByRisk["medium"], r.Totals.ByRisk["high"], r.Totals.ByRisk["critical"], r.Totals.ObservationCount, r.Totals.CollectorConnections)
	b.WriteString("## Active inventory\n\n| Name / identity | Recorded bytes | Observations | First observed (UTC) | Last observed (UTC) | Protocols |\n| --- | --- | --- | --- | --- | --- |\n")
	for _, d := range r.Inventory {
		fmt.Fprintf(&b, "| %s / %s | %d | %d | %s | %s | %s |\n", cell(d.Name), cell(d.DeviceID), d.Bytes, d.Observations, timestamp(d.FirstObserved), timestamp(d.LastObserved), cell(strings.Join(d.Protocols, ", ")))
	}
	if len(r.Inventory) == 0 {
		b.WriteString("\nNo observations were recorded in this period.\n")
	}
	b.WriteString("\n## Baseline comparison / drift\n\nComparisons use current saved profiles; they do not rerun detection. Ratios compare equal-duration recorded buckets, not the total report period.\n\n")
	for _, d := range r.Inventory {
		fmt.Fprintf(&b, "### %s\n\n", cell(d.DeviceID))
		if d.Baseline == nil {
			b.WriteString("No saved baseline; drift comparison unavailable.\n\n")
			continue
		}
		base, drift := d.Baseline, d.Drift
		fmt.Fprintf(&b, "Baseline: %s; built %s; trained [%s, %s); measurement window %s; normal upper volume %d bytes.\n\n", cell(base.Version), timestamp(base.BuiltAt), timestamp(base.LearnedFrom), timestamp(base.LearnedUntil), cell(base.MeasurementWindow), base.NormalMaxBytes)
		if base.BuiltAfterPeriod {
			b.WriteString("This baseline was built at or after the report period ended.\n\n")
		}
		fmt.Fprintf(&b, "- Destinations absent from current baseline: %s\n", list(drift.NewDestinations))
		if drift.ProtocolComparisonAvailable {
			fmt.Fprintf(&b, "- Protocols absent from current baseline: %s\n", list(drift.NewProtocols))
		} else {
			b.WriteString("- Protocol comparison unavailable: baseline has no protocol profile.\n")
		}
		fmt.Fprintf(&b, "- Complete aligned buckets containing observations: %d; highest recorded bucket: %d bytes.\n", drift.FullAlignedBucketsWithObservations, drift.PeakBucketBytes)
		if drift.PeakToNormalMaxRatio != nil {
			fmt.Fprintf(&b, "- Highest bucket / baseline upper volume: %.2fx.\n", *drift.PeakToNormalMaxRatio)
		} else {
			b.WriteString("- Volume ratio unavailable: no comparable bucket or baseline upper volume is zero.\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("## Detected deviations\n\n| Finding | Identity | Risk | Current status | Created (UTC) | Summary | Review notes / reviewer |\n| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s / %s |\n", cell(f.ID), cell(f.DeviceID), cell(string(f.Risk)), cell(string(f.Status)), timestamp(f.CreatedAt), cell(f.Summary), cell(f.Notes), cell(f.ReviewedBy))
	}
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "\n### Notification / risk details: %s\n\nNotification: %s. %s\n\n", cell(f.ID), cell(string(f.NotificationStatus)), cell(f.NotificationError))
		if f.RiskAssessment != nil {
			fmt.Fprintf(&b, "Risk policy: %s. %s\n", cell(f.RiskAssessment.Policy), cell(f.RiskAssessment.Reason))
			for _, factor := range f.RiskAssessment.Factors {
				fmt.Fprintf(&b, "- %s\n", cell(factor))
			}
		}
	}
	if len(r.Findings) == 0 {
		b.WriteString("\nNo findings were created in this period.\n")
	}
	b.WriteString("\n## Interpretation and limitations\n\n")
	for _, limitation := range r.Limitations {
		fmt.Fprintf(&b, "- %s\n", limitation)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
func list(values []string) string {
	if len(values) == 0 {
		return "None recorded"
	}
	return cell(strings.Join(values, ", "))
}
