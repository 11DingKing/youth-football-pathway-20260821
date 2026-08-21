package domain

import "time"

type Placement struct {
	ID                       string    `json:"id"`
	AthleteID                string    `json:"athlete_id"`
	LeadProgram              string    `json:"lead_program"`
	CoPrograms               []string  `json:"co_programs"`
	DevelopmentPolicyVersion int       `json:"development_policy_version"`
	PlacedAt                 time.Time `json:"placed_at"`
	PlacedBy                 string    `json:"placed_by"`
	IsCurrent                bool      `json:"is_current"`
	ShardPath                string    `json:"-"`
	DataVersion              int       `json:"data_version"`
}
