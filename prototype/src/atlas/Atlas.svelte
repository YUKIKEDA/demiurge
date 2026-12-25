<script lang="ts">
  import { tick } from "svelte";
  import Search from "@lucide/svelte/icons/search";
  import Layers from "@lucide/svelte/icons/layers";
  import Panel from "@lucide/svelte/icons/panel-left";
  import Sparkles from "@lucide/svelte/icons/sparkles";
  import Arrow from "@lucide/svelte/icons/arrow-right";
  import Right from "@lucide/svelte/icons/chevron-right";
  import Down from "@lucide/svelte/icons/chevron-down";
  import Flag from "@lucide/svelte/icons/flag";
  import Box from "@lucide/svelte/icons/box";
  import Route from "@lucide/svelte/icons/route";
  import Target from "@lucide/svelte/icons/target";
  import Shield from "@lucide/svelte/icons/shield-check";
  import History from "@lucide/svelte/icons/history";
  import Book from "@lucide/svelte/icons/book-open";
  import X from "@lucide/svelte/icons/x";
  import Check from "@lucide/svelte/icons/circle-check";
  import Clock from "@lucide/svelte/icons/clock-3";
  import Alert from "@lucide/svelte/icons/circle-alert";
  import Filter from "@lucide/svelte/icons/list-filter";
  import Map from "@lucide/svelte/icons/network";
  import Users from "@lucide/svelte/icons/users";
  import Code from "@lucide/svelte/icons/code-xml";
  import Peaks from "./Peaks.svelte";
  import {
    goals,
    features,
    flows,
    rows,
    links,
    modes,
    filters,
    mission,
    matches,
    ratio,
    type Row,
    type Goal,
    type Feature,
    type Flow,
  } from "./product";
  import { decisions, search } from "../library";
  import "./atlas.css";
  const icons = [Target, Shield, History];
  const lenses = [Map, Box, Users, Route, Code, Shield, Book];
  const title = "プロダクトマップ";
  type Location = {
    mode: number;
    g?: Goal;
    f?: Feature;
    u?: Flow;
    r?: Row;
    q?: string;
    filter: string;
  };
  const root: Location = { mode: 0, filter: "すべて" };
  let loc = $state.raw<Location>(root);
  let stack = $state.raw<Location[]>([]);
  let tree = $state(innerWidth > 1020),
    fold = $state<string[]>([]);
  let dlg: HTMLDialogElement;
  let ai = $state(false),
    query = $state(""),
    within = $state(false),
    kind = $state("すべて"),
    status = $state("すべて");
  let chat = $state<
    Record<string, { ask: string; reply: string; target?: number }[]>
  >({});
  let ledger = $state("");
  let scope = $derived(
    rows.filter(
      (r) =>
        (!loc.g || r.g === loc.g) &&
        (!loc.f || r.f === loc.f) &&
        (!loc.u || r.u === loc.u) &&
        (!loc.r || r === loc.r) &&
        (!loc.q || r.f.q === loc.q),
    ),
  );
  let shown = $derived(scope.filter((r) => matches(r, loc.filter)));
  let decision = $derived(decisions.find((d) => d.id === loc.q));
  let current = $derived(
    decision?.id ??
      loc.r?.spec ??
      loc.u?.name ??
      loc.f?.name ??
      loc.g?.name ??
      (loc.mode ? modes[loc.mode] : title),
  );
  let context = $derived(current + " " + loc.filter);
  let map = $derived(!loc.mode && !loc.q && !loc.u);
  function go(next: Location, remember = true) {
    if (remember) stack = [...stack, loc];
    loc = next;
    fold = fold.filter((n) => n !== loc.g?.name && n !== loc.f?.name);
    dlg?.close();
    if (innerWidth <= 1020) tree = false;
    tick().then(() => document.querySelector("main")?.scrollTo(0, 0));
  }
  function jump(r: Row) {
    go({ ...root, g: r.g, f: r.f, u: r.u, r });
  }
  function flow(u: Flow) {
    const { g, f } = rows.find((r) => r.u === u)!;
    go({ ...root, g, f, u });
  }
  function toggle(n: string) {
    fold = fold.includes(n) ? fold.filter((x) => x !== n) : [...fold, n];
  }
  function modal(converse: boolean) {
    ai = converse;
    query = "";
    within = !!(loc.g || loc.q);
    kind = "すべて";
    status = "すべて";
    dlg.showModal();
    tick().then(() => dlg.querySelector("input")?.focus());
  }
  const types = [
    "ゴール",
    "機能",
    "フロー",
    "仕様",
    "受け入れ条件",
    "実装",
    "検証",
  ];
  function path(r: Row) {
    return [r.g.name, r.f.name, r.u.name].join(" › ");
  }
  function find(text: string) {
    const inferred = text
      .match(
        /(?:^|に関する|について|の|\s)(未検証|未実装|失敗|合格)(?=の|は|[？?]|\s|$)/,
      )
      ?.slice(1);
    const selectedStatus = inferred?.[0] ?? status;
    const selectedType = inferred
      ? (types.find((t) => text.includes("の" + t)) ?? kind)
      : kind;
    const words = inferred
      ? text
          .replace(inferred[0], " ")
          .replace(/に関する|について|を探して|を教えて|[？?]/g, " ")
          .replace("の" + selectedType, " ")
          .replace(/の\s+/g, " ")
          .replace(/(の|は)\s*$/, "")
      : text;
    const terms = words.toLowerCase().trim().split(/\s+/);
    const pool = (within ? scope : rows).filter((r) =>
      matches(r, selectedStatus),
    );
    const hits: {
      name: string;
      trail: string;
      type: string;
      open: () => void;
    }[] = [];
    function add(
      type: string,
      name: string,
      trail: string,
      more: string,
      open: () => void,
    ) {
      if (
        (selectedType === "すべて" || selectedType === type) &&
        terms.every((w) =>
          /^(q|ac-|t-|s-)\d+$/.test(w)
            ? name.toLowerCase().split(" ")[0] === w
            : (name + " " + trail + " " + more).toLowerCase().includes(w),
        ) &&
        !hits.some(
          (h) => h.type === type && h.name === name && h.trail === trail,
        )
      )
        hits.push({ type, name, trail, open });
    }
    for (const r of pool) {
      const { g, f, u } = r;
      const trail = path(r);
      add(types[0], g.name, "Demiurge", g.measure, () => go({ ...root, g }));
      add(types[1], f.name, g.name, f.why, () => go({ ...root, g, f }));
      add(
        types[2],
        u.name,
        g.name + " › " + f.name,
        u.role + " " + u.branch,
        () => flow(u),
      );
      const terms = [
        r.status,
        r.step.join(" "),
        r.code,
        r.test,
        r.ac,
        r.spec,
        u.role,
      ].join(" ");
      add(types[3], r.spec + " " + r.step[1], trail, terms, () => jump(r));
      add(types[4], r.ac + " " + r.step[2], trail, terms, () => jump(r));
      if (r.code) add(types[5], r.code, trail, terms, () => jump(r));
      add(types[6], r.test + " " + r.status, trail, terms, () => jump(r));
    }
    if (selectedStatus === "すべて")
      for (const d of search(text))
        if (!within || scope.some((r) => r.f.q === d.id) || loc.q === d.id)
          add("判断", d.id + " " + d.title, d.round, text, () =>
            go({ ...root, q: d.id }),
          );
    return hits;
  }
  let results = $derived(!ai ? find(query) : []);
  function ask(text: string) {
    if (!text.trim()) return;
    let target: Row | undefined;
    let reply = "";
    const gap = /未実装|未検証|失敗/.exec(text)?.[0];
    const pool = scope.filter((r) => matches(r, loc.filter));
    const keyword = text.match(
      /(.+?)(?:に関する|についての|の未検証|の未実装)/,
    )?.[1];
    const candidate = pool.filter(
      (r) =>
        (!keyword ||
          [path(r), r.step.join(" "), r.code].some((v) =>
            v.includes(keyword),
          )) &&
        (gap ? matches(r, gap) : r.status !== "合格"),
    );
    const focus = candidate.find((r) =>
      [r.g.name, r.f.name, r.u.name, r.code, r.test, r.ac].some(
        (n) => n && text.includes(n),
      ),
    );
    if (decision) reply = decision.title + "。" + decision.why + "。";
    else if (/なぜ|目的|何のため/.test(text)) {
      reply = loc.f
        ? "「" + loc.g?.name + "」が目的です。" + loc.f.why
        : loc.g
          ? loc.g.measure
          : mission;
    } else if (/成果|達成/.test(text)) {
      reply = loc.g
        ? "成果は未評価です。確認する問いは「" + loc.g.measure + "」です。"
        : "成果は全ゴールで未評価です。ゴールを選んで評価方法を確認できます。";
    } else if (/例外|分岐/.test(text) && loc.u) {
      reply = loc.u.branch;
    } else if (/根拠|証拠/.test(text) && loc.r) {
      target = loc.r;
      reply = evidence(loc.r);
    } else if (gap || /残|次|状況|未合格/.test(text)) {
      target = focus ?? candidate[0];
      reply = target
        ? (focus
            ? ""
            : (gap ?? "未合格") +
              "は " +
              candidate.length +
              " / " +
              scope.length +
              " 条件です。") +
          "「" +
          target.u.name +
          "」の「" +
          target.step[2] +
          "」は" +
          target.status +
          "です。" +
          next(target)
        : "この範囲に該当する条件はありません。仕様の合格だけでは目的の達成は判断できません。";
    }
    if (!reply)
      reply =
        "この試作で回答できるのは目的、成果、未検証、失敗、選択中のフローの例外と条件の根拠です。";
    chat[context] = [
      ...(chat[context] ?? []),
      { ask: text, reply, target: target?.n },
    ];
    query = "";
    tick().then(() => dlg.querySelector(".messages")?.scrollTo(0, 1e6));
  }
  function next(r: Row) {
    return {
      未実装: "まず対象の処理を実装します。",
      未検証: "対象版で試験を実行してください。",
      失敗: "矛盾する条件が警告なしで通過しました。判定処理を確認してください。",
      合格: "対応する試験で期待結果と一致しました。",
    }[r.status];
  }
  function evidence(r: Row) {
    return r.status === "合格"
      ? "v1 で実行。期待結果と一致。"
      : r.status === "失敗"
        ? "v1 で実行。矛盾する条件を見落とした。"
        : "v1 の実行記録なし。";
  }
</script>

<svelte:window
  onresize={() => {
    if (innerWidth <= 1020) tree = false;
  }}
  onkeydown={(e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      modal(false);
    }
    if (e.key === "Escape" && innerWidth <= 1020) tree = false;
  }}
/>
{#snippet badge(r: Row)}
  <span class={["badge", r.status]}>
    {#if r.status === "合格"}<Check />{:else if r.status === "失敗"}<Alert
      />{:else}<Clock />{/if}{r.status}
  </span>
{/snippet}
{#snippet score(set: Row[])}
  <span class="score" title="合格した受け入れ条件 / 全条件">
    <span class="meter">
      {#each set as r}<i class={r.status}></i>{/each}
    </span>{ratio(set)}
  </span>
{/snippet}
{#snippet leaf(u: Flow)}
  {#each [rows.filter((r) => r.u === u)] as set}
    <button class="leaf" onclick={() => flow(u)}>
      <Route /><span>{u.name}</span><small>{ratio(set)}</small><Right />
    </button>{/each}
{/snippet}
{#snippet record(r: Row, label: string)}
  <button class="record" onclick={() => jump(r)}>
    <span><small>{path(r)}</small>{label}</span>{@render badge(r)}<Right />
  </button>
{/snippet}
<header>
  <button class="brand" onclick={() => go(root)}>
    <svg width="32" height="32" viewBox="0 0 32 32" aria-hidden="true">
      <path fill="#118776" d="M2 9L16 1L30 9L16 17Z" /><path
        fill="#12434b"
        d="M2 12L14.5 19V31L2 24Z"
      /><path fill="#36bba0" d="M30 12L17.5 19V31L30 24Z" />
    </svg>Demiurge
  </button>
  <button class="square" aria-label="構成ツリー" onclick={() => (tree = !tree)}>
    <Panel />
  </button>
  <button class="search" onclick={() => modal(false)}>
    <Search /><span>ゴール、機能、仕様、コードを検索</span><kbd>⌘ K</kbd>
  </button>
  <small class="sample">試用データ · v1</small>
  <button class="primary" onclick={() => modal(true)}>
    <Sparkles />AIに相談
  </button>
</header>
<div class="body">
  {#if tree}
    <button
      class="shade"
      aria-label="ツリーを閉じる"
      onclick={() => (tree = false)}
    ></button>
    <aside>
      <div class="asideTitle">
        プロダクト構成<button
          aria-label="すべて開閉"
          onclick={() => (fold = fold.length ? [] : goals.map((g) => g.name))}
        >
          <Layers />
        </button>
      </div>
      <button
        class={["home", { active: map && !loc.g }]}
        onclick={() => go(root)}
      >
        <Map />全体マップ
      </button>
      {#each goals as g, j}
        <div class={"group c" + j}>
          <div class="treeLine">
            <button
              aria-label={g.name + "を開閉"}
              onclick={() => toggle(g.name)}
            >
              {#if fold.includes(g.name)}<Right />{:else}<Down />{/if}
            </button><button
              class={["", { active: g === loc.g && !loc.f }]}
              onclick={() => go({ ...root, g })}
            >
              <i></i>{g.name}<small>
                {ratio(rows.filter((r) => r.g === g))}
              </small>
            </button>
          </div>
          {#if !fold.includes(g.name)}
            {#each g.features as f}
              <div class="indent">
                <div class="treeLine">
                  <button
                    aria-label={f.name + "のフロー"}
                    onclick={() => toggle(f.name)}
                  >
                    {#if fold.includes(f.name) !== (loc.f === f)}<Down
                      />{:else}<Right />{/if}
                  </button><button
                    class={["", { active: loc.f === f && !loc.u }]}
                    onclick={() => go({ ...root, g, f })}
                  >
                    {f.name}<small>
                      {ratio(rows.filter((r) => r.f === f))}
                    </small>
                  </button>
                </div>
                {#if fold.includes(f.name) !== (loc.f === f)}
                  {#each f.flows as u}<button
                      class={["sub", { active: loc.u === u }]}
                      onclick={() => flow(u)}
                    >
                      <Route />{u.name}
                    </button>{/each}
                {/if}
              </div>
            {/each}
          {/if}
        </div>
      {/each}
      <hr />
      <div class="asideTitle">別の視点から探す</div>
      {#each modes.slice(1) as m, i}
        {#each [lenses[i + 1]] as Icon}
          <button
            class={["lens", { active: loc.mode === i + 1 }]}
            onclick={() => go({ ...root, mode: i + 1 })}
          >
            <Icon />{m}{#if i === 5}<small>{decisions.length}</small>{/if}
          </button>{/each}
      {/each}
    </aside>
  {/if}
  <main>
    <div class="wrap">
      {#if loc.g || loc.mode || loc.q}
        <nav>
          <button
            disabled={!stack.length}
            onclick={() => {
              go(stack.at(-1) ?? root, false);
              stack = stack.slice(0, -1);
            }}
          >
            戻る
          </button>
          <button onclick={() => go(root)}>全体マップ</button>
          {#if loc.g}<Right /><button onclick={() => go({ ...root, g: loc.g })}>
              {loc.g.name}
            </button>{/if}
          {#if loc.f}<Right /><button
              onclick={() => go({ ...root, g: loc.g, f: loc.f })}
            >
              {loc.f.name}
            </button>{/if}
          {#if loc.u}<Right /><button onclick={() => flow(loc.u!)}>
              {loc.u.name}
            </button>{/if}
          {#if loc.q}<Right /><button onclick={() => go({ ...root, mode: 6 })}>
              判断台帳
            </button>{/if}
        </nav>
      {/if}
      <div class="heading">
        <h1>{current}</h1>
        {#if !loc.r && !loc.q && loc.mode !== 6}
          <label class="filter">
            <Filter /><select
              aria-label="検証状態"
              value={loc.filter}
              onchange={(e) => go({ ...loc, filter: e.currentTarget.value })}
            >
              {#each filters as s}<option value={s}>
                  {s === "すべて" ? "すべての状態" : s}
                </option>{/each}
            </select>
          </label>
        {/if}
      </div>
      {#if map && !loc.g}
        <div class="hero">
          <Peaks />
          <div>
            <strong><Flag />プロダクトの目的</strong>
            <h2>人間の意図を、<br />検証可能なソフトウェアとして実現する。</h2>
          </div>
        </div>
      {:else if loc.g && !loc.u}
        <p class="intro">{loc.f?.why ?? mission}</p>
        <div class="outcome">
          <Target />
          <div><b>成果は未評価</b>　{loc.g.measure}</div>
        </div>
      {/if}
      {#if !decision && loc.mode !== 6 && !loc.r}
        <div class="guide">
          {#if map}<span>
              <Target />ゴール <Right /><Box /> 機能 <Right /><Route /> ユーザーフロー
            </span>{/if}
          <div class="legend">
            条件の合格数 / 全数 {ratio(
              scope,
            )}　{#each ["合格", "未検証", "未実装", "失敗"] as s}<button
                class={["", { marked: loc.filter === s }]}
                onclick={() =>
                  go({ ...loc, filter: loc.filter === s ? "すべて" : s })}
              >
                <i class={s}></i>{s}
              </button>{/each}
          </div>
        </div>
        {#if loc.filter !== "すべて"}<button
            class="clear"
            onclick={() => go({ ...loc, filter: "すべて" })}
          >
            {loc.filter}　{shown.length} 件{loc.filter === "未検証"
              ? "（未実装を含む）"
              : ""}<X />
          </button>{/if}
        {#if !shown.length}<p>該当する条件はありません。</p>{/if}
      {/if}
      {#if map}
        <div
          class={[
            "columns",
            { single: !!loc.g, linked: !loc.g && loc.filter === "すべて" },
          ]}
        >
          {#each goals as g, j}
            {#each [icons[j]] as Icon}
              {#if shown.some((r) => r.g === g)}
                <section class={"goal c" + j}>
                  {#if !loc.g}
                    <button class="goalHead" onclick={() => go({ ...root, g })}>
                      <span class="symbol"><Icon /></span><span>
                        <small>ゴール 0{j + 1}　·　成果未評価</small><b>
                          {g.name}
                        </b>
                      </span><Right />
                    </button>
                  {/if}
                  <div class="children">
                    {#each g.features as f}
                      {#if shown.some((r) => r.f === f)}
                        <div class="feature">
                          <button
                            class="feat"
                            onclick={() => go({ ...root, g, f })}
                          >
                            <Box /><b>{f.name}</b>{@render score(
                              rows.filter((r) => r.f === f),
                            )}
                          </button>
                          {#if loc.g}<p>{f.why}</p>{/if}
                          {#each f.flows as u}
                            {#if shown.some((r) => r.u === u)}{@render leaf(
                                u,
                              )}{/if}
                          {/each}
                          {#if loc.g}<button
                              class="text"
                              onclick={() => go({ ...root, q: f.q })}
                            >
                              <Book />判断の背景　{f.q}<Arrow />
                            </button>{/if}
                        </div>
                      {/if}
                    {/each}
                  </div>
                </section>
              {/if}{/each}
          {/each}
        </div>
        {#if !loc.g}<p class="tip">
            <Route
            />フローを選ぶと、各操作の仕様・実装・検証結果を確認できます。
          </p>{/if}
      {:else if loc.r}
        {#each [loc.r] as r}
          <div class="detail">
            <h2>{r.step[1]}</h2>
            {#each [["ユーザー操作", r.step[0]], ["仕様　" + r.spec, r.step[1]], ["受け入れ条件　" + r.ac, r.step[2]], ["実装", r.code || "未実装"], ["検証　" + r.test, evidence(r)]] as line, i}
              <div class="chain">
                <small>{line[0]}</small><strong>
                  {line[1]}
                </strong>{#if i === 4}{@render badge(r)}{/if}
              </div>
            {/each}
            <p>{next(r)}</p>
            <button class="text" onclick={() => go({ ...root, q: r.f.q })}>
              関連する判断　{r.f.q}
              <Arrow />
            </button>
            <button class="text" onclick={() => flow(r.u)}>
              フロー全体へ <Arrow />
            </button>
          </div>{/each}
      {:else if loc.u}
        {#each [loc.u] as u}
          <p class="intro">{u.role}　·　{loc.f?.why}</p>
          <div class="steps">
            <div class="step labels">
              <span>手順</span><span>ユーザー操作</span><span>
                システムの応答
              </span><span>検証</span>
            </div>
            {#each shown as r}
              <button class="step" onclick={() => jump(r)}>
                <b>{r.i + 1}</b><strong>{r.step[0]}</strong><span>
                  {r.step[1]}
                </span>{@render badge(r)}<Right />
              </button>
            {/each}
          </div>
          <div class="outcome"><Route />分岐・例外　{u.branch}</div>
          <h2>受け入れ条件と実装</h2>
          {#each shown as r}{@render record(
              r,
              r.ac + "　" + r.step[2] + "　·　" + (r.code || "実装なし"),
            )}{/each}
          <h2>関連フロー</h2>
          {#each links.filter(([a, b]) => a === u || b === u) as [a, b, reason]}
            <button class="record" onclick={() => flow(a === u ? b : a)}>
              <Route /><span>
                <small>{reason}</small>{(a === u ? b : a).name}
              </span><Right />
            </button>
          {/each}
        {/each}
      {:else if decision}
        <div class="detail">
          <small>Phase 0　/　{decision.round}　·　合意記録</small>
          <h2>{decision.title}</h2>
          <p>{decision.why}</p>
          {#each features.filter((f) => f.q === decision?.id) as f}
            <button
              class="text"
              onclick={() =>
                go({
                  ...root,
                  g: goals.find((g) => g.features.includes(f)),
                  f,
                })}
            >
              関連する機能例　{f.name}<Arrow />
            </button>
          {/each}
        </div>
      {:else if loc.mode === 6}
        <input
          class="ledger"
          placeholder="判断番号・理由を検索"
          bind:value={ledger}
        />
        {#each search(ledger) as d}<button
            class="record"
            onclick={() => go({ ...root, q: d.id })}
          >
            <b>{d.id}</b>{d.title}<Right />
          </button>{:else}<p>一致する判断はありません。</p>{/each}
      {:else if loc.mode === 1}
        {#each features as f}
          {#each [shown.filter((r) => r.f === f)] as set}
            {#if set.length}<button
                class="record"
                onclick={() => go({ ...root, g: set[0].g, f })}
              >
                <span>
                  <small>{set[0].g.name}</small>{f.name}
                </span>{@render score(rows.filter((r) => r.f === f))}<Right />
              </button>{/if}{/each}
        {/each}
      {:else if loc.mode < 4}
        {#each [...new Set(shown.map( (r) => (loc.mode === 2 ? r.u.role : r.f.name) ))] as group}
          <h2>{group}</h2>
          {#each flows.filter( (u) => shown.some((r) => r.u === u && group === (loc.mode === 2 ? u.role : r.f.name)) ) as u}{@render leaf(
              u,
            )}{/each}
        {/each}
      {:else}
        {#each shown as r}{@render record(
            r,
            (loc.mode === 4 ? r.code || "未実装" : r.test) + "　" + r.step[2],
          )}{/each}
      {/if}
    </div>
  </main>
</div>
<dialog bind:this={dlg}>
  <div class="heading">
    <h2>{ai ? "AIに相談 · 定型応答" : "プロダクト内を検索"}</h2>
    <button class="square" aria-label="閉じる" onclick={() => dlg.close()}>
      <X />
    </button>
  </div>
  {#if ai}
    <p>参照中　{current}</p>
    <div class="messages">
      {#each chat[context] ?? [] as c}<div class="bubble">{c.ask}</div>
        <p>{c.reply}</p>
        {#if c.target}<button
            class="text"
            onclick={() => jump(rows[c.target! - 1])}
          >
            対象の条件を見る <Arrow />
          </button>{/if}{/each}
    </div>
    <div class="prompts">
      {#each decision ? ["判断の背景は？"] : ["何のため？", loc.r ? "根拠は？" : "未検証は？", "失敗は？", ...(loc.u ? ["例外は？"] : [])] as prompt}
        <button onclick={() => ask(prompt)}>{prompt}</button>{/each}
    </div>
    <form
      onsubmit={(e) => {
        e.preventDefault();
        ask(query);
      }}
    >
      <input placeholder="この範囲について質問" bind:value={query} /><button
        class="primary"
      >
        送信
      </button>
    </form>
  {:else}
    <input placeholder="名前・操作・条件・ID で検索" bind:value={query} />
    <div class="prompts">
      <select aria-label="対象の種類" bind:value={kind}>
        {#each ["すべて", ...types, "判断"] as t}<option>{t}</option>{/each}
      </select>
      <select aria-label="検索する状態" bind:value={status}>
        {#each filters as s}<option value={s}>
            {s === "すべて" ? "全状態" : s}
          </option>{/each}
      </select>
      {#if loc.g || loc.q}<label>
          <input type="checkbox" bind:checked={within} />{current} 内
        </label>{/if}
      <small>{results.length} 件</small>
    </div>
    <p class="hint">
      例　仕様適合の検証に関する未検証の仕様　／　AC-15　／　Q49
    </p>
    <div class="results">
      {#each results as hit}<button class="record" onclick={hit.open}>
          <b>{hit.type}</b><span>
            <small>{hit.trail}</small>{hit.name}
          </span><Right />
        </button>{:else}<p>
          一致する項目がありません。検索範囲や語句を変えてください。
        </p>{/each}
    </div>
  {/if}
</dialog>
