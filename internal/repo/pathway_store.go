package repo

import (
	"context"
	"time"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

func (s *Store) GetTrainingCycle(ctx context.Context, id string) (*domain.TrainingCycle, error) {
	return s.index.GetTrainingCycle(ctx, id)
}
func (s *Store) GetTrainingCycleByCode(ctx context.Context, code string) (*domain.TrainingCycle, error) {
	return s.index.GetTrainingCycleByCode(ctx, code)
}
func (s *Store) ListTrainingCycles(ctx context.Context, status domain.TrainingCycleStatus, limit, offset int) ([]*domain.TrainingCycle, int, error) {
	return s.index.ListTrainingCycles(ctx, status, limit, offset)
}
func (s *Store) GetTrainingCenter(ctx context.Context, id string) (*domain.TrainingCenter, error) {
	return s.index.GetTrainingCenter(ctx, id)
}
func (s *Store) ListTrainingCenters(ctx context.Context, training_cycleID string, status domain.TrainingCenterStatus) ([]*domain.TrainingCenter, error) {
	return s.index.ListTrainingCenters(ctx, training_cycleID, status)
}
func (s *Store) CountActiveTrainingCenters(ctx context.Context, training_cycleID string) (int, error) {
	return s.index.CountActiveTrainingCenters(ctx, training_cycleID)
}
func (s *Store) GetCoach(ctx context.Context, id string) (*domain.Coach, error) {
	return s.index.GetCoach(ctx, id)
}
func (s *Store) ListCoaches(ctx context.Context, training_cycleID string, activeOnly bool) ([]*domain.Coach, error) {
	return s.index.ListCoaches(ctx, training_cycleID, activeOnly)
}
func (s *Store) CountPendingAssessments(ctx context.Context, coachID string) (int, error) {
	return s.index.CountPendingAssessments(ctx, coachID)
}
func (s *Store) GetAthleteEnrollment(ctx context.Context, id string) (*domain.AthleteEnrollment, error) {
	return s.index.GetAthleteEnrollment(ctx, id)
}
func (s *Store) GetAthleteEnrollmentByKey(ctx context.Context, id, key string) (*domain.AthleteEnrollment, error) {
	return s.index.GetAthleteEnrollmentByKey(ctx, id, key)
}
func (s *Store) CountCenterEnrollments(ctx context.Context, id string, from, to time.Time) (int, error) {
	return s.index.CountCenterEnrollments(ctx, id, from, to)
}
func (s *Store) GetAssessment(ctx context.Context, id string) (*domain.Assessment, error) {
	return s.index.GetAssessment(ctx, id)
}
func (s *Store) ListAssessmentsByAthlete(ctx context.Context, id string) ([]*domain.Assessment, error) {
	return s.index.ListAssessmentsByAthlete(ctx, id)
}
func (s *Store) GetDevelopmentPlan(ctx context.Context, id string) (*domain.DevelopmentPlan, error) {
	return s.index.GetDevelopmentPlan(ctx, id)
}
func (s *Store) GetDevelopmentPlanByKey(ctx context.Context, id, key string) (*domain.DevelopmentPlan, error) {
	return s.index.GetDevelopmentPlanByKey(ctx, id, key)
}
func (s *Store) ListDevelopmentPlansByAthlete(ctx context.Context, id string) ([]*domain.DevelopmentPlan, error) {
	return s.index.ListDevelopmentPlansByAthlete(ctx, id)
}
func (s *Store) GetPromotionByAthlete(ctx context.Context, id string) (*domain.PromotionDecision, error) {
	return s.index.GetPromotionByAthlete(ctx, id)
}
func (s *Store) GetGuardianNotice(ctx context.Context, id string) (*domain.GuardianNotice, error) {
	return s.index.GetGuardianNotice(ctx, id)
}
func (s *Store) GetGuardianNoticeByIdentity(ctx context.Context, id, hash, channel string) (*domain.GuardianNotice, error) {
	return s.index.GetGuardianNoticeByIdentity(ctx, id, hash, channel)
}
func (s *Store) ListReadyGuardianNotice(ctx context.Context, now time.Time, limit int) ([]*domain.GuardianNotice, error) {
	return s.index.ListReadyGuardianNotice(ctx, now, limit)
}
func (s *Store) GetOutbox(ctx context.Context, id string) (*domain.OutboxEvent, error) {
	return s.index.GetOutbox(ctx, id)
}
func (s *Store) ListReadyOutbox(ctx context.Context, now time.Time, limit int) ([]*domain.OutboxEvent, error) {
	return s.index.ListReadyOutbox(ctx, now, limit)
}

func (t *storeTx) InsertTrainingCycle(ctx context.Context, v *domain.TrainingCycle) error {
	return t.tx.InsertTrainingCycle(ctx, v)
}
func (t *storeTx) UpdateTrainingCycle(ctx context.Context, v *domain.TrainingCycle, expected int) error {
	return t.tx.UpdateTrainingCycle(ctx, v, expected)
}
func (t *storeTx) InsertTrainingCenter(ctx context.Context, v *domain.TrainingCenter) error {
	return t.tx.InsertTrainingCenter(ctx, v)
}
func (t *storeTx) UpdateTrainingCenter(ctx context.Context, v *domain.TrainingCenter, expected int) error {
	return t.tx.UpdateTrainingCenter(ctx, v, expected)
}
func (t *storeTx) InsertCoach(ctx context.Context, v *domain.Coach) error {
	return t.tx.InsertCoach(ctx, v)
}
func (t *storeTx) InsertAthleteEnrollment(ctx context.Context, v *domain.AthleteEnrollment) error {
	return t.capacity.Within(func() error {
		return t.tx.InsertAthleteEnrollment(ctx, v)
	})
}
func (t *storeTx) InsertAssessment(ctx context.Context, v *domain.Assessment) error {
	return t.tx.InsertAssessment(ctx, v)
}
func (t *storeTx) UpdateAssessment(ctx context.Context, v *domain.Assessment, expected int) error {
	return t.tx.UpdateAssessment(ctx, v, expected)
}
func (t *storeTx) InsertDevelopmentPlan(ctx context.Context, v *domain.DevelopmentPlan) error {
	return t.tx.InsertDevelopmentPlan(ctx, v)
}
func (t *storeTx) UpdateDevelopmentPlan(ctx context.Context, v *domain.DevelopmentPlan, expected int) error {
	return t.tx.UpdateDevelopmentPlan(ctx, v, expected)
}
func (t *storeTx) InsertPromotion(ctx context.Context, v *domain.PromotionDecision) error {
	return t.tx.InsertPromotion(ctx, v)
}
func (t *storeTx) UpdatePromotion(ctx context.Context, v *domain.PromotionDecision, expected int) error {
	return t.tx.UpdatePromotion(ctx, v, expected)
}
func (t *storeTx) InsertGuardianNotice(ctx context.Context, v *domain.GuardianNotice) error {
	return t.tx.InsertGuardianNotice(ctx, v)
}
func (t *storeTx) UpdateGuardianNotice(ctx context.Context, v *domain.GuardianNotice, expected int) error {
	return t.tx.UpdateGuardianNotice(ctx, v, expected)
}
func (t *storeTx) InsertOutbox(ctx context.Context, v *domain.OutboxEvent) error {
	return t.tx.InsertOutbox(ctx, v)
}
func (t *storeTx) UpdateOutbox(ctx context.Context, v *domain.OutboxEvent, expected int) error {
	return t.tx.UpdateOutbox(ctx, v, expected)
}
