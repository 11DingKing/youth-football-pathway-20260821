package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/auditlog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

type EscalationService struct {
	store             store.Store
	clock             domain.Clock
	deadlineExtension time.Duration
	maxLevel          int
	snapshots         map[string]*domain.Athlete
}

func NewEscalationService(s store.Store, clock domain.Clock, ext time.Duration, maxLevel int) *EscalationService {
	return &EscalationService{store: s, clock: clock, deadlineExtension: ext, maxLevel: maxLevel, snapshots: make(map[string]*domain.Athlete)}
}

func (s *EscalationService) CheckAndEscalate(ctx context.Context) ([]*domain.Escalation, error) {
	now := s.clock.Now()
	overdue, err := s.store.FindOverdueAthletes(ctx, now, s.maxLevel)
	if err != nil {
		return nil, fmt.Errorf("find overdue athletes: %w", err)
	}
	var escalations []*domain.Escalation
	for _, athlete := range overdue {
		esc, err := s.escalateAthlete(ctx, athlete, now)
		if err != nil {
			if errors.Is(err, domain.ErrMaxEscalationReached) {
				if ferr := s.recordPermanentFailure(ctx, athlete, now, err); ferr != nil {
					return escalations, ferr
				}
				continue
			}
			return escalations, fmt.Errorf("escalate athlete %s: %w", athlete.ID, err)
		}
		escalations = append(escalations, esc)
	}
	return escalations, nil
}

func (s *EscalationService) escalateAthlete(ctx context.Context, athlete *domain.Athlete, now time.Time) (*domain.Escalation, error) {
	athlete = s.escalationBase(athlete)
	newLevel := athlete.EscalationLevel + 1
	if newLevel > s.maxLevel {
		return nil, fmt.Errorf("athlete %s at level %d: %w", athlete.ID, athlete.EscalationLevel, domain.ErrMaxEscalationReached)
	}
	newLead := domain.EscalationProgramName(athlete.LeadProgram, newLevel)
	newDeadline := now.Add(s.deadlineExtension)

	esc := &domain.Escalation{
		ID:          uuid.NewString(),
		AthleteID:   athlete.ID,
		FromLevel:   athlete.EscalationLevel,
		ToLevel:     newLevel,
		OldLeadDept: athlete.LeadProgram,
		NewLeadDept: newLead,
		EscalatedAt: now,
		Reason:      "deadline_exceeded",
		NewDeadline: newDeadline,
		DataVersion: domain.DataVersion,
	}
	placement := &domain.Placement{
		ID:                       uuid.NewString(),
		AthleteID:                athlete.ID,
		LeadProgram:              newLead,
		CoPrograms:               append([]string(nil), athlete.CoPrograms...),
		DevelopmentPolicyVersion: athlete.DevelopmentPolicyVersion,
		PlacedAt:                 now,
		PlacedBy:                 "system_escalation",
		IsCurrent:                true,
		DataVersion:              domain.DataVersion,
	}

	athlete.LeadProgram = newLead
	athlete.EscalationLevel = newLevel
	athlete.Deadline = newDeadline
	if err := athlete.TransitionTo(domain.StatusEscalated); err != nil {
		return nil, err
	}
	athlete.UpdatedAt = now

	err := s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.SaveEscalation(ctx, esc); err != nil {
			return fmt.Errorf("save escalation: %w", err)
		}
		if err := tx.MarkPlacementSuperseded(ctx, athlete.ID); err != nil {
			return fmt.Errorf("mark placement superseded: %w", err)
		}
		if err := tx.SavePlacement(ctx, placement); err != nil {
			return fmt.Errorf("save escalation placement: %w", err)
		}
		if err := tx.UpdateAthlete(ctx, athlete); err != nil {
			return fmt.Errorf("update athlete: %w", err)
		}
		audit := auditlog.NewEntry(athlete.ID, "athlete", auditlog.ActionEscalate, "system", now,
			fmt.Sprintf("level %d->%d lead %s->%s", esc.FromLevel, esc.ToLevel, esc.OldLeadDept, esc.NewLeadDept))
		return tx.SaveAudit(ctx, audit)
	})
	if err != nil {
		return nil, err
	}
	return esc, nil
}

func (s *EscalationService) recordPermanentFailure(ctx context.Context, athlete *domain.Athlete, now time.Time, cause error) error {
	failure := &domain.PermanentFailure{
		ID:            uuid.NewString(),
		EntityType:    "athlete",
		EntityID:      athlete.ID,
		TaskType:      "escalation",
		LastError:     cause.Error(),
		Attempts:      s.maxLevel,
		FirstFailedAt: athlete.RegisteredAt,
		LastFailedAt:  now,
		Status:        domain.FailureStatusActive,
		DataVersion:   domain.DataVersion,
	}
	return s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.SaveFailure(ctx, failure); err != nil {
			return fmt.Errorf("save failure: %w", err)
		}
		audit := auditlog.NewEntry(athlete.ID, "athlete", "max_escalation_reached", "system", now, cause.Error())
		return tx.SaveAudit(ctx, audit)
	})
}
