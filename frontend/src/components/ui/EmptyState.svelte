<script lang="ts">
  // @relation(SPEC-020)
  interface Props {
    message: string;
    compact?: boolean;
    card?: boolean;
  }

  let { message, compact = false, card = true }: Props = $props();
</script>

<div class="ui-empty-state {card ? 'card' : ''} {compact ? 'compact' : ''}">
  {message}
</div>

<style>
  .ui-empty-state {
    padding: 28px;
    text-align: center;
    color: var(--muted);
    font-size: var(--text-sm);
  }
  .ui-empty-state.compact {
    padding: 16px 8px;
    font-size: var(--text-xs);
  }
</style>
