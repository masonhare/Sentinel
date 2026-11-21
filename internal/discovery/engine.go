package discovery

import (
	"context"
	"net"
	"project-sentinel/internal/core"
	"sort"
	"sync"
	"time"
)

type engineDeps struct {
	changes       <-chan struct{}
	networks      func() []*net.IPNet
	neighbors     func(context.Context) map[string]string
	probe         func(context.Context, string) Evidence
	sweep         func(context.Context, []string) []Evidence
	sweepProgress func(context.Context, []string, func(int, int)) []Evidence
	local         func(context.Context, []*net.IPNet) []Evidence
	interval      time.Duration
}

func localEvidence(interfaces map[string]LocalInterface, nets []*net.IPNet, profile Fingerprint, now time.Time) []Evidence {
	result := []Evidence{}
	for ip, iface := range interfaces {
		if !onLink(ip, nets) {
			continue
		}
		f := profile
		f.LocalMAC = iface.MAC
		result = append(result, Evidence{IP: ip, MAC: iface.MAC, Name: iface.Name, Source: "local-host", Reachable: true, Checked: now, Fingerprint: f})
	}
	return result
}

// Each reset gets an independent discovery generation. Cancel and join old
// workers before starting fresh, rather than reusing their counters or queues.
func runEngine(ctx context.Context, devices core.DeviceReader, sink Sink, deps engineDeps) {
	if provider, ok := sink.(interface{ SetDiscoveryNetworks(func() []*net.IPNet) }); ok {
		provider.SetDiscoveryNetworks(deps.networks)
	}
	settings := func() Settings {
		if provider, ok := sink.(interface{ DiscoverySettings() Settings }); ok {
			return provider.DiscoverySettings()
		}
		return DefaultSettings()
	}
	reader, ok := sink.(interface{ ResetAfter() time.Time })
	if !ok {
		runEpoch(ctx, devices, sink, deps, time.Time{})
		return
	}
	for ctx.Err() == nil {
		epoch := reader.ResetAfter()
		options := settings()
		epochCtx, cancel := context.WithCancel(ctx)
		finished := make(chan struct{})
		go func() { defer close(finished); runEpoch(epochCtx, devices, sink, deps, epoch) }()
		ticker := time.NewTicker(100 * time.Millisecond)
		changed := false
		for !changed {
			select {
			case <-ctx.Done():
				cancel()
				<-finished
				ticker.Stop()
				return
			case <-finished:
				cancel()
				ticker.Stop()
				return
			case <-ticker.C:
				changed = !reader.ResetAfter().Equal(epoch) || settings() != options
			}
		}
		cancel()
		<-finished
		ticker.Stop()
	}
}
func runEpoch(ctx context.Context, devices core.DeviceReader, sink Sink, deps engineDeps, resetAt time.Time) {

	if ctx.Err() != nil {
		return
	}
	options := DefaultSettings()
	if provider, ok := sink.(interface{ DiscoverySettings() Settings }); ok {
		options = provider.DiscoverySettings()
	}
	sweepInterval := time.Duration(options.SweepMinutes) * time.Minute
	recheckInterval := time.Duration(options.RecheckMinutes) * time.Minute
	var mu sync.Mutex
	status := EngineStatus{RestrictedScope: options.CIDR, Available: true, Engine: "native", Stage: "identifying", ResetAt: resetAt}
	publish := func(update func(*EngineStatus)) {
		mu.Lock()
		defer mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		update(&status)
		copy := status
		copy.Scope = append([]string(nil), status.Scope...)
		copy.ActiveTargets = append([]string(nil), status.ActiveTargets...)
		if reporter, ok := sink.(interface{ DiscoveryState(EngineStatus) }); ok {
			reporter.DiscoveryState(copy)
		}
	}
	save := func(e Evidence) {
		if ctx.Err() != nil {
			return
		}
		if err := sink.Enrich(ctx, e); err != nil && ctx.Err() == nil {
			publish(func(s *EngineStatus) { s.Error = "Device identity could not be saved; discovery will retry." })
		}
	}
	// A reset's cutover can be the next one-second boundary. Do not publish
	// local identities or start discovery on the old side of that boundary.
	if delay := time.Until(resetAt); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
	publish(func(*EngineStatus) {})
	// Publish OS-owned identity immediately, before any subnet-wide network work.
	for _, e := range deps.local(ctx, deps.networks()) {
		save(e)
	}
	wake := make(chan struct{}, 1)
	var worker sync.WaitGroup
	worker.Add(1)
	go func() {
		defer worker.Done()
		ticker := time.NewTicker(sweepInterval)
		defer ticker.Stop()
		reason := "initial"
		for {
			if ctx.Err() != nil {
				return
			}
			nets := deps.networks()
			scopes, scopeError := configuredScopes(nets, options.CIDR)
			if options.PassiveOnly {
				publish(func(s *EngineStatus) { s.Stage = "passive"; s.Scope = scopes; s.Error = scopeError })
				<-ctx.Done()
				return
			}
			started := time.Now().UTC()
			publish(func(s *EngineStatus) {
				s.SweepRunning = true
				s.SweepReason = reason
				s.NextSweepAt = time.Time{}
				s.SweepPass++
				s.Scope = scopes
				s.Error = scopeError
				s.SweepCompleted = 0
				s.SweepTotal = 0
				s.SweepLimited = false
			})
			sweepCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
			var found []Evidence
			if deps.sweepProgress != nil {
				found = deps.sweepProgress(sweepCtx, scopes, func(done, total int) {
					publish(func(s *EngineStatus) { s.SweepCompleted = done; s.SweepTotal = total })
				})
			} else {
				found = deps.sweep(sweepCtx, scopes)
			}
			limited := sweepCtx.Err() != nil && ctx.Err() == nil
			cancel()
			searchNets := []*net.IPNet{}
			for _, scope := range scopes {
				if _, n, err := net.ParseCIDR(scope); err == nil {
					searchNets = append(searchNets, n)
				}
			}
			for _, e := range found {
				if onLink(e.IP, searchNets) {
					e.Checked = started
					save(e)
				}
			}
			publish(func(s *EngineStatus) {
				s.SweepRunning = false
				s.SweepFinishedAt = time.Now().UTC()
				s.NextSweepAt = s.SweepFinishedAt.Add(sweepInterval)
				s.SweepLimited = limited
				s.Hosts = len(found)
				if limited {
					s.Error = "Subnet discovery reached its time limit; known-device identification continues independently."
				}
			})
			select {
			case wake <- struct{}{}:
			default:
			}
			// Each completed search starts a fresh periodic interval.
			ticker.Reset(sweepInterval)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reason = "scheduled"
			}
		}
	}()
	defer worker.Wait()
	checked := map[string]time.Time{}
	scan := func() {
		if options.PassiveOnly {
			return
		}
		nets := deps.networks()
		if options.CIDR != "" {
			scopes, warning := configuredScopes(nets, options.CIDR)
			if warning != "" || len(scopes) == 0 {
				return
			}
			_, subnet, _ := net.ParseCIDR(scopes[0])
			nets = []*net.IPNet{subnet}
		}
		items, err := devices.ListDevices(ctx)
		if err != nil {
			return
		}
		known := map[string]bool{}
		for _, d := range items {
			known[d.DeviceID] = true
		}
		if reader, ok := sink.(interface{ DiscoveredDevices() []string }); ok {
			for _, ip := range reader.DiscoveredDevices() {
				if !known[ip] {
					items = append(items, core.DeviceTraffic{DeviceID: ip})
					known[ip] = true
				}
			}
		}
		due := []core.DeviceTraffic{}
		for _, d := range items {
			if onLink(d.DeviceID, nets) && time.Since(checked[d.DeviceID]) >= recheckInterval {
				due = append(due, d)
			}
		}
		sort.Slice(due, func(i, j int) bool {
			if due[i].LastSeen.Equal(due[j].LastSeen) {
				return due[i].DeviceID < due[j].DeviceID
			}
			return due[i].LastSeen.After(due[j].LastSeen)
		})
		// Bound each pass so a large inventory cannot monopolize the identifier.
		pending := len(due)
		if len(due) > 16 {
			due = due[:16]
		}
		if pending == 0 {
			return
		}
		publish(func(s *EngineStatus) {
			s.Stage = "fingerprinting"
			s.ProbesPending = pending
			s.BatchTotal = len(due)
			s.BatchNumber++
			s.BatchCompleted = 0
			s.ActiveTargets = nil
		})
		neighbors := deps.neighbors(ctx)
		slots := make(chan struct{}, 4)
		var probes sync.WaitGroup
		for _, d := range due {
			if ctx.Err() != nil {
				break
			}
			checked[d.DeviceID] = time.Now()
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				probes.Wait()
				return
			}
			probes.Add(1)
			go func(ip string) {
				defer probes.Done()
				defer func() { <-slots }()
				publish(func(s *EngineStatus) { s.ActiveTargets = append(s.ActiveTargets, ip); sort.Strings(s.ActiveTargets) })
				probeCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
				e := deps.probe(probeCtx, ip)
				cancel()
				if e.MAC == "" {
					e.MAC = neighbors[ip]
				}
				if ctx.Err() == nil {
					save(e)
					publish(func(s *EngineStatus) {
						s.ProbesCompleted++
						s.ProbesPending--
						s.BatchCompleted++
						for i, target := range s.ActiveTargets {
							if target == ip {
								s.ActiveTargets = append(s.ActiveTargets[:i], s.ActiveTargets[i+1:]...)
								break
							}
						}
					})
				}
			}(d.DeviceID)
		}
		probes.Wait()
		publish(func(s *EngineStatus) {
			if s.ProbesPending > 0 {
				s.Stage = "identifying"
			} else {
				s.Stage = "ready"
			}
		})
	}
	timer := time.NewTicker(deps.interval)
	defer timer.Stop()
	for {
		scan()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-deps.changes:
			// Identify new input addresses directly. An arrival must not restart
			// the subnet-wide search; that runs only initially and on schedule.
		case <-wake:
		}
	}
}
