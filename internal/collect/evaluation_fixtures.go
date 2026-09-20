package collect

import (
	"time"

	"project-sentinel/internal/core"
)

// EvaluationScenario groups observations that exercise a detector behavior.
type EvaluationScenario struct {
	Name         string
	Description  string
	Observations []core.Observation
}

var evaluationBaseTime = time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)

// NormalEvaluationScenario returns baseline observations for a small home network.
func NormalEvaluationScenario() EvaluationScenario {
	return evaluationScenario("normal-network", "Known devices contact routine destinations during normal activity windows.", normalEvaluationObservations())
}

// ChangedEvaluationScenarios returns controlled changes against the normal fixture.
func ChangedEvaluationScenarios() []EvaluationScenario {
	return []EvaluationScenario{
		evaluationScenario("new-device", "An unknown device appears with traffic to a routine destination.", []core.Observation{
			observation("unknown-phone", "updates.example.net", "https", 2100000, 12, evaluationBaseTime.Add(15*time.Minute)),
		}),
		evaluationScenario("volume-spike", "A known laptop sends much more traffic than its normal pattern.", []core.Observation{
			observation("laptop-a", "updates.example.net", "https", 92000000, 320, evaluationBaseTime.Add(30*time.Minute)),
		}),
		evaluationScenario("new-destination", "A known camera contacts a destination outside its normal pattern.", []core.Observation{
			observation("camera-front", "storage.unrecognized.example", "https", 8800000, 48, evaluationBaseTime.Add(45*time.Minute)),
		}),
		evaluationScenario("unusual-timing", "A known printer becomes active outside its usual daytime window.", []core.Observation{
			observation("printer-office", "updates.example.net", "https", 1400000, 7, evaluationBaseTime.Add(17*time.Hour)),
		}),
	}
}

func normalEvaluationObservations() []core.Observation {
	return []core.Observation{
		observation("laptop-a", "updates.example.net", "https", 4800000, 24, evaluationBaseTime),
		observation("laptop-a", "mail.example.net", "https", 2200000, 16, evaluationBaseTime.Add(10*time.Minute)),
		observation("camera-front", "video.example.net", "rtsp", 12500000, 8, evaluationBaseTime.Add(20*time.Minute)),
		observation("printer-office", "updates.example.net", "https", 900000, 4, evaluationBaseTime.Add(30*time.Minute)),
	}
}

func evaluationScenario(name string, description string, observations []core.Observation) EvaluationScenario {
	return EvaluationScenario{
		Name:         name,
		Description:  description,
		Observations: append([]core.Observation(nil), observations...),
	}
}

func observation(deviceID string, destination string, protocol string, bytes int64, connections int, observedAt time.Time) core.Observation {
	return core.Observation{
		DeviceID:    deviceID,
		Destination: destination,
		Protocol:    protocol,
		Bytes:       bytes,
		Connections: connections,
		ObservedAt:  observedAt,
	}
}
