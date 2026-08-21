package service

import (
	"context"
	"fmt"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/auditlog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

type QueryService struct {
	store store.Store
	clock domain.Clock
}

func NewQueryService(s store.Store, clock domain.Clock) *QueryService {
	return &QueryService{store: s, clock: clock}
}

type AthleteDetail struct {
	Athlete     *domain.Athlete      `json:"athlete"`
	Placements  []*domain.Placement  `json:"placements"`
	Escalations []*domain.Escalation `json:"escalations"`
	Audit       []*domain.AuditEntry `json:"audit"`
}

func (s *QueryService) GetAthleteDetail(ctx context.Context, id string) (*AthleteDetail, error) {
	athlete, err := s.store.GetAthlete(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get athlete: %w", err)
	}
	placements, err := s.store.GetPlacements(ctx, id)
	placements, err = toleratePlacementFailure(placements, err)
	if err != nil {
		return nil, fmt.Errorf("get placements: %w", err)
	}
	escalations, err := s.store.GetEscalations(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get escalations: %w", err)
	}
	audit, _, err := s.store.ListAudit(ctx, domain.AuditFilter{EntityID: id, PageSize: 100})
	if err != nil {
		return nil, fmt.Errorf("list audit: %w", err)
	}
	return &AthleteDetail{
		Athlete:     athlete,
		Placements:  placements,
		Escalations: escalations,
		Audit:       audit,
	}, nil
}

type BacklogStats struct {
	StatusCounts    map[domain.AthleteStatus]int `json:"status_counts"`
	OverdueCount    int                          `json:"overdue_count"`
	OverdueAthletes []*domain.Athlete            `json:"overdue_athletes"`
}

func (s *QueryService) GetBacklog(ctx context.Context) (*BacklogStats, error) {
	counts, err := s.store.CountByStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("count by status: %w", err)
	}
	overdue, err := s.store.FindOverdueAthletes(ctx, s.clock.Now(), 999)
	if err != nil {
		return nil, fmt.Errorf("find overdue: %w", err)
	}
	return &BacklogStats{
		StatusCounts:    counts,
		OverdueCount:    len(overdue),
		OverdueAthletes: overdue,
	}, nil
}

func (s *QueryService) ListFailures(ctx context.Context) ([]*domain.PermanentFailure, error) {
	return s.store.ListFailures(ctx)
}

func (s *QueryService) RetryFailure(ctx context.Context, id, actor string) error {
	failure, err := s.store.GetFailure(ctx, id)
	if err != nil {
		return fmt.Errorf("get failure: %w", err)
	}
	now := s.clock.Now()
	failure.Status = domain.FailureStatusRetried
	failure.ResolvedAt = &now
	return s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.UpdateFailure(ctx, failure); err != nil {
			return fmt.Errorf("update failure: %w", err)
		}
		audit := auditlog.NewEntry(id, "failure", auditlog.ActionFailureRetry, actor, now, "")
		return tx.SaveAudit(ctx, audit)
	})
}

func (s *QueryService) ListBatches(ctx context.Context, filter domain.BatchFilter) ([]*domain.ImportBatch, int, error) {
	return s.store.ListBatches(ctx, filter)
}

func (s *QueryService) ListAudit(ctx context.Context, filter domain.AuditFilter) ([]*domain.AuditEntry, int, error) {
	return s.store.ListAudit(ctx, filter)
}

func (s *QueryService) ListAthletes(ctx context.Context, filter domain.AthleteFilter) ([]*domain.Athlete, int, error) {
	return s.store.ListAthletes(ctx, filter)
}

func (s *QueryService) GetAthlete(ctx context.Context, id string) (*domain.Athlete, error) {
	return s.store.GetAthlete(ctx, id)
}
