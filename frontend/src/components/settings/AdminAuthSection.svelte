<script lang="ts">
  // @relation(SPEC-019)
  // @relation(SPEC-020)
  import type { AdminStatus } from '../../lib/api';
  import Icon from '../Icon.svelte';

  interface Props {
    adminStatus: AdminStatus;
    adminBusy: boolean;
    onLogin: (token: string) => Promise<boolean>;
    onLogout: () => Promise<void>;
  }

  let { adminStatus, adminBusy, onLogin, onLogout }: Props = $props();

  let adminTokenInput = $state('');

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    const ok = await onLogin(adminTokenInput);
    if (ok) {
      adminTokenInput = '';
    }
  }
</script>

<div class="pane-head">
  <h4 class="pane-title">管理者認証</h4>
  <p class="pane-desc">監視リポジトリやチーム共通 AI の設定変更は管理者権限で保護されます。</p>
</div>

<div class="admin-panel" data-testid="admin-auth-gate">
  <div class="admin-status-row">
    <div class="admin-status-copy">
      <Icon name="shield-check" size={16} class={adminStatus.can_manage ? 'ico-ok' : 'ico-muted'} />
      <div>
        <div class="admin-role-label" data-testid={adminStatus.can_manage ? 'admin-mode-badge' : undefined}>
          {adminStatus.can_manage ? '管理者モードで認証中' : '閲覧モード（一般ユーザー）'}
        </div>
        <div class="admin-role-sub">
          {#if adminStatus.can_manage}
            {adminStatus.auth_method === 'proxy_sso'
              ? `SSO: ${adminStatus.user || 'admin'} · 監査ログ記録対象`
              : 'トークン認証済 · 監査ログ記録対象'}
          {:else}
            個人 AI 接続はログイン不要で利用できます。
          {/if}
        </div>
      </div>
    </div>
    {#if adminStatus.can_manage && adminStatus.auth_method === 'token'}
      <button type="button" class="btn secondary small" disabled={adminBusy} onclick={onLogout}>
        管理者ログアウト
      </button>
    {/if}
  </div>

  {#if !adminStatus.can_manage}
    <div class="admin-form-section">
      {#if adminStatus.configured}
        <p class="muted scope-note">
          {#if adminStatus.bootstrap_token}
            サーバー起動時のターミナルに表示された管理者トークン（<code>demi_adm_...</code>）を入力してください。
          {:else}
            サーバー起動時に設定した <code>DEMI_ADMIN_TOKEN</code>（または <code>demi.yaml</code> の <code>admin_token</code>）を入力してください。
          {/if}
        </p>
        <form class="admin-login-form" onsubmit={handleSubmit}>
          <input
            type="password"
            bind:value={adminTokenInput}
            placeholder={adminStatus.bootstrap_token ? 'demi_adm_...' : 'DEMI_ADMIN_TOKEN'}
            aria-label="管理者トークン"
            autocomplete="off"
            data-testid="admin-token-input"
          />
          <button type="submit" class="btn" disabled={adminBusy || !adminTokenInput.trim()}>
            {adminBusy ? '認証中...' : '管理者として認証'}
          </button>
        </form>
      {:else if adminStatus.proxy_enabled}
        <p class="muted scope-note">
          SSO ユーザー（<code>{adminStatus.user || '未認証'}</code>）には管理者ロールが付与されていません。リバースプロキシ経由の管理者グループ設定を確認してください。
        </p>
      {:else}
        <p class="muted scope-note">
          管理者ログインを有効にするには、サーバーを <code>DEMI_ADMIN_TOKEN</code> 付きで起動するか、リバースプロキシ SSO を有効化してください。
        </p>
      {/if}
    </div>
  {/if}
</div>

<style>
  .pane-head {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .pane-title {
    margin: 0;
    font-size: var(--text-md);
    font-weight: 600;
    color: var(--text);
  }
  .pane-desc {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--muted);
  }
  .admin-panel {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 16px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
  }
  .admin-status-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }
  .admin-status-copy {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .admin-role-label {
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--text);
  }
  .admin-role-sub {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .admin-form-section {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding-top: 14px;
    border-top: 1px solid var(--border);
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
    line-height: 1.5;
  }
</style>
