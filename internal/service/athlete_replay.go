package service

import (
	"fmt"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

func existingAthleteConflict(athlete *domain.Athlete) error {
	return fmt.Errorf("athlete %s already registered: %w", athlete.ExternalRef, domain.ErrDuplicate)
}
