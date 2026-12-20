<script lang="ts">
  // @relation(SPEC-021)
  import { apiFetch, type GitHubWorkspaceIssue } from '../../lib/api';
  import type { NotifyFn } from '../../lib/toast';
  import Modal from '../ui/Modal.svelte';

  interface Props {
    issue: GitHubWorkspaceIssue;
    target: { owner: string; repo: string };
    onClose: () => void;
    onClosed: () => Promise<void>;
    onNotify: NotifyFn;
  }

  let { issue, target, onClose, onClosed, onNotify }: Props = $props();

  let closeReason = $state<'completed' | 'not_planned'>('completed');
  let closingBusy = $state(false);

  async function confirmCloseIssue() {
    closingBusy = true;
    try {
      await apiFetch(`/api/github/issues/${issue.number}/close`, {
        method: 'POST',
        body: JSON.stringify({
          owner: target.owner,
          repo: target.repo,
          state_reason: closeReason,
        }),
      });
      onNotify(`Issue #${issue.number} をクローズしました`, 'success');
      onClose();
      await onClosed();
    } catch (e) {
      onNotify('Issue クローズに失敗しました: ' + (e as Error).message, 'error');
    } finally {
      closingBusy = false;
    }
  }
</script>

<Modal title={`Issue #${issue.number} をクローズ`} ariaLabel="Issue をクローズ" size="sm" {onClose}>
  <p class="muted close-note">
    GitHub では Issue の履歴を保持するため、物理削除ではなくクローズ理由を指定して終了します。
  </p>
  <div class="radio-group">
    <label class="radio-card">
      <input type="radio" bind:group={closeReason} value="completed" />
      <div>
        <strong>完了（completed）</strong>
        <div class="muted small-hint">実装・対応が完了した通常クローズ</div>
      </div>
    </label>
    <label class="radio-card">
      <input type="radio" bind:group={closeReason} value="not_planned" />
      <div>
        <strong>対応しない（not_planned）</strong>
        <div class="muted small-hint">重複・方針変更・見送りによるクローズ</div>
      </div>
    </label>
  </div>

  {#snippet footer()}
    <button type="button" class="btn ghost" onclick={onClose}>キャンセル</button>
    <button type="button" class="btn primary" onclick={confirmCloseIssue} disabled={closingBusy}>
      {closingBusy ? '処理中...' : 'クローズする'}
    </button>
  {/snippet}
</Modal>

<style>
  .close-note {
    margin-top: 0;
  }
  .radio-group {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .radio-card {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 10px 12px;
    border-radius: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
    cursor: pointer;
    font-size: var(--text-sm);
  }
  .small-hint {
    font-size: var(--text-xs);
  }
</style>
