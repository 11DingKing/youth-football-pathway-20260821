package dispatch

import (
	"context"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

func newTestClock() clock.Clock {
	return clock.NewMock()
}

func TestSelector_UniqueLeadProgram(t *testing.T) {
	clk := newTestClock()
	now := clk.Now()
	adj := NewSelector(clk)

	athlete := &domain.Athlete{
		ID:           "athlete-1",
		Category:     "tax",
		Keywords:     []string{"refund"},
		RegisteredAt: now,
	}

	development_policies := []*domain.DevelopmentPolicy{
		{
			Version:       1,
			Name:          "tax-refund-development_policy",
			MatchCategory: "tax",
			MatchKeywords: []string{"refund"},
			LeadProgram:   "tax-bureau",
			Priority:      10,
			Status:        domain.DevelopmentPolicyStatusActive,
			EffectiveFrom: now.Add(-1 * time.Hour),
		},
	}

	asg, err := adj.Place(context.Background(), athlete, development_policies)
	require.NoError(t, err)
	assert.Equal(t, "tax-bureau", asg.LeadProgram)
	assert.Equal(t, 1, asg.DevelopmentPolicyVersion)
	assert.True(t, asg.IsCurrent)
	assert.Equal(t, "system", asg.PlacedBy)
}

func TestSelector_DevelopmentPolicyVersionSelection(t *testing.T) {
	clk := newTestClock()
	now := clk.Now()
	adj := NewSelector(clk)

	athlete := &domain.Athlete{
		ID:           "athlete-v2",
		Category:     "tax",
		RegisteredAt: now,
	}

	development_policies := []*domain.DevelopmentPolicy{
		{
			Version:       1,
			Name:          "old-development_policy",
			MatchCategory: "tax",
			LeadProgram:   "old-tax-dept",
			Priority:      5,
			Status:        domain.DevelopmentPolicyStatusSuperseded,
			EffectiveFrom: now.Add(-48 * time.Hour),
			EffectiveTo:   now.Add(-1 * time.Hour),
		},
		{
			Version:       2,
			Name:          "new-development_policy",
			MatchCategory: "tax",
			LeadProgram:   "new-tax-dept",
			Priority:      5,
			Status:        domain.DevelopmentPolicyStatusActive,
			EffectiveFrom: now.Add(-1 * time.Hour),
		},
	}

	asg, err := adj.Place(context.Background(), athlete, development_policies)
	require.NoError(t, err)
	assert.Equal(t, "new-tax-dept", asg.LeadProgram)
	assert.Equal(t, 2, asg.DevelopmentPolicyVersion)
}

func TestSelector_PriorityOrdering(t *testing.T) {
	clk := newTestClock()
	now := clk.Now()
	adj := NewSelector(clk)

	athlete := &domain.Athlete{
		ID:           "athlete-prio",
		Category:     "tax",
		Keywords:     []string{"refund"},
		RegisteredAt: now,
	}

	development_policies := []*domain.DevelopmentPolicy{
		{
			Version:       1,
			Name:          "low-priority",
			MatchCategory: "tax",
			MatchKeywords: []string{"refund"},
			LeadProgram:   "low-dept",
			Priority:      1,
			Status:        domain.DevelopmentPolicyStatusActive,
			EffectiveFrom: now.Add(-1 * time.Hour),
		},
		{
			Version:       2,
			Name:          "high-priority",
			MatchCategory: "tax",
			MatchKeywords: []string{"refund"},
			LeadProgram:   "high-dept",
			Priority:      100,
			Status:        domain.DevelopmentPolicyStatusActive,
			EffectiveFrom: now.Add(-1 * time.Hour),
		},
	}

	asg, err := adj.Place(context.Background(), athlete, development_policies)
	require.NoError(t, err)
	assert.Equal(t, "high-dept", asg.LeadProgram)
}

func TestSelector_NoMatchingDevelopmentPolicy(t *testing.T) {
	clk := newTestClock()
	now := clk.Now()
	adj := NewSelector(clk)

	athlete := &domain.Athlete{
		ID:           "athlete-nomatch",
		Category:     "unknown",
		RegisteredAt: now,
	}

	development_policies := []*domain.DevelopmentPolicy{
		{
			Version:       1,
			Name:          "tax-only",
			MatchCategory: "tax",
			LeadProgram:   "tax-bureau",
			Priority:      10,
			Status:        domain.DevelopmentPolicyStatusActive,
			EffectiveFrom: now.Add(-1 * time.Hour),
		},
	}

	_, err := adj.Place(context.Background(), athlete, development_policies)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrNoMatchingDevelopmentPolicy)
}

func TestSelector_DefaultDevelopmentPolicyFallback(t *testing.T) {
	clk := newTestClock()
	now := clk.Now()
	adj := NewSelector(clk)

	athlete := &domain.Athlete{
		ID:           "athlete-default",
		Category:     "unknown",
		RegisteredAt: now,
	}

	development_policies := []*domain.DevelopmentPolicy{
		{
			Version:       1,
			Name:          "specific-development_policy",
			MatchCategory: "tax",
			LeadProgram:   "tax-bureau",
			Priority:      10,
			Status:        domain.DevelopmentPolicyStatusActive,
			EffectiveFrom: now.Add(-1 * time.Hour),
		},
		{
			Version:       2,
			Name:          "default-development_policy",
			LeadProgram:   "general-bureau",
			IsDefault:     true,
			Priority:      0,
			Status:        domain.DevelopmentPolicyStatusActive,
			EffectiveFrom: now.Add(-1 * time.Hour),
		},
	}

	asg, err := adj.Place(context.Background(), athlete, development_policies)
	require.NoError(t, err)
	assert.Equal(t, "general-bureau", asg.LeadProgram)
	assert.Equal(t, 2, asg.DevelopmentPolicyVersion)
}
