package ghep

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/navikt/ghep/internal/sql/gensql"
)

const deliveryRetention = 7 * 24 * time.Hour

func RunDeliveryCleanupScheduler(ctx context.Context, log *slog.Logger, db *gensql.Queries) {
	log.Info("Starting delivery cleanup scheduler", "retention", deliveryRetention)

	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	cleanup := func() {
		cutoff := time.Now().Add(-deliveryRetention)

		rows, err := db.DeleteDeliveriesBefore(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true})
		if err != nil {
			log.Error("Deleting old deliveries", "error", err)
			return
		}

		if rows > 0 {
			log.Info("Deleted old deliveries", "count", rows, "cutoff", cutoff)
		}
	}

	cleanup()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleanup()
		}
	}
}
