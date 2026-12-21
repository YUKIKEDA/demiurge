<script lang="ts">
  import { onMount } from 'svelte';
  import {
    apiFetch,
    type AssuranceReport,
    type Item,
    type ProductCharter,
    type ProductCharterDiff,
    type StrategyCoverageDiagnostics,
    type StrategySyncDiffResponse,
    type StrategyTheme,
    type StrategyThemesResponse,
  } from '../../lib/api';
  import { GLOSSARY, syncStateJa } from '../../lib/glossary';
  import type { NotifyFn } from '../../lib/toast';
  import DarkSelect from '../DarkSelect.svelte';
  import HelpTooltip from '../HelpTooltip.svelte';
  import Icon from '../Icon.svelte';
  import GitOpsSyncModal from '../ui/GitOpsSyncModal.svelte';
  import Modal from '../ui/Modal.svelte';

  interface Props {
    canManage?: boolean;
    onRequestAdminLogin?: () => void;
    onNotify: NotifyFn;
    onOpenSpec: (key: string) => void;
    onCharterUpdated?: (product: ProductCharter) => void;
  }

  let {
    canManage = false,
    onRequestAdminLogin,
    onNotify,
    onOpenSpec,
    onCharterUpdated,
  }: Props = $props();

  const STRAT_JA: Record<string, string> = {
    active: '進行中',
    achieved: '達成',
    paused: '保留',
    archived: 'アーカイブ',
  };
  const splitLead = (text: string): { head: string; body: string } => {
    const idx = text.indexOf(': ');
    if (idx > 0 && idx <= 44) {
      return { head: text.slice(0, idx), body: text.slice(idx + 2) };
    }
    return { head: '', body: text };
  };

  let product = $state<ProductCharter | null>(null);
  let strategyThemes = $state<StrategyTheme[]>([]);
  let unlinkedStories = $state<Item[]>([]);
  let allStories = $state<Item[]>([]);
  let diagnostics = $state<StrategyCoverageDiagnostics | null>(null);
  let strategyStatusFilter = $state<'all' | 'active' | 'achieved' | 'paused'>('all');
  let loadingStrategy = $state(false);
  let linkStoryChoice = $state<Record<string, string>>({});

  let charterDetailsOpen = $state(false);
  let charterModalOpen = $state(false);
  let charterDraft = $state<ProductCharter | null>(null);
  let charterDiff = $state<ProductCharterDiff | null>(null);
  let savingCharter = $state(false);
  let diffingCharter = $state(false);
  let showCharterDiff = $state(false);

  let themeModalOpen = $state(false);
  let editingThemeKey = $state<string | null>(null);
  let savingTheme = $state(false);
  let themeForm = $state({
    title: '',
    objective: '',
    target_persona: '',
    kpi_name: '',
    kpi_target: '',
    kpi_current: '',
    kpi_unit: '%',
    priority_score: 80,
    timeframe: '2026-Q4',
    status: 'active' as 'active' | 'achieved' | 'paused' | 'archived',
    linked_stories: [] as string[],
  });

  let syncModalOpen = $state(false);
  let syncDiff = $state<StrategySyncDiffResponse | null>(null);
  let syncingGitOps = $state(false);

  onMount(() => {
    void loadAll(false);
  });

  async function loadAll(silent = false) {
    if (!silent) loadingStrategy = true;
    try {
      const [rep, data, diag] = await Promise.all([
        apiFetch<AssuranceReport>('/api/assurance').catch(() => null),
        apiFetch<StrategyThemesResponse>(
          `/api/strategy/themes?status=${encodeURIComponent(strategyStatusFilter)}`,
        ),
        apiFetch<StrategyCoverageDiagnostics>('/api/strategy/coverage-diagnostics').catch(() => null),
      ]);
      if (rep) product = rep.product;
      strategyThemes = data.themes || [];
      unlinkedStories = data.unlinked_stories || [];
      allStories = data.all_stories || [];
      diagnostics = diag;
    } catch (e) {
      if (!silent) onNotify('方針・戦略 KPI データの取得に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      if (!silent) loadingStrategy = false;
    }
  }

  async function loadStrategy(silent = false) {
    if (!silent) loadingStrategy = true;
    try {
      const [data, diag] = await Promise.all([
        apiFetch<StrategyThemesResponse>(
          `/api/strategy/themes?status=${encodeURIComponent(strategyStatusFilter)}`,
        ),
        apiFetch<StrategyCoverageDiagnostics>('/api/strategy/coverage-diagnostics').catch(() => null),
      ]);
      strategyThemes = data.themes || [];
      unlinkedStories = data.unlinked_stories || [];
      allStories = data.all_stories || [];
      if (diag) diagnostics = diag;
    } catch (e) {
      if (!silent) onNotify('戦略テーマ取得失敗: ' + (e as Error).message, 'error');
    } finally {
      if (!silent) loadingStrategy = false;
    }
  }

  function openCharterModal() {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    if (!product) return;
    charterDraft = {
      ...product,
      personas: (product.personas || []).map((x) => ({ ...x })),
      principles: [...(product.principles || [])],
      non_goals: [...(product.non_goals || [])],
    };
    charterDiff = null;
    showCharterDiff = false;
    charterModalOpen = true;
    void previewCharterDiff();
  }

  async function previewCharterDiff() {
    if (!charterDraft) return;
    diffingCharter = true;
    try {
      charterDiff = await apiFetch<ProductCharterDiff>('/api/strategy/product/diff', {
        method: 'POST',
        body: JSON.stringify(charterDraft),
      });
    } catch (e) {
      onNotify('差分取得エラー: ' + (e as Error).message, 'error');
    } finally {
      diffingCharter = false;
    }
  }

  async function saveCharter() {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    if (!charterDraft) return;
    savingCharter = true;
    try {
      const res = await apiFetch<{ product: ProductCharter; diff: ProductCharterDiff }>(
        '/api/strategy/product',
        {
          method: 'PUT',
          body: JSON.stringify(charterDraft),
        },
      );
      product = res.product;
      charterDiff = res.diff;
      onCharterUpdated?.(res.product);
      onNotify('specs/product.md を保存しました。GitOps 差分確認・PR 作成へ進めます。', 'success');
    } catch (e) {
      onNotify('プロダクト方針の保存失敗: ' + (e as Error).message, 'error');
    } finally {
      savingCharter = false;
    }
  }

  async function copyPrCommands() {
    const cmd = [
      'git checkout -b docs/update-product-strategy',
      'git add specs/product.md specs/strategy/',
      'git commit -m "docs(strategy): update product charter and strategic themes"',
      'git push -u origin docs/update-product-strategy',
      'gh pr create --fill',
    ].join('\n');
    try {
      await navigator.clipboard.writeText(cmd);
      onNotify('PR 作成用 Git コマンドをクリップボードにコピーしました', 'success');
    } catch {
      onNotify('クリップボードへのコピーに失敗しました', 'error');
    }
  }

  function openNewThemeModal() {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    editingThemeKey = null;
    themeForm = {
      title: '',
      objective: '',
      target_persona: product?.personas[0]?.role || '',
      kpi_name: '',
      kpi_target: '',
      kpi_current: '',
      kpi_unit: '%',
      priority_score: 80,
      timeframe: '2026-Q4',
      status: 'active',
      linked_stories: [],
    };
    themeModalOpen = true;
  }

  function openEditThemeModal(th: StrategyTheme) {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    editingThemeKey = th.key;
    themeForm = {
      title: th.title,
      objective: th.objective,
      target_persona: th.target_persona,
      kpi_name: th.kpi_name,
      kpi_target: th.kpi_target,
      kpi_current: th.kpi_current,
      kpi_unit: th.kpi_unit || '%',
      priority_score: th.priority_score,
      timeframe: th.timeframe,
      status: th.status,
      linked_stories: [...(th.linked_stories || [])],
    };
    themeModalOpen = true;
  }

  async function saveTheme() {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    savingTheme = true;
    try {
      if (editingThemeKey) {
        await apiFetch(`/api/strategy/themes/${encodeURIComponent(editingThemeKey)}`, {
          method: 'PATCH',
          body: JSON.stringify(themeForm),
        });
        onNotify(`${editingThemeKey} を更新しました`, 'success');
      } else {
        const created = await apiFetch<StrategyTheme>('/api/strategy/themes', {
          method: 'POST',
          body: JSON.stringify(themeForm),
        });
        onNotify(`${created.key} を作成しました`, 'success');
      }
      themeModalOpen = false;
      await loadStrategy(true);
    } catch (e) {
      onNotify('戦略テーマ保存失敗: ' + (e as Error).message, 'error');
    } finally {
      savingTheme = false;
    }
  }

  async function deleteTheme(key: string) {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    try {
      await apiFetch(`/api/strategy/themes/${encodeURIComponent(key)}`, { method: 'DELETE' });
      onNotify(`${key} を削除しました`, 'info');
      await loadStrategy(true);
    } catch (e) {
      onNotify('戦略テーマ削除失敗: ' + (e as Error).message, 'error');
    }
  }

  async function linkStoryToTheme(themeKey: string) {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    const storyKey = linkStoryChoice[themeKey];
    if (!storyKey) return;
    try {
      await apiFetch(`/api/strategy/themes/${encodeURIComponent(themeKey)}/link-story`, {
        method: 'POST',
        body: JSON.stringify({ story_key: storyKey }),
      });
      linkStoryChoice = { ...linkStoryChoice, [themeKey]: '' };
      onNotify(`${themeKey} に ${storyKey} を紐づけました`, 'success');
      await loadStrategy(true);
    } catch (e) {
      onNotify('STORY 紐づけ失敗: ' + (e as Error).message, 'error');
    }
  }

  async function unlinkStoryFromTheme(themeKey: string, storyKey: string) {
    if (!canManage) {
      onRequestAdminLogin?.();
      return;
    }
    try {
      await apiFetch(
        `/api/strategy/themes/${encodeURIComponent(themeKey)}/link-story/${encodeURIComponent(storyKey)}`,
        { method: 'DELETE' },
      );
      onNotify(`${themeKey} から ${storyKey} の紐づけを解除しました`, 'info');
      await loadStrategy(true);
    } catch (e) {
      onNotify('紐づけ解除失敗: ' + (e as Error).message, 'error');
    }
  }

  async function openSyncModal() {
    syncModalOpen = true;
    syncingGitOps = true;
    try {
      syncDiff = await apiFetch<StrategySyncDiffResponse>('/api/strategy/sync/diff');
    } catch (e) {
      onNotify('GitOps 差分取得失敗: ' + (e as Error).message, 'error');
    } finally {
      syncingGitOps = false;
    }
  }

  async function runStrategyExport() {
    syncingGitOps = true;
    try {
      const res = await apiFetch<{ exported: number }>('/api/strategy/sync/export', { method: 'POST' });
      onNotify(`specs/strategy/ へ ${res.exported} 件を書き出しました`, 'success');
      syncDiff = await apiFetch<StrategySyncDiffResponse>('/api/strategy/sync/diff');
    } catch (e) {
      onNotify('GitOps エクスポート失敗: ' + (e as Error).message, 'error');
    } finally {
      syncingGitOps = false;
    }
  }

  async function runStrategyImport() {
    syncingGitOps = true;
    try {
      const res = await apiFetch<{ imported: number }>('/api/strategy/sync/import', { method: 'POST' });
      onNotify(`specs/strategy/ から ${res.imported} 件を取り込みました`, 'success');
      await loadStrategy(true);
      syncDiff = await apiFetch<StrategySyncDiffResponse>('/api/strategy/sync/diff');
    } catch (e) {
      onNotify('GitOps インポート失敗: ' + (e as Error).message, 'error');
    } finally {
      syncingGitOps = false;
    }
  }
</script>

<div class="strategy-shell">
  <div class="header strategy-header">
    <h2>
      <Icon name="target" size={18} class="ico-muted" />
      {GLOSSARY.navStrategy.label}
      <HelpTooltip text={GLOSSARY.navStrategy.help} label="方針・戦略 KPI の説明" align="left" />
    </h2>
    <button type="button" class="btn secondary small" onclick={() => loadAll(false)} disabled={loadingStrategy}>
      <Icon name="refresh" size={14} class={loadingStrategy ? 'spin' : ''} />
      更新
    </button>
  </div>

  <div class="strategy-view" data-testid="strategy-view">
  {#if product}
    <section class="charter-card">
      <div class="charter-top">
        <div class="charter-ident">
          <div class="charter-title-row">
            <Icon name="compass" size={18} class="ico-muted" />
            <h1 class="charter-name">{product.name}</h1>
            {#if product.version}
              <span class="badge neutral">v{product.version}</span>
            {/if}
            <span class="badge {product.loaded ? 'neutral' : 'warn'}">
              {product.loaded ? 'specs/product.md' : 'product.md 未配置'}
            </span>
            <HelpTooltip text={GLOSSARY.productCharter.help} label="プロダクト方針の説明" align="left" />
          </div>
          {#if product.purpose}
            <p class="purpose-text expanded">{product.purpose}</p>
          {:else if product.tagline}
            <p class="purpose-text muted">{product.tagline}</p>
          {/if}
        </div>
        <div class="charter-actions">
          <button
            type="button"
            class="btn ghost small"
            data-testid="toggle-charter-details-btn"
            aria-expanded={charterDetailsOpen}
            onclick={() => (charterDetailsOpen = !charterDetailsOpen)}
          >
            <Icon name={charterDetailsOpen ? 'chevron-down' : 'chevron-right'} size={13} />
            {charterDetailsOpen ? '原則・対象ユーザーを隠す' : '原則・対象ユーザーを表示'}
          </button>
          {#if canManage}
            <button type="button" class="btn secondary small" data-testid="edit-charter-btn" onclick={openCharterModal}>
              <Icon name="pencil" size={13} /> 方針を編集 / 差分確認
            </button>
          {:else if onRequestAdminLogin}
            <button type="button" class="btn ghost small" data-testid="charter-login-btn" onclick={onRequestAdminLogin}>
              <Icon name="shield-check" size={13} /> 管理者ログインして方針を編集
            </button>
          {/if}
          {#if product.repo_url}
            <a class="btn ghost small" href={product.repo_url} target="_blank" rel="noreferrer">
              <Icon name="external-link" size={13} />
              リポジトリを開く
            </a>
          {/if}
        </div>
      </div>

      {#if charterDetailsOpen}
        <div class="charter-sections">
          <section class="charter-sec">
            <div class="box-label"><Icon name="users" size={13} /> 対象ユーザー</div>
            {#if product.personas.length === 0}
              <p class="muted small-txt">未定義</p>
            {:else}
              <ul class="persona-grid">
                {#each product.personas as p, i (`${p.role}-${i}`)}
                  <li class="persona-card">
                    <strong>{p.role}</strong>
                    <span>{p.goal}</span>
                  </li>
                {/each}
              </ul>
            {/if}
          </section>

          <section class="charter-sec">
            <div class="box-label"><Icon name="layers" size={13} /> 設計原則</div>
            <ul class="principle-list">
              {#each product.principles as pr, i (i)}
                {@const parts = splitLead(pr)}
                <li>
                  {#if parts.head}
                    <strong>{parts.head}</strong>
                    <span>{parts.body}</span>
                  {:else}
                    <span>{parts.body}</span>
                  {/if}
                </li>
              {/each}
            </ul>
          </section>

          <section class="charter-sec">
            <div class="box-label"><Icon name="ban" size={13} /> 非目標</div>
            <ul class="nongoal-list">
              {#each product.non_goals as ng, i (i)}
                <li>{ng}</li>
              {/each}
            </ul>
          </section>
        </div>
      {/if}
    </section>
  {/if}

  {#if diagnostics || unlinkedStories.length > 0}
    {@const hasGapDetails = Boolean(
      diagnostics &&
        ((diagnostics.github_configured && diagnostics.unlinked_milestones.length > 0) ||
          diagnostics.unstarted_strategies.length > 0),
    )}
    {@const hasActionable = hasGapDetails || unlinkedStories.length > 0}
    <section
      class="diag-strip {hasActionable ? 'has-issue' : 'is-quiet'}"
      data-testid="strategy-coverage-diagnostics"
    >
      {#if hasActionable}
        <div class="diag-action-row">
          <Icon name="alert-triangle" size={14} class="ico-warn" />
          <span class="diag-action-title">
            要確認の接続漏れ
            {#if diagnostics}
              <span class="muted">
                （対象戦略 {diagnostics.summary.total_strategies}件 · 未着手 {diagnostics.summary.unstarted_strategies}件 · 未紐づけMS {diagnostics.summary.unlinked_milestones_count}件）
              </span>
            {/if}
          </span>
        </div>
        {#if unlinkedStories.length > 0}
          <div class="diag-inline-group">
            <span class="diag-sub-lbl">戦略未紐づけのストーリー ({unlinkedStories.length}件):</span>
            <div class="gap-chips">
              {#each unlinkedStories as st (st.key)}
                <button type="button" class="chip-link" onclick={() => onOpenSpec(st.key)}>
                  <code class="mono">{st.key}</code>
                  <span>{st.title}</span>
                </button>
              {/each}
            </div>
          </div>
        {/if}
        {#if hasGapDetails && diagnostics}
          <div class="diag-grid">
            {#if diagnostics.github_configured && diagnostics.unlinked_milestones.length > 0}
              <div class="diag-box">
                <div class="diag-box-title">戦略未紐づけのマイルストーン</div>
                <ul class="diag-list">
                  {#each diagnostics.unlinked_milestones as m (m.number)}
                    <li>
                      <span class="badge warn">#{m.number}</span>
                      <strong>{m.title}</strong>
                      <span class="muted">
                        ({m.planning_mode === 'time_boxed' ? '計画線先行' : '機能先行'})
                      </span>
                    </li>
                  {/each}
                </ul>
              </div>
            {/if}
            {#if diagnostics.unstarted_strategies.length > 0}
              <div class="diag-box">
                <div class="diag-box-title">仕様・マイルストーン未着手の戦略領域</div>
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
              </div>
            {/if}
          </div>
        {/if}
      {:else if diagnostics}
        <Icon name="check-circle" size={14} class="ico-ok" />
        <span class="muted small-txt">
          対象戦略 {diagnostics.summary.total_strategies}件 · 未着手ギャップ 0件 · {diagnostics.github_configured
            ? '戦略未紐づけマイルストーン 0件'
            : 'GitHub 未連携（マイルストーン整合は連携後に診断）'}
        </span>
        <HelpTooltip
          text="戦略テーマ／ユーザーストーリーから仕様・マイルストーンまでの接続漏れと、戦略未紐づけの野良マイルストーンを自動検出します。"
          label="戦略カバレッジ診断の説明"
          align="left"
        />
      {/if}
    </section>
  {/if}

  <section class="strategy-section">
    <div class="strategy-bar">
      <div class="strategy-bar-left">
        <h3>
          戦略テーマ・KPI
          <HelpTooltip
            text="各戦略テーマに対象ペルソナ・KPI・ユーザーストーリー紐づけを必須とし、配下の要件・仕様の記述ルール準拠率と実測テスト PASS 率を自動集約します。"
            label="戦略テーマの説明"
            align="left"
          />
        </h3>
        <div class="ui-segmented" role="tablist" aria-label="戦略テーマの状態絞り込み">
          {#each [
            { id: 'all', label: 'すべて' },
            { id: 'active', label: '進行中' },
            { id: 'achieved', label: '達成' },
            { id: 'paused', label: '保留' },
          ] as opt (opt.id)}
            <button
              type="button"
              role="tab"
              aria-selected={strategyStatusFilter === opt.id}
              class="ui-seg-btn {strategyStatusFilter === opt.id ? 'active' : ''}"
              onclick={() => {
                strategyStatusFilter = opt.id as typeof strategyStatusFilter;
                void loadStrategy(false);
              }}
            >
              {opt.label}
            </button>
          {/each}
        </div>
      </div>
      <div class="strategy-bar-actions">
        <button type="button" class="btn secondary small" onclick={openSyncModal}>
          <Icon name="git-pull-request" size={13} />
          GitOps 差分・PR導線
        </button>
        {#if canManage}
          <button type="button" class="btn small" data-testid="add-theme-btn" onclick={openNewThemeModal}>
            <Icon name="plus" size={13} />
            戦略テーマ追加
          </button>
        {/if}
      </div>
    </div>

    {#if loadingStrategy && strategyThemes.length === 0}
      <div class="card muted loading-row">
        <Icon name="loader" size={16} class="spin" />
        戦略テーマと進捗を集約中...
      </div>
    {:else if strategyThemes.length === 0}
      <div class="card muted">
        登録されている戦略テーマはありません。「戦略テーマ追加」または GitOps インポートから登録してください。
      </div>
    {:else}
      <div class="strategy-grid">
        {#each strategyThemes as th (th.key)}
          <article class="strategy-card" class:has-gap={th.progress.has_story_gap} data-testid="theme-card-{th.key}">
            <div class="strategy-card-head">
              <div class="strategy-meta-line">
                <span class="mono">{th.key}</span>
                <span class="meta-dot">·</span>
                <span>優先度 {th.priority_score}</span>
                {#if th.timeframe}
                  <span class="meta-dot">·</span>
                  <span>{th.timeframe}</span>
                {/if}
              </div>
              <div class="strategy-card-right">
                <span class="badge {th.status === 'achieved' ? 'ok' : th.status === 'active' ? 'info' : 'neutral'}">
                  {STRAT_JA[th.status] || th.status}
                </span>
                {#if canManage}
                  <div class="strategy-card-btns">
                    <button type="button" class="btn ghost small" data-testid="edit-theme-btn-{th.key}" onclick={() => openEditThemeModal(th)} title="編集">
                      <Icon name="pencil" size={13} />
                    </button>
                    <button type="button" class="btn ghost small" onclick={() => deleteTheme(th.key)} title="削除">
                      <Icon name="trash" size={13} />
                    </button>
                  </div>
                {/if}
              </div>
            </div>

            <h4 class="strategy-title">{th.title}</h4>
            {#if th.objective}
              <p class="strategy-obj">{th.objective}</p>
            {/if}

            <div class="strategy-kpi-block">
              <div class="kpi-line">
                <span class="kpi-caption">KPI</span>
                <span class="kpi-name">{th.kpi_name}</span>
                <strong class="kpi-figure mono">{th.kpi_current || '-'} / {th.kpi_target}{th.kpi_unit}</strong>
              </div>
              <div class="persona-caption">対象: {th.target_persona}</div>
            </div>

            <div class="strategy-metrics">
              <div class="s-metric">
                <div class="s-metric-label">
                  <span>記述ルール準拠</span>
                  <strong>{th.progress.ears_compliance_pct}% ({th.progress.ears_compliant_count}/{th.progress.spec_count})</strong>
                </div>
                <div class="progress-track">
                  <div class="progress-fill ok" style="width:{th.progress.ears_compliance_pct}%"></div>
                </div>
              </div>
              <div class="s-metric">
                <div class="s-metric-label">
                  <span>実装</span>
                  <strong>{th.progress.impl_coverage_pct}% ({th.progress.impl_evidenced_count}/{th.progress.spec_count})</strong>
                </div>
                <div class="progress-track">
                  <div class="progress-fill info" style="width:{th.progress.impl_coverage_pct}%"></div>
                </div>
              </div>
              <div class="s-metric">
                <div class="s-metric-label">
                  <span>テスト</span>
                  <strong>{th.progress.test_pass_pct}% ({th.progress.tests_passed}/{th.progress.tests_total})</strong>
                </div>
                <div class="progress-track">
                  <div class="progress-fill ok" style="width:{th.progress.test_pass_pct}%"></div>
                </div>
              </div>
            </div>

            <div class="strategy-links">
              <div class="links-header">
                <span>
                  紐づくユーザーストーリー ({th.progress.story_count}) · 下流 要件 {th.progress.req_count} / 仕様 {th.progress.spec_count}
                </span>
                {#if th.progress.has_story_gap}
                  <span class="badge warn">STORY 未紐づけ</span>
                {/if}
              </div>
              <div class="story-chip-row">
                {#each th.linked_stories as sk (sk)}
                  <span class="story-chip">
                    <button type="button" class="chip-open" onclick={() => onOpenSpec(sk)}>{sk}</button>
                    {#if canManage}
                      <button
                        type="button"
                        class="chip-x"
                        onclick={() => unlinkStoryFromTheme(th.key, sk)}
                        title="紐づけ解除"
                        aria-label={`${sk} の紐づけ解除`}
                      >
                        ×
                      </button>
                    {/if}
                  </span>
                {/each}
                {#if canManage}
                  <div class="story-add-inline">
                    <DarkSelect
                      size="sm"
                      ariaLabel="紐づける STORY を選択"
                      value={linkStoryChoice[th.key] || ''}
                      onchange={(v) => (linkStoryChoice = { ...linkStoryChoice, [th.key]: v })}
                      options={[
                        { value: '', label: '+ STORY を選択...' },
                        ...allStories
                          .filter((s) => !th.linked_stories.includes(s.key))
                          .map((st) => ({ value: st.key, label: `${st.key}: ${st.title}` })),
                      ]}
                    />
                    <button
                      type="button"
                      class="btn secondary small"
                      disabled={!linkStoryChoice[th.key]}
                      onclick={() => linkStoryToTheme(th.key)}
                    >
                      紐づけ
                    </button>
                  </div>
                {/if}
              </div>
            </div>
          </article>
        {/each}
      </div>
    {/if}
  </section>
  </div>
</div>

{#if charterModalOpen && charterDraft && canManage}
  <Modal size="xl" ariaLabel="プロダクト方針の編集" onClose={() => (charterModalOpen = false)}>
    {#snippet header()}
      <h3 class="mt-0 mb-0" style="display:flex;align-items:center;gap:6px;font-size: var(--text-base);">
        <Icon name="compass" size={16} />
        specs/product.md 編集 &amp; GitOps 差分確認
      </h3>
    {/snippet}
    <div class="modal-body two-col" style="padding:0;">
      <div class="form-col">
        <div class="field-row two">
          <label>
            プロダクト名 *
            <input type="text" bind:value={charterDraft.name} />
          </label>
          <label>
            バージョン
            <input type="text" bind:value={charterDraft.version} />
          </label>
        </div>
        <label>
          タグライン
          <input type="text" bind:value={charterDraft.tagline} />
        </label>
        <label>
          目的 *
          <textarea rows="3" bind:value={charterDraft.purpose}></textarea>
        </label>
        <div class="sub-box">
          <div class="sub-box-head">
            <span>対象ユーザー (ペルソナ) *</span>
            <button
              type="button"
              class="btn ghost small"
              onclick={() =>
                charterDraft &&
                (charterDraft.personas = [...charterDraft.personas, { role: '', goal: '' }])}
            >
              + 追加
            </button>
          </div>
          {#each charterDraft.personas as p, idx (idx)}
            <div class="persona-edit-row">
              <input type="text" placeholder="役割" bind:value={p.role} />
              <input type="text" placeholder="達成したい目的" bind:value={p.goal} />
              <button
                type="button"
                class="btn ghost small"
                aria-label="ペルソナを削除"
                onclick={() =>
                  charterDraft &&
                  (charterDraft.personas = charterDraft.personas.filter((_, i) => i !== idx))}
              >
                <Icon name="trash" size={12} />
              </button>
            </div>
          {/each}
        </div>
        <label>
          設計原則 (1行につき1項目) *
          <textarea
            rows="4"
            value={charterDraft.principles.join('\n')}
            oninput={(e) =>
              charterDraft &&
              (charterDraft.principles = (e.currentTarget as HTMLTextAreaElement).value.split('\n'))}
          ></textarea>
        </label>
        <label>
          非目標 (1行につき1項目) *
          <textarea
            rows="4"
            value={charterDraft.non_goals.join('\n')}
            oninput={(e) =>
              charterDraft &&
              (charterDraft.non_goals = (e.currentTarget as HTMLTextAreaElement).value.split('\n'))}
          ></textarea>
        </label>
        <label>
          ミッション本文 (Markdown)
          <textarea rows="4" bind:value={charterDraft.body_md}></textarea>
        </label>
      </div>
      <div class="diff-col">
        <div class="sub-box-head">
          <span>GitOps 差分プレビュー (specs/product.md)</span>
          <div style="display:flex;gap:6px;">
            <button type="button" class="btn ghost small" onclick={() => (showCharterDiff = !showCharterDiff)}>
              {showCharterDiff ? '差分を隠す' : '差分を表示'}
            </button>
            <button
              type="button"
              class="btn secondary small"
              onclick={() => {
                showCharterDiff = true;
                void previewCharterDiff();
              }}
              disabled={diffingCharter}
            >
              差分を再計算
            </button>
          </div>
        </div>
        {#if charterDiff && (showCharterDiff || Boolean(charterDiff.unified_diff))}
          {#if charterDiff.unified_diff}
            <pre class="diff-pre">{charterDiff.unified_diff}</pre>
          {:else}
            <p class="muted small-txt">現在の specs/product.md との差分はありません。</p>
          {/if}
          {#if charterDiff.git_head_diff}
            <div class="sub-box-head" style="margin-top:10px;">
              <span>Git HEAD との差分</span>
            </div>
            <pre class="diff-pre">{charterDiff.git_head_diff}</pre>
          {/if}
        {:else}
          <p class="muted small-txt">変更発生時または「差分を表示」クリック時に差分プレビューを表示します。</p>
        {/if}
        <div class="pr-guide-box">
          <div class="sub-box-head">
            <span>PR 作成導線</span>
            <button type="button" class="btn ghost small" onclick={copyPrCommands}>コマンドをコピー</button>
          </div>
          <p class="muted small-txt">
            保存後、ブランチを作成して <code>specs/product.md</code> と <code>specs/strategy/</code> をコミットし PR を作成してください。
          </p>
        </div>
      </div>
    </div>
    {#snippet footer()}
      <button type="button" class="btn" onclick={saveCharter} disabled={savingCharter}>
        {savingCharter ? '保存中...' : 'specs/product.md を保存'}
      </button>
    {/snippet}
  </Modal>
{/if}

{#if themeModalOpen && canManage}
  <Modal size="md" ariaLabel="戦略テーマ編集" onClose={() => (themeModalOpen = false)}>
    {#snippet header()}
      <h3 class="mt-0 mb-0" style="display:flex;align-items:center;gap:6px;font-size: var(--text-base);">
        <Icon name="target" size={16} />
        {editingThemeKey ? `${editingThemeKey} を編集` : '新規戦略テーマを作成'}
      </h3>
    {/snippet}
    <div class="modal-body" style="padding:0;">
      <label>
        テーマ名 *
        <input type="text" placeholder="例: 6層品質保証チェーンの完全自動化" bind:value={themeForm.title} />
      </label>
      <div class="field-row two">
        <label>
          対象ペルソナ *
          <input type="text" placeholder="例: Product Owner" bind:value={themeForm.target_persona} />
        </label>
        <label>
          対象期間
          <input type="text" placeholder="例: 2026-Q4" bind:value={themeForm.timeframe} />
        </label>
      </div>
      <div class="field-row three">
        <label>
          成功指標 (KPI) 名 *
          <input type="text" placeholder="例: 総合品質保証スコア" bind:value={themeForm.kpi_name} />
        </label>
        <label>
          現在値
          <input type="text" placeholder="例: 88" bind:value={themeForm.kpi_current} />
        </label>
        <label>
          目標値 *
          <input type="text" placeholder="例: 95" bind:value={themeForm.kpi_target} />
        </label>
      </div>
      <div class="field-row three">
        <label>
          単位
          <input type="text" placeholder="%" bind:value={themeForm.kpi_unit} />
        </label>
        <label>
          優先度スコア (1-100)
          <input type="number" min="1" max="100" bind:value={themeForm.priority_score} />
        </label>
        <label>
          ステータス
          <DarkSelect
            bind:value={themeForm.status}
            ariaLabel="ステータス"
            options={[
              { value: 'active', label: '進行中' },
              { value: 'achieved', label: '達成' },
              { value: 'paused', label: '保留' },
              { value: 'archived', label: 'アーカイブ済' },
            ]}
          />
        </label>
      </div>
      <label>
        戦略目的
        <textarea rows="3" bind:value={themeForm.objective}></textarea>
      </label>
    </div>
    {#snippet footer()}
      <button type="button" class="btn" onclick={saveTheme} disabled={savingTheme}>
        {savingTheme ? '保存中...' : '保存'}
      </button>
    {/snippet}
  </Modal>
{/if}

<GitOpsSyncModal
  open={syncModalOpen}
  title="戦略テーマ & product.md GitOps 同期"
  ariaLabel="戦略 GitOps 同期"
  syncing={syncingGitOps}
  loaded={Boolean(syncDiff)}
  emptyText="specs/strategy/*.md の差分はありません。"
  items={(syncDiff?.themes || []).map((d) => ({
    key: d.key,
    title: d.title,
    stateLabel: syncStateJa(d.status),
    inSync: d.status === 'in_sync',
  }))}
  importLabel="Git → DB へ取り込む"
  exportLabel="DB → specs/strategy/ へ書き出す"
  onClose={() => (syncModalOpen = false)}
  onImport={runStrategyImport}
  onExport={runStrategyExport}
>
  {#snippet extraTop()}
    {#if syncDiff}
      <div class="sub-box">
        <div class="sub-box-head">
          <span>specs/product.md</span>
          <span class="badge {syncDiff.product_diff.has_changes ? 'warn' : 'ok'}">
            {syncDiff.product_diff.has_changes ? 'Git 未コミット差分あり' : '同期済み'}
          </span>
        </div>
        {#if syncDiff.product_diff.git_head_diff}
          <pre class="diff-pre">{syncDiff.product_diff.git_head_diff}</pre>
        {/if}
      </div>
    {/if}
  {/snippet}
</GitOpsSyncModal>

<style>
  .strategy-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }
  .strategy-header {
    margin-bottom: 10px;
    padding-bottom: 8px;
    flex-shrink: 0;
  }
  .strategy-header h2 {
    font-size: var(--text-md);
  }
  .strategy-view {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    gap: 12px;
    padding: 0 4px 20px 0;
  }
  .loading-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .charter-card {
    background: transparent;
    border: none;
    border-bottom: 1px solid var(--border);
    border-radius: 0;
    padding: 2px 0 14px;
    flex-shrink: 0;
  }
  .charter-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    flex-wrap: wrap;
  }
  .charter-ident {
    flex: 1;
    min-width: 280px;
  }
  .charter-title-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .charter-name {
    margin: 0;
    font-size: var(--text-md);
    font-weight: 600;
  }
  .charter-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .purpose-text {
    margin: 4px 0 0;
    font-size: var(--text-sm);
    line-height: 1.5;
    color: var(--text-sec);
  }
  .purpose-text.expanded {
    white-space: normal;
  }
  .box-label {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--muted);
    margin-bottom: 8px;
  }
  .charter-sections {
    display: flex;
    flex-direction: column;
    gap: 16px;
    margin-top: 14px;
    padding-top: 14px;
    border-top: 1px solid var(--border);
  }
  .charter-sec {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .charter-sec + .charter-sec {
    padding-top: 14px;
    border-top: 1px solid var(--border);
  }
  .persona-grid {
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  @media (max-width: 780px) {
    .persona-grid {
      grid-template-columns: 1fr;
    }
  }
  .persona-card {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 10px 14px;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--r-sm);
  }
  .persona-card strong {
    color: var(--text);
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .persona-card span {
    color: var(--text-sec);
    font-size: var(--text-xs);
    line-height: 1.6;
  }
  .principle-list,
  .nongoal-list {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .principle-list li {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding-left: 12px;
    border-left: 2px solid var(--border-strong);
    font-size: var(--text-sm);
    line-height: 1.6;
  }
  .principle-list strong {
    color: var(--text);
    font-weight: 600;
  }
  .principle-list span {
    color: var(--text-sec);
  }
  .nongoal-list li {
    position: relative;
    padding-left: 16px;
    font-size: var(--text-sm);
    line-height: 1.6;
    color: var(--text-sec);
  }
  .nongoal-list li::before {
    content: '–';
    position: absolute;
    left: 2px;
    color: var(--muted);
  }
  .small-txt {
    font-size: var(--text-xs);
    margin: 0;
  }
  .diag-strip {
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex-shrink: 0;
  }
  .diag-strip.is-quiet {
    flex-direction: row;
    align-items: center;
    gap: 6px;
    padding: 0 2px;
  }
  .diag-strip.has-issue {
    padding: 10px 14px;
    border-radius: var(--r-md);
    border: 1px solid rgba(245, 158, 11, 0.3);
    background: rgba(245, 158, 11, 0.06);
  }
  .diag-action-row {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: var(--text-xs);
  }
  .diag-action-title {
    font-weight: 600;
    color: var(--text);
  }
  .diag-inline-group {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    font-size: var(--text-xs);
  }
  .diag-sub-lbl {
    color: var(--text-sec);
    white-space: nowrap;
  }
  .diag-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
    gap: 10px;
  }
  .diag-box {
    border: 1px solid var(--border);
    border-radius: var(--r-sm);
    padding: 8px 10px;
    background: rgba(12, 14, 18, 0.55);
  }
  .diag-box-title {
    font-size: var(--text-xs);
    font-weight: 700;
    margin-bottom: 6px;
  }
  .diag-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: var(--text-xs);
  }
  .diag-list li {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .strategy-section {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .strategy-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
    padding: 4px 0 0;
    border: none;
    background: transparent;
  }
  .strategy-bar-left {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }
  .strategy-bar-left h3 {
    margin: 0;
    font-size: var(--text-base);
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .strategy-bar-actions {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }
  .gap-chips {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .chip-link {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    border: 1px solid rgba(245, 158, 11, 0.35);
    background: rgba(12, 14, 18, 0.5);
    color: var(--text);
    border-radius: var(--r-sm);
    padding: 2px 8px;
    font-size: var(--text-xs);
    cursor: pointer;
  }
  .chip-link:hover {
    background: var(--panel-2);
    border-color: var(--amber);
  }
  .strategy-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(380px, 1fr));
    gap: 14px;
  }
  .strategy-card {
    border: 1px solid var(--border);
    border-radius: var(--r-lg);
    background: var(--panel);
    padding: 16px 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .strategy-card.has-gap {
    border-color: rgba(245, 158, 11, 0.42);
  }
  .strategy-card-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .strategy-meta-line {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .meta-dot {
    opacity: 0.5;
  }
  .strategy-card-right {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .strategy-card-btns {
    display: flex;
    gap: 2px;
  }
  .strategy-title {
    margin: 0;
    font-size: var(--text-md);
    font-weight: 700;
    line-height: 1.4;
  }
  .strategy-obj {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--text-sec);
    line-height: 1.55;
  }
  .strategy-kpi-block {
    display: flex;
    flex-direction: column;
    gap: 3px;
    padding: 8px 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
  }
  .kpi-line {
    display: flex;
    align-items: baseline;
    gap: 8px;
    flex-wrap: wrap;
  }
  .kpi-caption {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--muted);
  }
  .kpi-name {
    font-size: var(--text-sm);
    color: var(--text-sec);
  }
  .kpi-figure {
    margin-left: auto;
    font-size: var(--text-sm);
    font-weight: 700;
    color: var(--text);
    font-variant-numeric: tabular-nums;
  }
  .persona-caption {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .strategy-metrics {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 10px;
  }
  .s-metric-label {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 6px;
    white-space: nowrap;
    font-size: var(--text-xs);
    color: var(--muted);
    margin-bottom: 4px;
    font-variant-numeric: tabular-nums;
  }
  .progress-track {
    height: 6px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.12);
    overflow: hidden;
  }
  .progress-fill.ok {
    height: 100%;
    background: var(--green);
  }
  .progress-fill.info {
    height: 100%;
    background: var(--blue);
  }
  .strategy-links {
    border-top: 1px solid var(--border);
    padding-top: 8px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .links-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .story-chip-row {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: center;
  }
  .story-chip {
    display: inline-flex;
    align-items: center;
    border: 1px solid var(--border-strong);
    border-radius: var(--r-sm);
    overflow: hidden;
    background: rgba(110, 178, 247, 0.12);
  }
  .chip-open {
    border: 0;
    background: transparent;
    color: var(--text);
    font-family: var(--mono);
    font-size: var(--text-xs);
    padding: 3px 6px;
    cursor: pointer;
  }
  .chip-open:hover {
    background: rgba(110, 178, 247, 0.2);
  }
  .chip-x {
    border: 0;
    background: transparent;
    color: var(--text-sec);
    padding: 3px 6px;
    cursor: pointer;
  }
  .chip-x:hover {
    color: var(--red);
    background: rgba(242, 114, 114, 0.15);
  }
  .story-add-inline {
    display: inline-flex;
    gap: 6px;
    align-items: center;
  }
  .modal-body {
    padding: 14px 16px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .modal-body.two-col {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 16px;
  }
  .form-col,
  .diff-col {
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-width: 0;
  }
  .modal-body label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: var(--text-xs);
    color: var(--text-sec);
  }
  .modal-body input,
  .modal-body textarea {
    background: var(--bg);
    color: var(--text);
    border: 1px solid var(--border-control);
    border-radius: var(--r-sm);
    padding: 6px 8px;
    font-size: var(--text-sm);
  }
  .field-row.two {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }
  .field-row.three {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    gap: 8px;
  }
  .sub-box {
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .sub-box-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: var(--text-xs);
    font-weight: 600;
  }
  .persona-edit-row {
    display: grid;
    grid-template-columns: 1fr 1.6fr auto;
    gap: 6px;
    align-items: center;
  }
  .diff-pre {
    margin: 0;
    padding: 10px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    font-family: var(--mono);
    font-size: var(--text-xs);
    overflow: auto;
    max-height: 260px;
    white-space: pre-wrap;
  }
  .pr-guide-box {
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    padding: 10px;
    background: rgba(110, 178, 247, 0.08);
  }
</style>
