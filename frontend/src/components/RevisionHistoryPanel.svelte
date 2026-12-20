<script lang="ts">
  import type { ItemRevision } from '../lib/api';
  import { computeLineDiff, summarizeDiff } from '../lib/diff';
  import { STATUS_JA } from '../lib/features';
  import DarkSelect from './DarkSelect.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    itemKey: string;
    revisions: ItemRevision[];
    loading?: boolean;
    rollingBack?: boolean;
    hasUnsavedChanges?: boolean;
    onClose: () => void;
    onRollback: (version: number, changeNote: string) => Promise<void> | void;
  }

  let {
    itemKey,
    revisions,
    loading = false,
    rollingBack = false,
    hasUnsavedChanges = false,
    onClose,
    onRollback,
  }: Props = $props();

  let baseVersion = $state<number>(0);
  let targetVersion = $state<number>(0);
  let rollbackNote = $state('');

  let latestVersion = $derived(revisions.length > 0 ? revisions[0].version : 0);

  $effect(() => {
    if (revisions.length === 0) {
      baseVersion = 0;
      targetVersion = 0;
      return;
    }
    const versions = new Set(revisions.map((r) => r.version));
    if (!versions.has(targetVersion)) {
      targetVersion = revisions[0].version;
    }
    if (!versions.has(baseVersion)) {
      baseVersion = revisions.length >= 2 ? revisions[1].version : revisions[0].version;
    }
  });

  let baseRev = $derived(revisions.find((r) => r.version === baseVersion) || null);
  let targetRev = $derived(revisions.find((r) => r.version === targetVersion) || null);

  let bodyDiff = $derived.by(() => {
    if (!baseRev || !targetRev) return [];
    return computeLineDiff(baseRev.body_md, targetRev.body_md);
  });
  let bodyDiffSummary = $derived(summarizeDiff(bodyDiff));
  let titleChanged = $derived(Boolean(baseRev && targetRev && baseRev.title !== targetRev.title));
  let statusChanged = $derived(Boolean(baseRev && targetRev && baseRev.status !== targetRev.status));

  function formatTimestamp(iso: string): string {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString('ja-JP', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    });
  }

  function statusLabel(st: string): string {
    return STATUS_JA[st] || st;
  }

  function selectRevisionForDiff(version: number) {
    targetVersion = version;
    const idx = revisions.findIndex((r) => r.version === version);
    if (idx >= 0 && idx + 1 < revisions.length) {
      baseVersion = revisions[idx + 1].version;
    } else {
      baseVersion = version;
    }
  }

  async function requestRollback(version: number) {
    const warn = hasUnsavedChanges
      ? '\n\n※ 編集中の未保存変更は破棄されます。'
      : '';
    const msg = `${itemKey} を v${version} の内容へ復元し、新しいリビジョンとして記録しますか？${warn}`;
    if (!confirm(msg)) return;
    await onRollback(version, rollbackNote.trim());
    rollbackNote = '';
  }
</script>

<section class="rev-panel" data-testid="revision-history-panel" aria-label="リビジョン履歴">
  <div class="rev-panel-head">
    <div class="rev-panel-title">
      <Icon name="clock" size={15} class="ico-muted" />
      <h4 class="mt-0 mb-0">リビジョン履歴 ({itemKey})</h4>
      <span class="badge neutral">{revisions.length} 件</span>
    </div>
    <button type="button" class="btn ghost small" onclick={onClose} data-testid="close-revisions-btn">
      <Icon name="x" size={13} />
      閉じる
    </button>
  </div>

  {#if loading}
    <div class="rev-empty muted">リビジョン履歴を読み込み中...</div>
  {:else if revisions.length === 0}
    <div class="rev-empty muted">リビジョン履歴はまだありません。</div>
  {:else}
    <div class="rev-grid">
      <div class="rev-list" role="list" aria-label="リビジョン一覧">
        {#each revisions as rev (rev.version)}
          <div
            class="rev-row"
            class:is-target={rev.version === targetVersion}
            class:is-base={rev.version === baseVersion && rev.version !== targetVersion}
            role="listitem"
            data-testid={`revision-row-v${rev.version}`}
          >
            <button
              type="button"
              class="rev-row-select"
              onclick={() => selectRevisionForDiff(rev.version)}
              title="このバージョンと直前バージョンの差分を表示"
            >
              <div class="rev-row-top">
                <span class="rev-ver">v{rev.version}</span>
                {#if rev.version === latestVersion}
                  <span class="badge ok">最新</span>
                {/if}
                <span class="badge neutral">{statusLabel(rev.status)}</span>
                <span class="rev-time muted">{formatTimestamp(rev.created_at)}</span>
              </div>
              <div class="rev-meta">
                <span class="rev-author">{rev.changed_by || 'system'}</span>
                <span class="rev-note">{rev.change_note || '変更メモなし'}</span>
              </div>
            </button>
            <div class="rev-row-actions">
              <button
                type="button"
                class="btn secondary small"
                disabled={rollingBack || rev.version === latestVersion}
                onclick={() => requestRollback(rev.version)}
                data-testid={`rollback-v${rev.version}-btn`}
                title={rev.version === latestVersion ? '最新バージョンです' : `v${rev.version} の内容へ復元`}
              >
                <Icon name="rotate-ccw" size={12} />
                復元
              </button>
            </div>
          </div>
        {/each}
      </div>

      <div class="rev-diff-pane" data-testid="revision-diff-pane">
        <div class="rev-diff-controls">
          <label class="rev-select-label">
            <span>比較元 (旧)</span>
            <DarkSelect
              size="sm"
              value={String(baseVersion)}
              ariaLabel="比較元リビジョン"
              testId="diff-base-select"
              onchange={(v) => (baseVersion = Number(v))}
              options={revisions.map((rev) => ({
                value: String(rev.version),
                label: `v${rev.version} — ${rev.change_note || rev.title}`,
              }))}
            />
          </label>
          <span class="rev-arrow muted" aria-hidden="true">→</span>
          <label class="rev-select-label">
            <span>比較先 (新)</span>
            <DarkSelect
              size="sm"
              value={String(targetVersion)}
              ariaLabel="比較先リビジョン"
              testId="diff-target-select"
              onchange={(v) => (targetVersion = Number(v))}
              options={revisions.map((rev) => ({
                value: String(rev.version),
                label: `v${rev.version} — ${rev.change_note || rev.title}`,
              }))}
            />
          </label>
        </div>

        {#if baseRev && targetRev}
          <div class="rev-diff-summary">
            <span>差分: v{baseRev.version} → v{targetRev.version}</span>
            <span class="diff-stat-add">+{bodyDiffSummary.added}</span>
            <span class="diff-stat-del">-{bodyDiffSummary.removed}</span>
            {#if !titleChanged && !statusChanged && !bodyDiffSummary.hasChanges}
              <span class="muted">（変更なし）</span>
            {/if}
          </div>

          {#if titleChanged}
            <div class="rev-field-diff" data-testid="diff-title-change">
              <div class="rev-field-label">タイトル変更</div>
              <div class="diff-line removed"><span class="diff-sign">-</span><span>{baseRev.title}</span></div>
              <div class="diff-line added"><span class="diff-sign">+</span><span>{targetRev.title}</span></div>
            </div>
          {/if}

          {#if statusChanged}
            <div class="rev-field-diff" data-testid="diff-status-change">
              <div class="rev-field-label">状態変更</div>
              <div class="rev-status-change">
                <span class="badge neutral">{statusLabel(baseRev.status)}</span>
                <span class="muted">→</span>
                <span class="badge ok">{statusLabel(targetRev.status)}</span>
              </div>
            </div>
          {/if}

          <div class="rev-diff-code" data-testid="diff-body-lines">
            {#if bodyDiff.length === 0}
              <div class="rev-empty muted">本文は空です。</div>
            {:else}
              {#each bodyDiff as line, idx (idx)}
                <div class="diff-line {line.kind}">
                  <span class="diff-lno">{line.oldLine ?? ''}</span>
                  <span class="diff-lno">{line.newLine ?? ''}</span>
                  <span class="diff-sign">{line.kind === 'added' ? '+' : line.kind === 'removed' ? '-' : ' '}</span>
                  <span class="diff-text">{line.text || ' '}</span>
                </div>
              {/each}
            {/if}
          </div>
        {/if}

        <div class="rev-rollback-note">
          <input
            type="text"
            bind:value={rollbackNote}
            placeholder="ロールバック時の変更メモ（任意・空欄時は「vN へロールバック」）"
            aria-label="ロールバック時の変更メモ"
            data-testid="rollback-note-input"
          />
        </div>
      </div>
    </div>
  {/if}
</section>

<style>
  .rev-panel {
    margin: 12px 0;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface-2, var(--bg));
  }
  .rev-panel-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 10px;
  }
  .rev-panel-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .rev-empty {
    padding: 16px 8px;
    text-align: center;
    font-size: var(--text-sm);
  }
  .rev-grid {
    display: grid;
    grid-template-columns: minmax(240px, 320px) 1fr;
    gap: 12px;
    align-items: start;
  }
  @media (max-width: 960px) {
    .rev-grid {
      grid-template-columns: 1fr;
    }
  }
  .rev-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-height: 360px;
    overflow-y: auto;
    padding-right: 2px;
  }
  .rev-row {
    display: flex;
    align-items: center;
    gap: 6px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
    padding: 6px 8px;
  }
  .rev-row.is-target {
    border-color: var(--accent);
  }
  .rev-row.is-base {
    border-style: dashed;
  }
  .rev-row-select {
    flex: 1;
    min-width: 0;
    text-align: left;
    background: transparent;
    border: none;
    padding: 0;
    color: inherit;
    cursor: pointer;
  }
  .rev-row-top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
    font-size: var(--text-xs);
  }
  .rev-ver {
    font-weight: 700;
    font-family: var(--mono);
  }
  .rev-time {
    font-size: var(--text-xs);
    margin-left: auto;
  }
  .rev-meta {
    display: flex;
    gap: 6px;
    margin-top: 3px;
    font-size: var(--text-xs);
    overflow: hidden;
  }
  .rev-author {
    font-weight: 600;
    white-space: nowrap;
  }
  .rev-note {
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .rev-row-actions {
    flex-shrink: 0;
  }
  .rev-diff-pane {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .rev-diff-controls {
    display: flex;
    align-items: flex-end;
    gap: 8px;
    flex-wrap: wrap;
  }
  .rev-select-label {
    display: flex;
    flex-direction: column;
    gap: 3px;
    flex: 1;
    min-width: 160px;
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .rev-arrow {
    padding-bottom: 6px;
    font-weight: 600;
  }
  .rev-diff-summary {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--text-xs);
  }
  .diff-stat-add {
    color: var(--ok, #16a34a);
    font-family: var(--mono);
    font-weight: 600;
  }
  .diff-stat-del {
    color: var(--danger, #f87171);
    font-family: var(--mono);
    font-weight: 600;
  }
  .rev-field-diff {
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
    background: var(--surface);
  }
  .rev-field-label {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--muted);
    padding: 4px 8px;
    border-bottom: 1px solid var(--border);
  }
  .rev-status-change {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 6px 8px;
  }
  .rev-diff-code {
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
    max-height: 280px;
    overflow: auto;
    font-family: var(--mono);
    font-size: var(--text-xs);
    line-height: 1.5;
  }
  .diff-line {
    display: grid;
    grid-template-columns: 34px 34px 16px 1fr;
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
    user-select: none;
    text-align: center;
  }
  .diff-line.added .diff-sign {
    color: var(--ok, #16a34a);
  }
  .diff-line.removed .diff-sign {
    color: var(--danger, #f87171);
  }
  .rev-rollback-note input {
    width: 100%;
    font-size: var(--text-xs);
  }
</style>
