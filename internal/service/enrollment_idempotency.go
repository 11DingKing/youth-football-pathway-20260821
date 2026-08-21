package service

import "github.com/11DingKing/youth-football-pathway-20260821/internal/domain"

func replayedIntake(existing *domain.AthleteEnrollment) (*domain.AthleteEnrollment, bool) {
	if existing == nil {
		return nil, false
	}
	return existing, false
}
