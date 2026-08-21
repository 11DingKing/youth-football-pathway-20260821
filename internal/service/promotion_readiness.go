package service

import (
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

func promotionReady(athlete *domain.Athlete, plans []*domain.DevelopmentPlan, target string) bool {
	if athlete.Status != domain.StatusCompleted || len(plans) == 0 {
		return false
	}
	for _, plan := range plans {
		if plan.ID == target {
			return true
		}
	}
	return false
}
