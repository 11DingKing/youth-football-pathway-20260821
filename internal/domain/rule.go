package domain

import "time"

type DevelopmentPolicyStatus string

const (
	DevelopmentPolicyStatusDraft      DevelopmentPolicyStatus = "draft"
	DevelopmentPolicyStatusActive     DevelopmentPolicyStatus = "active"
	DevelopmentPolicyStatusSuperseded DevelopmentPolicyStatus = "superseded"
)

type DevelopmentPolicy struct {
	Version       int                     `json:"version"`
	Name          string                  `json:"name"`
	Description   string                  `json:"description"`
	MatchKeywords []string                `json:"match_keywords"`
	MatchCategory string                  `json:"match_category"`
	LeadProgram   string                  `json:"lead_program"`
	CoPrograms    []string                `json:"co_programs"`
	Priority      int                     `json:"priority"`
	IsDefault     bool                    `json:"is_default"`
	EffectiveFrom time.Time               `json:"effective_from"`
	EffectiveTo   time.Time               `json:"effective_to,omitempty"`
	Status        DevelopmentPolicyStatus `json:"status"`
	CreatedAt     time.Time               `json:"created_at"`
	CreatedBy     string                  `json:"created_by"`
	ShardPath     string                  `json:"-"`
	DataVersion   int                     `json:"data_version"`
}

func (r *DevelopmentPolicy) IsActiveAt(t time.Time) bool {
	if r.Status != DevelopmentPolicyStatusActive {
		return false
	}
	if t.Before(r.EffectiveFrom) {
		return false
	}
	if !r.EffectiveTo.IsZero() && !t.Before(r.EffectiveTo) {
		return false
	}
	return true
}

func (r *DevelopmentPolicy) Matches(athlete *Athlete) bool {
	if r.IsDefault {
		return true
	}
	matched := false
	if r.MatchCategory != "" {
		if athlete.Category == r.MatchCategory {
			matched = true
		} else {
			return false
		}
	}
	if len(r.MatchKeywords) > 0 {
		kwMatched := false
		athleteKW := make(map[string]bool)
		for _, k := range athlete.Keywords {
			athleteKW[k] = true
		}
		for _, k := range r.MatchKeywords {
			if athleteKW[k] {
				kwMatched = true
				break
			}
		}
		if !kwMatched {
			return false
		}
		matched = true
	}
	return matched
}

func (r *DevelopmentPolicy) Validate() error {
	if r.Name == "" {
		return ValidationError{Field: "name", Message: "must not be empty"}
	}
	if r.LeadProgram == "" {
		return ValidationError{Field: "lead_program", Message: "must not be empty"}
	}
	if r.EffectiveFrom.IsZero() {
		return ValidationError{Field: "effective_from", Message: "must not be zero"}
	}
	if !r.EffectiveTo.IsZero() && !r.EffectiveTo.After(r.EffectiveFrom) {
		return ValidationError{Field: "effective_to", Message: "must be after effective_from"}
	}
	return nil
}
