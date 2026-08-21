package service_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/service"
)

type pathwayFixture struct {
	athleteSvc *service.AthleteService
	pathwaySvc *service.PathwayService
	ctx        context.Context
	now        time.Time
	clock      *clock.Mock
}

func setupPathway(t *testing.T) pathwayFixture {
	t.Helper()
	athleteSvc, _, _, _, st, clk, ctx := setupService(t)
	now := time.Date(2026, 8, 21, 9, 0, 0, 0, time.FixedZone("Asia/Shanghai", 8*60*60))
	clk.Set(now)
	return pathwayFixture{athleteSvc: athleteSvc, pathwaySvc: service.NewPathwayService(st, clk), ctx: ctx, now: now, clock: clk}
}

func createOpenTrainingCycle(t *testing.T, f pathwayFixture, quota int) (*domain.TrainingCycle, *domain.TrainingCenter) {
	t.Helper()
	training_cycle, err := f.pathwaySvc.CreateTrainingCycle(f.ctx, service.CreateTrainingCycleRequest{
		Code: "QIXI-2026", Title: "承滇风精神 抒云岭民意", Theme: "城市治理金点子",
		OpensAt: f.now.Add(-time.Hour), ClosesAt: f.now.Add(14 * 24 * time.Hour), Actor: "municipal-fa",
	})
	require.NoError(t, err)
	point, err := f.pathwaySvc.AddTrainingCenter(f.ctx, service.AddTrainingCenterRequest{
		TrainingCycleID: training_cycle.ID, District: "西城区", Name: "先农坛青训中心", Address: "先农坛体校训练基地",
		Topic: "社区公共空间与出行", DailyQuota: quota, Actor: "district-office",
	})
	require.NoError(t, err)
	point, err = f.pathwaySvc.ActivateTrainingCenter(f.ctx, point.ID, "district-office")
	require.NoError(t, err)
	training_cycle, err = f.pathwaySvc.TransitionTrainingCycle(f.ctx, training_cycle.ID, domain.TrainingCycleOpen, "municipal-fa")
	require.NoError(t, err)
	return training_cycle, point
}

func registerAthlete(t *testing.T, f pathwayFixture, ref string) *domain.Athlete {
	t.Helper()
	athlete, err := f.athleteSvc.Register(f.ctx, service.RegisterAthleteRequest{
		ExternalRef: ref, Title: "守门员专项培养档案", Description: "记录校园学习、专项训练和赛事表现",
		GuardianName: "杨女士", GuardianContact: "contact-token", Category: "青少年体能",
		Keywords: []string{"守门员专项训练", "扑救技术"}, RegisteredBy: "guardian-001",
	})
	require.NoError(t, err)
	return athlete
}

func TestPathwayTrainingCycleRequiresActiveTrainingCenterBeforeOpening(t *testing.T) {
	f := setupPathway(t)
	training_cycle, err := f.pathwaySvc.CreateTrainingCycle(f.ctx, service.CreateTrainingCycleRequest{
		Code: "NO-POINT", Title: "家门口建言", Theme: "社区微治理",
		OpensAt: f.now.Add(-time.Minute), ClosesAt: f.now.Add(time.Hour), Actor: "municipal-fa",
	})
	require.NoError(t, err)
	_, err = f.pathwaySvc.TransitionTrainingCycle(f.ctx, training_cycle.ID, domain.TrainingCycleOpen, "municipal-fa")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrValidation)
	loaded, err := f.pathwaySvc.CreateTrainingCycle(f.ctx, service.CreateTrainingCycleRequest{
		Code: "NO-POINT", Title: "家门口建言", Theme: "社区微治理",
		OpensAt: f.now.Add(-time.Minute), ClosesAt: f.now.Add(time.Hour), Actor: "municipal-fa",
	})
	require.NoError(t, err)
	assert.Equal(t, domain.TrainingCycleDraft, loaded.Status)
}

func TestPathwayAthleteEnrollmentIsIdempotentAndBoundToOpenPoint(t *testing.T) {
	f := setupPathway(t)
	training_cycle, point := createOpenTrainingCycle(t, f, 10)
	athlete := registerAthlete(t, f, "KM-INTAKE-001")

	first, err := f.pathwaySvc.IntakeAthlete(f.ctx, athlete.ID, training_cycle.ID, point.ID, "wechat-msg-001", "online", "guardian-001")
	require.NoError(t, err)
	second, err := f.pathwaySvc.IntakeAthlete(f.ctx, athlete.ID, training_cycle.ID, point.ID, "wechat-msg-001", "online", "guardian-001")
	require.NoError(t, err)
	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, point.ID, second.TrainingCenterID)
}

func TestPathwayTrainingCenterQuotaIsEnforcedAcrossConcurrentIntakes(t *testing.T) {
	f := setupPathway(t)
	training_cycle, point := createOpenTrainingCycle(t, f, 1)
	one := registerAthlete(t, f, "KM-CAPACITY-001")
	two := registerAthlete(t, f, "KM-CAPACITY-002")

	start := make(chan struct{})
	results := make(chan error, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for index, athlete := range []*domain.Athlete{one, two} {
		go func(index int, athlete *domain.Athlete) {
			ready.Done()
			<-start
			_, err := f.pathwaySvc.IntakeAthlete(f.ctx, athlete.ID, training_cycle.ID, point.ID, "capacity-key-"+string(rune('a'+index)), "offline", "center-coordinator")
			results <- err
		}(index, athlete)
	}
	ready.Wait()
	close(start)
	var successes, failures int
	for range 2 {
		if err := <-results; err == nil {
			successes++
		} else {
			failures++
		}
	}
	assert.Equal(t, 1, successes)
	assert.Equal(t, 1, failures)
}

func TestPathwayAssessmentQuotaAndDecisionLifecycle(t *testing.T) {
	f := setupPathway(t)
	training_cycle, point := createOpenTrainingCycle(t, f, 10)
	coach, err := f.pathwaySvc.EnrollCoach(f.ctx, service.EnrollCoachRequest{
		TrainingCycleID: training_cycle.ID, UserID: "coach-yang", DisplayName: "杨蕾",
		Expertise: []string{"医务社会工作"}, Districts: []string{"呈贡区"}, AssessmentQuota: 1, Actor: "municipal-fa",
	})
	require.NoError(t, err)
	one := registerAthlete(t, f, "KM-REVIEW-001")
	two := registerAthlete(t, f, "KM-REVIEW-002")
	_, err = f.pathwaySvc.IntakeAthlete(f.ctx, one.ID, training_cycle.ID, point.ID, "assessment-intake-1", "coach", coach.UserID)
	require.NoError(t, err)
	_, err = f.pathwaySvc.IntakeAthlete(f.ctx, two.ID, training_cycle.ID, point.ID, "assessment-intake-2", "offline", "center-coordinator")
	require.NoError(t, err)

	assessment, err := f.pathwaySvc.AssignAssessment(f.ctx, one.ID, coach.ID, "health-panel-1", "assessment-coordinator")
	require.NoError(t, err)
	_, err = f.pathwaySvc.AssignAssessment(f.ctx, two.ID, coach.ID, "health-panel-2", "assessment-coordinator")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrConcurrentConflict)

	assessment, err = f.pathwaySvc.DecideAssessment(f.ctx, assessment.ID, domain.AssessmentAccepted, "球员技术基础符合阶段培养要求", coach.UserID)
	require.NoError(t, err)
	assert.Equal(t, domain.AssessmentAccepted, assessment.Verdict)
	_, err = f.pathwaySvc.DecideAssessment(f.ctx, assessment.ID, domain.AssessmentRejected, "重复决定", coach.UserID)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidTransition)

	second, err := f.pathwaySvc.AssignAssessment(f.ctx, two.ID, coach.ID, "health-panel-2", "assessment-coordinator")
	require.NoError(t, err)
	assert.Equal(t, domain.AssessmentPending, second.Verdict)
}

func TestPathwayDevelopmentRequiresAcceptedAssessmentAndIdempotentPlan(t *testing.T) {
	f := setupPathway(t)
	training_cycle, point := createOpenTrainingCycle(t, f, 10)
	coach, err := f.pathwaySvc.EnrollCoach(f.ctx, service.EnrollCoachRequest{TrainingCycleID: training_cycle.ID, UserID: "coach-1", DisplayName: "青训教练", Expertise: []string{"守门员训练"}, Districts: []string{"西城区"}, AssessmentQuota: 3, Actor: "municipal-fa"})
	require.NoError(t, err)
	athlete := registerAthlete(t, f, "KM-PLAN-001")
	_, err = f.pathwaySvc.IntakeAthlete(f.ctx, athlete.ID, training_cycle.ID, point.ID, "plan-intake", "offline", "center-coordinator")
	require.NoError(t, err)
	assessment, err := f.pathwaySvc.AssignAssessment(f.ctx, athlete.ID, coach.ID, "transport-panel", "coordinator")
	require.NoError(t, err)

	req := service.CreateDevelopmentPlanRequest{AthleteID: athlete.ID, AssessmentID: assessment.ID, Program: "市守门员训练运输局", Commitment: "开展现场踏勘并形成联办方案", IdempotencyKey: "program-accept-001", DueAt: f.now.Add(7 * 24 * time.Hour), Actor: "coordinator"}
	_, err = f.pathwaySvc.CreateDevelopmentPlan(f.ctx, req)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrValidation)
	_, err = f.pathwaySvc.DecideAssessment(f.ctx, assessment.ID, domain.AssessmentAccepted, "公共出行收益明确", coach.UserID)
	require.NoError(t, err)
	first, err := f.pathwaySvc.CreateDevelopmentPlan(f.ctx, req)
	require.NoError(t, err)
	second, err := f.pathwaySvc.CreateDevelopmentPlan(f.ctx, req)
	require.NoError(t, err)
	assert.Equal(t, first.ID, second.ID)
}

func TestPathwayPromotionWaitsForAllPlansAndCompletedAthlete(t *testing.T) {
	f := setupPathway(t)
	training_cycle, point := createOpenTrainingCycle(t, f, 10)
	coach, err := f.pathwaySvc.EnrollCoach(f.ctx, service.EnrollCoachRequest{TrainingCycleID: training_cycle.ID, UserID: "coach-convert", DisplayName: "专业青训教练", Expertise: []string{"运动表现分析"}, Districts: []string{"西城区"}, AssessmentQuota: 2, Actor: "municipal-fa"})
	require.NoError(t, err)
	athlete := registerAthlete(t, f, "KM-CONVERT-001")
	_, err = f.pathwaySvc.IntakeAthlete(f.ctx, athlete.ID, training_cycle.ID, point.ID, "convert-intake", "online", "guardian")
	require.NoError(t, err)
	assessment, err := f.pathwaySvc.AssignAssessment(f.ctx, athlete.ID, coach.ID, "promotion-panel", "coordinator")
	require.NoError(t, err)
	_, err = f.pathwaySvc.DecideAssessment(f.ctx, assessment.ID, domain.AssessmentAccepted, "可操作且具备普惠价值", coach.UserID)
	require.NoError(t, err)
	plan, err := f.pathwaySvc.CreateDevelopmentPlan(f.ctx, service.CreateDevelopmentPlanRequest{AthleteID: athlete.ID, AssessmentID: assessment.ID, Program: "市级U15梯队", Commitment: "完成文化课保障和周期训练评估", IdempotencyKey: "health-plan", DueAt: f.now.Add(10 * 24 * time.Hour), Actor: "coordinator"})
	require.NoError(t, err)

	request := service.ProposePromotionRequest{AthleteID: athlete.ID, PlanID: plan.ID, BenefitScope: "北京市U15后备梯队", EvidenceRef: "evidence://competition/u15-selection", Actor: "coordinator"}
	_, err = f.pathwaySvc.ProposePromotion(f.ctx, request)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidTransition)
	_, err = f.pathwaySvc.TransitionDevelopmentPlan(f.ctx, plan.ID, domain.DevelopmentAccepted, "program")
	require.NoError(t, err)
	_, err = f.pathwaySvc.TransitionDevelopmentPlan(f.ctx, plan.ID, domain.DevelopmentImplementing, "program")
	require.NoError(t, err)
	_, err = f.athleteSvc.StartProcessing(f.ctx, athlete.ID, "program")
	require.NoError(t, err)
	_, err = f.athleteSvc.Complete(f.ctx, athlete.ID, "program")
	require.NoError(t, err)
	_, err = f.pathwaySvc.ProposePromotion(f.ctx, request)
	require.Error(t, err)
	_, err = f.pathwaySvc.TransitionDevelopmentPlan(f.ctx, plan.ID, domain.DevelopmentCompleted, "program")
	require.NoError(t, err)
	outcome, err := f.pathwaySvc.ProposePromotion(f.ctx, request)
	require.NoError(t, err)
	assert.Equal(t, domain.PromotionProposed, outcome.Status)
}

func TestPathwayPublishedPromotionQueuesGuardianNoticeAndOutboxAtomically(t *testing.T) {
	f := setupPathway(t)
	outcome, athleteID := completePromotion(t, f)
	require.Equal(t, domain.PromotionPublished, outcome.Status)

	receipt, err := f.pathwaySvc.QueueGuardianNotice(f.ctx, athleteID, "sha256:guardian-1", "wechat")
	require.NoError(t, err)
	duplicate, err := f.pathwaySvc.QueueGuardianNotice(f.ctx, athleteID, "sha256:guardian-1", "wechat")
	require.NoError(t, err)
	assert.Equal(t, receipt.ID, duplicate.ID)
	events, err := f.pathwaySvc.ClaimOutbox(f.ctx, 10, time.Minute)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, athleteID, events[0].AggregateID)
}

func TestPathwayConcurrentOutboxClaimsGrantSingleLease(t *testing.T) {
	f := setupPathway(t)
	_, athleteID := completePromotion(t, f)
	_, err := f.pathwaySvc.QueueGuardianNotice(f.ctx, athleteID, "sha256:guardian-outbox", "wechat")
	require.NoError(t, err)

	start := make(chan struct{})
	results := make(chan []*domain.OutboxEvent, 2)
	errs := make(chan error, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for range 2 {
		go func() {
			ready.Done()
			<-start
			claimed, claimErr := f.pathwaySvc.ClaimOutbox(f.ctx, 1, time.Minute)
			results <- claimed
			errs <- claimErr
		}()
	}
	ready.Wait()
	close(start)

	total := 0
	for range 2 {
		require.NoError(t, <-errs)
		total += len(<-results)
	}
	assert.Equal(t, 1, total)
}

func TestPathwayGuardianNoticeRetryBackoffAndPermanentFailure(t *testing.T) {
	f := setupPathway(t)
	_, athleteID := completePromotion(t, f)
	queued, err := f.pathwaySvc.QueueGuardianNotice(f.ctx, athleteID, "sha256:guardian-retry", "sms")
	require.NoError(t, err)

	claimed, err := f.pathwaySvc.ClaimGuardianNotice(f.ctx, 1, time.Minute)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	first, err := f.pathwaySvc.CompleteGuardianNotice(f.ctx, queued.ID, errors.New("provider unavailable"), 2, time.Second)
	require.NoError(t, err)
	assert.Equal(t, domain.GuardianNoticeQueued, first.Status)
	assert.Equal(t, 1, first.Attempt)

	beforeBackoff, err := f.pathwaySvc.ClaimGuardianNotice(f.ctx, 1, time.Minute)
	require.NoError(t, err)
	assert.Empty(t, beforeBackoff)
	f.clock.Add(time.Second)
	claimed, err = f.pathwaySvc.ClaimGuardianNotice(f.ctx, 1, time.Minute)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	failed, err := f.pathwaySvc.CompleteGuardianNotice(f.ctx, queued.ID, errors.New("provider unavailable again"), 2, time.Second)
	require.NoError(t, err)
	assert.Equal(t, domain.GuardianNoticePermanentFailed, failed.Status)
	assert.Equal(t, 2, failed.Attempt)
}

func completePromotion(t *testing.T, f pathwayFixture) (*domain.PromotionDecision, string) {
	t.Helper()
	training_cycle, point := createOpenTrainingCycle(t, f, 10)
	coach, err := f.pathwaySvc.EnrollCoach(f.ctx, service.EnrollCoachRequest{TrainingCycleID: training_cycle.ID, UserID: "coach-full", DisplayName: "全流程青训教练", Expertise: []string{"青少年体能"}, Districts: []string{"西城区"}, AssessmentQuota: 2, Actor: "municipal-fa"})
	require.NoError(t, err)
	athlete := registerAthlete(t, f, "KM-FULL-"+time.Now().Format("150405.000000"))
	_, err = f.pathwaySvc.IntakeAthlete(f.ctx, athlete.ID, training_cycle.ID, point.ID, "full-intake-"+athlete.ID, "online", "guardian")
	require.NoError(t, err)
	assessment, err := f.pathwaySvc.AssignAssessment(f.ctx, athlete.ID, coach.ID, "full-panel-"+athlete.ID, "coordinator")
	require.NoError(t, err)
	_, err = f.pathwaySvc.DecideAssessment(f.ctx, assessment.ID, domain.AssessmentAccepted, "具备公共价值和执行条件", coach.UserID)
	require.NoError(t, err)
	plan, err := f.pathwaySvc.CreateDevelopmentPlan(f.ctx, service.CreateDevelopmentPlanRequest{AthleteID: athlete.ID, AssessmentID: assessment.ID, Program: "区级青训梯队", Commitment: "完成学训计划并提交比赛观察记录", IdempotencyKey: "full-plan", DueAt: f.now.Add(24 * time.Hour), Actor: "coordinator"})
	require.NoError(t, err)
	for _, status := range []domain.DevelopmentPlanStatus{domain.DevelopmentAccepted, domain.DevelopmentImplementing, domain.DevelopmentCompleted} {
		_, err = f.pathwaySvc.TransitionDevelopmentPlan(f.ctx, plan.ID, status, "coordinator")
		require.NoError(t, err)
	}
	_, err = f.athleteSvc.StartProcessing(f.ctx, athlete.ID, "coordinator")
	require.NoError(t, err)
	_, err = f.athleteSvc.Complete(f.ctx, athlete.ID, "coordinator")
	require.NoError(t, err)
	_, err = f.pathwaySvc.ProposePromotion(f.ctx, service.ProposePromotionRequest{AthleteID: athlete.ID, PlanID: plan.ID, BenefitScope: "专题覆盖群众", EvidenceRef: "evidence://full/1", Actor: "coordinator"})
	require.NoError(t, err)
	outcome, err := f.pathwaySvc.VerifyPromotion(f.ctx, athlete.ID, "coach", true)
	require.NoError(t, err)
	return outcome, athlete.ID
}
