package service

import (
	"context"
	"errors"
	"testing"

	"github.com/benbjohnson/clock"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

type detailFailureStore struct {
	store.Store
	athlete *domain.Athlete
	err     error
}

func (s detailFailureStore) GetAthlete(context.Context, string) (*domain.Athlete, error) {
	return s.athlete, nil
}

func (s detailFailureStore) GetPlacements(context.Context, string) ([]*domain.Placement, error) {
	return nil, s.err
}

func TestGetAthleteDetailPreservesRelatedReadErrors(t *testing.T) {
	sentinel := errors.New("placement index unavailable")
	svc := NewQueryService(detailFailureStore{
		athlete: &domain.Athlete{ID: "case-1"},
		err:     sentinel,
	}, clock.NewMock())

	_, err := svc.GetAthleteDetail(context.Background(), "case-1")
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected related read error, got %v", err)
	}
}
