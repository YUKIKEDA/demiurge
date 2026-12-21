<script lang="ts">
  import { onMount } from 'svelte';
  import { apiFetch, type FlowBottleneckReport } from '../../lib/api';
  import { featureLabel } from '../../lib/features';
  import type { NotifyFn } from '../../lib/toast';
  import Icon from '../Icon.svelte';

  interface Props {
    onNotify: NotifyFn;
    onSelectComponent?: (comp: string) => void;
  }

  let { onNotify, onSelectComponent }: Props = $props();

  let flow = $state<FlowBottleneckReport | null>(null);
  let loading = $state(false);

  onMount(() => {
    void reload();
  });

  export async function reload() {
    loading = true;
    try {
      flow = await apiFetch<FlowBottleneckReport>('/api/analytics/flow');
    } catch (e) {
      onNotify('開発フロー分析データの取得に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      loading = false;
    }
  }
</script>

<div class="flow-scroll">
  {#if flow}
    <div class="card" data-testid="flow-bottleneck-section">
      <div class="flow-head">
        <div>
          <h3 class="mt-0 mb-0 section-h3">
            <Icon name="clock" size={15} class="ico-muted" />
            開発フロー・ボトルネック分析
          </h3>
          <p class="muted mt-4 mb-0" style="font-size: var(--text-xs);">
            プロセス段階・機能領域単位のリードタイムと手戻り傾向（個人単位の査定指標は含みません）
          </p>
        </div>
        <div class="flow-badges">
          {#if flow.mock_mode}
            <span class="badge warn">モックデータ</span>
          {/if}
          {#if flow.focus_stage.includes('順調')}
            <span class="badge ok">{flow.focus_stage}</span>
          {:else}
            <span class="badge info">最重点ボトルネック: {flow.focus_stage}</span>
          {/if}
        </div>
      </div>

      <div class="stage-grid mt-12">
        {#each flow.stages as st (st.stage_key)}
          <div class="stage-card stage-{st.status}">
            <div class="stage-top">
              <strong>{st.label}</strong>
              <span
                class="badge {st.status === 'bottleneck' ? 'ng' : st.status === 'warn' ? 'warn' : 'ok'}"
              >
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

      {#if flow.bottlenecks.length === 0}
        <div class="rework-insight mt-12">
          <Icon name="check-circle" size={13} class="ico-ok" />
          <span>現在 3日以上滞留している Issue / PR はありません。</span>
        </div>
      {:else}
        <div class="flow-subcard mt-12">
          <h4 class="mt-0 mb-8">現在のボトルネック Top 3</h4>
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
                <div class="muted" style="font-size: var(--text-xs);">{bn.reason}</div>
              </div>
            {/each}
          </div>
        </div>
      {/if}

      <div class="flow-subcard mt-12">
        <h4 class="mt-0 mb-8">機能領域別ボトルネック &amp; 手戻り分析</h4>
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
              <tr
                class={onSelectComponent ? 'flow-tr' : ''}
                onclick={() => onSelectComponent?.(cm.component)}
              >
                <td><strong>{cm.label}</strong></td>
                <td>{cm.spec_count}</td>
                <td>{cm.avg_lead_hours}h</td>
                <td>{cm.rework_count}回</td>
                <td>{cm.ng_rate_pct}%</td>
                <td>
                  <span
                    class="badge {cm.status === 'bottleneck' ? 'ng' : cm.status === 'warn' ? 'warn' : 'ok'}"
                  >
                    {cm.status === 'bottleneck'
                      ? '要改善'
                      : cm.status === 'warn'
                        ? '注意'
                        : '良好'}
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
  {:else if loading}
    <div class="card muted">フロー分析データを読み込み中です...</div>
  {:else}
    <div class="card muted">フロー分析データがありません。</div>
  {/if}
</div>

<style>
  .flow-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
  }
  .section-h3 {
    display: flex;
    align-items: center;
    gap: 7px;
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
    border: 1px solid var(--border-strong);
    border-radius: var(--r-sm);
    padding: 10px;
  }
  .stage-card.stage-bottleneck {
    border-color: color-mix(in srgb, var(--red) 65%, var(--border));
  }
  .stage-card.stage-warn {
    border-color: color-mix(in srgb, var(--amber) 65%, var(--border));
  }
  .stage-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 6px;
    margin-bottom: 4px;
    font-size: var(--text-sm);
  }
  .stage-metrics {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    margin-top: 8px;
    font-size: var(--text-xs);
  }
  .flow-subcard {
    background: var(--panel-2);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    padding: 12px;
  }
  .bn-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .bn-row {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--r-sm);
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .bn-top {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .bn-title {
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .flow-table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--text-sm);
  }
  .flow-table th,
  .flow-table td {
    padding: 7px 8px;
    text-align: left;
    border-bottom: 1px solid var(--border);
  }
  .flow-tr {
    cursor: pointer;
  }
  .flow-tr:hover {
    background: var(--panel-hover);
  }
  .rework-insight {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px;
    border-radius: var(--r-sm);
    background: rgba(110, 178, 247, 0.1);
    border: 1px solid rgba(110, 178, 247, 0.28);
    font-size: var(--text-xs);
  }
  .mt-4 {
    margin-top: 4px;
  }
  .mt-8 {
    margin-top: 8px;
  }
  .mt-12 {
    margin-top: 12px;
  }
  .mb-8 {
    margin-bottom: 8px;
  }
  @media (max-width: 960px) {
    .stage-grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
