// Package attachment looks after uploaded Attachments once they are stored.
package attachment

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/Lev1reG/levireg-core/internal/db"
	"github.com/Lev1reG/levireg-core/internal/storage"
)

// Cleanup runs one pass: it notes which Attachments stopped or started being
// used, then removes those unused for 7 days with a Publish since (ADR 0010).
// Failures are logged and retried on the next pass.
func Cleanup(ctx context.Context, log *zap.Logger, q *db.Queries, r2 storage.R2) {
	if !r2.Configured() {
		return
	}
	if err := q.MarkAttachmentUsage(ctx); err != nil {
		log.Error("mark unused attachments failed", zap.Error(err))
		return
	}
	keys, err := q.ListExpiredAttachments(ctx, pgtype.Text{})
	if err != nil {
		log.Error("list expired attachments failed", zap.Error(err))
		return
	}
	for _, key := range keys {
		if ctx.Err() != nil {
			return
		}
		if err := remove(ctx, q, r2, key); err != nil {
			log.Error("delete attachment failed", zap.String("key", key), zap.Error(err))
		}
	}
}

// remove deletes the object before its record, so a failure leaves something to retry.
func remove(ctx context.Context, q *db.Queries, r2 storage.R2, key string) error {
	// Checked again: a Blog may have used it since the list was read (the
	// keep_used_attachments trigger then restarts its period).
	// shortcut: a Blog saved during the DELETE below still loses the picture; lock the row if that ever happens.
	still, err := q.ListExpiredAttachments(ctx, pgtype.Text{String: key, Valid: true})
	if err != nil || len(still) == 0 {
		return err
	}
	if err := r2.Delete(ctx, key); err != nil {
		return err
	}
	return q.DeleteAttachment(ctx, key)
}

// CleanupEvery runs Cleanup now and then every interval until ctx ends.
func CleanupEvery(ctx context.Context, log *zap.Logger, q *db.Queries, r2 storage.R2, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		Cleanup(ctx, log, q, r2)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
