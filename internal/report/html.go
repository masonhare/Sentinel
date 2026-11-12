package report

import (
	"fmt"
	"html/template"
	"io"
	"project-sentinel/internal/core"
	"strings"
)

// HTML is a standalone, printable document. Network/analyst text is escaped by
// html/template; no remote resources, scripts, or raw user-provided markup.
func (r Summary) HTML(w io.Writer) error {
	type bar struct {
		Label        string
		Count, Width int
	}
	bars := []bar{}
	maxCount := 1
	for _, v := range r.Totals.ByRisk {
		if v > maxCount {
			maxCount = v
		}
	}
	for _, level := range []core.RiskLevel{core.RiskCritical, core.RiskHigh, core.RiskMedium, core.RiskLow} {
		v := r.Totals.ByRisk[level]
		bars = append(bars, bar{string(level), v, int(300 * float64(v) / float64(maxCount))})
	}
	view := struct {
		Summary
		Bars []bar
	}{r, bars}
	return auditHTML.Execute(w, view)
}

func auditBytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(n)
	i := 0
	for value >= 1000 && i < len(units)-1 {
		value /= 1000
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", value, units[i])
}

var auditHTML = template.Must(template.New("audit").Funcs(template.FuncMap{"rows": func() []int { return []int{0, 40, 80, 120} }, "time": timestamp, "bytes": auditBytes, "join": func(v []string) string { return strings.Join(v, ", ") }}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Sentinel behavioral audit</title>
<style>body{font:15px/1.55 system-ui,sans-serif;color:#172536;background:#f2f5f8;margin:0}main{max-width:1100px;margin:32px auto;padding:36px;background:white}h1{font-size:32px;margin:0}h2{margin-top:32px;color:#184d70}h3{margin-bottom:6px}small,.muted{color:#4b5c6c}.metrics{display:flex;flex-wrap:wrap;gap:16px;margin:24px 0}.metric{padding:14px;border:1px solid #cbd5df;flex:1;min-width:140px}.metric strong{display:block;font-size:25px}table{border-collapse:collapse;width:100%;margin:12px 0;font-size:13px}th,td{text-align:left;vertical-align:top;padding:10px;border-bottom:1px solid #cbd5df;overflow-wrap:anywhere}th{background:#edf2f6}svg{width:520px;max-width:100%;height:auto}.detail{border:1px solid #cbd5df;padding:12px;margin:12px 0;overflow-wrap:anywhere}pre{white-space:pre-wrap;font:inherit}.chart-label{font-size:14px;fill:#172536}@media print{body{background:white}main{margin:0;padding:0;max-width:none}thead{display:table-header-group}tr,.metric{break-inside:avoid}h2,h3{break-after:avoid}@page{margin:16mm}}</style></head>
<body><main><header><p class="muted">PROJECT SENTINEL &middot; EXECUTIVE AUDIT</p><h1>Network behavior and review outcomes</h1><p>Period: {{time .Start}} to {{time .End}} (end excluded, UTC)<br>Generated: {{time .GeneratedAt}}</p></header>
<p>{{.ExecutiveSummary}}</p><div class="metrics"><div class="metric"><strong>{{.Totals.ActiveIdentities}}</strong>Active address identities</div><div class="metric"><strong>{{.Totals.IdentitiesWithBaseline}}</strong>With saved baseline</div><div class="metric"><strong>{{bytes .Totals.Bytes}}</strong>Recorded traffic</div><div class="metric"><strong>{{.Totals.Findings}}</strong>Findings ({{.FindingsScope}})</div></div>
<p><strong>{{.Totals.OpenFindingsAllDates}} open findings across all dates.</strong> {{.Totals.FindingsInPeriod}} findings were created in the selected overview period. The findings table, risk chart and review outcomes cover <strong>{{.FindingsScope}}</strong>.</p>
<h2>Findings by risk ({{.FindingsScope}})</h2><svg viewBox="0 0 520 160" role="img" aria-label="Finding counts by risk; numeric values are included beside each bar">{{range $i,$b:=.Bars}}<g transform="translate(0,{{index (rows) $i}})"><text class="chart-label" x="0" y="19">{{$b.Label}}</text><rect x="95" y="4" height="22" width="{{$b.Width}}" fill="#24658c"/><text class="chart-label" x="415" y="20">{{$b.Count}}</text></g>{{end}}</svg>
<h2>Review outcomes ({{.FindingsScope}})</h2><table><thead><tr><th>Detected</th><th>Reviewing</th><th>Explained</th><th>Dismissed</th><th>With notes</th><th>Closed</th></tr></thead><tbody><tr><td>{{.Resolution.Detected}}</td><td>{{.Resolution.Reviewing}}</td><td>{{.Resolution.Explained}}</td><td>{{.Resolution.Dismissed}}</td><td>{{.Resolution.Annotated}}</td><td>{{printf "%.1f" .Resolution.ClosedPercent}}%</td></tr></tbody></table>
<h2>Active inventory</h2><p>{{.Totals.ObservationCount}} observations; {{.Totals.CollectorConnections}} collector-reported connections. Counts reflect captured address identities, not verified physical-device totals.</p><table><thead><tr><th>Name / address</th><th>Recorded bytes</th><th>Protocols</th><th>Last observed (UTC)</th></tr></thead><tbody>{{range .Inventory}}<tr><td>{{.Name}}<br>{{.DeviceID}}<br><small>MAC: {{join .MACs}}</small></td><td>{{bytes .Bytes}}</td><td>{{join .Protocols}}</td><td>{{time .LastObserved}}</td></tr>{{else}}<tr><td colspan="4">No stored activity in this period.</td></tr>{{end}}</tbody></table>
<h2>Baseline drift</h2>{{range .Inventory}}<article class="detail"><h3>{{.Name}} &middot; {{.DeviceID}}</h3>{{if .Baseline}}<p>Current baseline {{.Baseline.Version}} &middot; built {{time .Baseline.BuiltAt}} &middot; upper volume {{.Baseline.NormalMaxBytes}} bytes / {{.Baseline.MeasurementWindow}}.</p><p>Training: {{time .Baseline.LearnedFrom}} to {{time .Baseline.LearnedUntil}} (end excluded). {{.Baseline.SampleWindows}} measurement windows; {{.Baseline.ActiveWindows}} active. Median {{bytes .Baseline.MedianBytes}}; P95 {{bytes .Baseline.P95Bytes}}.</p><p>Approved destinations: {{join .Baseline.NormalDestinations}}<br>Protocols: {{join .Baseline.NormalProtocols}}<br>Domains: {{join .Baseline.NormalDomains}}</p>{{if .Baseline.BuiltAfterPeriod}}<p>Baseline was built after this report period; this is a current comparison.</p>{{end}}{{else}}<p>No saved baseline; comparison unavailable.</p>{{end}}{{with .Drift}}<p>New destinations: {{join .NewDestinations}}<br>New protocols: {{if .ProtocolComparisonAvailable}}{{join .NewProtocols}}{{else}}comparison unavailable{{end}}</p><p>Complete aligned buckets with observations: {{.FullAlignedBucketsWithObservations}}; highest bucket: {{.PeakBucketBytes}} bytes.{{with .PeakToNormalMaxRatio}} Peak / approved upper volume: {{printf "%.2f" .}}&times;.{{end}}</p>{{end}}</article>{{else}}<p>No active identities to compare.</p>{{end}}
<h2>Findings ({{.FindingsScope}})</h2>{{range .Findings}}<article class="detail"><h3>{{.Name}} &middot; {{.DeviceID}} &middot; {{.Risk}} &middot; {{.Status}}</h3><p>{{.Summary}}</p><p class="muted">{{.ID}} &middot; created {{time .CreatedAt}} &middot; detection baseline {{.DetectionBaselineVersion}} &middot; {{.EvidenceCount}} supporting observations</p>{{with .RiskAssessment}}<p>Risk policy: {{.Policy}} &middot; {{.Reason}}</p><ul>{{range .Factors}}<li>{{.}}</li>{{end}}</ul>{{end}}<p>Notification: {{.NotificationStatus}}{{if .NotificationError}} &middot; {{.NotificationError}}{{end}}</p>
<details open><summary>Supporting evidence ({{.EvidenceCount}})</summary><table><thead><tr><th>Observed (UTC)</th><th>Destination</th><th>Protocol</th><th>Traffic</th><th>Connections</th></tr></thead><tbody>{{range .Evidence}}<tr><td>{{time .ObservedAt}}</td><td>{{.Destination}}</td><td>{{.Protocol}}</td><td>{{bytes .Bytes}}</td><td>{{.Connections}}</td></tr>{{end}}</tbody></table></details>
{{if .Notes}}<pre>Review notes: {{.Notes}}</pre>{{end}}{{if .ReviewedBy}}<p>Reviewer: {{.ReviewedBy}}</p>{{end}}</article>{{else}}<p>No findings created in this period.</p>{{end}}
<h2>Interpretation and limitations</h2><ul>{{range .Limitations}}<li>{{.}}</li>{{end}}</ul><p class="muted">Use your browser's Print &rarr; Save as PDF to create a PDF copy. Recorded deviations do not establish attacks; human review is required.</p></main></body></html>`))
