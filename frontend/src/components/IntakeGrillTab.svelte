<script lang="ts">
  // @relation(SPEC-017)
  // @relation(SPEC-020)
  import {
    apiFetch,
    type ConflictHint,
    type DraftOutput,
    type EARSSpecLint,
    type GrillQuestion,
    type Item,
    type TriageResponse,
  } from '../lib/api';
  import { GLOSSARY } from '../lib/glossary';
  import EarsCardList from './EarsCardList.svelte';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    onNotify: (msg: string) => void;
    onApproved: (primaryKey?: string) => void;
  }
  let { onNotify, onApproved }: Props = $props();

  type CreationMode = 'ai' | 'manual';
  let creationMode = $state<CreationMode>('ai');

  // --- Mode 1: AI-Assisted 3-Step Grill Workflow ---
  let rawInput = $state('');
  let loading = $state(false);
  let sessionId = $state<string | null>(null);
  let turnCount = $state(0);
  let summary = $state('');
  let readyToDraft = $state(false);
  let similarItems = $state<Item[]>([]);
  let conflicts = $state<ConflictHint[]>([]);
  let questions = $state<GrillQuestion[]>([]);
  let selectedOptions = $state<Record<string, string>>({});
  let customNote = $state('');
  let draft = $state<DraftOutput | null>(null);

  let currentStep = $derived(draft ? 3 : sessionId ? 2 : 1);

  // --- Mode 2: Manual Direct Entry Form ---
  const EARS_TEMPLATE = `## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **When** [トリガー条件が発生したとき]\n- **The** [対象コンポーネント]\n- **Shall** [検証可能な応答・結果]\n`;
  let newType = $state<'story' | 'req' | 'spec' | 'adr' | 'task'>('spec');
  let newComponent = $state('');
  let newStatus = $state('approved');
  let newTitle = $state('');
  let newBody = $state('');
  let newLintPreview = $state<EARSSpecLint | null>(null);
  let savingManual = $state(false);
  let manualLintTimer: number | undefined;
  let manualLintSeq = 0;

  $effect(() => {
    return () => clearTimeout(manualLintTimer);
  });

  function scheduleManualLint() {
    if (newType !== 'spec' || !newBody.trim()) {
      newLintPreview = null;
      return;
    }
    clearTimeout(manualLintTimer);
    const seq = ++manualLintSeq;
    const body = newBody;
    manualLintTimer = window.setTimeout(async () => {
      try {
        const res = await apiFetch<EARSSpecLint>('/api/ears/lint', {
          method: 'POST',
          body: JSON.stringify({ spec_key: 'SPEC-NEW', body_md: body }),
        });
        if (seq === manualLintSeq) newLintPreview = res;
      } catch {
        /* noop */
      }
    }, 220);
  }

  function insertTemplateForManual() {
    newBody = newBody.trim() ? `${newBody.trimEnd()}\n\n${EARS_TEMPLATE}` : EARS_TEMPLATE;
    scheduleManualLint();
  }

  async function createManualItem(e: SubmitEvent) {
    e.preventDefault();
    if (!newTitle.trim()) {
      onNotify('タイトルを入力してください');
      return;
    }
    savingManual = true;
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
      newTitle = '';
      newBody = '';
      newComponent = '';
      newLintPreview = null;
      onNotify(`${created.key} を作成しました`);
      onApproved(created.key);
    } catch (err) {
      onNotify('作成エラー: ' + (err as Error).message);
    } finally {
      savingManual = false;
    }
  }

  async function startTriage() {
    if (!rawInput.trim()) return onNotify('要望や議事録を入力してください');
    loading = true;
    try {
      const res = await apiFetch<TriageResponse>('/api/grill/triage', {
        method: 'POST',
        body: JSON.stringify({ raw_input: rawInput }),
      });
      sessionId = res.session.id;
      turnCount = res.session.turn_count;
      summary = res.triage.summary;
      similarItems = res.similar_items || [];
      conflicts = res.triage.conflicts || [];
      questions = res.triage.questions || [];
      readyToDraft = questions.length === 0;
      draft = null;
      const initSel: Record<string, string> = {};
      for (const q of questions) {
        initSel[q.id] = q.recommended || q.options[0] || '';
      }
      selectedOptions = initSel;
    } catch (e) {
      onNotify('トリアージ失敗: ' + (e as Error).message);
    } finally {
      loading = false;
    }
  }

  async function submitAnswer(forceFinish: boolean) {
    if (!sessionId) return;
    loading = true;
    try {
      const lines = questions.map((q) => `${q.id}: ${selectedOptions[q.id] || q.recommended}`);
      if (customNote.trim()) lines.push('補足: ' + customNote.trim());
      const res = await apiFetch<{
        session: { turn_count: number };
        turn: { summary: string; ready_to_draft: boolean; questions: GrillQuestion[] };
      }>(`/api/grill/sessions/${sessionId}/answer`, {
        method: 'POST',
        body: JSON.stringify({ answer: lines.join('\n'), force_finish: forceFinish }),
      });
      turnCount = res.session.turn_count;
      summary = res.turn.summary;
      questions = res.turn.questions || [];
      readyToDraft = res.turn.ready_to_draft;
      customNote = '';
      const nextSel: Record<string, string> = {};
      for (const q of questions) {
        nextSel[q.id] = q.recommended || q.options[0] || '';
      }
      selectedOptions = nextSel;
      if (readyToDraft) {
        await generateDraft();
      }
    } catch (e) {
      onNotify('回答送信失敗: ' + (e as Error).message);
    } finally {
      loading = false;
    }
  }

  async function generateDraft() {
    if (!sessionId) return;
    loading = true;
    try {
      const res = await apiFetch<{ draft: DraftOutput }>(`/api/grill/sessions/${sessionId}/draft`, { method: 'POST' });
      draft = res.draft;
    } catch (e) {
      onNotify('ドラフト生成失敗: ' + (e as Error).message);
    } finally {
      loading = false;
    }
  }

  async function approveDraft() {
    if (!sessionId || !draft) return;
    loading = true;
    try {
      const res = await apiFetch<{ created_items: Item[] }>(`/api/grill/sessions/${sessionId}/approve`, {
        method: 'POST',
        body: JSON.stringify(draft),
      });
      const created = res.created_items || [];
      const keys = created.map((i) => i.key).join(', ');
      const primary =
        created.find((i) => i.item_type === 'spec')?.key ||
        created.find((i) => i.item_type === 'req')?.key ||
        created[0]?.key ||
        '';
      onNotify(`正式採番・保存完了: ${keys}`);
      reset();
      onApproved(primary);
    } catch (e) {
      onNotify('承認失敗: ' + (e as Error).message);
    } finally {
      loading = false;
    }
  }

  function reset() {
    rawInput = '';
    sessionId = null;
    turnCount = 0;
    summary = '';
    similarItems = [];
    conflicts = [];
    questions = [];
    selectedOptions = {};
    customNote = '';
    draft = null;
  }
</script>

<div class="intake-shell">
  <div class="header intake-header">
    <h2>
      <Icon name="file-plus" size={20} class="ico-muted" />
      {GLOSSARY.navIntake.label}
      <HelpTooltip text={GLOSSARY.navIntake.help} label="要件・仕様作成の説明" align="left" />
    </h2>
    <div class="mode-segmented" role="radiogroup" aria-label="作成方式" data-testid="create-mode-tabs">
      <button
        type="button"
        role="radio"
        aria-checked={creationMode === 'ai'}
        class="mode-seg-btn {creationMode === 'ai' ? 'active' : ''}"
        onclick={() => (creationMode = 'ai')}
      >
        <Icon name="sparkles" size={13} />
        AI アシストで作成
      </button>
      <button
        type="button"
        role="radio"
        aria-checked={creationMode === 'manual'}
        class="mode-seg-btn {creationMode === 'manual' ? 'active' : ''}"
        onclick={() => (creationMode = 'manual')}
      >
        <Icon name="pencil" size={13} />
        手動で直接作成
      </button>
    </div>
  </div>

  <div class="pane-scroll">
    {#if creationMode === 'ai'}
      <div class="stepper-bar">
        <div class="stepper">
          <span class="step {currentStep >= 1 ? 'active' : ''}">
            <span class="step-num">1</span>
            要望入力
          </span>
          <Icon name="chevron-right" size={14} class="ico-muted" />
          <span class="step {currentStep >= 2 ? 'active' : ''}">
            <span class="step-num">2</span>
            深掘り質問
          </span>
          <Icon name="chevron-right" size={14} class="ico-muted" />
          <span class="step {currentStep >= 3 ? 'active' : ''}">
            <span class="step-num">3</span>
            承認・採番
          </span>
        </div>
      </div>

      <div class="card">
        <p class="muted mt-0">
          議事録や要望を入力すると、FTS5(trigram) で既存仕様との類似・矛盾を抽出し、選択式の深掘り質問から要件・仕様ドラフトを生成します。承認すると作成した仕様画面へ自動で遷移します。
        </p>
        <textarea
          bind:value={rawInput}
          placeholder="例: 設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい。管理者だけ変更可能で。"
        ></textarea>
        <div class="row-actions">
          <button class="btn" disabled={loading} onclick={startTriage}>
            <Icon name={loading ? 'loader' : 'sparkles'} size={14} class={loading ? 'spin' : ''} />
            {loading ? '処理中...' : 'AIトリアージ開始'}
          </button>
          <button class="btn ghost" onclick={reset}>
            <Icon name="rotate-ccw" size={14} />
            リセット
          </button>
        </div>
      </div>

      {#if sessionId}
        {#if similarItems.length > 0 || conflicts.length > 0}
          <div class="card">
            <h3 class="mt-0 section-h3">
              <Icon name="search" size={15} class="ico-muted" />
              類似既存仕様・矛盾候補
            </h3>
            {#each conflicts as c (c.existing_key)}
              <p><span class="badge ng">矛盾候補</span> <strong>{c.existing_key}</strong>: {c.reason}</p>
            {/each}
            {#if similarItems.length > 0}
              <ul>
                {#each similarItems as it (it.key)}
                  <li><code>{it.key}</code> [{it.item_type}] {it.title}</li>
                {/each}
              </ul>
            {/if}
          </div>
        {/if}

        <div class="card">
          <h3 class="mt-0 section-h3">
            <Icon name="sparkles" size={15} class="ico-warn" />
            AI対話（ターン {turnCount}/3）
          </h3>
          <p>{summary}</p>

          {#if !readyToDraft && questions.length > 0}
            {#each questions as q (q.id)}
              <div class="q-block">
                <div><strong>{q.id} ({q.category}):</strong> {q.question}</div>
                <div class="opt-list">
                  {#each q.options as opt (opt)}
                    <label class="opt-label">
                      <input type="radio" name={q.id} value={opt} bind:group={selectedOptions[q.id]} />
                      <span>
                        {opt}
                        {#if opt === q.recommended}
                          <span class="badge info">推奨</span>
                        {/if}
                      </span>
                    </label>
                  {/each}
                </div>
              </div>
            {/each}
            <textarea
              bind:value={customNote}
              placeholder="補足・カスタム回答があれば記入（空欄なら選択した推奨案で回答）"
              style="min-height:60px;"
            ></textarea>
            <div class="row-actions">
              <button class="btn" disabled={loading} onclick={() => submitAnswer(false)}>
                <Icon name="send" size={14} />
                回答して次へ
              </button>
              <button class="btn secondary" disabled={loading} onclick={generateDraft}>
                <Icon name="file-code" size={14} />
                ドラフト生成へ進む
              </button>
            </div>
          {:else if !draft}
            <div class="row-actions">
              <button class="btn" disabled={loading} onclick={generateDraft}>
                <Icon name="file-code" size={14} />
                仕様ドラフトを生成
              </button>
            </div>
          {/if}
        </div>

        {#if draft}
          <div class="card">
            <h3 class="mt-0 section-h3">
              <Icon name="check-circle" size={15} class="ico-ok" />
              仕様ドラフト確認・編集（一時ID）
            </h3>
            <p class="muted mt-0">承認前にタイトルや受け入れ条件を直接編集できます。承認すると正式キーを採番し、作成された仕様画面へ移動します。</p>
            {#each draft.items as item (item.temp_id)}
              <div class="q-block">
                <div class="draft-head">
                  <span class="badge warn">{item.temp_id}</span>
                  <span class="badge neutral">{item.item_type}</span>
                  <input type="text" bind:value={item.title} />
                  <input type="text" bind:value={item.component} style="max-width:140px;" placeholder="component" />
                </div>
                <textarea class="mt-8" bind:value={item.body_md}></textarea>
              </div>
            {/each}
            {#if draft.links.length > 0}
              <h4>提案リンク</h4>
              <ul>
                {#each draft.links as l, idx (idx)}
                  <li><code>{l.from_temp_id}</code> —[{l.link_type}]→ <code>{l.to_ref}</code></li>
                {/each}
              </ul>
            {/if}
            <div class="row-actions">
              <button class="btn" disabled={loading} onclick={approveDraft}>
                <Icon name="check-circle" size={14} />
                承認して正式採番・保存
              </button>
            </div>
          </div>
        {/if}
      {/if}
    {:else}
      <!-- Unified Manual Creation Form -->
      <form class="card manual-create-card" onsubmit={createManualItem} data-testid="manual-create-form">
        <div class="manual-head">
          <p class="muted mt-0 mb-0">
            ストーリー・要件・外部仕様・ADR を直接入力して採番します。保存後、作成したアイテムの詳細画面へ自動で遷移します。
          </p>
          {#if newType === 'spec'}
            <button type="button" class="btn ghost small" onclick={insertTemplateForManual}>
              <Icon name="file-plus" size={13} />
              受け入れ条件テンプレート挿入
            </button>
          {/if}
        </div>
        <div class="grid-3 mt-8">
          <select bind:value={newType} onchange={scheduleManualLint} aria-label="アイテム種別">
            <option value="story">story（ユーザーストーリー）</option>
            <option value="req">req（要件）</option>
            <option value="spec">spec（外部仕様）</option>
            <option value="adr">adr（設計判断）</option>
            <option value="task">task（タスク）</option>
          </select>
          <input type="text" bind:value={newComponent} placeholder="コンポーネント (例: verify)" aria-label="コンポーネント" />
          <select bind:value={newStatus} aria-label="ステータス">
            <option value="draft">draft</option>
            <option value="approved">approved</option>
          </select>
        </div>
        <input type="text" class="mt-8" bind:value={newTitle} placeholder="タイトル" aria-label="タイトル" data-testid="manual-title-input" />
        <div class={newType === 'spec' && newLintPreview ? 'md-split mt-8' : 'mt-8'}>
          <textarea
            bind:value={newBody}
            oninput={scheduleManualLint}
            style="min-height:180px;"
            placeholder="Markdown本文を入力（spec は右上の「受け入れ条件テンプレート挿入」から記述できます）"
            aria-label="本文 Markdown"
          ></textarea>
          {#if newType === 'spec' && newLintPreview}
            <div class="lint-pane">
              <EarsCardList lint={newLintPreview} compact={true} />
            </div>
          {/if}
        </div>
        <div class="row-actions">
          <button type="submit" class="btn" disabled={savingManual || !newTitle.trim()} data-testid="manual-save-btn">
            <Icon name="check-circle" size={14} />
            {savingManual ? '保存中...' : '保存して詳細を開く'}
          </button>
        </div>
      </form>
    {/if}
  </div>
</div>

<style>
  .intake-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    min-width: 0;
    width: 100%;
    overflow: hidden;
  }
  .intake-header {
    margin-bottom: 10px;
    padding-bottom: 8px;
    flex-shrink: 0;
  }
  .mode-segmented {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    padding: 3px;
    border-radius: 7px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .mode-seg-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 5px 12px;
    border: none;
    border-radius: 5px;
    background: transparent;
    color: var(--muted);
    font-size: 12.5px;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.12s, color 0.12s;
  }
  .mode-seg-btn:hover {
    color: var(--text);
  }
  .mode-seg-btn.active {
    background: var(--panel-2);
    color: var(--text);
    box-shadow: inset 0 0 0 1px var(--border-strong);
  }
  .pane-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
  }
  .stepper-bar {
    margin-bottom: 10px;
  }
  .stepper {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 12.5px;
    flex-wrap: wrap;
  }
  .step {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--muted);
  }
  .step.active {
    color: var(--text);
    font-weight: 600;
  }
  .step-num {
    width: 20px;
    height: 20px;
    border-radius: 999px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-size: 11px;
    font-weight: 700;
    background: var(--panel-2);
    border: 1px solid var(--border-strong);
  }
  .step.active .step-num {
    background: var(--amber);
    color: #0d1117;
    border-color: var(--amber);
  }
  .section-h3 {
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .opt-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: 8px;
  }
  .opt-label {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 8px;
    border-radius: 5px;
    background: var(--bg);
    cursor: pointer;
    font-size: 13px;
  }
  .opt-label input {
    width: auto;
  }
  .draft-head {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .manual-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .grid-3 {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
  }
  .md-split {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .lint-pane {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px;
    overflow-y: auto;
    max-height: 240px;
  }
  @media (max-width: 860px) {
    .intake-shell {
      overflow: visible;
      flex: none;
    }
    .pane-scroll {
      overflow: visible;
    }
    .grid-3,
    .md-split {
      grid-template-columns: 1fr;
    }
  }
</style>
