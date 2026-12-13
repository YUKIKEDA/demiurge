<script lang="ts">
  // @relation(SPEC-017)
  import { apiFetch, type ConflictHint, type DraftOutput, type GrillQuestion, type Item, type TriageResponse } from '../lib/api';
  import { GLOSSARY } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    onNotify: (msg: string) => void;
    onApproved: () => void;
  }
  let { onNotify, onApproved }: Props = $props();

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
      const keys = (res.created_items || []).map((i) => i.key).join(', ');
      onNotify(`正式採番・保存完了: ${keys}`);
      reset();
      onApproved();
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
      <Icon name="sparkles" size={20} class="ico-warn" />
      {GLOSSARY.navIntake.label}
      <HelpTooltip text={GLOSSARY.navIntake.help} label="仕様作成（AI対話）の説明" align="left" />
    </h2>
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

  <div class="pane-scroll">
    <div class="card">
      <p class="muted mt-0">議事録や要望を入力すると、FTS5(trigram) で既存仕様との類似・矛盾を抽出し、選択式の深掘り質問を生成します。</p>
      <textarea bind:value={rawInput} placeholder="例: 設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい。管理者だけ変更可能で。"></textarea>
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
          <textarea bind:value={customNote} placeholder="補足・カスタム回答があれば記入（空欄なら選択した推奨案で回答）" style="min-height:60px;"></textarea>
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
          <p class="muted mt-0">承認前にタイトルや受け入れ条件を直接編集できます。承認するとトランザクションで正式キーを採番します。</p>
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
  .pane-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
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
  @media (max-width: 860px) {
    .intake-shell {
      overflow: visible;
      flex: none;
    }
    .pane-scroll {
      overflow: visible;
      flex: none;
    }
  }
</style>
