<script lang="ts">
  import type { ItemImpactResponse } from '../lib/api';
  import { featureLabel, statusJa } from '../lib/features';
  import { GLOSSARY, linkTypeJa, testExecStatusJa } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    impact: ItemImpactResponse | null;
    loading?: boolean;
    onClose: () => void;
    onRefresh: () => void;
    onSelectKey: (key: string) => void;
  }

  let { impact, loading = false, onClose, onRefresh, onSelectKey }: Props = $props();

  function statusBadge(st?: string): string {
    switch (st) {
      case 'pass':
        return 'ok';
      case 'fail':
        return 'danger';
      case 'skip':
        return 'warn';
      default:
        return 'neutral';
    }
  }


</script>

<section class="impact-panel" data-testid="impact-analysis-panel" aria-label="影響範囲分析">
  <div class="impact-head">
    <div class="impact-title">
      <Icon name="network" size={15} class="ico-muted" />
      <h4 class="mt-0 mb-0">
        {GLOSSARY.impactAnalysis.label}
        {#if impact}
          <span class="muted">— {impact.root.key}</span>
        {/if}
      </h4>
      <HelpTooltip text={GLOSSARY.impactAnalysis.help} label="影響範囲分析の説明" align="left" />
    </div>
    <div class="impact-head-actions">
      <button type="button" class="btn ghost small" onclick={onRefresh} disabled={loading}>
        <Icon name="refresh" size={12} />
        再計算
      </button>
      <button type="button" class="btn ghost small" onclick={onClose} data-testid="close-impact-btn">
        <Icon name="x" size={13} />
        閉じる
      </button>
    </div>
  </div>

  {#if loading && !impact}
    <div class="impact-empty muted">下流仕様・実装コード・テスト・関連 Issue/PR を集計中...</div>
  {:else if impact}
    <div class="impact-kpi-row" data-testid="impact-kpi-row">
      <div class="impact-kpi">
        <span class="kpi-val">{impact.summary.affected_items}</span>
        <span class="kpi-lbl">下流アイテム</span>
      </div>
      <div class="impact-kpi">
        <span class="kpi-val">{impact.summary.impl_files}</span>
        <span class="kpi-lbl">実装コード</span>
      </div>
      <div class="impact-kpi">
        <span class="kpi-val">{impact.summary.test_functions}</span>
        <span class="kpi-lbl">関連テスト</span>
      </div>
      <div class="impact-kpi">
        <span class="kpi-val">{impact.summary.open_issues}</span>
        <span class="kpi-lbl">未完了 Issue</span>
      </div>
      <div class="impact-kpi">
        <span class="kpi-val">{impact.summary.open_prs}</span>
        <span class="kpi-lbl">オープン PR</span>
      </div>
    </div>

    <div class="impact-sections">
      <div class="impact-block" data-testid="impact-downstream-section">
        <div class="impact-block-head">
          <strong>下流アイテム ({impact.downstream_items.length})</strong>
        </div>
        {#if impact.downstream_items.length === 0}
          <div class="impact-none muted">下流に派生するアイテムはありません。</div>
        {:else}
          <div class="impact-list">
            {#each impact.downstream_items as node (node.item.key)}
              <button
                type="button"
                class="impact-item-btn"
                onclick={() => onSelectKey(node.item.key)}
                data-testid={`impact-item-${node.item.key}`}
              >
                <span class="impact-key">{node.item.key}</span>
                <span class="badge neutral">{linkTypeJa(node.via_link_type)}</span>
                <span class="impact-item-title">{node.item.title}</span>
                <span class="muted impact-item-meta">
                  {featureLabel(node.item.component)} / {statusJa(node.item.status)}
                </span>
              </button>
            {/each}
          </div>
        {/if}
      </div>

      <div class="impact-block" data-testid="impact-code-section">
        <div class="impact-block-head">
          <strong>実装・テスト証跡 (実装 {impact.implementations.length} / テスト {impact.tests.length})</strong>
        </div>
        {#if impact.implementations.length === 0 && impact.tests.length === 0}
          <div class="impact-none muted">紐づく実装・テストのコード証跡はまだ検出されていません。</div>
        {:else}
          <div class="impact-list">
            {#each impact.implementations as ev (`impl-${ev.spec_key}-${ev.file}-${ev.line}`)}
              <div class="impact-code-row">
                <span class="badge neutral">実装</span>
                <span class="impact-key">{ev.spec_key}</span>
                <code class="impact-path">{ev.file}:{ev.line}</code>
                <span class="muted impact-sym">{ev.symbol}</span>
              </div>
            {/each}
            {#each impact.tests as ev (`test-${ev.spec_key}-${ev.file}-${ev.line}`)}
              <div class="impact-code-row">
                <span class="badge {statusBadge(ev.status)}">テスト: {testExecStatusJa(ev.status)}</span>
                <span class="impact-key">{ev.spec_key}</span>
                <code class="impact-path">{ev.file}:{ev.line}</code>
                <span class="muted impact-sym">{ev.symbol}</span>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div class="impact-block" data-testid="impact-github-section">
        <div class="impact-block-head">
          <strong>関連 GitHub Issue ({impact.issues.length}) / PR ({impact.pull_requests.length})</strong>
        </div>
        {#if impact.issues.length === 0 && impact.pull_requests.length === 0}
          <div class="impact-none muted">
            {impact.github_configured
              ? '関連する GitHub Issue / PR は見つかりませんでした。'
              : 'GitHub 連携が未設定のため Issue 参照をスキップしました（設定モーダルから連携可能）。'}
          </div>
        {:else}
          <div class="impact-list">
            {#each impact.issues as iss (iss.number)}
              <a
                href={iss.html_url}
                target="_blank"
                rel="noopener noreferrer"
                class="impact-link-row"
                data-testid={`impact-issue-${iss.number}`}
              >
                <span class="badge {iss.state === 'open' ? 'warn' : 'neutral'}">Issue #{iss.number}</span>
                <span class="impact-item-title">{iss.title}</span>
                <span class="muted impact-keys">{iss.linked_keys.join(', ')}</span>
                <Icon name="external-link" size={12} class="ico-muted" />
              </a>
            {/each}
            {#each impact.pull_requests as pr (pr.id)}
              <a
                href={pr.html_url}
                target="_blank"
                rel="noopener noreferrer"
                class="impact-link-row"
                data-testid={`impact-pr-${pr.pr_number}`}
              >
                <span class="badge {pr.state === 'open' ? 'ok' : 'neutral'}">PR #{pr.pr_number}</span>
                <span class="impact-item-title">{pr.title}</span>
                <span class="muted impact-keys">{pr.linked_keys.join(', ')}</span>
                <Icon name="external-link" size={12} class="ico-muted" />
              </a>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {/if}
</section>

<style>
  .impact-panel {
    margin: 12px 0;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface-2, var(--bg));
  }
  .impact-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 10px;
  }
  .impact-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .impact-head-actions {
    display: inline-flex;
    gap: 6px;
  }
  .impact-empty,
  .impact-none {
    padding: 10px 6px;
    font-size: var(--text-xs);
  }
  .impact-kpi-row {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 8px;
    margin-bottom: 10px;
  }
  @media (max-width: 720px) {
    .impact-kpi-row {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  .impact-kpi {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 8px 6px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
  }
  .kpi-val {
    font-size: var(--text-lg);
    font-weight: 700;
    font-family: var(--sans);
    font-variant-numeric: tabular-nums;
  }
  .kpi-lbl {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .impact-sections {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .impact-block {
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
    padding: 8px 10px;
  }
  .impact-block-head {
    font-size: var(--text-xs);
    margin-bottom: 6px;
  }
  .impact-list {
    display: flex;
    flex-direction: column;
    gap: 4px;
    max-height: 180px;
    overflow-y: auto;
  }
  .impact-item-btn,
  .impact-link-row,
  .impact-code-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 8px;
    border-radius: 5px;
    font-size: var(--text-xs);
    background: var(--bg);
    border: 1px solid transparent;
    color: inherit;
    text-decoration: none;
    text-align: left;
  }
  .impact-item-btn {
    cursor: pointer;
    width: 100%;
  }
  .impact-item-btn:hover,
  .impact-link-row:hover {
    border-color: var(--accent);
  }
  .impact-key {
    font-family: var(--mono);
    font-weight: 700;
    white-space: nowrap;
  }
  .impact-item-title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .impact-item-meta,
  .impact-keys,
  .impact-sym {
    font-size: var(--text-xs);
    white-space: nowrap;
  }
  .impact-path {
    font-family: var(--mono);
    font-size: var(--text-xs);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
