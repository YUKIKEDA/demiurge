<script lang="ts">
  import CircleDashed from "@lucide/svelte/icons/circle-dashed";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChartNoAxesCombined from "@lucide/svelte/icons/chart-no-axes-combined";
  import { comparison, verification, type Activity } from "./model";
  import CheckCircle2 from "@lucide/svelte/icons/circle-check-big";
  let { a }: { a: Activity } = $props();
  let index = $state(2);
  let comp = $derived(comparison(index));
</script>

<h2>
  受け入れ条件 <span class="dim">{a.passed} / {a.criteria.length} 合格</span>
</h2>
<p>
  模擬結果 · {a.approved ? "承認版" : "提案"} v{a.revision}　条件を開いて根拠を表示
</p>
<div class="card list">
  {#each a.criteria as c, i}
    <details>
      <summary>
        {#if i < a.passed}<CheckCircle2 class="green" />{:else}<CircleDashed
            class="orange"
          />{/if}<span class="grow">
          AC-{String(i + 1).padStart(2, "0")}　{c}
        </span>{i < a.passed ? "合格" : "未検証"}
        <ChevronDown size={15} />
      </summary>
      <div class="detail">
        期待結果　{c}<br />
        {#if i < a.passed}対象　{a.id} v{a.revision} · commit demo-{a.revision}a3<br
          />実行　RUN-{i + 1} · ローカル検証環境 · {a.agent}（モック）<br
          />記録　{a.id === "CHANGE-003"
            ? i === 0
              ? "表示件数 10 件"
              : "10万件で p95 342ms"
            : "シナリオ " + (i + 1) + " で期待結果との一致を確認"} · PASS
        {:else}対象版に対応する実行記録がありません。{a.approved
            ? "確認手順を実施し、結果を登録してください。"
            : "承認後に対象版を固定して検証します。"}{/if}
      </div>
    </details>
  {:else}<p class="empty">変更内容から条件を追加してください。</p>{/each}
</div>
{#if a.id === "CHANGE-001"}
  <h2 class="space">旧版と新しい判定の比較</h2>
  <p>
    独立した試験例 ·
    同じ入力で、認証ロックの2条件を比較します。上の活動の合格数には含みません。
  </p>
  <select class="field" aria-label="比較ケース" bind:value={index}>
    {#each verification as v, i}<option value={i}>{v[0]}</option>{/each}
  </select>
  <div class="compare">
    <div>旧版<strong>{verification[index][1]}</strong></div>
    <div>新しい判定<strong>{verification[index][2]}</strong></div>
  </div>
  <p>{verification[index][3]}</p>
  {#each [comp.a, comp.b] as v, j}
    <details class="card">
      <summary>
        <span class="grow">
          {j ? "B　解除時間の確認" : "A　5回目でロック"}
        </span>{v}<ChevronDown />
      </summary>
      <div class="detail">
        対象　認証仕様 {index === 3 ? "v2" : "v1"} · mock-7c8<br />
        {#if v === "合格"}テスト {j ? "TestUnlock" : "TestLock"} · PASS · {j
            ? "10分後に解除を確認"
            : "5回目でロックを確認"}
        {:else if v === "未実施"}実行記録なし。{j
            ? "10分後に解除されるか"
            : "4回目ではロックされず、5回目でロックされるか"}を確認してください。
        {:else if v === "不適合"}TestUnlock · FAIL · 10分後もロック状態でした。
        {:else if index === 3}旧版はPASS。{j
            ? "解除時間が30分に変わったため、新しい期待値で再実行が必要です。"
            : "新しい版で結果を引き継げるか未確認です。"}
        {:else}仕様単位の TestAuth
          はPASS。個別の条件を確認した証拠がありません。{/if}
      </div>
    </details>
  {/each}
{:else if a.id === "CHANGE-003"}
  <h2 class="space"><ChartNoAxesCombined />業務目標は未達</h2>
  <p>サポート担当者が類似事例を見つけるまでの時間（中央値）</p>
  {#each [["導入前", 180], ["現在", 42], ["目標", 30]] as row}
    <div class="bar">
      <span>{row[0]}</span>
      <div style:width={Number(row[1]) / 3 + "%"}></div>
      {row[1]}秒
    </div>
  {/each}
  <p>
    検索の応答速度は合格しましたが、事例の発見までに目標より12秒長くかかっています。検索語を決める時間も次に観察します。
  </p>
{/if}
