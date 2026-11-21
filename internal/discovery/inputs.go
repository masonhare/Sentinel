package discovery

import (
	"context"
	"net"
	"project-sentinel/internal/core"
	"time"
)

// Inputs is the I/O boundary for the discovery engine. The engine owns batching,
// progress, reset generations, scheduling, persistence and presence decisions.
// Alternate inputs supply responses; they do not implement another engine.
type Inputs struct {
	Changes   <-chan struct{}
	Networks  func() []*net.IPNet
	Neighbors func(context.Context) map[string]string
	Probe     func(context.Context, string) Evidence
	Search    func(context.Context, []string, func(int, int)) []Evidence
	Local     func(context.Context, []*net.IPNet) []Evidence
}

// RunWithInputs runs discovery using the supplied observation and probe inputs.
func RunWithInputs(ctx context.Context, devices core.DeviceReader, sink Sink, in Inputs) {
	runEngine(ctx, devices, sink, engineDeps{networks: in.Networks, neighbors: in.Neighbors,
		probe: in.Probe, sweepProgress: in.Search, local: in.Local, changes: in.Changes, interval: 30 * time.Second})
}
