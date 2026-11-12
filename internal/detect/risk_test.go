package detect

import (
	"context"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
	"reflect"
	"testing"
	"time"
)

func TestRiskPolicyRequiresCorroboration(t *testing.T) {
	at := time.Date(2026, 11, 10, 2, 0, 0, 0, time.UTC)
	cases := []struct {
		name          string
		bytes         int64
		count         int
		novel, timing bool
		want          core.RiskLevel
	}{
		{"novelty alone", 500, 1, true, false, core.RiskLow},
		{"moderate volume", 4000, 2, false, false, core.RiskMedium},
		{"large ratio tiny bytes", 50000, 5, true, false, core.RiskMedium},
		{"substantial volume", 10000000, 2, false, false, core.RiskHigh},
		{"huge volume alone", 100000000, 5, false, true, core.RiskHigh},
		{"unknown timing", 100000000, 5, true, false, core.RiskHigh},
		{"corroborated extreme", 100000000, 5, true, true, core.RiskCritical},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bases := store.NewBaselineMemoryStore()
			b := core.BaselineSnapshot{DeviceID: "host", Version: "approved", LearnedFrom: at.Add(-8 * 24 * time.Hour), LearnedUntil: at.Add(-24 * time.Hour), BuiltAt: at.Add(-24 * time.Hour), MeasurementWindow: time.Hour, NormalVolume: core.ByteRange{Max: 1000}, NormalDestinations: []string{"known"}, NormalActivity: []core.DailyActivityWindow{{Start: 9 * time.Hour, End: 17 * time.Hour}}, TimingReady: tc.timing}
			if !tc.timing {
				b.NormalActivity = []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}
			}
			if err := bases.Save(context.Background(), b); err != nil {
				t.Fatal(err)
			}
			obs := []core.Observation{}
			dest := "known"
			if tc.novel {
				dest = "unfamiliar"
			}
			for i := 0; i < tc.count; i++ {
				obs = append(obs, core.Observation{DeviceID: "host", Destination: dest, Protocol: "https", Bytes: tc.bytes / int64(tc.count), ObservedAt: at.Add(time.Duration(i) * time.Second)})
			}
			d, _ := New(bases, DefaultConfig())
			got, err := d.Detect(context.Background(), obs, at, at.Add(time.Hour), at.Add(time.Hour))
			if err != nil || len(got) == 0 {
				t.Fatalf("%v %v", got, err)
			}
			highest := core.RiskLow
			for _, c := range got {
				if c.Risk == core.RiskCritical {
					highest = c.Risk
					break
				}
				if c.Risk == core.RiskHigh {
					highest = c.Risk
				}
				if c.Risk == core.RiskMedium && highest == core.RiskLow {
					highest = c.Risk
				}
				if c.RiskAssessment == nil || c.RiskAssessment.Reason == "" {
					t.Fatal("missing reason")
				}
			}
			if highest != tc.want {
				t.Fatalf("got %s want %s", highest, tc.want)
			}
			for i, j := 0, len(obs)-1; i < j; i, j = i+1, j-1 {
				obs[i], obs[j] = obs[j], obs[i]
			}
			again, err := d.Detect(context.Background(), obs, at, at.Add(time.Hour), at.Add(time.Hour))
			if err != nil || !reflect.DeepEqual(got, again) {
				t.Fatal("classification depends on input ordering", err)
			}
		})
	}
}
