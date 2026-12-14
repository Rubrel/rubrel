package content

import (
	"context"
	"log/slog"
	"time"
)

// SchedulerInterval is how often scheduled publications are applied. The public reads already hide an
// entry past its unpublish time, so the interval only delays publications and cache purges.
const SchedulerInterval = 10 * time.Second

// StartScheduler applies what is due now, then every interval, until ctx ends or the returned function
// is called; that function returns once the last run is over.
func (s *Service) StartScheduler(ctx context.Context, interval time.Duration) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			if _, err := s.RunDue(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "scheduled publishing failed", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
