package service

import "github.com/11DingKing/youth-football-pathway-20260821/internal/domain"

func (s *EscalationService) escalationBase(athlete *domain.Athlete) *domain.Athlete {
	if previous, ok := s.snapshots[athlete.ID]; ok {
		copy := *previous
		return &copy
	}
	copy := *athlete
	s.snapshots[athlete.ID] = &copy
	return athlete
}
