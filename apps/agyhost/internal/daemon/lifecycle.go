package daemon

import (
	"context"
	"fmt"
	"time"
)

// Start initializes and starts the daemon server with scheduler and reporting.
func Start(ctx context.Context, s *Server) error {
	if err := s.Start(ctx); err != nil {
		return err
	}

	// Schedule daily report if enabled
	if s.cfg.Reporting.Enabled {
		reportJob := func(jobCtx context.Context) error {
			md, html, err := s.GenerateReport(jobCtx)
			if err != nil {
				return err
			}
			// Toast notification (non-blocking)
			_ = s.sendToast(jobCtx, "Daily Report", fmt.Sprintf("Report generated: %s / %s", md, html))
			return nil
		}

		// Add named job with cron schedule and 0-30m jitter
		_, err := s.scheduler.AddNamedCronJob(ctx, "daily-report", s.cfg.Reporting.Schedule, reportJob, 30*time.Minute)
		if err != nil {
			return fmt.Errorf("schedule daily report: %w", err)
		}
	}

	return nil
}

// Stop gracefully shuts down the daemon server.
func Stop(s *Server) error {
	return s.Stop()
}
