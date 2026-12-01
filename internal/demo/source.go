package demo

import (
	"context"
	"errors"
	"fmt"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
	"project-sentinel/internal/health"
	"project-sentinel/internal/learning"
	"sync"
	"time"
)

// Source substitutes only the incoming observations and identity evidence.
// Ingestion, learning, approval, detection, review and reports remain App code.
type Source struct {
	mu                 sync.Mutex
	Learning           *learning.Service
	Baselines          core.BaselineReader
	Now                func() time.Time
	startedAt, resetAt time.Time
	ticks              int
	changes            chan struct{}
	activeCount        int
	buffer             *collect.StreamingBuffer
	lastFlush          time.Time
	lastHeartbeat      time.Time
}

func (s *Source) clock() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}
func (s *Source) ageLocked(now time.Time) time.Duration {
	reset := s.Learning.ResetAfter()
	if s.startedAt.IsZero() || !s.resetAt.Equal(reset) {
		s.startedAt = now
		s.resetAt = reset
		s.activeCount = 0
		s.buffer = collect.NewWindowedStreamingBuffer(10000, time.Second)
		s.lastFlush = now
		if reset.After(now) {
			s.startedAt = reset
		}
	}
	return now.Sub(s.startedAt)
}
func (s *Source) active() []deviceSpec {
	s.mu.Lock()
	defer s.mu.Unlock()
	return discoveryPopulation(s.ageLocked(s.clock()))
}

// Collect returns observations from the configured input source.
func (s *Source) Collect(ctx context.Context) ([]core.Observation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.Learning == nil {
		return nil, errors.New("simulation learning service is not connected")
	}
	now := s.clock()
	age := s.ageLocked(now)
	if now.Before(s.Learning.ResetAfter()) {
		return nil, nil
	}
	// Windows clock corrections can repeat or move UTC timestamps backwards.
	// Wait for time to advance instead of terminating the collector or inventing
	// observations/verified coverage at a synthetic future timestamp.
	if !s.lastHeartbeat.IsZero() && !now.After(s.lastHeartbeat) {
		return nil, nil
	}
	if err := s.Learning.Heartbeat(ctx, "synthetic-source", now); err != nil {
		return nil, err
	}
	s.lastHeartbeat = now
	s.ticks++
	var result []core.Observation
	learning := s.Learning.IsLearning()
	for _, d := range trafficPopulation(age) {
		i := populationIndex(d.ID)
		volume := int64(50 + (s.ticks+i)%5*5)
		destination := "updates.clinic.test"
		// Only observation contents vary. The real detector assigns the risk.
		if !learning && s.Baselines != nil {
			b, err := s.Baselines.GetCurrent(ctx, d.ID)
			if err == nil {
				seconds := int(now.Sub(b.BuiltAt).Seconds())
				if seconds >= 20 {
					if seconds%30 < 3 && i%3 == (seconds/30)%3 {
						destination = fmt.Sprintf("service-%d-%d.example.test", i, seconds/30)
					}
					if seconds%120 >= 60 && seconds%120 < 70 && i%7 == (seconds/120)%7 {
						volume = 10000
					}
					if seconds%480 >= 180 && seconds%480 < 190 && i == (seconds/480)%9 {
						volume = 10_000_000
					}
					offset := time.Duration(now.Hour())*time.Hour + time.Duration(now.Minute())*time.Minute + time.Duration(now.Second())*time.Second
					inHours := false
					for _, w := range b.NormalActivity {
						inHours = inHours || (offset >= w.Start && offset < w.End)
					}
					if seconds%1800 >= 900 && seconds%1800 < 910 && i == (seconds/1800)%9 && b.TimingReady && !inHours {
						volume = 25_000_000
						destination = fmt.Sprintf("rare-transfer-%d.example.test", seconds/1800)
					}
				}
				// The laptop's new backup upload is evidence to investigate,
				// not a prewritten attack conclusion or off-hours claim.
				if i == 3 && seconds%120 >= 20 && seconds%120 < 30 {
					destination = "backup-vault.healthbackup.test"
					volume = 1_550_000
				}

			} else if !errors.Is(err, core.ErrBaselineNotFound) {
				return nil, err
			}
		}
		s.Learning.ObservedSource(d.ID, now)
		result = append(result, core.Observation{DeviceID: d.ID, Destination: destination, Protocol: d.Protocol, Bytes: volume, Connections: 1, ObservedAt: now})
	}
	if len(result) > s.activeCount {
		if s.changes == nil {
			s.changes = make(chan struct{}, 1)
		}
		select {
		case s.changes <- struct{}{}:
		default:
		}
	}
	s.activeCount = len(result)
	for _, o := range result {
		if !s.buffer.Add(o) {
			s.buffer.Discard()
		}
	}
	if now.Sub(s.lastFlush) < 5*time.Second {
		return nil, nil
	}
	s.lastFlush = now
	return s.buffer.Drain(), nil
}

// CollectionDiagnostics reports measured capture and buffering counters.
func (s *Source) CollectionDiagnostics() health.CollectionDiagnostics {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buffer == nil {
		s.buffer = collect.NewWindowedStreamingBuffer(10000, time.Second)
	}
	r := s.buffer.CollectionDiagnostics(5 * time.Second)
	r.Running = s.ticks > 0
	r.Unit = "synthetic_observations"
	r.Note = "Synthetic observations use the production bounded streaming buffer with one-second measurement buckets and five-second flushes. No packet driver or receiver socket is used."
	return r
}

func (s *Source) changeEvents() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.changes == nil {
		s.changes = make(chan struct{}, 1)
	}
	return s.changes
}
