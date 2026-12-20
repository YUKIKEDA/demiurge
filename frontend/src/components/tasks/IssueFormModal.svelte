<script lang="ts">
  // @relation(SPEC-021)
  import { untrack } from 'svelte';
  import {
    apiFetch,
    type GitHubProjectV2,
    type GitHubWorkspaceIssue,
    type GitHubWorkspaceOverview,
    type Item,
  } from '../../lib/api';
  import { FEATURE_CATALOG, featureLabel } from '../../lib/features';
  import type { NotifyFn } from '../../lib/toast';
  import DarkSelect from '../DarkSelect.svelte';
  import Icon from '../Icon.svelte';
  import ChipPicker from '../ui/ChipPicker.svelte';
  import Modal from '../ui/Modal.svelte';

  interface Props {
    editingIssue: GitHubWorkspaceIssue | null;
    initialSpecKey?: string;
    overview: GitHubWorkspaceOverview | null;
    primaryProject: GitHubProjectV2 | null;
    demiItems: Item[];
    target: { owner: string; repo: string };
    onClose: () => void;
    onSaved: () => Promise<void>;
    onNotify: NotifyFn;
  }

  let {
    editingIssue,
    initialSpecKey = '',
    overview,
    primaryProject,
    demiItems,
    target,
    onClose,
    onSaved,
    onNotify,
  }: Props = $props();

  const DEFAULT_LABEL_SUGGESTIONS = ['enhancement', 'bug', 'documentation', 'priority:high'];
  const ITEM_TYPE_ORDER: Record<string, number> = { story: 0, req: 1, spec: 2 };
  const ITEM_TYPE_JA: Record<string, string> = { story: 'ストーリー', req: '要件', spec: '仕様' };

  function compareItemKey(a: Item, b: Item): number {
    const ta = ITEM_TYPE_ORDER[a.item_type] ?? 9;
    const tb = ITEM_TYPE_ORDER[b.item_type] ?? 9;
    if (ta !== tb) return ta - tb;
    return a.key.localeCompare(b.key, undefined, { numeric: true });
  }

  function stripAutoSpecHeader(body: string): string {
    return body.replace(/^関連仕様:\s*[^\n]+\n*/m, '').trimStart();
  }

  function composeBodyWithSpecs(body: string, specs: string[]): string {
    const clean = stripAutoSpecHeader(body).trim();
    if (specs.length === 0) return clean;
    const header = `関連仕様: ${specs.join(', ')}`;
    return clean ? `${header}\n\n${clean}` : header;
  }

  const initialMatched = untrack(() =>
    !editingIssue && initialSpecKey ? demiItems.find((it) => it.key === initialSpecKey) || null : null,
  );

  let issueTitle = $state(
    untrack(() => (editingIssue ? editingIssue.title : initialMatched ? `[${initialMatched.key}] ${initialMatched.title}` : '')),
  );
  let issueBody = $state(
    untrack(() => (editingIssue ? stripAutoSpecHeader(editingIssue.body || '') : initialMatched ? `## 作業内容\n- \n` : '')),
  );
  let issueSelectedSpecs = $state<string[]>(
    untrack(() => (editingIssue ? [...(editingIssue.linked_keys || [])] : initialMatched ? [initialMatched.key] : [])),
  );
  let issueSpecSearch = $state('');
  let issueSpecTypeFilter = $state<'' | 'story' | 'req' | 'spec'>('');
  let issueSpecFeatureFilter = $state('');
  let showSpecDropdown = $state(false);
  let issueMilestone = $state(untrack(() => (editingIssue?.milestone ? String(editingIssue.milestone.number) : '')));
  let issueSelectedLabels = $state<string[]>(
    untrack(() => (editingIssue ? [...(editingIssue.labels || [])] : initialMatched?.component ? [initialMatched.component] : [])),
  );
  let issueSelectedAssignees = $state<string[]>(untrack(() => (editingIssue ? [...(editingIssue.assignees || [])] : [])));
  let issueProjectId = $state(untrack(() => (editingIssue ? '' : primaryProject?.id || '')));
  let savingIssue = $state(false);

  let availableLabels = $derived.by(() => {
    const set = new Set<string>(DEFAULT_LABEL_SUGGESTIONS);
    for (const f of FEATURE_CATALOG) set.add(f.id);
    for (const iss of overview?.issues || []) {
      for (const lb of iss.labels || []) {
        if (lb.trim()) set.add(lb.trim());
      }
    }
    return Array.from(set)
      .filter((lb) => !issueSelectedLabels.includes(lb))
      .toSorted((a, b) => a.localeCompare(b));
  });

  let availableAssignees = $derived.by(() => {
    const set = new Set<string>();
    for (const iss of overview?.issues || []) {
      for (const u of iss.assignees || []) {
        if (u.trim()) set.add(u.trim());
      }
    }
    if (overview?.mock_mode && set.size === 0) {
      set.add('yukikeda');
      set.add('alice');
      set.add('bob');
    }
    return Array.from(set)
      .filter((u) => !issueSelectedAssignees.includes(u))
      .toSorted((a, b) => a.localeCompare(b));
  });

  let availableSpecs = $derived.by(() =>
    demiItems.filter((it) => !issueSelectedSpecs.includes(it.key)).toSorted(compareItemKey),
  );

  let filteredAvailableSpecs = $derived.by(() => {
    const kw = issueSpecSearch.trim().toLowerCase();
    return availableSpecs.filter((it) => {
      if (issueSpecTypeFilter && it.item_type !== issueSpecTypeFilter) return false;
      if (issueSpecFeatureFilter && it.component !== issueSpecFeatureFilter) return false;
      if (kw) {
        const hay = `${it.key} ${it.title} ${featureLabel(it.component)} ${ITEM_TYPE_JA[it.item_type] || ''}`.toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  });

  function specTitleByKey(key: string): string {
    return demiItems.find((it) => it.key === key)?.title || '';
  }

  function addSpecToIssue(key: string) {
    const k = key.trim();
    if (!k || issueSelectedSpecs.includes(k)) return;
    issueSelectedSpecs = [...issueSelectedSpecs, k];
    issueSpecSearch = '';
    const matched = demiItems.find((it) => it.key === k);
    if (!matched) return;
    if (!editingIssue && !issueTitle.trim()) {
      issueTitle = `[${matched.key}] ${matched.title}`;
    }
    if (matched.component && !issueSelectedLabels.includes(matched.component)) {
      issueSelectedLabels = [...issueSelectedLabels, matched.component];
    }
  }

  function removeSpecFromIssue(key: string) {
    issueSelectedSpecs = issueSelectedSpecs.filter((k) => k !== key);
  }

  function addLabelToIssue(label: string) {
    const v = label.trim();
    if (!v || issueSelectedLabels.includes(v)) return;
    issueSelectedLabels = [...issueSelectedLabels, v];
  }

  function removeLabelFromIssue(label: string) {
    issueSelectedLabels = issueSelectedLabels.filter((l) => l !== label);
  }

  function addAssigneeToIssue(user: string) {
    const v = user.trim().replace(/^@/, '');
    if (!v || issueSelectedAssignees.includes(v)) return;
    issueSelectedAssignees = [...issueSelectedAssignees, v];
  }

  function removeAssigneeFromIssue(user: string) {
    issueSelectedAssignees = issueSelectedAssignees.filter((u) => u !== user);
  }

  function handleWindowKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && showSpecDropdown) {
      e.preventDefault();
      showSpecDropdown = false;
    }
  }

  async function saveIssue() {
    if (!issueTitle.trim()) {
      onNotify('Issue のタイトルを入力してください', 'info');
      return;
    }
    savingIssue = true;
    try {
      const labels = [...issueSelectedLabels];
      const assignees = [...issueSelectedAssignees];
      const finalBody = composeBodyWithSpecs(issueBody, issueSelectedSpecs);
      const msNum = issueMilestone ? Number(issueMilestone) : null;
      if (editingIssue) {
        await apiFetch(`/api/github/issues/${editingIssue.number}`, {
          method: 'PATCH',
          body: JSON.stringify({
            owner: target.owner,
            repo: target.repo,
            title: issueTitle.trim(),
            body: finalBody,
            labels,
            assignees,
            milestone: msNum,
            clear_milestone: msNum === null,
          }),
        });
        onNotify(`Issue #${editingIssue.number} を更新しました`, 'success');
      } else {
        const res = await apiFetch<{ issue: GitHubWorkspaceIssue; project_warning?: string }>('/api/github/issues', {
          method: 'POST',
          body: JSON.stringify({
            owner: target.owner,
            repo: target.repo,
            title: issueTitle.trim(),
            body: finalBody,
            labels,
            assignees,
            milestone: msNum,
            project_id: issueProjectId || '',
          }),
        });
        if (res.project_warning) {
          onNotify(`Issue #${res.issue.number} を作成しました（Project追加警告: ${res.project_warning}）`, 'success');
        } else {
          onNotify(`Issue #${res.issue.number} を作成しました`, 'success');
        }
      }
      onClose();
      await onSaved();
    } catch (e) {
      onNotify('Issue 保存に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      savingIssue = false;
    }
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<Modal
  title={editingIssue ? `Issue #${editingIssue.number} を編集` : '新規 GitHub Issue を作成'}
  ariaLabel={editingIssue ? 'Issue 編集' : '新規 Issue 作成'}
  disableEscape={showSpecDropdown}
  {onClose}
>
  <div class="form-row">
    <label for="issue-title-input">タイトル <span class="req-mark">*</span></label>
    <input id="issue-title-input" type="text" bind:value={issueTitle} placeholder="[SPEC-021] 実装タスクのタイトル" />
  </div>

  <div class="form-row">
    <label for="issue-spec-search">関連仕様・ストーリー</label>
    <div class="spec-picker" data-testid="issue-spec-picker">
      {#if issueSelectedSpecs.length > 0}
        <div class="chip-list">
          {#each issueSelectedSpecs as key (key)}
            <span class="picker-chip chip-spec" title={specTitleByKey(key) || key}>
              <code>{key}</code>
              {#if specTitleByKey(key)}
                <span class="chip-sub">{specTitleByKey(key)}</span>
              {/if}
              <button
                type="button"
                class="chip-remove"
                aria-label="{key} を解除"
                onclick={() => removeSpecFromIssue(key)}
              >
                <Icon name="x" size={11} />
              </button>
            </span>
          {/each}
        </div>
      {/if}
      <div class="spec-filter-bar">
        <div class="search-wrap spec-search-wrap">
          <Icon name="search" size={13} class="search-ico" />
          <input
            id="issue-spec-search"
            type="text"
            bind:value={issueSpecSearch}
            onfocus={() => (showSpecDropdown = true)}
            oninput={() => (showSpecDropdown = true)}
            placeholder="仕様キー・タイトルで検索（例: SPEC-021 / 認証）"
            aria-label="関連仕様を検索"
            data-testid="issue-spec-search"
          />
        </div>
        <DarkSelect
          size="sm"
          bind:value={issueSpecTypeFilter}
          onchange={() => (showSpecDropdown = true)}
          ariaLabel="種別で絞り込み"
          testId="issue-spec-type-filter"
          options={[
            { value: '', label: '全種別' },
            { value: 'story', label: 'ストーリー' },
            { value: 'req', label: '要件' },
            { value: 'spec', label: '仕様' },
          ]}
        />
        <DarkSelect
          size="sm"
          bind:value={issueSpecFeatureFilter}
          onchange={() => (showSpecDropdown = true)}
          ariaLabel="機能領域で絞り込み"
          testId="issue-spec-feature-filter"
          options={[
            { value: '', label: '全機能領域' },
            ...FEATURE_CATALOG.map((f) => ({ value: f.id, label: f.label })),
          ]}
        />
      </div>
      {#if showSpecDropdown || issueSpecSearch.trim() !== '' || issueSpecTypeFilter !== '' || issueSpecFeatureFilter !== ''}
        <div class="spec-dropdown" data-testid="issue-spec-options">
          <div class="spec-dropdown-head">
            <span class="muted">候補 {filteredAvailableSpecs.length} / {availableSpecs.length} 件（クリックで追加）</span>
            <button
              type="button"
              class="btn ghost small"
              onclick={() => {
                showSpecDropdown = false;
                issueSpecSearch = '';
                issueSpecTypeFilter = '';
                issueSpecFeatureFilter = '';
              }}
            >
              閉じる
            </button>
          </div>
          {#if filteredAvailableSpecs.length === 0}
            <div class="spec-dropdown-empty">条件に一致する仕様がありません</div>
          {:else}
            <div class="spec-dropdown-list" role="listbox" aria-label="関連仕様の候補">
              {#each filteredAvailableSpecs as it (it.key)}
                <button
                  type="button"
                  class="spec-option-row"
                  role="option"
                  aria-selected="false"
                  data-testid="spec-option-{it.key}"
                  onclick={() => addSpecToIssue(it.key)}
                >
                  <span class="spec-opt-type badge neutral">{ITEM_TYPE_JA[it.item_type] || it.item_type}</span>
                  <code class="spec-opt-key">{it.key}</code>
                  {#if it.component}
                    <span class="spec-opt-feat">{featureLabel(it.component)}</span>
                  {/if}
                  <span class="spec-opt-title" title={it.title}>{it.title}</span>
                  <span class="spec-opt-add">+ 追加</span>
                </button>
              {/each}
            </div>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  <div class="form-grid-2">
    <div class="form-row">
      <label for="issue-ms-select">マイルストーン</label>
      <DarkSelect
        id="issue-ms-select"
        bind:value={issueMilestone}
        ariaLabel="マイルストーン"
        options={[
          { value: '', label: '未設定' },
          ...(overview?.milestones || []).map((m) => ({ value: String(m.number), label: m.title })),
        ]}
      />
    </div>
    {#if !editingIssue && overview?.projects_available && overview.projects.length > 0}
      <div class="form-row">
        <label for="issue-proj-select">Projects v2 に同時追加</label>
        <DarkSelect
          id="issue-proj-select"
          bind:value={issueProjectId}
          ariaLabel="Projects v2 に同時追加"
          options={[
            { value: '', label: '追加しない' },
            ...overview.projects.map((p) => ({ value: p.id, label: p.title })),
          ]}
        />
      </div>
    {/if}
  </div>

  <div class="form-grid-2">
    <div class="form-row">
      <label for="issue-label-pick">ラベル</label>
      <ChipPicker
        selected={issueSelectedLabels}
        options={availableLabels}
        variant="label"
        selectId="issue-label-pick"
        selectPlaceholder="+ 既存ラベルから選択"
        customPlaceholder="新規ラベル名を入力"
        customAriaLabel="新規ラベル名"
        removeAriaLabel={(lb) => `ラベル ${lb} を削除`}
        testId="issue-label-picker"
        onAdd={addLabelToIssue}
        onRemove={removeLabelFromIssue}
      />
    </div>

    <div class="form-row">
      <label for="issue-assignee-pick">担当者</label>
      <ChipPicker
        selected={issueSelectedAssignees}
        options={availableAssignees}
        variant="user"
        prefix="@"
        selectId="issue-assignee-pick"
        selectPlaceholder="+ 担当者を選択"
        customPlaceholder="GitHub ID を直接追加"
        customAriaLabel="担当者 GitHub ID"
        removeAriaLabel={(user) => `担当者 ${user} を解除`}
        testId="issue-assignee-picker"
        onAdd={addAssigneeToIssue}
        onRemove={removeAssigneeFromIssue}
      />
    </div>
  </div>

  <div class="form-row">
    <label for="issue-body-input">説明・作業内容（Markdown）</label>
    <textarea id="issue-body-input" rows="5" bind:value={issueBody} placeholder="実装方針や完了条件などを記入してください"></textarea>
  </div>

  {#snippet footer()}
    <button type="button" class="btn ghost" onclick={onClose}>キャンセル</button>
    <button type="button" class="btn primary" onclick={saveIssue} disabled={savingIssue}>
      {savingIssue ? '保存中...' : editingIssue ? '変更を保存' : 'Issue を作成'}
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
  .form-grid-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .spec-picker {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .chip-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .picker-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    max-width: 100%;
    padding: 3px 6px 3px 8px;
    border-radius: 6px;
    font-size: var(--text-xs);
    line-height: 1.3;
    border: 1px solid var(--border-strong);
    background: var(--panel-2);
    color: var(--text);
  }
  .chip-spec {
    border-color: rgba(245, 158, 11, 0.38);
    background: rgba(245, 158, 11, 0.1);
  }
  .chip-spec code {
    color: var(--amber);
    font-family: var(--mono);
    font-weight: 600;
    font-size: var(--text-xs);
  }
  .chip-sub {
    color: var(--muted);
    font-size: var(--text-xs);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 240px;
  }
  .chip-remove {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: transparent;
    border: none;
    color: var(--muted);
    padding: 2px;
    border-radius: 4px;
    cursor: pointer;
  }
  .chip-remove:hover {
    color: var(--text);
    background: rgba(255, 255, 255, 0.12);
  }
  .spec-filter-bar {
    display: grid;
    grid-template-columns: minmax(180px, 1fr) 110px 140px;
    gap: 6px;
    align-items: center;
  }
  .spec-search-wrap input {
    padding-top: 6px;
    padding-bottom: 6px;
    font-size: var(--text-sm);
  }
  .spec-dropdown {
    border: 1px solid var(--border-strong);
    border-radius: 8px;
    background: var(--bg-elev);
    overflow: hidden;
  }
  .spec-dropdown-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 5px 10px;
    border-bottom: 1px solid var(--border);
    background: var(--panel);
    font-size: var(--text-xs);
  }
  .spec-dropdown-empty {
    padding: 14px;
    text-align: center;
    color: var(--muted);
    font-size: var(--text-xs);
  }
  .spec-dropdown-list {
    max-height: 210px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
  }
  .spec-option-row {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 8px 12px;
    border: none;
    border-bottom: 1px solid rgba(238, 240, 245, 0.04);
    background: transparent;
    color: var(--text);
    text-align: left;
    font-size: var(--text-xs);
    cursor: pointer;
    transition: background-color 140ms var(--ease-out);
  }
  .spec-option-row:last-child {
    border-bottom: none;
  }
  .spec-option-row:hover {
    background: rgba(88, 166, 255, 0.1);
  }
  .spec-opt-type {
    flex-shrink: 0;
    font-size: var(--text-xs);
    padding: 1px 6px;
  }
  .spec-opt-key {
    font-family: var(--mono);
    font-weight: 600;
    color: var(--amber);
    flex-shrink: 0;
    font-size: var(--text-xs);
  }
  .spec-opt-feat {
    flex-shrink: 0;
    font-size: var(--text-xs);
    color: var(--muted);
    padding: 1px 6px;
    border-radius: 4px;
    background: rgba(255, 255, 255, 0.04);
  }
  .spec-opt-title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .spec-opt-add {
    flex-shrink: 0;
    font-size: var(--text-xs);
    color: var(--blue);
    opacity: 0.75;
  }
  .spec-option-row:hover .spec-opt-add {
    opacity: 1;
  }
</style>
