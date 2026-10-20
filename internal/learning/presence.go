package learning

import "time"

// ObservedSource records packets sent by an address, not packets merely sent to
// it. Old imported traffic and destination MAC associations cannot prove presence.
func (s *Service) ObservedSource(ip string, at time.Time) {
	if ip == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if at.Before(s.state.ResetAt) || (len(s.state.Identities) >= 4096 && s.state.Identities[ip].IP == "") {
		return
	}
	id := s.state.Identities[ip]
	id.IP = ip
	if at.After(id.LastTrafficAt) {
		id.LastTrafficAt = at.UTC()
	}
	s.state.Identities[ip] = id
}
