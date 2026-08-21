package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/auditlog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

type BatchService struct {
	store      store.Store
	athleteSvc *AthleteService
	clock      domain.Clock
}

func NewBatchService(s store.Store, athleteSvc *AthleteService, clock domain.Clock) *BatchService {
	return &BatchService{store: s, athleteSvc: athleteSvc, clock: clock}
}

type BatchImportRequest struct {
	TrainingCenterID string                   `json:"training_center_id"`
	Athletes         []RegisterAthleteRequest `json:"athletes"`
}

func (s *BatchService) Import(ctx context.Context, req BatchImportRequest) (*domain.BatchImportResult, error) {
	now := s.clock.Now()
	result := &domain.BatchImportResult{
		BatchID:   uuid.NewString(),
		TotalRows: len(req.Athletes),
	}

	for i, athleteReq := range req.Athletes {
		athlete, err := s.athleteSvc.Register(ctx, athleteReq)
		if err != nil {
			result.Results = append(result.Results, domain.BatchRowResult{
				RowIndex:    i,
				ExternalRef: athleteReq.ExternalRef,
				Error:       err.Error(),
			})
			result.FailureCount++
			continue
		}
		result.Results = append(result.Results, domain.BatchRowResult{
			RowIndex:    i,
			ExternalRef: athleteReq.ExternalRef,
			Success:     true,
			AthleteID:   athlete.ID,
		})
		result.SuccessCount++
	}

	batch := &domain.ImportBatch{
		ID:               result.BatchID,
		TrainingCenterID: req.TrainingCenterID,
		BatchDate:        now,
		TotalRows:        result.TotalRows,
		SuccessCount:     result.SuccessCount,
		FailureCount:     result.FailureCount,
		ImportedAt:       now,
		DataVersion:      domain.DataVersion,
	}

	if err := s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.SaveBatch(ctx, batch); err != nil {
			return fmt.Errorf("save batch: %w", err)
		}
		audit := auditlog.NewEntry(batch.ID, "batch", auditlog.ActionBatchImport, req.TrainingCenterID, now,
			fmt.Sprintf("%d success, %d fail", result.SuccessCount, result.FailureCount))
		return tx.SaveAudit(ctx, audit)
	}); err != nil {
		return nil, fmt.Errorf("save import batch: %w", err)
	}

	return result, nil
}

type BatchExportRequest struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

func (s *BatchService) Export(ctx context.Context, req BatchExportRequest) ([]*domain.Athlete, int, error) {
	return s.store.ListAthletes(ctx, domain.AthleteFilter{
		From:     req.From,
		To:       req.To,
		PageSize: 1000,
	})
}
