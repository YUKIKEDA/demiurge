<script lang="ts">
  // @relation(SPEC-017)
  import { onMount } from 'svelte';
  import {
    apiFetch,
    type ComponentStat,
    type FlowBottleneckReport,
    type MarketSignal,
    type MarketWatchlist,
    type ParsedDiagnosisReport,
    type StrategyCoverageDiagnostics,
    type WatchlistRunResult,
  } from '../lib/api';
  import type { NotifyFn } from '../lib/toast';
  import { featureLabel } from '../lib/features';
  import { GLOSSARY } from '../lib/glossary';
  import DarkSelect from './DarkSelect.svelte';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    onNotify: NotifyFn;
    onSelectComponent: (comp: string) => void;
    onCreateFromGap?: (suggestedPrompt: string) => void;
  }
  let { onNotify, onSelectComponent, onCreateFromGap }: Props = $props();

  type SubView = 'coverage' | 'discovery';
  let subView = $state<SubView>('coverage');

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

  let selectedReport = $derived(reports.find((r) => r.report.id === selectedReportId) ?? reports[0] ?? null);

  async function loadDiscoveryData() {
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
      if (reps.length > 0 && (!selectedReportId || !reps.some((r) => r.report.id === selectedReportId))) {
        selectedReportId = reps[0].report.id;
      }
    } catch (e) {
      onNotify('市場診断データ取得失敗: ' + (e as Error).message, 'error');
    } finally {
      discoveryLoading = false;
    }
  }

  async function addWatchlist(e: SubmitEvent) {
    e.preventDefault();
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
      await loadDiscoveryData();
    } catch (err) {
      onNotify('ウォッチ追加失敗: ' + (err as Error).message, 'error');
    }
  }

  async function toggleWatchlistEnabled(wl: MarketWatchlist) {
    try {
      await apiFetch<MarketWatchlist>(`/api/discovery/watchlists/${encodeURIComponent(wl.id)}`, {
        method: 'PUT',
        body: JSON.stringify({ ...wl, enabled: !wl.enabled }),
      });
      await loadDiscoveryData();
    } catch (err) {
      onNotify('更新失敗: ' + (err as Error).message, 'error');
    }
  }

  async function runWatchlistNow(id: string) {
    runningWatchlistId = id;
    try {
      const res = await apiFetch<WatchlistRunResult>(`/api/discovery/watchlists/${encodeURIComponent(id)}/run`, {
        method: 'POST',
        body: JSON.stringify({}),
      });
      onNotify(`収集完了: 新規 ${res.inserted_count}件 / 重複スキップ ${res.skipped_duplicates}件`, 'success');
      await loadDiscoveryData();
    } catch (err) {
      onNotify('収集失敗: ' + (err as Error).message, 'error');
    } finally {
      runningWatchlistId = null;
    }
  }

  async function deleteWatchlist(id: string) {
    try {
      await apiFetch(`/api/discovery/watchlists/${encodeURIComponent(id)}`, { method: 'DELETE' });
      await loadDiscoveryData();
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
      await loadDiscoveryData();
    } catch (err) {
      onNotify('記録失敗: ' + (err as Error).message, 'error');
    }
  }

  async function runValueDiagnosis() {
    diagRunning = true;
    try {
      const res = await apiFetch<ParsedDiagnosisReport>('/api/discovery/diagnosis/run', { method: 'POST' });
      onNotify('プロダクト価値診断レポートを生成しました', 'success');
      await loadDiscoveryData();
      selectedReportId = res.report.id;
    } catch (err) {
      onNotify('診断実行エラー: ' + (err as Error).message, 'error');
    } finally {
      diagRunning = false;
    }
  }

  let stats = $state<ComponentStat[]>([]);
  let diagnostics = $state<StrategyCoverageDiagnostics | null>(null);
  let flow = $state<FlowBottleneckReport | null>(null);

  onMount(() => {
    loadStats();
  });

  export async function loadStats() {
    try {
      const [compStats, diag, fData] = await Promise.all([
        apiFetch<ComponentStat[]>('/api/stats/components'),
        apiFetch<StrategyCoverageDiagnostics>('/api/strategy/coverage-diagnostics').catch(() => null),
        apiFetch<FlowBottleneckReport>('/api/analytics/flow').catch(() => null),
      ]);
      stats = compStats;
      diagnostics = diag;
      flow = fData;
    } catch (e) {
      onNotify('統計取得失敗: ' + (e as Error).message, 'error');
    }
  }

  let totals = $derived.by(() => {
    let specs = 0,
      ok = 0,
      warn = 0,
      ng = 0;
    for (const s of stats) {
      specs += s.spec_count;
      ok += s.consistent;
      warn += s.warning;
      ng += s.inconsistent;
    }
    return { specs, ok, warn, ng };
  });

  function tileClass(s: ComponentStat): string {
    if (s.inconsistent > 0) return 'health-ng';
    if (s.warning > 0) return 'health-warn';
    if (s.consistent > 0) return 'health-ok';
    return 'health-none';
  }

  function pct(n: number, total: number): number {
    if (total <= 0) return 0;
    return Math.min(100, Math.max(0, (n / total) * 100));
  }
</script>

<div class="stats-shell">
  <div class="header stats-header">
    <h2>
      <Icon name="bar-chart" size={20} class="ico-muted" />
      {GLOSSARY.navStats.label}
      <HelpTooltip text={GLOSSARY.navStats.help} label="カバレッジ分析の説明" align="left" />
    </h2>
    <div class="subview-actions">
      <div class="mode-segmented" role="tablist" aria-label="表示切替">
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'coverage'}
          class="mode-seg-btn {subView === 'coverage' ? 'active' : ''}"
          onclick={() => (subView = 'coverage')}
        >
          カバレッジ分析
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'discovery'}
          class="mode-seg-btn {subView === 'discovery' ? 'active' : ''}"
          onclick={() => {
            subView = 'discovery';
            void loadDiscoveryData();
          }}
          data-testid="discovery-subtab-btn"
        >
          市場ウォッチ & 価値診断
        </button>
      </div>
      <button class="btn secondary" onclick={() => (subView === 'coverage' ? loadStats() : loadDiscoveryData())}>
        <Icon name="refresh" size={14} />
        更新
      </button>
    </div>
  </div>

  <div class="pane-scroll">
    {#if subView === 'coverage'}
    <div class="kpi-row">
      <div class="kpi-card">
        <div class="kpi-head">
          <span class="muted">仕様数</span>
          <Icon name="file-code" size={15} class="ico-muted" />
        </div>
        <div class="kpi-val">{totals.specs}</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-head">
          <span class="muted">整合済</span>
          <Icon name="check-circle" size={15} class="ico-ok" />
        </div>
        <div class="kpi-val" style="color:var(--green)">{totals.ok}</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-head">
          <span class="muted">要確認</span>
          <Icon name="alert-triangle" size={15} class="ico-warn" />
        </div>
        <div class="kpi-val" style="color:var(--amber)">{totals.warn}</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-head">
          <span class="muted">不整合</span>
          <Icon name="x-circle" size={15} class="ico-ng" />
        </div>
        <div class="kpi-val" style="color:var(--red)">{totals.ng}</div>
      </div>
    </div>

    <div class="card">
      <h3 class="mt-0 section-h3">
        <Icon name="layers" size={15} class="ico-muted" />
        機能領域別カバレッジ &amp; 健全性
      </h3>
      <p class="muted mt-0" style="font-size:12.5px;">
        タイルの幅はアイテム数、バーは整合性検証の比率を表します。クリックで該当する機能領域の仕様一覧へ移動します。
      </p>
      <div class="treemap">
        {#if stats.length === 0}
          <p class="muted">データがありません。</p>
        {:else}
          {#each stats as s (s.component)}
            {@const checkedTotal = s.consistent + s.warning + s.inconsistent}
            <button
              class="tile {tileClass(s)}"
              style="flex-grow:{Math.max(1, s.total_items)};"
              onclick={() => onSelectComponent(s.component === '(未分類)' ? '' : s.component)}
            >
              <div class="tile-top">
                <span class="tile-name">
                  <Icon name="folder" size={14} class="ico-muted" />
                  {featureLabel(s.component)}
                </span>
                <span class="tile-count">{s.total_items}件</span>
              </div>
              <div class="muted" style="font-size:12px;">REQ {s.req_count} · SPEC {s.spec_count}</div>
              <div class="tile-foot">
                <div class="ratio-bar">
                  {#if checkedTotal > 0}
                    <div class="seg-ok" style="width:{pct(s.consistent, checkedTotal)}%"></div>
                    <div class="seg-warn" style="width:{pct(s.warning, checkedTotal)}%"></div>
                    <div class="seg-ng" style="width:{pct(s.inconsistent, checkedTotal)}%"></div>
                  {/if}
                </div>
                <div class="tile-metrics">
                  <span class="ico-ok"><Icon name="check-circle" size={12} /> {s.consistent}</span>
                  <span class="ico-warn"><Icon name="alert-triangle" size={12} /> {s.warning}</span>
                  <span class="ico-ng"><Icon name="x-circle" size={12} /> {s.inconsistent}</span>
                </div>
              </div>
            </button>
          {/each}
        {/if}
      </div>
    </div>

    {#if diagnostics}
      <div class="card" style="margin-top:14px;" data-testid="strategy-coverage-diagnostics">
        <div class="diag-head">
          <h3 class="mt-0 section-h3">
            <Icon name="target" size={15} class="ico-ok" />
            戦略カバレッジ・ギャップ診断
            <HelpTooltip
              text="戦略テーマ／ユーザーストーリーから仕様・マイルストーンまでの接続漏れと、戦略未紐づけの野良マイルストーンを自動検出します。"
              label="戦略カバレッジ診断の説明"
              align="left"
            />
          </h3>
          <div class="diag-pills">
            <span class="badge neutral">対象戦略: {diagnostics.summary.total_strategies}件</span>
            <span class="badge {diagnostics.summary.unstarted_strategies > 0 ? 'warn' : 'ok'}">
              未着手ギャップ: {diagnostics.summary.unstarted_strategies}件
            </span>
            <span class="badge {diagnostics.summary.unlinked_milestones_count > 0 ? 'warn' : 'ok'}">
              戦略未紐づけマイルストーン: {diagnostics.summary.unlinked_milestones_count}件
            </span>
            <span class="badge neutral">スコープ外記録: {diagnostics.summary.deferred_items_count}件</span>
          </div>
        </div>

        <div class="diag-grid">
          <div class="diag-box">
            <div class="diag-box-title">戦略未紐づけのマイルストーン</div>
            {#if !diagnostics.github_configured}
              <p class="muted small-p">GitHub 連携またはモックモードを有効にするとマイルストーンとの整合性を診断できます。</p>
            {:else if diagnostics.unlinked_milestones.length === 0}
              <p class="muted small-p">すべてのマイルストーンが戦略に紐づいています。</p>
            {:else}
              <ul class="diag-list">
                {#each diagnostics.unlinked_milestones as m (m.number)}
                  <li>
                    <span class="badge warn">#{m.number}</span>
                    <strong>{m.title}</strong>
                    <span class="muted">({m.planning_mode === 'time_boxed' ? '計画線先行' : '機能先行'})</span>
                  </li>
                {/each}
              </ul>
            {/if}
          </div>

          <div class="diag-box">
            <div class="diag-box-title">仕様・マイルストーン未着手の戦略領域</div>
            {#if diagnostics.unstarted_strategies.length === 0}
              <p class="muted small-p">未着手の戦略ギャップはありません。</p>
            {:else}
              <ul class="diag-list">
                {#each diagnostics.unstarted_strategies as st (st.key)}
                  <li>
                    <span class="badge neutral mono">{st.key}</span>
                    <strong>{st.title}</strong>
                    {#if st.missing_specs}
                      <span class="badge warn">仕様未定義</span>
                    {/if}
                    {#if st.missing_milestones}
                      <span class="badge warn">マイルストーン未紐づけ</span>
                    {/if}
                  </li>
                {/each}
              </ul>
            {/if}
          </div>
        </div>
      </div>
    {/if}

    {#if flow}
      <div class="card flow-section" data-testid="flow-bottleneck-section">
        <div class="flow-head">
          <div>
            <h3 class="mt-0 mb-0 section-h3">
              <Icon name="clock" size={15} class="ico-blue" />
              開発フロー・ボトルネック分析
            </h3>
            <p class="muted mt-4 mb-0" style="font-size:12px;">
              プロセス段階・機能領域単位のリードタイムと手戻り傾向（個人単位の査定指標は含みません）
            </p>
          </div>
          <div class="flow-badges">
            {#if flow.mock_mode}
              <span class="badge warn">モックデータ</span>
            {/if}
            <span class="badge info">最重点ボトルネック: {flow.focus_stage}</span>
          </div>
        </div>

        <div class="stage-grid mt-12">
          {#each flow.stages as st (st.stage_key)}
            <div class="stage-card stage-{st.status}">
              <div class="stage-top">
                <strong>{st.label}</strong>
                <span class="badge {st.status === 'bottleneck' ? 'ng' : st.status === 'warn' ? 'warn' : 'ok'}">
                  {st.status === 'bottleneck' ? '滞留' : st.status === 'warn' ? '注意' : '順調'}
                </span>
              </div>
              <div class="muted" style="font-size:var(--text-xs);">{st.description}</div>
              <div class="stage-metrics">
                <span>中央値 <strong>{st.median_hours}h</strong></span>
                <span class="muted">P75: {st.p75_hours}h (n={st.sample_count})</span>
              </div>
            </div>
          {/each}
        </div>

        <div class="flow-two-col mt-12">
          <div class="flow-subcard">
            <h4 class="mt-0 mb-8">現在のボトルネック Top 3</h4>
            {#if flow.bottlenecks.length === 0}
              <p class="muted mb-0">3日以上滞留している Issue / PR はありません。</p>
            {:else}
              <div class="bn-list">
                {#each flow.bottlenecks as bn (bn.ref)}
                  <div class="bn-row">
                    <div class="bn-top">
                      <span class="badge {bn.kind === 'pr' ? 'warn' : 'info'}">{bn.ref}</span>
                      <span class="badge ng">滞留 {bn.stalled_days}日</span>
                      <span class="badge neutral">{featureLabel(bn.component)}</span>
                      <span class="badge neutral">{bn.stage}</span>
                    </div>
                    <div class="bn-title">
                      {#if bn.html_url}
                        <a href={bn.html_url} target="_blank" rel="noopener noreferrer">{bn.title}</a>
                      {:else}
                        {bn.title}
                      {/if}
                    </div>
                    <div class="muted" style="font-size:12px;">{bn.reason}</div>
                  </div>
                {/each}
              </div>
            {/if}
          </div>

          <div class="flow-subcard">
            <h4 class="mt-0 mb-8">機能領域別ボトルネック & 手戻り分析</h4>
            <table class="flow-table">
              <thead>
                <tr>
                  <th>機能領域</th>
                  <th>仕様数</th>
                  <th>平均リード</th>
                  <th>手戻り</th>
                  <th>検証NG率</th>
                  <th>状態</th>
                </tr>
              </thead>
              <tbody>
                {#each flow.by_component as cm (cm.component)}
                  <tr class="flow-tr" onclick={() => onSelectComponent(cm.component)}>
                    <td><strong>{cm.label}</strong></td>
                    <td>{cm.spec_count}</td>
                    <td>{cm.avg_lead_hours}h</td>
                    <td>{cm.rework_count}回</td>
                    <td>{cm.ng_rate_pct}%</td>
                    <td>
                      <span class="badge {cm.status === 'bottleneck' ? 'ng' : cm.status === 'warn' ? 'warn' : 'ok'}">
                        {cm.status === 'bottleneck' ? '要改善' : cm.status === 'warn' ? '注意' : '良好'}
                      </span>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
            <div class="rework-insight mt-8">
              <Icon name="info" size={13} class="ico-blue" />
              <span>{flow.quality_rework_summary}</span>
            </div>
          </div>
        </div>
      </div>
    {/if}
    {:else}
      <div class="discovery-grid" data-testid="discovery-panel">
        <div class="discovery-col">
          <div class="card">
            <h3 class="mt-0 mb-8 section-h3">
              <Icon name="globe" size={15} class="ico-blue" />
              市場・競合ウォッチリスト（定期実行デフォルト OFF）
            </h3>
            <form class="wl-form" onsubmit={addWatchlist}>
              <input type="text" bind:value={wlName} placeholder="対象名（例: EARS競合ツール）" aria-label="対象名" />
              <div class="wl-row">
                <DarkSelect
                  size="sm"
                  fullWidth={false}
                  bind:value={wlKind}
                  ariaLabel="監視種別"
                  options={[
                    { value: 'competitor_repo', label: '競合リポジトリ' },
                    { value: 'product', label: '製品' },
                    { value: 'keyword', label: '技術キーワード' },
                  ]}
                />
                <input type="text" bind:value={wlTarget} placeholder="owner/repo やキーワード" aria-label="ターゲット" />
                <input type="number" min="1" bind:value={wlInterval} style="width:80px;" aria-label="実行間隔(時間)" />
                <button type="submit" class="btn small">追加</button>
              </div>
            </form>
            {#if discoveryLoading && watchlists.length === 0}
              <p class="muted mt-8">読み込み中...</p>
            {:else if watchlists.length === 0}
              <p class="muted mt-8">ウォッチ対象はまだありません。</p>
            {:else}
              <div class="wl-list mt-8">
                {#each watchlists as wl (wl.id)}
                  <div class="wl-item">
                    <div class="wl-item-info">
                      <strong>{wl.name}</strong>
                      <code>{wl.target}</code>
                      <span class="badge {wl.enabled ? 'ok' : 'neutral'}">{wl.enabled ? `定期ON (${wl.interval_hours}h)` : '定期OFF'}</span>
                    </div>
                    <div class="wl-item-btns">
                      <button type="button" class="btn ghost small" onclick={() => toggleWatchlistEnabled(wl)}>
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
                      <button type="button" class="btn ghost small" onclick={() => deleteWatchlist(wl.id)} aria-label="削除">
                        <Icon name="trash" size={13} />
                      </button>
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </div>

          <div class="card mt-12">
            <h3 class="mt-0 mb-8 section-h3">
              <Icon name="users" size={15} class="ico-warn" />
              生の現場の声（一次情報）＆収集シグナル
            </h3>
            <form class="wl-form" onsubmit={addCustomerVoice}>
              <input type="text" bind:value={voiceTitle} placeholder="現場の声タイトル（例: 監査レポート出力要望）" aria-label="現場の声タイトル" />
              <div class="wl-row">
                <input type="text" bind:value={voiceSummary} placeholder="詳細メモ・背景" aria-label="詳細メモ" style="flex:1;" />
                <button type="submit" class="btn small">記録</button>
              </div>
            </form>
            <div class="signal-list mt-8">
              {#each signals as sig (sig.id)}
                <div class="signal-item">
                  <div class="signal-head">
                    <span class="badge {sig.source_kind === 'customer_voice' ? 'warn' : 'info'}">
                      {sig.source_kind === 'customer_voice' ? '現場の声 (高重み)' : '市場シグナル'}
                    </span>
                    <strong>{sig.title}</strong>
                    <span class="muted" style="font-size:var(--text-xs);">{sig.captured_at.slice(0, 10)}</span>
                  </div>
                  {#if sig.summary}
                    <div class="muted" style="font-size:12px;margin-top:4px;">{sig.summary}</div>
                  {/if}
                  {#if sig.source_url}
                    <div style="margin-top:4px;font-size:12px;">
                      <a href={sig.source_url} target="_blank" rel="noopener noreferrer">{sig.source_url}</a>
                    </div>
                  {/if}
                </div>
              {/each}
            </div>
          </div>
        </div>

        <div class="discovery-col">
          <div class="card">
            <div class="diag-head">
              <h3 class="mt-0 mb-0 section-h3">
                <Icon name="compass" size={15} class="ico-ok" />
                プロダクト価値診断レポート
              </h3>
              <div class="diag-actions">
                {#if reports.length > 0}
                  <DarkSelect
                    size="sm"
                    fullWidth={false}
                    ariaLabel="診断履歴選択"
                    bind:value={selectedReportId}
                    options={reports.map((rep) => ({
                      value: rep.report.id,
                      label: `${rep.report.created_at.slice(0, 16)} (${rep.report.trigger_mode})`,
                    }))}
                  />
                {/if}
                <button
                  type="button"
                  class="btn"
                  disabled={diagRunning}
                  onclick={runValueDiagnosis}
                  data-testid="run-diagnosis-btn"
                >
                  <Icon name={diagRunning ? 'loader' : 'sparkles'} size={14} class={diagRunning ? 'spin' : ''} />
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

              <h4 class="diag-subh">未充足ギャップ（ドラフト生成へ連携）</h4>
              <div class="gap-list">
                {#each selectedReport.gaps as g (g.id || g.title)}
                  <div class="gap-card">
                    <div class="gap-head">
                      <span class="badge {g.severity === 'high' ? 'ng' : g.severity === 'medium' ? 'warn' : 'neutral'}">{g.severity}</span>
                      <strong>{g.title}</strong>
                      {#if onCreateFromGap}
                        <button
                          type="button"
                          class="btn small"
                          style="margin-left:auto;"
                          onclick={() => onCreateFromGap?.(g.suggested_prompt || `${g.title}: ${g.description}`)}
                          data-testid="gap-to-draft-btn"
                        >
                          ドラフト生成へ送る
                          <Icon name="arrow-right" size={13} />
                        </button>
                      {/if}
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
                <h4 class="diag-subh">非目標（non_goals）境界チェック</h4>
                <ul class="diag-ul">
                  {#each selectedReport.non_goal_boundaries as b, idx (idx)}
                    <li>{b}</li>
                  {/each}
                </ul>
              {/if}
            {:else}
              <p class="muted mt-8 mb-0">「価値診断を実行」をクリックすると、市場シグナル・現場の声・現行仕様を突き合わせた診断レポートを生成します。</p>
            {/if}
          </div>
        </div>
      </div>
    {/if}
  </div>
</div>

<style>
  .stats-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    min-width: 0;
    width: 100%;
    overflow: hidden;
  }
  .stats-header {
    margin-bottom: 10px;
    padding-bottom: 8px;
    flex-shrink: 0;
  }
  .pane-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
  }
  .kpi-row {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
    margin-bottom: 14px;
  }
  @media (max-width: 960px) {
    .kpi-row {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  .kpi-card {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    padding: 12px 16px;
    min-width: 0;
  }
  .kpi-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 12px;
    font-weight: 500;
  }
  .kpi-val {
    font-size: 24px;
    font-weight: 600;
    margin-top: 6px;
    font-variant-numeric: tabular-nums;
  }
  .section-h3 {
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .treemap {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    min-height: 200px;
  }
  .tile {
    text-align: left;
    color: var(--text);
    background: var(--bg);
    border-radius: var(--r-md);
    padding: 16px;
    cursor: pointer;
    min-width: 180px;
    min-height: 120px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 8px;
    border: 1px solid var(--border);
    transition:
      border-color 140ms var(--ease-out),
      background-color 140ms var(--ease-out);
  }
  .tile:hover {
    background: var(--panel-2);
    border-color: var(--border-strong);
  }
  .tile-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .tile-name {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 700;
    font-size: 13.5px;
  }
  .tile-count {
    font-family: var(--sans);
    font-size: var(--text-xs);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .tile-foot {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .ratio-bar {
    display: flex;
    height: 5px;
    width: 100%;
    background: rgba(139, 148, 158, 0.16);
    border-radius: 999px;
    overflow: hidden;
  }
  .seg-ok {
    background: var(--green);
  }
  .seg-warn {
    background: var(--amber);
  }
  .seg-ng {
    background: var(--red);
  }
  .tile-metrics {
    display: flex;
    gap: 10px;
    font-family: var(--sans);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .tile-metrics span {
    display: inline-flex;
    align-items: center;
    gap: 3px;
  }
  .health-ok {
    border-left: 3px solid var(--green);
  }
  .health-warn {
    border-left: 3px solid var(--amber);
  }
  .health-ng {
    border-left: 3px solid var(--red);
  }
  .health-none {
    border-left: 3px solid var(--border-strong);
  }
  @media (max-width: 860px) {
    .stats-shell {
      overflow: visible;
      flex: none;
    }
    .pane-scroll {
      overflow: visible;
      flex: none;
    }
  }
  .subview-actions { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .mode-segmented { display: inline-flex; background: var(--panel); border: 1px solid var(--border); border-radius: 6px; padding: 2px; gap: 2px; }
  .mode-seg-btn { border: none; background: transparent; color: var(--muted); padding: 4px 10px; border-radius: 4px; font-size: 12px; cursor: pointer; }
  .mode-seg-btn.active { background: var(--accent); color: #0b0d12; font-weight: 600; }
  .discovery-grid { display: grid; grid-template-columns: 1fr 1.15fr; gap: 14px; align-items: start; }
  .discovery-col { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
  .wl-form { display: flex; flex-direction: column; gap: 6px; }
  .wl-row { display: flex; gap: 6px; flex-wrap: wrap; align-items: center; }
  .wl-list, .signal-list, .gap-list { display: flex; flex-direction: column; gap: 8px; }
  .wl-item, .signal-item, .gap-card { background: var(--bg); border: 1px solid var(--border); border-radius: 6px; padding: 8px 10px; }
  .wl-item { display: flex; justify-content: space-between; gap: 8px; flex-wrap: wrap; align-items: center; }
  .wl-item-info, .wl-item-btns, .signal-head, .diag-meta, .gap-head, .diag-actions { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; }
  .diag-head { display: flex; justify-content: space-between; gap: 8px; align-items: center; flex-wrap: wrap; }
  .diag-subh { margin: 12px 0 6px; font-size: 13px; }
  .diag-ul { margin: 0; padding-left: 18px; font-size: 13px; }
  .mt-4 { margin-top: 4px; }
  .mt-8 { margin-top: 8px; }
  .mt-12 { margin-top: 12px; }
  .mb-8 { margin-bottom: 8px; }
  @media (max-width: 960px) { .discovery-grid { grid-template-columns: 1fr; } }

  .diag-pills {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .diag-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
    gap: 12px;
  }
  .diag-box {
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 10px 12px;
    background: rgba(255, 255, 255, 0.02);
  }
  .diag-box-title {
    font-size: 12.5px;
    font-weight: 700;
    margin-bottom: 6px;
  }
  .small-p {
    margin: 0;
    font-size: 12px;
  }
  .diag-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12px;
  }
  .diag-list li {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }

  .flow-section {
    margin-top: 14px;
  }
  .flow-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
    flex-wrap: wrap;
  }
  .flow-badges {
    display: flex;
    gap: 6px;
    align-items: center;
    flex-wrap: wrap;
  }
  .stage-grid {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 10px;
  }
  .stage-card {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px;
  }
  .stage-card.stage-bottleneck {
    border-color: color-mix(in srgb, var(--red) 60%, var(--border));
  }
  .stage-card.stage-warn {
    border-color: color-mix(in srgb, var(--amber) 60%, var(--border));
  }
  .stage-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 6px;
    margin-bottom: 4px;
    font-size: 13px;
  }
  .stage-metrics {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    margin-top: 8px;
    font-size: 12px;
  }
  .flow-two-col {
    display: grid;
    grid-template-columns: 1fr 1.25fr;
    gap: 12px;
    align-items: start;
  }
  .flow-subcard {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px 12px;
  }
  .bn-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .bn-row {
    border-bottom: 1px solid var(--border);
    padding-bottom: 8px;
  }
  .bn-row:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }
  .bn-top {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    align-items: center;
  }
  .bn-title {
    margin-top: 4px;
    font-size: 13px;
    font-weight: 500;
  }
  .flow-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12px;
  }
  .flow-table th,
  .flow-table td {
    text-align: left;
    padding: 6px 4px;
    border-bottom: 1px solid var(--border);
  }
  .flow-tr {
    cursor: pointer;
  }
  .flow-tr:hover {
    background: color-mix(in srgb, var(--accent) 8%, transparent);
  }
  .rework-insight {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    font-size: 12px;
    color: var(--muted);
  }
  @media (max-width: 960px) {
    .stage-grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .flow-two-col {
      grid-template-columns: 1fr;
    }
  }
</style>
