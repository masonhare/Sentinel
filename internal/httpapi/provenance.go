package httpapi

// SetSimulation updates report provenance when an authenticated collector binds.
func (s *Server) SetSimulation(simulated bool) { s.simulation.Store(simulated) }
