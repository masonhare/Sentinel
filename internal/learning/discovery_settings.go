package learning

import (
	"context"
	"net"
	"project-sentinel/internal/discovery"
	"strings"
)

func (s *Service) SetDiscoveryNetworks(provider func() []*net.IPNet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.discoveryNetworks = provider
}
func (s *Service) DiscoveryNetworks() []string {
	s.mu.Lock()
	provider := s.discoveryNetworks
	s.mu.Unlock()
	result := []string{}
	if provider != nil {
		for _, n := range provider() {
			if n.IP.To4() != nil && n.IP.IsPrivate() {
				result = append(result, n.String())
			}
		}
	}
	return result
}
func (s *Service) DiscoverySettings() discovery.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.DiscoveryOptions != nil {
		return *s.state.DiscoveryOptions
	}
	return discovery.DefaultSettings()
}
func (s *Service) SaveDiscoverySettings(ctx context.Context, options discovery.Settings) error {
	options.CIDR = strings.TrimSpace(options.CIDR)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.discoveryNetworks == nil {
		return invalid("discovery is not available on this collector")
	}
	if err := options.Validate(s.discoveryNetworks()); err != nil {
		return invalid(err.Error())
	}
	if options.CIDR != "" {
		_, n, _ := net.ParseCIDR(options.CIDR)
		options.CIDR = n.String()
	}
	next := clone(s.state)
	next.DiscoveryOptions = &options
	return s.persist(ctx, next, nil)
}
