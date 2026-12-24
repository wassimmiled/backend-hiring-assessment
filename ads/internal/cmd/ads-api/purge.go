package main

import (
	"context"
	"log/slog"
	"time"
)

// purger deletes the records that are no longer useful.
type purger interface {
	PurgeOldRecords(ctx context.Context, publicationsBefore, importsBefore, deletedAdsBefore time.Time) error
}

// runPurge periodically deletes the publications older than the quota window, the import records older than importRetention and the soft-deleted ads older than deletedAdRetention, until ctx is cancelled. Without it these tables only grow.
func runPurge(ctx context.Context, p purger, every, publicationWindow, importRetention, deletedAdRetention time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			// An hour of margin beyond the window avoids deleting an entry the quota check may still read.
			if err := p.PurgeOldRecords(ctx, now.Add(-publicationWindow-time.Hour), now.Add(-importRetention), now.Add(-deletedAdRetention)); err != nil {
				slog.ErrorContext(ctx, "unable to purge old records", "error", err)
			}
		}
	}
}
