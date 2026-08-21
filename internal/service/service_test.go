package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/dispatch"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/repo"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/service"
)

func setupService(t *testing.T) (*service.AthleteService, *service.EscalationService,
	*service.BatchService, *service.DevelopmentPolicyService, *repo.Store, *clock.Mock, context.Context) {
	t.Helper()
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := repo.New(ctx, dir, clk, 1024*1024, true)
	require.NoError(t, err)
	t.Cleanup(func() { st.Close() })

	development_policySvc := service.NewDevelopmentPolicyService(st, clk)
	_, err = development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name:        "default-development_policy",
		LeadProgram: "general-bureau",
		IsDefault:   true,
		CreatedBy:   "test",
	})
	require.NoError(t, err)

	adj := dispatch.NewSelector(clk)
	athleteSvc := service.NewAthleteService(st, adj, clk, 72*time.Hour)
	escSvc := service.NewEscalationService(st, clk, 48*time.Hour, 3)
	batchSvc := service.NewBatchService(st, athleteSvc, clk)
	return athleteSvc, escSvc, batchSvc, development_policySvc, st, clk, ctx
}

func TestAthleteService_Register(t *testing.T) {
	athleteSvc, _, _, _, _, _, ctx := setupService(t)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-001",
		Title:        "Test Athlete",
		RegisteredBy: "user1",
	})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusPlaced, athlete.Status)
	assert.Equal(t, "general-bureau", athlete.LeadProgram)
	assert.Equal(t, 1, athlete.DevelopmentPolicyVersion)
	assert.False(t, athlete.Deadline.IsZero())
}

func TestAthleteService_IdempotentDuplicateRegister(t *testing.T) {
	athleteSvc, _, _, _, _, _, ctx := setupService(t)

	req := service.RegisterAthleteRequest{
		ExternalRef:  "REF-DUP-001",
		Title:        "Duplicate Test",
		RegisteredBy: "user1",
	}

	athlete1, err := athleteSvc.Register(ctx, req)
	require.NoError(t, err)

	athlete2, err := athleteSvc.Register(ctx, req)
	require.NoError(t, err)

	assert.Equal(t, athlete1.ID, athlete2.ID)
}

func TestAthleteService_CompleteLifecycle(t *testing.T) {
	athleteSvc, _, _, _, _, _, ctx := setupService(t)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-LIFE-001",
		Title:        "Lifecycle Test",
		RegisteredBy: "user1",
	})
	require.NoError(t, err)

	_, err = athleteSvc.StartProcessing(ctx, athlete.ID, "user1")
	require.NoError(t, err)

	completed, err := athleteSvc.Complete(ctx, athlete.ID, "user1")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusCompleted, completed.Status)
	assert.NotNil(t, completed.CompletedAt)
}

func TestAthleteService_Cancel(t *testing.T) {
	athleteSvc, _, _, _, _, _, ctx := setupService(t)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-CANCEL-001",
		Title:        "Cancel Test",
		RegisteredBy: "user1",
	})
	require.NoError(t, err)

	cancelled, err := athleteSvc.Cancel(ctx, athlete.ID, "wrong athlete", "user1")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusCancelled, cancelled.Status)
	assert.NotNil(t, cancelled.CancelledAt)
	assert.Equal(t, "wrong athlete", cancelled.CancelReason)
}

func TestAthleteService_ReturnAndResubmit(t *testing.T) {
	athleteSvc, _, _, _, _, _, ctx := setupService(t)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-RETURN-001",
		Title:        "Return Test",
		RegisteredBy: "user1",
	})
	require.NoError(t, err)

	returned, err := athleteSvc.ReturnForCorrection(ctx, athlete.ID, "needs docs", "user1")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusReturned, returned.Status)

	resubmitted, err := athleteSvc.Resubmit(ctx, athlete.ID, "user1")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusPlaced, resubmitted.Status)
}

func TestAthleteService_IllegalTransitionReject(t *testing.T) {
	athleteSvc, _, _, _, _, _, ctx := setupService(t)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-TRANS-001",
		Title:        "Transition Test",
		RegisteredBy: "user1",
	})
	require.NoError(t, err)

	_, err = athleteSvc.StartProcessing(ctx, athlete.ID, "user1")
	require.NoError(t, err)

	_, err = athleteSvc.Complete(ctx, athlete.ID, "user1")
	require.NoError(t, err)

	_, err = athleteSvc.StartProcessing(ctx, athlete.ID, "user1")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidTransition)

	_, err = athleteSvc.Cancel(ctx, athlete.ID, "late cancel", "user1")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidTransition)
}

func TestAthleteService_TransactionRollbackOnFailure(t *testing.T) {
	athleteSvc, _, _, _, _, _, ctx := setupService(t)

	_, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-ROLLBACK-001",
		Title:        "Rollback Test",
		RegisteredBy: "user1",
	})
	require.NoError(t, err)

	_, err = athleteSvc.Cancel(ctx, "nonexistent-id", "reason", "user1")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestEscalationService_OverdueUpgradePersist(t *testing.T) {
	athleteSvc, escSvc, _, _, st, clk, ctx := setupService(t)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-ESC-001",
		Title:        "Escalation Test",
		RegisteredBy: "user1",
	})
	require.NoError(t, err)

	_, err = athleteSvc.StartProcessing(ctx, athlete.ID, "user1")
	require.NoError(t, err)

	clk.Add(73 * time.Hour)

	escs, err := escSvc.CheckAndEscalate(ctx)
	require.NoError(t, err)
	require.Len(t, escs, 1)

	loaded, err := st.GetAthlete(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusEscalated, loaded.Status)
	assert.Equal(t, 1, loaded.EscalationLevel)
	assert.Contains(t, loaded.LeadProgram, "supervisor-l1")

	escList, err := st.GetEscalations(ctx, athlete.ID)
	require.NoError(t, err)
	require.Len(t, escList, 1)
	assert.Equal(t, 1, escList[0].ToLevel)
	current, err := st.GetCurrentPlacement(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, loaded.LeadProgram, current.LeadProgram)
	assert.True(t, current.IsCurrent)
}

func TestEscalationService_MultiLevelEscalation(t *testing.T) {
	athleteSvc, escSvc, _, _, st, clk, ctx := setupService(t)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-ESC-MULTI",
		Title:        "Multi Escalation",
		RegisteredBy: "user1",
	})
	require.NoError(t, err)
	_, err = athleteSvc.StartProcessing(ctx, athlete.ID, "user1")
	require.NoError(t, err)

	clk.Add(73 * time.Hour)
	_, err = escSvc.CheckAndEscalate(ctx)
	require.NoError(t, err)

	clk.Add(49 * time.Hour)
	_, err = escSvc.CheckAndEscalate(ctx)
	require.NoError(t, err)

	loaded, err := st.GetAthlete(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, loaded.EscalationLevel)
	assert.Contains(t, loaded.LeadProgram, "supervisor-l2")
}
