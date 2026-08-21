package domain

import (
	"fmt"
	"time"
)

const DataVersion = 2

type AthleteStatus string

const (
	StatusRegistered AthleteStatus = "registered"
	StatusPlaced     AthleteStatus = "placed"
	StatusInProgress AthleteStatus = "in_progress"
	StatusReturned   AthleteStatus = "returned"
	StatusEscalated  AthleteStatus = "escalated"
	StatusCompleted  AthleteStatus = "completed"
	StatusCancelled  AthleteStatus = "cancelled"
)

func (s AthleteStatus) IsTerminal() bool {
	return s == StatusCompleted || s == StatusCancelled
}

func (s AthleteStatus) LocksRouting() bool {
	return s == StatusCancelled || s == StatusInProgress || s == StatusEscalated
}

type Athlete struct {
	ID                       string        `json:"id"`
	ExternalRef              string        `json:"external_ref"`
	Title                    string        `json:"title"`
	Description              string        `json:"description"`
	GuardianName             string        `json:"guardian_name"`
	GuardianContact          string        `json:"guardian_contact"`
	SchoolName               string        `json:"school_name"`
	BirthDate                time.Time     `json:"birth_date"`
	PreferredPosition        string        `json:"preferred_position"`
	StudyStatus              string        `json:"study_status"`
	GuardianConsentAt        *time.Time    `json:"guardian_consent_at,omitempty"`
	MedicalClearanceUntil    *time.Time    `json:"medical_clearance_until,omitempty"`
	Materials                []string      `json:"materials"`
	Category                 string        `json:"category"`
	Keywords                 []string      `json:"keywords"`
	Status                   AthleteStatus `json:"status"`
	LeadProgram              string        `json:"lead_program"`
	CoPrograms               []string      `json:"co_programs"`
	DevelopmentPolicyVersion int           `json:"development_policy_version"`
	RegisteredAt             time.Time     `json:"registered_at"`
	RegisteredBy             string        `json:"submitted_by"`
	Deadline                 time.Time     `json:"deadline"`
	EscalationLevel          int           `json:"escalation_level"`
	TrainingCenterID         string        `json:"training_center_id"`
	CompletedAt              *time.Time    `json:"completed_at,omitempty"`
	CancelledAt              *time.Time    `json:"cancelled_at,omitempty"`
	CancelReason             string        `json:"cancel_reason,omitempty"`
	ShardPath                string        `json:"-"`
	ShardOffset              int64         `json:"-"`
	DataVersion              int           `json:"data_version"`
	CreatedAt                time.Time     `json:"created_at"`
	UpdatedAt                time.Time     `json:"updated_at"`
}

var transitionTable = map[AthleteStatus][]AthleteStatus{
	StatusRegistered: {StatusPlaced, StatusCancelled, StatusReturned},
	StatusPlaced:     {StatusInProgress, StatusCancelled, StatusReturned, StatusEscalated},
	StatusInProgress: {StatusCompleted, StatusCancelled, StatusEscalated},
	StatusReturned:   {StatusRegistered, StatusCancelled},
	StatusEscalated:  {StatusInProgress, StatusCompleted, StatusCancelled},
	StatusCompleted:  {},
	StatusCancelled:  {},
}

func CanTransition(from, to AthleteStatus) bool {
	allowed, ok := transitionTable[from]
	if !ok {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

func ValidateTransition(from, to AthleteStatus) error {
	if from == to {
		return nil
	}
	if !CanTransition(from, to) {
		return fmt.Errorf("%w: cannot transition from %s to %s", ErrInvalidTransition, from, to)
	}
	return nil
}

func (i *Athlete) TransitionTo(to AthleteStatus) error {
	if err := ValidateTransition(i.Status, to); err != nil {
		return err
	}
	i.Status = to
	return nil
}

func (i *Athlete) IsOverdue(now time.Time) bool {
	if i.Status.IsTerminal() {
		return false
	}
	return now.After(i.Deadline)
}

func (i *Athlete) Validate() error {
	if i.ExternalRef == "" {
		return ValidationError{Field: "external_ref", Message: "must not be empty"}
	}
	if i.Title == "" {
		return ValidationError{Field: "title", Message: "must not be empty"}
	}
	if i.RegisteredBy == "" {
		return ValidationError{Field: "submitted_by", Message: "must not be empty"}
	}
	if i.BirthDate.IsZero() {
		return ValidationError{Field: "birth_date", Message: "must not be zero"}
	}
	if i.StudyStatus != "enrolled" && i.StudyStatus != "home_school" {
		return ValidationError{Field: "study_status", Message: "must preserve compulsory education enrollment"}
	}
	if i.GuardianConsentAt == nil {
		return ValidationError{Field: "guardian_consent_at", Message: "guardian consent is required"}
	}
	if i.MedicalClearanceUntil == nil || !i.MedicalClearanceUntil.After(i.RegisteredAt) {
		return ValidationError{Field: "medical_clearance_until", Message: "active medical clearance is required"}
	}
	if i.Deadline.IsZero() {
		return ValidationError{Field: "deadline", Message: "must not be zero"}
	}
	return nil
}

type AthleteFilter struct {
	Status           AthleteStatus
	LeadProgram      string
	TrainingCenterID string
	RegisteredBy     string
	From             time.Time
	To               time.Time
	OverdueOnly      bool
	PageSize         int
	PageOffset       int
}
