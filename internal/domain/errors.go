package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound                    = errors.New("entity not found")
	ErrDuplicate                   = errors.New("duplicate entity")
	ErrInvalidTransition           = errors.New("invalid status transition")
	ErrNoMatchingDevelopmentPolicy = errors.New("no matching dispatch development_policy")
	ErrMaxEscalationReached        = errors.New("maximum escalation level reached")
	ErrValidation                  = errors.New("validation error")
	ErrAlreadyCompleted            = errors.New("athlete already completed")
	ErrAlreadyCancelled            = errors.New("athlete already cancelled")
	ErrShardCorrupted              = errors.New("shard file corrupted")
	ErrConcurrentConflict          = errors.New("concurrent modification conflict")
)

func NewNoMatchingDevelopmentPolicyError(athleteID string) error {
	return fmt.Errorf("no matching dispatch development_policy for athlete %s: %v", athleteID, ErrNoMatchingDevelopmentPolicy)
}

type ValidationError struct {
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

func (e ValidationError) Unwrap() error {
	return ErrValidation
}
