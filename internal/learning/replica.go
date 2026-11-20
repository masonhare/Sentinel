package learning

import "context"

// ReloadStoredState refreshes a read-only portal replica after synchronization.
// It starts neither learning nor discovery and is not used by local collectors.
func (s *Service) ReloadStoredState(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.load(ctx)
	if err != nil {
		return err
	}
	s.state = next
	return nil
}
