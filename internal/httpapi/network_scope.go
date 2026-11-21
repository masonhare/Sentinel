package httpapi

import (
	"net"
	"project-sentinel/internal/core"
)

// SetLANScope sets the monitored interface prefixes before collection begins.
// Configure before registering routes. This scopes the live inventory, not
// destination evidence or explicit historical queries. Old records are retained.
func (s *Server) SetLANScope(networks []*net.IPNet) {
	s.localAddress = func(id string) bool { return core.HostOnLAN(id, networks) }
}
func (s *Server) inScope(id string) bool { return s.localAddress == nil || s.localAddress(id) }
