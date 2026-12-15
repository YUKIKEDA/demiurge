-- コアグラフ: ユーザーストーリー(story) / 要件(req) / 仕様(spec) / ADR(adr) / タスク(task) / 任意要求(need)
CREATE TABLE IF NOT EXISTS items (
    id            TEXT PRIMARY KEY,
    key           TEXT NOT NULL UNIQUE,
    item_type     TEXT NOT NULL CHECK (item_type IN ('need', 'story', 'req', 'spec', 'adr', 'task')),
    title         TEXT NOT NULL,
    body_md       TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL CHECK (status IN ('intake', 'grilling', 'draft', 'approved', 'in_progress', 'done', 'deprecated')),
    component     TEXT NOT NULL DEFAULT '',
    priority      INTEGER NOT NULL DEFAULT 3,
    created_by    TEXT NOT NULL,
    approved_by   TEXT,
    approved_at   DATETIME,
    source_ref    TEXT,
    metadata_json TEXT NOT NULL DEFAULT '{}',
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_items_type_status ON items(item_type, status);
CREATE INDEX IF NOT EXISTS idx_items_component ON items(component);

-- 正式キー採番シーケンス（REQ-001, SPEC-001 等をトランザクション内で安全に連番採番）
CREATE TABLE IF NOT EXISTS key_sequences (
    item_type TEXT PRIMARY KEY CHECK (item_type IN ('need', 'story', 'req', 'spec', 'adr', 'task')),
    next_val  INTEGER NOT NULL DEFAULT 1
);

INSERT OR IGNORE INTO key_sequences(item_type, next_val) VALUES
    ('need',  1),
    ('story', 1),
    ('req',   1),
    ('spec', 1),
    ('adr',  1),
    ('task', 1);

-- FTS5 全文検索（trigramトークナイザで日本語部分一致・類似仕様抽出に対応）
CREATE VIRTUAL TABLE IF NOT EXISTS items_fts USING fts5(
    key,
    title,
    body_md,
    content='items',
    content_rowid='rowid',
    tokenize='trigram'
);

CREATE TRIGGER IF NOT EXISTS items_ai AFTER INSERT ON items BEGIN
    INSERT INTO items_fts(rowid, key, title, body_md) VALUES (new.rowid, new.key, new.title, new.body_md);
END;

CREATE TRIGGER IF NOT EXISTS items_ad AFTER DELETE ON items BEGIN
    INSERT INTO items_fts(items_fts, rowid, key, title, body_md) VALUES ('delete', old.rowid, old.key, old.title, old.body_md);
END;

CREATE TRIGGER IF NOT EXISTS items_au AFTER UPDATE ON items BEGIN
    INSERT INTO items_fts(items_fts, rowid, key, title, body_md) VALUES ('delete', old.rowid, old.key, old.title, old.body_md);
    INSERT INTO items_fts(rowid, key, title, body_md) VALUES (new.rowid, new.key, new.title, new.body_md);
END;

-- ノード間リンク（DAG: 自己参照を禁止し、アプリ層で循環も防御）
CREATE TABLE IF NOT EXISTS item_links (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    source_id  TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    target_id  TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    link_type  TEXT NOT NULL CHECK (link_type IN ('derives_from', 'decided_by', 'conflicts_with', 'relates_to')),
    created_by TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (source_id != target_id),
    UNIQUE(source_id, target_id, link_type)
);

CREATE INDEX IF NOT EXISTS idx_item_links_source ON item_links(source_id);
CREATE INDEX IF NOT EXISTS idx_item_links_target ON item_links(target_id);

-- AI Grill セッション & メッセージ
CREATE TABLE IF NOT EXISTS grill_sessions (
    id                  TEXT PRIMARY KEY,
    root_item_id        TEXT REFERENCES items(id) ON DELETE SET NULL,
    raw_input           TEXT NOT NULL,
    phase               TEXT NOT NULL CHECK (phase IN ('triage', 'grilling', 'drafting', 'completed', 'aborted')),
    turn_count          INTEGER NOT NULL DEFAULT 0,
    open_questions_json TEXT NOT NULL DEFAULT '[]',
    proposed_split_json TEXT NOT NULL DEFAULT '[]',
    started_by          TEXT NOT NULL,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS grill_messages (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id TEXT NOT NULL REFERENCES grill_sessions(id) ON DELETE CASCADE,
    role       TEXT NOT NULL CHECK (role IN ('user', 'assistant', 'system')),
    author     TEXT NOT NULL,
    content    TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_grill_messages_session ON grill_messages(session_id, id);

-- GitHub Polling & 整合性検証
CREATE TABLE IF NOT EXISTS github_repos (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    owner          TEXT NOT NULL,
    repo           TEXT NOT NULL,
    default_branch TEXT NOT NULL DEFAULT 'main',
    local_path     TEXT NOT NULL DEFAULT '',
    last_etag      TEXT NOT NULL DEFAULT '',
    last_polled_at DATETIME,
    UNIQUE(owner, repo)
);

CREATE TABLE IF NOT EXISTS github_pull_requests (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    repo_id       INTEGER NOT NULL REFERENCES github_repos(id) ON DELETE CASCADE,
    pr_number     INTEGER NOT NULL,
    title         TEXT NOT NULL,
    body          TEXT NOT NULL DEFAULT '',
    html_url      TEXT NOT NULL,
    state         TEXT NOT NULL CHECK (state IN ('open', 'closed', 'merged')),
    head_sha      TEXT NOT NULL,
    ci_status     TEXT NOT NULL DEFAULT 'unknown',
    updated_at_gh DATETIME NOT NULL,
    synced_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(repo_id, pr_number)
);

CREATE TABLE IF NOT EXISTS item_pr_links (
    item_id         TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    pr_id           INTEGER NOT NULL REFERENCES github_pull_requests(id) ON DELETE CASCADE,
    relation_source TEXT NOT NULL CHECK (relation_source IN ('pr_body', 'code_tag', 'manual')),
    PRIMARY KEY (item_id, pr_id)
);

CREATE TABLE IF NOT EXISTS consistency_checks (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id      TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    pr_id        INTEGER NOT NULL REFERENCES github_pull_requests(id) ON DELETE CASCADE,
    checked_sha  TEXT NOT NULL,
    verdict      TEXT NOT NULL CHECK (verdict IN ('consistent', 'warning', 'inconsistent')),
    summary      TEXT NOT NULL,
    details_json TEXT NOT NULL DEFAULT '{}',
    checked_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_consistency_checks_item ON consistency_checks(item_id, checked_at DESC);

CREATE TABLE IF NOT EXISTS item_revisions (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id     TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    version     INTEGER NOT NULL,
    title       TEXT NOT NULL,
    body_md     TEXT NOT NULL,
    status      TEXT NOT NULL,
    changed_by  TEXT NOT NULL,
    change_note TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(item_id, version)
);

-- ハイブリッド実装ランナージョブ履歴
CREATE TABLE IF NOT EXISTS impl_jobs (
    id          TEXT PRIMARY KEY,
    item_id     TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    mode        TEXT NOT NULL CHECK (mode IN ('local', 'github')),
    status      TEXT NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    branch_name TEXT NOT NULL DEFAULT '',
    pr_url      TEXT NOT NULL DEFAULT '',
    issue_url   TEXT NOT NULL DEFAULT '',
    log_text    TEXT NOT NULL DEFAULT '',
    started_by  TEXT NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_impl_jobs_item ON impl_jobs(item_id, created_at DESC);

-- アプリケーション永続設定（シークレットは保存しない）
CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT PRIMARY KEY,
    value_json TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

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
