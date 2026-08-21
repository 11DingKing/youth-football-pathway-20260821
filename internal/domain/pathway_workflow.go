package domain

import (
	"fmt"
	"strings"
	"time"
)

type TrainingCycleStatus string

const (
	TrainingCycleDraft      TrainingCycleStatus = "draft"
	TrainingCycleOpen       TrainingCycleStatus = "open"
	TrainingCycleAssessment TrainingCycleStatus = "assessment"
	TrainingCycleClosed     TrainingCycleStatus = "closed"
)

type TrainingCycle struct {
	ID        string              `json:"id"`
	Code      string              `json:"code"`
	Title     string              `json:"title"`
	Theme     string              `json:"theme"`
	Status    TrainingCycleStatus `json:"status"`
	OpensAt   time.Time           `json:"opens_at"`
	ClosesAt  time.Time           `json:"closes_at"`
	Version   int                 `json:"version"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

func (c *TrainingCycle) Validate() error {
	if strings.TrimSpace(c.Code) == "" {
		return ValidationError{Field: "code", Message: "must not be empty"}
	}
	if strings.TrimSpace(c.Title) == "" {
		return ValidationError{Field: "title", Message: "must not be empty"}
	}
	if !c.OpensAt.Before(c.ClosesAt) {
		return ValidationError{Field: "closes_at", Message: "must be after opens_at"}
	}
	return nil
}

func (c *TrainingCycle) Transition(to TrainingCycleStatus) error {
	allowed := map[TrainingCycleStatus][]TrainingCycleStatus{
		TrainingCycleDraft:      {TrainingCycleOpen},
		TrainingCycleOpen:       {TrainingCycleAssessment},
		TrainingCycleAssessment: {TrainingCycleClosed},
		TrainingCycleClosed:     {},
	}
	for _, candidate := range allowed[c.Status] {
		if candidate == to {
			c.Status = to
			return nil
		}
	}
	return fmt.Errorf("%w: training_cycle %s cannot move from %s to %s", ErrInvalidTransition, c.ID, c.Status, to)
}

type TrainingCenterStatus string

const (
	TrainingCenterPreparing TrainingCenterStatus = "preparing"
	TrainingCenterActive    TrainingCenterStatus = "active"
	TrainingCenterPaused    TrainingCenterStatus = "paused"
	TrainingCenterRetired   TrainingCenterStatus = "retired"
)

type TrainingCenter struct {
	ID              string               `json:"id"`
	TrainingCycleID string               `json:"training_cycle_id"`
	District        string               `json:"district"`
	Name            string               `json:"name"`
	Address         string               `json:"address"`
	Topic           string               `json:"topic"`
	DailyQuota      int                  `json:"daily_quota"`
	Status          TrainingCenterStatus `json:"status"`
	Version         int                  `json:"version"`
	ActivatedAt     *time.Time           `json:"activated_at,omitempty"`
	CreatedAt       time.Time            `json:"created_at"`
	UpdatedAt       time.Time            `json:"updated_at"`
}

func (p *TrainingCenter) Validate() error {
	if p.TrainingCycleID == "" || p.District == "" || p.Name == "" {
		return fmt.Errorf("training_cycle, district and name are required: %w", ErrValidation)
	}
	if p.DailyQuota <= 0 {
		return ValidationError{Field: "daily_quota", Message: "must be positive"}
	}
	return nil
}

type Coach struct {
	ID              string     `json:"id"`
	TrainingCycleID string     `json:"training_cycle_id"`
	UserID          string     `json:"user_id"`
	DisplayName     string     `json:"display_name"`
	Expertise       []string   `json:"expertise"`
	Districts       []string   `json:"districts"`
	AssessmentQuota int        `json:"assessment_quota"`
	Active          bool       `json:"active"`
	Version         int        `json:"version"`
	EnrolledAt      time.Time  `json:"enrolled_at"`
	DeactivatedAt   *time.Time `json:"deactivated_at,omitempty"`
}

type AthleteEnrollment struct {
	ID               string    `json:"id"`
	AthleteID        string    `json:"athlete_id"`
	TrainingCycleID  string    `json:"training_cycle_id"`
	TrainingCenterID string    `json:"training_center_id"`
	IdempotencyKey   string    `json:"idempotency_key"`
	Source           string    `json:"source"`
	AcceptedAt       time.Time `json:"accepted_at"`
}

func (a *Coach) Validate() error {
	if a.TrainingCycleID == "" || a.UserID == "" || a.DisplayName == "" {
		return fmt.Errorf("training_cycle, user and display name are required: %w", ErrValidation)
	}
	if a.AssessmentQuota <= 0 {
		return ValidationError{Field: "assessment_quota", Message: "must be positive"}
	}
	if len(a.Expertise) == 0 {
		return ValidationError{Field: "expertise", Message: "at least one specialty is required"}
	}
	return nil
}

type AssessmentVerdict string

const (
	AssessmentPending  AssessmentVerdict = "pending"
	AssessmentAccepted AssessmentVerdict = "accepted"
	AssessmentRevise   AssessmentVerdict = "revise"
	AssessmentRejected AssessmentVerdict = "rejected"
)

type Assessment struct {
	ID         string            `json:"id"`
	AthleteID  string            `json:"athlete_id"`
	CoachID    string            `json:"coach_id"`
	PanelKey   string            `json:"panel_key"`
	Verdict    AssessmentVerdict `json:"verdict"`
	Notes      string            `json:"notes"`
	Version    int               `json:"version"`
	AssignedAt time.Time         `json:"assigned_at"`
	AssessedAt *time.Time        `json:"assessed_at,omitempty"`
}

func (r *Assessment) Decide(verdict AssessmentVerdict, notes string, at time.Time) error {
	if r.Verdict != AssessmentPending {
		return fmt.Errorf("%w: assessment %s is already %s", ErrInvalidTransition, r.ID, r.Verdict)
	}
	if verdict != AssessmentAccepted && verdict != AssessmentRevise && verdict != AssessmentRejected {
		return ValidationError{Field: "verdict", Message: "unsupported verdict"}
	}
	if strings.TrimSpace(notes) == "" {
		return ValidationError{Field: "notes", Message: "decision evidence is required"}
	}
	r.Verdict = verdict
	r.Notes = notes
	r.AssessedAt = &at
	return nil
}

type DevelopmentPlanStatus string

const (
	DevelopmentProposed     DevelopmentPlanStatus = "proposed"
	DevelopmentAccepted     DevelopmentPlanStatus = "accepted"
	DevelopmentImplementing DevelopmentPlanStatus = "implementing"
	DevelopmentCompleted    DevelopmentPlanStatus = "completed"
	DevelopmentCancelled    DevelopmentPlanStatus = "cancelled"
)

type DevelopmentPlan struct {
	ID             string                `json:"id"`
	AthleteID      string                `json:"athlete_id"`
	AssessmentID   string                `json:"assessment_id"`
	Program        string                `json:"program"`
	Commitment     string                `json:"commitment"`
	StudyHours     int                   `json:"study_hours_weekly"`
	TrainingLoad   int                   `json:"training_minutes_weekly"`
	MatchMinuteCap int                   `json:"match_minutes_weekly_cap"`
	Status         DevelopmentPlanStatus `json:"status"`
	IdempotencyKey string                `json:"idempotency_key"`
	DueAt          time.Time             `json:"due_at"`
	Version        int                   `json:"version"`
	CreatedAt      time.Time             `json:"created_at"`
	UpdatedAt      time.Time             `json:"updated_at"`
}

func (p *DevelopmentPlan) Transition(to DevelopmentPlanStatus) error {
	allowed := map[DevelopmentPlanStatus][]DevelopmentPlanStatus{
		DevelopmentProposed:     {DevelopmentAccepted, DevelopmentCancelled},
		DevelopmentAccepted:     {DevelopmentImplementing, DevelopmentCancelled},
		DevelopmentImplementing: {DevelopmentCompleted, DevelopmentCancelled},
		DevelopmentCompleted:    {},
		DevelopmentCancelled:    {},
	}
	for _, candidate := range allowed[p.Status] {
		if candidate == to {
			p.Status = to
			return nil
		}
	}
	return fmt.Errorf("%w: development plan %s cannot move from %s to %s", ErrInvalidTransition, p.ID, p.Status, to)
}

type PromotionStatus string

const (
	PromotionProposed  PromotionStatus = "proposed"
	PromotionVerified  PromotionStatus = "verified"
	PromotionPublished PromotionStatus = "published"
	PromotionRejected  PromotionStatus = "rejected"
)

type PromotionDecision struct {
	ID           string          `json:"id"`
	AthleteID    string          `json:"athlete_id"`
	PlanID       string          `json:"plan_id"`
	Status       PromotionStatus `json:"status"`
	BenefitScope string          `json:"benefit_scope"`
	EvidenceRef  string          `json:"evidence_ref"`
	Coach        string          `json:"coach"`
	Version      int             `json:"version"`
	CreatedAt    time.Time       `json:"created_at"`
	VerifiedAt   *time.Time      `json:"verified_at,omitempty"`
	PublishedAt  *time.Time      `json:"published_at,omitempty"`
}

type GuardianNoticeStatus string

const (
	GuardianNoticeQueued          GuardianNoticeStatus = "queued"
	GuardianNoticeDelivering      GuardianNoticeStatus = "delivering"
	GuardianNoticeDelivered       GuardianNoticeStatus = "delivered"
	GuardianNoticeAcknowledged    GuardianNoticeStatus = "acknowledged"
	GuardianNoticePermanentFailed GuardianNoticeStatus = "permanent_failed"
)

type GuardianNotice struct {
	ID            string               `json:"id"`
	AthleteID     string               `json:"athlete_id"`
	GuardianHash  string               `json:"guardian_hash"`
	Channel       string               `json:"channel"`
	Status        GuardianNoticeStatus `json:"status"`
	Attempt       int                  `json:"attempt"`
	NextAttemptAt time.Time            `json:"next_attempt_at"`
	LeaseUntil    *time.Time           `json:"lease_until,omitempty"`
	LastError     string               `json:"last_error"`
	Version       int                  `json:"version"`
	CreatedAt     time.Time            `json:"created_at"`
	UpdatedAt     time.Time            `json:"updated_at"`
}

type OutboxEvent struct {
	ID             string     `json:"id"`
	AggregateID    string     `json:"aggregate_id"`
	Topic          string     `json:"topic"`
	Payload        string     `json:"payload"`
	Status         string     `json:"status"`
	Attempt        int        `json:"attempt"`
	Version        int        `json:"version"`
	AvailableAt    time.Time  `json:"available_at"`
	LeaseUntil     *time.Time `json:"lease_until,omitempty"`
	IdempotencyKey string     `json:"idempotency_key"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (e *OutboxEvent) BeginDelivery(now time.Time, lease time.Duration) int {
	expected := e.Version
	until := now.Add(lease)
	e.Status = "processing"
	e.LeaseUntil = &until
	e.UpdatedAt = now
	return expected
}
