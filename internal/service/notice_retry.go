package service

import (
	"time"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

func scheduleGuardianNoticeRetry(receipt *domain.GuardianNotice, now time.Time, base time.Duration) {
	receipt.Status = domain.GuardianNoticeDelivering
	receipt.LeaseUntil = nil
	receipt.NextAttemptAt = now.Add(base * time.Duration(1<<min(receipt.Attempt-1, 8)))
}
