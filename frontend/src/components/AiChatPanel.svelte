<script lang="ts">
  // @relation(SPEC-018)
  import { apiFetch, type AIChatMessage, type AIChatResponse, type HealthInfo } from '../lib/api';
  import { focusTrap } from '../lib/focusTrap';
  import { GLOSSARY, TAB_LABEL_BY_ID, type NavTabId } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import { renderMarkdown } from '../lib/markdown';
  import Icon from './Icon.svelte';

  interface Props {
    activeTab: NavTabId;
    selectedKey: string;
    health: HealthInfo | null;
    onClose: () => void;
    onOpenCopilotSettings: () => void;
    onNotify: NotifyFn;
  }

  let { activeTab, selectedKey, health, onClose, onOpenCopilotSettings, onNotify }: Props = $props();

  interface ChatEntry {
    id: number;
    role: 'user' | 'assistant';
    content: string;
    provider?: string;
    contextLabel?: string;
  }

  let messages = $state<ChatEntry[]>([]);
  let input = $state('');
  let sending = $state(false);
  let nextId = 1;
  let scrollEl = $state<HTMLDivElement | null>(null);

  let contextSummary = $derived(
    selectedKey ? `${TAB_LABEL_BY_ID[activeTab]} / ${selectedKey}` : TAB_LABEL_BY_ID[activeTab],
  );

  let quickPrompts = $derived(
    selectedKey
      ? [
          `${selectedKey} の受け入れ条件 (EARS) の抜け漏れをレビューして`,
          `${selectedKey} の変更影響範囲とテスト観点を教えて`,
          `品質保証スコアと改善優先度を整理して`,
        ]
      : [
          '現在の品質保証状況と優先的に改善すべき仕様を教えて',
          '新しいユーザーストーリーと外部仕様の切り方を相談したい',
          'GitHub Copilot SDK を使ってできる自動化を教えて',
        ],
  );

  $effect(() => {
    if (messages.length > 0 && scrollEl) {
      scrollEl.scrollTop = scrollEl.scrollHeight;
    }
  });

  async function sendPrompt(text?: string) {
    const content = (text ?? input).trim();
    if (!content || sending) return;

    const history: AIChatMessage[] = messages.slice(-8).map((m) => ({
      role: m.role,
      content: m.content,
    }));

    messages = [...messages, { id: nextId++, role: 'user', content }];
    if (text === undefined) input = '';
    sending = true;

    try {
      const res = await apiFetch<AIChatResponse>('/api/ai/chat', {
        method: 'POST',
        body: JSON.stringify({
          message: content,
          active_tab: TAB_LABEL_BY_ID[activeTab],
          selected_key: selectedKey,
          history,
        }),
      });
      messages = [
        ...messages,
        {
          id: nextId++,
          role: 'assistant',
          content: res.reply,
          provider: res.provider,
          contextLabel: res.context_label,
        },
      ];
    } catch (e) {
      const errMsg = (e as Error).message;
      onNotify('AI チャットエラー: ' + errMsg, 'error');
      messages = [
        ...messages,
        {
          id: nextId++,
          role: 'assistant',
          content: `応答の取得に失敗しました: \`${errMsg}\`\n\n右上のプロバイダ表示から **GitHub Copilot SDK** 設定と接続テストを確認してください。`,
          provider: health?.ai_provider || 'error',
        },
      ];
    } finally {
      sending = false;
    }
  }

  function handleKeyDown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      sendPrompt();
    }
  }
</script>

<aside class="ai-dock" aria-label={GLOSSARY.aiChat.label} use:focusTrap={{ onEscape: onClose, trapTab: false, restoreFocus: true }}>
  <div class="ai-dock-header">
    <div class="ai-dock-title">
      <Icon name="sparkles" size={16} class="ico-warn" />
      <span>{GLOSSARY.aiChat.label}</span>
    </div>
    <div class="ai-dock-actions">
      <button
        type="button"
        class="provider-pill {health?.ai_configured ? 'live' : 'mock'}"
        onclick={onOpenCopilotSettings}
        title={health?.ai_scope === 'personal'
          ? `個人 Copilot (${health.ai_login || '接続済'}) — クリックして設定を開く`
          : health?.ai_scope === 'team'
            ? `チーム共通 AI (${health.ai_provider}) — クリックして設定を開く`
            : `${health?.ai_provider || 'mock-copilot-sdk'} — クリックして設定を開く`}
        data-testid="ai-chat-provider-pill"
      >
        <Icon name="cpu" size={12} class="pill-ico" />
        <span class="provider-pill-text">
          {health?.ai_scope === 'personal'
            ? `個人 (${health.ai_login || 'Copilot'})`
            : health?.ai_scope === 'team'
              ? 'チーム共通 AI'
              : health?.ai_provider || 'mock-copilot-sdk'}
        </span>
      </button>
      {#if messages.length > 0}
        <button
          type="button"
          class="btn ghost small icon-only"
          onclick={() => (messages = [])}
          title="会話履歴をクリア"
          aria-label="会話履歴をクリア"
        >
          <Icon name="rotate-ccw" size={13} />
        </button>
      {/if}
      <button
        type="button"
        class="btn ghost small icon-only"
        onclick={onClose}
        title="AI アシスタントを閉じる"
        aria-label="AI アシスタントを閉じる"
      >
        <Icon name="x" size={14} />
      </button>
    </div>
  </div>

  <div class="ai-context-strip">
    <span class="ctx-badge">
      <Icon name="compass" size={12} />
      文脈: {contextSummary}
    </span>
    {#if !health?.ai_configured}
      <button type="button" class="ctx-link" onclick={onOpenCopilotSettings}>
        Copilot SDK を有効化 →
      </button>
    {/if}
  </div>

  <div class="ai-messages" bind:this={scrollEl}>
    {#if messages.length === 0}
      <div class="ai-empty">
        <p class="ai-empty-lead">
          現在の画面や選択中アイテムの文脈を引き継いで、仕様レビュー・影響分析・改善提案を行います。
        </p>
        <div class="quick-prompts">
          {#each quickPrompts as qp (qp)}
            <button type="button" class="quick-btn" onclick={() => sendPrompt(qp)}>
              <Icon name="sparkles" size={12} class="ico-muted" />
              <span>{qp}</span>
            </button>
          {/each}
        </div>
      </div>
    {:else}
      {#each messages as m (m.id)}
        <div class="chat-msg {m.role}">
          <div class="chat-meta">
            <span>{m.role === 'user' ? 'あなた' : GLOSSARY.aiChat.label}</span>
            {#if m.provider}
              <code>{m.provider}</code>
            {/if}
          </div>
          {#if m.role === 'assistant'}
            <div class="chat-bubble md-rendered">
              {@html renderMarkdown(m.content)}
            </div>
          {:else}
            <div class="chat-bubble user-text">{m.content}</div>
          {/if}
        </div>
      {/each}
      {#if sending}
        <div class="chat-msg assistant">
          <div class="chat-bubble thinking">
            <Icon name="loader" size={13} class="spin" />
            応答を生成しています...
          </div>
        </div>
      {/if}
    {/if}
  </div>

  <form
    class="ai-composer"
    onsubmit={(e) => {
      e.preventDefault();
      sendPrompt();
    }}
  >
    <textarea
      bind:value={input}
      rows={2}
      placeholder="仕様・テスト・設計について質問... (Enterで送信 / Shift+Enterで改行)"
      aria-label="AI アシスタントへのメッセージ"
      onkeydown={handleKeyDown}
      disabled={sending}
    ></textarea>
    <div class="composer-foot">
      <span class="muted hint-xs">Ctrl+Shift+L で開閉</span>
      <button type="submit" class="btn small" disabled={sending || !input.trim()}>
        <Icon name="send" size={13} />
        送信
      </button>
    </div>
  </form>
</aside>

<style>
  .ai-dock {
    width: 370px;
    flex-shrink: 0;
    height: 100dvh;
    background: var(--bg-elev);
    border-left: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow: hidden;
  }
  @media (max-width: 1180px) {
    .ai-dock {
      position: fixed;
      top: 0;
      right: 0;
      width: min(400px, 94vw);
      z-index: 48;
      box-shadow: -12px 0 36px rgba(0, 0, 0, 0.55);
    }
  }
  .ai-dock-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 10px 12px;
    border-bottom: 1px solid var(--border);
    flex-shrink: 0;
  }
  .ai-dock-title {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-weight: 700;
    font-size: 13.5px;
    white-space: nowrap;
    flex-shrink: 0;
  }
  .ai-dock-actions {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 4px;
    min-width: 0;
    flex: 1;
    overflow: hidden;
  }
  .provider-pill {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 4px 8px;
    border-radius: var(--r-sm);
    font-family: var(--mono);
    font-size: 11px;
    cursor: pointer;
    border: 1px solid var(--border);
    background: var(--panel);
    color: var(--muted);
    min-width: 0;
    max-width: 128px;
    overflow: hidden;
    transition:
      border-color 140ms var(--ease-out),
      color 140ms var(--ease-out);
  }
  .provider-pill :global(.pill-ico) {
    flex-shrink: 0;
  }
  .provider-pill-text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-width: 0;
  }
  .provider-pill.live {
    border-color: rgba(63, 185, 80, 0.45);
    color: #56d364;
    background: rgba(63, 185, 80, 0.1);
  }
  .provider-pill.mock:hover,
  .provider-pill.live:hover {
    border-color: var(--amber);
    color: var(--text);
  }
  .icon-only {
    padding: 4px 6px;
    flex-shrink: 0;
  }
  .ai-context-strip {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 6px 12px;
    background: var(--panel);
    border-bottom: 1px solid var(--border);
    font-size: 11px;
    flex-shrink: 0;
    flex-wrap: wrap;
  }
  .ctx-badge {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--muted);
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ctx-link {
    background: none;
    border: none;
    padding: 0;
    color: var(--amber);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }
  .ctx-link:hover {
    text-decoration: underline;
  }
  .ai-messages {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .ai-empty {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding-top: 6px;
  }
  .ai-empty-lead {
    margin: 0;
    font-size: 12.5px;
    line-height: 1.55;
    color: var(--muted);
  }
  .quick-prompts {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .quick-btn {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    text-align: left;
    background: var(--panel);
    border: 1px solid var(--border);
    color: var(--text);
    border-radius: var(--r-sm);
    padding: 8px 12px;
    font-size: 12px;
    line-height: 1.45;
    cursor: pointer;
    transition: border-color 140ms var(--ease-out);
  }
  .quick-btn:hover {
    border-color: var(--amber);
  }
  .chat-msg {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .chat-meta {
    display: flex;
    align-items: center;
    justify-content: space-between;
    font-size: 11px;
    color: var(--muted);
  }
  .chat-meta code {
    font-size: 10px;
  }
  .chat-bubble {
    padding: 9px 11px;
    border-radius: 8px;
    font-size: 12.5px;
    line-height: 1.55;
    word-break: break-word;
  }
  .chat-msg.user .chat-bubble {
    background: rgba(245, 158, 11, 0.14);
    border: 1px solid rgba(245, 158, 11, 0.35);
    color: var(--text);
  }
  .chat-msg.assistant .chat-bubble {
    background: var(--panel);
    border: 1px solid var(--border);
  }
  .user-text {
    white-space: pre-wrap;
  }
  .thinking {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--muted);
  }
  .ai-composer {
    border-top: 1px solid var(--border);
    padding: 10px 12px;
    background: var(--panel);
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex-shrink: 0;
  }
  .ai-composer textarea {
    resize: none;
    font-size: 12.5px;
    line-height: 1.45;
    min-height: 54px;
  }
  .composer-foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .hint-xs {
    font-size: 11px;
    font-family: var(--mono);
  }
</style>
