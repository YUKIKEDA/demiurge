<script lang="ts">
  import type { Stage } from "./model";
  let { stage }: { stage: Stage } = $props();
</script>

<span
  class={[
    "badge",
    {
      good: stage === "完了" || stage === "承認済み",
      warn: ["レビュー待ち", "回答待ち", "受入待ち"].includes(stage),
      purple: stage === "検証待ち",
    },
  ]}
>
  <i></i>{stage}
</span>
