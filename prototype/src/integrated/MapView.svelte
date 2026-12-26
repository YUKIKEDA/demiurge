<script>
  import {
    links,
    context,
    steps,
    need,
    goals,
    children,
    questions,
    sources,
    observations,
    baseline,
    current,
    related,
    score,
  } from "./model.js";
  let { db, i, open, showQ, consult } = $props();
  let zoom = $state(1),
    positions = $state({}),
    drag,
    chosen = $derived("SP-" + i);
  let nodes = $derived.by(() => {
    const a = need(i),
      n = steps[i][0],
      num = n.slice(1),
      out = [];
    function add(id, label, x, y, from = "", go = null) {
      out.push({ id, label, x, y, from, go });
    }
    add(a[0], goals[a[0]][0], 24, 24);
    add(n, a[2], 24, 148, a[0]);
    add("F-" + num, a[5], 24, 272, n);
    add("UF-" + num, a[6], 246, 148, "F-" + num);
    add("REQ-" + num, context(db, i)[4], 246, 272, "UF-" + num);
    children(n).forEach((j, k) => {
      let y = 24 + k * 126,
        b = baseline(db, j),
        w = current(db, j);
      add("SP-" + j, b[0], 474, y, "REQ-" + num, () => open(j));
      add("AC-" + j, b[1], 700, y, "SP-" + j, () => open(j));
      add(
        "検証 " + j,
        w
          ? w.id + " 模擬 " + score(w)
          : observations(j)
              .map((e) => e[0] + " " + e[2])
              .join("、") || "実装未紐付け・未判定",
        926,
        y,
        "AC-" + j,
        () => open(j),
      );
    });
    questions(i).forEach((q, k) =>
      add(
        "Q" + q,
        sources[q][0],
        24 + 223 * k,
        Math.max(420, children(n).length * 126 + 24),
        "SP-" + i,
        () => showQ(q),
      ),
    );
    links(db, i).forEach((j, k) =>
      add("影響 " + j, need(j)[5], 1150, 24 + k * 126, "AC-" + i, () =>
        open(j, "関係図"),
      ),
    );
    return out.map((v) => ({ ...v, ...positions[v.id] }));
  });
  let node = $derived(nodes.find((v) => v.id === chosen));
  function move(e) {
    if (!drag) return;
    positions[drag.id] = {
      x: Math.max(0, drag.x + (e.clientX - drag.cx) / zoom),
      y: Math.max(0, drag.y + (e.clientY - drag.cy) / zoom),
    };
  }
</script>

<svelte:window onpointermove={move} onpointerup={() => (drag = null)} />
<div class="bar">
  <button onclick={() => (zoom = Math.max(0.45, zoom - 0.1))}>
    −
  </button>{Math.round(100 * zoom)}%<button
    onclick={() => (zoom = Math.min(1.6, zoom + 0.1))}
  >
    ＋
  </button><button
    onclick={() => {
      positions = {};
      zoom = 1;
    }}
  >
    整列
  </button><button onclick={() => consult()}>
    影響関係の変更を提案
  </button><small>ドラッグで移動 ・ 選択で全文 ・ ダブルクリックで参照</small>
</div>
<div class="canvas">
  <div style:transform={"scale(" + zoom + ")"}>
    <svg width="100%" height="100%">
      {#each nodes.filter((v) => v.from) as v}
        {const p = $derived(nodes.find((t) => t.id === v.from))}
        {const down = $derived(p.x === v.x || v.id.startsWith("Q"))}
        {const x = $derived(p.x + (down ? 94 : 188))}{const y = $derived(
          p.y + (down ? 102 : 51),
        )}
        {const end = $derived(v.x + (down ? 94 : 0))}{const bottom = $derived(
          v.y + (down ? 0 : 51),
        )}
        <path
          class={[{ lit: chosen === v.id || chosen === v.from }]}
          d={v.id.startsWith("Q") && !positions[v.id] && !positions[p.id]
            ? "M" +
              p.x +
              " " +
              (p.y + 51) +
              " H452 V" +
              (bottom - 14) +
              " H" +
              end +
              " V" +
              bottom
            : "M" +
              x +
              " " +
              y +
              " C " +
              (down ? x : (x + end) / 2) +
              " " +
              (down ? (y + bottom) / 2 : y) +
              " " +
              (down ? end : (x + end) / 2) +
              " " +
              (down ? (y + bottom) / 2 : bottom) +
              " " +
              end +
              " " +
              bottom}
        />
      {/each}
    </svg>
    {#each nodes as v}<button
        class={["node", { lit: chosen === v.id }]}
        style:left={v.x + "px"}
        style:top={v.y + "px"}
        onpointerdown={(e) => (drag = { ...v, cx: e.clientX, cy: e.clientY })}
        onclick={() => (chosen = v.id)}
        ondblclick={() => v.go?.()}
      >
        <b>{v.id}</b><span>{v.label}</span>
      </button>{/each}
  </div>
</div>
<div class="inspect">
  <b>{chosen}</b>　{node.label}{#if node.go}<button onclick={node.go}>
      開く ↗
    </button>{/if}
  <div class="line">
    <small>判断を共有</small>{#each related(i) as j}<button
        title={need(j)[5]}
        onclick={() => open(j, "関係図")}
      >
        SP-{j}
      </button>{/each}
  </div>
</div>
