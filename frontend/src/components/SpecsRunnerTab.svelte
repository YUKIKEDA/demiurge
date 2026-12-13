<script lang="ts">
  // @relation(SPEC-017)
  import {
    apiFetch,
    type CodeEvidence,
    type EARSSpecLint,
    type ImplJob,
    type Item,
    type ItemDetailResponse,
    type ItemLink,
  } from '../lib/api';
  import { renderMarkdown } from '../lib/markdown';
  import DagGraph from './DagGraph.svelte';
  import EarsCardList from './EarsCardList.svelte';
  import EvidencePanel from './EvidencePanel.svelte';
  import { GLOSSARY } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    initialComponent?: string;
    initialKey?: string;
    onSelectItem?: (key: string) => void;
    onNotify: (msg: string) => void;
    onOpenLog: (title: string, log: string) => void;
  }

  let { initialComponent = '', initialKey = '', onSelectItem, onNotify, onOpenLog }: Props = $props();

  const EARS_TEMPLATE = `## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件:** （トリガーとなるイベントや条件を記述）
- **対象:** （振る舞いの主体コンポーネントを記述）
- **事後条件:** （検証可能な具体的な結果・振る舞いを記述）`;

  let items = $state<Item[]>([]);
  let jobs = $state<ImplJob[]>([]);
  let jobsExpanded = $state(false);
  let searchQuery = $state('');
  let filterType = $state('');
  let filterStatus = $state('');
  let filterComponent = $state('');

  let selectedItem = $state<Item | null>(null);
  let selectedLinks = $state<ItemLink[]>([]);
  let selectedEARS = $state<EARSSpecLint | null>(null);
  let selectedImpls = $state<CodeEvidence[]>([]);
  let selectedTests = $state<CodeEvidence[]>([]);

  let editMode = $state(false);
  let editTitle = $state('');
  let editBody = $state('');
  let editStatus = $state('');
  let editComponent = $state('');
  let liveLintPreview = $state<EARSSpecLint | null>(null);
  let promptPreview = $state('');

  let showNewForm = $state(false);
  let newType = $state<'story' | 'req' | 'spec' | 'adr' | 'task'>('spec');
  let newComponent = $state('');
  let newStatus = $state('approved');
  let newTitle = $state('');
  let newBody = $state('');
  let newLintPreview = $state<EARSSpecLint | null>(null);

  let editLintTimer: number | undefined;
  let editLintSeq = 0;
  let newLintTimer: number | undefined;
  let newLintSeq = 0;

  $effect(() => {
    filterComponent = initialComponent;
    loadItems();
    loadJobs();
    if (initialKey) {
      selectItem(initialKey, false);
    } else {
      selectedItem = null;
      selectedLinks = [];
      selectedEARS = null;
      selectedImpls = [];
      selectedTests = [];
    }
    return () => {
      clearTimeout(editLintTimer);
      clearTimeout(newLintTimer);
    };
  });

  function typeIcon(t: string): IconName {
    switch (t) {
      case 'story':
        return 'users';
      case 'req':
        return 'target';
      case 'spec':
        return 'file-code';
      case 'adr':
        return 'scale';
      default:
        return 'check-square';
    }
  }

  export async function loadItems() {
    try {
      if (searchQuery.trim()) {
        items = await apiFetch<Item[]>(`/api/items/search?q=${encodeURIComponent(searchQuery.trim())}`);
      } else {
        const p = new URLSearchParams();
        if (filterType) p.set('type', filterType);
        if (filterStatus) p.set('status', filterStatus);
        if (filterComponent.trim()) p.set('component', filterComponent.trim());
        items = await apiFetch<Item[]>(`/api/items?${p.toString()}`);
      }
    } catch (e) {
      onNotify('一覧取得エラー: ' + (e as Error).message);
    }
  }

  export async function loadJobs() {
    try {
      jobs = await apiFetch<ImplJob[]>('/api/runner/jobs');
    } catch {
      /* noop */
    }
  }

  async function selectItem(key: string, pushHistory = true) {
    if (pushHistory) {
      onSelectItem?.(key);
    }
    try {
      const res = await apiFetch<ItemDetailResponse>(`/api/items/${encodeURIComponent(key)}`);
      selectedItem = res.item;
      selectedLinks = res.links || [];
      selectedEARS = res.ears || null;
      selectedImpls = res.implementations || [];
      selectedTests = res.tests || [];
      editMode = false;
      promptPreview = '';
      editTitle = res.item.title;
      editBody = res.item.body_md;
      editStatus = res.item.status;
      editComponent = res.item.component;
      liveLintPreview = res.ears || null;
    } catch (e) {
      onNotify('詳細取得エラー: ' + (e as Error).message);
    }
  }

  function scheduleEditLint() {
    if (!selectedItem || selectedItem.item_type !== 'spec') return;
    clearTimeout(editLintTimer);
    const seq = ++editLintSeq;
    const specKey = selectedItem.key;
    const body = editBody;
    editLintTimer = window.setTimeout(async () => {
      try {
        const res = await apiFetch<EARSSpecLint>('/api/ears/lint', {
          method: 'POST',
          body: JSON.stringify({ spec_key: specKey, body_md: body }),
        });
        if (seq === editLintSeq) liveLintPreview = res;
      } catch {
        /* noop */
      }
    }, 220);
  }

  function scheduleNewLint() {
    if (newType !== 'spec' || !newBody.trim()) {
      newLintPreview = null;
      return;
    }
    clearTimeout(newLintTimer);
    const seq = ++newLintSeq;
    const body = newBody;
    newLintTimer = window.setTimeout(async () => {
      try {
        const res = await apiFetch<EARSSpecLint>('/api/ears/lint', {
          method: 'POST',
          body: JSON.stringify({ spec_key: 'SPEC-NEW', body_md: body }),
        });
        if (seq === newLintSeq) newLintPreview = res;
      } catch {
        /* noop */
      }
    }, 220);
  }

  function insertTemplateForNew() {
    newBody = newBody.trim() ? `${newBody.trimEnd()}\n\n${EARS_TEMPLATE}` : EARS_TEMPLATE;
    scheduleNewLint();
  }

  function insertTemplateForEdit() {
    editBody = editBody.trim() ? `${editBody.trimEnd()}\n\n${EARS_TEMPLATE}` : EARS_TEMPLATE;
    scheduleEditLint();
  }

  async function saveEdit() {
    if (!selectedItem) return;
    try {
      const updated = await apiFetch<Item>(`/api/items/${encodeURIComponent(selectedItem.key)}`, {
        method: 'PUT',
        body: JSON.stringify({
          title: editTitle,
          body_md: editBody,
          status: editStatus,
          component: editComponent,
          change_note: 'UIから更新',
        }),
      });
      onNotify(`${updated.key} を更新しました`);
      await selectItem(updated.key, false);
      loadItems();
    } catch (e) {
      onNotify('更新エラー: ' + (e as Error).message);
    }
  }

  async function deleteSelected() {
    if (!selectedItem || !confirm(`${selectedItem.key} を削除しますか？`)) return;
    try {
      await apiFetch(`/api/items/${encodeURIComponent(selectedItem.key)}`, { method: 'DELETE' });
      onNotify(`${selectedItem.key} を削除しました`);
      selectedItem = null;
      selectedEARS = null;
      loadItems();
    } catch (e) {
      onNotify('削除エラー: ' + (e as Error).message);
    }
  }

  async function createNewItem() {
    if (!newTitle.trim()) return onNotify('タイトルを入力してください');
    try {
      const created = await apiFetch<Item>('/api/items', {
        method: 'POST',
        body: JSON.stringify({
          item_type: newType,
          component: newComponent.trim(),
          status: newStatus,
          title: newTitle.trim(),
          body_md: newBody,
        }),
      });
      showNewForm = false;
      newTitle = '';
      newBody = '';
      newLintPreview = null;
      onNotify(`${created.key} を作成しました`);
      await loadItems();
      await selectItem(created.key);
    } catch (e) {
      onNotify('作成エラー: ' + (e as Error).message);
    }
  }

  async function startRunner(mode: 'local' | 'github') {
    if (!selectedItem) return;
    try {
      const job = await apiFetch<ImplJob>('/api/runner/start', {
        method: 'POST',
        body: JSON.stringify({ spec_key: selectedItem.key, mode }),
      });
      onNotify(`実装ジョブ完了 (${mode}): ${job.status}`);
      jobsExpanded = true;
      loadJobs();
      loadItems();
    } catch (e) {
      onNotify('実装ジョブエラー: ' + (e as Error).message);
    }
  }

  async function loadPromptPreview() {
    if (!selectedItem) return;
    try {
      const r = await apiFetch<{ prompt: string }>(`/api/runner/prompt/${encodeURIComponent(selectedItem.key)}`);
      promptPreview = r.prompt;
    } catch (e) {
      onNotify('プロンプト取得失敗: ' + (e as Error).message);
    }
  }
</script>

<div class="specs-shell">
  <div class="header specs-header">
    <h2>
      <Icon name="file-code" size={20} class="ico-muted" />
      {GLOSSARY.navSpecs.label}
      <HelpTooltip text={GLOSSARY.navSpecs.help} label="仕様一覧の説明" align="left" />
    </h2>
    <button class="btn" onclick={() => (showNewForm = !showNewForm)}>
      <Icon name="plus" size={14} />
      新規アイテム
    </button>
  </div>

  <div class="card filter-bar">
    <div class="search-wrap">
      <Icon name="search" size={14} class="search-ico" />
      <input
        type="text"
        bind:value={searchQuery}
        placeholder="FTS5検索 (例: リトライ / SPEC-001)"
        onkeydown={(e) => e.key === 'Enter' && loadItems()}
      />
    </div>
    <select bind:value={filterType} onchange={loadItems} aria-label="種別フィルタ">
      <option value="">全種別</option>
      <option value="story">story (ユーザーストーリー)</option>
      <option value="req">req (要件)</option>
      <option value="spec">spec (外部仕様)</option>
      <option value="adr">adr (意思決定)</option>
      <option value="task">task</option>
    </select>
    <select bind:value={filterStatus} onchange={loadItems} aria-label="ステータスフィルタ">
      <option value="">全ステータス</option>
      <option value="draft">draft</option>
      <option value="approved">approved</option>
      <option value="in_progress">in_progress</option>
      <option value="done">done</option>
    </select>
    <input
      type="text"
      bind:value={filterComponent}
      placeholder="コンポーネント"
      onkeydown={(e) => e.key === 'Enter' && loadItems()}
    />
    <button class="btn secondary" onclick={loadItems}>
      <Icon name="search" size={14} />
      検索
    </button>
  </div>

  {#if showNewForm}
    <div class="card new-form-card">
      <div class="item-row-top">
        <h3 class="mt-0 mb-0">新規アイテム作成</h3>
        {#if newType === 'spec'}
          <button class="btn ghost small" onclick={insertTemplateForNew}>
            <Icon name="file-plus" size={13} />
            受け入れ条件テンプレート挿入
          </button>
        {/if}
      </div>
      <div class="grid-3 mt-8">
        <select bind:value={newType} onchange={scheduleNewLint}>
          <option value="story">story</option>
          <option value="req">req</option>
          <option value="spec">spec</option>
          <option value="adr">adr</option>
          <option value="task">task</option>
        </select>
        <input type="text" bind:value={newComponent} placeholder="コンポーネント (例: verify)" />
        <select bind:value={newStatus}>
          <option value="draft">draft</option>
          <option value="approved">approved</option>
        </select>
      </div>
      <input type="text" class="mt-8" bind:value={newTitle} placeholder="タイトル" />
      <div class={newType === 'spec' && newLintPreview ? 'md-split mt-8' : 'mt-8'}>
        <textarea
          bind:value={newBody}
          oninput={scheduleNewLint}
          style="min-height:140px;"
          placeholder="Markdown本文を入力（spec は右上の「受け入れ条件テンプレート挿入」から記述できます）"
        ></textarea>
        {#if newType === 'spec' && newLintPreview}
          <div class="lint-pane">
            <EarsCardList lint={newLintPreview} compact={true} />
          </div>
        {/if}
      </div>
      <div class="row-actions">
        <button class="btn" onclick={createNewItem}>
          <Icon name="check-circle" size={14} />
          保存（自動採番）
        </button>
        <button class="btn secondary" onclick={() => (showNewForm = false)}>キャンセル</button>
      </div>
    </div>
  {/if}

  <div class="split-layout">
    <div class="list-pane">
      <div class="list-head">
        <span>アイテム一覧</span>
        <span class="badge neutral">{items.length}</span>
      </div>
      {#if items.length === 0}
        <p class="muted empty-pad">条件に一致するアイテムがありません。</p>
      {:else}
        <div class="list-body">
          {#each items as it (it.key)}
            <button class="item-row {selectedItem?.key === it.key ? 'selected' : ''}" onclick={() => selectItem(it.key)}>
              <div class="item-row-top">
                <span class="item-key-wrap">
                  <Icon name={typeIcon(it.item_type)} size={13} class="ico-muted" />
                  <span class="item-key">{it.key}</span>
                </span>
                <span class="item-comp">{it.component || '-'}</span>
              </div>
              <div class="item-title">{it.title}</div>
            </button>
          {/each}
        </div>
      {/if}
    </div>

    <div class="card detail-pane">
      {#if !selectedItem}
        <div class="empty-detail muted">
          <Icon name="file-code" size={28} class="ico-muted" />
          <p class="mb-0">左の一覧から要件・仕様・ADR を選択してください。</p>
        </div>
      {:else}
        <div class="item-row-top">
          <h3 class="mt-0 mb-0 detail-title">
            <Icon name={typeIcon(selectedItem.item_type)} size={17} class="ico-muted" />
            <span class="item-key">{selectedItem.key}</span>
            <span>{selectedItem.title}</span>
          </h3>
          <div class="row-actions" style="margin-top:0;">
            {#if editMode && selectedItem.item_type === 'spec'}
              <button class="btn ghost small" onclick={insertTemplateForEdit}>
                <Icon name="file-plus" size={13} />
                テンプレート挿入
              </button>
            {/if}
            <button
              class="btn secondary small"
              onclick={() => {
                editMode = !editMode;
                if (editMode) scheduleEditLint();
              }}
            >
              <Icon name={editMode ? 'eye' : 'pencil'} size={13} />
              {editMode ? 'プレビュー' : '編集'}
            </button>
            <button class="btn danger small" onclick={deleteSelected}>
              <Icon name="trash" size={13} />
              削除
            </button>
          </div>
        </div>
        <p class="muted" style="font-size:12px;">
          種別: {selectedItem.item_type} / 状態: {selectedItem.status} / コンポーネント: {selectedItem.component || '-'}
        </p>

        <DagGraph current={selectedItem} links={selectedLinks} onSelectKey={selectItem} />

        {#if editMode}
          <div class="grid-3">
            <input type="text" bind:value={editTitle} placeholder="タイトル" />
            <input type="text" bind:value={editComponent} placeholder="コンポーネント" />
            <select bind:value={editStatus}>
              <option value="draft">draft</option>
              <option value="approved">approved</option>
              <option value="in_progress">in_progress</option>
              <option value="done">done</option>
              <option value="deprecated">deprecated</option>
            </select>
          </div>
          <div class="md-split mt-8">
            <textarea bind:value={editBody} oninput={scheduleEditLint} style="min-height:220px;"></textarea>
            {#if selectedItem.item_type === 'spec' && liveLintPreview}
              <div class="lint-pane">
                <EarsCardList lint={liveLintPreview} compact={true} />
              </div>
            {:else}
              <div class="md-rendered">{@html renderMarkdown(editBody)}</div>
            {/if}
          </div>
          <div class="row-actions">
            <button class="btn" onclick={saveEdit}>
              <Icon name="check-circle" size={14} />
              変更を保存（リビジョン記録）
            </button>
          </div>
        {:else if selectedItem.item_type === 'spec' && selectedEARS}
          <EarsCardList lint={selectedEARS} />
          <EvidencePanel implementations={selectedImpls} tests={selectedTests} />
        {:else}
          <div class="md-rendered">{@html renderMarkdown(selectedItem.body_md)}</div>
        {/if}

        {#if selectedItem.item_type === 'spec'}
          <div class="row-actions" style="border-top:1px solid var(--border); padding-top:12px; margin-top:14px;">
            <button class="btn" onclick={() => startRunner('local')}>
              <Icon name="terminal" size={14} />
              ローカル実行型で実装
            </button>
            <button class="btn secondary" onclick={() => startRunner('github')}>
              <Icon name="git-pull-request" size={14} />
              GitHub委譲型 (Issue)
            </button>
            <button class="btn ghost" onclick={loadPromptPreview}>
              <Icon name="code" size={14} />
              プロンプト確認
            </button>
          </div>
        {/if}

        {#if promptPreview}
          <h4 class="mt-8">生成された実装プロンプト</h4>
          <pre class="log-view">{promptPreview}</pre>
        {/if}
      {/if}
    </div>
  </div>

  <!-- Collapsible bottom drawer for implementation job history (SPEC-017) -->
  <div class="jobs-drawer" class:expanded={jobsExpanded}>
    <button
      type="button"
      class="jobs-drawer-toggle"
      aria-expanded={jobsExpanded}
      onclick={() => (jobsExpanded = !jobsExpanded)}
    >
      <span class="jobs-drawer-title">
        <Icon name={jobsExpanded ? 'chevron-down' : 'chevron-right'} size={14} class="ico-muted" />
        <Icon name="terminal" size={14} class="ico-muted" />
        実装ジョブ履歴
        <span class="badge neutral">{jobs.length}</span>
      </span>
      <span class="muted jobs-drawer-hint">{jobsExpanded ? '折りたたむ' : '展開'}</span>
    </button>
    {#if jobsExpanded}
      <div class="jobs-table-wrap">
        <table>
          <thead>
            <tr>
              <th>仕様</th>
              <th>方式</th>
              <th>ステータス</th>
              <th>ブランチ / リンク</th>
              <th>実行者</th>
              <th>詳細</th>
            </tr>
          </thead>
          <tbody>
            {#if jobs.length === 0}
              <tr><td colspan="6" class="muted">まだ実行履歴はありません。</td></tr>
            {:else}
              {#each jobs as j (j.id)}
                <tr>
                  <td><code>{j.item_key}</code></td>
                  <td>{j.mode}</td>
                  <td>
                    <span class="badge {j.status === 'succeeded' ? 'ok' : j.status === 'failed' ? 'ng' : 'warn'}">{j.status}</span>
                  </td>
                  <td>
                    {#if j.pr_url}
                      <a href={j.pr_url} target="_blank" rel="noreferrer">PR</a>
                    {:else if j.issue_url}
                      <a href={j.issue_url} target="_blank" rel="noreferrer">Issue</a>
                    {:else}
                      {j.branch_name || '-'}
                    {/if}
                  </td>
                  <td>{j.started_by}</td>
                  <td>
                    <button class="btn ghost small" onclick={() => onOpenLog(`${j.item_key} 実装ジョブログ`, j.log_text)}>
                      <Icon name="terminal" size={12} />
                      ログ
                    </button>
                  </td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
</div>

<style>
  .specs-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    min-width: 0;
    width: 100%;
    overflow: hidden;
  }
  .specs-header {
    margin-bottom: 10px;
    padding-bottom: 8px;
    flex-shrink: 0;
  }
  .filter-bar {
    display: grid;
    grid-template-columns: minmax(180px, 2fr) repeat(3, minmax(0, 1fr)) auto;
    gap: 8px;
    align-items: center;
    padding: 10px 12px;
    margin-bottom: 10px;
    flex-shrink: 0;
    min-width: 0;
  }
  .filter-bar > * {
    min-width: 0;
  }
  @media (max-width: 1120px) {
    .filter-bar {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .filter-bar .search-wrap {
      grid-column: 1 / -1;
    }
  }
  .new-form-card {
    flex-shrink: 0;
    max-height: 46vh;
    overflow-y: auto;
    margin-bottom: 10px;
  }
  .split-layout {
    display: grid;
    grid-template-columns: minmax(240px, 300px) minmax(0, 1fr);
    gap: 12px;
    align-items: stretch;
    flex: 1;
    min-height: 0;
    min-width: 0;
    overflow: hidden;
  }
  .list-pane {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
    height: 100%;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .list-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 14px;
    border-bottom: 1px solid var(--border);
    font-size: 12.5px;
    font-weight: 700;
    flex-shrink: 0;
  }
  .list-body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }
  .detail-pane {
    height: 100%;
    min-height: 0;
    min-width: 0;
    margin-bottom: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
  }
  .empty-pad {
    padding: 14px;
    margin: 0;
  }
  .item-row {
    width: 100%;
    text-align: left;
    background: transparent;
    border: none;
    border-bottom: 1px solid var(--border);
    padding: 10px 14px;
    cursor: pointer;
    color: var(--text);
    transition: background 0.1s ease;
  }
  .item-row:last-child {
    border-bottom: none;
  }
  .item-row:hover {
    background: rgba(255, 255, 255, 0.03);
  }
  .item-row.selected {
    background: var(--panel-2);
    box-shadow: inset 3px 0 0 var(--amber);
  }
  .item-row-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .item-key-wrap {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .item-key {
    font-weight: 700;
    color: var(--text);
    font-family: var(--mono);
    font-size: 12px;
  }
  .item-comp {
    font-family: var(--mono);
    font-size: 11px;
    color: var(--muted);
  }
  .item-title {
    margin-top: 4px;
    font-size: 13px;
    font-weight: 500;
    color: #c9d1d9;
  }
  .detail-title {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .empty-detail {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    flex: 1;
    padding: 36px 16px;
    text-align: center;
  }
  .md-split {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .lint-pane {
    max-height: 320px;
    overflow-y: auto;
  }
  .jobs-drawer {
    flex-shrink: 0;
    margin-top: 10px;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
  }
  .jobs-drawer-toggle {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 8px 12px;
    background: transparent;
    border: none;
    color: var(--text);
    cursor: pointer;
    font-size: 12.5px;
    font-weight: 600;
  }
  .jobs-drawer-toggle:hover {
    background: rgba(255, 255, 255, 0.03);
  }
  .jobs-drawer-title {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .jobs-drawer-hint {
    font-size: 11.5px;
    font-weight: 400;
  }
  .jobs-table-wrap {
    border-top: 1px solid var(--border);
    max-height: 200px;
    overflow: auto;
    padding: 4px 12px 10px;
  }
  @media (max-width: 860px) {
    .specs-shell {
      overflow: visible;
      flex: none;
    }
    .split-layout {
      grid-template-columns: 1fr;
      overflow: visible;
      flex: none;
    }
    .list-pane {
      height: auto;
      max-height: 42vh;
    }
    .detail-pane {
      height: auto;
      overflow: visible;
    }
  }
</style>
