package store

import (
	"context"
	"errors"
	"time"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

// ErrTxCheckpoint asks the repository to commit the current migration phase.
var ErrTxCheckpoint = errors.New("transaction checkpoint reached")

type Tx interface {
	SaveAthlete(ctx context.Context, athlete *domain.Athlete) error
	UpdateAthlete(ctx context.Context, athlete *domain.Athlete) error
	SavePlacement(ctx context.Context, a *domain.Placement) error
	MarkPlacementSuperseded(ctx context.Context, athleteID string) error
	SaveEscalation(ctx context.Context, e *domain.Escalation) error
	SaveAudit(ctx context.Context, e *domain.AuditEntry) error
	SaveFailure(ctx context.Context, f *domain.PermanentFailure) error
	UpdateFailure(ctx context.Context, f *domain.PermanentFailure) error
	SaveBatch(ctx context.Context, b *domain.ImportBatch) error
	SaveDevelopmentPolicy(ctx context.Context, r *domain.DevelopmentPolicy) error
	SupersedeDevelopmentPolicy(ctx context.Context, version int) error
	InsertTrainingCycle(ctx context.Context, training_cycle *domain.TrainingCycle) error
	UpdateTrainingCycle(ctx context.Context, training_cycle *domain.TrainingCycle, expectedVersion int) error
	InsertTrainingCenter(ctx context.Context, point *domain.TrainingCenter) error
	UpdateTrainingCenter(ctx context.Context, point *domain.TrainingCenter, expectedVersion int) error
	InsertCoach(ctx context.Context, coach *domain.Coach) error
	InsertAthleteEnrollment(ctx context.Context, intake *domain.AthleteEnrollment) error
	InsertAssessment(ctx context.Context, assessment *domain.Assessment) error
	UpdateAssessment(ctx context.Context, assessment *domain.Assessment, expectedVersion int) error
	InsertDevelopmentPlan(ctx context.Context, plan *domain.DevelopmentPlan) error
	UpdateDevelopmentPlan(ctx context.Context, plan *domain.DevelopmentPlan, expectedVersion int) error
	InsertPromotion(ctx context.Context, outcome *domain.PromotionDecision) error
	UpdatePromotion(ctx context.Context, outcome *domain.PromotionDecision, expectedVersion int) error
	InsertGuardianNotice(ctx context.Context, receipt *domain.GuardianNotice) error
	UpdateGuardianNotice(ctx context.Context, receipt *domain.GuardianNotice, expectedVersion int) error
	InsertOutbox(ctx context.Context, event *domain.OutboxEvent) error
	UpdateOutbox(ctx context.Context, event *domain.OutboxEvent, expectedVersion int) error
}

type Store interface {
	WithTx(ctx context.Context, fn func(Tx) error) error

	GetAthlete(ctx context.Context, id string) (*domain.Athlete, error)
	GetAthleteByExternalRef(ctx context.Context, ref string) (*domain.Athlete, error)
	ListAthletes(ctx context.Context, filter domain.AthleteFilter) ([]*domain.Athlete, int, error)
	FindOverdueAthletes(ctx context.Context, now time.Time, maxLevel int) ([]*domain.Athlete, error)
	CountByStatus(ctx context.Context) (map[domain.AthleteStatus]int, error)

	GetDevelopmentPolicy(ctx context.Context, version int) (*domain.DevelopmentPolicy, error)
	GetActiveDevelopmentPolicies(ctx context.Context, at time.Time) ([]*domain.DevelopmentPolicy, error)
	GetCurrentDevelopmentPolicyVersion(ctx context.Context) (int, error)
	ListDevelopmentPolicies(ctx context.Context) ([]*domain.DevelopmentPolicy, error)

	GetPlacements(ctx context.Context, athleteID string) ([]*domain.Placement, error)
	GetCurrentPlacement(ctx context.Context, athleteID string) (*domain.Placement, error)

	GetEscalations(ctx context.Context, athleteID string) ([]*domain.Escalation, error)

	ListAudit(ctx context.Context, filter domain.AuditFilter) ([]*domain.AuditEntry, int, error)

	ListFailures(ctx context.Context) ([]*domain.PermanentFailure, error)
	GetFailure(ctx context.Context, id string) (*domain.PermanentFailure, error)

	ListBatches(ctx context.Context, filter domain.BatchFilter) ([]*domain.ImportBatch, int, error)
	GetTrainingCycle(ctx context.Context, id string) (*domain.TrainingCycle, error)
	GetTrainingCycleByCode(ctx context.Context, code string) (*domain.TrainingCycle, error)
	ListTrainingCycles(ctx context.Context, status domain.TrainingCycleStatus, limit, offset int) ([]*domain.TrainingCycle, int, error)
	GetTrainingCenter(ctx context.Context, id string) (*domain.TrainingCenter, error)
	ListTrainingCenters(ctx context.Context, training_cycleID string, status domain.TrainingCenterStatus) ([]*domain.TrainingCenter, error)
	CountActiveTrainingCenters(ctx context.Context, training_cycleID string) (int, error)
	GetCoach(ctx context.Context, id string) (*domain.Coach, error)
	ListCoaches(ctx context.Context, training_cycleID string, activeOnly bool) ([]*domain.Coach, error)
	CountPendingAssessments(ctx context.Context, coachID string) (int, error)
	GetAthleteEnrollment(ctx context.Context, athleteID string) (*domain.AthleteEnrollment, error)
	GetAthleteEnrollmentByKey(ctx context.Context, training_cycleID, key string) (*domain.AthleteEnrollment, error)
	CountCenterEnrollments(ctx context.Context, centerID string, from, to time.Time) (int, error)
	GetAssessment(ctx context.Context, id string) (*domain.Assessment, error)
	ListAssessmentsByAthlete(ctx context.Context, athleteID string) ([]*domain.Assessment, error)
	GetDevelopmentPlan(ctx context.Context, id string) (*domain.DevelopmentPlan, error)
	GetDevelopmentPlanByKey(ctx context.Context, athleteID, key string) (*domain.DevelopmentPlan, error)
	ListDevelopmentPlansByAthlete(ctx context.Context, athleteID string) ([]*domain.DevelopmentPlan, error)
	GetPromotionByAthlete(ctx context.Context, athleteID string) (*domain.PromotionDecision, error)
	GetGuardianNotice(ctx context.Context, id string) (*domain.GuardianNotice, error)
	GetGuardianNoticeByIdentity(ctx context.Context, athleteID, guardianHash, channel string) (*domain.GuardianNotice, error)
	ListReadyGuardianNotice(ctx context.Context, now time.Time, limit int) ([]*domain.GuardianNotice, error)
	GetOutbox(ctx context.Context, id string) (*domain.OutboxEvent, error)
	ListReadyOutbox(ctx context.Context, now time.Time, limit int) ([]*domain.OutboxEvent, error)

	RebuildIndex(ctx context.Context) (RebuildReport, error)
	Reconcile(ctx context.Context) (ReconcileReport, error)
	Diagnose(ctx context.Context) (DiagnoseReport, error)

	Ping(ctx context.Context) error
	Close() error
}

type RebuildReport struct {
	TotalShards     int
	IndexedShards   int
	SkippedShards   int
	CorruptedShards []CorruptedShard
	TotalRecords    int
}

type CorruptedShard struct {
	Path   string
	Reason string
}

type ReconcileReport struct {
	ShardCount         int
	IndexCount         int
	OrphanedInShard    int
	MissingInShard     int
	ChecksumMismatches int
	Details            []string
}

type DiagnoseReport struct {
	DataDirWritable        bool
	ShardManifest          []ShardManifestEntry
	AthleteCount           int
	DevelopmentPolicyCount int
	OverdueCount           int
	CorruptedShards        int
	SchemaVersion          int
	Ready                  bool
	Issues                 []string
}

type ShardManifestEntry struct {
	ShardID     string
	EntityType  string
	ShardPath   string
	RecordCount int
	Status      string
	Checksum    string
}
