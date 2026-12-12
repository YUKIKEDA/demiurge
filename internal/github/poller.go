package github

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"demiurge/internal/db"
)

type verifyJob struct {
	repoID   int64
	prNumber int
	headSHA  string
}

type Poller struct {
	Store       *db.Store
	API         API
	Interval    time.Duration
	Workers     int
	OnPRUpdated func(ctx context.Context, repoID int64, prNumber int, headSHA string)

	pollMu   sync.Mutex
	queue    chan verifyJob
	inflight sync.Map // key: "repoID:prNumber:sha"
	once     sync.Once
}

func (p *Poller) initWorkers(ctx context.Context) {
	p.once.Do(func() {
		w := p.Workers
		if w <= 0 {
			w = 2
		}
		p.queue = make(chan verifyJob, 64)
		for i := 0; i < w; i++ {
			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case job := <-p.queue:
						key := fmt.Sprintf("%d:%d:%s", job.repoID, job.prNumber, job.headSHA)
						if p.OnPRUpdated != nil {
							p.OnPRUpdated(ctx, job.repoID, job.prNumber, job.headSHA)
						}
						p.inflight.Delete(key)
					}
				}
			}()
		}
	})
}

func (p *Poller) enqueue(ctx context.Context, repoID int64, prNumber int, headSHA string) {
	if p.OnPRUpdated == nil {
		return
	}
	p.initWorkers(ctx)
	key := fmt.Sprintf("%d:%d:%s", repoID, prNumber, headSHA)
	if _, loaded := p.inflight.LoadOrStore(key, struct{}{}); loaded {
		return
	}
	select {
	case p.queue <- verifyJob{repoID: repoID, prNumber: prNumber, headSHA: headSHA}:
	default:
		p.inflight.Delete(key)
		log.Printf("[poller] verify queue full, skipping PR #%d", prNumber)
	}
}

func (p *Poller) Start(ctx context.Context) {
	p.initWorkers(ctx)
	interval := p.Interval
	if interval <= 0 {
		interval = 120 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	p.PollAll(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.PollAll(ctx)
		}
	}
}

// PollAll は全リポジトリのPR更新とpending中CIの再確認を排他制御付きで実行する
func (p *Poller) PollAll(ctx context.Context) {
	if !p.pollMu.TryLock() {
		log.Printf("[poller] sync already in progress, skipping overlapping call")
		return
	}
	defer p.pollMu.Unlock()

	if p.API == nil {
		return
	}
	repos, err := p.Store.ListGitHubRepos(ctx)
	if err != nil {
		log.Printf("[poller] query repos error: %v", err)
		return
	}

	for _, r := range repos {
		if err := p.pollRepo(ctx, r); err != nil {
			log.Printf("[poller] %s/%s error: %v", r.Owner, r.Repo, err)
		}
		if err := p.pollPendingCI(ctx, r); err != nil {
			log.Printf("[poller] %s/%s pending CI check error: %v", r.Owner, r.Repo, err)
		}
	}
}

func (p *Poller) pollRepo(ctx context.Context, r db.GitHubRepo) error {
	prs, newETag, notModified, err := p.API.ListPullRequests(ctx, r.Owner, r.Repo, r.LastETag)
	if err != nil {
		return err
	}
	if notModified {
		_, _ = p.Store.DB.ExecContext(ctx, `UPDATE github_repos SET last_polled_at = CURRENT_TIMESTAMP WHERE id = ?`, r.ID)
		return nil
	}

	for _, pr := range prs {
		var prevSHA string
		_ = p.Store.DB.QueryRowContext(ctx,
			`SELECT head_sha FROM github_pull_requests WHERE repo_id = ? AND pr_number = ?`,
			r.ID, pr.Number,
		).Scan(&prevSHA)

		_, err := p.Store.DB.ExecContext(ctx, `
			INSERT INTO github_pull_requests (repo_id, pr_number, title, body, html_url, state, head_sha, updated_at_gh, synced_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT(repo_id, pr_number) DO UPDATE SET
				title = excluded.title,
				body = excluded.body,
				state = excluded.state,
				head_sha = excluded.head_sha,
				ci_status = CASE WHEN github_pull_requests.head_sha != excluded.head_sha THEN 'unknown' ELSE github_pull_requests.ci_status END,
				updated_at_gh = excluded.updated_at_gh,
				synced_at = CURRENT_TIMESTAMP`,
			r.ID, pr.Number, pr.Title, pr.Body, pr.HTMLURL, pr.State, pr.HeadSHA, pr.UpdatedAt,
		)
		if err != nil {
			log.Printf("[poller] upsert PR #%d failed: %v", pr.Number, err)
			continue
		}

		if prevSHA != pr.HeadSHA {
			p.enqueue(ctx, r.ID, pr.Number, pr.HeadSHA)
		}
	}

	_, _ = p.Store.DB.ExecContext(ctx,
		`UPDATE github_repos SET last_etag = ?, last_polled_at = CURRENT_TIMESTAMP WHERE id = ?`,
		newETag, r.ID,
	)
	return nil
}

// @relation(SPEC-005)
// pollPendingCI は head_sha 不変でも ci_status が pending/unknown のオープンPRを再確認する
func (p *Poller) pollPendingCI(ctx context.Context, r db.GitHubRepo) error {
	rows, err := p.Store.DB.QueryContext(ctx, `
		SELECT id, pr_number, head_sha, ci_status
		FROM github_pull_requests
		WHERE repo_id = ? AND state = 'open' AND ci_status IN ('pending', 'unknown')`, r.ID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	type pendingPR struct {
		id       int64
		prNumber int
		headSHA  string
		ciStatus string
	}
	var list []pendingPR
	for rows.Next() {
		var item pendingPR
		if err := rows.Scan(&item.id, &item.prNumber, &item.headSHA, &item.ciStatus); err == nil {
			list = append(list, item)
		}
	}

	for _, item := range list {
		ci, err := p.API.GetCommitCIStatus(ctx, r.Owner, r.Repo, item.headSHA)
		if err != nil {
			log.Printf("[poller] CI check %s/%s#%d failed: %v", r.Owner, r.Repo, item.prNumber, err)
			continue
		}
		if ci.Status != item.ciStatus {
			_, _ = p.Store.DB.ExecContext(ctx, `UPDATE github_pull_requests SET ci_status = ?, synced_at = CURRENT_TIMESTAMP WHERE id = ?`, ci.Status, item.id)
			if ci.Status == "success" || ci.Status == "failure" {
				p.enqueue(ctx, r.ID, item.prNumber, item.headSHA)
			}
		}
	}
	return nil
}
