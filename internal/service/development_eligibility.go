package service

import "github.com/11DingKing/youth-football-pathway-20260821/internal/domain"

func eligibleAssessment(assessment *domain.Assessment, athleteID string) bool {
	if assessment.AthleteID != athleteID {
		return false
	}
	return assessment.Verdict != domain.AssessmentRejected
}
