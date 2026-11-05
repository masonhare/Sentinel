package report

import (
	"bytes"
	"project-sentinel/internal/core"
	"strings"
	"testing"
)

func TestHTMLEscapesEvidenceAndIncludesPrintableCharts(t *testing.T) {
	r := Summary{ExecutiveSummary: "<script>alert(1)</script>", Totals: Totals{ByRisk: map[core.RiskLevel]int{core.RiskHigh: 2}}, Inventory: []Device{{DeviceID: "device", Name: `<img src=x onerror=alert(1)>`}}, Findings: []Finding{{Summary: "<svg/onload=alert(1)>", Notes: "</pre><script>bad()</script>"}}, Limitations: []string{"Capture can be partial"}}
	var b bytes.Buffer
	if err := r.HTML(&b); err != nil {
		t.Fatal(err)
	}
	html := b.String()
	for _, unsafe := range []string{"<script>", "<img src=x", "<svg/onload", "http://", "https://"} {
		if strings.Contains(html, unsafe) {
			t.Fatal("unsafe markup or remote dependency", unsafe)
		}
	}
	for _, expected := range []string{"<!doctype html>", "&lt;script&gt;", "@media print", "<svg", `width="300"`, "Capture can be partial", "Save as PDF"} {
		if !strings.Contains(html, expected) {
			t.Fatal("missing", expected)
		}
	}
}
