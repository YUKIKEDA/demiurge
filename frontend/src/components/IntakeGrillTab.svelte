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
  import { confirmDiscardIfDirty, handleBeforeUnloadGuard } from '../lib/editGuard';
  import { FEATURE_CATALOG, ITEM_TYPE_JA, STATUS_JA, canonicalFeatureId, featureLabel } from '../lib/features';
  import { renderMarkdown } from '../lib/markdown';
  import { onMount } from 'svelte';
  import { GLOSSARY, linkTypeJa } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import DarkSelect from './DarkSelect.svelte';
  import EarsCardList from './EarsCardList.svelte';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    initialMode?: string;
    onRouteChange?: (patch: { mode?: string }, replace?: boolean) => void;
    onNotify: NotifyFn;
    onApproved: (primaryKey?: string) => void;
    onOpenDiscovery?: () => void;
    onDirtyChange?: (dirty: boolean) => void;
    prefillPrompt?: string;
    onConsumedPrefill?: () => void;
  }
  let {
    initialMode = '',
    onRouteChange,
    onNotify,
    onApproved,
    onOpenDiscovery,
    onDirtyChange,
    prefillPrompt = '',
    onConsumedPrefill,
  }: Props = $props();

  type CreationMode = 'ai' | 'manual';
  type WizardStep = 1 | 2 | 3;
  let creationMode = $state<CreationMode>('ai');

  $effect(() => {
    const next: CreationMode = initialMode === 'manual' ? 'manual' : 'ai';
    if (creationMode !== next) {
      creationMode = next;
    }
  });

  // --- Mode 1: AI-Assisted 3-Step Grill Wizard ---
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
  let editingDraftBody = $state<Record<string, boolean>>({});

  let viewStep = $state<WizardStep>(1);
  let expandedSimilarKey = $state<string | null>(null);
  let showStep3Similar = $state(false);

  let maxReachedStep = $derived<WizardStep>(draft ? 3 : sessionId ? 2 : 1);

  const ITEM_TYPE_LABEL: Record<string, string> = ITEM_TYPE_JA;

  const BODY_FIELD_LABEL: Record<string, string> = {
    story: '本文（対象ユーザー・達成したいこと・提供価値）',
    req: '本文（業務要件・背景・制約）',
    spec: '本文・受け入れ条件（事前条件・対象・事後条件の構造化 Markdown）',
    adr: '本文（決定事項・背景・採用理由）',
    task: '本文（作業内容・完了条件）',
  };

  function itemTypeLabel(t: string): string {
    return ITEM_TYPE_LABEL[t] ?? t;
  }

  function bodyFieldLabel(t: string): string {
    return BODY_FIELD_LABEL[t] ?? '本文（Markdown）';
  }

  function conflictReasonFor(key: string): string | null {
    const found = conflicts.find((c) => c.existing_key === key);
    return found ? found.reason : null;
  }

  function toggleSimilarPreview(key: string) {
    expandedSimilarKey = expandedSimilarKey === key ? null : key;
  }

  function goToStep(step: WizardStep) {
    if (step <= maxReachedStep) {
      viewStep = step;
    }
  }

  // --- Mode 2: Manual Direct Entry Form ---
  const AC_TEMPLATE = `## 受け入れ条件\n\n### AC-1 (Event-driven)\n- **事前条件:** （トリガーとなるイベントや条件を記述）\n- **対象:** （振る舞いの主体となる機能・コンポーネントを記述）\n- **事後条件:** （検証可能な具体的な結果・振る舞いを記述）\n`;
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
    if (prefillPrompt && prefillPrompt.trim()) {
      creationMode = 'ai';
      viewStep = 1;
      rawInput = prefillPrompt.trim();
      onConsumedPrefill?.();
    }
  });

  let isDirty = $derived(
    creationMode === 'ai'
      ? Boolean(rawInput.trim() || sessionId !== null || draft !== null)
      : Boolean(newTitle.trim() || newBody.trim() || newComponent.trim()),
  );

  function onBeforeUnload(e: BeforeUnloadEvent) {
    handleBeforeUnloadGuard(true, e);
  }

  $effect(() => {
    const dirty = isDirty;
    onDirtyChange?.(dirty);
    if (!dirty) {
      return () => onDirtyChange?.(false);
    }
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => {
      window.removeEventListener('beforeunload', onBeforeUnload);
      onDirtyChange?.(false);
    };
  });

  function switchCreationMode(next: CreationMode) {
    if (next === creationMode) return;
    if (!confirmDiscardIfDirty(isDirty)) return;
    if (creationMode === 'ai') {
      reset();
    } else {
      newTitle = '';
      newBody = '';
      newComponent = '';
      newLintPreview = null;
    }
    creationMode = next;
    onDirtyChange?.(false);
    onRouteChange?.({ mode: next === 'manual' ? 'manual' : '' });
  }


  onMount(() => {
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
    newBody = newBody.trim() ? `${newBody.trimEnd()}\n\n${AC_TEMPLATE}` : AC_TEMPLATE;
    scheduleManualLint();
  }

  async function createManualItem(e: SubmitEvent) {
    e.preventDefault();
    if (!newTitle.trim()) {
      onNotify('タイトルを入力してください', 'info');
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
      onDirtyChange?.(false);
      onNotify(`${created.key} を作成しました`, 'success');
      onApproved(created.key);
    } catch (err) {
      onNotify('作成エラー: ' + (err as Error).message, 'error');
    } finally {
      savingManual = false;
    }
  }

  async function startTriage() {
    if (!rawInput.trim()) return onNotify('要望や議事録を入力してください', 'info');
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
      expandedSimilarKey = null;
      const initSel: Record<string, string> = {};
      for (const q of questions) {
        initSel[q.id] = q.recommended || q.options[0] || '';
      }
      selectedOptions = initSel;
      viewStep = 2;
    } catch (e) {
      onNotify('トリアージ失敗: ' + (e as Error).message, 'error');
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
      onNotify('回答送信失敗: ' + (e as Error).message, 'error');
    } finally {
      loading = false;
    }
  }

  async function generateDraft() {
    if (!sessionId) return;
    loading = true;
    try {
      const res = await apiFetch<{ draft: DraftOutput }>(`/api/grill/sessions/${sessionId}/draft`, { method: 'POST' });
      const nextDraft = res.draft;
      for (const item of nextDraft.items) {
        const norm = canonicalFeatureId(item.component);
        if (norm) item.component = norm;
      }
      draft = nextDraft;
      editingDraftBody = {};
      viewStep = 3;
    } catch (e) {
      onNotify('ドラフト生成失敗: ' + (e as Error).message, 'error');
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
      onNotify(`正式採番・保存完了: ${keys}`, 'success');
      reset();
      onDirtyChange?.(false);
      onApproved(primary);
    } catch (e) {
      onNotify('承認失敗: ' + (e as Error).message, 'error');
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
    viewStep = 1;
    expandedSimilarKey = null;
    showStep3Similar = false;
  }
</script>

<div class="intake-shell">
  <div class="header intake-header">
    <h2>
      <Icon name="file-plus" size={20} class="ico-muted" />
      {GLOSSARY.navIntake.label}
      <HelpTooltip text={GLOSSARY.navIntake.help} label="要件・仕様作成の説明" align="left" />
      {#if isDirty}
        <span class="badge warn" data-testid="intake-unsaved-badge">入力中</span>
      {/if}
    </h2>
    <div class="intake-header-right">
      <div class="mode-segmented" role="radiogroup" aria-label="作成方式" data-testid="create-mode-tabs">
        <button
          type="button"
          role="radio"
          aria-checked={creationMode === 'ai'}
          class="mode-seg-btn {creationMode === 'ai' ? 'active' : ''}"
          onclick={() => switchCreationMode('ai')}
        >
          <Icon name="sparkles" size={13} />
          AI アシストで作成
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={creationMode === 'manual'}
          class="mode-seg-btn {creationMode === 'manual' ? 'active' : ''}"
          onclick={() => switchCreationMode('manual')}
        >
          <Icon name="pencil" size={13} />
          手動で直接作成
        </button>
      </div>
    </div>
  </div>

  <div class="pane-scroll">
    {#if creationMode === 'ai'}
      <!-- Interactive 3-Step Wizard Stepper -->
      <div class="stepper-bar">
        <div class="stepper" role="tablist" aria-label="AI作成ステップ">
          <button
            type="button"
            role="tab"
            aria-selected={viewStep === 1}
            class="step {viewStep === 1 ? 'current' : ''} {maxReachedStep > 1 ? 'done' : ''}"
            onclick={() => goToStep(1)}
            data-testid="wizard-step-1"
          >
            <span class="step-num">{maxReachedStep > 1 && viewStep !== 1 ? '✓' : '1'}</span>
            要望入力
          </button>
          <Icon name="chevron-right" size={14} class="ico-muted" />
          <button
            type="button"
            role="tab"
            aria-selected={viewStep === 2}
            disabled={maxReachedStep < 2}
            class="step {viewStep === 2 ? 'current' : ''} {maxReachedStep > 2 ? 'done' : ''}"
            onclick={() => goToStep(2)}
            data-testid="wizard-step-2"
          >
            <span class="step-num">{maxReachedStep > 2 && viewStep !== 2 ? '✓' : '2'}</span>
            深掘り質問
          </button>
          <Icon name="chevron-right" size={14} class="ico-muted" />
          <button
            type="button"
            role="tab"
            aria-selected={viewStep === 3}
            disabled={maxReachedStep < 3}
            class="step {viewStep === 3 ? 'current' : ''}"
            onclick={() => goToStep(3)}
            data-testid="wizard-step-3"
          >
            <span class="step-num">3</span>
            承認・採番
          </button>
        </div>
        {#if sessionId}
          <button type="button" class="btn ghost small" onclick={reset}>
            <Icon name="rotate-ccw" size={13} />
            最初からやり直す
          </button>
        {/if}
      </div>

      <!-- STEP 1: Request Input -->
      {#if viewStep === 1}
        <div class="card" data-testid="wizard-panel-1">
          <h3 class="mt-0 section-h3">
            <Icon name="file-plus" size={15} class="ico-muted" />
            ステップ 1: 要望・議事録の入力
          </h3>
          <p class="muted mt-0">
            解決したい課題や要望を入力してください。AI が既存仕様との類似・矛盾を照合し、まず価値軸（ユーザーストーリー）から深掘り質問を作成します。
          </p>
          <label class="field-label" for="ai-raw-input">要望・議事録・背景メモ</label>
          <textarea
            id="ai-raw-input"
            bind:value={rawInput}
            placeholder="例: 設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい。管理者だけ変更可能で。"
          ></textarea>
          <div class="row-actions">
            <button type="button" class="btn" disabled={loading} onclick={startTriage} data-testid="start-triage-btn">
              <Icon name={loading ? 'loader' : 'sparkles'} size={14} class={loading ? 'spin' : ''} />
              {loading ? '分析中...' : sessionId ? '要望を更新して再トリアージ' : 'AIトリアージ開始'}
            </button>
            {#if sessionId}
              <button type="button" class="btn secondary" onclick={() => goToStep(2)}>
                深掘り質問へ進む
                <Icon name="arrow-right" size={14} />
              </button>
            {/if}
            {#if rawInput.trim()}
              <button type="button" class="btn ghost" onclick={reset}>
                <Icon name="rotate-ccw" size={14} />
                クリア
              </button>
            {/if}
            {#if onOpenDiscovery}
              <button
                type="button"
                class="btn ghost small"
                data-testid="intake-open-discovery-btn"
                onclick={onOpenDiscovery}
              >
                市場分析の提案キューを開く
              </button>
            {/if}
          </div>
        </div>
      {/if}

      <!-- STEP 2: Similar/Conflict Inspection & Value-First Grilling -->
      {#if viewStep === 2 && sessionId}
        <div class="step-context-bar" data-testid="wizard-panel-2">
          <div class="step-context-text">
            <span class="badge neutral">入力要望</span>
            <span class="step-context-snippet">{rawInput}</span>
          </div>
          <button type="button" class="btn ghost small" onclick={() => goToStep(1)} data-testid="back-to-step-1-btn">
            <Icon name="arrow-left" size={13} />
            要望入力に戻る
          </button>
        </div>

        {#if similarItems.length > 0 || conflicts.length > 0}
          <div class="card similar-card {conflicts.length > 0 ? 'has-conflicts' : ''}" data-testid="similar-candidates-card">
            <div class="similar-header">
              <h3 class="mt-0 mb-0 section-h3">
                <Icon name={conflicts.length > 0 ? 'alert-triangle' : 'search'} size={15} class={conflicts.length > 0 ? 'ico-warn' : 'ico-blue'} />
                類似既存仕様・矛盾候補
              </h3>
              <div class="similar-counts">
                {#if conflicts.length > 0}
                  <span class="badge ng">矛盾候補 {conflicts.length}件</span>
                {/if}
                {#if similarItems.length > 0}
                  <span class="badge info">類似仕様 {similarItems.length}件</span>
                {/if}
              </div>
            </div>
            <p class="muted similar-hint">
              クリックすると本文・受け入れ条件をその場で展開確認できます。既存仕様と重複・矛盾がないか確認したうえで下の質問に回答してください。
            </p>

            {#if conflicts.length > 0}
              <div class="conflict-alert-list">
                {#each conflicts as c (c.existing_key)}
                  <div class="conflict-alert-row">
                    <span class="badge ng">矛盾候補</span>
                    <code>{c.existing_key}</code>
                    <span>{c.reason}</span>
                  </div>
                {/each}
              </div>
            {/if}

            {#if similarItems.length > 0}
              <div class="similar-list">
                {#each similarItems as it (it.key)}
                  {@const isExpanded = expandedSimilarKey === it.key}
                  {@const cReason = conflictReasonFor(it.key)}
                  <div class="similar-item {isExpanded ? 'expanded' : ''} {cReason ? 'conflict' : ''}" data-testid="similar-item-card">
                    <button
                      type="button"
                      class="similar-item-head"
                      aria-expanded={isExpanded}
                      onclick={() => toggleSimilarPreview(it.key)}
                    >
                      <div class="similar-item-main">
                        <code class="similar-key">{it.key}</code>
                        <span class="badge neutral">{itemTypeLabel(it.item_type)}</span>
                        {#if it.component}
                          <span class="badge subtle">{featureLabel(it.component)}</span>
                        {/if}
                        {#if cReason}
                          <span class="badge ng">矛盾注意</span>
                        {/if}
                        <span class="similar-title">{it.title}</span>
                      </div>
                      <span class="similar-expand-hint">
                        {isExpanded ? '閉じる' : '詳細を見る'}
                        <Icon name={isExpanded ? 'chevron-down' : 'chevron-right'} size={13} />
                      </span>
                    </button>
                    {#if isExpanded}
                      <div class="similar-item-body" data-testid="similar-item-preview">
                        {#if cReason}
                          <div class="conflict-inline-note">
                            <Icon name="alert-triangle" size={13} class="ico-warn" />
                            <span>矛盾指摘: {cReason}</span>
                          </div>
                        {/if}
                        <pre class="similar-body-md">{it.body_md || '（本文なし）'}</pre>
                        <div class="similar-body-actions">
                          <a
                            class="btn ghost small"
                            href={`/?tab=specs&item=${encodeURIComponent(it.key)}`}
                            target="_blank"
                            rel="noopener noreferrer"
                          >
                            <Icon name="external-link" size={12} />
                            仕様一覧を別タブで開く
                          </a>
                        </div>
                      </div>
                    {/if}
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        {/if}

        <div class="card">
          <div class="step-decision-head">
            <h3 class="mt-0 mb-0 section-h3">
              <Icon name="sparkles" size={15} class="ico-muted" />
              ステップ 2: AI深掘り質問（ターン {turnCount}/3）
            </h3>
            {#if !readyToDraft && questions.length > 0}
              <div class="step-head-actions">
                <button type="button" class="btn small" disabled={loading} onclick={() => submitAnswer(false)}>
                  <Icon name={loading ? 'loader' : 'send'} size={13} class={loading ? 'spin' : ''} />
                  {loading ? '送信中...' : '回答して次へ'}
                </button>
                <button type="button" class="btn secondary small" disabled={loading} onclick={generateDraft}>
                  ドラフト生成へ進む
                </button>
              </div>
            {/if}
          </div>
          <p class="mt-8">{summary}</p>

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
            <label class="field-label mt-8" for="ai-custom-note">補足・カスタム回答（任意）</label>
            <textarea
              id="ai-custom-note"
              bind:value={customNote}
              placeholder="補足・カスタム回答があれば記入（空欄なら上で選択した案で回答します）"
              style="min-height:64px;"
            ></textarea>
            <div class="row-actions">
              <button type="button" class="btn ghost" onclick={() => goToStep(1)}>
                <Icon name="arrow-left" size={14} />
                要望入力に戻る
              </button>
              <button type="button" class="btn" disabled={loading} onclick={() => submitAnswer(false)} data-testid="submit-answer-btn">
                <Icon name={loading ? 'loader' : 'send'} size={14} class={loading ? 'spin' : ''} />
                {loading ? '送信中...' : '回答して次へ'}
              </button>
              <button type="button" class="btn secondary" disabled={loading} onclick={generateDraft}>
                <Icon name="file-code" size={14} />
                ドラフト生成へ進む
              </button>
            </div>
          {:else}
            <div class="row-actions">
              <button type="button" class="btn ghost" onclick={() => goToStep(1)}>
                <Icon name="arrow-left" size={14} />
                要望入力に戻る
              </button>
              {#if draft}
                <button type="button" class="btn" onclick={() => goToStep(3)}>
                  ドラフト確認へ進む
                  <Icon name="arrow-right" size={14} />
                </button>
                <button type="button" class="btn secondary" disabled={loading} onclick={generateDraft}>
                  <Icon name="refresh" size={14} />
                  ドラフトを再生成
                </button>
              {:else}
                <button type="button" class="btn" disabled={loading} onclick={generateDraft}>
                  <Icon name="file-code" size={14} />
                  仕様ドラフトを生成
                </button>
              {/if}
            </div>
          {/if}
        </div>
      {/if}

      <!-- STEP 3: Draft Review & Approval (Clean, no Step 1/2 clutter) -->
      {#if viewStep === 3 && draft}
        <div class="step-context-bar" data-testid="wizard-panel-3">
          <div class="step-context-actions">
            <button type="button" class="btn ghost small" onclick={() => goToStep(2)} data-testid="back-to-step-2-btn">
              <Icon name="arrow-left" size={13} />
              深掘り質問に戻る
            </button>
            <button type="button" class="btn ghost small" onclick={() => goToStep(1)}>
              要望入力を編集
            </button>
          </div>
          {#if similarItems.length > 0 || conflicts.length > 0}
            <button
              type="button"
              class="btn ghost small"
              onclick={() => (showStep3Similar = !showStep3Similar)}
            >
              <Icon name="search" size={13} />
              類似既存仕様・矛盾候補（{similarItems.length}件）を{showStep3Similar ? '隠す' : '参照'}
            </button>
          {/if}
        </div>

        {#if showStep3Similar && (similarItems.length > 0 || conflicts.length > 0)}
          <div class="card similar-card">
            <div class="similar-list">
              {#each similarItems as it (it.key)}
                {@const isExpanded = expandedSimilarKey === it.key}
                <div class="similar-item {isExpanded ? 'expanded' : ''}">
                  <button
                    type="button"
                    class="similar-item-head"
                    aria-expanded={isExpanded}
                    onclick={() => toggleSimilarPreview(it.key)}
                  >
                    <div class="similar-item-main">
                      <code class="similar-key">{it.key}</code>
                      <span class="badge neutral">{itemTypeLabel(it.item_type)}</span>
                      <span class="similar-title">{it.title}</span>
                    </div>
                    <span class="similar-expand-hint">{isExpanded ? '閉じる' : '詳細を見る'}</span>
                  </button>
                  {#if isExpanded}
                    <div class="similar-item-body">
                      <pre class="similar-body-md">{it.body_md || '（本文なし）'}</pre>
                    </div>
                  {/if}
                </div>
              {/each}
            </div>
          </div>
        {/if}

        <div class="card">
          <div class="step-decision-head">
            <div>
              <h3 class="mt-0 mb-0 section-h3">
                <Icon name="check-circle" size={15} class="ico-ok" />
                ステップ 3: 仕様ドラフト確認・編集（一時ID）
              </h3>
              <p class="muted mt-4 mb-0" style="font-size:var(--text-xs);">
                各カードのタイトル・機能領域・本文（受け入れ条件）を確認・編集できます。承認すると正式キーを採番し、作成された仕様画面へ移動します。
              </p>
            </div>
            <div class="step-head-actions">
              <button type="button" class="btn ghost small" onclick={() => goToStep(2)}>
                <Icon name="arrow-left" size={13} />
                深掘り質問に戻る
              </button>
              <button type="button" class="btn small" disabled={loading} onclick={approveDraft} data-testid="approve-draft-btn">
                <Icon name="check-circle" size={13} />
                承認して正式採番・保存
              </button>
            </div>
          </div>

          {#each draft.items as item, idx (item.temp_id)}
            <div class="draft-item-card" data-testid="draft-item-card">
              <div class="draft-card-banner">
                <strong class="draft-type-heading">ドラフト {idx + 1}: {itemTypeLabel(item.item_type)}</strong>
                <code class="muted" style="font-size:var(--text-xs);">{item.temp_id}</code>
              </div>

              <div class="draft-meta-grid">
                <div class="field-group">
                  <label class="field-label" for={`draft-title-${item.temp_id}`}>タイトル</label>
                  <input
                    id={`draft-title-${item.temp_id}`}
                    type="text"
                    bind:value={item.title}
                    placeholder="アイテムのタイトルを入力"
                  />
                </div>
                <div class="field-group">
                  <label class="field-label" for={`draft-comp-${item.temp_id}`}>機能領域</label>
                  <DarkSelect
                    id={`draft-comp-${item.temp_id}`}
                    bind:value={item.component}
                    ariaLabel="機能領域"
                    options={[
                      { value: '', label: '機能領域を選択' },
                      ...FEATURE_CATALOG.map((fc) => ({ value: fc.id, label: fc.label })),
                    ]}
                  />
                </div>
              </div>

              <div class="field-group mt-8">
                <div class="draft-body-head">
                  <label class="field-label" for={`draft-body-${item.temp_id}`}>{bodyFieldLabel(item.item_type)}</label>
                  <button
                    type="button"
                    class="btn ghost small"
                    onclick={() => (editingDraftBody = { ...editingDraftBody, [item.temp_id]: !editingDraftBody[item.temp_id] })}
                  >
                    <Icon name={editingDraftBody[item.temp_id] ? 'eye' : 'pencil'} size={12} />
                    {editingDraftBody[item.temp_id] ? 'プレビュー' : 'Markdown編集'}
                  </button>
                </div>
                {#if editingDraftBody[item.temp_id]}
                  <textarea
                    id={`draft-body-${item.temp_id}`}
                    bind:value={item.body_md}
                    rows={5}
                    placeholder="Markdown 形式で内容を記述"
                  ></textarea>
                {:else}
                  <div class="draft-md-preview md-rendered">
                    <!-- eslint-disable-next-line svelte/no-at-html-tags -->
                    {@html renderMarkdown(item.body_md || '（本文なし）')}
                  </div>
                {/if}
              </div>
            </div>
          {/each}

          {#if draft.links.length > 0}
            <div class="draft-links-box">
              <h4 class="mt-0 mb-0">提案トレースリンク（承認時に自動接続）</h4>
              <ul class="draft-links-list">
                {#each draft.links as l, idx (idx)}
                  <li><code>{l.from_temp_id}</code> —[{linkTypeJa(l.link_type)}]→ <code>{l.to_ref}</code></li>
                {/each}
              </ul>
            </div>
          {/if}

          <div class="row-actions">
            <button type="button" class="btn ghost" onclick={() => goToStep(2)}>
              <Icon name="arrow-left" size={14} />
              深掘り質問に戻る
            </button>
            <button type="button" class="btn" disabled={loading} onclick={approveDraft}>
              <Icon name="check-circle" size={14} />
              承認して正式採番・保存
            </button>
          </div>
        </div>
      {/if}
    {:else}
      <!-- Unified Manual Creation Form (with explicit visible labels) -->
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
          <div class="field-group">
            <label class="field-label" for="manual-type">アイテム種別</label>
            <DarkSelect
              id="manual-type"
              bind:value={newType}
              ariaLabel="アイテム種別"
              onchange={scheduleManualLint}
              options={Object.entries(ITEM_TYPE_JA).map(([value, label]) => ({ value, label }))}
            />
          </div>
          <div class="field-group">
            <label class="field-label" for="manual-comp">機能領域</label>
            <DarkSelect
              id="manual-comp"
              bind:value={newComponent}
              ariaLabel="機能領域"
              options={[
                { value: '', label: '機能領域を選択' },
                ...FEATURE_CATALOG.map((fc) => ({ value: fc.id, label: fc.label })),
              ]}
            />
          </div>
          <div class="field-group">
            <label class="field-label" for="manual-status">ステータス</label>
            <DarkSelect
              id="manual-status"
              bind:value={newStatus}
              ariaLabel="ステータス"
              options={[
                { value: 'draft', label: STATUS_JA.draft },
                { value: 'approved', label: STATUS_JA.approved },
              ]}
            />
          </div>
        </div>
        <div class="field-group mt-8">
          <label class="field-label" for="manual-title">タイトル</label>
          <input
            id="manual-title"
            type="text"
            bind:value={newTitle}
            placeholder="例: 設定読み込みタイムアウト時の自動リトライ"
            data-testid="manual-title-input"
          />
        </div>
        <div class="field-group mt-8">
          <label class="field-label" for="manual-body">{bodyFieldLabel(newType)}</label>
          <div class={newType === 'spec' && newLintPreview ? 'md-split' : ''}>
            <textarea
              id="manual-body"
              bind:value={newBody}
              oninput={scheduleManualLint}
              style="min-height:180px;"
              placeholder="Markdown本文を入力（外部仕様は右上の「受け入れ条件テンプレート挿入」から記述できます）"
            ></textarea>
            {#if newType === 'spec' && newLintPreview}
              <div class="lint-pane">
                <EarsCardList lint={newLintPreview} compact={true} />
              </div>
            {/if}
          </div>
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
    font-size: var(--text-sm);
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
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
    margin-bottom: 10px;
  }
  .stepper {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-sm);
    flex-wrap: wrap;
  }
  .step {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 10px 4px 6px;
    border-radius: var(--r-sm);
    border: 1px solid transparent;
    background: transparent;
    color: var(--muted);
    font-size: var(--text-sm);
    cursor: pointer;
    transition:
      background-color 140ms var(--ease-out),
      border-color 140ms var(--ease-out),
      color 140ms var(--ease-out);
  }
  .step:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
  .step:not(:disabled):hover {
    background: var(--panel-2);
    color: var(--text);
  }
  .step.current {
    color: var(--text);
    font-weight: 600;
    background: var(--panel-2);
    border-color: var(--border-strong);
  }
  .step.done {
    color: var(--text);
  }
  .step-num {
    width: 20px;
    height: 20px;
    border-radius: 4px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-family: var(--sans);
    font-size: var(--text-xs);
    font-weight: 600;
    background: var(--panel-2);
    border: 1px solid var(--border-strong);
    font-variant-numeric: tabular-nums;
  }
  .step.current .step-num {
    background: var(--amber);
    color: #0d1117;
    border-color: var(--amber);
  }
  .step.done .step-num {
    background: rgba(63, 185, 80, 0.2);
    color: var(--green);
    border-color: rgba(63, 185, 80, 0.5);
  }
  .step-context-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
    padding: 8px 12px;
    margin-bottom: 10px;
    border-radius: 7px;
    background: var(--panel-2);
    border: 1px solid var(--border);
  }
  .step-context-text {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    flex: 1;
  }
  .step-context-snippet {
    font-size: var(--text-sm);
    color: var(--text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .step-context-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .step-decision-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    padding-bottom: 10px;
    margin-bottom: 10px;
    border-bottom: 1px solid var(--border);
  }
  .step-head-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    flex-shrink: 0;
  }
  .draft-body-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .draft-md-preview {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px 12px;
    font-size: var(--text-sm);
    line-height: 1.55;
    max-height: 220px;
    overflow-y: auto;
  }
  .similar-card {
    border-color: rgba(88, 166, 255, 0.28);
    background: var(--panel);
  }
  .similar-card.has-conflicts {
    border-color: rgba(229, 72, 77, 0.38);
    background: var(--panel);
  }
  .similar-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .similar-counts {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .similar-hint {
    font-size: var(--text-xs);
    margin: 6px 0 10px;
  }
  .conflict-alert-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 10px;
  }
  .conflict-alert-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    padding: 7px 10px;
    border-radius: 6px;
    background: rgba(248, 81, 73, 0.08);
    border: 1px solid rgba(248, 81, 73, 0.3);
    font-size: var(--text-sm);
  }
  .similar-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .similar-item {
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg);
    overflow: hidden;
  }
  .similar-item.expanded {
    border-color: var(--border-strong);
  }
  .similar-item.conflict {
    border-color: rgba(248, 81, 73, 0.4);
  }
  .similar-item-head {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 8px 10px;
    border: none;
    background: transparent;
    color: var(--text);
    text-align: left;
    cursor: pointer;
    font-size: var(--text-sm);
  }
  .similar-item-head:hover {
    background: rgba(255, 255, 255, 0.03);
  }
  .similar-item-main {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    min-width: 0;
  }
  .similar-key {
    font-weight: 700;
    color: var(--blue);
  }
  .similar-title {
    font-weight: 500;
  }
  .similar-expand-hint {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--text-xs);
    color: var(--muted);
    flex-shrink: 0;
  }
  .similar-item-body {
    border-top: 1px solid var(--border);
    padding: 10px 12px;
    background: var(--panel);
  }
  .conflict-inline-note {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    color: var(--amber);
    margin-bottom: 8px;
  }
  .similar-body-md {
    margin: 0;
    padding: 8px 10px;
    border-radius: 5px;
    background: var(--bg);
    border: 1px solid var(--border);
    font-family: var(--sans);
    font-size: var(--text-xs);
    line-height: 1.5;
    white-space: pre-wrap;
    word-break: break-word;
    max-height: 220px;
    overflow-y: auto;
    font-variant-numeric: tabular-nums;
  }
  .similar-body-actions {
    display: flex;
    justify-content: flex-end;
    margin-top: 8px;
  }
  .section-h3 {
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .field-group {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .field-label {
    display: block;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--muted);
    margin-bottom: 4px;
  }
  .field-group .field-label {
    margin-bottom: 0;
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
    font-size: var(--text-sm);
  }
  .opt-label input {
    width: auto;
  }
  .draft-item-card {
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg);
    padding: 12px;
    margin-bottom: 12px;
  }
  .draft-card-banner {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 10px;
    padding-bottom: 8px;
    border-bottom: 1px solid var(--border);
  }
  .draft-type-heading {
    font-size: var(--text-sm);
    color: var(--text);
  }
  .draft-meta-grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 200px;
    gap: 10px;
  }
  .draft-links-box {
    margin-top: 12px;
    padding: 10px 12px;
    border-radius: 6px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .draft-links-list {
    margin: 6px 0 0;
    padding-left: 18px;
    font-size: var(--text-sm);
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
    gap: 10px;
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
    .md-split,
    .draft-meta-grid {
      grid-template-columns: 1fr;
    }
  }

  .intake-header-right {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
</style>
