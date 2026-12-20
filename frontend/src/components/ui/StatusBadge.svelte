<script lang="ts">
  // @relation(SPEC-020)
  import type { ComponentProps, Snippet } from 'svelte';
  import Icon from '../Icon.svelte';

  export type BadgeTone = 'ok' | 'warn' | 'danger' | 'info' | 'neutral' | 'open' | 'closed' | 'not-planned';
  type BadgeIconName = ComponentProps<typeof Icon>['name'];

  interface Props {
    tone?: BadgeTone;
    icon?: BadgeIconName;
    iconSize?: number;
    testId?: string;
    children: Snippet;
  }

  let { tone = 'neutral', icon, iconSize = 12, testId, children }: Props = $props();

  let isIssueState = $derived(tone === 'open' || tone === 'closed' || tone === 'not-planned');
</script>

<span class={isIssueState ? `ui-state-badge ${tone}` : `badge ${tone}`} data-testid={testId}>
  {#if icon}
    <Icon name={icon} size={iconSize} />
  {/if}
  {@render children()}
</span>

<style>
  .ui-state-badge {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--text-xs);
    font-weight: 500;
    padding: 2px 8px;
    border-radius: var(--r-sm);
  }
  .ui-state-badge.open {
    color: var(--ok);
    background: rgba(76, 195, 138, 0.12);
    border: 1px solid rgba(76, 195, 138, 0.28);
  }
  .ui-state-badge.closed {
    color: var(--text-sec);
    background: rgba(238, 240, 245, 0.06);
    border: 1px solid var(--border-strong);
  }
  .ui-state-badge.not-planned {
    color: var(--muted);
    background: var(--bg);
    border: 1px solid var(--border);
  }
</style>
