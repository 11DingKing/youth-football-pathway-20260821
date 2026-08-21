package worker

import (
	"context"
	"errors"
	"fmt"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/auditlog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

// ErrDevelopmentPolicyReeval is a sentinel wrapped into every worker-originated error so
// callers can detect them with errors.Is(err, worker.ErrDevelopmentPolicyReeval).
var ErrDevelopmentPolicyReeval = errors.New("development_policy re-evaluation failure")

// reevaluableStatuses are the athlete states that may be re-routed when a newer
// development_policy becomes active. Athletes already in_progress or beyond are left alone so
// in-flight work is never disrupted.
var reevaluableStatuses = []domain.AthleteStatus{
	domain.StatusRegistered,
	domain.StatusPlaced,
}

const sweepPageSize = 200

// sweep reads the current development_policy version, collects athletes still routed under an
// older version, and re-places each one under the active development_policies.
func (w *ReevalWorker) sweep(ctx context.Context) error {
	current, err := w.store.GetCurrentDevelopmentPolicyVersion(ctx)
	if err != nil {
		return fmt.Errorf("get current development_policy version: %w: %w", err, ErrDevelopmentPolicyReeval)
	}
	if current == 0 {
		return nil
	}

	development_policies, err := w.store.GetActiveDevelopmentPolicies(ctx, w.clock.Now())
	if err != nil {
		return fmt.Errorf("get active development_policies: %w: %w", err, ErrDevelopmentPolicyReeval)
	}

	if len(w.retrySnapshots) == 0 {
		w.retrySnapshots, err = w.collectStaleAthletes(ctx, current)
		if err != nil {
			return fmt.Errorf("collect stale athletes: %w: %w", err, ErrDevelopmentPolicyReeval)
		}
	}
	if len(w.retrySnapshots) == 0 {
		return nil
	}

	for _, cached := range w.retrySnapshots {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("sweep canceled: %w: %w", err, ErrDevelopmentPolicyReeval)
		}
		snapshot := *cached
		if err := w.reevaluateSnapshot(ctx, &snapshot, development_policies, current); err != nil {
			w.failed.Add(1)
			w.logger.Error().Err(err).Str("athlete_id", cached.ID).Msg("re-evaluate athlete failed")
		}
	}
	return nil
}

// collectStaleAthletes pages through re-evaluable athletes and keeps those whose
// development_policy version is older than the current one.
func (w *ReevalWorker) collectStaleAthletes(ctx context.Context, currentVersion int) ([]*domain.Athlete, error) {
	var stale []*domain.Athlete
	for _, status := range reevaluableStatuses {
		offset := 0
		for {
			athletes, _, err := w.store.ListAthletes(ctx, domain.AthleteFilter{
				Status:     status,
				PageSize:   sweepPageSize,
				PageOffset: offset,
			})
			if err != nil {
				return nil, fmt.Errorf("list %s athletes offset %d: %w", status, offset, err)
			}
			for _, it := range athletes {
				if it.DevelopmentPolicyVersion < currentVersion {
					stale = append(stale, it)
				}
			}
			if len(athletes) < sweepPageSize {
				break
			}
			offset += sweepPageSize
		}
	}
	return stale, nil
}

// reevaluateAthlete re-routes a single athlete under the active development_policies inside one
// transaction. It is idempotent: if the athlete has already been moved to the
// current version (by a prior cycle or another path) it is a no-op.
func (w *ReevalWorker) reevaluateAthlete(ctx context.Context, athlete *domain.Athlete, development_policies []*domain.DevelopmentPolicy, currentVersion int) error {
	fresh, err := w.store.GetAthlete(ctx, athlete.ID)
	if err != nil {
		return fmt.Errorf("reload athlete %s: %w", athlete.ID, err)
	}
	return w.applyReevaluation(ctx, fresh, development_policies, currentVersion)
}

func (w *ReevalWorker) reevaluateSnapshot(ctx context.Context, athlete *domain.Athlete, development_policies []*domain.DevelopmentPolicy, currentVersion int) error {
	return w.applyReevaluation(ctx, athlete, development_policies, currentVersion)
}

func (w *ReevalWorker) applyReevaluation(ctx context.Context, fresh *domain.Athlete, development_policies []*domain.DevelopmentPolicy, currentVersion int) error {
	if fresh.DevelopmentPolicyVersion >= currentVersion {
		w.skipped.Add(1)
		return nil
	}
	if fresh.Status.IsTerminal() {
		w.skipped.Add(1)
		return nil
	}
	if !isReevaluable(fresh.Status) {
		w.skipped.Add(1)
		return nil
	}

	placement, err := w.selector.Place(ctx, fresh, development_policies)
	if err != nil {
		if errors.Is(err, domain.ErrNoMatchingDevelopmentPolicy) {
			w.skipped.Add(1)
			w.logger.Warn().
				Str("athlete_id", fresh.ID).
				Msg("no matching development_policy during re-eval; keeping current routing")
			return nil
		}
		return fmt.Errorf("place athlete %s: %w", fresh.ID, err)
	}

	now := w.clock.Now()
	if fresh.Status == domain.StatusRegistered {
		if err := fresh.TransitionTo(domain.StatusPlaced); err != nil {
			return fmt.Errorf("transition athlete %s: %w", fresh.ID, err)
		}
	}
	oldVersion := fresh.DevelopmentPolicyVersion
	fresh.LeadProgram = placement.LeadProgram
	fresh.CoPrograms = placement.CoPrograms
	fresh.DevelopmentPolicyVersion = placement.DevelopmentPolicyVersion
	fresh.UpdatedAt = now

	err = w.store.WithTx(ctx, func(tx store.Tx) error {
		if err := tx.MarkPlacementSuperseded(ctx, fresh.ID); err != nil {
			return fmt.Errorf("supersede old placement: %w", err)
		}
		if err := tx.SavePlacement(ctx, placement); err != nil {
			return fmt.Errorf("save new placement: %w", err)
		}
		if err := tx.UpdateAthlete(ctx, fresh); err != nil {
			return fmt.Errorf("update athlete: %w", err)
		}
		audit := auditlog.NewEntry(
			fresh.ID, "athlete", auditlog.ActionDevelopmentPolicyReevaluated, "system", now,
			fmt.Sprintf("development_policy v%d->v%d lead %s", oldVersion, placement.DevelopmentPolicyVersion, placement.LeadProgram))
		return tx.SaveAudit(ctx, audit)
	})
	if err != nil {
		return fmt.Errorf("reeval tx for %s: %w", fresh.ID, err)
	}
	w.reevaled.Add(1)
	return nil
}

func isReevaluable(s domain.AthleteStatus) bool {
	for _, r := range reevaluableStatuses {
		if s == r {
			return true
		}
	}
	return false
}
