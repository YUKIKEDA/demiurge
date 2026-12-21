<script lang="ts">
  // @relation(SPEC-017)
  // @relation(SPEC-020)
  import { onMount } from 'svelte';
  import {
    apiFetch,
    type MarketSignal,
    type MarketWatchlist,
    type ParsedDiagnosisReport,
    type UpstreamApproveResult,
    type UpstreamCascadeOutput,
    type UpstreamProposalResponse,
    type WatchlistRunResult,
  } from '../../lib/api';
  import { FEATURE_CATALOG, ITEM_TYPE_JA, canonicalFeatureId } from '../../lib/features';
  import { renderMarkdown } from '../../lib/markdown';
  import {
    parseApprovedKeys,
    proposalStatusJa,
    severityJa,
    strategyActionJa,
    triggerModeJa,
  } from '../../lib/glossary';
  import type { NotifyFn } from '../../lib/toast';
  import DarkSelect from '../DarkSelect.svelte';
  import HelpTooltip from '../HelpTooltip.svelte';
  import Icon from '../Icon.svelte';

  export interface UpstreamPrefill {
    sourceType: 'voice' | 'diagnosis' | 'manual';
    sourceRef: string;
    sourceText: string;
  }

  interface Props {
    mode: 'watch_diagnosis' | 'proposals';
    canManage?: boolean;
    onRequestAdminLogin?: () => void;
    prefill?: UpstreamPrefill | null;
    onConsumedPrefill?: () => void;
    onSwitchToProposals: (prefill: UpstreamPrefill) => void;
    onSendToIntake: (prompt: string) => void;
    onApprovedProposal: (primaryKey?: string) => void;
    onNotify: NotifyFn;
  }

  let {
    mode,
    canManage = false,
    onRequestAdminLogin,
    prefill = null,
    onConsumedPrefill,
    onSwitchToProposals,
    onSendToIntake,
    onApprovedProposal,
    onNotify,
  }: Props = $props();

  // --- Watchlists, Raw Voices & Value Diagnosis ---
  let watchlists = $state<MarketWatchlist[]>([]);
  let signals = $state<MarketSignal[]>([]);
  let reports = $state<ParsedDiagnosisReport[]>([]);
  let selectedReportId = $state<string>('');
  let discoveryLoading = $state(false);
  let diagRunning = $state(false);
  let runningWatchlistId = $state<string | null>(null);

  let wlName = $state('');
  let wlKind = $state<'competitor_repo' | 'product' | 'keyword'>('competitor_repo');
  let wlTarget = $state('');
  let wlInterval = $state(168);

  let voiceTitle = $state('');
  let voiceSummary = $state('');

  let selectedReport = $derived(
    reports.find((r) => r.report.id === selectedReportId) ?? reports[0] ?? null,
  );

  // --- Upstream Proposal & Approval Queue ---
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
  let showGenerator = $state(false);
  let lintingCascade = $state(false);

  const ITEM_TYPE_LABEL: Record<string, string> = ITEM_TYPE_JA;

  let selectedProposal = $derived(
    queueList.find((q) => q.queue_item.id === selectedProposalId) ?? null,
  );
  let activeConflicts = $derived(
    editCascade?.strategy_proposal?.non_goal_conflicts?.length
      ? editCascade.strategy_proposal.non_goal_conflicts
      : (selectedProposal?.non_goal_conflicts ?? []),
  );
  let hasInvalidSpecs = $derived(
    (editCascade?.items ?? []).some(
      (it) => it.item_type === 'spec' && it.ears_lint && !it.ears_lint.valid,
    ),
  );

  $effect(() => {
    if (prefill && prefill.sourceText.trim()) {
      queueSourceType = prefill.sourceType;
      queueSourceRef = prefill.sourceRef;
      queueSourceText = prefill.sourceText.trim();
      showGenerator = true;
      onConsumedPrefill?.();
    }
  });

  onMount(() => {
    void loadWatchAndDiagnosis();
    void loadUpstreamQueue();
  });

  async function loadWatchAndDiagnosis() {
    discoveryLoading = true;
    try {
      const [wls, sigs, reps] = await Promise.all([
        apiFetch<MarketWatchlist[]>('/api/discovery/watchlists'),
        apiFetch<MarketSignal[]>('/api/discovery/signals'),
        apiFetch<ParsedDiagnosisReport[]>('/api/discovery/diagnosis/reports'),
      ]);
      watchlists = wls;
      signals = sigs;
      reports = reps;
      if (
        reps.length > 0 &&
        (!selectedReportId || !reps.some((r) => r.report.id === selectedReportId))
      ) {
        selectedReportId = reps[0].report.id;
      }
    } catch (e) {
      onNotify('市場診断データ取得失敗: ' + (e as Error).message, 'error');
    } finally {
      discoveryLoading = false;
    }
  }

  function ensureAdmin(): boolean {
    if (!canManage && onRequestAdminLogin) {
      onRequestAdminLogin();
      return false;
    }
    return true;
  }

  async function addWatchlist(e: SubmitEvent) {
    e.preventDefault();
    if (!ensureAdmin()) return;
    if (!wlName.trim() || !wlTarget.trim()) {
      onNotify('ウォッチ対象名とターゲットを入力してください', 'info');
      return;
    }
    try {
      await apiFetch<MarketWatchlist>('/api/discovery/watchlists', {
        method: 'POST',
        body: JSON.stringify({
          name: wlName.trim(),
          kind: wlKind,
          target: wlTarget.trim(),
          interval_hours: Number(wlInterval) || 168,
          enabled: false,
        }),
      });
      wlName = '';
      wlTarget = '';
      onNotify('ウォッチリストを追加しました（初期状態: 無効）', 'success');
      await loadWatchAndDiagnosis();
    } catch (err) {
      onNotify('ウォッチ追加失敗: ' + (err as Error).message, 'error');
    }
  }

  async function toggleWatchlistEnabled(wl: MarketWatchlist) {
    if (!ensureAdmin()) return;
    try {
      await apiFetch<MarketWatchlist>(`/api/discovery/watchlists/${encodeURIComponent(wl.id)}`, {
        method: 'PUT',
        body: JSON.stringify({ ...wl, enabled: !wl.enabled }),
      });
      await loadWatchAndDiagnosis();
    } catch (err) {
      onNotify('更新失敗: ' + (err as Error).message, 'error');
    }
  }

  async function runWatchlistNow(id: string) {
    if (!ensureAdmin()) return;
    runningWatchlistId = id;
    try {
      const res = await apiFetch<WatchlistRunResult>(
        `/api/discovery/watchlists/${encodeURIComponent(id)}/run`,
        {
          method: 'POST',
          body: JSON.stringify({}),
        },
      );
      onNotify(
        `収集完了: 新規 ${res.inserted_count}件 / 重複スキップ ${res.skipped_duplicates}件`,
        'success',
      );
      await loadWatchAndDiagnosis();
    } catch (err) {
      onNotify('収集失敗: ' + (err as Error).message, 'error');
    } finally {
      runningWatchlistId = null;
    }
  }

  async function deleteWatchlist(id: string) {
    if (!ensureAdmin()) return;
    try {
      await apiFetch(`/api/discovery/watchlists/${encodeURIComponent(id)}`, { method: 'DELETE' });
      await loadWatchAndDiagnosis();
    } catch (err) {
      onNotify('削除失敗: ' + (err as Error).message, 'error');
    }
  }

  async function addCustomerVoice(e: SubmitEvent) {
    e.preventDefault();
    if (!voiceTitle.trim()) {
      onNotify('現場の声のタイトルを入力してください', 'info');
      return;
    }
    try {
      await apiFetch('/api/discovery/voices', {
        method: 'POST',
        body: JSON.stringify({ title: voiceTitle.trim(), summary: voiceSummary.trim() }),
      });
      voiceTitle = '';
      voiceSummary = '';
      onNotify('一次情報（現場の声）を記録しました', 'success');
      await loadWatchAndDiagnosis();
    } catch (err) {
      onNotify('記録失敗: ' + (err as Error).message, 'error');
    }
  }

  async function runValueDiagnosis() {
    if (!ensureAdmin()) return;
    diagRunning = true;
    try {
      const res = await apiFetch<ParsedDiagnosisReport>('/api/discovery/diagnosis/run', {
        method: 'POST',
      });
      onNotify('プロダクト価値診断レポートを生成しました', 'success');
      await loadWatchAndDiagnosis();
      selectedReportId = res.report.id;
    } catch (err) {
      onNotify('診断実行エラー: ' + (err as Error).message, 'error');
    } finally {
      diagRunning = false;
    }
  }

  async function loadUpstreamQueue() {
    queueLoading = true;
    try {
      const qs = queueStatusFilter ? `?status=${encodeURIComponent(queueStatusFilter)}` : '';
      const rows = await apiFetch<UpstreamProposalResponse[]>(`/api/upstream/proposals${qs}`);
      queueList = rows;
      if (
        rows.length > 0 &&
        (!selectedProposalId || !rows.some((r) => r.queue_item.id === selectedProposalId))
      ) {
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

  const PRIORITY_OPTIONS = [
    { value: '1', label: 'P1: 最高' },
    { value: '2', label: 'P2: 高' },
    { value: '3', label: 'P3: 標準' },
    { value: '4', label: 'P4: 低' },
    { value: '5', label: 'P5: 最低' },
  ];
  let editingDraftIds = $state<Record<string, boolean>>({});

  function selectProposal(prop: UpstreamProposalResponse) {
    selectedProposalId = prop.queue_item.id;
    const cloned = structuredClone(prop.cascade);
    for (const item of cloned.items) {
      const norm = canonicalFeatureId(item.component);
      if (norm) item.component = norm;
    }
    editCascade = cloned;
    editingDraftIds = {};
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
      const res = await apiFetch<{ cascade: UpstreamCascadeOutput; ears_errors: string[] }>(
        '/api/upstream/proposals/lint',
        {
          method: 'POST',
          body: JSON.stringify(editCascade),
        },
      );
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
      onNotify('プロダクト方針の非目標と衝突するため、例外理由を入力してください', 'error');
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
      if (primary) onApprovedProposal(primary);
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
      await apiFetch(
        `/api/upstream/proposals/${encodeURIComponent(selectedProposal.queue_item.id)}/defer`,
        {
          method: 'POST',
          body: JSON.stringify({ defer_reason: deferReason.trim() }),
        },
      );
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
      queueSourceText =
        'QA担当者から「リリース前の受け入れ条件チェック結果をCSVとMarkdownで証跡エクスポートしたい」という要望が届いている。';
    } else {
      queueSourceType = 'diagnosis';
      queueSourceRef = 'DIAG-2026-12';
      queueSourceText =
        'プロダクト価値診断で「オフライン検証モードでの設定エラー検知」に対応する仕様が未整備であることが判明。';
    }
  }
</script>

<div class="market-diag-scroll">
  {#if mode === 'watch_diagnosis'}
    <div class="discovery-grid" data-testid="discovery-panel">
      <div class="discovery-col">
        <div class="card rail-card">
          <div class="rail-head">
            <h3 class="mt-0 mb-0 section-h3">市場・競合ウォッチリスト</h3>
            <p class="rail-desc">自動定期収集は既定で停止中です。登録後に「即時収集」または個別有効化できます。</p>
          </div>
          <form class="wl-form" onsubmit={addWatchlist}>
            <label class="field-group">
              <span class="field-label">対象名</span>
              <input
                type="text"
                bind:value={wlName}
                placeholder="例: 構造化仕様競合ツール"
                aria-label="対象名"
              />
            </label>
            <div class="wl-meta-grid">
              <label class="field-group">
                <span class="field-label">監視種別</span>
                <DarkSelect
                  size="sm"
                  bind:value={wlKind}
                  ariaLabel="監視種別"
                  options={[
                    { value: 'competitor_repo', label: '競合リポジトリ' },
                    { value: 'product', label: '製品' },
                    { value: 'keyword', label: '技術キーワード' },
                  ]}
                />
              </label>
              <label class="field-group">
                <span class="field-label">収集間隔（時間）</span>
                <div class="unit-input-wrap">
                  <input
                    type="number"
                    min="1"
                    bind:value={wlInterval}
                    aria-label="実行間隔(時間)"
                  />
                  <span class="unit-suffix">h</span>
                </div>
              </label>
            </div>
            <label class="field-group">
              <span class="field-label">監視先（owner/repo またはキーワード）</span>
              <div class="wl-row">
                <input
                  type="text"
                  bind:value={wlTarget}
                  placeholder="例: acme/spec-tool"
                  aria-label="ターゲット"
                  style="flex:1;"
                />
                <button type="submit" class="btn secondary small">追加</button>
              </div>
            </label>
          </form>
          {#if discoveryLoading && watchlists.length === 0}
            <p class="muted mt-8 mb-0">読み込み中...</p>
          {:else if watchlists.length === 0}
            <p class="muted small-empty mt-8 mb-0">まだウォッチ対象はありません。週1回なら間隔に 168（時間）を指定します。</p>
          {:else}
            <div class="wl-list mt-8">
              {#each watchlists as wl (wl.id)}
                <div class="wl-item">
                  <div class="wl-item-info">
                    <strong>{wl.name}</strong>
                    <code>{wl.target}</code>
                    <span class="badge {wl.enabled ? 'ok' : 'neutral'}">
                      {wl.enabled ? `定期ON (${wl.interval_hours}h)` : '定期OFF'}
                    </span>
                  </div>
                  <div class="wl-item-btns">
                    <button
                      type="button"
                      class="btn ghost small"
                      onclick={() => toggleWatchlistEnabled(wl)}
                    >
                      {wl.enabled ? '停止' : '有効化'}
                    </button>
                    <button
                      type="button"
                      class="btn secondary small"
                      disabled={runningWatchlistId === wl.id}
                      onclick={() => runWatchlistNow(wl.id)}
                    >
                      {runningWatchlistId === wl.id ? '収集中...' : '即時収集'}
                    </button>
                    <button
                      type="button"
                      class="btn ghost small"
                      onclick={() => deleteWatchlist(wl.id)}
                      aria-label="削除"
                    >
                      <Icon name="trash" size={13} />
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <div class="card rail-card">
          <div class="rail-head">
            <h3 class="mt-0 mb-0 section-h3">一次情報クイックメモ（現場の声）</h3>
            <p class="rail-desc">診断レポートで重視される顧客の声や課題を素早く記録します。</p>
          </div>
          <form class="wl-form" onsubmit={addCustomerVoice}>
            <label class="field-group">
              <span class="field-label">現場の声タイトル</span>
              <input
                type="text"
                bind:value={voiceTitle}
                placeholder="例: 監査レポート出力要望"
                aria-label="現場の声タイトル"
              />
            </label>
            <label class="field-group">
              <span class="field-label">詳細メモ・背景</span>
              <div class="wl-row">
                <input
                  type="text"
                  bind:value={voiceSummary}
                  placeholder="発生場面や困りごとを記入"
                  aria-label="詳細メモ"
                  style="flex:1;"
                />
                <button type="submit" class="btn secondary small">記録</button>
              </div>
            </label>
          </form>
          {#if signals.length > 0}
            <div class="signal-list mt-8">
              {#each signals as sig (sig.id)}
                <div class="signal-item">
                  <div class="signal-head">
                    <span class="badge {sig.source_kind === 'customer_voice' ? 'warn' : 'info'}">
                      {sig.source_kind === 'customer_voice' ? '現場の声 (高重み)' : '市場シグナル'}
                    </span>
                    <strong>{sig.title}</strong>
                    <span class="muted" style="font-size:var(--text-xs);">
                      {sig.captured_at.slice(0, 10)}
                    </span>
                  </div>
                  {#if sig.summary}
                    <div class="muted" style="font-size: var(--text-xs);margin-top:4px;">{sig.summary}</div>
                  {/if}
                  {#if sig.source_url}
                    <div style="margin-top:4px;font-size: var(--text-xs);">
                      <a href={sig.source_url} target="_blank" rel="noopener noreferrer">
                        {sig.source_url}
                      </a>
                    </div>
                  {/if}
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>

      <div class="discovery-col">
        <div class="card stage-card">
          <div class="diag-head">
            <div>
              <h3 class="mt-0 mb-0 section-h3">プロダクト価値診断レポート</h3>
              <p class="rail-desc">市場シグナル・現場の声・現行仕様を突き合わせて未充足ギャップを抽出します。</p>
            </div>
            <div class="diag-actions">
              {#if reports.length > 0}
                <DarkSelect
                  size="sm"
                  fullWidth={false}
                  ariaLabel="診断履歴選択"
                  bind:value={selectedReportId}
                  options={reports.map((rep) => ({
                    value: rep.report.id,
                    label: `${rep.report.created_at.slice(0, 16)}（${triggerModeJa(rep.report.trigger_mode)}）`,
                  }))}
                />
              {/if}
              <button
                type="button"
                class="btn small"
                disabled={diagRunning}
                onclick={runValueDiagnosis}
                data-testid="run-diagnosis-btn"
              >
                <Icon
                  name={diagRunning ? 'loader' : 'sparkles'}
                  size={14}
                  class={diagRunning ? 'spin' : ''}
                />
                {diagRunning ? '診断中...' : '価値診断を実行'}
              </button>
            </div>
          </div>

          {#if selectedReport}
            <div class="diag-meta mt-8">
              <span class="badge info">市場シグナル {selectedReport.report.signal_count}件</span>
              <span class="badge warn">現場の声 {selectedReport.report.voice_count}件</span>
            </div>
            <p class="mt-8">{selectedReport.report.summary}</p>

            <h4 class="diag-subh">現在の強み（充足している価値）</h4>
            <ul class="diag-ul">
              {#each selectedReport.strengths as s, idx (idx)}
                <li>{s}</li>
              {/each}
            </ul>

            <h4 class="diag-subh">未充足ギャップ（提案キュー／仕様作成へ連携）</h4>
            <div class="gap-list">
              {#each selectedReport.gaps as g (g.id || g.title)}
                <div class="gap-card">
                  <div class="gap-head">
                    <span
                      class="badge {g.severity === 'high' ? 'ng' : g.severity === 'medium' ? 'warn' : 'neutral'}"
                    >
                      {severityJa(g.severity)}
                    </span>
                    <strong>{g.title}</strong>
                    <div style="margin-left:auto;display:inline-flex;gap:6px;flex-wrap:wrap;">
                      <button
                        type="button"
                        class="btn secondary small"
                        onclick={() =>
                          onSwitchToProposals({
                            sourceType: 'diagnosis',
                            sourceRef: g.id || selectedReport.report.id,
                            sourceText: g.suggested_prompt || `${g.title}: ${g.description}`,
                          })}
                      >
                        提案キューへ
                      </button>
                      <button
                        type="button"
                        class="btn small"
                        onclick={() =>
                          onSendToIntake(g.suggested_prompt || `${g.title}: ${g.description}`)}
                        data-testid="gap-to-draft-btn"
                      >
                        仕様作成へ送る
                        <Icon name="arrow-right" size={13} />
                      </button>
                    </div>
                  </div>
                  <p class="muted mt-4 mb-0">{g.description}</p>
                </div>
              {/each}
            </div>

            {#if selectedReport.obsolescence_risks.length > 0}
              <h4 class="diag-subh">競合に対する陳腐化リスク</h4>
              <ul class="diag-ul">
                {#each selectedReport.obsolescence_risks as r, idx (idx)}
                  <li>{r}</li>
                {/each}
              </ul>
            {/if}

            {#if selectedReport.non_goal_boundaries.length > 0}
              <h4 class="diag-subh">非目標との境界チェック</h4>
              <ul class="diag-ul">
                {#each selectedReport.non_goal_boundaries as b, idx (idx)}
                  <li>{b}</li>
                {/each}
              </ul>
            {/if}
          {:else}
            <div class="empty-guide">
              <h4>価値診断の進め方</h4>
              <ol class="guide-steps">
                <li><strong>材料を集める</strong><span>左欄で競合ウォッチ対象や現場の声を記録する</span></li>
                <li><strong>ギャップを診断する</strong><span>右上の「価値診断を実行」で現行仕様・非目標と突合する</span></li>
                <li><strong>仕様化へ繋ぐ</strong><span>見つかった未充足ギャップをワンクリックで提案キューや仕様作成へ送る</span></li>
              </ol>
            </div>
          {/if}
        </div>
      </div>
    </div>
  {:else}
    <div class="upstream-grid" data-testid="upstream-queue-panel">
      <div class="discovery-col">
        <div class="card rail-card">
          <div class="diag-head">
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
            <p class="muted mt-8 mb-0">読み込み中...</p>
          {:else if queueList.length === 0}
            <p class="muted small-empty mt-8 mb-0">承認待ちの提案はありません。下のボタンから新しいドラフト案を生成できます。</p>
          {:else}
            <div class="queue-list mt-8">
              {#each queueList as prop (prop.queue_item.id)}
                <button
                  type="button"
                  class="queue-row {selectedProposalId === prop.queue_item.id ? 'active' : ''}"
                  onclick={() => selectProposal(prop)}
                >
                  <div class="wl-item-info">
                    <span
                      class="badge {prop.queue_item.status === 'approved' ? 'ok' : prop.queue_item.status === 'deferred' ? 'neutral' : 'warn'}"
                    >
                      {proposalStatusJa(prop.queue_item.status)}
                    </span>
                    {#if prop.non_goal_conflicts.length > 0}
                      <span class="badge ng">非目標衝突 {prop.non_goal_conflicts.length}</span>
                    {/if}
                    {#if prop.queue_item.source_ref}
                      <code>{prop.queue_item.source_ref}</code>
                    {/if}
                  </div>
                  <div class="queue-row-title">
                    {prop.cascade.strategy_proposal?.title || prop.queue_item.source_text}
                  </div>
                </button>
              {/each}
            </div>
          {/if}
        </div>

        <div class="card rail-card">
          <button
            type="button"
            class="gen-toggle"
            aria-expanded={showGenerator || queueList.length === 0}
            onclick={() => (showGenerator = !(showGenerator || queueList.length === 0))}
          >
            <span class="section-h3">
              <Icon name={showGenerator || queueList.length === 0 ? 'chevron-down' : 'chevron-right'} size={14} class="ico-muted" />
              課題から一括ドラフト生成
            </span>
          </button>

          {#if showGenerator || queueList.length === 0}
            <div class="gen-body">
              <div class="gen-samples">
                <button
                  type="button"
                  class="btn ghost small"
                  onclick={() => fillSampleUpstream('voice')}
                >
                  現場の声サンプル
                </button>
                <button
                  type="button"
                  class="btn ghost small"
                  onclick={() => fillSampleUpstream('diagnosis')}
                >
                  価値診断サンプル
                </button>
              </div>
              <div class="grid-2">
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
                  <input
                    id="up-source-ref"
                    type="text"
                    bind:value={queueSourceRef}
                    placeholder="例: INSIGHT-001"
                  />
                </div>
              </div>
              <div class="field-group">
                <label class="field-label" for="up-source-text">インサイト / 価値診断ギャップ</label>
                <textarea
                  id="up-source-text"
                  bind:value={queueSourceText}
                  style="min-height:84px;"
                  placeholder="顧客要望や課題を入力すると、戦略見直し案・STORY・REQ・記述ルール準拠仕様を一括提案します。"
                ></textarea>
              </div>
              <button
                type="button"
                class="btn secondary small full"
                disabled={queueGenerating}
                onclick={generateUpstreamProposal}
                data-testid="upstream-generate-btn"
              >
                <Icon
                  name={queueGenerating ? 'loader' : 'sparkles'}
                  size={13}
                  class={queueGenerating ? 'spin' : ''}
                />
                {queueGenerating ? '生成・検証中...' : '段階的ドラフト生成（承認キューへ）'}
              </button>
            </div>
          {/if}
        </div>
      </div>

      <div class="discovery-col">
        {#if selectedProposal && editCascade}
          <div class="card stage-card" data-testid="upstream-proposal-detail">
            <!-- Top Decision Bar (never buried below raw Markdown textareas) -->
            <div class="decision-bar">
              <div class="decision-copy">
                <h3 class="mt-0 mb-0 section-h3">
                  提案レビュー・採択判断
                  <HelpTooltip
                    text="AI が生成した段階的ドラフトを人間が最終確認し、非目標との衝突有無と記述ルール準拠を検査したうえで正式採番します。"
                    label="提案レビューの説明"
                    align="left"
                  />
                </h3>
                <p class="rail-desc">{editCascade.summary}</p>
              </div>
              <div class="decision-actions">
                {#if selectedProposal.queue_item.status === 'proposed'}
                  <button
                    type="button"
                    class="btn small"
                    disabled={queueSubmitting ||
                      hasInvalidSpecs ||
                      (activeConflicts.length > 0 && !overrideReason.trim())}
                    onclick={approveQueuedProposal}
                    data-testid="upstream-approve-btn"
                  >
                    <Icon name="check-circle" size={14} />
                    {queueSubmitting ? '登録中...' : '採択して正式採番・保存'}
                  </button>
                  <button
                    type="button"
                    class="btn secondary small"
                    disabled={queueSubmitting}
                    onclick={() => (showDeferBox = !showDeferBox)}
                    data-testid="upstream-defer-toggle-btn"
                  >
                    見送り
                  </button>
                {/if}
                <button
                  type="button"
                  class="btn ghost small"
                  data-testid="proposal-to-intake-btn"
                  onclick={() => onSendToIntake(selectedProposal.queue_item.source_text)}
                >
                  AI ウィザードで深掘り
                </button>
                <button
                  type="button"
                  class="btn ghost small"
                  disabled={lintingCascade}
                  onclick={lintEditedCascade}
                >
                  {lintingCascade ? '検証中...' : 'ルール再検証'}
                </button>
              </div>
            </div>

            {#if selectedProposal.queue_item.status === 'proposed' && showDeferBox}
              <div class="defer-drawer">
                <label class="field-label" for="up-defer-reason">見送り理由</label>
                <div class="wl-row">
                  <input
                    id="up-defer-reason"
                    type="text"
                    bind:value={deferReason}
                    style="flex:1;"
                    placeholder="例: 今期マイルストーンのスコープ外として保留"
                  />
                  <button
                    type="button"
                    class="btn secondary small"
                    disabled={queueSubmitting}
                    onclick={deferQueuedProposal}
                  >
                    見送りを確定
                  </button>
                </div>
              </div>
            {:else if selectedProposal.queue_item.status !== 'proposed'}
              <div class="status-note">
                状態: <strong>{proposalStatusJa(selectedProposal.queue_item.status)}</strong>
                {#if parseApprovedKeys(selectedProposal.queue_item.approved_keys_json)}
                  · 採番キー: <code>{parseApprovedKeys(selectedProposal.queue_item.approved_keys_json)}</code>
                {/if}
                {#if selectedProposal.queue_item.defer_reason}
                  · 見送り理由: {selectedProposal.queue_item.defer_reason}
                {/if}
              </div>
            {/if}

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
                    <label class="field-label" for="up-override-reason">
                      例外承認理由（非目標と衝突するため採択時は必須）
                    </label>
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
              <div class="strategy-box">
                <div class="wl-item-info">
                  <span class="badge info">
                    戦略見直し案: {strategyActionJa(editCascade.strategy_proposal.action)}
                  </span>
                  {#if editCascade.strategy_proposal.theme_key}
                    <code>{editCascade.strategy_proposal.theme_key}</code>
                  {/if}
                  <span class="muted" style="font-size:var(--text-xs);">
                    優先度 P{editCascade.strategy_proposal.suggested_priority}
                  </span>
                </div>
                <div class="mt-4"><strong>{editCascade.strategy_proposal.title}</strong></div>
                <div class="muted mt-4" style="font-size:var(--text-xs);">{editCascade.strategy_proposal.rationale}</div>
              </div>
            {/if}

            <div class="wl-list">
              {#each editCascade.items as item, idx (item.temp_id || idx)}
                <div class="gap-card">
                  <div class="draft-step-head">
                    <div class="wl-item-info">
                      <span class="draft-step-title">
                        ドラフト {idx + 1}: {ITEM_TYPE_LABEL[item.item_type] ?? item.item_type}
                      </span>
                      <code class="muted temp-id-mono">{item.temp_id}</code>
                      {#if item.source_insight_ref}
                        <span class="muted" style="font-size:var(--text-xs);">根拠: {item.source_insight_ref}</span>
                      {/if}
                    </div>
                    {#if item.item_type === 'spec' && item.ears_lint}
                      <span class="badge {item.ears_lint.valid ? 'ok' : 'ng'}">
                        {item.ears_lint.valid
                          ? '記述ルール準拠'
                          : `違反 ${item.ears_lint.error_count}件`}
                      </span>
                    {/if}
                  </div>
                  <div class="draft-fields-grid">
                    <label class="field-group">
                      <span class="field-label">タイトル</span>
                      <input
                        type="text"
                        aria-label="タイトル"
                        bind:value={item.title}
                        disabled={selectedProposal.queue_item.status !== 'proposed'}
                      />
                    </label>
                    <label class="field-group">
                      <span class="field-label">機能領域</span>
                      <DarkSelect
                        size="sm"
                        bind:value={item.component}
                        ariaLabel="機能領域"
                        disabled={selectedProposal.queue_item.status !== 'proposed'}
                        options={[
                          { value: '', label: '機能領域を選択' },
                          ...FEATURE_CATALOG.map((fc) => ({ value: fc.id, label: fc.label })),
                        ]}
                      />
                    </label>
                    <label class="field-group">
                      <span class="field-label">優先度</span>
                      <DarkSelect
                        size="sm"
                        ariaLabel="優先度"
                        value={String(item.priority || 3)}
                        disabled={selectedProposal.queue_item.status !== 'proposed'}
                        onchange={(v) => (item.priority = Number(v) || 3)}
                        options={PRIORITY_OPTIONS}
                      />
                    </label>
                  </div>
                  <div class="field-group mt-8">
                    <div class="draft-body-head">
                      <span class="field-label">本文・受け入れ条件</span>
                      {#if selectedProposal.queue_item.status === 'proposed'}
                        <button
                          type="button"
                          class="btn ghost small"
                          onclick={() => {
                            const id = item.temp_id || String(idx);
                            editingDraftIds = { ...editingDraftIds, [id]: !editingDraftIds[id] };
                          }}
                        >
                          <Icon name={editingDraftIds[item.temp_id || String(idx)] ? 'eye' : 'pencil'} size={12} />
                          {editingDraftIds[item.temp_id || String(idx)] ? 'プレビュー' : 'Markdown編集'}
                        </button>
                      {/if}
                    </div>
                    {#if editingDraftIds[item.temp_id || String(idx)]}
                      <textarea
                        rows="5"
                        bind:value={item.body_md}
                        disabled={selectedProposal.queue_item.status !== 'proposed'}
                      ></textarea>
                    {:else}
                      <div class="draft-md-preview md-rendered">
                        <!-- eslint-disable-next-line svelte/no-at-html-tags -->
                        {@html renderMarkdown(item.body_md || '（本文なし）')}
                      </div>
                    {/if}
                  </div>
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
          </div>
        {:else}
          <div class="card stage-card">
            <div class="empty-guide">
              <h4>提案キューの進め方</h4>
              <ol class="guide-steps">
                <li><strong>ドラフト生成</strong><span>左欄のフォームから現場の声や課題を入力し、戦略・STORY・仕様を一括生成する</span></li>
                <li><strong>内容確認・修正</strong><span>非目標衝突や優先度・受け入れ条件を確認する</span></li>
                <li><strong>採択または見送り</strong><span>上部の判断バーから正式採番するか、理由付きで見送る</span></li>
              </ol>
            </div>
          </div>
        {/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .market-diag-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
  }
  .section-h3 {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: var(--text-base);
  }
  .discovery-grid {
    display: grid;
    grid-template-columns: minmax(320px, 380px) minmax(0, 1fr);
    gap: 16px;
    align-items: start;
  }
  .upstream-grid {
    display: grid;
    grid-template-columns: minmax(290px, 340px) minmax(0, 1fr);
    gap: 16px;
    align-items: start;
  }
  .rail-card {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin-bottom: 0;
  }
  .stage-card {
    display: flex;
    flex-direction: column;
    gap: 14px;
    margin-bottom: 0;
  }
  .rail-head {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .rail-desc {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--muted);
    line-height: 1.5;
  }
  .small-empty {
    font-size: var(--text-xs);
    line-height: 1.5;
  }
  .wl-meta-grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 128px;
    gap: 8px;
  }
  .unit-input-wrap {
    position: relative;
    display: flex;
    align-items: center;
  }
  .unit-input-wrap input {
    padding-right: 26px;
  }
  .unit-suffix {
    position: absolute;
    right: 10px;
    font-size: var(--text-xs);
    color: var(--muted);
    pointer-events: none;
  }
  .gen-toggle {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--text);
    font-family: inherit;
    cursor: pointer;
    text-align: left;
  }
  .gen-body {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding-top: 10px;
    border-top: 1px solid var(--border);
  }
  .gen-samples {
    display: flex;
    align-items: center;
    gap: 4px;
    flex-wrap: wrap;
  }
  .decision-bar {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    flex-wrap: wrap;
    padding-bottom: 12px;
    border-bottom: 1px solid var(--border);
  }
  .decision-copy {
    flex: 1;
    min-width: 220px;
  }
  .decision-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    flex-shrink: 0;
  }
  .defer-drawer {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 10px 12px;
    border-radius: var(--r-sm);
    background: var(--panel-2);
    border: 1px solid var(--border);
  }
  .status-note {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .draft-step-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .draft-step-title {
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--text);
  }
  .temp-id-mono {
    font-size: var(--text-xs);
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
  .draft-fields-grid {
    display: grid;
    grid-template-columns: minmax(0, 1.8fr) minmax(0, 1fr) 160px;
    gap: 8px;
    margin-top: 10px;
  }
  .empty-guide {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 16px 8px;
    max-width: 540px;
  }
  .empty-guide h4 {
    margin: 0;
    font-size: var(--text-md);
    color: var(--text);
  }
  .guide-steps {
    margin: 0;
    padding-left: 20px;
    display: flex;
    flex-direction: column;
    gap: 10px;
    font-size: var(--text-sm);
  }
  .guide-steps li {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .guide-steps li span {
    color: var(--muted);
    font-size: var(--text-xs);
  }
  .discovery-col {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
  }
  .wl-form {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .wl-row {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    align-items: center;
  }
  .wl-list,
  .signal-list,
  .gap-list,
  .queue-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .wl-item,
  .signal-item,
  .gap-card,
  .strategy-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
  }
  .wl-item {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
    align-items: center;
  }
  .wl-item-info,
  .wl-item-btns,
  .signal-head,
  .diag-meta,
  .gap-head,
  .diag-actions {
    display: flex;
    gap: 6px;
    align-items: center;
    flex-wrap: wrap;
  }
  .diag-head {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    align-items: center;
    flex-wrap: wrap;
  }
  .diag-subh {
    margin: 12px 0 6px;
    font-size: var(--text-sm);
  }
  .diag-ul {
    margin: 0;
    padding-left: 18px;
    font-size: var(--text-sm);
  }
  .field-group {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .field-label {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--muted);
  }
  .grid-2 {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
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
  .queue-row-title {
    margin-top: 4px;
    font-size: var(--text-sm);
    font-weight: 500;
  }
  .conflict-alert-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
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
  .lint-errors {
    font-size: var(--text-xs);
    color: var(--ng);
  }
  .mt-4 {
    margin-top: 4px;
  }
  @media (max-width: 960px) {
    .discovery-grid,
    .upstream-grid,
    .draft-fields-grid,
    .wl-meta-grid,
    .grid-2 {
      grid-template-columns: 1fr;
    }
  }
</style>
