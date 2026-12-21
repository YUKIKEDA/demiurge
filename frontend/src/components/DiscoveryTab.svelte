<script lang="ts">
  import {
    apiFetch,
    type DiscoveryInsight,
    type DiscoveryListResponse,
    type DiscoverySyncDiffReport,
    type Item,
  } from '../lib/api';
  import {
    GLOSSARY,
    insightStatusJa,
    syncStateJa,
    toRepoRelativeSpecPath,
  } from '../lib/glossary';
  import { renderMarkdown } from '../lib/markdown';
  import type { NotifyFn } from '../lib/toast';
  import DarkSelect from './DarkSelect.svelte';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';
  import MarketDiagnosisView, { type UpstreamPrefill } from './discovery/MarketDiagnosisView.svelte';
  import StrategyKpiView from './discovery/StrategyKpiView.svelte';
  import GitOpsSyncModal from './ui/GitOpsSyncModal.svelte';
  import Modal from './ui/Modal.svelte';

  interface Props {
    initialView?: string;
    initialItem?: string;
    onRouteChange?: (patch: { view?: string; item?: string }, replace?: boolean) => void;
    onNotify: NotifyFn;
    onOpenSpec: (key: string) => void;
    onSendToIntake?: (prompt: string) => void;
    onApprovedProposal?: (primaryKey?: string) => void;
    canManage?: boolean;
    onRequestAdminLogin?: () => void;
  }

  let {
    initialView = '',
    initialItem = '',
    onRouteChange,
    onNotify,
    onOpenSpec,
    onSendToIntake,
    onApprovedProposal,
    canManage = false,
    onRequestAdminLogin,
  }: Props = $props();

  type DiscoverySubView = 'insights' | 'watch_diagnosis' | 'proposals' | 'strategy';
  function toSubView(v?: string): DiscoverySubView {
    return v === 'watch_diagnosis' || v === 'proposals' || v === 'strategy' ? v : 'insights';
  }
  let subView = $state<DiscoverySubView>('insights');
  let upstreamPrefill = $state<UpstreamPrefill | null>(null);

  let data = $state<DiscoveryListResponse | null>(null);
  let loading = $state(true);
  let sourceFilter = $state<'all' | 'manual_voice' | 'auto_market_signal'>('all');
  let searchText = $state('');
  let selectedKey = $state('');
  let lastSyncedItemProp = '';

  function switchSubView(next: DiscoverySubView) {
    if (subView === next) return;
    subView = next;
    onRouteChange?.({ view: next === 'insights' ? '' : next, item: '' });
  }

  function selectInsightKey(key: string) {
    selectedKey = key;
    lastSyncedItemProp = key;
    onRouteChange?.({ view: '', item: key });
  }

  $effect(() => {
    const nextView = toSubView(initialView);
    if (subView !== nextView) {
      subView = nextView;
    }
    const nextItem = initialItem || '';
    if (nextItem !== lastSyncedItemProp) {
      lastSyncedItemProp = nextItem;
      if (nextItem) {
        selectedKey = nextItem;
      } else if (data && data.insights.length > 0) {
        selectedKey = data.insights[0].key;
      }
    }
  });

  // Create / Edit modal state
  let showEditorModal = $state(false);
  let editingKey = $state('');
  let formTitle = $state('');
  let formSourceType = $state<'manual_voice' | 'auto_market_signal'>('manual_voice');
  let formKind = $state<'pain_point' | 'opportunity' | 'competitor' | 'market_trend' | 'customer_voice'>('pain_point');
  let formPersona = $state('');
  let formEvidence = $state('');
  let formCompetitor = $state('');
  let formSeverity = $state(2);
  let formStatus = $state<'active' | 'addressed' | 'archived'>('active');
  let formSummary = $state('');
  let saving = $state(false);

  // Story linking / creation state
  let linkStoryKey = $state('');
  let linking = $state(false);
  let creatingStory = $state(false);

  // GitOps sync drawer/modal
  let showSyncModal = $state(false);
  let syncDiff = $state<DiscoverySyncDiffReport | null>(null);
  let syncing = $state(false);

  $effect(() => {
    loadDiscovery();
  });

  async function loadDiscovery() {
    loading = true;
    try {
      const params = new URLSearchParams();
      if (sourceFilter !== 'all') params.set('source_type', sourceFilter);
      if (searchText.trim()) params.set('q', searchText.trim());
      const res = await apiFetch<DiscoveryListResponse>(`/api/discovery/insights?${params.toString()}`);
      data = res;
      if (res.insights.length > 0 && !res.insights.some((i) => i.key === selectedKey)) {
        selectedKey = res.insights[0].key;
      } else if (res.insights.length === 0) {
        selectedKey = '';
      }
    } catch (e) {
      onNotify('市場・顧客分析データの取得に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      loading = false;
    }
  }

  let selectedInsight = $derived<DiscoveryInsight | null>(
    data?.insights.find((i) => i.key === selectedKey) ?? null,
  );

  let availableStoriesToLink = $derived.by<Item[]>(() => {
    if (!data?.stories || !selectedInsight) return [];
    const linked = new Set(selectedInsight.linked_stories || []);
    return data.stories.filter((s) => !linked.has(s.key) && s.status !== 'deprecated');
  });

  function openCreateModal() {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    editingKey = '';
    formTitle = '';
    formSourceType = 'manual_voice';
    formKind = 'pain_point';
    formPersona = '';
    formEvidence = '';
    formCompetitor = '';
    formSeverity = 2;
    formStatus = 'active';
    formSummary = '';
    showEditorModal = true;
  }

  function openEditModal(ins: DiscoveryInsight) {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    editingKey = ins.key;
    formTitle = ins.title;
    formSourceType = ins.source_type;
    formKind = ins.insight_kind;
    formPersona = ins.target_persona;
    formEvidence = ins.evidence_source;
    formCompetitor = ins.competitor_name || '';
    formSeverity = ins.severity;
    formStatus = ins.status;
    formSummary = ins.summary_md || '';
    showEditorModal = true;
  }

  async function saveInsight() {
    if (!formTitle.trim() || !formPersona.trim() || !formEvidence.trim()) {
      onNotify('タイトル・対象ペルソナ・根拠出典はすべて必須です', 'info');
      return;
    }
    saving = true;
    try {
      const payload = {
        title: formTitle.trim(),
        source_type: formSourceType,
        insight_kind: formKind,
        target_persona: formPersona.trim(),
        evidence_source: formEvidence.trim(),
        competitor_name: formCompetitor.trim(),
        severity: Number(formSeverity),
        status: formStatus,
        summary_md: formSummary,
      };
      if (editingKey) {
        const updated = await apiFetch<DiscoveryInsight>(`/api/discovery/insights/${editingKey}`, {
          method: 'PATCH',
          body: JSON.stringify(payload),
        });
        selectedKey = updated.key;
        onNotify(`${updated.key} を更新しました`, 'success');
      } else {
        const created = await apiFetch<DiscoveryInsight>('/api/discovery/insights', {
          method: 'POST',
          body: JSON.stringify(payload),
        });
        selectedKey = created.key;
        onNotify(`${created.key} を登録しました`, 'success');
      }
      showEditorModal = false;
      await loadDiscovery();
    } catch (e) {
      onNotify('保存に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      saving = false;
    }
  }

  async function attachStory() {
    if (!selectedInsight || !linkStoryKey) return;
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    linking = true;
    try {
      await apiFetch(`/api/discovery/insights/${selectedInsight.key}/link-story`, {
        method: 'POST',
        body: JSON.stringify({ story_key: linkStoryKey }),
      });
      onNotify(`${selectedInsight.key} に ${linkStoryKey} を紐づけました`, 'success');
      linkStoryKey = '';
      await loadDiscovery();
    } catch (e) {
      onNotify('STORY 紐づけに失敗しました: ' + (e as Error).message, 'error');
    } finally {
      linking = false;
    }
  }

  async function detachStory(storyKey: string) {
    if (!selectedInsight) return;
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    try {
      await apiFetch(`/api/discovery/insights/${selectedInsight.key}/link-story/${storyKey}`, {
        method: 'DELETE',
      });
      onNotify(`${storyKey} の紐づけを解除しました`, 'success');
      await loadDiscovery();
    } catch (e) {
      onNotify('紐づけ解除に失敗しました: ' + (e as Error).message, 'error');
    }
  }

  async function createStoryFromInsight() {
    if (!selectedInsight) return;
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    creatingStory = true;
    try {
      const res = await apiFetch<{ story: Item; insight: DiscoveryInsight }>(
        `/api/discovery/insights/${selectedInsight.key}/create-story`,
        {
          method: 'POST',
          body: JSON.stringify({}),
        },
      );
      onNotify(`${selectedInsight.key} から ${res.story.key} を起票し紐づけました`, 'success');
      await loadDiscovery();
    } catch (e) {
      onNotify('STORY 起票に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      creatingStory = false;
    }
  }

  async function openSyncModal() {
    showSyncModal = true;
    syncing = true;
    try {
      syncDiff = await apiFetch<DiscoverySyncDiffReport>('/api/discovery/sync/diff');
    } catch (e) {
      onNotify('GitOps 差分確認に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      syncing = false;
    }
  }

  async function runSyncExport() {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    syncing = true;
    try {
      const res = await apiFetch<{ exported: number }>('/api/discovery/sync/export', { method: 'POST' });
      onNotify(`specs/discovery へ ${res.exported} 件エクスポートしました`, 'success');
      syncDiff = await apiFetch<DiscoverySyncDiffReport>('/api/discovery/sync/diff');
    } catch (e) {
      onNotify('エクスポートに失敗しました: ' + (e as Error).message, 'error');
    } finally {
      syncing = false;
    }
  }

  async function runSyncImport() {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    syncing = true;
    try {
      const res = await apiFetch<{ imported: number }>('/api/discovery/sync/import', { method: 'POST' });
      onNotify(`specs/discovery から取り込みを完了しました（新規 ${res.imported} 件）`, 'success');
      await loadDiscovery();
      syncDiff = await apiFetch<DiscoverySyncDiffReport>('/api/discovery/sync/diff');
    } catch (e) {
      onNotify('インポートに失敗しました: ' + (e as Error).message, 'error');
    } finally {
      syncing = false;
    }
  }

  function sourceLabel(st: string): string {
    return st === 'auto_market_signal' ? 'AI 市場シグナル' : '生の現場の声';
  }

  function kindLabel(k: string): string {
    switch (k) {
      case 'pain_point':
        return '顧客課題';
      case 'opportunity':
        return '事業機会';
      case 'competitor':
        return '競合動向';
      case 'market_trend':
        return '市場トレンド';
      case 'customer_voice':
        return '顧客の声';
      default:
        return k;
    }
  }
</script>

<div class="discovery-shell">
  <div class="header disc-header">
    <div class="disc-title-row">
      <h2>
        <Icon name="compass" size={18} class="ico-muted" />
        {GLOSSARY.navDiscovery.label}
        <HelpTooltip
          text="生の現場の声と AI 市場シグナルを構造化管理し、ユーザーストーリー（STORY）の一次根拠をトレースします"
          label="市場・顧客分析の説明"
          align="left"
        />
      </h2>
      {#if data}
        <span class="badge neutral">全 {data.insights.length} 件</span>
      {/if}
    </div>
    <div class="disc-header-right">
      <div class="ui-segmented" role="tablist" aria-label="市場・顧客分析ビュー" data-testid="discovery-subview-tabs">
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'insights'}
          class="ui-seg-btn {subView === 'insights' ? 'active' : ''}"
          data-testid="discovery-subtab-insights"
          onclick={() => switchSubView('insights')}
        >
          インサイト・現場の声
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'watch_diagnosis'}
          class="ui-seg-btn {subView === 'watch_diagnosis' ? 'active' : ''}"
          data-testid="discovery-subtab-watch"
          onclick={() => switchSubView('watch_diagnosis')}
        >
          市場ウォッチ &amp; 価値診断
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'proposals'}
          class="ui-seg-btn {subView === 'proposals' ? 'active' : ''}"
          data-testid="discovery-subtab-proposals"
          onclick={() => switchSubView('proposals')}
        >
          提案・承認キュー
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'strategy'}
          class="ui-seg-btn {subView === 'strategy' ? 'active' : ''}"
          data-testid="discovery-subtab-strategy"
          onclick={() => switchSubView('strategy')}
        >
          方針・戦略 KPI
        </button>
      </div>
      {#if subView !== 'strategy'}
        <div class="row-actions" style="margin-top:0;">
          <button type="button" class="btn ghost small" onclick={openSyncModal}>
            <Icon name="git-branch" size={14} />
            GitOps 同期
          </button>
          <HelpTooltip text={GLOSSARY.gitopsSync.help} label="GitOps同期の説明" align="right" />
          {#if subView === 'insights'}
            <button type="button" class="btn secondary small" onclick={openCreateModal}>
              <Icon name="plus" size={14} />
              新規インサイト
            </button>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  {#if subView === 'insights'}
  <!-- Compact 1-row Mechanical Traceability Gap Strip -->
  {#if data && (data.gaps.unlinked_stories.length > 0 || data.gaps.unaddressed_high_priority_insights.length > 0)}
    <section class="gaps-strip" data-testid="discovery-gaps-strip">
      {#if data.gaps.unaddressed_high_priority_insights.length > 0}
        <div class="gap-inline-group">
          <span class="gap-inline-label warn">
            <span class="gap-dot warn"></span>
            未起票の高優先度 {data.gaps.unaddressed_high_priority_insights.length}件
          </span>
          {#each data.gaps.unaddressed_high_priority_insights.slice(0, 1) as ins (ins.key)}
            <button
              type="button"
              class="gap-chip"
              onclick={() => selectInsightKey(ins.key)}
              title={ins.title}
            >
              <code>{ins.key}</code>
              <span>{ins.title}</span>
            </button>
          {/each}
          {#if data.gaps.unaddressed_high_priority_insights.length > 1}
            <span class="gap-more">+{data.gaps.unaddressed_high_priority_insights.length - 1}</span>
          {/if}
        </div>
      {/if}
      {#if data.gaps.unlinked_stories.length > 0}
        <div class="gap-inline-group">
          <span class="gap-inline-label">
            <span class="gap-dot info"></span>
            根拠未接続 STORY {data.gaps.unlinked_stories.length}件
          </span>
          {#each data.gaps.unlinked_stories.slice(0, 1) as st (st.key)}
            <button
              type="button"
              class="gap-chip"
              onclick={() => onOpenSpec(st.key)}
              title={st.title}
            >
              <code>{st.key}</code>
              <span>{st.title}</span>
            </button>
          {/each}
          {#if data.gaps.unlinked_stories.length > 1}
            <span class="gap-more">+{data.gaps.unlinked_stories.length - 1}</span>
          {/if}
        </div>
      {/if}
    </section>
  {/if}

  <div class="disc-workspace">
    <!-- Left Pane: Filter, Search & List -->
    <aside class="disc-list-pane card">
      <div class="filter-pills">
        <button
          type="button"
          class="pill {sourceFilter === 'all' ? 'active' : ''}"
          onclick={() => { sourceFilter = 'all'; loadDiscovery(); }}
        >
          すべて
        </button>
        <button
          type="button"
          class="pill {sourceFilter === 'manual_voice' ? 'active' : ''}"
          onclick={() => { sourceFilter = 'manual_voice'; loadDiscovery(); }}
        >
          生の現場の声
        </button>
        <button
          type="button"
          class="pill {sourceFilter === 'auto_market_signal' ? 'active' : ''}"
          onclick={() => { sourceFilter = 'auto_market_signal'; loadDiscovery(); }}
        >
          AI 市場シグナル
        </button>
      </div>

      <div class="search-row">
        <input
          type="text"
          placeholder="キー・タイトル・ペルソナ・出典で検索..."
          bind:value={searchText}
          onkeydown={(e) => e.key === 'Enter' && loadDiscovery()}
        />
        <button type="button" class="btn ghost small" onclick={loadDiscovery} aria-label="検索">
          <Icon name="search" size={14} />
        </button>
      </div>

      <div class="insight-scroll">
        {#if loading && !data}
          <div class="muted pad-msg">読み込み中...</div>
        {:else if !data || data.insights.length === 0}
          <div class="muted pad-msg">条件に一致するインサイトはありません。</div>
        {:else}
          {#each data.insights as ins (ins.key)}
            <button
              type="button"
              class="insight-row {selectedKey === ins.key ? 'active' : ''}"
              onclick={() => selectInsightKey(ins.key)}
            >
              <div class="row-top">
                <code class="ins-key">{ins.key}</code>
                <span class="row-prio {ins.severity <= 2 ? 'high' : ''}">P{ins.severity}</span>
                <span class="row-src">{sourceLabel(ins.source_type)}</span>
              </div>
              <div class="row-title">{ins.title}</div>
              <div class="row-meta muted">
                <span>{ins.target_persona}</span>
                <span>STORY {ins.linked_stories?.length ?? 0}</span>
              </div>
            </button>
          {/each}
        {/if}
      </div>
    </aside>

    <!-- Right Pane: Detail & STORY Traceability -->
    <section class="disc-detail-pane card">
      {#if !selectedInsight}
        <div class="empty-guide">
          <h4>顧客の声・市場シグナルから仕様へ繋げる</h4>
          <ol class="guide-steps">
            <li><strong>記録する</strong><span>現場ヒアリングや競合の動向をインサイトとして残す</span></li>
            <li><strong>仕様化する</strong><span>選択中のインサイトから AI 仕様作成へ送る</span></li>
            <li><strong>根拠を繋ぐ</strong><span>ユーザーストーリー（STORY）と紐づけて追跡する</span></li>
          </ol>
          <p class="muted small-txt">左の一覧からインサイトを選択するか、右上の「新規インサイト」から登録してください。</p>
        </div>
      {:else}
        <div class="detail-head">
          <div class="detail-head-copy">
            <div class="detail-meta-line">
              <code>{selectedInsight.key}</code>
              <span>{sourceLabel(selectedInsight.source_type)}</span>
              <span>{kindLabel(selectedInsight.insight_kind)}</span>
              <span class="badge {selectedInsight.severity <= 2 ? 'warn' : 'neutral'}">
                P{selectedInsight.severity}
              </span>
              <span class="badge {selectedInsight.status === 'addressed' ? 'ok' : 'neutral'}">
                {insightStatusJa(selectedInsight.status)}
              </span>
            </div>
            <h3>{selectedInsight.title}</h3>
          </div>
          <div class="detail-actions">
            {#if onSendToIntake}
              <button
                type="button"
                class="btn {selectedInsight.status === 'addressed' ? 'secondary' : 'primary'} small"
                data-testid="insight-to-intake-btn"
                onclick={() => onSendToIntake(`[${selectedInsight.key}] ${selectedInsight.title}\n${selectedInsight.summary_md || ''}`.trim())}
              >
                <Icon name="sparkles" size={13} />
                AI 仕様作成へ進む
              </button>
            {/if}
            <button
              type="button"
              class="btn secondary small"
              onclick={() => {
                upstreamPrefill = {
                  sourceType: 'voice',
                  sourceRef: selectedInsight.key,
                  sourceText: `${selectedInsight.title}\n${selectedInsight.summary_md || ''}`.trim(),
                };
                switchSubView('proposals');
              }}
            >
              一括提案キューへ
            </button>
            <button type="button" class="btn ghost small" onclick={() => openEditModal(selectedInsight)}>
              <Icon name="pencil" size={13} />
              編集
            </button>
          </div>
        </div>

        <div class="meta-strip">
          <div class="meta-item">
            <span class="meta-lbl">対象ペルソナ</span>
            <span>{selectedInsight.target_persona}</span>
          </div>
          <div class="meta-item">
            <span class="meta-lbl">根拠出典</span>
            <span>{selectedInsight.evidence_source}</span>
          </div>
          {#if selectedInsight.competitor_name}
            <div class="meta-item">
              <span class="meta-lbl">競合対象</span>
              <span>{selectedInsight.competitor_name}</span>
            </div>
          {/if}
        </div>

        <div class="detail-body markdown-body">
          <!-- eslint-disable-next-line svelte/no-at-html-tags -->
          {@html renderMarkdown(selectedInsight.summary_md || '_詳細メモは未記入です_')}
        </div>

        <div class="story-trace-box">
          <div class="trace-head">
            <h4>
              紐づけられたユーザーストーリー（STORY）
            </h4>
            <button
              type="button"
              class="btn secondary small"
              disabled={creatingStory}
              onclick={createStoryFromInsight}
            >
              <Icon name="plus" size={13} />
              {creatingStory ? '起票中...' : 'STORY を直接起票'}
            </button>
          </div>

          {#if !selectedInsight.linked_stories || selectedInsight.linked_stories.length === 0}
            <p class="muted small-txt">まだ STORY が紐づいていません。上のボタンから新規起票するか、下のドロップダウンから既存 STORY を接続できます。</p>
          {:else}
            <div class="linked-story-chips">
              {#each selectedInsight.linked_stories as sk (sk)}
                <div class="linked-chip">
                  <button type="button" class="chip-link" onclick={() => onOpenSpec(sk)}>
                    <code>{sk}</code>
                    <Icon name="arrow-right" size={12} />
                  </button>
                  <button
                    type="button"
                    class="chip-unlink"
                    title="紐づけを解除"
                    onclick={() => detachStory(sk)}
                  >
                    <Icon name="x" size={12} />
                  </button>
                </div>
              {/each}
            </div>
          {/if}

          <div class="link-existing-row">
            <DarkSelect
              bind:value={linkStoryKey}
              ariaLabel="紐づける STORY を選択"
              size="sm"
              options={[
                { value: '', label: '既存 STORY を選択して紐づけ...' },
                ...availableStoriesToLink.map((st) => ({ value: st.key, label: `${st.key}: ${st.title}` })),
              ]}
            />
            <button
              type="button"
              class="btn secondary small"
              disabled={!linkStoryKey || linking}
              onclick={attachStory}
            >
              紐づける
            </button>
          </div>
        </div>
      {/if}
    </section>
  </div>
  {:else if subView === 'strategy'}
    <StrategyKpiView
      {canManage}
      {onRequestAdminLogin}
      {onNotify}
      {onOpenSpec}
    />
  {:else}
    <MarketDiagnosisView
      mode={subView}
      {canManage}
      {onRequestAdminLogin}
      prefill={upstreamPrefill}
      onConsumedPrefill={() => (upstreamPrefill = null)}
      onSwitchToProposals={(pf) => {
        upstreamPrefill = pf;
        switchSubView('proposals');
      }}
      onSendToIntake={(prompt) => onSendToIntake?.(prompt)}
      onApprovedProposal={(key) => onApprovedProposal?.(key)}
      {onNotify}
    />
  {/if}
</div>

{#if showEditorModal}
  <Modal
    title={editingKey ? `${editingKey} を編集` : '新規インサイト登録'}
    ariaLabel="インサイト登録・編集"
    size="md"
    onClose={() => (showEditorModal = false)}
  >
      <div class="form-row">
        <label for="ins-title">タイトル *</label>
        <input id="ins-title" type="text" bind:value={formTitle} placeholder="例: 監査証跡の手動集計負荷が高い" />
      </div>
      <div class="form-grid-2">
        <div class="form-row">
          <label for="ins-src">情報源区分 *</label>
          <DarkSelect
            id="ins-src"
            bind:value={formSourceType}
            ariaLabel="情報源区分"
            options={[
              { value: 'manual_voice', label: '生の現場の声（手動入力）' },
              { value: 'auto_market_signal', label: 'AI 市場シグナル（自動収集）' },
            ]}
          />
        </div>
        <div class="form-row">
          <label for="ins-kind">分析種別</label>
          <DarkSelect
            id="ins-kind"
            bind:value={formKind}
            ariaLabel="分析種別"
            options={[
              { value: 'pain_point', label: '顧客課題' },
              { value: 'customer_voice', label: '顧客の声' },
              { value: 'opportunity', label: '事業機会' },
              { value: 'competitor', label: '競合動向' },
              { value: 'market_trend', label: '市場トレンド' },
            ]}
          />
        </div>
      </div>
      <div class="form-grid-2">
        <div class="form-row">
          <label for="ins-persona">対象ペルソナ *</label>
          <input id="ins-persona" type="text" bind:value={formPersona} placeholder="例: QAエンジニア / テックリード" />
        </div>
        <div class="form-row">
          <label for="ins-sev">重要度 (1=最高 〜 5=低)</label>
          <DarkSelect
            id="ins-sev"
            value={String(formSeverity)}
            ariaLabel="重要度"
            onchange={(v) => (formSeverity = Number(v))}
            options={[
              { value: '1', label: 'P1 (最重要)' },
              { value: '2', label: 'P2 (高)' },
              { value: '3', label: 'P3 (中)' },
              { value: '4', label: 'P4 (低)' },
              { value: '5', label: 'P5 (参考)' },
            ]}
          />
        </div>
      </div>
      <div class="form-grid-2">
        <div class="form-row">
          <label for="ins-ev">根拠出典 (インタビュー / URL 等) *</label>
          <input id="ins-ev" type="text" bind:value={formEvidence} placeholder="例: 商談メモ #42 / https://..." />
        </div>
        <div class="form-row">
          <label for="ins-comp">競合名（任意）</label>
          <input id="ins-comp" type="text" bind:value={formCompetitor} placeholder="例: Competitor X" />
        </div>
      </div>
      {#if editingKey}
        <div class="form-row">
          <label for="ins-status">ステータス</label>
          <DarkSelect
            id="ins-status"
            bind:value={formStatus}
            ariaLabel="ステータス"
            options={[
              { value: 'active', label: '未対応' },
              { value: 'addressed', label: '対応済（STORY接続）' },
              { value: 'archived', label: 'アーカイブ済' },
            ]}
          />
        </div>
      {/if}
      <div class="form-row">
        <label for="ins-md">詳細メモ（Markdown）</label>
        <textarea id="ins-md" rows="5" bind:value={formSummary}></textarea>
      </div>
    {#snippet footer()}
      <button type="button" class="btn primary" disabled={saving} onclick={saveInsight}>
        {saving ? '保存中...' : '保存する'}
      </button>
    {/snippet}
  </Modal>
{/if}

<GitOpsSyncModal
  open={showSyncModal}
  title="specs/discovery GitOps 同期・差分確認"
  ariaLabel="GitOps 同期・差分確認"
  {syncing}
  loaded={Boolean(syncDiff)}
  summaryText={syncDiff ? `対象: ${toRepoRelativeSpecPath(syncDiff.discovery_dir, 'specs/discovery')}（同期済 ${syncDiff.in_sync_count} 件 / 差分あり ${syncDiff.dirty_count} 件）` : ''}
  items={(syncDiff?.items || []).map((it) => ({
    key: it.key,
    title: it.title,
    stateLabel: syncStateJa(it.sync_state),
    inSync: it.sync_state === 'in_sync',
  }))}
  importLabel="Git → DB 取り込み"
  exportLabel="DB → specs/discovery へ出力"
  onClose={() => (showSyncModal = false)}
  onImport={runSyncImport}
  onExport={runSyncExport}
/>

<style>
  .discovery-shell {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
    overflow: hidden;
    gap: 10px;
  }
  .disc-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    margin-bottom: 0;
    padding-bottom: 6px;
    flex-shrink: 0;
  }
  .disc-title-row {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .disc-title-row h2 {
    font-size: var(--text-md);
  }
  .gaps-strip {
    display: flex;
    align-items: center;
    flex-wrap: nowrap;
    gap: 16px;
    padding: 6px 0;
    border-bottom: 1px solid var(--border);
    background: transparent;
    overflow-x: auto;
    scrollbar-width: none;
    flex-shrink: 0;
  }
  .gap-inline-group {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
    white-space: nowrap;
  }
  .gap-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    flex-shrink: 0;
  }
  .gap-dot.warn {
    background: var(--amber);
  }
  .gap-dot.info {
    background: var(--blue);
  }
  .gap-more {
    font-size: var(--text-xs);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .gap-inline-label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    font-weight: 500;
    color: var(--text-sec);
    white-space: nowrap;
  }
  .gap-inline-label.warn {
    color: var(--text);
  }
  .gap-chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    padding: 3px 8px;
    border-radius: 999px;
    border: 1px solid var(--border-strong);
    background: var(--panel-2);
    color: var(--text);
    cursor: pointer;
    max-width: 100%;
  }
  .gap-chip:hover {
    background: var(--panel-3);
    border-color: var(--border-control);
  }
  .gap-chip span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 220px;
  }
  .disc-workspace {
    display: grid;
    grid-template-columns: minmax(290px, 360px) 1fr;
    gap: 12px;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }
  .disc-list-pane,
  .disc-detail-pane {
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow: hidden;
    padding: 12px;
    gap: 10px;
  }
  .filter-pills {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    flex-shrink: 0;
  }
  .pill {
    font-size: var(--text-xs);
    padding: 4px 10px;
    border-radius: 999px;
    border: 1px solid var(--border-strong);
    background: var(--panel-2);
    color: var(--text-sec);
    font-weight: 500;
    cursor: pointer;
  }
  .pill:hover:not(.active) {
    color: var(--text);
    background: var(--panel-3);
    border-color: var(--border-control);
  }
  .pill.active {
    background: rgba(88, 166, 255, 0.22);
    border-color: rgba(110, 178, 247, 0.72);
    color: #8cc5ff;
    font-weight: 600;
  }
  .search-row {
    display: flex;
    gap: 6px;
    flex-shrink: 0;
  }
  .search-row input {
    flex: 1;
    min-width: 0;
  }
  .insight-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .insight-row {
    text-align: left;
    padding: 9px 10px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--panel-2);
    color: inherit;
    cursor: pointer;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .insight-row:hover {
    border-color: var(--border-control);
    background: var(--panel-hover);
  }
  .insight-row.active {
    border-color: var(--blue);
    background: rgba(110, 178, 247, 0.12);
  }
  .row-top {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .ins-key {
    font-size: var(--text-xs);
    font-weight: 700;
  }
  .row-title {
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .row-meta {
    display: flex;
    justify-content: space-between;
    font-size: var(--text-xs);
  }
  .row-prio {
    font-size: var(--text-xs);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .row-prio.high {
    color: #e2c078;
    font-weight: 600;
  }
  .row-src {
    font-size: var(--text-xs);
    color: var(--text-dim);
    margin-left: auto;
  }
  .disc-detail-pane {
    overflow-y: auto;
    padding: 20px 24px;
    gap: 16px;
  }
  .detail-head {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 10px;
  }
  .detail-head-copy {
    width: 100%;
    min-width: 0;
  }
  .detail-head h3 {
    margin: 8px 0 0;
    font-size: var(--text-lg);
    line-height: 1.45;
    text-wrap: balance;
  }
  .detail-meta-line {
    display: flex;
    gap: 10px;
    flex-wrap: wrap;
    align-items: center;
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .detail-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    flex-shrink: 0;
  }
  .meta-strip {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 24px;
    padding: 12px 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
  }
  .meta-item {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: var(--text-sm);
    color: var(--text);
  }
  .meta-lbl {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .detail-body {
    padding: 0;
    border: none;
    font-size: var(--text-sm);
    line-height: 1.7;
    max-width: 68ch;
  }
  .empty-guide {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 32px 24px;
    max-width: 520px;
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
  .story-trace-box {
    border-top: 1px solid var(--border, #263042);
    padding-top: 12px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .trace-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .trace-head h4 {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-sm);
  }
  .linked-story-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .linked-chip {
    display: inline-flex;
    align-items: center;
    border: 1px solid var(--border, #263042);
    border-radius: 999px;
    overflow: hidden;
  }
  .chip-link,
  .chip-unlink {
    border: none;
    background: transparent;
    color: inherit;
    padding: 4px 8px;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--text-xs);
  }
  .link-existing-row {
    display: flex;
    gap: 8px;
  }
  .link-existing-row :global(.ds-root) {
    flex: 1;
    min-width: 0;
  }
  .disc-header-right {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .pad-msg,
  .small-txt {
    font-size: var(--text-xs);
  }
  @media (max-width: 860px) {
    .disc-workspace {
      grid-template-columns: 1fr;
    }
  }
</style>
