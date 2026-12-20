<script lang="ts">
  // @relation(SPEC-022)
  import { untrack } from 'svelte';
  import { apiFetch, type GitHubMilestone, type ReleaseNotesPreview } from '../../lib/api';
  import type { NotifyFn } from '../../lib/toast';
  import DarkSelect from '../DarkSelect.svelte';
  import Icon from '../Icon.svelte';
  import Modal from '../ui/Modal.svelte';

  interface Props {
    milestones: GitHubMilestone[];
    initialMilestoneNum?: number;
    suggestedTitle?: string;
    target: { owner: string; repo: string };
    onClose: () => void;
    onSaved: () => Promise<void>;
    onNotify: NotifyFn;
    onDownloadEvidencePack?: (format: 'html' | 'markdown' | 'json', milestoneNum?: number, title?: string) => void;
  }

  let {
    milestones,
    initialMilestoneNum,
    suggestedTitle = '',
    target,
    onClose,
    onSaved,
    onNotify,
    onDownloadEvidencePack,
  }: Props = $props();

  let relMilestone = $state(untrack(() => (initialMilestoneNum ? String(initialMilestoneNum) : '')));
  let relTag = $state(untrack(() => (suggestedTitle && /^v\d/.test(suggestedTitle) ? suggestedTitle : '')));
  let relName = $state(untrack(() => suggestedTitle || ''));
  let relBody = $state('');
  let relDraft = $state(true);
  let relPrerelease = $state(false);
  let generatingNotes = $state(false);
  let savingRelease = $state(false);

  $effect(() => {
    if (initialMilestoneNum) {
      untrack(() => {
        generateReleaseNotes();
      });
    }
  });

  async function generateReleaseNotes() {
    generatingNotes = true;
    try {
      const preview = await apiFetch<ReleaseNotesPreview>('/api/github/releases/notes-preview', {
        method: 'POST',
        body: JSON.stringify({
          owner: target.owner,
          repo: target.repo,
          milestone_number: relMilestone ? Number(relMilestone) : 0,
          tag_name: relTag.trim() || relName.trim(),
        }),
      });
      relBody = preview.markdown;
      if (!relName.trim() && preview.suggested_name) {
        relName = preview.suggested_name;
      }
      onNotify(`検証済仕様 ${preview.spec_count}件・完了Issue ${preview.closed_count}件からノートを生成しました`, 'success');
    } catch (e) {
      onNotify('リリースノート生成に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      generatingNotes = false;
    }
  }

  async function saveRelease() {
    if (!relTag.trim()) {
      onNotify('タグ名（例: v1.0.0）を入力してください', 'info');
      return;
    }
    savingRelease = true;
    try {
      await apiFetch('/api/github/releases', {
        method: 'POST',
        body: JSON.stringify({
          owner: target.owner,
          repo: target.repo,
          tag_name: relTag.trim(),
          name: relName.trim() || relTag.trim(),
          body: relBody,
          draft: relDraft,
          prerelease: relPrerelease,
        }),
      });
      onNotify(`GitHub Release「${relTag.trim()}」を${relDraft ? '下書き (Draft) として' : ''}作成しました`, 'success');
      onClose();
      await onSaved();
    } catch (e) {
      onNotify('Release 作成に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      savingRelease = false;
    }
  }
</script>

<Modal title="GitHub Release 作成" ariaLabel="GitHub Draft Release 作成" {onClose}>
  <div class="form-grid-2">
    <div class="form-row">
      <label for="rel-tag-input">タグ名 <span class="req-mark">*</span></label>
      <input id="rel-tag-input" type="text" bind:value={relTag} placeholder="v1.0.0" />
    </div>
    <div class="form-row">
      <label for="rel-name-input">リリースタイトル</label>
      <input id="rel-name-input" type="text" bind:value={relName} placeholder="v1.0.0 — 品質保証リリース" />
    </div>
  </div>
  <div class="form-row">
    <label for="rel-ms-select">集計元マイルストーン</label>
    <div class="inline-action-row">
      <DarkSelect
        id="rel-ms-select"
        bind:value={relMilestone}
        ariaLabel="集計元マイルストーン"
        options={[
          { value: '', label: 'すべての Issue から集計' },
          ...milestones.map((m) => ({ value: String(m.number), label: m.title })),
        ]}
      />
      <button type="button" class="btn secondary small" onclick={generateReleaseNotes} disabled={generatingNotes}>
        <Icon name="sparkles" size={13} />
        {generatingNotes ? '生成中...' : '検証済仕様から自動生成'}
      </button>
    </div>
  </div>
  <div class="form-row">
    <label for="rel-body-input">リリースノート（Markdown）</label>
    <textarea
      id="rel-body-input"
      rows="9"
      bind:value={relBody}
      placeholder="上のボタンで検証済 STORY / SPEC と完了 Issue から自動生成できます"
    ></textarea>
  </div>
  {#if onDownloadEvidencePack}
    <div class="form-row">
      <span class="modal-sub-label">リリース添付用 品質証明書（Evidence Pack）</span>
      <div class="inline-action-row">
        <button
          type="button"
          class="btn secondary small"
          onclick={() => onDownloadEvidencePack('html', relMilestone ? Number(relMilestone) : undefined, relName.trim() || relTag.trim())}
        >
          <Icon name="shield-check" size={12} />
          HTML 出力
        </button>
        <button
          type="button"
          class="btn ghost small"
          onclick={() => onDownloadEvidencePack('markdown', relMilestone ? Number(relMilestone) : undefined, relName.trim() || relTag.trim())}
        >
          Markdown 出力
        </button>
        <button
          type="button"
          class="btn ghost small"
          onclick={() => onDownloadEvidencePack('json', relMilestone ? Number(relMilestone) : undefined, relName.trim() || relTag.trim())}
        >
          JSON 出力
        </button>
      </div>
    </div>
  {/if}
  <div class="check-row">
    <label class="inline-check">
      <input type="checkbox" bind:checked={relDraft} />
      Draft（下書き）として保存する（推奨）
    </label>
    <label class="inline-check">
      <input type="checkbox" bind:checked={relPrerelease} />
      Pre-release としてマーク
    </label>
  </div>

  {#snippet footer()}
    <button type="button" class="btn ghost" onclick={onClose}>キャンセル</button>
    <button type="button" class="btn primary" onclick={saveRelease} disabled={savingRelease}>
      {savingRelease ? '作成中...' : relDraft ? 'Draft Release を作成' : 'Release を公開作成'}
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
    font-size: 12px;
    font-weight: 600;
    color: var(--text);
  }
  .req-mark {
    color: var(--ng);
  }
  .form-grid-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .inline-action-row {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .inline-action-row :global(.ds-root) {
    flex: 1;
    min-width: 0;
  }
  .check-row {
    display: flex;
    gap: 16px;
    flex-wrap: wrap;
  }
  .inline-check {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    cursor: pointer;
  }
  .modal-sub-label {
    display: block;
    font-size: 12px;
    font-weight: 600;
    color: var(--text-dim);
    margin-bottom: 4px;
  }
</style>
