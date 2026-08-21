CREATE TABLE IF NOT EXISTS training_cycles (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    theme TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('draft','open','assessment','closed')),
    opens_at TEXT NOT NULL,
    closes_at TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_training_cycle_status_window ON training_cycles(status, opens_at, closes_at);

CREATE TABLE IF NOT EXISTS training_centers (
    id TEXT PRIMARY KEY,
    training_cycle_id TEXT NOT NULL REFERENCES training_cycles(id) ON DELETE RESTRICT,
    district TEXT NOT NULL,
    name TEXT NOT NULL,
    address TEXT NOT NULL,
    topic TEXT NOT NULL,
    daily_quota INTEGER NOT NULL CHECK(daily_quota > 0),
    status TEXT NOT NULL CHECK(status IN ('preparing','active','paused','retired')),
    version INTEGER NOT NULL DEFAULT 1,
    activated_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(training_cycle_id, district, name)
);

CREATE INDEX IF NOT EXISTS idx_center_cycle_status ON training_centers(training_cycle_id, status);
CREATE INDEX IF NOT EXISTS idx_center_district ON training_centers(district, status);

CREATE TABLE IF NOT EXISTS invited_coaches (
    id TEXT PRIMARY KEY,
    training_cycle_id TEXT NOT NULL REFERENCES training_cycles(id) ON DELETE RESTRICT,
    user_id TEXT NOT NULL,
    display_name TEXT NOT NULL,
    expertise TEXT NOT NULL DEFAULT '[]',
    districts TEXT NOT NULL DEFAULT '[]',
    assessment_quota INTEGER NOT NULL CHECK(assessment_quota > 0),
    active INTEGER NOT NULL DEFAULT 1,
    version INTEGER NOT NULL DEFAULT 1,
    enrolled_at TEXT NOT NULL,
    deactivated_at TEXT,
    UNIQUE(training_cycle_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_coach_training_cycle_active ON invited_coaches(training_cycle_id, active);

CREATE TABLE IF NOT EXISTS athlete_enrollments (
    id TEXT PRIMARY KEY,
    athlete_id TEXT NOT NULL UNIQUE REFERENCES athletes(id) ON DELETE RESTRICT,
    training_cycle_id TEXT NOT NULL REFERENCES training_cycles(id) ON DELETE RESTRICT,
    training_center_id TEXT NOT NULL REFERENCES training_centers(id) ON DELETE RESTRICT,
    idempotency_key TEXT NOT NULL,
    source TEXT NOT NULL CHECK(source IN ('online','offline','coach')),
    accepted_at TEXT NOT NULL,
    UNIQUE(training_cycle_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_enrollment_center_day ON athlete_enrollments(training_center_id, accepted_at);
CREATE INDEX IF NOT EXISTS idx_intake_training_cycle_time ON athlete_enrollments(training_cycle_id, accepted_at);

CREATE TRIGGER IF NOT EXISTS trg_enrollment_daily_capacity
BEFORE INSERT ON athlete_enrollments
BEGIN
    SELECT CASE WHEN (
        SELECT COUNT(*) FROM athlete_enrollments
        WHERE training_center_id = NEW.training_center_id
          AND date(accepted_at) = date(NEW.accepted_at)
    ) >= (
        SELECT daily_quota FROM training_centers WHERE id = NEW.training_center_id
    ) THEN RAISE(ABORT, 'training center daily quota reached') END;
END;

CREATE TABLE IF NOT EXISTS coach_assessments (
    id TEXT PRIMARY KEY,
    athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE RESTRICT,
    coach_id TEXT NOT NULL REFERENCES invited_coaches(id) ON DELETE RESTRICT,
    panel_key TEXT NOT NULL,
    verdict TEXT NOT NULL CHECK(verdict IN ('pending','accepted','revise','rejected')),
    notes TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    assigned_at TEXT NOT NULL,
    assessed_at TEXT,
    UNIQUE(athlete_id, coach_id),
    UNIQUE(panel_key, coach_id)
);

CREATE INDEX IF NOT EXISTS idx_assessment_athlete_verdict ON coach_assessments(athlete_id, verdict);
CREATE INDEX IF NOT EXISTS idx_assessment_coach_pending ON coach_assessments(coach_id, verdict);

CREATE TRIGGER IF NOT EXISTS trg_coach_assessment_quota
BEFORE INSERT ON coach_assessments
BEGIN
    SELECT CASE WHEN (
        SELECT COUNT(*) FROM coach_assessments
        WHERE coach_id = NEW.coach_id AND verdict = 'pending'
    ) >= (
        SELECT assessment_quota FROM invited_coaches WHERE id = NEW.coach_id AND active = 1
    ) THEN RAISE(ABORT, 'coach pending assessment quota reached') END;
END;

CREATE TABLE IF NOT EXISTS development_plans (
    id TEXT PRIMARY KEY,
    athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE RESTRICT,
    assessment_id TEXT NOT NULL REFERENCES coach_assessments(id) ON DELETE RESTRICT,
    program TEXT NOT NULL,
    commitment TEXT NOT NULL,
    study_hours_weekly INTEGER NOT NULL CHECK(study_hours_weekly >= 10),
    training_minutes_weekly INTEGER NOT NULL CHECK(training_minutes_weekly BETWEEN 1 AND 600),
    match_minutes_weekly_cap INTEGER NOT NULL CHECK(match_minutes_weekly_cap BETWEEN 1 AND 180),
    status TEXT NOT NULL CHECK(status IN ('proposed','accepted','implementing','completed','cancelled')),
    idempotency_key TEXT NOT NULL,
    due_at TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(athlete_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_plan_program_status ON development_plans(program, status, due_at);
CREATE INDEX IF NOT EXISTS idx_plan_athlete_status ON development_plans(athlete_id, status);

CREATE TABLE IF NOT EXISTS promotion_decisions (
    id TEXT PRIMARY KEY,
    athlete_id TEXT NOT NULL UNIQUE REFERENCES athletes(id) ON DELETE RESTRICT,
    plan_id TEXT NOT NULL REFERENCES development_plans(id) ON DELETE RESTRICT,
    status TEXT NOT NULL CHECK(status IN ('proposed','verified','published','rejected')),
    benefit_scope TEXT NOT NULL,
    evidence_ref TEXT NOT NULL,
    coach TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    verified_at TEXT,
    published_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_promotion_status ON promotion_decisions(status, created_at);

CREATE TABLE IF NOT EXISTS guardian_notices (
    id TEXT PRIMARY KEY,
    athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE RESTRICT,
    guardian_hash TEXT NOT NULL,
    channel TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('queued','delivering','delivered','acknowledged','permanent_failed')),
    attempt INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TEXT NOT NULL,
    lease_until TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(athlete_id, guardian_hash, channel)
);

CREATE INDEX IF NOT EXISTS idx_guardian_notice_ready ON guardian_notices(status, next_attempt_at, lease_until);

CREATE TABLE IF NOT EXISTS outbox_events (
    id TEXT PRIMARY KEY,
    aggregate_id TEXT NOT NULL,
    topic TEXT NOT NULL,
    payload TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('pending','processing','published','failed')),
    attempt INTEGER NOT NULL DEFAULT 0,
    version INTEGER NOT NULL DEFAULT 1,
    available_at TEXT NOT NULL,
    lease_until TEXT,
    idempotency_key TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_outbox_ready ON outbox_events(status, available_at, lease_until);
