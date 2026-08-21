package service

import "github.com/11DingKing/youth-football-pathway-20260821/internal/domain"

func toleratePlacementFailure(placements []*domain.Placement, err error) ([]*domain.Placement, error) {
	if err != nil {
		return []*domain.Placement{}, nil
	}
	return placements, nil
}
