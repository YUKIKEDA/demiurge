package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

var ErrCycleDetected = errors.New("cycle detected in DAG item_links")
var ErrNotFound = errors.New("record not found")

type Store struct {
	DB     *sql.DB
	ReadDB *sql.DB
}

func (s *Store) reader() *sql.DB {
	if s != nil && s.ReadDB != nil {
		return s.ReadDB
	}
	return s.DB
}

func isInMemorySQLitePath(path string) bool {
	p := strings.ToLower(strings.TrimSpace(path))
	return p == "" || p == ":memory:" || strings.Contains(p, "mode=memory")
}

type Item struct {
	ID           string     `json:"id"`
	Key          string     `json:"key"`
	ItemType     string     `json:"item_type"`
	Title        string     `json:"title"`
	BodyMD       string     `json:"body_md"`
	Status       string     `json:"status"`
	Component    string     `json:"component"`
	Priority     int        `json:"priority"`
	CreatedBy    string     `json:"created_by"`
	ApprovedBy   *string    `json:"approved_by,omitempty"`
	ApprovedAt   *time.Time `json:"approved_at,omitempty"`
	SourceRef    *string    `json:"source_ref,omitempty"`
	MetadataJSON string     `json:"metadata_json"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type ItemRevision struct {
	ID         int64     `json:"id"`
	ItemID     string    `json:"item_id"`
	Version    int       `json:"version"`
	Title      string    `json:"title"`
	BodyMD     string    `json:"body_md"`
	Status     string    `json:"status"`
	ChangedBy  string    `json:"changed_by"`
	ChangeNote string    `json:"change_note"`
	CreatedAt  time.Time `json:"created_at"`
}

type ItemLink struct {
	ID        int64     `json:"id"`
	SourceID  string    `json:"source_id"`
	SourceKey string    `json:"source_key,omitempty"`
	TargetID  string    `json:"target_id"`
	TargetKey string    `json:"target_key,omitempty"`
	LinkType  string    `json:"link_type"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

type GrillSession struct {
	ID                string    `json:"id"`
	RootItemID        *string   `json:"root_item_id,omitempty"`
	RawInput          string    `json:"raw_input"`
	Phase             string    `json:"phase"`
	TurnCount         int       `json:"turn_count"`
	OpenQuestionsJSON string    `json:"open_questions_json"`
	ProposedSplitJSON string    `json:"proposed_split_json"`
	StartedBy         string    `json:"started_by"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type GrillMessage struct {
	ID        int64     `json:"id"`
	SessionID string    `json:"session_id"`
	Role      string    `json:"role"`
	Author    string    `json:"author"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

type GitHubRepo struct {
	ID            int64      `json:"id"`
	Owner         string     `json:"owner"`
	Repo          string     `json:"repo"`
	DefaultBranch string     `json:"default_branch"`
	LocalPath     string     `json:"local_path"`
	LastETag      string     `json:"last_etag"`
	LastPolledAt  *time.Time `json:"last_polled_at,omitempty"`
}

type PullRequest struct {
	ID          int64     `json:"id"`
	RepoID      int64     `json:"repo_id"`
	Owner       string    `json:"owner,omitempty"`
	Repo        string    `json:"repo,omitempty"`
	PRNumber    int       `json:"pr_number"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	State       string    `json:"state"`
	HeadSHA     string    `json:"head_sha"`
	CIStatus    string    `json:"ci_status"`
	UpdatedAtGH time.Time `json:"updated_at_gh"`
	SyncedAt    time.Time `json:"synced_at"`
}

type ConsistencyCheck struct {
	ID          int64     `json:"id"`
	ItemID      string    `json:"item_id"`
	ItemKey     string    `json:"item_key,omitempty"`
	PRID        int64     `json:"pr_id"`
	PRNumber    int       `json:"pr_number,omitempty"`
	PRURL       string    `json:"pr_url,omitempty"`
	CheckedSHA  string    `json:"checked_sha"`
	Verdict     string    `json:"verdict"`
	Summary     string    `json:"summary"`
	DetailsJSON string    `json:"details_json"`
	CheckedAt   time.Time `json:"checked_at"`
}

// SpecDrift represents automated spec-staleness / drift detection signals for a SPEC.
type SpecDrift struct {
	Status               string   `json:"status"` // ok | warning | unavailable
	Reasons              []string `json:"reasons,omitempty"`
	SpecFile             string   `json:"spec_file,omitempty"`
	SpecLastUpdatedAt    string   `json:"spec_last_updated_at,omitempty"`
	ImplLastUpdatedAt    string   `json:"impl_last_updated_at,omitempty"`
	ImplCommitsSinceSpec int      `json:"impl_commits_since_spec"`
	DriftedFiles         []string `json:"drifted_files,omitempty"`
	UndocumentedChanges  []string `json:"undocumented_changes,omitempty"`
	GitAvailable         bool     `json:"git_available"`
	ShallowClone         bool     `json:"shallow_clone,omitempty"`
	Note                 string   `json:"note,omitempty"`
}

type TraceMatrixRow struct {
	ReqKey      string            `json:"req_key"`
	ReqTitle    string            `json:"req_title"`
	SpecID      string            `json:"spec_id"`
	SpecKey     string            `json:"spec_key"`
	SpecTitle   string            `json:"spec_title"`
	Component   string            `json:"component"`
	Status      string            `json:"status"`
	PRID        int64             `json:"pr_id,omitempty"`
	PRNumber    int               `json:"pr_number,omitempty"`
	PRURL       string            `json:"pr_url,omitempty"`
	CIStatus    string            `json:"ci_status,omitempty"`
	LatestCheck *ConsistencyCheck `json:"latest_check,omitempty"`
	Drift       *SpecDrift        `json:"drift,omitempty"`
}

type ComponentStat struct {
	Component    string `json:"component"`
	TotalItems   int    `json:"total_items"`
	ReqCount     int    `json:"req_count"`
	SpecCount    int    `json:"spec_count"`
	Consistent   int    `json:"consistent"`
	Warning      int    `json:"warning"`
	Inconsistent int    `json:"inconsistent"`
	Unverified   int    `json:"unverified"`
}

type ImplJob struct {
	ID         string    `json:"id"`
	ItemID     string    `json:"item_id"`
	ItemKey    string    `json:"item_key,omitempty"`
	Mode       string    `json:"mode"`
	Status     string    `json:"status"`
	BranchName string    `json:"branch_name"`
	PRURL      string    `json:"pr_url"`
	IssueURL   string    `json:"issue_url"`
	LogText    string    `json:"log_text"`
	StartedBy  string    `json:"started_by"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Open はSQLiteを開き、WAL・外部キー制約・スキーマと読み取り専用コネクションプールを初期化する
func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)",
		path,
	)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)

	if migErr := applyMigrations(context.Background(), conn, defaultMigrations); migErr != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate schema: %w", migErr)
	}

	st := &Store{DB: conn}
	if !isInMemorySQLitePath(path) {
		readDSN := fmt.Sprintf("file:%s?_pragma=query_only(ON)&_pragma=busy_timeout(5000)", path)
		if rConn, rErr := sql.Open("sqlite", readDSN); rErr == nil {
			rConn.SetMaxOpenConns(4)
			rConn.SetMaxIdleConns(4)
			if pErr := rConn.Ping(); pErr == nil {
				st.ReadDB = rConn
			} else {
				_ = rConn.Close()
			}
		}
	}
	return st, nil
}

// OpenReadOnly は既存のSQLiteファイルを読み取り専用（query_only=ON）で開き、意図しない書き込みを防止する
func OpenReadOnly(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?mode=ro&_pragma=query_only(ON)&_pragma=busy_timeout(5000)", path)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	if pingErr := conn.Ping(); pingErr != nil {
		_ = conn.Close()
		return nil, pingErr
	}
	return &Store{DB: conn}, nil
}

func (s *Store) Close() error {
	if s.ReadDB != nil {
		_ = s.ReadDB.Close()
	}
	return s.DB.Close()
}

// KeyPrefix はアイテム種別に対応する正式キーのプレフィックスを返す
func KeyPrefix(itemType string) string {
	switch itemType {
	case "need":
		return "NEED"
	case "story":
		return "STORY"
	case "req":
		return "REQ"
	case "spec":
		return "SPEC"
	case "adr":
		return "ADR"
	case "task":
		return "TASK"
	default:
		return "ITEM"
	}
}

// NextKeyTx はトランザクション内で正式キー（例: SPEC-001）を安全に連番採番する
func (s *Store) NextKeyTx(ctx context.Context, tx *sql.Tx, itemType string) (string, error) {
	var nextVal int
	err := tx.QueryRowContext(ctx, `SELECT next_val FROM key_sequences WHERE item_type = ?`, itemType).Scan(&nextVal)
	if err != nil {
		return "", fmt.Errorf("fetch sequence for %s: %w", itemType, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE key_sequences SET next_val = next_val + 1 WHERE item_type = ?`, itemType); err != nil {
		return "", fmt.Errorf("increment sequence for %s: %w", itemType, err)
	}
	return fmt.Sprintf("%s-%03d", KeyPrefix(itemType), nextVal), nil
}

// CreateItem は単一アイテムを作成し、初期リビジョンを保存する
func (s *Store) CreateItem(ctx context.Context, it Item) (Item, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer func() { _ = tx.Rollback() }()

	created, err := s.CreateItemTx(ctx, tx, it)
	if err != nil {
		return Item{}, err
	}
	if err := tx.Commit(); err != nil {
		return Item{}, err
	}
	return created, nil
}

// CreateItemTx は既存トランザクション内でアイテムを作成する（Keyが空なら自動採番）
func (s *Store) CreateItemTx(ctx context.Context, tx *sql.Tx, it Item) (Item, error) {
	if it.ID == "" {
		it.ID = uuid.NewString()
	}
	if it.Key == "" {
		key, err := s.NextKeyTx(ctx, tx, it.ItemType)
		if err != nil {
			return Item{}, err
		}
		it.Key = key
	}
	if it.Status == "" {
		it.Status = "draft"
	}
	if it.Priority == 0 {
		it.Priority = 3
	}
	if it.CreatedBy == "" {
		it.CreatedBy = "system"
	}
	if it.MetadataJSON == "" {
		it.MetadataJSON = "{}"
	}
	now := time.Now().UTC()
	it.CreatedAt = now
	it.UpdatedAt = now
	if it.Status == "approved" && it.ApprovedAt == nil {
		it.ApprovedAt = &now
		if it.ApprovedBy == nil {
			by := it.CreatedBy
			it.ApprovedBy = &by
		}
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO items (id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		it.ID, it.Key, it.ItemType, it.Title, it.BodyMD, it.Status, it.Component, it.Priority,
		it.CreatedBy, it.ApprovedBy, it.ApprovedAt, it.SourceRef, it.MetadataJSON, it.CreatedAt, it.UpdatedAt,
	)
	if err != nil {
		return Item{}, fmt.Errorf("insert item %s: %w", it.Key, err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO item_revisions (item_id, version, title, body_md, status, changed_by, change_note, created_at)
		VALUES (?, 1, ?, ?, ?, ?, 'initial', ?)`,
		it.ID, it.Title, it.BodyMD, it.Status, it.CreatedBy, now,
	)
	if err != nil {
		return Item{}, fmt.Errorf("insert initial revision: %w", err)
	}
	return it, nil
}

// UpdateItem はアイテムを更新し、リビジョン履歴を追記する
func (s *Store) UpdateItem(ctx context.Context, key string, title, bodyMD, status, component string, priority int, changedBy, changeNote string) (Item, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var cur Item
	err = scanItem(tx.QueryRowContext(ctx, `
		SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at
		FROM items WHERE key = ?`, key), &cur)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}

	if title != "" {
		cur.Title = title
	}
	if bodyMD != "" {
		cur.BodyMD = bodyMD
	}
	if status != "" {
		cur.Status = status
	}
	if component != "" {
		cur.Component = component
	}
	if priority > 0 {
		cur.Priority = priority
	}
	if changedBy == "" {
		changedBy = "system"
	}
	now := time.Now().UTC()
	cur.UpdatedAt = now
	if cur.Status == "approved" && cur.ApprovedAt == nil {
		cur.ApprovedAt = &now
		cur.ApprovedBy = &changedBy
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE items SET title=?, body_md=?, status=?, component=?, priority=?, approved_by=?, approved_at=?, updated_at=?
		WHERE id = ?`,
		cur.Title, cur.BodyMD, cur.Status, cur.Component, cur.Priority, cur.ApprovedBy, cur.ApprovedAt, cur.UpdatedAt, cur.ID,
	)
	if err != nil {
		return Item{}, err
	}

	var maxVer int
	_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM item_revisions WHERE item_id = ?`, cur.ID).Scan(&maxVer)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO item_revisions (item_id, version, title, body_md, status, changed_by, change_note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		cur.ID, maxVer+1, cur.Title, cur.BodyMD, cur.Status, changedBy, changeNote, now,
	)
	if err != nil {
		return Item{}, err
	}
	if err := tx.Commit(); err != nil {
		return Item{}, err
	}
	return cur, nil
}

// LatestManualRevisionAt returns the timestamp of the latest post-creation item_revisions entry (version > 1).
func (s *Store) LatestManualRevisionAt(ctx context.Context, itemID string) (time.Time, bool, error) {
	var createdAt time.Time
	err := s.reader().QueryRowContext(ctx, `
		SELECT created_at
		FROM item_revisions
		WHERE item_id = ? AND version > 1
		ORDER BY version DESC
		LIMIT 1`, itemID).Scan(&createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return createdAt.UTC(), true, nil
}

// ListItemRevisions は指定アイテムのリビジョン履歴を新しい順 (version DESC) で返す。
func (s *Store) ListItemRevisions(ctx context.Context, itemID string) ([]ItemRevision, error) {
	rows, err := s.reader().QueryContext(ctx, `
		SELECT id, item_id, version, title, body_md, status, changed_by, change_note, created_at
		FROM item_revisions
		WHERE item_id = ?
		ORDER BY version DESC`, itemID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	revs := make([]ItemRevision, 0)
	for rows.Next() {
		var rev ItemRevision
		if scanErr := rows.Scan(
			&rev.ID, &rev.ItemID, &rev.Version, &rev.Title, &rev.BodyMD,
			&rev.Status, &rev.ChangedBy, &rev.ChangeNote, &rev.CreatedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		revs = append(revs, rev)
	}
	return revs, rows.Err()
}

// GetItemRevision は指定アイテムの特定バージョンを取得する。
func (s *Store) GetItemRevision(ctx context.Context, itemID string, version int) (ItemRevision, error) {
	var rev ItemRevision
	err := s.reader().QueryRowContext(ctx, `
		SELECT id, item_id, version, title, body_md, status, changed_by, change_note, created_at
		FROM item_revisions
		WHERE item_id = ? AND version = ?`, itemID, version).Scan(
		&rev.ID, &rev.ItemID, &rev.Version, &rev.Title, &rev.BodyMD,
		&rev.Status, &rev.ChangedBy, &rev.ChangeNote, &rev.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ItemRevision{}, ErrNotFound
	}
	return rev, err
}

// RollbackItemToRevision は指定バージョンの内容でアイテムを復元し、新しいバージョン番号として履歴に追記する。
func (s *Store) RollbackItemToRevision(ctx context.Context, key string, targetVersion int, changedBy, changeNote string) (Item, int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var cur Item
	err = scanItem(tx.QueryRowContext(ctx, `
		SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at
		FROM items WHERE key = ?`, key), &cur)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, 0, ErrNotFound
	}
	if err != nil {
		return Item{}, 0, err
	}

	var target ItemRevision
	err = tx.QueryRowContext(ctx, `
		SELECT id, item_id, version, title, body_md, status, changed_by, change_note, created_at
		FROM item_revisions
		WHERE item_id = ? AND version = ?`, cur.ID, targetVersion).Scan(
		&target.ID, &target.ItemID, &target.Version, &target.Title, &target.BodyMD,
		&target.Status, &target.ChangedBy, &target.ChangeNote, &target.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, 0, ErrNotFound
	}
	if err != nil {
		return Item{}, 0, err
	}

	if changedBy == "" {
		changedBy = "system"
	}
	note := strings.TrimSpace(changeNote)
	if note == "" {
		note = fmt.Sprintf("v%d へロールバック", targetVersion)
	}

	now := time.Now().UTC()
	cur.Title = target.Title
	cur.BodyMD = target.BodyMD
	cur.Status = target.Status
	cur.UpdatedAt = now
	if cur.Status == "approved" && cur.ApprovedAt == nil {
		cur.ApprovedAt = &now
		cur.ApprovedBy = &changedBy
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE items SET title=?, body_md=?, status=?, approved_by=?, approved_at=?, updated_at=?
		WHERE id = ?`,
		cur.Title, cur.BodyMD, cur.Status, cur.ApprovedBy, cur.ApprovedAt, cur.UpdatedAt, cur.ID,
	)
	if err != nil {
		return Item{}, 0, err
	}

	var maxVer int
	if scanErr := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM item_revisions WHERE item_id = ?`, cur.ID).Scan(&maxVer); scanErr != nil {
		return Item{}, 0, scanErr
	}
	newVer := maxVer + 1
	_, err = tx.ExecContext(ctx, `
		INSERT INTO item_revisions (item_id, version, title, body_md, status, changed_by, change_note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		cur.ID, newVer, cur.Title, cur.BodyMD, cur.Status, changedBy, note, now,
	)
	if err != nil {
		return Item{}, 0, err
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return Item{}, 0, commitErr
	}
	return cur, newVer, nil
}

func (s *Store) DeleteItem(ctx context.Context, key string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM items WHERE key = ?`, key)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetItemByKey(ctx context.Context, key string) (Item, error) {
	var it Item
	err := scanItem(s.DB.QueryRowContext(ctx, `
		SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at
		FROM items WHERE key = ?`, key), &it)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	return it, err
}

func (s *Store) GetItemByID(ctx context.Context, id string) (Item, error) {
	var it Item
	err := scanItem(s.DB.QueryRowContext(ctx, `
		SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at
		FROM items WHERE id = ?`, id), &it)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	return it, err
}

// CanonicalComponent maps legacy or alias component slugs to Demiurge's canonical Feature Area IDs.
// Unknown custom slugs (e.g. from onboarded external repos) are lowercased and preserved.
func CanonicalComponent(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	switch key {
	case "", "(未分類)":
		return ""
	case "verify", "assurance", "github", "github-sync":
		return "verify"
	case "ui", "web-ui":
		return "ui"
	case "ai":
		return "ai"
	case "db", "specs":
		return "db"
	case "ops", "config", "auth", "core", "runner":
		return "ops"
	default:
		return key
	}
}

// CanonicalComponentBucket returns the canonical Feature Area ID or "(未分類)" for empty components.
func CanonicalComponentBucket(raw string) string {
	if c := CanonicalComponent(raw); c != "" {
		return c
	}
	return "(未分類)"
}

// ComponentFilterValues returns the lowercase SQL component values to match when filtering by component.
// Canonical Feature Area IDs expand to all their alias slugs; explicit custom/raw slugs match themselves.
func ComponentFilterValues(component string) []string {
	key := strings.ToLower(strings.TrimSpace(component))
	if key == "" {
		return nil
	}
	if CanonicalComponent(key) == key {
		switch key {
		case "verify":
			return []string{"verify", "assurance", "github", "github-sync"}
		case "ui":
			return []string{"ui", "web-ui"}
		case "ai":
			return []string{"ai"}
		case "db":
			return []string{"db", "specs"}
		case "ops":
			return []string{"ops", "config", "auth", "core", "runner"}
		}
	}
	return []string{key}
}

func (s *Store) ListItems(ctx context.Context, itemType, status, component string) ([]Item, error) {
	var conds []string
	var args []any
	if itemType != "" {
		conds = append(conds, "item_type = ?")
		args = append(args, itemType)
	}
	if status != "" {
		conds = append(conds, "status = ?")
		args = append(args, status)
	}
	if compTrim := strings.TrimSpace(component); compTrim != "" {
		if compTrim == "(未分類)" {
			conds = append(conds, "(TRIM(component) = '' OR component = '(未分類)')")
		} else {
			vals := ComponentFilterValues(compTrim)
			placeholders := make([]string, len(vals))
			for i, v := range vals {
				placeholders[i] = "?"
				args = append(args, v)
			}
			conds = append(conds, "LOWER(TRIM(component)) IN ("+strings.Join(placeholders, ", ")+")")
		}
	}

	q := `SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at FROM items`
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY updated_at DESC, key ASC"

	rows, err := s.reader().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]Item, 0)
	for rows.Next() {
		var it Item
		if err := scanItem(rows, &it); err != nil {
			return nil, err
		}
		results = append(results, it)
	}
	return results, rows.Err()
}

// @relation(SPEC-002)
// CreateLinkTx はDAG循環をチェックした上でアイテム間リンクを作成する
func (s *Store) CreateLinkTx(ctx context.Context, tx *sql.Tx, sourceID, targetID, linkType, createdBy string) error {
	if sourceID == targetID {
		return ErrCycleDetected
	}
	if createdBy == "" {
		createdBy = "system"
	}
	// derives_from はDAG制約を厳密にチェック（target から source へ既に到達可能なら循環になる）
	if linkType == "derives_from" {
		const checkQ = `
			WITH RECURSIVE reach(id, depth) AS (
				SELECT ?, 0
				UNION ALL
				SELECT l.target_id, r.depth + 1
				FROM item_links l
				JOIN reach r ON l.source_id = r.id
				WHERE l.link_type = 'derives_from' AND r.depth < 20
			)
			SELECT 1 FROM reach WHERE id = ? LIMIT 1`
		var dummy int
		err := tx.QueryRowContext(ctx, checkQ, targetID, sourceID).Scan(&dummy)
		if err == nil {
			return ErrCycleDetected
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}

	_, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO item_links (source_id, target_id, link_type, created_by)
		VALUES (?, ?, ?, ?)`, sourceID, targetID, linkType, createdBy)
	return err
}

func (s *Store) CreateLink(ctx context.Context, sourceID, targetID, linkType, createdBy string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.CreateLinkTx(ctx, tx, sourceID, targetID, linkType, createdBy); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListLinksForItem(ctx context.Context, itemID string) ([]ItemLink, error) {
	const q = `
		SELECT l.id, l.source_id, si.key, l.target_id, ti.key, l.link_type, l.created_by, l.created_at
		FROM item_links l
		JOIN items si ON si.id = l.source_id
		JOIN items ti ON ti.id = l.target_id
		WHERE l.source_id = ? OR l.target_id = ?
		ORDER BY l.id ASC`
	rows, err := s.reader().QueryContext(ctx, q, itemID, itemID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	links := make([]ItemLink, 0)
	for rows.Next() {
		var l ItemLink
		if err := rows.Scan(&l.ID, &l.SourceID, &l.SourceKey, &l.TargetID, &l.TargetKey, &l.LinkType, &l.CreatedBy, &l.CreatedAt); err != nil {
			return nil, err
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

// @relation(SPEC-002)
// DeleteLink は指定IDのアイテム間トレースリンクを削除する（未存在時は ErrNotFound）
func (s *Store) DeleteLink(ctx context.Context, linkID int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM item_links WHERE id = ?`, linkID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// sanitizeFTSQuery はユーザー入力を安全なFTS5 trigramクエリに変換する
func sanitizeFTSQuery(raw string) (ftsQuery string, useLike bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	fields := strings.Fields(trimmed)
	var tokens []string
	for _, f := range fields {
		cleaned := strings.ReplaceAll(f, `"`, "")
		if utf8.RuneCountInString(cleaned) >= 3 {
			tokens = append(tokens, `"`+cleaned+`"`)
		}
	}
	if len(tokens) == 0 {
		// trigramトークナイザは3文字未満にマッチしないためLIKE検索へフォールバック
		return trimmed, true
	}
	return strings.Join(tokens, " OR "), false
}

// @relation(SPEC-001)
// SearchSimilar はFTS5(trigram)で既存仕様の類似候補を抽出する（ハイフン等の記号も安全に処理）
func (s *Store) SearchSimilar(ctx context.Context, query string, limit int) ([]Item, error) {
	if limit <= 0 {
		limit = 10
	}
	results := make([]Item, 0)
	qStr, useLike := sanitizeFTSQuery(query)
	if qStr == "" {
		return results, nil
	}

	var rows *sql.Rows
	var err error
	if useLike {
		pattern := "%" + qStr + "%"
		rows, err = s.DB.QueryContext(ctx, `
			SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at
			FROM items
			WHERE key LIKE ? OR title LIKE ? OR body_md LIKE ?
			ORDER BY updated_at DESC
			LIMIT ?`, pattern, pattern, pattern, limit)
	} else {
		rows, err = s.DB.QueryContext(ctx, `
			SELECT i.id, i.key, i.item_type, i.title, i.body_md, i.status, i.component, i.priority, i.created_by, i.approved_by, i.approved_at, i.source_ref, i.metadata_json, i.created_at, i.updated_at
			FROM items_fts f
			JOIN items i ON i.rowid = f.rowid
			WHERE items_fts MATCH ?
			ORDER BY rank
			LIMIT ?`, qStr, limit)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var it Item
		if err := scanItem(rows, &it); err != nil {
			return nil, err
		}
		results = append(results, it)
	}
	return results, rows.Err()
}

// TraceDown は指定したキー配下の全ノードを再帰CTEで取得する（循環・深さ上限を防御）
func (s *Store) TraceDown(ctx context.Context, rootKey string) ([]Item, error) {
	const q = `
		WITH RECURSIVE trace(id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at, depth, path) AS (
			SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at, 0, ',' || id || ','
			FROM items WHERE key = ?
			UNION ALL
			SELECT c.id, c.key, c.item_type, c.title, c.body_md, c.status, c.component, c.priority, c.created_by, c.approved_by, c.approved_at, c.source_ref, c.metadata_json, c.created_at, c.updated_at, t.depth + 1, t.path || c.id || ','
			FROM items c
			JOIN item_links l ON l.source_id = c.id
			JOIN trace t ON l.target_id = t.id
			WHERE l.link_type = 'derives_from'
			  AND t.depth < 20
			  AND instr(t.path, ',' || c.id || ',') = 0
		)
		SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at
		FROM trace
		ORDER BY depth, key`

	rows, err := s.DB.QueryContext(ctx, q, rootKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]Item, 0)
	for rows.Next() {
		var it Item
		if err := scanItem(rows, &it); err != nil {
			return nil, err
		}
		results = append(results, it)
	}
	return results, rows.Err()
}

// TracedImpactItem represents a downstream item discovered during impact analysis.
type TracedImpactItem struct {
	Item        Item   `json:"item"`
	Depth       int    `json:"depth"`
	ViaLinkType string `json:"via_link_type,omitempty"`
}

// @relation(SPEC-002)
// TraceImpactItems traverses downstream links (derives_from, decided_by, depends_on, implements)
// starting from rootKey with cycle detection and deduplication.
func (s *Store) TraceImpactItems(ctx context.Context, rootKey string) ([]TracedImpactItem, error) {
	const q = `
		WITH RECURSIVE trace(id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at, depth, via_link_type, path) AS (
			SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at, 0, '', ',' || id || ','
			FROM items WHERE key = ?
			UNION ALL
			SELECT c.id, c.key, c.item_type, c.title, c.body_md, c.status, c.component, c.priority, c.created_by, c.approved_by, c.approved_at, c.source_ref, c.metadata_json, c.created_at, c.updated_at, t.depth + 1, l.link_type, t.path || c.id || ','
			FROM items c
			JOIN item_links l ON l.source_id = c.id
			JOIN trace t ON l.target_id = t.id
			WHERE l.link_type IN ('derives_from', 'decided_by')
			  AND t.depth < 20
			  AND instr(t.path, ',' || c.id || ',') = 0
		)
		SELECT id, key, item_type, title, body_md, status, component, priority, created_by, approved_by, approved_at, source_ref, metadata_json, created_at, updated_at, depth, via_link_type
		FROM trace
		ORDER BY depth ASC, key ASC`

	rows, err := s.DB.QueryContext(ctx, q, rootKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]TracedImpactItem, 0)
	seen := make(map[string]struct{})
	for rows.Next() {
		var it Item
		var depth int
		var via string
		if scanErr := rows.Scan(
			&it.ID, &it.Key, &it.ItemType, &it.Title, &it.BodyMD, &it.Status, &it.Component, &it.Priority,
			&it.CreatedBy, &it.ApprovedBy, &it.ApprovedAt, &it.SourceRef, &it.MetadataJSON, &it.CreatedAt, &it.UpdatedAt,
			&depth, &via,
		); scanErr != nil {
			return nil, scanErr
		}
		if _, ok := seen[it.ID]; ok {
			continue
		}
		seen[it.ID] = struct{}{}
		results = append(results, TracedImpactItem{
			Item:        it,
			Depth:       depth,
			ViaLinkType: via,
		})
	}
	return results, rows.Err()
}

// LinkedPullRequest pairs a PullRequest with the item keys referencing it.
type LinkedPullRequest struct {
	PR         PullRequest
	LinkedKeys []string
}

// ListPullRequestsForItems returns all Pull Requests linked to any of the specified item IDs.
func (s *Store) ListPullRequestsForItems(ctx context.Context, itemIDs []string) ([]LinkedPullRequest, error) {
	if len(itemIDs) == 0 {
		return []LinkedPullRequest{}, nil
	}
	placeholders := make([]string, len(itemIDs))
	args := make([]any, len(itemIDs))
	for i, id := range itemIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	q := `
		SELECT pr.id, pr.repo_id, r.owner, r.repo, pr.pr_number, pr.title, pr.body, pr.html_url, pr.state, pr.head_sha, pr.ci_status, pr.updated_at_gh, i.key
		FROM item_pr_links l
		JOIN github_pull_requests pr ON pr.id = l.pr_id
		JOIN github_repos r ON r.id = pr.repo_id
		JOIN items i ON i.id = l.item_id
		WHERE l.item_id IN (` + strings.Join(placeholders, ",") + `)
		ORDER BY CASE WHEN pr.state = 'open' THEN 0 ELSE 1 END, pr.updated_at_gh DESC, pr.pr_number DESC`

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	byPRID := make(map[int64]int)
	out := make([]LinkedPullRequest, 0)
	for rows.Next() {
		var pr PullRequest
		var itemKey string
		if scanErr := rows.Scan(
			&pr.ID, &pr.RepoID, &pr.Owner, &pr.Repo, &pr.PRNumber, &pr.Title, &pr.Body,
			&pr.HTMLURL, &pr.State, &pr.HeadSHA, &pr.CIStatus, &pr.UpdatedAtGH, &itemKey,
		); scanErr != nil {
			return nil, scanErr
		}
		if idx, ok := byPRID[pr.ID]; ok {
			found := false
			for _, k := range out[idx].LinkedKeys {
				if k == itemKey {
					found = true
					break
				}
			}
			if !found {
				out[idx].LinkedKeys = append(out[idx].LinkedKeys, itemKey)
			}
			continue
		}
		byPRID[pr.ID] = len(out)
		out = append(out, LinkedPullRequest{
			PR:         pr,
			LinkedKeys: []string{itemKey},
		})
	}
	return out, rows.Err()
}

// Grill セッション関連
func (s *Store) CreateGrillSession(ctx context.Context, gs GrillSession) (GrillSession, error) {
	if gs.ID == "" {
		gs.ID = uuid.NewString()
	}
	if gs.Phase == "" {
		gs.Phase = "triage"
	}
	if gs.OpenQuestionsJSON == "" {
		gs.OpenQuestionsJSON = "[]"
	}
	if gs.ProposedSplitJSON == "" {
		gs.ProposedSplitJSON = "[]"
	}
	if gs.StartedBy == "" {
		gs.StartedBy = "system"
	}
	now := time.Now().UTC()
	gs.CreatedAt = now
	gs.UpdatedAt = now
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO grill_sessions (id, root_item_id, raw_input, phase, turn_count, open_questions_json, proposed_split_json, started_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		gs.ID, gs.RootItemID, gs.RawInput, gs.Phase, gs.TurnCount, gs.OpenQuestionsJSON, gs.ProposedSplitJSON, gs.StartedBy, gs.CreatedAt, gs.UpdatedAt,
	)
	return gs, err
}

func (s *Store) GetGrillSession(ctx context.Context, id string) (GrillSession, error) {
	var gs GrillSession
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, root_item_id, raw_input, phase, turn_count, open_questions_json, proposed_split_json, started_by, created_at, updated_at
		FROM grill_sessions WHERE id = ?`, id).Scan(
		&gs.ID, &gs.RootItemID, &gs.RawInput, &gs.Phase, &gs.TurnCount, &gs.OpenQuestionsJSON, &gs.ProposedSplitJSON, &gs.StartedBy, &gs.CreatedAt, &gs.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return GrillSession{}, ErrNotFound
	}
	return gs, err
}

func (s *Store) UpdateGrillSession(ctx context.Context, gs GrillSession) error {
	gs.UpdatedAt = time.Now().UTC()
	_, err := s.DB.ExecContext(ctx, `
		UPDATE grill_sessions SET phase=?, turn_count=?, open_questions_json=?, proposed_split_json=?, updated_at=?
		WHERE id = ?`,
		gs.Phase, gs.TurnCount, gs.OpenQuestionsJSON, gs.ProposedSplitJSON, gs.UpdatedAt, gs.ID,
	)
	return err
}

func (s *Store) ListGrillSessions(ctx context.Context, limit int) ([]GrillSession, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, root_item_id, raw_input, phase, turn_count, open_questions_json, proposed_split_json, started_by, created_at, updated_at
		FROM grill_sessions ORDER BY updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]GrillSession, 0)
	for rows.Next() {
		var gs GrillSession
		if err := rows.Scan(&gs.ID, &gs.RootItemID, &gs.RawInput, &gs.Phase, &gs.TurnCount, &gs.OpenQuestionsJSON, &gs.ProposedSplitJSON, &gs.StartedBy, &gs.CreatedAt, &gs.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, gs)
	}
	return out, rows.Err()
}

func (s *Store) AddGrillMessage(ctx context.Context, sessionID, role, author, content string) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO grill_messages (session_id, role, author, content)
		VALUES (?, ?, ?, ?)`, sessionID, role, author, content)
	return err
}

func (s *Store) ListGrillMessages(ctx context.Context, sessionID string) ([]GrillMessage, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, session_id, role, author, content, created_at
		FROM grill_messages WHERE session_id = ? ORDER BY id ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]GrillMessage, 0)
	for rows.Next() {
		var m GrillMessage
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Author, &m.Content, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GitHub リポジトリ・PR・整合性検証関連
func (s *Store) UpsertGitHubRepo(ctx context.Context, owner, repo, defaultBranch, localPath string) (GitHubRepo, error) {
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO github_repos (owner, repo, default_branch, local_path)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(owner, repo) DO UPDATE SET
			default_branch = excluded.default_branch,
			local_path = CASE WHEN excluded.local_path != '' THEN excluded.local_path ELSE github_repos.local_path END`,
		owner, repo, defaultBranch, localPath)
	if err != nil {
		return GitHubRepo{}, err
	}
	var gr GitHubRepo
	err = s.DB.QueryRowContext(ctx, `SELECT id, owner, repo, default_branch, local_path, last_etag, last_polled_at FROM github_repos WHERE owner=? AND repo=?`, owner, repo).
		Scan(&gr.ID, &gr.Owner, &gr.Repo, &gr.DefaultBranch, &gr.LocalPath, &gr.LastETag, &gr.LastPolledAt)
	return gr, err
}

func (s *Store) ListGitHubRepos(ctx context.Context) ([]GitHubRepo, error) {
	rows, err := s.reader().QueryContext(ctx, `SELECT id, owner, repo, default_branch, local_path, last_etag, last_polled_at FROM github_repos ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]GitHubRepo, 0)
	for rows.Next() {
		var gr GitHubRepo
		if err := rows.Scan(&gr.ID, &gr.Owner, &gr.Repo, &gr.DefaultBranch, &gr.LocalPath, &gr.LastETag, &gr.LastPolledAt); err != nil {
			return nil, err
		}
		out = append(out, gr)
	}
	return out, rows.Err()
}

// @relation(SPEC-019)
// DeleteGitHubRepo removes a watched GitHub repository by ID and returns the deleted record.
func (s *Store) DeleteGitHubRepo(ctx context.Context, id int64) (GitHubRepo, error) {
	var gr GitHubRepo
	err := s.DB.QueryRowContext(ctx, `SELECT id, owner, repo, default_branch, local_path, last_etag, last_polled_at FROM github_repos WHERE id=?`, id).
		Scan(&gr.ID, &gr.Owner, &gr.Repo, &gr.DefaultBranch, &gr.LocalPath, &gr.LastETag, &gr.LastPolledAt)
	if err != nil {
		return GitHubRepo{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM github_repos WHERE id=?`, id); err != nil {
		return GitHubRepo{}, err
	}
	return gr, nil
}

func (s *Store) GetPullRequestByRepoAndNumber(ctx context.Context, repoID int64, prNumber int) (PullRequest, error) {
	var pr PullRequest
	err := s.DB.QueryRowContext(ctx, `
		SELECT p.id, p.repo_id, r.owner, r.repo, p.pr_number, p.title, p.body, p.html_url, p.state, p.head_sha, p.ci_status, p.updated_at_gh, p.synced_at
		FROM github_pull_requests p
		JOIN github_repos r ON r.id = p.repo_id
		WHERE p.repo_id = ? AND p.pr_number = ?`, repoID, prNumber).Scan(
		&pr.ID, &pr.RepoID, &pr.Owner, &pr.Repo, &pr.PRNumber, &pr.Title, &pr.Body, &pr.HTMLURL, &pr.State, &pr.HeadSHA, &pr.CIStatus, &pr.UpdatedAtGH, &pr.SyncedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return PullRequest{}, ErrNotFound
	}
	return pr, err
}

func (s *Store) LinkItemPR(ctx context.Context, itemID string, prID int64, source string) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO item_pr_links (item_id, pr_id, relation_source)
		VALUES (?, ?, ?)`, itemID, prID, source)
	return err
}

func (s *Store) SaveConsistencyCheck(ctx context.Context, cc ConsistencyCheck) (ConsistencyCheck, error) {
	if cc.DetailsJSON == "" {
		cc.DetailsJSON = "{}"
	}
	cc.CheckedAt = time.Now().UTC()
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO consistency_checks (item_id, pr_id, checked_sha, verdict, summary, details_json, checked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		cc.ItemID, cc.PRID, cc.CheckedSHA, cc.Verdict, cc.Summary, cc.DetailsJSON, cc.CheckedAt,
	)
	if err != nil {
		return ConsistencyCheck{}, err
	}
	cc.ID, _ = res.LastInsertId()
	return cc, nil
}

func (s *Store) ListConsistencyChecksForItem(ctx context.Context, itemID string) ([]ConsistencyCheck, error) {
	rows, err := s.reader().QueryContext(ctx, `
		SELECT c.id, c.item_id, i.key, c.pr_id, p.pr_number, p.html_url, c.checked_sha, c.verdict, c.summary, c.details_json, c.checked_at
		FROM consistency_checks c
		JOIN items i ON i.id = c.item_id
		JOIN github_pull_requests p ON p.id = c.pr_id
		WHERE c.item_id = ?
		ORDER BY c.checked_at DESC, c.id DESC`, itemID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]ConsistencyCheck, 0)
	for rows.Next() {
		var c ConsistencyCheck
		if err := rows.Scan(&c.ID, &c.ItemID, &c.ItemKey, &c.PRID, &c.PRNumber, &c.PRURL, &c.CheckedSHA, &c.Verdict, &c.Summary, &c.DetailsJSON, &c.CheckedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AssuranceCacheFingerprint returns a compact snapshot signature of tables that affect AssuranceReport.
func (s *Store) AssuranceCacheFingerprint(ctx context.Context) (string, error) {
	var itemsSig, linksSig, revsSig, checksSig, prsSig, prLinksSig string
	err := s.reader().QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) || ':' || COALESCE(MAX(updated_at), '') || ':' || COALESCE(SUM(LENGTH(title) + LENGTH(body_md) + LENGTH(status) + LENGTH(component)), 0) FROM items),
			(SELECT COUNT(*) || ':' || COALESCE(MAX(id), 0) FROM item_links),
			(SELECT COUNT(*) || ':' || COALESCE(MAX(id), 0) FROM item_revisions),
			(SELECT COUNT(*) || ':' || COALESCE(MAX(id), 0) FROM consistency_checks),
			(SELECT COUNT(*) || ':' || COALESCE(MAX(id), 0) || ':' || COALESCE(MAX(synced_at), '') || ':' || COALESCE(SUM(LENGTH(ci_status) + LENGTH(state) + LENGTH(head_sha)), 0) FROM github_pull_requests),
			(SELECT COUNT(*) FROM item_pr_links)`).
		Scan(&itemsSig, &linksSig, &revsSig, &checksSig, &prsSig, &prLinksSig)
	if err != nil {
		return "", err
	}
	return itemsSig + "|" + linksSig + "|" + revsSig + "|" + checksSig + "|" + prsSig + "|" + prLinksSig, nil
}

// ListAllItemLinks fetches all item_links rows in a single batch query to avoid N+1 lookups.
func (s *Store) ListAllItemLinks(ctx context.Context) ([]ItemLink, error) {
	rows, err := s.reader().QueryContext(ctx, `
		SELECT l.id, l.source_id, si.key, l.target_id, ti.key, l.link_type, l.created_by, l.created_at
		FROM item_links l
		JOIN items si ON si.id = l.source_id
		JOIN items ti ON ti.id = l.target_id
		ORDER BY l.id ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	links := make([]ItemLink, 0)
	for rows.Next() {
		var l ItemLink
		if scanErr := rows.Scan(&l.ID, &l.SourceID, &l.SourceKey, &l.TargetID, &l.TargetKey, &l.LinkType, &l.CreatedBy, &l.CreatedAt); scanErr != nil {
			return nil, scanErr
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

// ListLatestConsistencyChecksByItem returns the latest ConsistencyCheck keyed by item_id in one query.
func (s *Store) ListLatestConsistencyChecksByItem(ctx context.Context) (map[string]ConsistencyCheck, error) {
	rows, err := s.reader().QueryContext(ctx, `
		SELECT c.id, c.item_id, i.key, c.pr_id, p.pr_number, p.html_url, c.checked_sha, c.verdict, c.summary, c.details_json, c.checked_at
		FROM consistency_checks c
		JOIN items i ON i.id = c.item_id
		JOIN github_pull_requests p ON p.id = c.pr_id
		ORDER BY c.checked_at DESC, c.id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]ConsistencyCheck)
	for rows.Next() {
		var c ConsistencyCheck
		if scanErr := rows.Scan(&c.ID, &c.ItemID, &c.ItemKey, &c.PRID, &c.PRNumber, &c.PRURL, &c.CheckedSHA, &c.Verdict, &c.Summary, &c.DetailsJSON, &c.CheckedAt); scanErr != nil {
			return nil, scanErr
		}
		if _, exists := out[c.ItemID]; !exists {
			out[c.ItemID] = c
		}
	}
	return out, rows.Err()
}

// ListLatestManualRevisionsByItem returns the timestamp of the latest manual revision (version > 1) keyed by item_id.
func (s *Store) ListLatestManualRevisionsByItem(ctx context.Context) (map[string]time.Time, error) {
	rows, err := s.reader().QueryContext(ctx, `
		SELECT ir.item_id, ir.created_at
		FROM item_revisions ir
		JOIN (
			SELECT item_id, MAX(version) AS max_ver
			FROM item_revisions
			WHERE version > 1
			GROUP BY item_id
		) m ON m.item_id = ir.item_id AND m.max_ver = ir.version`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]time.Time)
	for rows.Next() {
		var itemID string
		var createdAt time.Time
		if scanErr := rows.Scan(&itemID, &createdAt); scanErr != nil {
			return nil, scanErr
		}
		out[itemID] = createdAt.UTC()
	}
	return out, rows.Err()
}

// GetTraceMatrix は spec 一覧に上位 req・紐づく最新PR・最新整合性検証結果を一括クエリで結合して返す
func (s *Store) GetTraceMatrix(ctx context.Context) ([]TraceMatrixRow, error) {
	specs, err := s.ListItems(ctx, "spec", "", "")
	if err != nil {
		return nil, err
	}
	if len(specs) == 0 {
		return []TraceMatrixRow{}, nil
	}

	type reqInfo struct {
		key   string
		title string
	}
	parentReqBySpecID := make(map[string]reqInfo, len(specs))
	if reqRows, rErr := s.reader().QueryContext(ctx, `
		SELECT l.source_id, r.key, r.title
		FROM item_links l
		JOIN items r ON r.id = l.target_id
		WHERE l.link_type = 'derives_from' AND r.item_type = 'req'
		ORDER BY l.id ASC`); rErr == nil {
		for reqRows.Next() {
			var srcID, rk, rt string
			if reqRows.Scan(&srcID, &rk, &rt) == nil {
				if _, exists := parentReqBySpecID[srcID]; !exists {
					parentReqBySpecID[srcID] = reqInfo{key: rk, title: rt}
				}
			}
		}
		_ = reqRows.Close()
	}

	type checkWithCI struct {
		check    ConsistencyCheck
		ciStatus string
	}
	latestCheckBySpecID := make(map[string]checkWithCI, len(specs))
	if chkRows, cErr := s.reader().QueryContext(ctx, `
		SELECT c.id, c.item_id, i.key, c.pr_id, p.pr_number, p.html_url, p.ci_status, c.checked_sha, c.verdict, c.summary, c.details_json, c.checked_at
		FROM consistency_checks c
		JOIN items i ON i.id = c.item_id
		JOIN github_pull_requests p ON p.id = c.pr_id
		ORDER BY c.checked_at DESC, c.id DESC`); cErr == nil {
		for chkRows.Next() {
			var c ConsistencyCheck
			var ci string
			if chkRows.Scan(&c.ID, &c.ItemID, &c.ItemKey, &c.PRID, &c.PRNumber, &c.PRURL, &ci, &c.CheckedSHA, &c.Verdict, &c.Summary, &c.DetailsJSON, &c.CheckedAt) == nil {
				if _, exists := latestCheckBySpecID[c.ItemID]; !exists {
					latestCheckBySpecID[c.ItemID] = checkWithCI{check: c, ciStatus: ci}
				}
			}
		}
		_ = chkRows.Close()
	}

	type fallbackPR struct {
		id       int64
		number   int
		url      string
		ciStatus string
	}
	fallbackPRBySpecID := make(map[string]fallbackPR)
	if prRows, pErr := s.reader().QueryContext(ctx, `
		SELECT l.item_id, p.id, p.pr_number, p.html_url, p.ci_status
		FROM item_pr_links l
		JOIN github_pull_requests p ON p.id = l.pr_id
		ORDER BY p.updated_at_gh DESC`); pErr == nil {
		for prRows.Next() {
			var itemID string
			var fp fallbackPR
			if prRows.Scan(&itemID, &fp.id, &fp.number, &fp.url, &fp.ciStatus) == nil {
				if _, exists := fallbackPRBySpecID[itemID]; !exists {
					fallbackPRBySpecID[itemID] = fp
				}
			}
		}
		_ = prRows.Close()
	}

	out := make([]TraceMatrixRow, 0, len(specs))
	for _, sp := range specs {
		row := TraceMatrixRow{
			SpecID:    sp.ID,
			SpecKey:   sp.Key,
			SpecTitle: sp.Title,
			Component: sp.Component,
			Status:    sp.Status,
		}
		if rq, ok := parentReqBySpecID[sp.ID]; ok {
			row.ReqKey = rq.key
			row.ReqTitle = rq.title
		}
		if cw, ok := latestCheckBySpecID[sp.ID]; ok {
			c := cw.check
			row.LatestCheck = &c
			row.PRID = c.PRID
			row.PRNumber = c.PRNumber
			row.PRURL = c.PRURL
			row.CIStatus = cw.ciStatus
		} else if fp, ok := fallbackPRBySpecID[sp.ID]; ok {
			row.PRID = fp.id
			row.PRNumber = fp.number
			row.PRURL = fp.url
			row.CIStatus = fp.ciStatus
		}
		out = append(out, row)
	}
	return out, nil
}

// GetComponentStats はコンポーネント別の件数と整合性ステータスを集計する（ツリーマップ用）
func (s *Store) GetComponentStats(ctx context.Context) ([]ComponentStat, error) {
	items, err := s.ListItems(ctx, "", "", "")
	if err != nil {
		return nil, err
	}
	matrix, err := s.GetTraceMatrix(ctx)
	if err != nil {
		return nil, err
	}
	specVerdict := make(map[string]string, len(matrix))
	for _, m := range matrix {
		if m.LatestCheck != nil {
			specVerdict[m.SpecID] = m.LatestCheck.Verdict
		}
	}

	byComp := make(map[string]*ComponentStat)
	for _, it := range items {
		comp := CanonicalComponentBucket(it.Component)
		st, ok := byComp[comp]
		if !ok {
			st = &ComponentStat{Component: comp}
			byComp[comp] = st
		}
		st.TotalItems++
		switch it.ItemType {
		case "req":
			st.ReqCount++
		case "spec":
			st.SpecCount++
			switch specVerdict[it.ID] {
			case "consistent":
				st.Consistent++
			case "warning":
				st.Warning++
			case "inconsistent":
				st.Inconsistent++
			default:
				st.Unverified++
			}
		}
	}

	out := make([]ComponentStat, 0, len(byComp))
	for _, st := range byComp {
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool {
		iUn := out[i].Component == "(未分類)"
		jUn := out[j].Component == "(未分類)"
		if iUn != jUn {
			return !iUn
		}
		if out[i].TotalItems != out[j].TotalItems {
			return out[i].TotalItems > out[j].TotalItems
		}
		if out[i].SpecCount != out[j].SpecCount {
			return out[i].SpecCount > out[j].SpecCount
		}
		return out[i].Component < out[j].Component
	})
	return out, nil
}

// ImplJobs CRUD
func (s *Store) CreateImplJob(ctx context.Context, job ImplJob) (ImplJob, error) {
	if job.ID == "" {
		job.ID = uuid.NewString()
	}
	if job.Status == "" {
		job.Status = "queued"
	}
	if job.StartedBy == "" {
		job.StartedBy = "system"
	}
	now := time.Now().UTC()
	job.CreatedAt = now
	job.UpdatedAt = now
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO impl_jobs (id, item_id, mode, status, branch_name, pr_url, issue_url, log_text, started_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		job.ID, job.ItemID, job.Mode, job.Status, job.BranchName, job.PRURL, job.IssueURL, job.LogText, job.StartedBy, job.CreatedAt, job.UpdatedAt,
	)
	return job, err
}

func (s *Store) UpdateImplJob(ctx context.Context, job ImplJob) error {
	job.UpdatedAt = time.Now().UTC()
	_, err := s.DB.ExecContext(ctx, `
		UPDATE impl_jobs SET status=?, branch_name=?, pr_url=?, issue_url=?, log_text=?, updated_at=?
		WHERE id = ?`,
		job.Status, job.BranchName, job.PRURL, job.IssueURL, job.LogText, job.UpdatedAt, job.ID,
	)
	return err
}

func (s *Store) ListImplJobs(ctx context.Context, limit int) ([]ImplJob, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT j.id, j.item_id, i.key, j.mode, j.status, j.branch_name, j.pr_url, j.issue_url, j.log_text, j.started_by, j.created_at, j.updated_at
		FROM impl_jobs j
		JOIN items i ON i.id = j.item_id
		ORDER BY j.created_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]ImplJob, 0)
	for rows.Next() {
		var j ImplJob
		if err := rows.Scan(&j.ID, &j.ItemID, &j.ItemKey, &j.Mode, &j.Status, &j.BranchName, &j.PRURL, &j.IssueURL, &j.LogText, &j.StartedBy, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanItem(r rowScanner, it *Item) error {
	return r.Scan(
		&it.ID, &it.Key, &it.ItemType, &it.Title, &it.BodyMD, &it.Status, &it.Component,
		&it.Priority, &it.CreatedBy, &it.ApprovedBy, &it.ApprovedAt, &it.SourceRef,
		&it.MetadataJSON, &it.CreatedAt, &it.UpdatedAt,
	)
}

// @relation(SPEC-019)
// GetImplJob retrieves a single implementation runner job by ID.
func (s *Store) GetImplJob(ctx context.Context, id string) (ImplJob, error) {
	var j ImplJob
	err := s.DB.QueryRowContext(ctx, `
		SELECT j.id, j.item_id, i.key, j.mode, j.status, j.branch_name, j.pr_url, j.issue_url, j.log_text, j.started_by, j.created_at, j.updated_at
		FROM impl_jobs j
		JOIN items i ON i.id = j.item_id
		WHERE j.id = ?`, id,
	).Scan(&j.ID, &j.ItemID, &j.ItemKey, &j.Mode, &j.Status, &j.BranchName, &j.PRURL, &j.IssueURL, &j.LogText, &j.StartedBy, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ImplJob{}, ErrNotFound
	}
	return j, err
}

// @relation(SPEC-018)
// GetAppSetting retrieves a JSON-encoded persistent setting by key, returning ErrNotFound if absent.
func (s *Store) GetAppSetting(ctx context.Context, key string) (string, error) {
	var valueJSON string
	err := s.reader().QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, key).Scan(&valueJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return valueJSON, err
}

// @relation(SPEC-018)
// SetAppSetting upserts a JSON-encoded persistent setting by key.
func (s *Store) SetAppSetting(ctx context.Context, key, valueJSON string) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO app_settings (key, value_json, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET
			value_json = excluded.value_json,
			updated_at = CURRENT_TIMESTAMP`,
		key, valueJSON,
	)
	return err
}

// AssuranceSnapshot stores a lightweight point-in-time quality assurance measurement
// for time-series trend visualization.
type AssuranceSnapshot struct {
	ID              int64     `json:"id"`
	CommitSHA       string    `json:"commit_sha"`
	Source          string    `json:"source"`
	AssuranceScore  float64   `json:"assurance_score"`
	EARSValidSpecs  int       `json:"ears_valid_specs"`
	TotalSpecs      int       `json:"total_specs"`
	ImplCovered     int       `json:"impl_covered"`
	TestCovered     int       `json:"test_covered"`
	LiveTestsTotal  int       `json:"live_tests_total"`
	LiveTestsPassed int       `json:"live_tests_passed"`
	LiveTestsFailed int       `json:"live_tests_failed"`
	RecordedAt      time.Time `json:"recorded_at"`
}

// @relation(SPEC-010)
// RecordAssuranceSnapshot persists a new snapshot unless the latest stored snapshot
// has the exact same commit SHA and metric values (suppressing duplicate points).
func (s *Store) RecordAssuranceSnapshot(ctx context.Context, snap AssuranceSnapshot) (AssuranceSnapshot, bool, error) {
	if strings.TrimSpace(snap.Source) == "" {
		snap.Source = "live_verify"
	}
	snap.CommitSHA = strings.TrimSpace(snap.CommitSHA)
	if snap.RecordedAt.IsZero() {
		snap.RecordedAt = time.Now().UTC()
	}

	var latest AssuranceSnapshot
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, commit_sha, source, assurance_score, ears_valid_specs, total_specs,
		       impl_covered, test_covered, live_tests_total, live_tests_passed, live_tests_failed, recorded_at
		FROM assurance_snapshots
		ORDER BY id DESC
		LIMIT 1`,
	).Scan(
		&latest.ID, &latest.CommitSHA, &latest.Source, &latest.AssuranceScore,
		&latest.EARSValidSpecs, &latest.TotalSpecs, &latest.ImplCovered, &latest.TestCovered,
		&latest.LiveTestsTotal, &latest.LiveTestsPassed, &latest.LiveTestsFailed, &latest.RecordedAt,
	)
	if err == nil {
		if latest.CommitSHA == snap.CommitSHA &&
			latest.AssuranceScore == snap.AssuranceScore &&
			latest.EARSValidSpecs == snap.EARSValidSpecs &&
			latest.TotalSpecs == snap.TotalSpecs &&
			latest.ImplCovered == snap.ImplCovered &&
			latest.TestCovered == snap.TestCovered &&
			latest.LiveTestsTotal == snap.LiveTestsTotal &&
			latest.LiveTestsPassed == snap.LiveTestsPassed &&
			latest.LiveTestsFailed == snap.LiveTestsFailed {
			return latest, false, nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return AssuranceSnapshot{}, false, err
	}

	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO assurance_snapshots (
			commit_sha, source, assurance_score, ears_valid_specs, total_specs,
			impl_covered, test_covered, live_tests_total, live_tests_passed, live_tests_failed, recorded_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		snap.CommitSHA, snap.Source, snap.AssuranceScore, snap.EARSValidSpecs, snap.TotalSpecs,
		snap.ImplCovered, snap.TestCovered, snap.LiveTestsTotal, snap.LiveTestsPassed, snap.LiveTestsFailed, snap.RecordedAt,
	)
	if err != nil {
		return AssuranceSnapshot{}, false, err
	}
	id, err := res.LastInsertId()
	if err == nil {
		snap.ID = id
	}
	return snap, true, nil
}

// @relation(SPEC-010)
// ListAssuranceSnapshots returns up to limit recent snapshots ordered chronologically (oldest first).
func (s *Store) ListAssuranceSnapshots(ctx context.Context, limit int) ([]AssuranceSnapshot, error) {
	if limit <= 0 {
		limit = 30
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.reader().QueryContext(ctx, `
		SELECT id, commit_sha, source, assurance_score, ears_valid_specs, total_specs,
		       impl_covered, test_covered, live_tests_total, live_tests_passed, live_tests_failed, recorded_at
		FROM assurance_snapshots
		ORDER BY id DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]AssuranceSnapshot, 0)
	for rows.Next() {
		var sn AssuranceSnapshot
		if err := rows.Scan(
			&sn.ID, &sn.CommitSHA, &sn.Source, &sn.AssuranceScore,
			&sn.EARSValidSpecs, &sn.TotalSpecs, &sn.ImplCovered, &sn.TestCovered,
			&sn.LiveTestsTotal, &sn.LiveTestsPassed, &sn.LiveTestsFailed, &sn.RecordedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, sn)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// DiscoveryInsight represents a structured market/customer discovery record
// (either human-entered raw voice or automated AI market signal) traceable to STORY items.
type DiscoveryInsight struct {
	ID             string    `json:"id"`
	Key            string    `json:"key"`
	Title          string    `json:"title"`
	SourceType     string    `json:"source_type"`     // manual_voice | auto_market_signal
	InsightKind    string    `json:"insight_kind"`    // pain_point | opportunity | competitor | market_trend | customer_voice
	TargetPersona  string    `json:"target_persona"`  // required
	EvidenceSource string    `json:"evidence_source"` // required
	CompetitorName string    `json:"competitor_name,omitempty"`
	Severity       int       `json:"severity"` // 1 (critical) .. 5 (low)
	SummaryMD      string    `json:"summary_md"`
	Status         string    `json:"status"` // active | addressed | archived
	CreatedBy      string    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	LinkedStories  []string  `json:"linked_stories,omitempty"`
}

// DiscoveryTraceabilityGaps lists stories lacking supporting discovery evidence
// and high-priority active insights with no STORY created yet.
type DiscoveryTraceabilityGaps struct {
	UnlinkedStories                 []Item             `json:"unlinked_stories"`
	UnaddressedHighPriorityInsights []DiscoveryInsight `json:"unaddressed_high_priority_insights"`
}

func validateDiscoveryFields(in *DiscoveryInsight) error {
	in.Title = strings.TrimSpace(in.Title)
	in.SourceType = strings.TrimSpace(in.SourceType)
	in.InsightKind = strings.TrimSpace(in.InsightKind)
	in.TargetPersona = strings.TrimSpace(in.TargetPersona)
	in.EvidenceSource = strings.TrimSpace(in.EvidenceSource)
	in.CompetitorName = strings.TrimSpace(in.CompetitorName)
	in.Status = strings.TrimSpace(in.Status)
	in.CreatedBy = strings.TrimSpace(in.CreatedBy)

	if in.Title == "" {
		return fmt.Errorf("タイトル（title）は必須です")
	}
	if in.SourceType != "manual_voice" && in.SourceType != "auto_market_signal" {
		return fmt.Errorf("情報源区分（source_type）は manual_voice または auto_market_signal が必須です")
	}
	if in.InsightKind == "" {
		if in.SourceType == "auto_market_signal" {
			in.InsightKind = "market_trend"
		} else {
			in.InsightKind = "pain_point"
		}
	}
	switch in.InsightKind {
	case "pain_point", "opportunity", "competitor", "market_trend", "customer_voice":
	default:
		return fmt.Errorf("種別（insight_kind）が不正です: %s", in.InsightKind)
	}
	if in.TargetPersona == "" {
		return fmt.Errorf("対象ペルソナ（target_persona）は必須です")
	}
	if in.EvidenceSource == "" {
		return fmt.Errorf("根拠出典（evidence_source）は必須です")
	}
	if in.Severity < 1 || in.Severity > 5 {
		in.Severity = 3
	}
	if in.Status == "" {
		in.Status = "active"
	}
	switch in.Status {
	case "active", "addressed", "archived":
	default:
		return fmt.Errorf("ステータス（status）が不正です: %s", in.Status)
	}
	if in.CreatedBy == "" {
		in.CreatedBy = "user"
	}
	return nil
}

func (s *Store) nextInsightKeyTx(ctx context.Context, tx *sql.Tx) (string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT key FROM discovery_insights WHERE key LIKE 'INSIGHT-%'`)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	maxNum := 0
	for rows.Next() {
		var k string
		if err = rows.Scan(&k); err != nil {
			return "", err
		}
		numStr := strings.TrimPrefix(strings.ToUpper(k), "INSIGHT-")
		if n, convErr := strconv.Atoi(numStr); convErr == nil && n > maxNum {
			maxNum = n
		}
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	return fmt.Sprintf("INSIGHT-%03d", maxNum+1), nil
}

// CreateDiscoveryInsight validates schema guardrails and inserts a new discovery insight.
func (s *Store) CreateDiscoveryInsight(ctx context.Context, in DiscoveryInsight) (DiscoveryInsight, error) {
	if err := validateDiscoveryFields(&in); err != nil {
		return DiscoveryInsight{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return DiscoveryInsight{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if strings.TrimSpace(in.Key) == "" {
		in.Key, err = s.nextInsightKeyTx(ctx, tx)
		if err != nil {
			return DiscoveryInsight{}, err
		}
	} else {
		in.Key = strings.ToUpper(strings.TrimSpace(in.Key))
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now

	_, err = tx.ExecContext(ctx, `
		INSERT INTO discovery_insights (
			id, key, title, source_type, insight_kind, target_persona, evidence_source,
			competitor_name, severity, summary_md, status, created_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ID, in.Key, in.Title, in.SourceType, in.InsightKind, in.TargetPersona, in.EvidenceSource,
		in.CompetitorName, in.Severity, in.SummaryMD, in.Status, in.CreatedBy, in.CreatedAt, in.UpdatedAt,
	)
	if err != nil {
		return DiscoveryInsight{}, err
	}
	if err := tx.Commit(); err != nil {
		return DiscoveryInsight{}, err
	}
	in.LinkedStories = []string{}
	return in, nil
}

// UpdateDiscoveryInsight updates an existing discovery insight by Key while enforcing schema guardrails.
func (s *Store) UpdateDiscoveryInsight(ctx context.Context, in DiscoveryInsight) (DiscoveryInsight, error) {
	in.Key = strings.ToUpper(strings.TrimSpace(in.Key))
	if in.Key == "" {
		return DiscoveryInsight{}, fmt.Errorf("key is required")
	}
	if err := validateDiscoveryFields(&in); err != nil {
		return DiscoveryInsight{}, err
	}
	now := time.Now().UTC()
	res, err := s.DB.ExecContext(ctx, `
		UPDATE discovery_insights
		SET title=?, source_type=?, insight_kind=?, target_persona=?, evidence_source=?,
		    competitor_name=?, severity=?, summary_md=?, status=?, updated_at=?
		WHERE key = ?`,
		in.Title, in.SourceType, in.InsightKind, in.TargetPersona, in.EvidenceSource,
		in.CompetitorName, in.Severity, in.SummaryMD, in.Status, now, in.Key,
	)
	if err != nil {
		return DiscoveryInsight{}, err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return DiscoveryInsight{}, sql.ErrNoRows
	}
	return s.GetDiscoveryInsightByKey(ctx, in.Key)
}

// GetDiscoveryInsightByKey returns a single discovery insight with its linked STORY keys.
func (s *Store) GetDiscoveryInsightByKey(ctx context.Context, key string) (DiscoveryInsight, error) {
	var out DiscoveryInsight
	err := s.reader().QueryRowContext(ctx, `
		SELECT id, key, title, source_type, insight_kind, target_persona, evidence_source,
		       competitor_name, severity, summary_md, status, created_by, created_at, updated_at
		FROM discovery_insights
		WHERE key = ?`, strings.ToUpper(strings.TrimSpace(key)),
	).Scan(
		&out.ID, &out.Key, &out.Title, &out.SourceType, &out.InsightKind, &out.TargetPersona, &out.EvidenceSource,
		&out.CompetitorName, &out.Severity, &out.SummaryMD, &out.Status, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return DiscoveryInsight{}, err
	}
	rows, err := s.reader().QueryContext(ctx, `
		SELECT i.key
		FROM discovery_story_links l
		JOIN items i ON i.id = l.story_id
		WHERE l.insight_id = ?
		ORDER BY i.key`, out.ID)
	if err != nil {
		return DiscoveryInsight{}, err
	}
	defer func() { _ = rows.Close() }()
	out.LinkedStories = []string{}
	for rows.Next() {
		var sk string
		if err = rows.Scan(&sk); err != nil {
			return DiscoveryInsight{}, err
		}
		out.LinkedStories = append(out.LinkedStories, sk)
	}
	return out, rows.Err()
}

// ListDiscoveryInsights returns discovery insights filtered optionally by source_type and search text.
func (s *Store) ListDiscoveryInsights(ctx context.Context, sourceType, query string) ([]DiscoveryInsight, error) {
	var conds []string
	var args []any
	if st := strings.TrimSpace(sourceType); st != "" && st != "all" {
		conds = append(conds, "source_type = ?")
		args = append(args, st)
	}
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + q + "%"
		conds = append(conds, "(key LIKE ? OR title LIKE ? OR target_persona LIKE ? OR evidence_source LIKE ? OR summary_md LIKE ? OR competitor_name LIKE ?)")
		args = append(args, like, like, like, like, like, like)
	}
	sqlStr := `
		SELECT id, key, title, source_type, insight_kind, target_persona, evidence_source,
		       competitor_name, severity, summary_md, status, created_by, created_at, updated_at
		FROM discovery_insights`
	if len(conds) > 0 {
		sqlStr += " WHERE " + strings.Join(conds, " AND ")
	}
	sqlStr += " ORDER BY severity ASC, updated_at DESC, key ASC"

	rows, err := s.reader().QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]DiscoveryInsight, 0)
	byID := make(map[string]int)
	for rows.Next() {
		var it DiscoveryInsight
		if err = rows.Scan(
			&it.ID, &it.Key, &it.Title, &it.SourceType, &it.InsightKind, &it.TargetPersona, &it.EvidenceSource,
			&it.CompetitorName, &it.Severity, &it.SummaryMD, &it.Status, &it.CreatedBy, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		it.LinkedStories = []string{}
		byID[it.ID] = len(items)
		items = append(items, it)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	linkRows, err := s.reader().QueryContext(ctx, `
		SELECT l.insight_id, i.key
		FROM discovery_story_links l
		JOIN items i ON i.id = l.story_id
		ORDER BY i.key`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = linkRows.Close() }()
	for linkRows.Next() {
		var iid, skey string
		if err := linkRows.Scan(&iid, &skey); err != nil {
			return nil, err
		}
		if idx, ok := byID[iid]; ok {
			items[idx].LinkedStories = append(items[idx].LinkedStories, skey)
		}
	}
	return items, linkRows.Err()
}

// LinkInsightStory connects a discovery insight to an existing STORY item.
func (s *Store) LinkInsightStory(ctx context.Context, insightKey, storyKey, createdBy string) error {
	if strings.TrimSpace(createdBy) == "" {
		createdBy = "user"
	}
	var insightID string
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM discovery_insights WHERE key = ?`, strings.ToUpper(strings.TrimSpace(insightKey))).Scan(&insightID); err != nil {
		return fmt.Errorf("insight %s: %w", insightKey, err)
	}
	var storyID, itemType string
	if err := s.DB.QueryRowContext(ctx, `SELECT id, item_type FROM items WHERE key = ?`, strings.ToUpper(strings.TrimSpace(storyKey))).Scan(&storyID, &itemType); err != nil {
		return fmt.Errorf("story %s: %w", storyKey, err)
	}
	if itemType != "story" {
		return fmt.Errorf("%s は STORY ではありません (item_type=%s)", storyKey, itemType)
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO discovery_story_links (insight_id, story_id, created_by)
		VALUES (?, ?, ?)`, insightID, storyID, createdBy)
	if err != nil {
		return err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE discovery_insights SET status = 'addressed', updated_at = ? WHERE id = ? AND status = 'active'`, time.Now().UTC(), insightID)
	return nil
}

// UnlinkInsightStory removes a trace link between a discovery insight and a STORY item.
func (s *Store) UnlinkInsightStory(ctx context.Context, insightKey, storyKey string) error {
	var insightID, storyID string
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM discovery_insights WHERE key = ?`, strings.ToUpper(strings.TrimSpace(insightKey))).Scan(&insightID); err != nil {
		return err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM items WHERE key = ?`, strings.ToUpper(strings.TrimSpace(storyKey))).Scan(&storyID); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM discovery_story_links WHERE insight_id = ? AND story_id = ?`, insightID, storyID)
	return err
}

// GetDiscoveryTraceabilityGaps detects STORY items without supporting insight evidence
// and high-priority (severity <= 2) active insights without any linked STORY.
func (s *Store) GetDiscoveryTraceabilityGaps(ctx context.Context) (DiscoveryTraceabilityGaps, error) {
	gaps := DiscoveryTraceabilityGaps{
		UnlinkedStories:                 []Item{},
		UnaddressedHighPriorityInsights: []DiscoveryInsight{},
	}

	sRows, err := s.reader().QueryContext(ctx, `
		SELECT i.id, i.key, i.item_type, i.title, i.body_md, i.status, i.component, i.priority,
		       i.created_by, COALESCE(i.approved_by,''), i.approved_at, COALESCE(i.source_ref,''),
		       i.metadata_json, i.created_at, i.updated_at
		FROM items i
		WHERE i.item_type = 'story'
		  AND i.status != 'deprecated'
		  AND NOT EXISTS (SELECT 1 FROM discovery_story_links l WHERE l.story_id = i.id)
		ORDER BY i.priority ASC, i.key ASC`)
	if err != nil {
		return gaps, err
	}
	defer func() { _ = sRows.Close() }()
	for sRows.Next() {
		var it Item
		if err = scanItem(sRows, &it); err != nil {
			return gaps, err
		}
		gaps.UnlinkedStories = append(gaps.UnlinkedStories, it)
	}
	if err = sRows.Err(); err != nil {
		return gaps, err
	}

	iRows, err := s.reader().QueryContext(ctx, `
		SELECT d.id, d.key, d.title, d.source_type, d.insight_kind, d.target_persona, d.evidence_source,
		       d.competitor_name, d.severity, d.summary_md, d.status, d.created_by, d.created_at, d.updated_at
		FROM discovery_insights d
		WHERE d.status = 'active'
		  AND d.severity <= 2
		  AND NOT EXISTS (SELECT 1 FROM discovery_story_links l WHERE l.insight_id = d.id)
		ORDER BY d.severity ASC, d.key ASC`)
	if err != nil {
		return gaps, err
	}
	defer func() { _ = iRows.Close() }()
	for iRows.Next() {
		var ins DiscoveryInsight
		if err := iRows.Scan(
			&ins.ID, &ins.Key, &ins.Title, &ins.SourceType, &ins.InsightKind, &ins.TargetPersona, &ins.EvidenceSource,
			&ins.CompetitorName, &ins.Severity, &ins.SummaryMD, &ins.Status, &ins.CreatedBy, &ins.CreatedAt, &ins.UpdatedAt,
		); err != nil {
			return gaps, err
		}
		ins.LinkedStories = []string{}
		gaps.UnaddressedHighPriorityInsights = append(gaps.UnaddressedHighPriorityInsights, ins)
	}
	return gaps, iRows.Err()
}
