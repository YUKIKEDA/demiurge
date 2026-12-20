<script lang="ts">
  // @relation(SPEC-019)
  // @relation(SPEC-020)
  import type { AdminStatus } from '../../lib/api';
  import Icon from '../Icon.svelte';

  interface Props {
    adminStatus: AdminStatus;
    adminBusy: boolean;
    activeTab: 'github' | 'copilot';
    showLoginBox?: boolean;
    onLogin: (token: string) => Promise<boolean>;
    onLogout: () => Promise<void>;
  }

  let {
    adminStatus,
    adminBusy,
    activeTab,
    showLoginBox = $bindable(false),
    onLogin,
    onLogout,
  }: Props = $props();

  let adminTokenInput = $state('');

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    const ok = await onLogin(adminTokenInput);
    if (ok) {
      adminTokenInput = '';
      showLoginBox = false;
    }
  }
</script>

<!-- Persistent Role & Admin Login Bar (visible across both GitHub & Copilot tabs) -->
<div class="admin-role-bar {adminStatus.can_manage ? 'is-admin' : ''}" data-testid="admin-auth-gate">
  <div class="admin-role-row">
    <div class="admin-role-info">
      <Icon name="shield-check" size={14} class={adminStatus.can_manage ? 'ico-ok' : 'ico-muted'} />
      {#if adminStatus.can_manage}
        <span>
          現在の権限: <strong class="ico-ok">管理者モード</strong>
          <span class="muted">
            （{adminStatus.auth_method === 'proxy_sso' ? `SSO: ${adminStatus.user || 'admin'}` : 'トークン認証'}・監査ログ記録対象）
          </span>
        </span>
      {:else}
        <span>
          現在の権限: <strong>一般ユーザー</strong>
          <span class="muted">（監視リポジトリ・チーム共通AIの変更には管理者ログインが必要）</span>
        </span>
      {/if}
    </div>
    <div class="admin-role-actions">
      {#if adminStatus.can_manage && adminStatus.auth_method === 'token'}
        <button type="button" class="btn ghost small" disabled={adminBusy} onclick={onLogout}>
          管理者ログアウト
        </button>
      {:else if !adminStatus.can_manage}
        <button
          type="button"
          class="btn secondary small"
          onclick={() => (showLoginBox = !showLoginBox)}
          data-testid="toggle-admin-login-btn"
        >
          <Icon name="shield-check" size={13} />
          {showLoginBox ? '閉じる' : '管理者ログイン'}
        </button>
      {/if}
    </div>
  </div>

  {#if !adminStatus.can_manage && (showLoginBox || (adminStatus.configured && activeTab === 'github'))}
    <div class="admin-login-drawer">
      {#if adminStatus.configured}
        <p class="muted scope-note mt-0">
          {#if adminStatus.bootstrap_token}
            サーバー起動時のターミナルに表示された <strong>管理者ログイン用トークン</strong>（<code>demi_adm_...</code>）を入力してください。固定する場合は環境変数 <code>DEMI_ADMIN_TOKEN</code> を設定します。
          {:else}
            サーバー起動時に設定した <code>DEMI_ADMIN_TOKEN</code>（または <code>demi.yaml</code> の <code>admin_token</code>）を入力してください。
          {/if}
        </p>
        <form class="admin-login-form" onsubmit={handleSubmit}>
          <input
            type="password"
            bind:value={adminTokenInput}
            placeholder={adminStatus.bootstrap_token ? '起動ログの管理者トークン (demi_adm_...)' : '管理者トークン (DEMI_ADMIN_TOKEN)'}
            aria-label="管理者トークン"
            autocomplete="off"
            data-testid="admin-token-input"
          />
          <button type="submit" class="btn small" disabled={adminBusy || !adminTokenInput.trim()}>
            <Icon name="shield-check" size={13} />
            {adminBusy ? '認証中...' : '管理者として認証'}
          </button>
        </form>
      {:else if adminStatus.proxy_enabled}
        <p class="muted scope-note mt-0">
          SSO ユーザー（<code>{adminStatus.user || '未認証'}</code>）には管理者ロールが付与されていません。リバースプロキシ経由の管理者グループ（<code>DEMI_ADMIN_GROUPS</code> / <code>DEMI_ADMIN_USERS</code>）でアクセスしてください。
        </p>
      {:else}
        <p class="muted scope-note mt-0">
          管理者ログインを有効にするには、サーバーを <code>DEMI_ADMIN_TOKEN=任意トークン ./demi</code> で起動するか、社内リバースプロキシ SSO（<code>DEMI_AUTH_PROXY_ENABLED=true</code>）を設定してください。
        </p>
      {/if}
    </div>
  {/if}
</div>

<style>
  .admin-role-bar {
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg);
    padding: 9px 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .admin-role-bar.is-admin {
    border-color: rgba(63, 185, 80, 0.4);
    background: rgba(63, 185, 80, 0.06);
  }
  .admin-role-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .admin-role-info {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: var(--text-sm);
    line-height: 1.4;
  }
  .admin-role-actions {
    flex-shrink: 0;
  }
  .admin-login-drawer {
    border-top: 1px solid var(--border);
    padding-top: 8px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .admin-login-form {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
  }
  .scope-note {
    margin: 0;
    font-size: var(--text-xs);
    line-height: 1.45;
  }
</style>
