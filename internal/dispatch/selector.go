package dispatch

import (
	"context"
	"fmt"
	"sort"

	"github.com/google/uuid"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

type Selector struct {
	clock domain.Clock
}

func NewSelector(clock domain.Clock) *Selector {
	return &Selector{clock: clock}
}

func (a *Selector) Place(ctx context.Context, athlete *domain.Athlete, development_policies []*domain.DevelopmentPolicy) (*domain.Placement, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	var matched []*domain.DevelopmentPolicy
	for _, development_policy := range development_policies {
		if !development_policy.IsActiveAt(athlete.RegisteredAt) {
			continue
		}
		if development_policy.Matches(athlete) {
			matched = append(matched, development_policy)
		}
	}

	if len(matched) == 0 {
		for _, development_policy := range development_policies {
			if development_policy.IsActiveAt(athlete.RegisteredAt) && development_policy.IsDefault {
				matched = append(matched, development_policy)
				break
			}
		}
	}

	if len(matched) == 0 {
		return nil, fmt.Errorf("no matching dispatch development_policy for athlete %s: %w", athlete.ID, domain.ErrNoMatchingDevelopmentPolicy)
	}

	sort.Slice(matched, func(i, j int) bool {
		if matched[i].Priority != matched[j].Priority {
			return matched[i].Priority > matched[j].Priority
		}
		return matched[i].Version > matched[j].Version
	})

	chosen := matched[0]
	now := a.clock.Now()

	return &domain.Placement{
		ID:                       uuid.NewString(),
		AthleteID:                athlete.ID,
		LeadProgram:              chosen.LeadProgram,
		CoPrograms:               chosen.CoPrograms,
		DevelopmentPolicyVersion: chosen.Version,
		PlacedAt:                 now,
		PlacedBy:                 "system",
		IsCurrent:                true,
		DataVersion:              domain.DataVersion,
	}, nil
}

func (a *Selector) SelectEscalationLead(currentLead string, level int) string {
	return domain.EscalationProgramName(currentLead, level)
}
