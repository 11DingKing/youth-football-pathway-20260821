package index

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

func noRows(err error) error {
	if err == sql.ErrNoRows {
		return domain.ErrNotFound
	}
	return err
}

func scanTrainingCycle(row scanner) (*domain.TrainingCycle, error) {
	var c domain.TrainingCycle
	var opens, closes, created, updated string
	err := row.Scan(&c.ID, &c.Code, &c.Title, &c.Theme, &c.Status, &opens, &closes, &c.Version, &created, &updated)
	if err != nil {
		return nil, noRows(err)
	}
	if c.OpensAt, err = parseTime(opens); err != nil {
		return nil, err
	}
	if c.ClosesAt, err = parseTime(closes); err != nil {
		return nil, err
	}
	if c.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	if c.UpdatedAt, err = parseTime(updated); err != nil {
		return nil, err
	}
	return &c, nil
}

const training_cycleCols = `id,code,title,theme,status,opens_at,closes_at,version,created_at,updated_at`

func (i *Index) GetTrainingCycle(ctx context.Context, id string) (*domain.TrainingCycle, error) {
	return scanTrainingCycle(i.db.QueryRowContext(ctx, "SELECT "+training_cycleCols+" FROM training_cycles WHERE id=?", id))
}

func (i *Index) GetTrainingCycleByCode(ctx context.Context, code string) (*domain.TrainingCycle, error) {
	return scanTrainingCycle(i.db.QueryRowContext(ctx, "SELECT "+training_cycleCols+" FROM training_cycles WHERE code=?", code))
}

func (i *Index) ListTrainingCycles(ctx context.Context, status domain.TrainingCycleStatus, limit, offset int) ([]*domain.TrainingCycle, int, error) {
	where, args := "1=1", []any{}
	if status != "" {
		where, args = "status=?", append(args, status)
	}
	var total int
	if err := i.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM training_cycles WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count training_cycles: %w", err)
	}
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := i.db.QueryContext(ctx, "SELECT "+training_cycleCols+" FROM training_cycles WHERE "+where+" ORDER BY opens_at DESC LIMIT ? OFFSET ?", append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var result []*domain.TrainingCycle
	for rows.Next() {
		c, err := scanTrainingCycle(rows)
		if err != nil {
			return nil, 0, err
		}
		result = append(result, c)
	}
	return result, total, rows.Err()
}

func scanPoint(row scanner) (*domain.TrainingCenter, error) {
	var p domain.TrainingCenter
	var activated sql.NullString
	var created, updated string
	err := row.Scan(&p.ID, &p.TrainingCycleID, &p.District, &p.Name, &p.Address, &p.Topic,
		&p.DailyQuota, &p.Status, &p.Version, &activated, &created, &updated)
	if err != nil {
		return nil, noRows(err)
	}
	if p.ActivatedAt, err = scanNullableTime(activated); err != nil {
		return nil, err
	}
	if p.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	if p.UpdatedAt, err = parseTime(updated); err != nil {
		return nil, err
	}
	return &p, nil
}

const pointCols = `id,training_cycle_id,district,name,address,topic,daily_quota,status,version,activated_at,created_at,updated_at`

func (i *Index) GetTrainingCenter(ctx context.Context, id string) (*domain.TrainingCenter, error) {
	return scanPoint(i.db.QueryRowContext(ctx, "SELECT "+pointCols+" FROM training_centers WHERE id=?", id))
}

func (i *Index) ListTrainingCenters(ctx context.Context, training_cycleID string, status domain.TrainingCenterStatus) ([]*domain.TrainingCenter, error) {
	query, args := "SELECT "+pointCols+" FROM training_centers WHERE training_cycle_id=?", []any{training_cycleID}
	if status != "" {
		query += " AND status=?"
		args = append(args, status)
	}
	query += " ORDER BY district,name"
	rows, err := i.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.TrainingCenter
	for rows.Next() {
		p, err := scanPoint(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (i *Index) CountActiveTrainingCenters(ctx context.Context, training_cycleID string) (int, error) {
	var count int
	err := i.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM training_centers WHERE training_cycle_id=? AND status='active'", training_cycleID).Scan(&count)
	return count, err
}

func scanCoach(row scanner) (*domain.Coach, error) {
	var a domain.Coach
	var expertise, districts string
	var active int
	var enrolled string
	var deactivated sql.NullString
	err := row.Scan(&a.ID, &a.TrainingCycleID, &a.UserID, &a.DisplayName, &expertise, &districts,
		&a.AssessmentQuota, &active, &a.Version, &enrolled, &deactivated)
	if err != nil {
		return nil, noRows(err)
	}
	a.Expertise, a.Districts, a.Active = decodeSlice(expertise), decodeSlice(districts), active != 0
	if a.EnrolledAt, err = parseTime(enrolled); err != nil {
		return nil, err
	}
	if a.DeactivatedAt, err = scanNullableTime(deactivated); err != nil {
		return nil, err
	}
	return &a, nil
}

const coachCols = `id,training_cycle_id,user_id,display_name,expertise,districts,assessment_quota,active,version,enrolled_at,deactivated_at`

func (i *Index) GetCoach(ctx context.Context, id string) (*domain.Coach, error) {
	return scanCoach(i.db.QueryRowContext(ctx, "SELECT "+coachCols+" FROM invited_coaches WHERE id=?", id))
}

func (i *Index) ListCoaches(ctx context.Context, training_cycleID string, activeOnly bool) ([]*domain.Coach, error) {
	query := "SELECT " + coachCols + " FROM invited_coaches WHERE training_cycle_id=?"
	if activeOnly {
		query += " AND active=1"
	}
	query += " ORDER BY display_name"
	rows, err := i.db.QueryContext(ctx, query, training_cycleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.Coach
	for rows.Next() {
		a, err := scanCoach(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

func (i *Index) CountPendingAssessments(ctx context.Context, coachID string) (int, error) {
	var count int
	err := i.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM coach_assessments WHERE coach_id=? AND verdict='pending'", coachID).Scan(&count)
	return count, err
}

func scanIntake(row scanner) (*domain.AthleteEnrollment, error) {
	var in domain.AthleteEnrollment
	var accepted string
	err := row.Scan(&in.ID, &in.AthleteID, &in.TrainingCycleID, &in.TrainingCenterID, &in.IdempotencyKey, &in.Source, &accepted)
	if err != nil {
		return nil, noRows(err)
	}
	if in.AcceptedAt, err = parseTime(accepted); err != nil {
		return nil, err
	}
	return &in, nil
}

const intakeCols = `id,athlete_id,training_cycle_id,training_center_id,idempotency_key,source,accepted_at`

func (i *Index) GetAthleteEnrollment(ctx context.Context, athleteID string) (*domain.AthleteEnrollment, error) {
	return scanIntake(i.db.QueryRowContext(ctx, "SELECT "+intakeCols+" FROM athlete_enrollments WHERE athlete_id=?", athleteID))
}

func (i *Index) GetAthleteEnrollmentByKey(ctx context.Context, training_cycleID, key string) (*domain.AthleteEnrollment, error) {
	return scanIntake(i.db.QueryRowContext(ctx, "SELECT "+intakeCols+" FROM athlete_enrollments WHERE training_cycle_id=? AND idempotency_key=?", training_cycleID, key))
}

func (i *Index) CountCenterEnrollments(ctx context.Context, centerID string, from, to time.Time) (int, error) {
	var count int
	err := i.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM athlete_enrollments WHERE training_center_id=? AND accepted_at>=? AND accepted_at<?`, centerID, formatTime(from), formatTime(to)).Scan(&count)
	return count, err
}

func scanAssessment(row scanner) (*domain.Assessment, error) {
	var r domain.Assessment
	var assigned string
	var assessmented sql.NullString
	err := row.Scan(&r.ID, &r.AthleteID, &r.CoachID, &r.PanelKey, &r.Verdict, &r.Notes, &r.Version, &assigned, &assessmented)
	if err != nil {
		return nil, noRows(err)
	}
	if r.AssignedAt, err = parseTime(assigned); err != nil {
		return nil, err
	}
	if r.AssessedAt, err = scanNullableTime(assessmented); err != nil {
		return nil, err
	}
	return &r, nil
}

const assessmentCols = `id,athlete_id,coach_id,panel_key,verdict,notes,version,assigned_at,assessed_at`

func (i *Index) GetAssessment(ctx context.Context, id string) (*domain.Assessment, error) {
	return scanAssessment(i.db.QueryRowContext(ctx, "SELECT "+assessmentCols+" FROM coach_assessments WHERE id=?", id))
}

func (i *Index) ListAssessmentsByAthlete(ctx context.Context, athleteID string) ([]*domain.Assessment, error) {
	rows, err := i.db.QueryContext(ctx, "SELECT "+assessmentCols+" FROM coach_assessments WHERE athlete_id=? ORDER BY assigned_at", athleteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.Assessment
	for rows.Next() {
		r, err := scanAssessment(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func scanPlan(row scanner) (*domain.DevelopmentPlan, error) {
	var p domain.DevelopmentPlan
	var due, created, updated string
	err := row.Scan(&p.ID, &p.AthleteID, &p.AssessmentID, &p.Program, &p.Commitment,
		&p.StudyHours, &p.TrainingLoad, &p.MatchMinuteCap, &p.Status,
		&p.IdempotencyKey, &due, &p.Version, &created, &updated)
	if err != nil {
		return nil, noRows(err)
	}
	if p.DueAt, err = parseTime(due); err != nil {
		return nil, err
	}
	if p.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	if p.UpdatedAt, err = parseTime(updated); err != nil {
		return nil, err
	}
	return &p, nil
}

const planCols = `id,athlete_id,assessment_id,program,commitment,study_hours_weekly,training_minutes_weekly,match_minutes_weekly_cap,status,idempotency_key,due_at,version,created_at,updated_at`

func (i *Index) GetDevelopmentPlan(ctx context.Context, id string) (*domain.DevelopmentPlan, error) {
	return scanPlan(i.db.QueryRowContext(ctx, "SELECT "+planCols+" FROM development_plans WHERE id=?", id))
}

func (i *Index) GetDevelopmentPlanByKey(ctx context.Context, athleteID, key string) (*domain.DevelopmentPlan, error) {
	return scanPlan(i.db.QueryRowContext(ctx, "SELECT "+planCols+" FROM development_plans WHERE athlete_id=? AND idempotency_key=?", athleteID, key))
}

func (i *Index) ListDevelopmentPlansByAthlete(ctx context.Context, athleteID string) ([]*domain.DevelopmentPlan, error) {
	rows, err := i.db.QueryContext(ctx, "SELECT "+planCols+" FROM development_plans WHERE athlete_id=? ORDER BY created_at", athleteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.DevelopmentPlan
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func scanPromotion(row scanner) (*domain.PromotionDecision, error) {
	var o domain.PromotionDecision
	var created string
	var verified, published sql.NullString
	err := row.Scan(&o.ID, &o.AthleteID, &o.PlanID, &o.Status, &o.BenefitScope, &o.EvidenceRef,
		&o.Coach, &o.Version, &created, &verified, &published)
	if err != nil {
		return nil, noRows(err)
	}
	if o.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	if o.VerifiedAt, err = scanNullableTime(verified); err != nil {
		return nil, err
	}
	if o.PublishedAt, err = scanNullableTime(published); err != nil {
		return nil, err
	}
	return &o, nil
}

const promotionCols = `id,athlete_id,plan_id,status,benefit_scope,evidence_ref,coach,version,created_at,verified_at,published_at`

func (i *Index) GetPromotionByAthlete(ctx context.Context, athleteID string) (*domain.PromotionDecision, error) {
	return scanPromotion(i.db.QueryRowContext(ctx, "SELECT "+promotionCols+" FROM promotion_decisions WHERE athlete_id=?", athleteID))
}

func scanGuardianNotice(row scanner) (*domain.GuardianNotice, error) {
	var r domain.GuardianNotice
	var next, created, updated string
	var lease sql.NullString
	err := row.Scan(&r.ID, &r.AthleteID, &r.GuardianHash, &r.Channel, &r.Status, &r.Attempt,
		&next, &lease, &r.LastError, &r.Version, &created, &updated)
	if err != nil {
		return nil, noRows(err)
	}
	if r.NextAttemptAt, err = parseTime(next); err != nil {
		return nil, err
	}
	if r.LeaseUntil, err = scanNullableTime(lease); err != nil {
		return nil, err
	}
	if r.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	if r.UpdatedAt, err = parseTime(updated); err != nil {
		return nil, err
	}
	return &r, nil
}

const guardian_noticeCols = `id,athlete_id,guardian_hash,channel,status,attempt,next_attempt_at,lease_until,last_error,version,created_at,updated_at`

func (i *Index) GetGuardianNotice(ctx context.Context, id string) (*domain.GuardianNotice, error) {
	return scanGuardianNotice(i.db.QueryRowContext(ctx, "SELECT "+guardian_noticeCols+" FROM guardian_notices WHERE id=?", id))
}

func (i *Index) GetGuardianNoticeByIdentity(ctx context.Context, athleteID, guardianHash, channel string) (*domain.GuardianNotice, error) {
	return scanGuardianNotice(i.db.QueryRowContext(ctx, "SELECT "+guardian_noticeCols+" FROM guardian_notices WHERE athlete_id=? AND guardian_hash=? AND channel=?", athleteID, guardianHash, channel))
}

func (i *Index) ListReadyGuardianNotice(ctx context.Context, now time.Time, limit int) ([]*domain.GuardianNotice, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := i.db.QueryContext(ctx, "SELECT "+guardian_noticeCols+" FROM guardian_notices WHERE status='queued' AND next_attempt_at<=? AND (lease_until IS NULL OR lease_until<?) ORDER BY next_attempt_at LIMIT ?", formatTime(now), formatTime(now), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.GuardianNotice
	for rows.Next() {
		r, err := scanGuardianNotice(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func scanOutbox(row scanner) (*domain.OutboxEvent, error) {
	var e domain.OutboxEvent
	var available, created, updated string
	var lease sql.NullString
	err := row.Scan(&e.ID, &e.AggregateID, &e.Topic, &e.Payload, &e.Status, &e.Attempt,
		&e.Version, &available, &lease, &e.IdempotencyKey, &created, &updated)
	if err != nil {
		return nil, noRows(err)
	}
	if e.AvailableAt, err = parseTime(available); err != nil {
		return nil, err
	}
	if e.LeaseUntil, err = scanNullableTime(lease); err != nil {
		return nil, err
	}
	if e.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	if e.UpdatedAt, err = parseTime(updated); err != nil {
		return nil, err
	}
	return &e, nil
}

const outboxCols = `id,aggregate_id,topic,payload,status,attempt,version,available_at,lease_until,idempotency_key,created_at,updated_at`

func (i *Index) GetOutbox(ctx context.Context, id string) (*domain.OutboxEvent, error) {
	return scanOutbox(i.db.QueryRowContext(ctx, "SELECT "+outboxCols+" FROM outbox_events WHERE id=?", id))
}

func (i *Index) ListReadyOutbox(ctx context.Context, now time.Time, limit int) ([]*domain.OutboxEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := i.db.QueryContext(ctx, "SELECT "+outboxCols+" FROM outbox_events WHERE status IN ('pending','failed') AND available_at<=? AND (lease_until IS NULL OR lease_until<?) ORDER BY available_at LIMIT ?", formatTime(now), formatTime(now), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.OutboxEvent
	for rows.Next() {
		e, err := scanOutbox(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
