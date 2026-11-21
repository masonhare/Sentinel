package evaluate

import "time"

// ExperimentProgress reports real phase boundaries; elapsed is set on completion.
type ExperimentProgress func(phase string, elapsed time.Duration, done bool)

func startPhase(progress ExperimentProgress, name string) func() {
	if progress == nil {
		return func() {}
	}
	progress(name, 0, false)
	start := time.Now()
	return func() { progress(name, time.Since(start), true) }
}
