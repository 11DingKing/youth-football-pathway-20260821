package repo

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/google/uuid"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

func newTestStore(t *testing.T, dir string, clk clock.Clock) *Store {
	t.Helper()
	ctx := context.Background()
	st, err := New(ctx, dir, clk, 1024*1024, true)
	require.NoError(t, err)
	return st
}

func makeAthlete(id, ref string, now time.Time) *domain.Athlete {
	consent := now.Add(-24 * time.Hour)
	clearance := now.AddDate(1, 0, 0)
	return &domain.Athlete{
		ID:                    id,
		ExternalRef:           ref,
		Title:                 "Athlete " + id,
		Status:                domain.StatusPlaced,
		LeadProgram:           "test-dept",
		RegisteredAt:          now,
		RegisteredBy:          "user1",
		SchoolName:            "Test Sports School",
		BirthDate:             now.AddDate(-13, 0, 0),
		StudyStatus:           "enrolled",
		GuardianConsentAt:     &consent,
		MedicalClearanceUntil: &clearance,
		Deadline:              now.Add(72 * time.Hour),
		DataVersion:           domain.DataVersion,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
}

func saveAthleteWithPlacement(t *testing.T, ctx context.Context, st *Store, athlete *domain.Athlete) {
	t.Helper()
	now := athlete.RegisteredAt
	asg := &domain.Placement{
		ID:                       uuid.NewString(),
		AthleteID:                athlete.ID,
		LeadProgram:              athlete.LeadProgram,
		DevelopmentPolicyVersion: 1,
		PlacedAt:                 now,
		IsCurrent:                true,
		DataVersion:              domain.DataVersion,
	}
	audit := &domain.AuditEntry{
		ID:          uuid.NewString(),
		EntityID:    athlete.ID,
		EntityType:  "athlete",
		Action:      "register",
		Actor:       "user1",
		Timestamp:   now,
		DataVersion: domain.DataVersion,
	}
	err := st.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.SaveAthlete(ctx, athlete); err != nil {
			return err
		}
		if err := tx.SavePlacement(ctx, asg); err != nil {
			return err
		}
		return tx.SaveAudit(ctx, audit)
	})
	require.NoError(t, err)
}

func TestRepo_PersistAndRecoverRestart(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()
	now := clk.Now()

	st1 := newTestStore(t, dir, clk)
	athlete := makeAthlete("restart-1", "REF-RESTART-1", now)
	saveAthleteWithPlacement(t, ctx, st1, athlete)
	st1.Close()

	st2 := newTestStore(t, dir, clk)
	defer st2.Close()

	loaded, err := st2.GetAthlete(ctx, "restart-1")
	require.NoError(t, err)
	assert.Equal(t, "Athlete restart-1", loaded.Title)
	assert.Equal(t, domain.StatusPlaced, loaded.Status)

	asgs, err := st2.GetPlacements(ctx, "restart-1")
	require.NoError(t, err)
	require.Len(t, asgs, 1)
	assert.True(t, asgs[0].IsCurrent)
}

func TestRepo_TransactionCommitRollback(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	st := newTestStore(t, t.TempDir(), clk)
	defer st.Close()
	now := clk.Now()

	committed := makeAthlete("commit-1", "REF-COMMIT-1", now)
	err := st.WithTx(ctx, func(tx store.Tx) error {
		return tx.SaveAthlete(ctx, committed)
	})
	require.NoError(t, err)

	loaded, err := st.GetAthlete(ctx, "commit-1")
	require.NoError(t, err)
	assert.Equal(t, "Athlete commit-1", loaded.Title)

	rolledBack := makeAthlete("rollback-1", "REF-ROLLBACK-1", now)
	err = st.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.SaveAthlete(ctx, rolledBack); err != nil {
			return err
		}
		return fmt.Errorf("simulated failure for rollback test")
	})
	require.Error(t, err)

	_, err = st.GetAthlete(ctx, "rollback-1")
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRepo_ConcurrentRaceParallel(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	st := newTestStore(t, t.TempDir(), clk)
	defer st.Close()
	now := clk.Now()

	var wg sync.WaitGroup
	const n = 30
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			athlete := makeAthlete(fmt.Sprintf("race-%d", idx), fmt.Sprintf("REF-RACE-%d", idx), now)
			_ = st.WithTx(ctx, func(tx store.Tx) error {
				return tx.SaveAthlete(ctx, athlete)
			})
		}(i)
	}
	wg.Wait()

	for i := 0; i < n; i++ {
		athlete, err := st.GetAthlete(ctx, fmt.Sprintf("race-%d", i))
		require.NoError(t, err, "athlete %d should exist", i)
		assert.Equal(t, fmt.Sprintf("Athlete race-%d", i), athlete.Title)
	}

	_, count, _ := st.ListAthletes(ctx, domain.AthleteFilter{PageSize: 200})
	assert.Equal(t, n, count)
}

func TestRepo_RebuildIndexReplay(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()
	now := clk.Now()

	st1 := newTestStore(t, dir, clk)
	for i := 0; i < 5; i++ {
		athlete := makeAthlete(fmt.Sprintf("rebuild-%d", i), fmt.Sprintf("REF-REBUILD-%d", i), now)
		saveAthleteWithPlacement(t, ctx, st1, athlete)
	}
	st1.Close()

	st2 := newTestStore(t, dir, clk)
	defer st2.Close()

	report, err := st2.RebuildIndex(ctx)
	require.NoError(t, err)
	assert.Equal(t, 15, report.TotalRecords)

	for i := 0; i < 5; i++ {
		athlete, err := st2.GetAthlete(ctx, fmt.Sprintf("rebuild-%d", i))
		require.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("Athlete rebuild-%d", i), athlete.Title)
	}
}

func TestRepo_ShardCorruptionSkip(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()
	now := clk.Now()

	st := newTestStore(t, dir, clk)
	defer st.Close()

	athlete := makeAthlete("corrupt-1", "REF-CORRUPT-1", now)
	saveAthleteWithPlacement(t, ctx, st, athlete)

	files, err := st.scanner.ScanEntityType(ctx, "athletes")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	err = os.WriteFile(files[0].Path, []byte("{{{corrupted json}}}\n"), 0o644)
	require.NoError(t, err)

	report, err := st.RebuildIndex(ctx)
	require.NoError(t, err)
	assert.Greater(t, report.TotalShards, 0)

	_, err = st.GetAthlete(ctx, "corrupt-1")
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRepo_ReconcileReport(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()
	now := clk.Now()

	st := newTestStore(t, dir, clk)
	defer st.Close()

	athlete := makeAthlete("recon-1", "REF-RECON-1", now)
	saveAthleteWithPlacement(t, ctx, st, athlete)

	report, err := st.Reconcile(ctx)
	require.NoError(t, err)
	assert.Greater(t, report.ShardCount, 0)
	assert.Equal(t, 0, report.ChecksumMismatches)
}

func TestRepo_Diagnose(t *testing.T) {
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()
	now := clk.Now()

	st := newTestStore(t, dir, clk)
	defer st.Close()

	athlete := makeAthlete("diag-1", "REF-DIAG-1", now)
	saveAthleteWithPlacement(t, ctx, st, athlete)

	report, err := st.Diagnose(ctx)
	require.NoError(t, err)
	assert.True(t, report.DataDirWritable)
	assert.Equal(t, 1, report.AthleteCount)
	assert.True(t, report.Ready)
}
