package index

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
)

type scanner interface {
	Scan(dest ...interface{}) error
}

const athleteCols = `id, external_ref, title, description, guardian_name, guardian_contact,
	school_name, birth_date, preferred_position, study_status, guardian_consent_at, medical_clearance_until,
	materials, category, keywords, status, lead_program, co_programs, development_policy_version,
	registered_at, submitted_by, deadline, escalation_level, training_center_id,
	completed_at, cancelled_at, cancel_reason, shard_path, shard_offset, data_version,
	created_at, updated_at`

func scanAthlete(row scanner) (*domain.Athlete, error) {
	var (
		athlete          domain.Athlete
		matJSON          string
		kwJSON           string
		coJSON           string
		regAt            string
		deadline         string
		createdAt        string
		updatedAt        string
		completedAt      sql.NullString
		cancelledAt      sql.NullString
		birthDate        string
		guardianConsent  sql.NullString
		medicalClearance sql.NullString
	)
	err := row.Scan(
		&athlete.ID, &athlete.ExternalRef, &athlete.Title, &athlete.Description,
		&athlete.GuardianName, &athlete.GuardianContact,
		&athlete.SchoolName, &birthDate, &athlete.PreferredPosition, &athlete.StudyStatus, &guardianConsent, &medicalClearance,
		&matJSON, &athlete.Category, &kwJSON, &athlete.Status, &athlete.LeadProgram,
		&coJSON, &athlete.DevelopmentPolicyVersion, &regAt, &athlete.RegisteredBy,
		&deadline, &athlete.EscalationLevel, &athlete.TrainingCenterID,
		&completedAt, &cancelledAt, &athlete.CancelReason,
		&athlete.ShardPath, &athlete.ShardOffset, &athlete.DataVersion,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}
	athlete.Materials = decodeSlice(matJSON)
	athlete.Keywords = decodeSlice(kwJSON)
	athlete.CoPrograms = decodeSlice(coJSON)
	if athlete.RegisteredAt, err = parseTime(regAt); err != nil {
		return nil, err
	}
	if athlete.BirthDate, err = parseTime(birthDate); err != nil {
		return nil, err
	}
	if athlete.GuardianConsentAt, err = scanNullableTime(guardianConsent); err != nil {
		return nil, err
	}
	if athlete.MedicalClearanceUntil, err = scanNullableTime(medicalClearance); err != nil {
		return nil, err
	}
	if athlete.Deadline, err = parseTime(deadline); err != nil {
		return nil, err
	}
	if athlete.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	if athlete.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return nil, err
	}
	if athlete.CompletedAt, err = scanNullableTime(completedAt); err != nil {
		return nil, err
	}
	if athlete.CancelledAt, err = scanNullableTime(cancelledAt); err != nil {
		return nil, err
	}
	return &athlete, nil
}

const development_policyCols = `version, name, description, match_keywords, match_category, lead_program,
	co_programs, priority, is_default, effective_from, effective_to, status,
	created_at, created_by, shard_path, data_version`

func scanDevelopmentPolicy(row scanner) (*domain.DevelopmentPolicy, error) {
	var (
		development_policy domain.DevelopmentPolicy
		mkJSON             string
		coJSON             string
		effFrom            string
		effTo              sql.NullString
		createdAt          string
		isDefault          int
	)
	err := row.Scan(
		&development_policy.Version, &development_policy.Name, &development_policy.Description, &mkJSON,
		&development_policy.MatchCategory, &development_policy.LeadProgram, &coJSON, &development_policy.Priority,
		&isDefault, &effFrom, &effTo, &development_policy.Status, &createdAt,
		&development_policy.CreatedBy, &development_policy.ShardPath, &development_policy.DataVersion,
	)
	if err != nil {
		return nil, err
	}
	development_policy.MatchKeywords = decodeSlice(mkJSON)
	development_policy.CoPrograms = decodeSlice(coJSON)
	development_policy.IsDefault = isDefault != 0
	if development_policy.EffectiveFrom, err = parseTime(effFrom); err != nil {
		return nil, err
	}
	if effTo.Valid {
		if development_policy.EffectiveTo, err = parseTime(effTo.String); err != nil {
			return nil, err
		}
	}
	if development_policy.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	return &development_policy, nil
}

const asgnCols = `id, athlete_id, lead_program, co_programs, development_policy_version,
	placed_at, placed_by, is_current, shard_path, data_version`

func scanPlacement(row scanner) (*domain.Placement, error) {
	var (
		a         domain.Placement
		coJSON    string
		adjAt     string
		isCurrent int
	)
	err := row.Scan(
		&a.ID, &a.AthleteID, &a.LeadProgram, &coJSON, &a.DevelopmentPolicyVersion,
		&adjAt, &a.PlacedBy, &isCurrent, &a.ShardPath, &a.DataVersion,
	)
	if err != nil {
		return nil, err
	}
	a.CoPrograms = decodeSlice(coJSON)
	a.IsCurrent = isCurrent != 0
	if a.PlacedAt, err = parseTime(adjAt); err != nil {
		return nil, err
	}
	return &a, nil
}

const escCols = `id, athlete_id, from_level, to_level, old_lead_dept, new_lead_dept,
	escalated_at, reason, new_deadline, shard_path, data_version`

func scanEscalation(row scanner) (*domain.Escalation, error) {
	var (
		e     domain.Escalation
		escAt string
		newDL string
	)
	err := row.Scan(
		&e.ID, &e.AthleteID, &e.FromLevel, &e.ToLevel, &e.OldLeadDept,
		&e.NewLeadDept, &escAt, &e.Reason, &newDL, &e.ShardPath, &e.DataVersion,
	)
	if err != nil {
		return nil, err
	}
	if e.EscalatedAt, err = parseTime(escAt); err != nil {
		return nil, err
	}
	if e.NewDeadline, err = parseTime(newDL); err != nil {
		return nil, err
	}
	return &e, nil
}

const auditCols = `id, entity_id, entity_type, action, actor, timestamp, details,
	shard_path, data_version`

func scanAudit(row scanner) (*domain.AuditEntry, error) {
	var (
		a  domain.AuditEntry
		ts string
	)
	err := row.Scan(
		&a.ID, &a.EntityID, &a.EntityType, &a.Action, &a.Actor, &ts,
		&a.Details, &a.ShardPath, &a.DataVersion,
	)
	if err != nil {
		return nil, err
	}
	if a.Timestamp, err = parseTime(ts); err != nil {
		return nil, err
	}
	return &a, nil
}

const failCols = `id, entity_type, entity_id, task_type, last_error, attempts,
	first_failed_at, last_failed_at, status, resolved_at, next_retry_at,
	backoff_state, data_version`

func scanFailure(row scanner) (*domain.PermanentFailure, error) {
	var (
		f          domain.PermanentFailure
		firstAt    string
		lastAt     string
		resolvedAt sql.NullString
		nextRetry  sql.NullString
	)
	err := row.Scan(
		&f.ID, &f.EntityType, &f.EntityID, &f.TaskType, &f.LastError,
		&f.Attempts, &firstAt, &lastAt, &f.Status, &resolvedAt, &nextRetry,
		&f.BackoffState, &f.DataVersion,
	)
	if err != nil {
		return nil, err
	}
	if f.FirstFailedAt, err = parseTime(firstAt); err != nil {
		return nil, err
	}
	if f.LastFailedAt, err = parseTime(lastAt); err != nil {
		return nil, err
	}
	if f.ResolvedAt, err = scanNullableTime(resolvedAt); err != nil {
		return nil, err
	}
	if f.NextRetryAt, err = scanNullableTime(nextRetry); err != nil {
		return nil, err
	}
	return &f, nil
}

const batchCols = `id, training_center_id, batch_date, total_rows, success_count, failure_count,
	imported_at, shard_path, data_version`

func scanBatch(row scanner) (*domain.ImportBatch, error) {
	var (
		b     domain.ImportBatch
		bd    string
		impAt string
	)
	err := row.Scan(
		&b.ID, &b.TrainingCenterID, &bd, &b.TotalRows, &b.SuccessCount,
		&b.FailureCount, &impAt, &b.ShardPath, &b.DataVersion,
	)
	if err != nil {
		return nil, err
	}
	if b.BatchDate, err = parseTime(bd); err != nil {
		return nil, err
	}
	if b.ImportedAt, err = parseTime(impAt); err != nil {
		return nil, err
	}
	return &b, nil
}

func (i *Index) GetAthleteByID(ctx context.Context, id string) (*domain.Athlete, error) {
	row := i.db.QueryRowContext(ctx, "SELECT "+athleteCols+" FROM athletes WHERE id = ?", id)
	athlete, err := scanAthlete(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return athlete, nil
}

func (i *Index) GetAthleteByExternalRef(ctx context.Context, ref string) (*domain.Athlete, error) {
	row := i.db.QueryRowContext(ctx, "SELECT "+athleteCols+" FROM athletes WHERE external_ref = ?", ref)
	athlete, err := scanAthlete(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return athlete, nil
}

func (i *Index) ListAthletes(ctx context.Context, filter domain.AthleteFilter) ([]*domain.Athlete, int, error) {
	where := []string{"1=1"}
	args := []interface{}{}
	if filter.Status != "" {
		where = append(where, "status = ?")
		args = append(args, string(filter.Status))
	}
	if filter.LeadProgram != "" {
		where = append(where, "lead_program = ?")
		args = append(args, filter.LeadProgram)
	}
	if filter.TrainingCenterID != "" {
		where = append(where, "training_center_id = ?")
		args = append(args, filter.TrainingCenterID)
	}
	if filter.RegisteredBy != "" {
		where = append(where, "submitted_by = ?")
		args = append(args, filter.RegisteredBy)
	}
	if !filter.From.IsZero() {
		where = append(where, "registered_at >= ?")
		args = append(args, formatTime(filter.From))
	}
	if !filter.To.IsZero() {
		where = append(where, "registered_at <= ?")
		args = append(args, formatTime(filter.To))
	}
	if filter.OverdueOnly {
		where = append(where, "status NOT IN ('completed','cancelled')")
		where = append(where, "deadline < ?")
		args = append(args, formatTime(time.Now()))
	}
	whereClause := strings.Join(where, " AND ")

	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	err := i.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM athletes WHERE "+whereClause, countArgs...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count athletes: %w", err)
	}

	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	offset := filter.PageOffset
	if offset < 0 {
		offset = 0
	}

	query := "SELECT " + athleteCols + " FROM athletes WHERE " + whereClause +
		" ORDER BY registered_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)

	rows, err := i.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query athletes: %w", err)
	}
	defer rows.Close()

	var athletes []*domain.Athlete
	for rows.Next() {
		athlete, err := scanAthlete(rows)
		if err != nil {
			return nil, 0, err
		}
		athletes = append(athletes, athlete)
	}
	return athletes, total, rows.Err()
}

func (i *Index) FindOverdueAthletes(ctx context.Context, now time.Time, maxLevel int) ([]*domain.Athlete, error) {
	query := "SELECT " + athleteCols + " FROM athletes WHERE status NOT IN ('completed','cancelled') AND deadline < ? AND escalation_level < ? ORDER BY deadline ASC"
	rows, err := i.db.QueryContext(ctx, query, formatTime(now), maxLevel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var athletes []*domain.Athlete
	for rows.Next() {
		athlete, err := scanAthlete(rows)
		if err != nil {
			return nil, err
		}
		athletes = append(athletes, athlete)
	}
	return athletes, rows.Err()
}

func (i *Index) CountByStatus(ctx context.Context) (map[domain.AthleteStatus]int, error) {
	rows, err := i.db.QueryContext(ctx, "SELECT status, COUNT(*) FROM athletes GROUP BY status")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[domain.AthleteStatus]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		result[domain.AthleteStatus(status)] = count
	}
	return result, rows.Err()
}

func (i *Index) GetDevelopmentPolicyByVersion(ctx context.Context, version int) (*domain.DevelopmentPolicy, error) {
	row := i.db.QueryRowContext(ctx, "SELECT "+development_policyCols+" FROM development_policies WHERE version = ?", version)
	return scanDevelopmentPolicy(row)
}

func (i *Index) GetActiveDevelopmentPolicies(ctx context.Context, at time.Time) ([]*domain.DevelopmentPolicy, error) {
	atStr := formatTime(at)
	query := "SELECT " + development_policyCols + " FROM development_policies WHERE status = 'active' AND effective_from <= ? AND (effective_to IS NULL OR effective_to = '' OR effective_to > ?) ORDER BY priority DESC, version DESC"
	rows, err := i.db.QueryContext(ctx, query, atStr, atStr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var development_policies []*domain.DevelopmentPolicy
	for rows.Next() {
		development_policy, err := scanDevelopmentPolicy(rows)
		if err != nil {
			return nil, err
		}
		development_policies = append(development_policies, development_policy)
	}
	return development_policies, rows.Err()
}

func (i *Index) GetCurrentDevelopmentPolicyVersion(ctx context.Context) (int, error) {
	var version int
	err := i.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM development_policies").Scan(&version)
	return version, err
}

func (i *Index) ListDevelopmentPolicies(ctx context.Context) ([]*domain.DevelopmentPolicy, error) {
	rows, err := i.db.QueryContext(ctx, "SELECT "+development_policyCols+" FROM development_policies ORDER BY version DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var development_policies []*domain.DevelopmentPolicy
	for rows.Next() {
		development_policy, err := scanDevelopmentPolicy(rows)
		if err != nil {
			return nil, err
		}
		development_policies = append(development_policies, development_policy)
	}
	return development_policies, rows.Err()
}

func (i *Index) GetPlacementsByAthleteID(ctx context.Context, athleteID string) ([]*domain.Placement, error) {
	rows, err := i.db.QueryContext(ctx, "SELECT "+asgnCols+" FROM placements WHERE athlete_id = ? ORDER BY placed_at", athleteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*domain.Placement
	for rows.Next() {
		a, err := scanPlacement(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (i *Index) GetCurrentPlacement(ctx context.Context, athleteID string) (*domain.Placement, error) {
	row := i.db.QueryRowContext(ctx, "SELECT "+asgnCols+" FROM placements WHERE athlete_id = ? AND is_current = 1", athleteID)
	a, err := scanPlacement(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return a, nil
}

func (i *Index) GetEscalationsByAthleteID(ctx context.Context, athleteID string) ([]*domain.Escalation, error) {
	rows, err := i.db.QueryContext(ctx, "SELECT "+escCols+" FROM escalations WHERE athlete_id = ? ORDER BY escalated_at", athleteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*domain.Escalation
	for rows.Next() {
		e, err := scanEscalation(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func (i *Index) ListAudit(ctx context.Context, filter domain.AuditFilter) ([]*domain.AuditEntry, int, error) {
	where := []string{"1=1"}
	args := []interface{}{}
	if filter.EntityID != "" {
		where = append(where, "entity_id = ?")
		args = append(args, filter.EntityID)
	}
	if filter.EntityType != "" {
		where = append(where, "entity_type = ?")
		args = append(args, filter.EntityType)
	}
	if filter.Actor != "" {
		where = append(where, "actor = ?")
		args = append(args, filter.Actor)
	}
	if !filter.From.IsZero() {
		where = append(where, "timestamp >= ?")
		args = append(args, formatTime(filter.From))
	}
	if !filter.To.IsZero() {
		where = append(where, "timestamp <= ?")
		args = append(args, formatTime(filter.To))
	}
	whereClause := strings.Join(where, " AND ")

	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	if err := i.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit_entries WHERE "+whereClause, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	offset := filter.PageOffset
	if offset < 0 {
		offset = 0
	}
	query := "SELECT " + auditCols + " FROM audit_entries WHERE " + whereClause + " ORDER BY timestamp DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)
	rows, err := i.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var list []*domain.AuditEntry
	for rows.Next() {
		a, err := scanAudit(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, a)
	}
	return list, total, rows.Err()
}

func (i *Index) ListFailures(ctx context.Context) ([]*domain.PermanentFailure, error) {
	rows, err := i.db.QueryContext(ctx, "SELECT "+failCols+" FROM permanent_failures WHERE status = 'permanent_failure' ORDER BY last_failed_at")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*domain.PermanentFailure
	for rows.Next() {
		f, err := scanFailure(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	return list, rows.Err()
}

func (i *Index) GetFailureByID(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	row := i.db.QueryRowContext(ctx, "SELECT "+failCols+" FROM permanent_failures WHERE id = ?", id)
	f, err := scanFailure(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return f, nil
}

func (i *Index) ListBatches(ctx context.Context, filter domain.BatchFilter) ([]*domain.ImportBatch, int, error) {
	where := []string{"1=1"}
	args := []interface{}{}
	if filter.TrainingCenterID != "" {
		where = append(where, "training_center_id = ?")
		args = append(args, filter.TrainingCenterID)
	}
	if !filter.From.IsZero() {
		where = append(where, "batch_date >= ?")
		args = append(args, formatTime(filter.From))
	}
	if !filter.To.IsZero() {
		where = append(where, "batch_date <= ?")
		args = append(args, formatTime(filter.To))
	}
	whereClause := strings.Join(where, " AND ")

	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	if err := i.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM import_batches WHERE "+whereClause, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	offset := filter.PageOffset
	if offset < 0 {
		offset = 0
	}
	query := "SELECT " + batchCols + " FROM import_batches WHERE " + whereClause + " ORDER BY batch_date DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)
	rows, err := i.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var list []*domain.ImportBatch
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, b)
	}
	return list, total, rows.Err()
}
