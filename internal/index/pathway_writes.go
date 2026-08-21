package index

import (
	"context"
	"fmt"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

func affected(result interface{ RowsAffected() (int64, error) }) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrConcurrentConflict
	}
	return nil
}

func (t *Tx) InsertTrainingCycle(ctx context.Context, c *domain.TrainingCycle) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO training_cycles
		(id,code,title,theme,status,opens_at,closes_at,version,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, c.ID, c.Code, c.Title, c.Theme, c.Status,
		formatTime(c.OpensAt), formatTime(c.ClosesAt), c.Version, formatTime(c.CreatedAt), formatTime(c.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert training_cycle: %w", err)
	}
	return nil
}

func (t *Tx) UpdateTrainingCycle(ctx context.Context, c *domain.TrainingCycle, expected int) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE training_cycles SET title=?,theme=?,status=?,opens_at=?,closes_at=?,version=?,updated_at=? WHERE id=? AND version=?`,
		c.Title, c.Theme, c.Status, formatTime(c.OpensAt), formatTime(c.ClosesAt), c.Version,
		formatTime(c.UpdatedAt), c.ID, expected)
	if err != nil {
		return fmt.Errorf("update training_cycle: %w", err)
	}
	return affected(result)
}

func (t *Tx) InsertTrainingCenter(ctx context.Context, p *domain.TrainingCenter) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO training_centers
		(id,training_cycle_id,district,name,address,topic,daily_quota,status,version,activated_at,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, p.ID, p.TrainingCycleID, p.District, p.Name, p.Address,
		p.Topic, p.DailyQuota, p.Status, p.Version, formatNullableTime(p.ActivatedAt),
		formatTime(p.CreatedAt), formatTime(p.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert training center: %w", err)
	}
	return nil
}

func (t *Tx) UpdateTrainingCenter(ctx context.Context, p *domain.TrainingCenter, expected int) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE training_centers SET district=?,name=?,address=?,topic=?,daily_quota=?,status=?,version=?,activated_at=?,updated_at=? WHERE id=? AND version=?`,
		p.District, p.Name, p.Address, p.Topic, p.DailyQuota, p.Status, p.Version,
		formatNullableTime(p.ActivatedAt), formatTime(p.UpdatedAt), p.ID, expected)
	if err != nil {
		return fmt.Errorf("update training center: %w", err)
	}
	return affected(result)
}

func (t *Tx) InsertCoach(ctx context.Context, a *domain.Coach) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO invited_coaches
		(id,training_cycle_id,user_id,display_name,expertise,districts,assessment_quota,active,version,enrolled_at,deactivated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, a.ID, a.TrainingCycleID, a.UserID, a.DisplayName,
		encodeSlice(a.Expertise), encodeSlice(a.Districts), a.AssessmentQuota, boolToInt(a.Active),
		a.Version, formatTime(a.EnrolledAt), formatNullableTime(a.DeactivatedAt))
	if err != nil {
		return fmt.Errorf("insert coach: %w", err)
	}
	return nil
}

func (t *Tx) InsertAthleteEnrollment(ctx context.Context, in *domain.AthleteEnrollment) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO athlete_enrollments
		(id,athlete_id,training_cycle_id,training_center_id,idempotency_key,source,accepted_at)
		VALUES (?,?,?,?,?,?,?)`, in.ID, in.AthleteID, in.TrainingCycleID, in.TrainingCenterID,
		in.IdempotencyKey, in.Source, formatTime(in.AcceptedAt))
	if err != nil {
		return fmt.Errorf("insert athlete intake: %w", err)
	}
	return nil
}

func (t *Tx) InsertAssessment(ctx context.Context, r *domain.Assessment) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO coach_assessments
		(id,athlete_id,coach_id,panel_key,verdict,notes,version,assigned_at,assessed_at)
		VALUES (?,?,?,?,?,?,?,?,?)`, r.ID, r.AthleteID, r.CoachID, r.PanelKey, r.Verdict,
		r.Notes, r.Version, formatTime(r.AssignedAt), formatNullableTime(r.AssessedAt))
	if err != nil {
		return fmt.Errorf("insert assessment: %w", err)
	}
	return nil
}

func (t *Tx) UpdateAssessment(ctx context.Context, r *domain.Assessment, expected int) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE coach_assessments SET verdict=?,notes=?,version=?,assessed_at=? WHERE id=? AND version=?`,
		r.Verdict, r.Notes, r.Version, formatNullableTime(r.AssessedAt), r.ID, expected)
	if err != nil {
		return fmt.Errorf("update assessment: %w", err)
	}
	return affected(result)
}

func (t *Tx) InsertDevelopmentPlan(ctx context.Context, p *domain.DevelopmentPlan) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO development_plans
		(id,athlete_id,assessment_id,program,commitment,study_hours_weekly,training_minutes_weekly,match_minutes_weekly_cap,status,idempotency_key,due_at,version,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, p.ID, p.AthleteID, p.AssessmentID, p.Program, p.Commitment,
		p.StudyHours, p.TrainingLoad, p.MatchMinuteCap, p.Status, p.IdempotencyKey, formatTime(p.DueAt), p.Version, formatTime(p.CreatedAt), formatTime(p.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert development plan: %w", err)
	}
	return nil
}

func (t *Tx) UpdateDevelopmentPlan(ctx context.Context, p *domain.DevelopmentPlan, expected int) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE development_plans SET commitment=?,study_hours_weekly=?,training_minutes_weekly=?,match_minutes_weekly_cap=?,status=?,due_at=?,version=?,updated_at=? WHERE id=? AND version=?`,
		p.Commitment, p.StudyHours, p.TrainingLoad, p.MatchMinuteCap, p.Status, formatTime(p.DueAt), p.Version, formatTime(p.UpdatedAt), p.ID, expected)
	if err != nil {
		return fmt.Errorf("update development plan: %w", err)
	}
	return affected(result)
}

func (t *Tx) InsertPromotion(ctx context.Context, o *domain.PromotionDecision) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO promotion_decisions
		(id,athlete_id,plan_id,status,benefit_scope,evidence_ref,coach,version,created_at,verified_at,published_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, o.ID, o.AthleteID, o.PlanID, o.Status, o.BenefitScope,
		o.EvidenceRef, o.Coach, o.Version, formatTime(o.CreatedAt), formatNullableTime(o.VerifiedAt), formatNullableTime(o.PublishedAt))
	if err != nil {
		return fmt.Errorf("insert promotion: %w", err)
	}
	return nil
}

func (t *Tx) UpdatePromotion(ctx context.Context, o *domain.PromotionDecision, expected int) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE promotion_decisions SET status=?,benefit_scope=?,evidence_ref=?,coach=?,version=?,verified_at=?,published_at=? WHERE id=? AND version=?`,
		o.Status, o.BenefitScope, o.EvidenceRef, o.Coach, o.Version,
		formatNullableTime(o.VerifiedAt), formatNullableTime(o.PublishedAt), o.ID, expected)
	if err != nil {
		return fmt.Errorf("update promotion: %w", err)
	}
	return affected(result)
}

func (t *Tx) InsertGuardianNotice(ctx context.Context, r *domain.GuardianNotice) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO guardian_notices
		(id,athlete_id,guardian_hash,channel,status,attempt,next_attempt_at,lease_until,last_error,version,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, r.ID, r.AthleteID, r.GuardianHash, r.Channel, r.Status,
		r.Attempt, formatTime(r.NextAttemptAt), formatNullableTime(r.LeaseUntil), r.LastError,
		r.Version, formatTime(r.CreatedAt), formatTime(r.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert guardian_notice: %w", err)
	}
	return nil
}

func (t *Tx) UpdateGuardianNotice(ctx context.Context, r *domain.GuardianNotice, expected int) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE guardian_notices SET status=?,attempt=?,next_attempt_at=?,lease_until=?,last_error=?,version=?,updated_at=? WHERE id=? AND version=?`,
		r.Status, r.Attempt, formatTime(r.NextAttemptAt), formatNullableTime(r.LeaseUntil), r.LastError,
		r.Version, formatTime(r.UpdatedAt), r.ID, expected)
	if err != nil {
		return fmt.Errorf("update guardian_notice: %w", err)
	}
	return affected(result)
}

func (t *Tx) InsertOutbox(ctx context.Context, e *domain.OutboxEvent) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO outbox_events
		(id,aggregate_id,topic,payload,status,attempt,version,available_at,lease_until,idempotency_key,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, e.ID, e.AggregateID, e.Topic, e.Payload, e.Status, e.Attempt, e.Version,
		formatTime(e.AvailableAt), formatNullableTime(e.LeaseUntil), e.IdempotencyKey,
		formatTime(e.CreatedAt), formatTime(e.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

func (t *Tx) UpdateOutbox(ctx context.Context, e *domain.OutboxEvent, expected int) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE outbox_events SET status=?,attempt=?,version=?,available_at=?,lease_until=?,updated_at=? WHERE id=? AND version=?`,
		e.Status, e.Attempt, e.Version, formatTime(e.AvailableAt), formatNullableTime(e.LeaseUntil), formatTime(e.UpdatedAt), e.ID, expected)
	if err != nil {
		return fmt.Errorf("update outbox event: %w", err)
	}
	return affected(result)
}
