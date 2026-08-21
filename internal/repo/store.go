package repo

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/index"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/shard"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/store"
)

type Store struct {
	writer  *shard.Writer
	reader  *shard.Reader
	scanner *shard.Scanner
	index   *index.Index
	clock   domain.Clock
	dataDir string
}

func New(ctx context.Context, dataDir string, clock domain.Clock, maxShardSize int64, syncOnWrite bool) (*Store, error) {
	writer := shard.NewWriter(dataDir, clock, maxShardSize, syncOnWrite)
	if err := writer.EnsureDirs(); err != nil {
		return nil, fmt.Errorf("ensure shard dirs: %w", err)
	}
	dbPath := filepath.Join(dataDir, "index.db")
	idx, err := index.Open(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("open index: %w", err)
	}
	return &Store{
		writer:  writer,
		reader:  shard.NewReader(),
		scanner: shard.NewScanner(dataDir),
		index:   idx,
		clock:   clock,
		dataDir: dataDir,
	}, nil
}

func (s *Store) WithTx(ctx context.Context, fn func(store.Tx) error) (err error) {
	idxTx, txErr := s.index.BeginTx(ctx)
	if txErr != nil {
		return fmt.Errorf("begin index tx: %w", txErr)
	}
	tx := &storeTx{tx: idxTx, writer: s.writer, clock: s.clock}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return nil
}

func (s *Store) Close() error { return s.index.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.index.Ping(ctx) }

func (s *Store) GetAthlete(ctx context.Context, id string) (*domain.Athlete, error) {
	return s.index.GetAthleteByID(ctx, id)
}

func (s *Store) GetAthleteByExternalRef(ctx context.Context, ref string) (*domain.Athlete, error) {
	return s.index.GetAthleteByExternalRef(ctx, ref)
}

func (s *Store) ListAthletes(ctx context.Context, filter domain.AthleteFilter) ([]*domain.Athlete, int, error) {
	return s.index.ListAthletes(ctx, filter)
}

func (s *Store) FindOverdueAthletes(ctx context.Context, now time.Time, maxLevel int) ([]*domain.Athlete, error) {
	return s.index.FindOverdueAthletes(ctx, now, maxLevel)
}

func (s *Store) CountByStatus(ctx context.Context) (map[domain.AthleteStatus]int, error) {
	return s.index.CountByStatus(ctx)
}

func (s *Store) GetDevelopmentPolicy(ctx context.Context, version int) (*domain.DevelopmentPolicy, error) {
	return s.index.GetDevelopmentPolicyByVersion(ctx, version)
}

func (s *Store) GetActiveDevelopmentPolicies(ctx context.Context, at time.Time) ([]*domain.DevelopmentPolicy, error) {
	return s.index.GetActiveDevelopmentPolicies(ctx, at)
}

func (s *Store) ListDevelopmentPolicies(ctx context.Context) ([]*domain.DevelopmentPolicy, error) {
	return s.index.ListDevelopmentPolicies(ctx)
}

func (s *Store) GetCurrentDevelopmentPolicyVersion(ctx context.Context) (int, error) {
	return s.index.GetCurrentDevelopmentPolicyVersion(ctx)
}

func (s *Store) GetPlacements(ctx context.Context, athleteID string) ([]*domain.Placement, error) {
	return s.index.GetPlacementsByAthleteID(ctx, athleteID)
}

func (s *Store) GetCurrentPlacement(ctx context.Context, athleteID string) (*domain.Placement, error) {
	return s.index.GetCurrentPlacement(ctx, athleteID)
}

func (s *Store) GetEscalations(ctx context.Context, athleteID string) ([]*domain.Escalation, error) {
	return s.index.GetEscalationsByAthleteID(ctx, athleteID)
}

func (s *Store) ListAudit(ctx context.Context, filter domain.AuditFilter) ([]*domain.AuditEntry, int, error) {
	return s.index.ListAudit(ctx, filter)
}

func (s *Store) ListFailures(ctx context.Context) ([]*domain.PermanentFailure, error) {
	return s.index.ListFailures(ctx)
}

func (s *Store) GetFailure(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	return s.index.GetFailureByID(ctx, id)
}

func (s *Store) ListBatches(ctx context.Context, filter domain.BatchFilter) ([]*domain.ImportBatch, int, error) {
	return s.index.ListBatches(ctx, filter)
}

type storeTx struct {
	tx        *index.Tx
	writer    *shard.Writer
	clock     domain.Clock
	committed bool
}

func (t *storeTx) Commit() error {
	if t.committed {
		return nil
	}
	if err := t.tx.Commit(); err != nil {
		return err
	}
	t.committed = true
	return nil
}

func (t *storeTx) Rollback() error { return t.tx.Rollback() }

func (t *storeTx) SaveAthlete(ctx context.Context, athlete *domain.Athlete) error {
	data, err := json.Marshal(athlete)
	if err != nil {
		return fmt.Errorf("marshal athlete: %w", err)
	}
	loc, err := t.writer.Append(ctx, "athletes", athlete.RegisteredAt, data)
	if err != nil {
		return fmt.Errorf("write athlete shard: %w", err)
	}
	athlete.ShardPath = loc.Path
	athlete.ShardOffset = loc.Offset
	if err := t.tx.InsertAthlete(ctx, athlete); err != nil {
		return err
	}
	return t.Commit()
}

func (t *storeTx) UpdateAthlete(ctx context.Context, athlete *domain.Athlete) error {
	data, err := json.Marshal(athlete)
	if err != nil {
		return fmt.Errorf("marshal athlete: %w", err)
	}
	loc, err := t.writer.Append(ctx, "athletes", t.clock.Now(), data)
	if err != nil {
		return fmt.Errorf("write athlete update shard: %w", err)
	}
	athlete.ShardPath = loc.Path
	athlete.ShardOffset = loc.Offset
	return t.tx.UpdateAthlete(ctx, athlete)
}

func (t *storeTx) SavePlacement(ctx context.Context, a *domain.Placement) error {
	data, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("marshal placement: %w", err)
	}
	loc, err := t.writer.Append(ctx, "placements", a.PlacedAt, data)
	if err != nil {
		return fmt.Errorf("write placement shard: %w", err)
	}
	a.ShardPath = loc.Path
	return t.tx.InsertPlacement(ctx, a)
}

func (t *storeTx) MarkPlacementSuperseded(ctx context.Context, athleteID string) error {
	return t.tx.MarkPlacementSuperseded(ctx, athleteID)
}

func (t *storeTx) SaveEscalation(ctx context.Context, e *domain.Escalation) error {
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("marshal escalation: %w", err)
	}
	loc, err := t.writer.Append(ctx, "escalations", e.EscalatedAt, data)
	if err != nil {
		return fmt.Errorf("write escalation shard: %w", err)
	}
	e.ShardPath = loc.Path
	return t.tx.InsertEscalation(ctx, e)
}

func (t *storeTx) SaveAudit(ctx context.Context, a *domain.AuditEntry) error {
	data, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("marshal audit: %w", err)
	}
	loc, err := t.writer.Append(ctx, "audit", a.Timestamp, data)
	if err != nil {
		return fmt.Errorf("write audit shard: %w", err)
	}
	a.ShardPath = loc.Path
	return t.tx.InsertAudit(ctx, a)
}

func (t *storeTx) SaveFailure(ctx context.Context, f *domain.PermanentFailure) error {
	data, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("marshal failure: %w", err)
	}
	_, err = t.writer.Append(ctx, "failures", f.FirstFailedAt, data)
	if err != nil {
		return fmt.Errorf("write failure shard: %w", err)
	}
	return t.tx.InsertFailure(ctx, f)
}

func (t *storeTx) UpdateFailure(ctx context.Context, f *domain.PermanentFailure) error {
	data, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("marshal failure: %w", err)
	}
	_, err = t.writer.Append(ctx, "failures", t.clock.Now(), data)
	if err != nil {
		return fmt.Errorf("write failure update shard: %w", err)
	}
	return t.tx.UpdateFailure(ctx, f)
}

func (t *storeTx) SaveBatch(ctx context.Context, b *domain.ImportBatch) error {
	data, err := json.Marshal(b)
	if err != nil {
		return fmt.Errorf("marshal batch: %w", err)
	}
	loc, err := t.writer.Append(ctx, "batches", b.ImportedAt, data)
	if err != nil {
		return fmt.Errorf("write batch shard: %w", err)
	}
	b.ShardPath = loc.Path
	return t.tx.InsertBatch(ctx, b)
}

func (t *storeTx) SaveDevelopmentPolicy(ctx context.Context, r *domain.DevelopmentPolicy) error {
	data, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("marshal development_policy: %w", err)
	}
	loc, err := t.writer.Append(ctx, "development_policies", r.CreatedAt, data)
	if err != nil {
		return fmt.Errorf("write development_policy shard: %w", err)
	}
	r.ShardPath = loc.Path
	return t.tx.InsertDevelopmentPolicy(ctx, r)
}

func (t *storeTx) SupersedeDevelopmentPolicy(ctx context.Context, version int) error {
	return t.tx.SupersedeDevelopmentPolicy(ctx, version)
}
