<script lang="ts">
  // @relation(SPEC-022)
  import { untrack } from 'svelte';
  import { apiFetch, type GitHubMilestone } from '../../lib/api';
  import type { NotifyFn } from '../../lib/toast';
  import Modal from '../ui/Modal.svelte';

  interface Props {
    editingMilestone: GitHubMilestone | null;
    target: { owner: string; repo: string };
    onClose: () => void;
    onSaved: () => Promise<void>;
    onNotify: NotifyFn;
  }

  let { editingMilestone, target, onClose, onSaved, onNotify }: Props = $props();

  let msTitle = $state(untrack(() => editingMilestone?.title || ''));
  let msDesc = $state(untrack(() => editingMilestone?.description || ''));
  let msDueOn = $state(untrack(() => (editingMilestone?.due_on ? editingMilestone.due_on.slice(0, 10) : '')));
  let savingMilestone = $state(false);

  async function saveMilestone() {
    if (!msTitle.trim()) {
      onNotify('マイルストーン名を入力してください', 'info');
      return;
    }
    savingMilestone = true;
    try {
      if (editingMilestone) {
        await apiFetch(`/api/github/milestones/${editingMilestone.number}`, {
          method: 'PATCH',
          body: JSON.stringify({
            owner: target.owner,
            repo: target.repo,
            title: msTitle.trim(),
            description: msDesc,
            due_on: msDueOn.trim(),
            clear_due_on: msDueOn.trim() === '',
          }),
        });
        onNotify(`マイルストーン「${msTitle.trim()}」を更新しました`, 'success');
      } else {
        await apiFetch('/api/github/milestones', {
          method: 'POST',
          body: JSON.stringify({
            owner: target.owner,
            repo: target.repo,
            title: msTitle.trim(),
            description: msDesc,
            due_on: msDueOn.trim() || undefined,
          }),
        });
        onNotify(`マイルストーン「${msTitle.trim()}」を作成しました`, 'success');
      }
      onClose();
      await onSaved();
    } catch (e) {
      onNotify('マイルストーン保存に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      savingMilestone = false;
    }
  }
</script>

<Modal
  title={editingMilestone ? `マイルストーン「${editingMilestone.title}」を編集` : '新規マイルストーンを作成'}
  ariaLabel={editingMilestone ? 'マイルストーン編集' : '新規マイルストーン作成'}
  size="sm"
  {onClose}
>
  <div class="form-row">
    <label for="ms-title-input">マイルストーン名 <span class="req-mark">*</span></label>
    <input id="ms-title-input" type="text" bind:value={msTitle} placeholder="例: v1.0.0 または 認証基盤刷新" />
  </div>
  <div class="form-row">
    <label for="ms-due-input">目標期日（任意）</label>
    <input id="ms-due-input" type="date" bind:value={msDueOn} />
    <span class="small-hint muted">期日を設定すると「計画線先行」、空欄にすると「機能先行」マイルストーンとして管理されます。</span>
  </div>
  <div class="form-row">
    <label for="ms-desc-input">説明・リリース目標</label>
    <textarea id="ms-desc-input" rows="4" bind:value={msDesc} placeholder="このリリースの目的やスコープ方針"></textarea>
  </div>

  {#snippet footer()}
    <button type="button" class="btn ghost" onclick={onClose}>キャンセル</button>
    <button type="button" class="btn primary" onclick={saveMilestone} disabled={savingMilestone}>
      {savingMilestone ? '保存中...' : editingMilestone ? '変更を保存' : 'マイルストーンを作成'}
    </button>
  {/snippet}
</Modal>

<style>
  .form-row {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .form-row label {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--text);
  }
  .req-mark {
    color: var(--ng);
  }
  .small-hint {
    font-size: var(--text-xs);
  }
</style>
