<script lang="ts">
  import type { Activity, Stage } from "./model";
  let { a, finished }: { a: Activity; finished: () => void } = $props();
  function change(stage: Stage, log: string) {
    a.stage = stage;
    a.log.push(log);
  }
  $effect(() => {
    if (a.stage !== "実装中") return;
    const next = a.step + 1;
    const id = setTimeout(() => {
      a.step = next;
      if (next === 2) change("回答待ち", "対象版の確認を依頼");
      if (next === 4) {
        a.passed = 1;
        change(
          a.criteria.length === 1 ? "受入待ち" : "検証待ち",
          "AC-01 の模擬結果を取得",
        );
        finished();
      }
    }, 1600);
    return () => clearTimeout(id);
  });
</script>
