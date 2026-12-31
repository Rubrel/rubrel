package sso

import "time"

// SetClock moves the clock of the service.
func (s *Service) SetClock(now func() time.Time) { s.now = now }
