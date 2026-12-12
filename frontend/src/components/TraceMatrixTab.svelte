<script lang="ts">
  import { apiFetch, type GitHubRepo, type TraceMatrixRow, type VerificationDetails } from '../lib/api';

  interface Props {
    onNotify: (msg: string) => void;
  }
  let { onNotify }: Props = $props();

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
    } catch { /* noop */ }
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
  <h2>トレーサビリティマトリクス（3段階整合性検証）</h2>
  <button class="btn secondary" onclick={loadMatrix}>更新</button>
</div>

<div class="card">
  <table>
    <thead>
      <tr>
        <th>要件 (REQ)</th>
        <th>仕様 (SPEC)</th>
        <th>PR</th>
        <th>① 構造 (@relation)</th>
        <th>② 振る舞い (CI)</th>
        <th>③ 意味 (AI照合)</th>
        <th>総合</th>
      </tr>
    </thead>
    <tbody>
      {#if rows.length === 0}
        <tr><td colspan="7" class="muted">仕様(spec)がありません。</td></tr>
      {:else}
        {#each rows as r}
          {@const det = parseDetails(r)}
          {@const ci = r.ci_status || det.behavioral?.status || 'unknown'}
          {@const sem = det.semantic}
          {@const v = r.latest_check?.verdict}
          <tr class="clickable" onclick={() => (selectedRow = r)}>
            <td>{r.req_key || '-'}</td>
            <td><strong>{r.spec_key}</strong> {r.spec_title}</td>
            <td>
              {#if r.pr_number}
                <a href={r.pr_url} target="_blank" onclick={(e) => e.stopPropagation()}>#{r.pr_number}</a>
              {:else}-{/if}
            </td>
            <td>
              {#if det.structural}
                <span class="badge {det.structural.status === 'ok' ? 'ok' : 'warn'}">{det.structural.status === 'ok' ? 'OK' : '警告'}</span>
              {:else}<span class="badge neutral">未検証</span>{/if}
            </td>
            <td>
              <span class="badge {ci === 'success' ? 'ok' : ci === 'failure' ? 'ng' : ci === 'pending' ? 'warn' : 'neutral'}">
                {ci === 'success' ? 'CI Pass' : ci === 'failure' ? 'CI Fail' : ci === 'pending' ? 'Pending' : '-'}
              </span>
            </td>
            <td>
              {#if sem}
                <span class="badge {sem.verdict === 'consistent' ? 'ok' : sem.verdict === 'inconsistent' ? 'ng' : 'warn'}">{sem.verdict}</span>
              {:else}<span class="badge neutral">-</span>{/if}
            </td>
            <td>
              <span class="badge {v === 'consistent' ? 'ok' : v === 'inconsistent' ? 'ng' : v === 'warning' ? 'warn' : 'neutral'}">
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
  <h3 class="mt-0">GitHub 監視リポジトリ設定（ETag Polling対象）</h3>
  <div class="grid-4">
    <input type="text" bind:value={owner} placeholder="owner" />
    <input type="text" bind:value={repoName} placeholder="repo" />
    <input type="text" bind:value={defaultBranch} placeholder="main" />
    <input type="text" bind:value={localPath} placeholder="ローカルGitパス (任意)" />
  </div>
  <div class="row-actions">
    <button class="btn secondary" onclick={addRepo}>リポジトリ登録</button>
  </div>
  <div class="mt-8 muted">
    {#if repos.length === 0}
      登録済みリポジトリはありません。
    {:else}
      {#each repos as rp}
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
      <button class="btn secondary small" onclick={() => (selectedRow = null)}>閉じる</button>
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
          <h4>② 振る舞い検証 (CI)</h4>
          <p>{drawerDetails.behavioral.summary}</p>
          {#if drawerDetails.behavioral.checks?.length}
            <ul>
              {#each drawerDetails.behavioral.checks as c}
                <li>{c.name}: <strong>{c.conclusion || c.status}</strong></li>
              {/each}
            </ul>
          {/if}
        {/if}

        {#if drawerDetails.semantic}
          <h4>③ 意味的検証 (Copilot SDK エビデンス照合)</h4>
          {#each drawerDetails.semantic.ac_checks || [] as ac}
            <div class="q-block">
              <div><strong>{ac.ac_id}</strong> <span class="badge {ac.status === 'pass' ? 'ok' : 'ng'}">{ac.status}</span></div>
              <div class="muted" style="font-size:12px;">根拠: <code>{ac.file}:{ac.line || 0}</code> / テスト: <code>{ac.test_func || '-'}</code></div>
              <div style="margin-top:4px;">{ac.reason}</div>
            </div>
          {/each}
          {#if drawerDetails.semantic.undocumented_changes?.length}
            <h4>仕様未記載の変更検知（逆方向チェック）</h4>
            <ul>
              {#each drawerDetails.semantic.undocumented_changes as u}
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
  tbody tr.clickable:hover { background: rgba(255,255,255,.04); cursor: pointer; }
  .drawer-backdrop { position: fixed; inset: 0; background: rgba(0,0,0,.55); z-index: 40; }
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
  .drawer-header { padding: 16px 20px; border-bottom: 1px solid var(--border); display: flex; justify-content: space-between; align-items: center; }
  .drawer-body { padding: 20px; overflow-y: auto; flex: 1; }
</style>
