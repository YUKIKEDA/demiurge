<script lang="ts">
  import {
    apiFetch,
    type SpecSyncFile,
    type SpecsExportPlan,
    type SpecsExportResult,
    type SpecsPRResult,
  } from '../lib/api';
  import { computeLineDiff, summarizeDiff } from '../lib/diff';
  import { focusTrap } from '../lib/focusTrap';
  import type { NotifyFn } from '../lib/toast';
  import Icon from './Icon.svelte';

  interface Props {
    open: boolean;
    onClose: () => void;
    onNotify: NotifyFn;
    onSynced?: () => void;
  }

  let { open, onClose, onNotify, onSynced }: Props = $props();

  let loading = $state(false);
  let exporting = $state(false);
  let creatingPR = $state(false);
  let plan = $state<SpecsExportPlan | null>(null);
  let errorMsg = $state('');
  let showOnlyChanged = $state(true);
  let selectedKeys = $state<Record<string, boolean>>({});
  let activeRelPath = $state('');

  let showPRForm = $state(false);
  let branchName = $state('');
  let commitMessage = $state('docs(specs): Web UI からの仕様変更を同期');
  let prTitle = $state('docs(specs): Web UI からの仕様変更を同期');
  let prBody = $state('');
  let createdPR = $state<SpecsPRResult | null>(null);

  let visibleFiles = $derived.by(() => {
    if (!plan) return [] as SpecSyncFile[];
    if (!showOnlyChanged) return plan.files;
    return plan.files.filter((f) => f.status !== 'unchanged');
  });

  let activeFile = $derived.by(() => {
    if (!plan) return null;
    return (
      plan.files.find((f) => f.rel_path === activeRelPath) ||
      visibleFiles[0] ||
      plan.files[0] ||
      null
    );
  });

  let activeDiff = $derived.by(() => {
    if (!activeFile) return [];
    return computeLineDiff(activeFile.disk_content, activeFile.db_content);
  });
  let activeDiffSummary = $derived(summarizeDiff(activeDiff));

  let selectedExportKeys = $derived(
    Object.entries(selectedKeys)
      .filter(([, checked]) => checked)
      .map(([k]) => k),
  );

  $effect(() => {
    if (open) {
      createdPR = null;
      errorMsg = '';
      loadPreview();
    }
  });

  async function loadPreview() {
    loading = true;
    errorMsg = '';
    try {
      const res = await apiFetch<SpecsExportPlan>('/api/specs/export/preview');
      plan = res;
      const nextSelected: Record<string, boolean> = {};
      for (const f of res.files) {
        if (f.status === 'added' || f.status === 'modified') {
          nextSelected[f.key] = true;
        }
      }
      selectedKeys = nextSelected;
      const firstChanged = res.files.find((f) => f.status === 'added' || f.status === 'modified');
      activeRelPath = firstChanged?.rel_path || res.files[0]?.rel_path || '';
    } catch (e) {
      errorMsg = (e as Error).message;
    } finally {
      loading = false;
    }
  }

  function statusLabel(st: SpecSyncFile['status']): string {
    switch (st) {
      case 'added':
        return '追加';
      case 'modified':
        return '変更';
      case 'disk_only':
        return 'ディスクのみ';
      default:
        return '変更なし';
    }
  }

  function statusBadgeClass(st: SpecSyncFile['status']): string {
    switch (st) {
      case 'added':
        return 'ok';
      case 'modified':
        return 'warn';
      case 'disk_only':
        return 'danger';
      default:
        return 'neutral';
    }
  }

  function toggleKey(key: string) {
    selectedKeys = { ...selectedKeys, [key]: !selectedKeys[key] };
  }

  async function runExport() {
    if (selectedExportKeys.length === 0) {
      onNotify('書き出す仕様ファイルを選択してください', 'info');
      return;
    }
    exporting = true;
    errorMsg = '';
    try {
      const res = await apiFetch<SpecsExportResult>('/api/specs/export', {
        method: 'POST',
        body: JSON.stringify({ keys: selectedExportKeys }),
      });
      onNotify(`${res.written_count} 件の仕様を ${res.specs_dir} へ書き出しました`, 'success');
      await loadPreview();
      onSynced?.();
    } catch (e) {
      const msg = (e as Error).message;
      errorMsg = msg;
      onNotify('仕様書き出しエラー: ' + msg, 'error');
    } finally {
      exporting = false;
    }
  }

  async function runCreatePR() {
    if (selectedExportKeys.length === 0) {
      onNotify('PR に含める仕様ファイルを選択してください', 'info');
      return;
    }
    creatingPR = true;
    errorMsg = '';
    try {
      const res = await apiFetch<SpecsPRResult>('/api/specs/export/pr', {
        method: 'POST',
        body: JSON.stringify({
          keys: selectedExportKeys,
          branch_name: branchName.trim(),
          commit_message: commitMessage.trim(),
          pr_title: prTitle.trim(),
          pr_body: prBody.trim(),
        }),
      });
      createdPR = res;
      onNotify(`仕様同期 PR #${res.pr_number} を作成しました (${res.branch})`, 'success');
      await loadPreview();
      onSynced?.();
    } catch (e) {
      const msg = (e as Error).message;
      errorMsg = msg;
      onNotify('仕様 PR 作成エラー: ' + msg, 'error');
    } finally {
      creatingPR = false;
    }
  }

</script>

{#if open}
  <div class="sync-modal-backdrop" role="presentation" onclick={onClose}>
    <div
      class="sync-modal card"
      role="dialog"
      aria-modal="true"
      aria-label="specs/*.md 双方向同期と書き出し"
      data-testid="specs-export-modal"
      tabindex="-1"
      use:focusTrap={{ onEscape: onClose }}
      onclick={(e) => e.stopPropagation()}
      onkeydown={(e) => e.stopPropagation()}
    >
      <div class="sync-modal-head">
        <div class="sync-title-wrap">
          <Icon name="git-branch" size={18} class="ico-muted" />
          <h3 class="mt-0 mb-0">specs/*.md 双方向同期（GitOps 書き出し）</h3>
        </div>
        <div class="sync-head-actions">
          <button type="button" class="btn ghost small" onclick={loadPreview} disabled={loading}>
            <Icon name="refresh" size={13} />
            再スキャン
          </button>
          <button type="button" class="btn ghost small" onclick={onClose} data-testid="close-specs-export-modal">
            <Icon name="x" size={14} />
            閉じる
          </button>
        </div>
      </div>

      {#if errorMsg}
        <div class="sync-alert error" role="alert" data-testid="specs-export-error">
          <Icon name="alert-triangle" size={14} />
          <span>{errorMsg}</span>
        </div>
      {/if}

      {#if createdPR}
        <div class="sync-alert success" data-testid="specs-export-pr-result">
          <Icon name="git-pull-request" size={14} />
          <span>
            PR #{createdPR.pr_number} を作成しました（ブランチ: <code>{createdPR.branch}</code> /
            {createdPR.written_files.length} ファイル）
          </span>
          {#if createdPR.pr_url}
            <a href={createdPR.pr_url} target="_blank" rel="noopener noreferrer" class="sync-pr-link">
              GitHub で開く
              <Icon name="external-link" size={12} />
            </a>
          {/if}
        </div>
      {/if}

      {#if loading && !plan}
        <div class="sync-empty muted">SQLite と specs/*.md の差分を確認中...</div>
      {:else if plan}
        <div class="sync-summary-bar">
          <div class="sync-badges">
            <span class="badge ok">追加 {plan.summary.added}</span>
            <span class="badge warn">変更 {plan.summary.modified}</span>
            <span class="badge neutral">変更なし {plan.summary.unchanged}</span>
            {#if plan.summary.disk_only > 0}
              <span class="badge danger">ディスクのみ {plan.summary.disk_only}</span>
            {/if}
            <span class="muted sync-dir-label">出力先: <code>{plan.specs_dir}</code></span>
          </div>
          <label class="sync-filter-toggle">
            <input type="checkbox" bind:checked={showOnlyChanged} />
            <span>差分のあるファイルのみ表示</span>
          </label>
        </div>

        <div class="sync-split">
          <div class="sync-file-list" data-testid="specs-export-file-list">
            {#if visibleFiles.length === 0}
              <div class="sync-empty muted">
                SQLite と specs/*.md は完全に同期済みです。
              </div>
            {:else}
              {#each visibleFiles as file (file.rel_path)}
                <div
                  class="sync-file-row"
                  class:active={activeFile?.rel_path === file.rel_path}
                  data-testid={`sync-file-${file.key}`}
                >
                  {#if file.status !== 'disk_only'}
                    <input
                      type="checkbox"
                      checked={Boolean(selectedKeys[file.key])}
                      onchange={() => toggleKey(file.key)}
                      aria-label={`${file.key} を書き出し対象に含める`}
                    />
                  {/if}
                  <button
                    type="button"
                    class="sync-file-btn"
                    onclick={() => (activeRelPath = file.rel_path)}
                  >
                    <div class="sync-file-top">
                      <span class="sync-file-key">{file.key}</span>
                      <span class="badge {statusBadgeClass(file.status)}">{statusLabel(file.status)}</span>
                    </div>
                    <div class="sync-file-path muted">specs/{file.rel_path}</div>
                  </button>
                </div>
              {/each}
            {/if}
          </div>

          <div class="sync-diff-pane" data-testid="specs-export-diff-pane">
            {#if activeFile}
              <div class="sync-diff-head">
                <strong>specs/{activeFile.rel_path}</strong>
                <span class="diff-stat-add">+{activeDiffSummary.added}</span>
                <span class="diff-stat-del">-{activeDiffSummary.removed}</span>
                {#if activeFile.status === 'unchanged'}
                  <span class="muted">（差分なし）</span>
                {/if}
              </div>
              <div class="sync-diff-code">
                {#each activeDiff as line, idx (idx)}
                  <div class="diff-line {line.kind}">
                    <span class="diff-lno">{line.oldLine ?? ''}</span>
                    <span class="diff-lno">{line.newLine ?? ''}</span>
                    <span class="diff-sign">{line.kind === 'added' ? '+' : line.kind === 'removed' ? '-' : ' '}</span>
                    <span class="diff-text">{line.text || ' '}</span>
                  </div>
                {/each}
              </div>
            {:else}
              <div class="sync-empty muted">ファイルを選択すると差分が表示されます。</div>
            {/if}
          </div>
        </div>

        {#if showPRForm}
          <div class="sync-pr-form" data-testid="specs-export-pr-form">
            <div class="sync-pr-grid">
              <label>
                <span>ブランチ名（空欄時は自動生成）</span>
                <input type="text" bind:value={branchName} placeholder="docs/specs-sync-..." />
              </label>
              <label>
                <span>コミットメッセージ</span>
                <input type="text" bind:value={commitMessage} />
              </label>
            </div>
            <label class="mt-8" style="display:flex; flex-direction:column; gap:4px;">
              <span>PR タイトル</span>
              <input type="text" bind:value={prTitle} />
            </label>
            <label class="mt-8" style="display:flex; flex-direction:column; gap:4px;">
              <span>PR 本文（任意・空欄時は変更ファイル一覧を自動生成）</span>
              <textarea bind:value={prBody} rows={3} placeholder="任意で変更背景を記載"></textarea>
            </label>
          </div>
        {/if}

        <div class="sync-modal-foot">
          <span class="muted sync-selected-count">
            書き出し対象: {selectedExportKeys.length} 件（管理者権限が必要）
          </span>
          <div class="sync-foot-actions">
            <button
              type="button"
              class="btn secondary"
              onclick={() => (showPRForm = !showPRForm)}
              data-testid="toggle-specs-pr-form-btn"
            >
              <Icon name="git-pull-request" size={14} />
              {showPRForm ? 'PR 設定を閉じる' : 'GitOps PR 作成へ'}
            </button>
            {#if showPRForm}
              <button
                type="button"
                class="btn"
                disabled={creatingPR || selectedExportKeys.length === 0}
                onclick={runCreatePR}
                data-testid="submit-specs-pr-btn"
              >
                <Icon name="git-pull-request" size={14} />
                {creatingPR ? 'PR 作成中...' : '書き出して PR 作成'}
              </button>
            {:else}
              <button
                type="button"
                class="btn"
                disabled={exporting || selectedExportKeys.length === 0}
                onclick={runExport}
                data-testid="submit-specs-export-btn"
              >
                <Icon name="check-circle" size={14} />
                {exporting ? '書き出し中...' : 'specs/*.md へ書き出す'}
              </button>
            {/if}
          </div>
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .sync-modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 90;
    padding: 20px;
  }
  .sync-modal {
    width: min(1080px, 96vw);
    max-height: 90vh;
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px;
    overflow: hidden;
  }
  .sync-modal-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }
  .sync-title-wrap {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .sync-head-actions {
    display: inline-flex;
    gap: 6px;
  }
  .sync-alert {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    border-radius: 6px;
    font-size: 13px;
  }
  .sync-alert.error {
    background: rgba(220, 38, 38, 0.14);
    border: 1px solid rgba(220, 38, 38, 0.4);
  }
  .sync-alert.success {
    background: rgba(22, 163, 74, 0.14);
    border: 1px solid rgba(22, 163, 74, 0.4);
  }
  .sync-pr-link {
    margin-left: auto;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-weight: 600;
  }
  .sync-summary-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px;
    font-size: 12px;
  }
  .sync-badges {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
  }
  .sync-dir-label {
    margin-left: 6px;
  }
  .sync-filter-toggle {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
  }
  .sync-split {
    display: grid;
    grid-template-columns: minmax(240px, 310px) 1fr;
    gap: 12px;
    min-height: 280px;
    flex: 1;
    overflow: hidden;
  }
  @media (max-width: 820px) {
    .sync-split {
      grid-template-columns: 1fr;
    }
  }
  .sync-file-list {
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow-y: auto;
    padding: 6px;
    display: flex;
    flex-direction: column;
    gap: 5px;
    background: var(--bg);
  }
  .sync-file-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 8px;
    border-radius: 6px;
    border: 1px solid transparent;
    background: var(--surface);
  }
  .sync-file-row.active {
    border-color: var(--accent);
  }
  .sync-file-btn {
    flex: 1;
    min-width: 0;
    border: none;
    background: transparent;
    padding: 0;
    text-align: left;
    color: inherit;
    cursor: pointer;
  }
  .sync-file-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }
  .sync-file-key {
    font-family: var(--mono);
    font-weight: 700;
    font-size: 12px;
  }
  .sync-file-path {
    font-size: var(--text-xs);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    margin-top: 2px;
  }
  .sync-diff-pane {
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow: hidden;
  }
  .sync-diff-head {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px;
    border-bottom: 1px solid var(--border);
    font-size: 12px;
  }
  .sync-diff-code {
    flex: 1;
    overflow: auto;
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.5;
  }
  .diff-line {
    display: grid;
    grid-template-columns: 36px 36px 16px 1fr;
    gap: 4px;
    padding: 1px 8px;
    white-space: pre-wrap;
    word-break: break-word;
  }
  .diff-line.added {
    background: rgba(22, 163, 74, 0.14);
  }
  .diff-line.removed {
    background: rgba(220, 38, 38, 0.14);
  }
  .diff-lno {
    color: var(--muted);
    text-align: right;
    user-select: none;
    font-size: var(--text-xs);
  }
  .diff-sign {
    font-weight: 700;
    text-align: center;
    user-select: none;
  }
  .diff-stat-add,
  .diff-line.added .diff-sign {
    color: var(--ok, #16a34a);
    font-family: var(--mono);
    font-weight: 600;
  }
  .diff-stat-del,
  .diff-line.removed .diff-sign {
    color: var(--danger, #f87171);
    font-family: var(--mono);
    font-weight: 600;
  }
  .sync-pr-form {
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px 12px;
    background: var(--bg);
    font-size: 12px;
  }
  .sync-pr-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .sync-pr-grid label {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .sync-modal-foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
    padding-top: 4px;
    border-top: 1px solid var(--border);
  }
  .sync-selected-count {
    font-size: 12px;
  }
  .sync-foot-actions {
    display: inline-flex;
    gap: 8px;
  }
  .sync-empty {
    padding: 24px 12px;
    text-align: center;
    font-size: 13px;
  }
</style>
