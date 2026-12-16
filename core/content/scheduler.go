package content

import (
	"context"
	"log/slog"
	"time"
)

// SchedulerInterval is how often scheduled publications are applied. The public reads already hide an
// entry past its unpublish time, so the interval only delays publications and cache purges.
const SchedulerInterval = 10 * time.Second

// PublishDue applies what is due, as the process's scheduler does every SchedulerInterval. A failure is
// logged and returns nothing: the next run tries again.
func (s *Service) PublishDue(ctx context.Context) error {
	if _, err := s.RunDue(ctx); err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "scheduled publishing failed", "error", err)
	}
	return nil
}
