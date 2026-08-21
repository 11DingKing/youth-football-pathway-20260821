package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/auditlog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

type PathwayService struct {
	store store.Store
	clock domain.Clock
}

func NewPathwayService(st store.Store, clock domain.Clock) *PathwayService {
	return &PathwayService{store: st, clock: clock}
}

type CreateTrainingCycleRequest struct {
	Code     string    `json:"code"`
	Title    string    `json:"title"`
	Theme    string    `json:"theme"`
	OpensAt  time.Time `json:"opens_at"`
	ClosesAt time.Time `json:"closes_at"`
	Actor    string    `json:"actor"`
}

func (s *PathwayService) CreateTrainingCycle(ctx context.Context, req CreateTrainingCycleRequest) (*domain.TrainingCycle, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("create training_cycle cancelled: %w", err)
	}
	if req.Actor == "" {
		return nil, domain.ValidationError{Field: "actor", Message: "must not be empty"}
	}
	if existing, err := s.store.GetTrainingCycleByCode(ctx, req.Code); err == nil {
		return existing, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, fmt.Errorf("check training_cycle code: %w", err)
	}
	now := s.clock.Now()
	training_cycle := &domain.TrainingCycle{ID: uuid.NewString(), Code: strings.TrimSpace(req.Code), Title: strings.TrimSpace(req.Title), Theme: strings.TrimSpace(req.Theme), Status: domain.TrainingCycleDraft, OpensAt: req.OpensAt, ClosesAt: req.ClosesAt, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := training_cycle.Validate(); err != nil {
		return nil, err
	}
	err := s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.InsertTrainingCycle(ctx, training_cycle); err != nil {
			return fmt.Errorf("save training_cycle: %w", err)
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(training_cycle.ID, "training_cycle", "training_cycle_created", req.Actor, now, training_cycle.Code))
	})
	if err != nil {
		return nil, fmt.Errorf("create training_cycle transaction: %w", err)
	}
	return training_cycle, nil
}

type AddTrainingCenterRequest struct {
	TrainingCycleID string `json:"training_cycle_id"`
	District        string `json:"district"`
	Name            string `json:"name"`
	Address         string `json:"address"`
	Topic           string `json:"topic"`
	DailyQuota      int    `json:"daily_quota"`
	Actor           string `json:"actor"`
}

func (s *PathwayService) AddTrainingCenter(ctx context.Context, req AddTrainingCenterRequest) (*domain.TrainingCenter, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("add training center cancelled: %w", err)
	}
	training_cycle, err := s.store.GetTrainingCycle(ctx, req.TrainingCycleID)
	if err != nil {
		return nil, fmt.Errorf("load training_cycle: %w", err)
	}
	if training_cycle.Status != domain.TrainingCycleDraft {
		return nil, fmt.Errorf("%w: points can only be added while training_cycle is draft", domain.ErrInvalidTransition)
	}
	now := s.clock.Now()
	point := &domain.TrainingCenter{ID: uuid.NewString(), TrainingCycleID: req.TrainingCycleID, District: strings.TrimSpace(req.District), Name: strings.TrimSpace(req.Name), Address: strings.TrimSpace(req.Address), Topic: strings.TrimSpace(req.Topic), DailyQuota: req.DailyQuota, Status: domain.TrainingCenterPreparing, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := point.Validate(); err != nil {
		return nil, err
	}
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.InsertTrainingCenter(ctx, point); err != nil {
			return fmt.Errorf("save training center: %w", err)
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(point.ID, "training_center", "training_center_added", req.Actor, now, training_cycle.ID))
	})
	if err != nil {
		return nil, fmt.Errorf("add training center transaction: %w", err)
	}
	return point, nil
}

func (s *PathwayService) ActivateTrainingCenter(ctx context.Context, centerID, actor string) (*domain.TrainingCenter, error) {
	point, err := s.store.GetTrainingCenter(ctx, centerID)
	if err != nil {
		return nil, fmt.Errorf("load training center: %w", err)
	}
	training_cycle, err := s.store.GetTrainingCycle(ctx, point.TrainingCycleID)
	if err != nil {
		return nil, fmt.Errorf("load training_cycle: %w", err)
	}
	if training_cycle.Status != domain.TrainingCycleDraft && training_cycle.Status != domain.TrainingCycleOpen {
		return nil, fmt.Errorf("%w: training_cycle does not accept point activation", domain.ErrInvalidTransition)
	}
	if point.Status == domain.TrainingCenterActive {
		return point, nil
	}
	if point.Status != domain.TrainingCenterPreparing && point.Status != domain.TrainingCenterPaused {
		return nil, fmt.Errorf("%w: point %s cannot be activated from %s", domain.ErrInvalidTransition, point.ID, point.Status)
	}
	now, expected := s.clock.Now(), point.Version
	point.Status, point.ActivatedAt, point.UpdatedAt, point.Version = domain.TrainingCenterActive, &now, now, expected+1
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.UpdateTrainingCenter(ctx, point, expected); err != nil {
			return err
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(point.ID, "training_center", "training_center_activated", actor, now, training_cycle.ID))
	})
	if err != nil {
		return nil, fmt.Errorf("activate training center: %w", err)
	}
	return point, nil
}

func (s *PathwayService) TransitionTrainingCycle(ctx context.Context, id string, to domain.TrainingCycleStatus, actor string) (*domain.TrainingCycle, error) {
	training_cycle, err := s.store.GetTrainingCycle(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load training_cycle: %w", err)
	}
	if to == domain.TrainingCycleOpen {
		count, err := s.store.CountActiveTrainingCenters(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("count active training centers: %w", err)
		}
		if count == 0 {
			return nil, fmt.Errorf("training_cycle requires an active training center: %w", domain.ErrValidation)
		}
	}
	if to == domain.TrainingCycleAssessment {
		points, err := s.store.ListTrainingCenters(ctx, id, domain.TrainingCenterActive)
		if err != nil {
			return nil, err
		}
		if len(points) == 0 {
			return nil, fmt.Errorf("training_cycle has no active collection coverage: %w", domain.ErrValidation)
		}
	}
	expected := training_cycle.Version
	if err := training_cycle.Transition(to); err != nil {
		return nil, err
	}
	now := s.clock.Now()
	training_cycle.Version++
	training_cycle.UpdatedAt = now
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.UpdateTrainingCycle(ctx, training_cycle, expected); err != nil {
			return err
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(training_cycle.ID, "training_cycle", "training_cycle_"+string(to), actor, now, training_cycle.Code))
	})
	if err != nil {
		return nil, fmt.Errorf("transition training_cycle: %w", err)
	}
	return training_cycle, nil
}

type EnrollCoachRequest struct {
	TrainingCycleID string   `json:"training_cycle_id"`
	UserID          string   `json:"user_id"`
	DisplayName     string   `json:"display_name"`
	Expertise       []string `json:"expertise"`
	Districts       []string `json:"districts"`
	AssessmentQuota int      `json:"assessment_quota"`
	Actor           string   `json:"actor"`
}

func (s *PathwayService) EnrollCoach(ctx context.Context, req EnrollCoachRequest) (*domain.Coach, error) {
	training_cycle, err := s.store.GetTrainingCycle(ctx, req.TrainingCycleID)
	if err != nil {
		return nil, fmt.Errorf("load training_cycle: %w", err)
	}
	if training_cycle.Status == domain.TrainingCycleClosed {
		return nil, fmt.Errorf("%w: closed training_cycle rejects coach enrollment", domain.ErrInvalidTransition)
	}
	now := s.clock.Now()
	coach := &domain.Coach{ID: uuid.NewString(), TrainingCycleID: req.TrainingCycleID, UserID: req.UserID, DisplayName: req.DisplayName, Expertise: append([]string(nil), req.Expertise...), Districts: append([]string(nil), req.Districts...), AssessmentQuota: req.AssessmentQuota, Active: true, Version: 1, EnrolledAt: now}
	if err := coach.Validate(); err != nil {
		return nil, err
	}
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.InsertCoach(ctx, coach); err != nil {
			return fmt.Errorf("save coach: %w", err)
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(coach.ID, "coach", "coach_enrolled", req.Actor, now, training_cycle.ID))
	})
	if err != nil {
		return nil, fmt.Errorf("enroll coach transaction: %w", err)
	}
	return coach, nil
}

func (s *PathwayService) IntakeAthlete(ctx context.Context, athleteID, training_cycleID, centerID, idempotencyKey, source, actor string) (*domain.AthleteEnrollment, error) {
	if idempotencyKey == "" {
		return nil, domain.ValidationError{Field: "idempotency_key", Message: "must not be empty"}
	}
	if source != "online" && source != "offline" && source != "coach" {
		return nil, domain.ValidationError{Field: "source", Message: "must be online, offline or coach"}
	}
	if existing, err := s.store.GetAthleteEnrollmentByKey(ctx, training_cycleID, idempotencyKey); err == nil {
		return existing, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	athlete, err := s.store.GetAthlete(ctx, athleteID)
	if err != nil {
		return nil, fmt.Errorf("load athlete: %w", err)
	}
	if _, err := s.store.GetAthleteEnrollment(ctx, athlete.ID); err == nil {
		return nil, fmt.Errorf("athlete already belongs to an intake: %w", domain.ErrDuplicate)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	training_cycle, err := s.store.GetTrainingCycle(ctx, training_cycleID)
	if err != nil {
		return nil, fmt.Errorf("load training_cycle: %w", err)
	}
	now := s.clock.Now()
	if training_cycle.Status != domain.TrainingCycleOpen || now.Before(training_cycle.OpensAt) || !now.Before(training_cycle.ClosesAt) {
		return nil, fmt.Errorf("training_cycle is not within its public collection window: %w", domain.ErrInvalidTransition)
	}
	point, err := s.store.GetTrainingCenter(ctx, centerID)
	if err != nil {
		return nil, fmt.Errorf("load training center: %w", err)
	}
	if point.TrainingCycleID != training_cycle.ID || point.Status != domain.TrainingCenterActive {
		return nil, fmt.Errorf("active training center must belong to training_cycle: %w", domain.ErrValidation)
	}
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	used, err := s.store.CountCenterEnrollments(ctx, point.ID, dayStart, dayStart.AddDate(0, 0, 1))
	if err != nil {
		return nil, fmt.Errorf("count point capacity: %w", err)
	}
	if used >= point.DailyQuota {
		return nil, fmt.Errorf("training center daily capacity reached: %w", domain.ErrConcurrentConflict)
	}
	intake := &domain.AthleteEnrollment{ID: uuid.NewString(), AthleteID: athlete.ID, TrainingCycleID: training_cycle.ID, TrainingCenterID: point.ID, IdempotencyKey: idempotencyKey, Source: source, AcceptedAt: now}
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.InsertAthleteEnrollment(ctx, intake); err != nil {
			return fmt.Errorf("save athlete intake: %w", err)
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(athlete.ID, "athlete", "athlete_enrollment_linked", actor, now, point.ID))
	})
	if err != nil {
		return nil, fmt.Errorf("intake athlete transaction: %w", err)
	}
	return intake, nil
}

func (s *PathwayService) AssignAssessment(ctx context.Context, athleteID, coachID, panelKey, actor string) (*domain.Assessment, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("assign assessment cancelled: %w", err)
	}
	athlete, err := s.store.GetAthlete(ctx, athleteID)
	if err != nil {
		return nil, fmt.Errorf("load athlete: %w", err)
	}
	if athlete.Status.IsTerminal() {
		return nil, fmt.Errorf("terminal athlete cannot enter assessment: %w", domain.ErrInvalidTransition)
	}
	coach, err := s.store.GetCoach(ctx, coachID)
	if err != nil {
		return nil, fmt.Errorf("load coach: %w", err)
	}
	if !coach.Active {
		return nil, fmt.Errorf("inactive coach: %w", domain.ErrValidation)
	}
	training_cycle, err := s.store.GetTrainingCycle(ctx, coach.TrainingCycleID)
	if err != nil {
		return nil, fmt.Errorf("load coach training_cycle: %w", err)
	}
	if training_cycle.Status != domain.TrainingCycleOpen && training_cycle.Status != domain.TrainingCycleAssessment {
		return nil, fmt.Errorf("training_cycle is not accepting assessments: %w", domain.ErrInvalidTransition)
	}
	pending, err := s.store.CountPendingAssessments(ctx, coach.ID)
	if err != nil {
		return nil, fmt.Errorf("count coach workload: %w", err)
	}
	if pending >= coach.AssessmentQuota {
		return nil, fmt.Errorf("coach assessment quota reached: %w", domain.ErrConcurrentConflict)
	}
	if strings.TrimSpace(panelKey) == "" {
		return nil, domain.ValidationError{Field: "panel_key", Message: "must not be empty"}
	}
	now := s.clock.Now()
	assessment := &domain.Assessment{ID: uuid.NewString(), AthleteID: athlete.ID, CoachID: coach.ID, PanelKey: panelKey, Verdict: domain.AssessmentPending, Version: 1, AssignedAt: now}
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.InsertAssessment(ctx, assessment); err != nil {
			return fmt.Errorf("save assessment: %w", err)
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(athlete.ID, "athlete", "assessment_assigned", actor, now, coach.ID))
	})
	if err != nil {
		return nil, fmt.Errorf("assign professional assessment: %w", err)
	}
	return assessment, nil
}

func (s *PathwayService) DecideAssessment(ctx context.Context, assessmentID string, verdict domain.AssessmentVerdict, notes, actor string) (*domain.Assessment, error) {
	assessment, err := s.store.GetAssessment(ctx, assessmentID)
	if err != nil {
		return nil, fmt.Errorf("load assessment: %w", err)
	}
	expected, now := assessment.Version, s.clock.Now()
	if err := assessment.Decide(verdict, notes, now); err != nil {
		return nil, err
	}
	assessment.Version++
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.UpdateAssessment(ctx, assessment, expected); err != nil {
			return err
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(assessment.AthleteID, "athlete", "assessment_decided", actor, now, string(verdict)))
	})
	if err != nil {
		return nil, fmt.Errorf("decide professional assessment: %w", err)
	}
	return assessment, nil
}

type CreateDevelopmentPlanRequest struct {
	AthleteID      string    `json:"athlete_id"`
	AssessmentID   string    `json:"assessment_id"`
	Program        string    `json:"program"`
	Commitment     string    `json:"commitment"`
	StudyHours     int       `json:"study_hours_weekly"`
	TrainingLoad   int       `json:"training_minutes_weekly"`
	MatchMinuteCap int       `json:"match_minutes_weekly_cap"`
	IdempotencyKey string    `json:"idempotency_key"`
	DueAt          time.Time `json:"due_at"`
	Actor          string    `json:"actor"`
}

func (s *PathwayService) CreateDevelopmentPlan(ctx context.Context, req CreateDevelopmentPlanRequest) (*domain.DevelopmentPlan, error) {
	if req.IdempotencyKey == "" {
		return nil, domain.ValidationError{Field: "idempotency_key", Message: "must not be empty"}
	}
	if req.StudyHours == 0 {
		req.StudyHours = 15
	}
	if req.TrainingLoad == 0 {
		req.TrainingLoad = 360
	}
	if req.MatchMinuteCap == 0 {
		req.MatchMinuteCap = 120
	}
	if req.StudyHours < 10 || req.TrainingLoad > 600 || req.MatchMinuteCap > 180 {
		return nil, fmt.Errorf("study and load safeguards are not satisfied: %w", domain.ErrValidation)
	}
	if existing, err := s.store.GetDevelopmentPlanByKey(ctx, req.AthleteID, req.IdempotencyKey); err == nil {
		return existing, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	assessment, err := s.store.GetAssessment(ctx, req.AssessmentID)
	if err != nil {
		return nil, fmt.Errorf("load assessment: %w", err)
	}
	if assessment.AthleteID != req.AthleteID || assessment.Verdict != domain.AssessmentAccepted {
		return nil, fmt.Errorf("accepted assessment for this athlete is required: %w", domain.ErrValidation)
	}
	if req.Program == "" || req.Commitment == "" || !s.clock.Now().Before(req.DueAt) {
		return nil, fmt.Errorf("program, commitment and future due date are required: %w", domain.ErrValidation)
	}
	now := s.clock.Now()
	plan := &domain.DevelopmentPlan{ID: uuid.NewString(), AthleteID: req.AthleteID, AssessmentID: req.AssessmentID, Program: req.Program, Commitment: req.Commitment, StudyHours: req.StudyHours, TrainingLoad: req.TrainingLoad, MatchMinuteCap: req.MatchMinuteCap, Status: domain.DevelopmentProposed, IdempotencyKey: req.IdempotencyKey, DueAt: req.DueAt, Version: 1, CreatedAt: now, UpdatedAt: now}
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.InsertDevelopmentPlan(ctx, plan); err != nil {
			return fmt.Errorf("save development plan: %w", err)
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(plan.AthleteID, "athlete", "development_plan_created", req.Actor, now, plan.Program))
	})
	if err != nil {
		return nil, fmt.Errorf("create development plan transaction: %w", err)
	}
	return plan, nil
}

func (s *PathwayService) TransitionDevelopmentPlan(ctx context.Context, id string, to domain.DevelopmentPlanStatus, actor string) (*domain.DevelopmentPlan, error) {
	plan, err := s.store.GetDevelopmentPlan(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load development plan: %w", err)
	}
	expected := plan.Version
	if err := plan.Transition(to); err != nil {
		return nil, err
	}
	now := s.clock.Now()
	plan.Version++
	plan.UpdatedAt = now
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.UpdateDevelopmentPlan(ctx, plan, expected); err != nil {
			return err
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(plan.AthleteID, "athlete", "development_"+string(to), actor, now, plan.Program))
	})
	if err != nil {
		return nil, fmt.Errorf("transition development plan: %w", err)
	}
	return plan, nil
}

type ProposePromotionRequest struct {
	AthleteID    string `json:"athlete_id"`
	PlanID       string `json:"plan_id"`
	BenefitScope string `json:"benefit_scope"`
	EvidenceRef  string `json:"evidence_ref"`
	Actor        string `json:"actor"`
}

func (s *PathwayService) ProposePromotion(ctx context.Context, req ProposePromotionRequest) (*domain.PromotionDecision, error) {
	if existing, err := s.store.GetPromotionByAthlete(ctx, req.AthleteID); err == nil {
		return existing, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	athlete, err := s.store.GetAthlete(ctx, req.AthleteID)
	if err != nil {
		return nil, fmt.Errorf("load athlete: %w", err)
	}
	if athlete.Status != domain.StatusCompleted {
		return nil, fmt.Errorf("athlete must be completed before promotion: %w", domain.ErrInvalidTransition)
	}
	plans, err := s.store.ListDevelopmentPlansByAthlete(ctx, req.AthleteID)
	if err != nil {
		return nil, fmt.Errorf("list development plans: %w", err)
	}
	if len(plans) == 0 {
		return nil, fmt.Errorf("at least one development plan is required: %w", domain.ErrValidation)
	}
	found := false
	for _, plan := range plans {
		if plan.Status != domain.DevelopmentCompleted {
			return nil, fmt.Errorf("all development plans must be completed: %w", domain.ErrInvalidTransition)
		}
		if plan.ID == req.PlanID {
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("promotion plan does not belong to athlete: %w", domain.ErrValidation)
	}
	if req.BenefitScope == "" || req.EvidenceRef == "" {
		return nil, fmt.Errorf("benefit scope and evidence are required: %w", domain.ErrValidation)
	}
	now := s.clock.Now()
	outcome := &domain.PromotionDecision{ID: uuid.NewString(), AthleteID: req.AthleteID, PlanID: req.PlanID, Status: domain.PromotionProposed, BenefitScope: req.BenefitScope, EvidenceRef: req.EvidenceRef, Version: 1, CreatedAt: now}
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.InsertPromotion(ctx, outcome); err != nil {
			return fmt.Errorf("save promotion: %w", err)
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(outcome.AthleteID, "athlete", "promotion_proposed", req.Actor, now, outcome.EvidenceRef))
	})
	if err != nil {
		return nil, fmt.Errorf("propose promotion transaction: %w", err)
	}
	return outcome, nil
}

func (s *PathwayService) VerifyPromotion(ctx context.Context, athleteID, coach string, publish bool) (*domain.PromotionDecision, error) {
	outcome, err := s.store.GetPromotionByAthlete(ctx, athleteID)
	if err != nil {
		return nil, fmt.Errorf("load promotion: %w", err)
	}
	expected, now := outcome.Version, s.clock.Now()
	if outcome.Status == domain.PromotionProposed {
		outcome.Status, outcome.Coach, outcome.VerifiedAt = domain.PromotionVerified, coach, &now
	} else if outcome.Status != domain.PromotionVerified {
		return nil, fmt.Errorf("promotion cannot be verified from %s: %w", outcome.Status, domain.ErrInvalidTransition)
	}
	if publish {
		outcome.Status, outcome.PublishedAt = domain.PromotionPublished, &now
	}
	outcome.Version++
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.UpdatePromotion(ctx, outcome, expected); err != nil {
			return err
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(outcome.AthleteID, "athlete", "promotion_"+string(outcome.Status), coach, now, outcome.EvidenceRef))
	})
	if err != nil {
		return nil, fmt.Errorf("verify promotion: %w", err)
	}
	return outcome, nil
}

func (s *PathwayService) QueueGuardianNotice(ctx context.Context, athleteID, guardianHash, channel string) (*domain.GuardianNotice, error) {
	if guardianHash == "" || channel == "" {
		return nil, fmt.Errorf("guardian_notice identity and channel are required: %w", domain.ErrValidation)
	}
	if existing, err := s.store.GetGuardianNoticeByIdentity(ctx, athleteID, guardianHash, channel); err == nil {
		if reusableGuardianNotice(ctx, s.store, existing) {
			return existing, nil
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	outcome, err := s.store.GetPromotionByAthlete(ctx, athleteID)
	if err != nil {
		return nil, fmt.Errorf("load promotion: %w", err)
	}
	if outcome.Status != domain.PromotionPublished {
		return nil, fmt.Errorf("published promotion is required before guardian_notice: %w", domain.ErrInvalidTransition)
	}
	now := s.clock.Now()
	receipt := &domain.GuardianNotice{ID: uuid.NewString(), AthleteID: athleteID, GuardianHash: guardianHash, Channel: channel, Status: domain.GuardianNoticeQueued, NextAttemptAt: now, Version: 1, CreatedAt: now, UpdatedAt: now}
	event := &domain.OutboxEvent{ID: uuid.NewString(), AggregateID: athleteID, Topic: "pathway.guardian_notice.queued", Payload: fmt.Sprintf(`{"guardian_notice_id":%q,"channel":%q}`, receipt.ID, channel), Status: "pending", Version: 1, AvailableAt: now, IdempotencyKey: "guardian_notice:" + receipt.ID, CreatedAt: now, UpdatedAt: now}
	err = s.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.InsertGuardianNotice(ctx, receipt); err != nil {
			return fmt.Errorf("save guardian_notice receipt: %w", err)
		}
		if err := tx.InsertOutbox(ctx, event); err != nil {
			return fmt.Errorf("save guardian_notice event: %w", err)
		}
		return tx.SaveAudit(ctx, auditlog.NewEntry(athleteID, "athlete", "guardian_notice_queued", "system", now, channel))
	})
	if err != nil {
		return nil, fmt.Errorf("queue guardian_notice transaction: %w", err)
	}
	return receipt, nil
}

func (s *PathwayService) ClaimGuardianNotice(ctx context.Context, limit int, lease time.Duration) ([]*domain.GuardianNotice, error) {
	now := s.clock.Now()
	ready, err := s.store.ListReadyGuardianNotice(ctx, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list ready guardian_notice: %w", err)
	}
	claimed := make([]*domain.GuardianNotice, 0, len(ready))
	for _, receipt := range ready {
		if err := ctx.Err(); err != nil {
			return claimed, fmt.Errorf("claim guardian_notice cancelled: %w", err)
		}
		expected := receipt.Version
		until := now.Add(lease)
		receipt.Status, receipt.LeaseUntil, receipt.Version, receipt.UpdatedAt = domain.GuardianNoticeDelivering, &until, expected+1, now
		if err := s.store.WithTx(ctx, func(tx store.Tx) error { return tx.UpdateGuardianNotice(ctx, receipt, expected) }); err != nil {
			if errors.Is(err, domain.ErrConcurrentConflict) {
				continue
			}
			return claimed, fmt.Errorf("claim guardian_notice %s: %w", receipt.ID, err)
		}
		claimed = append(claimed, receipt)
	}
	return claimed, nil
}

func (s *PathwayService) CompleteGuardianNotice(ctx context.Context, id string, deliveryErr error, maxAttempts int, baseBackoff time.Duration) (*domain.GuardianNotice, error) {
	receipt, err := s.store.GetGuardianNotice(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load guardian_notice: %w", err)
	}
	if receipt.Status != domain.GuardianNoticeDelivering {
		return nil, fmt.Errorf("guardian_notice is not leased: %w", domain.ErrInvalidTransition)
	}
	expected, now := receipt.Version, s.clock.Now()
	receipt.Version++
	receipt.UpdatedAt = now
	receipt.LeaseUntil = nil
	if deliveryErr == nil {
		receipt.Status, receipt.LastError = domain.GuardianNoticeDelivered, ""
	} else {
		receipt.Attempt++
		receipt.LastError = deliveryErr.Error()
		if receipt.Attempt >= maxAttempts {
			receipt.Status = domain.GuardianNoticePermanentFailed
		} else {
			receipt.Status = domain.GuardianNoticeQueued
			receipt.NextAttemptAt = now.Add(baseBackoff * time.Duration(1<<min(receipt.Attempt-1, 8)))
		}
	}
	err = s.store.WithTx(ctx, func(tx store.Tx) error { return tx.UpdateGuardianNotice(ctx, receipt, expected) })
	if err != nil {
		return nil, fmt.Errorf("complete guardian_notice delivery: %w", err)
	}
	return receipt, nil
}

func (s *PathwayService) ClaimOutbox(ctx context.Context, limit int, lease time.Duration) ([]*domain.OutboxEvent, error) {
	now := s.clock.Now()
	ready, err := s.store.ListReadyOutbox(ctx, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list ready outbox events: %w", err)
	}
	claimed := make([]*domain.OutboxEvent, 0, len(ready))
	for _, event := range ready {
		if err := ctx.Err(); err != nil {
			return claimed, fmt.Errorf("claim outbox cancelled: %w", err)
		}
		expected := event.Version
		until := now.Add(lease)
		event.Status, event.LeaseUntil, event.UpdatedAt, event.Version = "processing", &until, now, expected+1
		if err := s.store.WithTx(ctx, func(tx store.Tx) error { return tx.UpdateOutbox(ctx, event, expected) }); err != nil {
			if errors.Is(err, domain.ErrConcurrentConflict) {
				continue
			}
			return claimed, err
		}
		claimed = append(claimed, event)
	}
	return claimed, nil
}

func (s *PathwayService) CompleteOutbox(ctx context.Context, id string, publishErr error, maxAttempts int, backoff time.Duration) (*domain.OutboxEvent, error) {
	event, err := s.store.GetOutbox(ctx, id)
	if err != nil {
		return nil, err
	}
	if event.Status != "processing" {
		return nil, fmt.Errorf("outbox event is not leased: %w", domain.ErrInvalidTransition)
	}
	now := s.clock.Now()
	expected := event.Version
	event.LeaseUntil = nil
	event.UpdatedAt = now
	event.Version++
	if publishErr == nil {
		event.Status = "published"
	} else {
		event.Attempt++
		if event.Attempt >= maxAttempts {
			event.Status = "failed"
			event.AvailableAt = now.Add(24 * time.Hour)
		} else {
			event.Status = "failed"
			event.AvailableAt = now.Add(backoff * time.Duration(1<<min(event.Attempt-1, 8)))
		}
	}
	if err := s.store.WithTx(ctx, func(tx store.Tx) error { return tx.UpdateOutbox(ctx, event, expected) }); err != nil {
		return nil, err
	}
	return event, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
