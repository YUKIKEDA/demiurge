<script lang="ts">
  import { apiFetch, type GitHubRepo, type TraceMatrixRow, type VerificationDetails } from '../lib/api';
  import { GLOSSARY } from '../lib/glossary';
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

  function parseDetails(row: TraceMatrixRow): VerificationDetails {
    if (!row.latest_check?.details_json) return {};
    try {
      return JSON.parse(row.latest_check.details_json) as VerificationDetails;
    } catch {
      return {};
    }
  }

  let drawerDetails = $derived(selectedRow ? parseDetails(selectedRow) : {});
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

<div class="card table-card">
  <table>
    <thead>
      <tr>
        <th>要件 (REQ)</th>
        <th>仕様 (SPEC)</th>
        <th>PR</th>
        <th>① 構造 (@relation)</th>
        <th>② 振る舞い (テスト/CI)</th>
        <th>③ 意味 (AI照合)</th>
        <th>総合</th>
      </tr>
    </thead>
    <tbody>
      {#if rows.length === 0}
        <tr><td colspan="7" class="muted">仕様(spec)がありません。</td></tr>
      {:else}
        {#each rows as r (r.spec_key)}
          {@const det = parseDetails(r)}
          {@const ci = r.ci_status || det.behavioral?.status || 'unknown'}
          {@const sem = det.semantic}
          {@const v = r.latest_check?.verdict}
          <tr class="clickable" onclick={() => (selectedRow = r)}>
            <td><code>{r.req_key || '-'}</code></td>
            <td>
              {#if onOpenSpec}
                <button
                  type="button"
                  class="btn ghost small"
                  style="padding:1px 4px; text-align:left;"
                  onclick={(e) => {
                    e.stopPropagation();
                    onOpenSpec(r.spec_key);
                  }}
                >
                  <strong>{r.spec_key}</strong> {r.spec_title}
                </button>
              {:else}
                <strong>{r.spec_key}</strong> {r.spec_title}
              {/if}
            </td>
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
  .table-card {
    padding: 0;
    overflow: hidden;
  }
  .table-card th,
  .table-card td {
    padding: 10px 14px;
  }
  tbody tr.clickable:hover {
    background: rgba(255, 255, 255, 0.03);
    cursor: pointer;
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
