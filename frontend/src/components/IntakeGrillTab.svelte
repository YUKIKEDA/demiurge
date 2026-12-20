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
    type UpstreamApproveResult,
    type UpstreamCascadeOutput,
    type UpstreamProposalResponse,
  } from '../lib/api';
  import { FEATURE_CATALOG } from '../lib/features';
  import { onMount } from 'svelte';
  import { GLOSSARY } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import DarkSelect from './DarkSelect.svelte';
  import EarsCardList from './EarsCardList.svelte';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    onNotify: NotifyFn;
    onApproved: (primaryKey?: string) => void;
    prefillPrompt?: string;
    onConsumedPrefill?: () => void;
  }
  let { onNotify, onApproved, prefillPrompt = '', onConsumedPrefill }: Props = $props();

  type CreationMode = 'ai' | 'queue' | 'manual';
  type WizardStep = 1 | 2 | 3;
  let creationMode = $state<CreationMode>('ai');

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

  let viewStep = $state<WizardStep>(1);
  let expandedSimilarKey = $state<string | null>(null);
  let showStep3Similar = $state(false);

  let maxReachedStep = $derived<WizardStep>(draft ? 3 : sessionId ? 2 : 1);

  const ITEM_TYPE_LABEL: Record<string, string> = {
    story: 'ユーザーストーリー (story)',
    req: '業務要件 (req)',
    spec: '外部仕様・受け入れ条件 (spec)',
    adr: '設計判断記録 (adr)',
    task: 'タスク (task)',
  };

  const BODY_FIELD_LABEL: Record<string, string> = {
    story: '本文（対象ユーザー・達成したいこと・提供価値）',
    req: '本文（業務要件・背景・制約）',
    spec: '本文・受け入れ条件（EARS 記法 Markdown）',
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
  const EARS_TEMPLATE = `## 受け入れ条件 (EARS)\n\n### AC-1 (Event-driven)\n- **When** [トリガー条件が発生したとき]\n- **The** [機能領域]\n- **Shall** [検証可能な応答・結果]\n`;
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

  // --- Mode 3: Upstream Value Diagnosis / Voice Cascade Queue ---
  let queueSourceType = $state<'voice' | 'diagnosis' | 'manual'>('voice');
  let queueSourceRef = $state('');
  let queueSourceText = $state('');
  let queueStatusFilter = $state<'proposed' | 'approved' | 'deferred' | ''>('proposed');
  let queueList = $state<UpstreamProposalResponse[]>([]);
  let queueLoading = $state(false);
  let queueGenerating = $state(false);
  let queueSubmitting = $state(false);
  let selectedProposalId = $state<string | null>(null);
  let editCascade = $state<UpstreamCascadeOutput | null>(null);
  let overrideReason = $state('');
  let deferReason = $state('');
  let showDeferBox = $state(false);
  let lintingCascade = $state(false);

  let selectedProposal = $derived(queueList.find((q) => q.queue_item.id === selectedProposalId) ?? null);
  let activeConflicts = $derived(
    editCascade?.strategy_proposal?.non_goal_conflicts?.length
      ? editCascade.strategy_proposal.non_goal_conflicts
      : (selectedProposal?.non_goal_conflicts ?? []),
  );
  let hasInvalidSpecs = $derived(
    (editCascade?.items ?? []).some((it) => it.item_type === 'spec' && it.ears_lint && !it.ears_lint.valid),
  );

  async function loadUpstreamQueue() {
    queueLoading = true;
    try {
      const qs = queueStatusFilter ? `?status=${encodeURIComponent(queueStatusFilter)}` : '';
      const rows = await apiFetch<UpstreamProposalResponse[]>(`/api/upstream/proposals${qs}`);
      queueList = rows;
      if (rows.length > 0 && (!selectedProposalId || !rows.some((r) => r.queue_item.id === selectedProposalId))) {
        selectProposal(rows[0]);
      } else if (rows.length === 0) {
        selectedProposalId = null;
        editCascade = null;
      }
    } catch (err) {
      onNotify('提案キュー読込エラー: ' + (err as Error).message, 'error');
    } finally {
      queueLoading = false;
    }
  }

  function selectProposal(prop: UpstreamProposalResponse) {
    selectedProposalId = prop.queue_item.id;
    editCascade = structuredClone(prop.cascade);
    overrideReason = prop.queue_item.override_reason || '';
    deferReason = prop.queue_item.defer_reason || '';
    showDeferBox = false;
  }

  async function generateUpstreamProposal() {
    if (!queueSourceText.trim()) {
      onNotify('現場の声・診断ギャップの本文を入力してください', 'info');
      return;
    }
    queueGenerating = true;
    try {
      const res = await apiFetch<UpstreamProposalResponse>('/api/upstream/proposals/generate', {
        method: 'POST',
        body: JSON.stringify({
          source_type: queueSourceType,
          source_ref: queueSourceRef.trim(),
          source_text: queueSourceText.trim(),
        }),
      });
      queueStatusFilter = 'proposed';
      await loadUpstreamQueue();
      selectProposal(res);
      onNotify('段階的ドラフトを提案キューに追加しました', 'success');
    } catch (err) {
      onNotify('生成エラー: ' + (err as Error).message, 'error');
    } finally {
      queueGenerating = false;
    }
  }

  async function lintEditedCascade() {
    if (!editCascade) return;
    lintingCascade = true;
    try {
      const res = await apiFetch<{ cascade: UpstreamCascadeOutput; ears_errors: string[] }>('/api/upstream/proposals/lint', {
        method: 'POST',
        body: JSON.stringify(editCascade),
      });
      editCascade = res.cascade;
      if (res.ears_errors.length === 0) {
        onNotify('すべての仕様ドラフトが記述ルールに準拠しています', 'success');
      } else {
        onNotify(`記述ルール違反が ${res.ears_errors.length} 件あります`, 'info');
      }
    } catch (err) {
      onNotify('検証エラー: ' + (err as Error).message, 'error');
    } finally {
      lintingCascade = false;
    }
  }

  async function approveQueuedProposal() {
    if (!selectedProposal || !editCascade) return;
    if (activeConflicts.length > 0 && !overrideReason.trim()) {
      onNotify('非目標（non_goals）との衝突があるため、例外理由を入力してください', 'error');
      return;
    }
    queueSubmitting = true;
    try {
      const res = await apiFetch<UpstreamApproveResult>(
        `/api/upstream/proposals/${encodeURIComponent(selectedProposal.queue_item.id)}/approve`,
        {
          method: 'POST',
          body: JSON.stringify({
            override_reason: overrideReason.trim(),
            cascade: editCascade,
          }),
        },
      );
      const keys = Object.values(res.temp_to_key).join(', ');
      onNotify(`承認・正式採番完了: ${keys}`, 'success');
      await loadUpstreamQueue();
      const primary =
        res.created_items.find((i) => i.item_type === 'spec')?.key ||
        res.created_items.find((i) => i.item_type === 'story')?.key ||
        '';
      if (primary) onApproved(primary);
    } catch (err) {
      onNotify('承認エラー: ' + (err as Error).message, 'error');
    } finally {
      queueSubmitting = false;
    }
  }

  async function deferQueuedProposal() {
    if (!selectedProposal) return;
    if (!deferReason.trim()) {
      onNotify('見送り理由を入力してください', 'info');
      return;
    }
    queueSubmitting = true;
    try {
      await apiFetch(`/api/upstream/proposals/${encodeURIComponent(selectedProposal.queue_item.id)}/defer`, {
        method: 'POST',
        body: JSON.stringify({ defer_reason: deferReason.trim() }),
      });
      onNotify('提案を見送り（理由記録済）にしました', 'info');
      showDeferBox = false;
      await loadUpstreamQueue();
    } catch (err) {
      onNotify('見送りエラー: ' + (err as Error).message, 'error');
    } finally {
      queueSubmitting = false;
    }
  }

  function fillSampleUpstream(kind: 'voice' | 'diagnosis') {
    if (kind === 'voice') {
      queueSourceType = 'voice';
      queueSourceRef = 'INSIGHT-001';
      queueSourceText = 'QA担当者から「リリース前の受け入れ条件チェック結果をCSVとMarkdownで証跡エクスポートしたい」という要望が届いている。';
    } else {
      queueSourceType = 'diagnosis';
      queueSourceRef = 'DIAG-2026-12';
      queueSourceText = 'プロダクト価値診断で「オフライン検証モードでの設定エラー検知」に対応する仕様が未整備であることが判明。';
    }
  }

  onMount(() => {
    void loadUpstreamQueue();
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
      draft = res.draft;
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
        aria-checked={creationMode === 'queue'}
        class="mode-seg-btn {creationMode === 'queue' ? 'active' : ''}"
        onclick={() => {
          creationMode = 'queue';
          void loadUpstreamQueue();
        }}
        data-testid="mode-queue-btn"
      >
        <Icon name="layers" size={13} />
        価値診断・提案キュー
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
            <Icon name="file-plus" size={15} class="ico-warn" />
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
                          <span class="badge subtle">{it.component}</span>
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
          <h3 class="mt-0 section-h3">
            <Icon name="sparkles" size={15} class="ico-warn" />
            ステップ 2: AI深掘り質問（ターン {turnCount}/3）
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
          <h3 class="mt-0 section-h3">
            <Icon name="check-circle" size={15} class="ico-ok" />
            ステップ 3: 仕様ドラフト確認・編集（一時ID）
          </h3>
          <p class="muted mt-0">
            各カードのタイトル・機能領域・本文（受け入れ条件）を確認・編集できます。承認すると正式キーを採番し、作成された仕様画面へ移動します。
          </p>

          {#each draft.items as item (item.temp_id)}
            <div class="draft-item-card" data-testid="draft-item-card">
              <div class="draft-card-banner">
                <span class="badge warn">{item.temp_id}</span>
                <strong class="draft-type-heading">{itemTypeLabel(item.item_type)}</strong>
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
                <label class="field-label" for={`draft-body-${item.temp_id}`}>{bodyFieldLabel(item.item_type)}</label>
                <textarea
                  id={`draft-body-${item.temp_id}`}
                  bind:value={item.body_md}
                  rows={5}
                  placeholder="Markdown 形式で内容を記述"
                ></textarea>
              </div>
            </div>
          {/each}

          {#if draft.links.length > 0}
            <div class="draft-links-box">
              <h4 class="mt-0 mb-0">提案トレースリンク（承認時に自動接続）</h4>
              <ul class="draft-links-list">
                {#each draft.links as l, idx (idx)}
                  <li><code>{l.from_temp_id}</code> —[{l.link_type}]→ <code>{l.to_ref}</code></li>
                {/each}
              </ul>
            </div>
          {/if}

          <div class="row-actions">
            <button type="button" class="btn ghost" onclick={() => goToStep(2)}>
              <Icon name="arrow-left" size={14} />
              深掘り質問に戻る
            </button>
            <button type="button" class="btn" disabled={loading} onclick={approveDraft} data-testid="approve-draft-btn">
              <Icon name="check-circle" size={14} />
              承認して正式採番・保存
            </button>
          </div>
        </div>
      {/if}
    {:else if creationMode === 'queue'}
      <div class="upstream-grid" data-testid="upstream-queue-panel">
        <div class="upstream-left">
          <div class="card">
            <div class="manual-head">
              <h3 class="mt-0 mb-0 section-h3">
                <Icon name="sparkles" size={15} class="ico-warn" />
                現場の声・価値診断から段階生成
              </h3>
              <div class="row-actions" style="margin-top:0;">
                <button type="button" class="btn ghost small" onclick={() => fillSampleUpstream('voice')}>現場の声サンプル</button>
                <button type="button" class="btn ghost small" onclick={() => fillSampleUpstream('diagnosis')}>価値診断サンプル</button>
              </div>
            </div>
            <div class="grid-2 mt-8">
              <div class="field-group">
                <label class="field-label" for="up-source-type">起点種別</label>
                <DarkSelect
                  id="up-source-type"
                  bind:value={queueSourceType}
                  ariaLabel="起点種別"
                  options={[
                    { value: 'voice', label: '生の現場の声' },
                    { value: 'diagnosis', label: 'プロダクト価値診断' },
                    { value: 'manual', label: '直接入力' },
                  ]}
                />
              </div>
              <div class="field-group">
                <label class="field-label" for="up-source-ref">根拠ID（任意）</label>
                <input id="up-source-ref" type="text" bind:value={queueSourceRef} placeholder="例: INSIGHT-001 / DIAG-01" />
              </div>
            </div>
            <div class="field-group mt-8">
              <label class="field-label" for="up-source-text">インサイト / 価値診断ギャップ</label>
              <textarea
                id="up-source-text"
                bind:value={queueSourceText}
                style="min-height:92px;"
                placeholder="例: 顧客要望や定期価値診断で見つかった課題を貼り付けると、戦略見直し案・STORY・REQ・記述ルール準拠仕様を一括提案します。"
              ></textarea>
            </div>
            <div class="row-actions">
              <button
                type="button"
                class="btn"
                disabled={queueGenerating}
                onclick={generateUpstreamProposal}
                data-testid="upstream-generate-btn"
              >
                <Icon name={queueGenerating ? 'loader' : 'sparkles'} size={14} class={queueGenerating ? 'spin' : ''} />
                {queueGenerating ? '生成・検証中...' : '段階的ドラフト生成（承認キューへ）'}
              </button>
            </div>
          </div>

          <div class="card mt-12">
            <div class="manual-head">
              <h3 class="mt-0 mb-0 section-h3">承認キュー</h3>
              <DarkSelect
                size="sm"
                fullWidth={false}
                ariaLabel="キュー状態フィルタ"
                bind:value={queueStatusFilter}
                onchange={() => void loadUpstreamQueue()}
                options={[
                  { value: 'proposed', label: '承認待ち' },
                  { value: 'approved', label: '採択済' },
                  { value: 'deferred', label: '見送り' },
                  { value: '', label: 'すべて' },
                ]}
              />
            </div>
            {#if queueLoading}
              <p class="muted mt-8">読み込み中...</p>
            {:else if queueList.length === 0}
              <p class="muted mt-8">該当する提案はありません。</p>
            {:else}
              <div class="queue-list mt-8">
                {#each queueList as prop (prop.queue_item.id)}
                  <button
                    type="button"
                    class="queue-row {selectedProposalId === prop.queue_item.id ? 'active' : ''}"
                    onclick={() => selectProposal(prop)}
                  >
                    <div class="queue-row-top">
                      <span class="badge {prop.queue_item.status === 'approved' ? 'ok' : prop.queue_item.status === 'deferred' ? 'neutral' : 'warn'}">
                        {prop.queue_item.status === 'approved' ? '採択済' : prop.queue_item.status === 'deferred' ? '見送り' : '承認待ち'}
                      </span>
                      {#if prop.non_goal_conflicts.length > 0}
                        <span class="badge ng">非目標衝突 {prop.non_goal_conflicts.length}</span>
                      {/if}
                      {#if prop.queue_item.source_ref}
                        <code>{prop.queue_item.source_ref}</code>
                      {/if}
                    </div>
                    <div class="queue-row-title">{prop.cascade.strategy_proposal?.title || prop.queue_item.source_text}</div>
                  </button>
                {/each}
              </div>
            {/if}
          </div>
        </div>

        <div class="upstream-right">
          {#if selectedProposal && editCascade}
            <div class="card" data-testid="upstream-proposal-detail">
              <div class="manual-head">
                <div>
                  <h3 class="mt-0 mb-0 section-h3">提案レビュー（Human-in-the-Loop）</h3>
                  <p class="muted mt-4 mb-0">{editCascade.summary}</p>
                </div>
                <button
                  type="button"
                  class="btn ghost small"
                  disabled={lintingCascade}
                  onclick={lintEditedCascade}
                >
                  <Icon name="check-circle" size={13} />
                  {lintingCascade ? '検証中...' : '記述ルール再検証'}
                </button>
              </div>

              {#if activeConflicts.length > 0}
                <div class="conflict-alert-list mt-8" data-testid="nongoal-conflict-banner">
                  {#each activeConflicts as c, idx (idx)}
                    <div class="conflict-alert-row">
                      <span class="badge ng">非目標衝突</span>
                      <strong>{c.non_goal}</strong>
                      <span class="muted">— {c.reason}</span>
                    </div>
                  {/each}
                  {#if selectedProposal.queue_item.status === 'proposed'}
                    <div class="field-group mt-8">
                      <label class="field-label" for="up-override-reason">例外承認理由（非目標と衝突するため採択時は必須）</label>
                      <input
                        id="up-override-reason"
                        type="text"
                        bind:value={overrideReason}
                        placeholder="例: 顧客検証のため限定スコープで例外承認する"
                        data-testid="override-reason-input"
                      />
                    </div>
                  {/if}
                </div>
              {/if}

              {#if editCascade.strategy_proposal}
                <div class="strategy-box mt-12">
                  <div class="strategy-box-head">
                    <span class="badge info">戦略見直し案: {editCascade.strategy_proposal.action}</span>
                    {#if editCascade.strategy_proposal.theme_key}
                      <code>{editCascade.strategy_proposal.theme_key}</code>
                    {/if}
                    <span class="badge neutral">優先度 P{editCascade.strategy_proposal.suggested_priority}</span>
                  </div>
                  <div class="mt-4"><strong>{editCascade.strategy_proposal.title}</strong></div>
                  <div class="muted mt-4">{editCascade.strategy_proposal.rationale}</div>
                </div>
              {/if}

              <div class="draft-items mt-12">
                {#each editCascade.items as item, idx (item.temp_id || idx)}
                  <div class="draft-item-card">
                    <div class="draft-item-head">
                      <span class="badge neutral">{item.temp_id}</span>
                      <span class="badge info">{itemTypeLabel(item.item_type)}</span>
                      {#if item.source_insight_ref}
                        <span class="badge neutral">根拠: {item.source_insight_ref}</span>
                      {/if}
                      {#if item.item_type === 'spec' && item.ears_lint}
                        <span class="badge {item.ears_lint.valid ? 'ok' : 'ng'}">
                          {item.ears_lint.valid ? '記述ルール準拠 PASS' : `記述ルール違反 ${item.ears_lint.error_count}件`}
                        </span>
                      {/if}
                    </div>
                    <div class="grid-3 mt-8">
                      <input
                        type="text"
                        aria-label="タイトル"
                        bind:value={item.title}
                        disabled={selectedProposal.queue_item.status !== 'proposed'}
                      />
                      <input
                        type="text"
                        aria-label="機能領域"
                        bind:value={item.component}
                        disabled={selectedProposal.queue_item.status !== 'proposed'}
                      />
                      <input
                        type="number"
                        min="1"
                        max="5"
                        aria-label="優先度"
                        bind:value={item.priority}
                        disabled={selectedProposal.queue_item.status !== 'proposed'}
                      />
                    </div>
                    <textarea
                      class="mt-8"
                      style="min-height:110px;"
                      bind:value={item.body_md}
                      disabled={selectedProposal.queue_item.status !== 'proposed'}
                    ></textarea>
                    {#if item.item_type === 'spec' && item.ears_lint && !item.ears_lint.valid}
                      <div class="lint-errors mt-4">
                        {#each item.ears_lint.issues as iss, iidx (iidx)}
                          <div class="muted">[{iss.code}] {iss.message}</div>
                        {/each}
                      </div>
                    {/if}
                  </div>
                {/each}
              </div>

              {#if editCascade.github_issues?.length}
                <div class="draft-links-box mt-12">
                  <h4 class="mt-0 mb-0">提案 GitHub Issue 案</h4>
                  <ul class="draft-links-list">
                    {#each editCascade.github_issues as gi, gidx (gidx)}
                      <li>
                        <strong>{gi.title}</strong>
                        <span class="muted"> (対象: {gi.linked_temp_id})</span>
                      </li>
                    {/each}
                  </ul>
                </div>
              {/if}

              {#if selectedProposal.queue_item.status === 'proposed'}
                <div class="row-actions mt-12">
                  <button
                    type="button"
                    class="btn"
                    disabled={queueSubmitting || hasInvalidSpecs || (activeConflicts.length > 0 && !overrideReason.trim())}
                    onclick={approveQueuedProposal}
                    data-testid="upstream-approve-btn"
                  >
                    <Icon name="check-circle" size={14} />
                    {queueSubmitting ? '登録中...' : '採択して正式採番・保存'}
                  </button>
                  <button
                    type="button"
                    class="btn ghost"
                    disabled={queueSubmitting}
                    onclick={() => (showDeferBox = !showDeferBox)}
                    data-testid="upstream-defer-toggle-btn"
                  >
                    見送り（理由記録）
                  </button>
                </div>
                {#if showDeferBox}
                  <div class="field-group mt-8">
                    <label class="field-label" for="up-defer-reason">見送り理由</label>
                    <div class="row-actions" style="margin-top:4px;">
                      <input
                        id="up-defer-reason"
                        type="text"
                        bind:value={deferReason}
                        placeholder="例: 今期マイルストーンのスコープ外として保留"
                      />
                      <button type="button" class="btn secondary" disabled={queueSubmitting} onclick={deferQueuedProposal}>
                        見送りを確定
                      </button>
                    </div>
                  </div>
                {/if}
              {:else}
                <div class="muted mt-12">
                  状態: <strong>{selectedProposal.queue_item.status}</strong>
                  {#if selectedProposal.queue_item.approved_keys_json && selectedProposal.queue_item.approved_keys_json !== '[]'}
                    — 採番キー: <code>{selectedProposal.queue_item.approved_keys_json}</code>
                  {/if}
                  {#if selectedProposal.queue_item.defer_reason}
                    — 見送り理由: {selectedProposal.queue_item.defer_reason}
                  {/if}
                </div>
              {/if}
            </div>
          {:else}
            <div class="card">
              <p class="muted mb-0">左側のフォームから現場の声や価値診断ギャップを入力してドラフトを生成するか、承認キューから提案を選択してください。</p>
            </div>
          {/if}
        </div>
      </div>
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
              options={[
                { value: 'story', label: 'story（ユーザーストーリー）' },
                { value: 'req', label: 'req（業務要件）' },
                { value: 'spec', label: 'spec（外部仕様）' },
                { value: 'adr', label: 'adr（設計判断）' },
                { value: 'task', label: 'task（タスク）' },
              ]}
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
                { value: 'draft', label: 'draft（下書き）' },
                { value: 'approved', label: 'approved（承認済）' },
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
              placeholder="Markdown本文を入力（spec は右上の「受け入れ条件テンプレート挿入」から記述できます）"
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
    font-size: 12.5px;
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
    font-size: 12.5px;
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
    font-size: 12.5px;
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
    font-size: 12px;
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
    font-size: 12.5px;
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
    font-size: 12.5px;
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
    font-size: 12px;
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
    font-size: 12px;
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
    font-size: 12px;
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
    font-size: 13px;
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
    font-size: 13px;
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
    font-size: 12.5px;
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

  .upstream-grid {
    display: grid;
    grid-template-columns: minmax(300px, 380px) 1fr;
    gap: 14px;
    align-items: start;
  }
  .queue-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .queue-row {
    width: 100%;
    text-align: left;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
    color: var(--text);
    cursor: pointer;
  }
  .queue-row.active {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 10%, var(--bg));
  }
  .queue-row-top {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .queue-row-title {
    margin-top: 4px;
    font-size: 13px;
    font-weight: 500;
  }
  .strategy-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px 12px;
  }
  .strategy-box-head {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .lint-errors {
    font-size: 12px;
    color: var(--ng);
  }
  .mt-4 { margin-top: 4px; }
  .mt-12 { margin-top: 12px; }
  .grid-2 {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }
  @media (max-width: 960px) {
    .upstream-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
