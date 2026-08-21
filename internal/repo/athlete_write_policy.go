package repo

import "github.com/11DingKing/youth-football-pathway-20260821/internal/domain"

func persistAthleteUpdate(athlete *domain.Athlete) bool {
	return athlete.Status != domain.StatusEscalated
}
