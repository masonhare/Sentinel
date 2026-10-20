package discovery

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// Rules describe reusable product/protocol patterns, never a user's IP, MAC or
// personal device label. Inference does not fabricate manufacturer/model data.
//
//go:embed fingerprints.json
var fingerprintData []byte

type fingerprintRule struct {
	ID, Category, Group, Hostname, Model, ServiceText string
	host, model, service                              *regexp.Regexp
}

var fingerprintRules = func() []fingerprintRule {
	var rules []fingerprintRule
	if err := json.Unmarshal(fingerprintData, &rules); err != nil {
		panic(err)
	}
	for i := range rules {
		r := &rules[i]
		if r.Hostname != "" {
			r.host = regexp.MustCompile(r.Hostname)
		}
		if r.Model != "" {
			r.model = regexp.MustCompile(r.Model)
		}
		if r.ServiceText != "" {
			r.service = regexp.MustCompile(r.ServiceText)
		}
	}
	return rules
}()

// Classify ranks independent evidence rather than accepting the first matching
// advertisement. This avoids DNS packet/map ordering changing the device type.
func Classify(name string, f Fingerprint, ports []int, vendor string) Classification {
	f.Advertisements = append([]Advertisement(nil), f.Advertisements...)
	sort.Slice(f.Advertisements, func(i, j int) bool {
		a, b := f.Advertisements[i], f.Advertisements[j]
		return a.Service+"|"+a.Model+"|"+a.Name+"|"+a.Manufacturer+"|"+a.CategoryHint < b.Service+"|"+b.Model+"|"+b.Name+"|"+b.Manufacturer+"|"+b.CategoryHint
	})
	for _, ad := range f.Advertisements {
		if f.Model == "" {
			f.Model = ad.Model
		}
		if f.Manufacturer == "" {
			f.Manufacturer = ad.Manufacturer
		}
	}
	if f.LocalCategory != "" {
		return classifySignal(name, f, ports, vendor)
	}
	type candidate struct {
		classification Classification
		rank           int
		id             string
	}
	var candidates []candidate
	add := func(c Classification, rank int, id string) {
		if c.Category != "Unknown device" {
			candidates = append(candidates, candidate{c, rank, id})
		}
	}
	// Generic media capabilities have lower specificity than a reported laptop,
	// phone or product model: a computer can advertise AirPlay as well.
	role := classifySignal("", Fingerprint{DeviceType: f.DeviceType}, nil, "")
	rank := 90
	if role.Category == "Media renderer" || role.Category == "Media server" {
		rank = 65
	}
	add(role, rank, "upnp-role")
	add(classifySignal("", Fingerprint{Model: f.Model, Manufacturer: f.Manufacturer}, nil, ""), 85, "model")
	for _, ad := range f.Advertisements {
		c := classifySignal("", Fingerprint{Advertisements: []Advertisement{ad}}, nil, "")
		rank := 90
		if c.Category == "AirPlay media device" || c.Category == "Casting/media device" {
			rank = 50
		}
		add(c, rank, "dns-sd:"+ad.Service+":"+ad.Model+":"+ad.CategoryHint)
	}
	printing, scanning := false, false
	for _, c := range candidates {
		printing = printing || c.classification.Category == "Printer"
		scanning = scanning || c.classification.Category == "Scanner"
	}
	if printing && scanning {
		reason := "Both printing and scanning services are advertised by this endpoint"
		add(Classification{Category: "Multifunction printer", Group: "Printers & scanners", Confidence: "corroborated", Reason: reason}, 92, "print-and-scan")
	}
	add(classifySignal("", Fingerprint{Services: f.Services}, ports, ""), 70, "service-product")
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	hostCandidate := classifySignal(host, Fingerprint{}, ports, "")
	rank = 35
	if hostCandidate.Confidence == "corroborated" {
		rank = 60
	}
	add(hostCandidate, rank, "hostname-pattern")
	match := func(rule fingerprintRule, value, source string, rank int, confidence string) {
		if value == "" {
			return
		}
		reason := source + " suggests " + rule.Category + ": " + cleanEvidence(value) + ". This is an identification hint, not a verified hardware identity."
		add(Classification{Category: rule.Category, Group: rule.Group, Confidence: confidence, Reason: reason, Evidence: []string{reason}}, rank, rule.ID+":"+source+":"+value)
	}
	for _, rule := range fingerprintRules {
		if rule.host != nil && rule.host.MatchString(host) {
			match(rule, host, "Network hostname", 35, "hostname inference")
		}
		if rule.model != nil && rule.model.MatchString(f.Model) {
			match(rule, f.Model, "Advertised model text", 85, "service inference")
		}
		for _, ad := range f.Advertisements {
			if rule.model != nil && rule.model.MatchString(ad.Model) {
				match(rule, ad.Model, "Advertised model text", 85, "service inference")
			}
			if (rule.host != nil && rule.host.MatchString(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(ad.Name)), " ", "-"))) || (rule.model != nil && rule.model.MatchString(ad.Name)) {
				match(rule, ad.Name, "Advertised device name", 45, "hostname inference")
			}
		}
		for _, service := range f.Services {
			text := strings.TrimSpace(service.Product + " " + service.Extra)
			if rule.service != nil && rule.service.MatchString(text) {
				match(rule, text, "Service response", 70, "service inference")
			}
		}
	}
	if len(candidates) == 0 {
		return classifySignal(name, f, ports, vendor)
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rank != candidates[j].rank {
			return candidates[i].rank > candidates[j].rank
		}
		return candidates[i].id < candidates[j].id
	})
	result := candidates[0].classification
	if result.Model == "" {
		result.Model = f.Model
	}
	result.Manufacturer = f.Manufacturer
	// Signal rules may infer a product-family manufacturer; retain its qualified
	// metadata only when no explicit manufacturer was returned by the device.
	if result.Manufacturer == "" {
		result.Manufacturer = candidates[0].classification.Manufacturer
	}
	seen := map[string]bool{}
	result.Evidence = nil
	for _, item := range candidates {
		if !seen[item.classification.Reason] {
			result.Evidence = append(result.Evidence, item.classification.Reason)
			seen[item.classification.Reason] = true
		}
		if item.rank >= 70 && item.classification.Group != result.Group {
			result.Evidence = append(result.Evidence, "Conflicting role evidence: "+item.classification.Category+". A host can expose multiple services; the selected category is not a verified physical-device identity.")
		}
	}
	return result
}
