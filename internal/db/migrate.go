package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrSchemaVersionTooNew is returned when the SQLite database has a higher
// PRAGMA user_version than this binary supports.
var ErrSchemaVersionTooNew = errors.New("database schema version is newer than supported")

// Migration represents a single sequential SQLite schema migration step.
type Migration struct {
	Version int
	Name    string
	SQL     string
	Fn      func(ctx context.Context, tx *sql.Tx) error
}

// AppliedMigration records a migration version persisted in schema_migrations.
type AppliedMigration struct {
	Version   int       `json:"version"`
	Name      string    `json:"name"`
	AppliedAt time.Time `json:"applied_at"`
}

const createSchemaMigrationsTableSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
`

// defaultMigrations defines the ordered sequence of SQLite schema migrations.
// Future schema changes MUST be appended with strictly sequential Version numbers.
// @relation(SPEC-001)
// @relation(SPEC-002)
const createAssuranceSnapshotsTableSQL = `
CREATE TABLE IF NOT EXISTS assurance_snapshots (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    commit_sha        TEXT NOT NULL DEFAULT '',
    source            TEXT NOT NULL DEFAULT 'live_verify',
    assurance_score   REAL NOT NULL DEFAULT 0,
    ears_valid_specs  INTEGER NOT NULL DEFAULT 0,
    total_specs       INTEGER NOT NULL DEFAULT 0,
    impl_covered      INTEGER NOT NULL DEFAULT 0,
    test_covered      INTEGER NOT NULL DEFAULT 0,
    live_tests_total  INTEGER NOT NULL DEFAULT 0,
    live_tests_passed INTEGER NOT NULL DEFAULT 0,
    live_tests_failed INTEGER NOT NULL DEFAULT 0,
    recorded_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_assurance_snapshots_recorded ON assurance_snapshots(recorded_at DESC, id DESC);
`

const createDiscoveryInsightsTablesSQL = `
-- 市場・顧客分析（ディスカバリーインサイト・生の現場の声 & AI 市場シグナル）
CREATE TABLE IF NOT EXISTS discovery_insights (
    id              TEXT PRIMARY KEY,
    key             TEXT NOT NULL UNIQUE,
    title           TEXT NOT NULL,
    source_type     TEXT NOT NULL CHECK (source_type IN ('manual_voice', 'auto_market_signal')),
    insight_kind    TEXT NOT NULL DEFAULT 'pain_point' CHECK (insight_kind IN ('pain_point', 'opportunity', 'competitor', 'market_trend', 'customer_voice')),
    target_persona  TEXT NOT NULL,
    evidence_source TEXT NOT NULL,
    competitor_name TEXT NOT NULL DEFAULT '',
    severity        INTEGER NOT NULL DEFAULT 3 CHECK (severity BETWEEN 1 AND 5),
    summary_md      TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'addressed', 'archived')),
    created_by      TEXT NOT NULL DEFAULT 'user',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_discovery_insights_source ON discovery_insights(source_type, status);
CREATE INDEX IF NOT EXISTS idx_discovery_insights_severity ON discovery_insights(severity, status);

-- インサイトと STORY の根拠トレースリンク
CREATE TABLE IF NOT EXISTS discovery_story_links (
    insight_id TEXT NOT NULL REFERENCES discovery_insights(id) ON DELETE CASCADE,
    story_id   TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    created_by TEXT NOT NULL DEFAULT 'user',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (insight_id, story_id)
);

CREATE INDEX IF NOT EXISTS idx_discovery_story_links_story ON discovery_story_links(story_id);
`

const createStrategyThemesTablesSQL = `
-- プロダクト戦略テーマ & 成功指標 KPI (Issue #46)
CREATE TABLE IF NOT EXISTS strategy_themes (
    id             TEXT PRIMARY KEY,
    key            TEXT NOT NULL UNIQUE,
    title          TEXT NOT NULL,
    objective      TEXT NOT NULL DEFAULT '',
    target_persona TEXT NOT NULL,
    kpi_name       TEXT NOT NULL,
    kpi_target     TEXT NOT NULL,
    kpi_current    TEXT NOT NULL DEFAULT '',
    kpi_unit       TEXT NOT NULL DEFAULT '',
    priority_score INTEGER NOT NULL DEFAULT 50 CHECK (priority_score >= 1 AND priority_score <= 100),
    timeframe      TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'achieved', 'paused', 'archived')),
    created_by     TEXT NOT NULL DEFAULT 'system',
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_strategy_themes_status_prio ON strategy_themes(status, priority_score DESC, key);

CREATE TABLE IF NOT EXISTS strategy_story_links (
    strategy_id TEXT NOT NULL REFERENCES strategy_themes(id) ON DELETE CASCADE,
    story_id    TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    created_by  TEXT NOT NULL DEFAULT 'system',
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (strategy_id, story_id)
);

CREATE INDEX IF NOT EXISTS idx_strategy_story_links_story ON strategy_story_links(story_id);
`

const createReleaseStrategiesTableSQL = `
-- リリース戦略メタデータ（計画線先行/機能先行の判断根拠・スコープ外記録: Issue #47）
CREATE TABLE IF NOT EXISTS release_strategies (
    id                  TEXT PRIMARY KEY,
    repo_owner          TEXT NOT NULL,
    repo_name           TEXT NOT NULL,
    milestone_number    INTEGER NOT NULL,
    milestone_title     TEXT NOT NULL DEFAULT '',
    strategy_key        TEXT NOT NULL DEFAULT '',
    planning_mode       TEXT NOT NULL DEFAULT 'time_boxed' CHECK (planning_mode IN ('time_boxed', 'scope_boxed')),
    planning_rationale  TEXT NOT NULL DEFAULT '',
    deferred_items_json TEXT NOT NULL DEFAULT '[]',
    updated_by          TEXT NOT NULL DEFAULT 'web',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(repo_owner, repo_name, milestone_number)
);

CREATE INDEX IF NOT EXISTS idx_release_strategies_repo ON release_strategies(repo_owner, repo_name, milestone_number);
`

const createProposalQueueTableSQL = `
-- 上流価値診断・現場の声からの半自動提案承認キュー
CREATE TABLE IF NOT EXISTS proposal_queue (
    id                      TEXT PRIMARY KEY,
    source_type             TEXT NOT NULL CHECK (source_type IN ('voice', 'diagnosis', 'manual')),
    source_ref              TEXT NOT NULL DEFAULT '',
    source_text             TEXT NOT NULL,
    status                  TEXT NOT NULL CHECK (status IN ('proposed', 'approved', 'deferred')),
    proposal_json           TEXT NOT NULL DEFAULT '{}',
    non_goal_conflicts_json TEXT NOT NULL DEFAULT '[]',
    override_reason         TEXT NOT NULL DEFAULT '',
    defer_reason            TEXT NOT NULL DEFAULT '',
    approved_keys_json      TEXT NOT NULL DEFAULT '[]',
    created_by              TEXT NOT NULL DEFAULT '',
    reviewed_by             TEXT NOT NULL DEFAULT '',
    reviewed_at             DATETIME,
    created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_proposal_queue_status ON proposal_queue(status, created_at DESC);
`

const createMarketDiagnosisTablesSQL = `
-- 定期 AI 市場・競合モニタリング & プロダクト価値診断 (Issue #50)
CREATE TABLE IF NOT EXISTS market_watchlists (
    id             TEXT PRIMARY KEY,
    name           TEXT NOT NULL,
    kind           TEXT NOT NULL CHECK (kind IN ('competitor_repo', 'product', 'keyword')),
    target         TEXT NOT NULL,
    interval_hours INTEGER NOT NULL DEFAULT 168,
    enabled        INTEGER NOT NULL DEFAULT 0,
    last_run_at    DATETIME,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS market_signals (
    id           TEXT PRIMARY KEY,
    watchlist_id TEXT REFERENCES market_watchlists(id) ON DELETE SET NULL,
    source_kind  TEXT NOT NULL CHECK (source_kind IN ('market_signal', 'customer_voice')),
    title        TEXT NOT NULL,
    summary      TEXT NOT NULL DEFAULT '',
    source_url   TEXT NOT NULL DEFAULT '',
    dedupe_hash  TEXT NOT NULL UNIQUE,
    captured_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_market_signals_kind_time ON market_signals(source_kind, captured_at DESC);

CREATE TABLE IF NOT EXISTS value_diagnosis_reports (
    id                       TEXT PRIMARY KEY,
    trigger_mode             TEXT NOT NULL CHECK (trigger_mode IN ('manual', 'scheduled')),
    summary                  TEXT NOT NULL,
    strengths_json           TEXT NOT NULL DEFAULT '[]',
    gaps_json                TEXT NOT NULL DEFAULT '[]',
    obsolescence_risks_json  TEXT NOT NULL DEFAULT '[]',
    non_goal_boundaries_json TEXT NOT NULL DEFAULT '[]',
    signal_count             INTEGER NOT NULL DEFAULT 0,
    voice_count              INTEGER NOT NULL DEFAULT 0,
    created_by               TEXT NOT NULL DEFAULT '',
    created_at               DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_value_diagnosis_created ON value_diagnosis_reports(created_at DESC);
`

const createFlowAnalyticsTablesSQL = `
-- 開発フロー・ボトルネック計測イベント & スナップショット (Issue #51)
CREATE TABLE IF NOT EXISTS flow_stage_events (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('item', 'issue', 'pr', 'release')),
    entity_ref  TEXT NOT NULL,
    component   TEXT NOT NULL DEFAULT '',
    stage       TEXT NOT NULL,
    occurred_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(entity_type, entity_ref, stage)
);

CREATE TABLE IF NOT EXISTS flow_snapshots (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    repo_owner   TEXT NOT NULL DEFAULT '',
    repo_name    TEXT NOT NULL DEFAULT '',
    metrics_json TEXT NOT NULL,
    captured_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
`

var defaultMigrations = []Migration{
	{
		Version: 1,
		Name:    "initial_schema",
		SQL:     schemaSQL,
	},
	{
		Version: 2,
		Name:    "assurance_snapshots",
		SQL:     createAssuranceSnapshotsTableSQL,
	},
	{
		Version: 3,
		Name:    "discovery_insights",
		SQL:     createDiscoveryInsightsTablesSQL,
	},
	{
		Version: 4,
		Name:    "strategy_themes",
		SQL:     createStrategyThemesTablesSQL,
	},
	{
		Version: 5,
		Name:    "release_strategies",
		SQL:     createReleaseStrategiesTableSQL,
	},
	{
		Version: 6,
		Name:    "proposal_queue",
		SQL:     createProposalQueueTableSQL,
	},
	{
		Version: 7,
		Name:    "market_diagnosis",
		SQL:     createMarketDiagnosisTablesSQL,
	},
	{
		Version: 8,
		Name:    "flow_analytics",
		SQL:     createFlowAnalyticsTablesSQL,
	},
}

// LatestSchemaVersion returns the highest schema version supported by this binary.
func LatestSchemaVersion() int {
	if len(defaultMigrations) == 0 {
		return 0
	}
	return defaultMigrations[len(defaultMigrations)-1].Version
}

// SchemaVersion returns the current SQLite PRAGMA user_version of the database.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	return readUserVersion(ctx, s.DB)
}

// AppliedMigrations returns all migration records ordered by version ascending.
func (s *Store) AppliedMigrations(ctx context.Context) ([]AppliedMigration, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT version, name, applied_at FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	res := make([]AppliedMigration, 0)
	for rows.Next() {
		var m AppliedMigration
		if err := rows.Scan(&m.Version, &m.Name, &m.AppliedAt); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		res = append(res, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schema_migrations: %w", err)
	}
	return res, nil
}

func readUserVersion(ctx context.Context, conn *sql.DB) (int, error) {
	var version int
	if err := conn.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return 0, fmt.Errorf("read PRAGMA user_version: %w", err)
	}
	return version, nil
}

func hasLegacyCoreTable(ctx context.Context, conn *sql.DB) (bool, error) {
	var name string
	err := conn.QueryRowContext(
		ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'items'`,
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check legacy schema: %w", err)
	}
	return name == "items", nil
}

func validateMigrations(migrations []Migration) error {
	for i, m := range migrations {
		expected := i + 1
		if m.Version != expected {
			return fmt.Errorf("invalid migration sequence at index %d: got version %d, want %d", i, m.Version, expected)
		}
		if m.Name == "" {
			return fmt.Errorf("migration v%d must have a non-empty name", m.Version)
		}
		if m.SQL == "" && m.Fn == nil {
			return fmt.Errorf("migration v%d (%s) must define SQL or Fn", m.Version, m.Name)
		}
	}
	return nil
}

// applyMigrations upgrades the SQLite schema sequentially using PRAGMA user_version.
// Both brand-new DBs and legacy unmanaged v0 DBs (where core tables already exist
// with user_version = 0) are safely transitioned to v1 baseline before applying
// subsequent migrations, each wrapped in its own transaction.
func applyMigrations(ctx context.Context, conn *sql.DB, migrations []Migration) error {
	if err := validateMigrations(migrations); err != nil {
		return err
	}
	if len(migrations) == 0 {
		return nil
	}

	currentVersion, err := readUserVersion(ctx, conn)
	if err != nil {
		return err
	}
	latestVersion := migrations[len(migrations)-1].Version
	if currentVersion > latestVersion {
		return fmt.Errorf("%w: db=%d, supported=%d", ErrSchemaVersionTooNew, currentVersion, latestVersion)
	}
	if currentVersion == latestVersion {
		return nil
	}

	isLegacyV0 := false
	if currentVersion == 0 {
		isLegacyV0, err = hasLegacyCoreTable(ctx, conn)
		if err != nil {
			return err
		}
	}

	for _, m := range migrations {
		if m.Version <= currentVersion {
			continue
		}
		if err := runSingleMigration(ctx, conn, m, isLegacyV0); err != nil {
			return err
		}
		isLegacyV0 = false
	}
	return nil
}

func runSingleMigration(ctx context.Context, conn *sql.DB, m Migration, isLegacyV0 bool) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration v%d (%s): %w", m.Version, m.Name, err)
	}
	defer func() { _ = tx.Rollback() }()

	if m.SQL != "" {
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			return fmt.Errorf("exec migration v%d (%s): %w", m.Version, m.Name, err)
		}
	}
	if m.Fn != nil {
		if err := m.Fn(ctx, tx); err != nil {
			return fmt.Errorf("run migration fn v%d (%s): %w", m.Version, m.Name, err)
		}
	}

	if _, err := tx.ExecContext(ctx, createSchemaMigrationsTableSQL); err != nil {
		return fmt.Errorf("ensure schema_migrations table at v%d: %w", m.Version, err)
	}

	recordName := m.Name
	if m.Version == 1 && isLegacyV0 {
		recordName = m.Name + " (adopted legacy v0)"
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT OR REPLACE INTO schema_migrations(version, name) VALUES (?, ?)`,
		m.Version,
		recordName,
	); err != nil {
		return fmt.Errorf("record migration v%d (%s): %w", m.Version, m.Name, err)
	}

	// PRAGMA user_version accepts only an integer literal (not a bind parameter)
	// and participates in the surrounding SQLite transaction.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
		return fmt.Errorf("set PRAGMA user_version = %d: %w", m.Version, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration v%d (%s): %w", m.Version, m.Name, err)
	}
	return nil
}
