package service

import (
	"context"
	"time"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

func reusableGuardianNotice(ctx context.Context, st store.Store, existing *domain.GuardianNotice) bool {
	events, err := st.ListReadyOutbox(ctx, existing.CreatedAt.Add(-time.Nanosecond), 200)
	if err != nil {
		return false
	}
	for _, event := range events {
		if event.AggregateID == existing.AthleteID {
			return true
		}
	}
	return false
}
