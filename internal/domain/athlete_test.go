package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStateMachine_ValidTransitions(t *testing.T) {
	valid := []struct {
		from, to AthleteStatus
	}{
		{StatusRegistered, StatusPlaced},
		{StatusRegistered, StatusCancelled},
		{StatusRegistered, StatusReturned},
		{StatusPlaced, StatusInProgress},
		{StatusPlaced, StatusCancelled},
		{StatusPlaced, StatusReturned},
		{StatusPlaced, StatusEscalated},
		{StatusInProgress, StatusCompleted},
		{StatusInProgress, StatusCancelled},
		{StatusInProgress, StatusEscalated},
		{StatusReturned, StatusRegistered},
		{StatusReturned, StatusCancelled},
		{StatusEscalated, StatusInProgress},
		{StatusEscalated, StatusCompleted},
		{StatusEscalated, StatusCancelled},
	}
	for _, tc := range valid {
		t.Run(string(tc.from)+"->"+string(tc.to), func(t *testing.T) {
			assert.True(t, CanTransition(tc.from, tc.to))
			assert.NoError(t, ValidateTransition(tc.from, tc.to))
		})
	}
}

func TestStateMachine_InvalidTransitionReject(t *testing.T) {
	invalid := []struct {
		from, to AthleteStatus
	}{
		{StatusCompleted, StatusInProgress},
		{StatusCompleted, StatusPlaced},
		{StatusCompleted, StatusCancelled},
		{StatusCancelled, StatusInProgress},
		{StatusCancelled, StatusCompleted},
		{StatusRegistered, StatusCompleted},
		{StatusRegistered, StatusInProgress},
		{StatusInProgress, StatusRegistered},
		{StatusReturned, StatusInProgress},
		{StatusEscalated, StatusReturned},
		{StatusEscalated, StatusRegistered},
	}
	for _, tc := range invalid {
		t.Run(string(tc.from)+"->"+string(tc.to), func(t *testing.T) {
			assert.False(t, CanTransition(tc.from, tc.to))
			err := ValidateTransition(tc.from, tc.to)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrInvalidTransition)
		})
	}
}

func TestStateMachine_TerminalStatesReject(t *testing.T) {
	for _, terminal := range []AthleteStatus{StatusCompleted, StatusCancelled} {
		assert.True(t, terminal.IsTerminal())
		for _, target := range []AthleteStatus{StatusRegistered, StatusPlaced, StatusInProgress, StatusEscalated, StatusReturned, StatusCompleted, StatusCancelled} {
			if target == terminal {
				continue
			}
			assert.False(t, CanTransition(terminal, target))
		}
	}
}

func TestStateMachine_SameStatusAllowed(t *testing.T) {
	for _, status := range []AthleteStatus{StatusRegistered, StatusPlaced, StatusInProgress, StatusEscalated, StatusReturned, StatusCompleted, StatusCancelled} {
		assert.NoError(t, ValidateTransition(status, status))
	}
}

func TestAthlete_IsOverdue(t *testing.T) {
	now := time.Date(2026, 8, 19, 12, 0, 0, 0, time.UTC)
	athlete := &Athlete{Deadline: now.Add(-1 * time.Hour), Status: StatusInProgress}
	assert.True(t, athlete.IsOverdue(now))
	assert.False(t, athlete.IsOverdue(now.Add(-2*time.Hour)))

	completed := &Athlete{Deadline: now.Add(-1 * time.Hour), Status: StatusCompleted}
	assert.False(t, completed.IsOverdue(now))
}

func TestAthlete_Validate(t *testing.T) {
	now := time.Now()
	consent, clearance := now.Add(-time.Hour), now.AddDate(1, 0, 0)
	athlete := &Athlete{ExternalRef: "REF-001", Title: "Test", RegisteredBy: "user1", RegisteredAt: now, Deadline: now.Add(time.Hour), BirthDate: now.AddDate(-13, 0, 0), StudyStatus: "enrolled", GuardianConsentAt: &consent, MedicalClearanceUntil: &clearance}
	assert.NoError(t, athlete.Validate())

	bad := &Athlete{ExternalRef: "", Title: "Test", RegisteredBy: "user1", RegisteredAt: now, Deadline: now.Add(time.Hour), BirthDate: now.AddDate(-13, 0, 0), StudyStatus: "enrolled", GuardianConsentAt: &consent, MedicalClearanceUntil: &clearance}
	err := bad.Validate()
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrValidation)
}

func TestDevelopmentPolicy_Matches(t *testing.T) {
	athlete := &Athlete{Category: "tax", Keywords: []string{"property", "refund"}}
	development_policy := &DevelopmentPolicy{
		MatchCategory: "tax",
		MatchKeywords: []string{"refund"},
		Status:        DevelopmentPolicyStatusActive,
		EffectiveFrom: time.Now().Add(-1 * time.Hour),
	}
	assert.True(t, development_policy.Matches(athlete))

	noMatch := &DevelopmentPolicy{
		MatchCategory: "education",
		Status:        DevelopmentPolicyStatusActive,
		EffectiveFrom: time.Now().Add(-1 * time.Hour),
	}
	assert.False(t, noMatch.Matches(athlete))

	defaultDevelopmentPolicy := &DevelopmentPolicy{IsDefault: true, Status: DevelopmentPolicyStatusActive, EffectiveFrom: time.Now().Add(-1 * time.Hour)}
	assert.True(t, defaultDevelopmentPolicy.Matches(athlete))
}

func TestDevelopmentPolicy_IsActiveAt(t *testing.T) {
	now := time.Date(2026, 8, 19, 12, 0, 0, 0, time.UTC)
	development_policy := &DevelopmentPolicy{
		Status:        DevelopmentPolicyStatusActive,
		EffectiveFrom: now.Add(-1 * time.Hour),
		EffectiveTo:   now.Add(1 * time.Hour),
	}
	assert.True(t, development_policy.IsActiveAt(now))
	assert.False(t, development_policy.IsActiveAt(now.Add(-2*time.Hour)))
	assert.False(t, development_policy.IsActiveAt(now.Add(2*time.Hour)))

	superseded := &DevelopmentPolicy{Status: DevelopmentPolicyStatusSuperseded, EffectiveFrom: now.Add(-2 * time.Hour)}
	assert.False(t, superseded.IsActiveAt(now))
}

func TestEscalationProgramName(t *testing.T) {
	assert.Equal(t, "tax-bureau", EscalationProgramName("tax-bureau", 0))
	assert.Equal(t, "tax-bureau-supervisor-l1", EscalationProgramName("tax-bureau", 1))
	assert.Equal(t, "tax-bureau-supervisor-l3", EscalationProgramName("tax-bureau", 3))
}
