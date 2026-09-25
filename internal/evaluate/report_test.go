package evaluate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestScore(t *testing.T) {
	a := Finding{Rule: "new-device", DeviceID: "phone"}
	b := Finding{Rule: "volume-spike", DeviceID: "phone"}
	c := Finding{Rule: "new-device", DeviceID: "other"}
	d := Finding{Rule: "new-destination", DeviceID: "camera", Destination: "a.example"}
	e := d
	e.Destination = "b.example"
	for _, tc := range []struct {
		name               string
		expected, detected []Finding
		want               Metrics
	}{
		{"empty", nil, nil, Metrics{}},
		{"correct reordered", []Finding{a, b}, []Finding{b, a}, Metrics{2, 2, 2, 0, 0}},
		{"missed", []Finding{a, b}, []Finding{a}, Metrics{2, 1, 1, 0, 1}},
		{"false alarm", nil, []Finding{a}, Metrics{0, 1, 0, 1, 0}},
		{"duplicate", []Finding{a}, []Finding{a, a}, Metrics{1, 2, 1, 1, 0}},
		{"wrong rule", []Finding{a}, []Finding{b}, Metrics{1, 1, 0, 1, 1}},
		{"wrong device", []Finding{a}, []Finding{c}, Metrics{1, 1, 0, 1, 1}},
		{"wrong destination", []Finding{d}, []Finding{e}, Metrics{1, 1, 0, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Score(tc.expected, tc.detected); got != tc.want {
				t.Fatalf("got %+v; want %+v", got, tc.want)
			}
		})
	}
}

func TestReport(t *testing.T) {
	first, err := Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	second, err := Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Scenarios) != 5 {
		t.Fatalf("expected five scenarios, got %d", len(first.Scenarios))
	}
	if first.Totals != (Metrics{4, 4, 4, 0, 0}) {
		t.Fatalf("totals: %+v", first.Totals)
	}
	for _, result := range first.Scenarios {
		count := 1
		if result.Name == "normal-network" {
			count = 0
		}
		if result.Metrics != (Metrics{count, count, count, 0, 0}) {
			t.Fatalf("%s: %+v", result.Name, result.Metrics)
		}
		if !reflect.DeepEqual(result.Expected, result.Detected) {
			t.Fatalf("%s: wrong findings", result.Name)
		}
		if result.DetectionLatencyNS < 0 {
			t.Fatal("negative latency")
		}
	}
	var output bytes.Buffer
	if err := first.WriteJSON(&output); err != nil {
		t.Fatal(err)
	}
	var decoded Report
	if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, decoded) {
		t.Fatal("JSON lost report data")
	}
	// Execution time varies, but findings and counts must be repeatable.
	for i := range first.Scenarios {
		first.Scenarios[i].DetectionLatencyNS = 0
		second.Scenarios[i].DetectionLatencyNS = 0
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("non-repeatable report")
	}
}

var errOutput = errors.New("output unavailable")

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errOutput }

func TestReportErrors(t *testing.T) {
	if err := (Report{}).WriteJSON(brokenWriter{}); !errors.Is(err, errOutput) {
		t.Fatalf("output error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
