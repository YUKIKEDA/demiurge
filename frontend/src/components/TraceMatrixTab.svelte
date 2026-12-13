<script lang="ts">
  // @relation(SPEC-015)
  import { apiFetch, type GitHubRepo, type TraceMatrixRow } from '../lib/api';
  import { GLOSSARY } from '../lib/glossary';
  import {
    INITIAL_MATRIX_FILTER,
    extractReqOptions,
    filterMatrixRows,
    hasActiveMatrixFilter,
    parseMatrixDetails,
    resolveRowCIStatus,
    resolveRowVerdict,
    type MatrixCIFilter,
    type MatrixPRFilter,
    type MatrixVerdictFilter,
  } from '../lib/matrixFilter';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    onNotify: (msg: string) => void;
    onOpenSpec?: (key: string) => void;
  }
  let { onNotify, onOpenSpec }: Props = $props();

  let rows = $state<TraceMatrixRow[]>([]);
  let repos = $state<GitHubRepo[]>([]);
  let owner = $state('');
  let repoName = $state('');
  let defaultBranch = $state('main');
  let localPath = $state('');
  let selectedRow = $state<TraceMatrixRow | null>(null);

  // Multi-condition filter state (SPEC-015)
  let keyword = $state(INITIAL_MATRIX_FILTER.keyword);
  let reqKeyFilter = $state(INITIAL_MATRIX_FILTER.reqKey);
  let verdictFilter = $state<MatrixVerdictFilter>(INITIAL_MATRIX_FILTER.verdict);
  let ciFilter = $state<MatrixCIFilter>(INITIAL_MATRIX_FILTER.ciStatus);
  let prFilter = $state<MatrixPRFilter>(INITIAL_MATRIX_FILTER.prFilter);

  $effect(() => {
    loadMatrix();
    loadRepos();
  });

  export async function loadMatrix() {
    try {
      rows = await apiFetch<TraceMatrixRow[]>('/api/matrix');
    } catch (e) {
      onNotify('マトリクス取得失敗: ' + (e as Error).message);
    }
  }

  async function loadRepos() {
    try {
      repos = await apiFetch<GitHubRepo[]>('/api/github/repos');
    } catch {
      /* noop */
    }
  }

  async function addRepo() {
    if (!owner.trim() || !repoName.trim()) return onNotify('owner と repo を入力してください');
    try {
      await apiFetch('/api/github/repos', {
        method: 'POST',
        body: JSON.stringify({
          owner: owner.trim(),
          repo: repoName.trim(),
          default_branch: defaultBranch.trim() || 'main',
          local_path: localPath.trim(),
        }),
      });
      owner = '';
      repoName = '';
      localPath = '';
      onNotify('リポジトリを登録しました');
      loadRepos();
    } catch (e) {
      onNotify('登録失敗: ' + (e as Error).message);
    }
  }

  function resetFilters() {
    keyword = '';
    reqKeyFilter = '';
    verdictFilter = '';
    ciFilter = '';
    prFilter = '';
  }

  let reqOptions = $derived(extractReqOptions(rows));
  let activeFilter = $derived(
    hasActiveMatrixFilter({
      keyword,
      reqKey: reqKeyFilter,
      verdict: verdictFilter,
      ciStatus: ciFilter,
      prFilter,
    }),
  );
  let filteredRows = $derived(
    filterMatrixRows(rows, {
      keyword,
      reqKey: reqKeyFilter,
      verdict: verdictFilter,
      ciStatus: ciFilter,
      prFilter,
    }),
  );

  let drawerDetails = $derived(selectedRow ? parseMatrixDetails(selectedRow) : {});
</script>

<div class="header">
  <h2>
    <Icon name="git-branch" size={20} class="ico-muted" />
    {GLOSSARY.navMatrix.label}
    <HelpTooltip text={GLOSSARY.navMatrix.help} label="関連マトリクスの説明" align="left" />
  </h2>
  <button class="btn secondary" onclick={loadMatrix}>
    <Icon name="refresh" size={14} />
    更新
  </button>
</div>

<!-- Multi-condition filter bar (SPEC-015) -->
<div class="card matrix-filter-bar" role="region" aria-label="関連マトリクス絞り込み">
  <div class="matrix-filter-grid">
    <div class="search-wrap">
      <Icon name="search" size={14} class="search-ico" />
      <input
        type="text"
        bind:value={keyword}
        placeholder="キーワード検索 (SPEC / REQ / タイトル / コンポーネント)"
        aria-label="キーワード検索"
      />
    </div>
    <select bind:value={reqKeyFilter} aria-label="要件絞り込み">
      <option value="">すべての要件 (REQ)</option>
      {#each reqOptions as opt (opt.key)}
        <option value={opt.key}>{opt.key}{opt.title ? ` — ${opt.title}` : ''}</option>
      {/each}
      <option value="__unlinked__">REQ 未接続</option>
    </select>
    <select bind:value={verdictFilter} aria-label="総合判定フィルタ">
      <option value="">すべての総合判定</option>
      <option value="consistent">整合済</option>
      <option value="warning">要確認</option>
      <option value="inconsistent">不整合</option>
      <option value="unverified">未検証</option>
    </select>
    <select bind:value={ciFilter} aria-label="テスト・CIステータスフィルタ">
      <option value="">すべてのテスト/CI</option>
      <option value="success">PASS</option>
      <option value="failure">FAIL</option>
      <option value="pending">Pending</option>
      <option value="unknown">未実行 / 不明</option>
    </select>
    <select bind:value={prFilter} aria-label="PR有無フィルタ">
      <option value="">PR: すべて</option>
      <option value="has_pr">PR あり</option>
      <option value="local_only">ローカルのみ</option>
    </select>
  </div>
  <div class="matrix-filter-meta">
    <span class="badge neutral count-badge" data-testid="matrix-count-badge">
      表示 {filteredRows.length} / {rows.length} 件
    </span>
    <button
      type="button"
      class="btn ghost small"
      onclick={resetFilters}
      disabled={!activeFilter}
    >
      <Icon name="rotate-ccw" size={13} />
      条件リセット
    </button>
  </div>
</div>

<!-- Desktop / Mid-width Table with horizontal scroll + sticky key column -->
<div class="card table-card desktop-table-card">
  <div class="table-scroll">
    <table class="matrix-table">
      <thead>
        <tr>
          <th class="sticky-col">仕様 (SPEC)</th>
          <th>要件 (REQ)</th>
          <th>PR</th>
          <th>① 構造 (@relation)</th>
          <th>② 振る舞い (テスト/CI)</th>
          <th>③ 意味 (AI照合)</th>
          <th>総合</th>
        </tr>
      </thead>
      <tbody>
        {#if rows.length === 0}
          <tr><td colspan="7" class="muted">仕様がありません。</td></tr>
        {:else if filteredRows.length === 0}
          <tr><td colspan="7" class="muted">現在のフィルタ条件に一致する仕様はありません。</td></tr>
        {:else}
          {#each filteredRows as r (r.spec_key)}
            {@const det = parseMatrixDetails(r)}
            {@const ci = resolveRowCIStatus(r)}
            {@const sem = det.semantic}
            {@const v = resolveRowVerdict(r)}
            <tr class="clickable" onclick={() => (selectedRow = r)}>
              <td class="sticky-col spec-cell">
                {#if onOpenSpec}
                  <button
                    type="button"
                    class="btn ghost small spec-link-btn"
                    onclick={(e) => {
                      e.stopPropagation();
                      onOpenSpec(r.spec_key);
                    }}
                  >
                    <strong>{r.spec_key}</strong>
                    <span class="spec-title-text">{r.spec_title}</span>
                  </button>
                {:else}
                  <strong>{r.spec_key}</strong>
                  <span class="spec-title-text">{r.spec_title}</span>
                {/if}
              </td>
              <td><code>{r.req_key || '-'}</code></td>
              <td>
                {#if r.pr_number}
                  <a class="pr-link" href={r.pr_url} target="_blank" rel="noreferrer" onclick={(e) => e.stopPropagation()}>
                    <Icon name="git-pull-request" size={13} />
                    #{r.pr_number}
                  </a>
                {:else}
                  <span class="muted">local</span>
                {/if}
              </td>
              <td>
                {#if det.structural}
                  <span class="status-cell {det.structural.status === 'ok' ? 'ico-ok' : 'ico-warn'}">
                    <Icon name={det.structural.status === 'ok' ? 'check-circle' : 'alert-triangle'} size={14} />
                    {det.structural.status === 'ok' ? 'OK' : '警告'}
                  </span>
                {:else}
                  <span class="muted">未検証</span>
                {/if}
              </td>
              <td>
                {#if ci === 'success'}
                  <span class="status-cell ico-ok"><Icon name="check-circle" size={14} /> PASS</span>
                {:else if ci === 'failure'}
                  <span class="status-cell ico-ng"><Icon name="x-circle" size={14} /> FAIL</span>
                {:else if ci === 'pending'}
                  <span class="status-cell ico-warn"><Icon name="clock" size={14} /> Pending</span>
                {:else}
                  <span class="muted">-</span>
                {/if}
              </td>
              <td>
                {#if sem}
                  <span class="badge {sem.verdict === 'consistent' ? 'ok' : sem.verdict === 'inconsistent' ? 'ng' : 'warn'}">
                    {sem.verdict}
                  </span>
                {:else}
                  <span class="muted">-</span>
                {/if}
              </td>
              <td>
                <span class="badge {v === 'consistent' ? 'ok' : v === 'inconsistent' ? 'ng' : v === 'warning' ? 'warn' : 'neutral'}">
                  <Icon
                    name={v === 'consistent' ? 'check-circle' : v === 'inconsistent' ? 'x-circle' : v === 'warning' ? 'alert-triangle' : 'circle-dot'}
                    size={12}
                  />
                  {v === 'consistent' ? '整合済' : v === 'inconsistent' ? '不整合' : v === 'warning' ? '要確認' : '未検証'}
                </span>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
</div>

<!-- Narrow-screen Responsive Card Layout (<= 860px) -->
<div class="matrix-cards" aria-label="関連マトリクスカード一覧">
  {#if rows.length === 0}
    <div class="card muted">仕様がありません。</div>
  {:else if filteredRows.length === 0}
    <div class="card muted">現在のフィルタ条件に一致する仕様はありません。</div>
  {:else}
    {#each filteredRows as r (r.spec_key)}
      {@const det = parseMatrixDetails(r)}
      {@const ci = resolveRowCIStatus(r)}
      {@const sem = det.semantic}
      {@const v = resolveRowVerdict(r)}
      <div
        class="card matrix-card"
        role="button"
        tabindex="0"
        onclick={() => (selectedRow = r)}
        onkeydown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            selectedRow = r;
          }
        }}
      >
        <div class="matrix-card-head">
          <div class="matrix-card-keys">
            <strong>{r.spec_key}</strong>
            {#if r.req_key}
              <code class="req-pill">{r.req_key}</code>
            {/if}
            {#if r.component}
              <span class="badge neutral">{r.component}</span>
            {/if}
          </div>
          <span class="badge {v === 'consistent' ? 'ok' : v === 'inconsistent' ? 'ng' : v === 'warning' ? 'warn' : 'neutral'}">
            {v === 'consistent' ? '整合済' : v === 'inconsistent' ? '不整合' : v === 'warning' ? '要確認' : '未検証'}
          </span>
        </div>
        <div class="matrix-card-title">{r.spec_title}</div>
        <div class="matrix-card-grid">
          <div class="mc-item">
            <span class="mc-lbl">PR</span>
            {#if r.pr_number}
              <a class="pr-link" href={r.pr_url} target="_blank" rel="noreferrer" onclick={(e) => e.stopPropagation()}>
                #{r.pr_number}
              </a>
            {:else}
              <span class="muted">local</span>
            {/if}
          </div>
          <div class="mc-item">
            <span class="mc-lbl">① 構造</span>
            <span>{det.structural ? (det.structural.status === 'ok' ? 'OK' : '警告') : '未検証'}</span>
          </div>
          <div class="mc-item">
            <span class="mc-lbl">② テスト/CI</span>
            <span>{ci === 'success' ? 'PASS' : ci === 'failure' ? 'FAIL' : ci === 'pending' ? 'Pending' : '-'}</span>
          </div>
          <div class="mc-item">
            <span class="mc-lbl">③ AI照合</span>
            <span>{sem ? sem.verdict : '-'}</span>
          </div>
        </div>
        {#if onOpenSpec}
          <div class="matrix-card-foot">
            <button
              type="button"
              class="btn ghost small"
              onclick={(e) => {
                e.stopPropagation();
                onOpenSpec(r.spec_key);
              }}
            >
              <Icon name="external-link" size={12} />
              仕様詳細を開く
            </button>
          </div>
        {/if}
      </div>
    {/each}
  {/if}
</div>

<div class="card">
  <h3 class="mt-0 section-h3">
    <Icon name="git-branch" size={15} class="ico-muted" />
    GitHub 監視リポジトリ設定（ETag Polling対象）
  </h3>
  <div class="grid-4">
    <input type="text" bind:value={owner} placeholder="owner" />
    <input type="text" bind:value={repoName} placeholder="repo" />
    <input type="text" bind:value={defaultBranch} placeholder="main" />
    <input type="text" bind:value={localPath} placeholder="ローカルGitパス (任意)" />
  </div>
  <div class="row-actions">
    <button class="btn secondary" onclick={addRepo}>
      <Icon name="plus" size={14} />
      リポジトリ登録
    </button>
  </div>
  <div class="mt-8 muted">
    {#if repos.length === 0}
      登録済みリポジトリはありません。
    {:else}
      {#each repos as rp (rp.id)}
        <div>• <code>{rp.owner}/{rp.repo}</code> ({rp.default_branch}) {rp.local_path ? `— local: ${rp.local_path}` : ''}</div>
      {/each}
    {/if}
  </div>
</div>

{#if selectedRow}
  <div class="drawer-backdrop" role="presentation" onclick={() => (selectedRow = null)}></div>
  <div class="drawer">
    <div class="drawer-header">
      <h3 class="mt-0 mb-0">{selectedRow.spec_key} 整合性検証詳細</h3>
      <button class="btn ghost small" onclick={() => (selectedRow = null)}>
        <Icon name="x" size={14} />
        閉じる
      </button>
    </div>
    <div class="drawer-body">
      {#if !selectedRow.latest_check}
        <p class="muted">この仕様に紐づく検証結果はまだありません。</p>
      {:else}
        <p><strong>対象仕様:</strong> {selectedRow.spec_key} — {selectedRow.spec_title}</p>
        <p>
          <strong>検証SHA:</strong> <code>{selectedRow.latest_check.checked_sha}</code> /
          <strong>総合判定:</strong>
          <span class="badge {selectedRow.latest_check.verdict === 'consistent' ? 'ok' : selectedRow.latest_check.verdict === 'inconsistent' ? 'ng' : 'warn'}">
            {selectedRow.latest_check.verdict}
          </span>
        </p>
        <p>{selectedRow.latest_check.summary}</p>

        {#if drawerDetails.structural}
          <h4>① 構造検証 (@relation)</h4>
          <p>{drawerDetails.structural.summary}</p>
          <p class="muted" style="font-size:12px;">
            実装: {(drawerDetails.structural.impl_files || []).join(', ') || 'なし'}<br />
            テスト: {(drawerDetails.structural.test_files || []).join(', ') || 'なし'}
          </p>
        {/if}

        {#if drawerDetails.behavioral}
          <h4>② 振る舞い検証 (テスト / CI)</h4>
          <p>{drawerDetails.behavioral.summary}</p>
          {#if drawerDetails.behavioral.checks?.length}
            <ul>
              {#each drawerDetails.behavioral.checks as c (c.name)}
                <li>{c.name}: <strong>{c.conclusion || c.status}</strong></li>
              {/each}
            </ul>
          {/if}
        {/if}

        {#if drawerDetails.semantic}
          <h4>③ 意味的検証 (AI エビデンス照合)</h4>
          {#each drawerDetails.semantic.ac_checks || [] as ac (ac.ac_id)}
            <div class="q-block">
              <div><strong>{ac.ac_id}</strong> <span class="badge {ac.status === 'pass' ? 'ok' : 'ng'}">{ac.status}</span></div>
              <div class="muted" style="font-size:12px;">根拠: <code>{ac.file}:{ac.line || 0}</code> / テスト: <code>{ac.test_func || '-'}</code></div>
              <div style="margin-top:4px;">{ac.reason}</div>
            </div>
          {/each}
          {#if drawerDetails.semantic.undocumented_changes?.length}
            <h4>仕様未記載の変更検知（逆方向チェック）</h4>
            <ul>
              {#each drawerDetails.semantic.undocumented_changes as u, idx (idx)}
                <li><span class="badge warn">未記載</span> {u}</li>
              {/each}
            </ul>
          {/if}
        {/if}
      {/if}
    </div>
  </div>
{/if}

<style>
  .matrix-filter-bar {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px 14px;
    margin-bottom: 14px;
  }
  .matrix-filter-grid {
    display: grid;
    grid-template-columns: minmax(200px, 1.8fr) repeat(4, minmax(120px, 1fr));
    gap: 8px;
    align-items: center;
  }
  @media (max-width: 1120px) {
    .matrix-filter-grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .matrix-filter-grid .search-wrap {
      grid-column: 1 / -1;
    }
  }
  @media (max-width: 600px) {
    .matrix-filter-grid {
      grid-template-columns: 1fr;
    }
  }
  .matrix-filter-meta {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .count-badge {
    font-family: var(--mono);
    font-size: 11.5px;
  }
  .table-card {
    padding: 0;
    overflow: hidden;
  }
  .table-scroll {
    width: 100%;
    overflow-x: auto;
  }
  .matrix-table {
    width: 100%;
    min-width: 820px;
    border-collapse: separate;
    border-spacing: 0;
  }
  .table-card th,
  .table-card td {
    padding: 10px 14px;
    white-space: nowrap;
  }
  .table-card .sticky-col {
    position: sticky;
    left: 0;
    z-index: 2;
    background: var(--panel);
    box-shadow: 2px 0 8px rgba(0, 0, 0, 0.24);
    max-width: 340px;
  }
  .table-card thead .sticky-col {
    z-index: 3;
    background: var(--bg-elev);
  }
  tbody tr.clickable:hover td {
    background: #1c2432;
    cursor: pointer;
  }
  tbody tr.clickable:hover .sticky-col {
    background: #1c2432;
  }
  .spec-cell {
    white-space: normal;
  }
  .spec-link-btn {
    padding: 2px 4px;
    text-align: left;
    display: inline-flex;
    align-items: baseline;
    gap: 6px;
    max-width: 310px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .spec-title-text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .status-cell {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12.5px;
    font-weight: 600;
  }
  .pr-link {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .matrix-cards {
    display: none;
    flex-direction: column;
    gap: 10px;
    margin-bottom: 14px;
  }
  .matrix-card {
    display: flex;
    flex-direction: column;
    gap: 8px;
    cursor: pointer;
    margin-bottom: 0;
  }
  .matrix-card:hover {
    border-color: var(--border-strong);
  }
  .matrix-card-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .matrix-card-keys {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .req-pill {
    font-size: 11px;
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .matrix-card-title {
    font-size: 13px;
    line-height: 1.45;
    color: var(--text);
  }
  .matrix-card-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 6px 10px;
    padding-top: 6px;
    border-top: 1px solid var(--border);
    font-size: 12px;
  }
  .mc-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 6px;
  }
  .mc-lbl {
    color: var(--muted);
    font-size: 11px;
  }
  .matrix-card-foot {
    display: flex;
    justify-content: flex-end;
    padding-top: 4px;
  }
  @media (max-width: 860px) {
    .desktop-table-card {
      display: none;
    }
    .matrix-cards {
      display: flex;
    }
  }
  .section-h3 {
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .drawer-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
    z-index: 40;
  }
  .drawer {
    position: fixed;
    top: 0;
    right: 0;
    width: min(560px, 92vw);
    height: 100vh;
    background: var(--panel);
    border-left: 1px solid var(--border);
    z-index: 50;
    display: flex;
    flex-direction: column;
  }
  .drawer-header {
    padding: 16px 20px;
    border-bottom: 1px solid var(--border);
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .drawer-body {
    padding: 20px;
    overflow-y: auto;
    flex: 1;
  }
</style>
