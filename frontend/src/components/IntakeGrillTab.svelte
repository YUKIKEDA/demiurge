<script lang="ts">
  import { apiFetch, type ConflictHint, type DraftOutput, type GrillQuestion, type Item, type TriageResponse } from '../lib/api';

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
      const res = await apiFetch<{ session: { turn_count: number }; turn: { summary: string; ready_to_draft: boolean; questions: GrillQuestion[] } }>(
        `/api/grill/sessions/${sessionId}/answer`,
        { method: 'POST', body: JSON.stringify({ answer: lines.join('\n'), force_finish: forceFinish }) }
      );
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

<div class="header">
  <h2>Intake &amp; AI Grill</h2>
  <span class="muted">議事録・要望 → 類似仕様検索 → 深掘り質問 → EARSドラフト承認・正式採番</span>
</div>

<div class="card">
  <p class="muted mt-0">Teams/Zoomの議事録や雑多な要望を貼り付けてください。FTS5(trigram)で既存仕様との類似・矛盾を抽出し、選択式の深掘り質問を生成します。</p>
  <textarea bind:value={rawInput} placeholder="例: 設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい。管理者だけ変更可能で。"></textarea>
  <div class="row-actions">
    <button class="btn" disabled={loading} onclick={startTriage}>
      {loading ? '処理中...' : 'AIトリアージ開始'}
    </button>
    <button class="btn secondary" onclick={reset}>リセット</button>
  </div>
</div>

{#if sessionId}
  {#if similarItems.length > 0 || conflicts.length > 0}
    <div class="card">
      <h3 class="mt-0">FTS5 類似既存仕様・矛盾候補</h3>
      {#each conflicts as c}
        <p><span class="badge ng">矛盾候補</span> <strong>{c.existing_key}</strong>: {c.reason}</p>
      {/each}
      {#if similarItems.length > 0}
        <ul>
          {#each similarItems as it}
            <li><code>{it.key}</code> [{it.item_type}] {it.title}</li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}

  <div class="card">
    <h3 class="mt-0">AI Grill（ターン {turnCount}/3）</h3>
    <p>{summary}</p>

    {#if !readyToDraft && questions.length > 0}
      {#each questions as q}
        <div class="q-block">
          <div><strong>{q.id} ({q.category}):</strong> {q.question}</div>
          <div class="opt-list">
            {#each q.options as opt}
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
        <button class="btn" disabled={loading} onclick={() => submitAnswer(false)}>回答して次へ</button>
        <button class="btn secondary" disabled={loading} onclick={generateDraft}>ここで打ち切ってドラフト生成</button>
      </div>
    {:else if !draft}
      <div class="row-actions">
        <button class="btn" disabled={loading} onclick={generateDraft}>EARS仕様ドラフトを生成</button>
      </div>
    {/if}
  </div>

  {#if draft}
    <div class="card">
      <h3 class="mt-0">EARS仕様ドラフト確認・編集（一時ID）</h3>
      <p class="muted mt-0">承認前にタイトルやEARS受け入れ条件を直接編集できます。承認するとGo側トランザクションで正式キーを採番します。</p>
      {#each draft.items as item}
        <div class="q-block">
          <div class="draft-head">
            <span class="badge warn">{item.temp_id}</span>
            <span class="badge info">{item.item_type}</span>
            <input type="text" bind:value={item.title} />
            <input type="text" bind:value={item.component} style="max-width:140px;" placeholder="component" />
          </div>
          <textarea class="mt-8" bind:value={item.body_md}></textarea>
        </div>
      {/each}
      {#if draft.links.length > 0}
        <h4>提案リンク</h4>
        <ul>
          {#each draft.links as l}
            <li><code>{l.from_temp_id}</code> —[{l.link_type}]→ <code>{l.to_ref}</code></li>
          {/each}
        </ul>
      {/if}
      <div class="row-actions">
        <button class="btn" disabled={loading} onclick={approveDraft}>承認して正式採番・保存</button>
      </div>
    </div>
  {/if}
{/if}

<style>
  .opt-list { display: flex; flex-direction: column; gap: 6px; margin-top: 8px; }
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
  .opt-label input { width: auto; }
  .draft-head { display: flex; align-items: center; gap: 8px; }
</style>
