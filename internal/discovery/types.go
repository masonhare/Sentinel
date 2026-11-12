package discovery

import "time"

type Service struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Name     string `json:"name"`
	Product  string `json:"product,omitempty"`
	Version  string `json:"version,omitempty"`
	Extra    string `json:"extra,omitempty"`
	Method   string `json:"method,omitempty"`
}
type Advertisement struct {
	CategoryHint string `json:"categoryHint,omitempty"`
	Service      string `json:"service"`
	Model        string `json:"model,omitempty"`
	Name         string `json:"name,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
}
type Fingerprint struct {
	DeviceType     string          `json:"deviceType,omitempty"`
	LocalMAC       string          `json:"localMac,omitempty"`
	Engine         string          `json:"engine"`
	Services       []Service       `json:"services,omitempty"`
	Model          string          `json:"model,omitempty"`
	Manufacturer   string          `json:"manufacturer,omitempty"`
	Evidence       []string        `json:"evidence,omitempty"`
	Advertisements []Advertisement `json:"advertisements,omitempty"`
	LocalCategory  string          `json:"localCategory,omitempty"`
	Error          string          `json:"error,omitempty"`
}
type EngineStatus struct {
	SweepReason     string    `json:"sweepReason"`
	NextSweepAt     time.Time `json:"nextSweepAt"`
	BatchNumber     int       `json:"batchNumber"`
	SweepPass       int       `json:"sweepPass"`
	ResetAt         time.Time `json:"resetAt"`
	SweepCompleted  int       `json:"sweepCompleted"`
	SweepTotal      int       `json:"sweepTotal"`
	SweepFinishedAt time.Time `json:"sweepFinishedAt"`
	SweepLimited    bool      `json:"sweepLimited"`
	BatchTotal      int       `json:"batchTotal"`
	BatchCompleted  int       `json:"batchCompleted"`
	ActiveTargets   []string  `json:"activeTargets"`
	ProbesCompleted int       `json:"probesCompleted"`
	ProbesPending   int       `json:"probesPending"`
	SweepRunning    bool      `json:"sweepRunning"`
	Available       bool      `json:"available"`
	Engine          string    `json:"engine"`
	Stage           string    `json:"stage"`
	Error           string    `json:"error,omitempty"`
	Hosts           int       `json:"hosts"`
	Scope           []string  `json:"scope"`
}
type Classification struct {
	Reason       string   `json:"reason,omitempty"`
	Category     string   `json:"category"`
	Group        string   `json:"group"`
	Manufacturer string   `json:"manufacturer,omitempty"`
	Model        string   `json:"model,omitempty"`
	Confidence   string   `json:"confidence"`
	Evidence     []string `json:"evidence"`
}
