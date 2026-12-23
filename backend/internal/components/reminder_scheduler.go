package components

import (
	"context"
	"log/slog"
	"time"
)

// ReminderScheduler runs a background ticker that invokes a dispatch callback until ctx is cancelled.
type ReminderScheduler struct {
	interval time.Duration
	dispatch func(ctx context.Context) error
	logger   *slog.Logger
}

// NewReminderScheduler creates a lifecycle-managed periodic scheduler.
func NewReminderScheduler(interval time.Duration, dispatch func(ctx context.Context) error, logger *slog.Logger) *ReminderScheduler {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &ReminderScheduler{
		interval: interval,
		dispatch: dispatch,
		logger:   logger,
	}
}

// Run executes dispatch on each tick until ctx is cancelled (graceful-shutdown).
func (s *ReminderScheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.dispatch(ctx); err != nil && ctx.Err() == nil {
				s.logger.Error("reminder dispatch tick failed", "error", err)
			}
		}
	}
}
