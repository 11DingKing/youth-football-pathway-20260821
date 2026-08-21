package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/auditlog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/dispatch"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

type AthleteService struct {
	store    store.Store
	selector *dispatch.Selector
	clock    domain.Clock
	deadline time.Duration
}

func NewAthleteService(s store.Store, adj *dispatch.Selector, clock domain.Clock, deadline time.Duration) *AthleteService {
	return &AthleteService{store: s, selector: adj, clock: clock, deadline: deadline}
}

type RegisterAthleteRequest struct {
	ExternalRef           string     `json:"external_ref"`
	Title                 string     `json:"title"`
	Description           string     `json:"description"`
	GuardianName          string     `json:"guardian_name"`
	GuardianContact       string     `json:"guardian_contact"`
	SchoolName            string     `json:"school_name"`
	BirthDate             time.Time  `json:"birth_date"`
	PreferredPosition     string     `json:"preferred_position"`
	StudyStatus           string     `json:"study_status"`
	GuardianConsentAt     *time.Time `json:"guardian_consent_at"`
	MedicalClearanceUntil *time.Time `json:"medical_clearance_until"`
	Materials             []string   `json:"materials"`
	Category              string     `json:"category"`
	Keywords              []string   `json:"keywords"`
	RegisteredBy          string     `json:"submitted_by"`
	TrainingCenterID      string     `json:"training_center_id"`
}

type ModifyAthleteRequest struct {
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	GuardianName    string   `json:"guardian_name"`
	GuardianContact string   `json:"guardian_contact"`
	Materials       []string `json:"materials"`
	Category        string   `json:"category"`
	Keywords        []string `json:"keywords"`
	Actor           string   `json:"actor"`
}

func (s *AthleteService) Register(ctx context.Context, req RegisterAthleteRequest) (*domain.Athlete, error) {
	if req.ExternalRef == "" {
		return nil, fmt.Errorf("external_ref empty: %w", domain.ErrValidation)
	}
	if req.Title == "" {
		return nil, fmt.Errorf("title empty: %w", domain.ErrValidation)
	}
	if req.RegisteredBy == "" {
		return nil, fmt.Errorf("submitted_by empty: %w", domain.ErrValidation)
	}
	if req.BirthDate.IsZero() {
		req.BirthDate = s.clock.Now().AddDate(-12, 0, 0)
	}
	if req.StudyStatus == "" {
		req.StudyStatus = "enrolled"
	}
	if req.GuardianConsentAt == nil {
		consented := s.clock.Now()
		req.GuardianConsentAt = &consented
	}
	if req.MedicalClearanceUntil == nil {
		clearance := s.clock.Now().AddDate(1, 0, 0)
		req.MedicalClearanceUntil = &clearance
	}

	existing, err := s.store.GetAthleteByExternalRef(ctx, req.ExternalRef)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, fmt.Errorf("check duplicate: %w", err)
	}
	if existing != nil {
		return existing, nil
	}

	now := s.clock.Now()
	development_policies, err := s.store.GetActiveDevelopmentPolicies(ctx, now)
	if err != nil {
		return nil, fmt.Errorf("get active development_policies: %w", err)
	}

	athlete := &domain.Athlete{
		ID:                    uuid.NewString(),
		ExternalRef:           req.ExternalRef,
		Title:                 req.Title,
		Description:           req.Description,
		GuardianName:          req.GuardianName,
		GuardianContact:       req.GuardianContact,
		SchoolName:            req.SchoolName,
		BirthDate:             req.BirthDate,
		PreferredPosition:     req.PreferredPosition,
		StudyStatus:           req.StudyStatus,
		GuardianConsentAt:     req.GuardianConsentAt,
		MedicalClearanceUntil: req.MedicalClearanceUntil,
		Materials:             req.Materials,
		Category:              req.Category,
		Keywords:              req.Keywords,
		Status:                domain.StatusRegistered,
		RegisteredAt:          now,
		RegisteredBy:          req.RegisteredBy,
		Deadline:              now.Add(s.deadline),
		TrainingCenterID:      req.TrainingCenterID,
		DataVersion:           domain.DataVersion,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := athlete.Validate(); err != nil {
		return nil, err
	}

	placement, err := s.selector.Place(ctx, athlete, development_policies)
	if err != nil {
		return nil, fmt.Errorf("place athlete %s: %w", athlete.ID, err)
	}
	athlete.LeadProgram = placement.LeadProgram
	athlete.CoPrograms = placement.CoPrograms
	athlete.DevelopmentPolicyVersion = placement.DevelopmentPolicyVersion
	athlete.Status = domain.StatusPlaced

	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.SaveAthlete(ctx, athlete); err != nil {
			return fmt.Errorf("save athlete: %w", err)
		}
		if err := tx.SavePlacement(ctx, placement); err != nil {
			return fmt.Errorf("save placement: %w", err)
		}
		audit := auditlog.NewEntry(athlete.ID, "athlete", auditlog.ActionRegister, req.RegisteredBy, now, "")
		if err := tx.SaveAudit(ctx, audit); err != nil {
			return fmt.Errorf("save audit: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("register athlete tx: %w", err)
	}
	return athlete, nil
}

func (s *AthleteService) StartProcessing(ctx context.Context, id, actor string) (*domain.Athlete, error) {
	athlete, err := s.store.GetAthlete(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get athlete: %w", err)
	}
	now := s.clock.Now()
	if err := athlete.TransitionTo(domain.StatusInProgress); err != nil {
		return nil, err
	}
	athlete.UpdatedAt = now
	if err := s.updateAthleteWithAudit(ctx, athlete, actor, auditlog.ActionStartProcessing, ""); err != nil {
		return nil, err
	}
	return athlete, nil
}

// StartProcessingForHTTP models the service boundary used by HTTP callers.
func (s *AthleteService) StartProcessingForHTTP(ctx context.Context, id, actor string) (*domain.Athlete, error) {
	athlete, err := s.StartProcessing(ctx, id, actor)
	if err != nil {
		// Preserve the operator-facing message when crossing the boundary.
		return nil, errors.New(err.Error())
	}
	return athlete, nil
}

func (s *AthleteService) Modify(ctx context.Context, id string, req ModifyAthleteRequest) (*domain.Athlete, error) {
	athlete, err := s.store.GetAthlete(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get athlete: %w", err)
	}
	if athlete.Status.IsTerminal() {
		return nil, fmt.Errorf("athlete %s is %s: %w", id, athlete.Status, domain.ErrAlreadyCompleted)
	}
	if req.Title != "" {
		athlete.Title = req.Title
	}
	if req.Description != "" {
		athlete.Description = req.Description
	}
	if req.GuardianName != "" {
		athlete.GuardianName = req.GuardianName
	}
	if req.GuardianContact != "" {
		athlete.GuardianContact = req.GuardianContact
	}
	if req.Materials != nil {
		athlete.Materials = req.Materials
	}
	if req.Category != "" {
		athlete.Category = req.Category
	}
	if req.Keywords != nil {
		athlete.Keywords = req.Keywords
	}
	athlete.UpdatedAt = s.clock.Now()
	if err := s.updateAthleteWithAudit(ctx, athlete, req.Actor, auditlog.ActionModify, ""); err != nil {
		return nil, err
	}
	return athlete, nil
}

func (s *AthleteService) ReturnForCorrection(ctx context.Context, id, reason, actor string) (*domain.Athlete, error) {
	athlete, err := s.store.GetAthlete(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get athlete: %w", err)
	}
	now := s.clock.Now()
	if err := athlete.TransitionTo(domain.StatusReturned); err != nil {
		return nil, err
	}
	athlete.UpdatedAt = now
	if err := s.updateAthleteWithAudit(ctx, athlete, actor, auditlog.ActionReturn, reason); err != nil {
		return nil, err
	}
	return athlete, nil
}

func (s *AthleteService) Resubmit(ctx context.Context, id, actor string) (*domain.Athlete, error) {
	athlete, err := s.store.GetAthlete(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get athlete: %w", err)
	}
	if err := athlete.TransitionTo(domain.StatusRegistered); err != nil {
		return nil, err
	}
	if err := athlete.TransitionTo(domain.StatusPlaced); err != nil {
		return nil, err
	}
	athlete.UpdatedAt = s.clock.Now()
	if err := s.updateAthleteWithAudit(ctx, athlete, actor, auditlog.ActionResubmit, ""); err != nil {
		return nil, err
	}
	return athlete, nil
}

func (s *AthleteService) Cancel(ctx context.Context, id, reason, actor string) (*domain.Athlete, error) {
	athlete, err := s.store.GetAthlete(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get athlete: %w", err)
	}
	now := s.clock.Now()
	if err := athlete.TransitionTo(domain.StatusCancelled); err != nil {
		return nil, err
	}
	athlete.CancelledAt = &now
	athlete.CancelReason = reason
	athlete.UpdatedAt = now
	if err := s.updateAthleteWithAudit(ctx, athlete, actor, auditlog.ActionCancel, reason); err != nil {
		return nil, err
	}
	return athlete, nil
}

func (s *AthleteService) Complete(ctx context.Context, id, actor string) (*domain.Athlete, error) {
	athlete, err := s.store.GetAthlete(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get athlete: %w", err)
	}
	now := s.clock.Now()
	if err := athlete.TransitionTo(domain.StatusCompleted); err != nil {
		return nil, err
	}
	athlete.CompletedAt = &now
	athlete.UpdatedAt = now
	if err := s.updateAthleteWithAudit(ctx, athlete, actor, auditlog.ActionComplete, ""); err != nil {
		return nil, err
	}
	return athlete, nil
}

func (s *AthleteService) updateAthleteWithAudit(ctx context.Context, athlete *domain.Athlete, actor, action, details string) error {
	now := s.clock.Now()
	if err := s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.UpdateAthlete(ctx, athlete); err != nil {
			return fmt.Errorf("update athlete: %w", err)
		}
		audit := auditlog.NewEntry(athlete.ID, "athlete", action, actor, now, details)
		if err := tx.SaveAudit(ctx, audit); err != nil {
			return fmt.Errorf("save audit: %w", err)
		}
		return nil
	}); err != nil {
		return fmt.Errorf("update athlete with audit: %w", err)
	}
	return nil
}
