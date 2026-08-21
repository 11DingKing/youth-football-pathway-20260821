package worker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/applog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/auditlog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/config"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/dispatch"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/repo"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/service"
)

type fakeTicker struct{ ch chan time.Time }

func (f *fakeTicker) C() <-chan time.Time { return f.ch }
func (f *fakeTicker) Stop()               {}

func testWorkerCfg() config.SchedulerConfig {
	return config.SchedulerConfig{
		ReevalInterval:         1 * time.Second,
		EscalationInterval:     1 * time.Second,
		ReconciliationInterval: 5 * time.Second,
		MaxRetries:             3,
		BaseBackoff:            10 * time.Millisecond,
		TaskTimeout:            5 * time.Second,
	}
}

func setupWorkerTest(t *testing.T) (*ReevalWorker, *repo.Store, *clock.Mock, context.Context) {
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

	w := New(clk, dispatch.NewSelector(clk), st, testWorkerCfg(), applog.New("error", "json"))
	return w, st, clk, ctx
}

func TestWorker_DevelopmentPolicyVersionEvolutionReeval(t *testing.T) {
	w, st, clk, ctx := setupWorkerTest(t)
	athleteSvc := service.NewAthleteService(st, dispatch.NewSelector(clk), clk, 72*time.Hour)
	development_policySvc := service.NewDevelopmentPolicyService(st, clk)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef:  "REF-REEVAL-001",
		Title:        "Reeval Athlete",
		RegisteredBy: "u1",
	})
	require.NoError(t, err)
	require.Equal(t, 1, athlete.DevelopmentPolicyVersion)
	require.Equal(t, "general-bureau", athlete.LeadProgram)

	development_policy2, err := development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name:             "default-development_policy-v2",
		LeadProgram:      "special-bureau",
		IsDefault:        true,
		CreatedBy:        "regulator",
		SupersedeVersion: 1,
	})
	require.NoError(t, err)
	require.Equal(t, 2, development_policy2.Version)

	require.NoError(t, w.RunOnce(ctx))

	loaded, err := st.GetAthlete(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, loaded.DevelopmentPolicyVersion)
	assert.Equal(t, "special-bureau", loaded.LeadProgram)
	assert.Equal(t, domain.StatusPlaced, loaded.Status)

	assigns, err := st.GetPlacements(ctx, athlete.ID)
	require.NoError(t, err)
	require.Len(t, assigns, 2)
	current, err := st.GetCurrentPlacement(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, current.DevelopmentPolicyVersion)
	assert.True(t, current.IsCurrent)

	audits, _, err := st.ListAudit(ctx, domain.AuditFilter{EntityID: athlete.ID, PageSize: 50})
	require.NoError(t, err)
	found := false
	for _, a := range audits {
		if a.Action == auditlog.ActionDevelopmentPolicyReevaluated {
			found = true
		}
	}
	assert.True(t, found, "expected development_policy_reevaluated audit entry")
}

func TestWorker_RestartRecoverReplayPersist(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()

	st, err := repo.New(ctx, dir, clk, 1024*1024, true)
	require.NoError(t, err)
	development_policySvc := service.NewDevelopmentPolicyService(st, clk)
	_, err = development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name: "default", LeadProgram: "general-bureau", IsDefault: true, CreatedBy: "test",
	})
	require.NoError(t, err)
	athleteSvc := service.NewAthleteService(st, dispatch.NewSelector(clk), clk, 72*time.Hour)
	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef: "REF-RESTART", Title: "Restart Athlete", RegisteredBy: "u1",
	})
	require.NoError(t, err)
	_, err = development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name: "default-v2", LeadProgram: "restart-bureau", IsDefault: true,
		CreatedBy: "regulator", SupersedeVersion: 1,
	})
	require.NoError(t, err)
	require.NoError(t, st.Close())

	st2, err := repo.New(ctx, dir, clk, 1024*1024, true)
	require.NoError(t, err)
	t.Cleanup(func() { st2.Close() })

	w := New(clk, dispatch.NewSelector(clk), st2, testWorkerCfg(), applog.New("error", "json"))
	require.NoError(t, w.RunOnce(ctx))

	loaded, err := st2.GetAthlete(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, loaded.DevelopmentPolicyVersion)
	assert.Equal(t, "restart-bureau", loaded.LeadProgram)
	assert.Equal(t, int64(1), w.Reevaluated())
}

func TestWorker_IdempotentDuplicateRetry(t *testing.T) {
	w, st, clk, ctx := setupWorkerTest(t)
	athleteSvc := service.NewAthleteService(st, dispatch.NewSelector(clk), clk, 72*time.Hour)
	development_policySvc := service.NewDevelopmentPolicyService(st, clk)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef: "REF-IDEMP", Title: "Idempotent", RegisteredBy: "u1",
	})
	require.NoError(t, err)
	_, err = development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name: "default-v2", LeadProgram: "idemp-bureau", IsDefault: true,
		CreatedBy: "regulator", SupersedeVersion: 1,
	})
	require.NoError(t, err)

	require.NoError(t, w.RunOnce(ctx))
	require.NoError(t, w.RunOnce(ctx))
	require.NoError(t, w.RunOnce(ctx))

	loaded, err := st.GetAthlete(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, loaded.DevelopmentPolicyVersion)
	assigns, err := st.GetPlacements(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Len(t, assigns, 2, "no duplicate placements from repeated sweeps")
	assert.Equal(t, int64(1), w.Reevaluated())
}

func TestWorker_ConcurrentParallelRace(t *testing.T) {
	w, st, clk, ctx := setupWorkerTest(t)
	athleteSvc := service.NewAthleteService(st, dispatch.NewSelector(clk), clk, 72*time.Hour)
	development_policySvc := service.NewDevelopmentPolicyService(st, clk)

	const n = 10
	athleteIDs := make([]string, n)
	for i := 0; i < n; i++ {
		it, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
			ExternalRef: fmt.Sprintf("REF-RACE-%d", i), Title: "Race", RegisteredBy: "u1",
		})
		require.NoError(t, err)
		athleteIDs[i] = it.ID
	}
	_, err := development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name: "default-v2", LeadProgram: "race-bureau", IsDefault: true,
		CreatedBy: "regulator", SupersedeVersion: 1,
	})
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = w.RunOnce(ctx)
		}()
	}
	wg.Wait()

	for _, id := range athleteIDs {
		loaded, err := st.GetAthlete(ctx, id)
		require.NoError(t, err)
		assert.Equalf(t, 2, loaded.DevelopmentPolicyVersion, "athlete %s not re-evaluated", id)
		assert.Equal(t, "race-bureau", loaded.LeadProgram)
		current, err := st.GetCurrentPlacement(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, 2, current.DevelopmentPolicyVersion)
		assigns, err := st.GetPlacements(ctx, id)
		require.NoError(t, err)
		currentCount := 0
		for _, a := range assigns {
			if a.IsCurrent {
				currentCount++
			}
		}
		assert.Equalf(t, 1, currentCount, "athlete %s has %d current placements", id, currentCount)
	}
	assert.GreaterOrEqual(t, w.Reevaluated(), int64(n))
}

func TestWorker_TerminalAthleteNotReevaluated(t *testing.T) {
	w, st, clk, ctx := setupWorkerTest(t)
	athleteSvc := service.NewAthleteService(st, dispatch.NewSelector(clk), clk, 72*time.Hour)
	development_policySvc := service.NewDevelopmentPolicyService(st, clk)

	active, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef: "REF-ACTIVE", Title: "Active Reeval", RegisteredBy: "u1",
	})
	require.NoError(t, err)
	terminal, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef: "REF-TERMINAL", Title: "Terminal Reeval", RegisteredBy: "u1",
	})
	require.NoError(t, err)
	_, err = athleteSvc.StartProcessing(ctx, terminal.ID, "u1")
	require.NoError(t, err)
	_, err = athleteSvc.Complete(ctx, terminal.ID, "u1")
	require.NoError(t, err)

	_, err = development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name: "default-v2", LeadProgram: "v2-bureau", IsDefault: true,
		CreatedBy: "regulator", SupersedeVersion: 1,
	})
	require.NoError(t, err)

	require.NoError(t, w.RunOnce(ctx))

	loadedActive, err := st.GetAthlete(ctx, active.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, loadedActive.DevelopmentPolicyVersion)
	assert.Equal(t, "v2-bureau", loadedActive.LeadProgram)

	loadedTerm, err := st.GetAthlete(ctx, terminal.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusCompleted, loadedTerm.Status)
	assert.Equal(t, 1, loadedTerm.DevelopmentPolicyVersion, "terminal athlete must not be re-routed")
	assert.Equal(t, int64(1), w.Reevaluated())
}

func TestWorker_NoMatchingDevelopmentPolicySkipsAthlete(t *testing.T) {
	w, st, clk, ctx := setupWorkerTest(t)
	athleteSvc := service.NewAthleteService(st, dispatch.NewSelector(clk), clk, 72*time.Hour)
	development_policySvc := service.NewDevelopmentPolicyService(st, clk)

	athlete, err := athleteSvc.Register(ctx, service.RegisterAthleteRequest{
		ExternalRef: "REF-NOMATCH", Title: "No Match", Category: "category-y", RegisteredBy: "u1",
	})
	require.NoError(t, err)
	_, err = development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name: "cat-x-development_policy", LeadProgram: "cat-x-bureau", MatchCategory: "category-x",
		CreatedBy: "regulator", SupersedeVersion: 1,
	})
	require.NoError(t, err)

	require.NoError(t, w.RunOnce(ctx))

	loaded, err := st.GetAthlete(ctx, athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, loaded.DevelopmentPolicyVersion, "athlete with no matching development_policy keeps old routing")
	assert.Equal(t, "general-bureau", loaded.LeadProgram)
	assert.Equal(t, int64(0), w.Reevaluated())
	assert.GreaterOrEqual(t, w.Skipped(), int64(1))
}

func TestWorker_ErrorChainWrapping(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := repo.New(ctx, dir, clk, 1024*1024, true)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	w := New(clk, dispatch.NewSelector(clk), st, testWorkerCfg(), applog.New("error", "json"))
	err = w.RunOnce(ctx)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrDevelopmentPolicyReeval), "error should wrap ErrDevelopmentPolicyReeval")
}

func TestWorker_StartStopGraceful(t *testing.T) {
	w, _, _, _ := setupWorkerTest(t)
	w.newTicker = func(time.Duration) Ticker {
		return &fakeTicker{ch: make(chan time.Time, 1)}
	}
	require.NoError(t, w.Start(context.Background()))
	assert.True(t, w.Started())
	w.Stop()
	assert.False(t, w.Started())
}
