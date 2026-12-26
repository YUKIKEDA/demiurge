<script>
  import { tick } from "svelte";
  import Layers from "@lucide/svelte/icons/layers";
  import Git from "@lucide/svelte/icons/git-pull-request";
  import Book from "@lucide/svelte/icons/book-open";
  import Shield from "@lucide/svelte/icons/shield-check";
  import Inbox from "@lucide/svelte/icons/inbox";
  import Database from "@lucide/svelte/icons/database";
  import Search from "@lucide/svelte/icons/search";
  import Table from "@lucide/svelte/icons/table-2";
  import Graph from "@lucide/svelte/icons/network";
  import Plus from "@lucide/svelte/icons/plus";
  import Work from "./Work.svelte";
  import MapView from "./MapView.svelte";
  import {
    valid,
    context,
    links,
    needs,
    goals,
    sources,
    steps,
    targets,
    refs,
    constraints,
    evidence,
    journey,
    version,
    ids,
    children,
    need,
    rules,
    observations,
    questions,
    related,
    stages,
    next,
    key,
    demo,
    current,
    baseline,
    match,
    create,
    record,
    brief,
    results,
    score,
  } from "./model.js";
  const nav = [
    ["製品", Layers],
    ["活動", Git],
    ["受信箱", Inbox],
    ["品質", Shield],
    ["判断", Book],
    ["保存", Database],
  ];
  const views = [
    ["一覧表", Table],
    ["関係図", Graph],
    ["仕様書", Book],
  ];
  let db = $state({ version, work: [], notes: [], input: "", memo: "" }),
    memory = $state(false),
    msg = $state("");
  try {
    let data = localStorage.getItem(key);
    if (data) {
      const parsed = JSON.parse(data);
      if (valid(parsed)) db = parsed;
      else memory = true;
    }
  } catch {
    memory = true;
  }
  $effect(() => {
    const data = JSON.stringify(db);
    try {
      if (!memory) localStorage.setItem(key, data);
    } catch {
      memory = true;
    }
  });
  let page = $state("製品"),
    mode = $state("一覧表"),
    query = $state(""),
    group = $state(""),
    selected = $state("19b"),
    scope = $state("すべて"),
    role = $state(""),
    sort = $state(""),
    reverse = $state(false),
    expanded = $state(false),
    tabs = $state(["19b"]),
    fold = $state(["G1", "G3", "G4", "G6"]),
    qsearch = $state(""),
    active = $state(""),
    dialog,
    find = $state(),
    main,
    file = $state(),
    tree = $state(true),
    quote = $state(""),
    focus = $state(false);
  let n = $derived(steps[selected][0]),
    item = $derived(needs[n]),
    num = $derived(n.slice(1)),
    w = $derived(db.work.find((a) => a.id === active)),
    queue = $derived(
      db.work.filter(
        (a) => a.outcome === "未評価" && (!a.rev || a === current(db, a.i)),
      ),
    );
  let positions = {},
    matrix = $state(),
    tableTop = 0,
    documentBody = $state();
  let candidate = $derived(focus ? selected : match(db.input, selected));
  let confirmation,
    promptText = $state(""),
    proceed;
  function confirmChange(message, callback) {
    promptText = message;
    proceed = callback;
    confirmation.showModal();
  }
  async function go(p, m = mode, id = selected, a = active) {
    if (matrix) tableTop = matrix.scrollTop;
    positions[[page, mode, selected, page === "開発" ? active : ""].join()] =
      documentBody?.scrollTop ?? main.scrollTop;
    page = p;
    mode = m;
    selected = id;
    active = a;
    if (!tabs.includes(id) && m !== "一覧表") tabs.push(id);
    if (p === "製品" && m !== "一覧表" && group !== need(id)[0]) group = "";
    await tick();
    if (matrix) matrix.scrollTop = tableTop;
    const scroller = documentBody || main;
    scroller.scrollTop =
      positions[[page, mode, selected, page === "開発" ? active : ""].join()] ||
      0;
  }
  function open(i, m = "仕様書") {
    go("製品", m, i);
  }
  function resume(a) {
    go("開発", mode, a.i, a.id);
  }
  function consult(text = "", fixed = true) {
    db.input = text || db.input;
    focus = fixed;
    quote = window.getSelection()?.toString().trim() || "";
    dialog.showModal();
  }
  function start(text, i, parent = "") {
    const a = create(db, i, text, parent);
    record(a, "相談開始", text);
    db.work.push(a);
    db.input = "";
    dialog.close();
    resume(a);
  }
  function reset() {
    group = "";
    query = "";
    role = "";
    scope = "すべて";
    sort = "";
    reverse = false;
  }
  function filterBy(t) {
    reset();
    query = t;
    expanded = true;
    go("製品", "一覧表");
    main.scrollTop = 0;
  }
  function showQ(q) {
    qsearch = "Q" + q;
    go("判断");
  }
  function order(field) {
    reverse = sort === field ? !reverse : false;
    sort = field;
  }
  function val(i, f) {
    return [
      i,
      need(i)[5],
      need(i)[2],
      steps[i][2],
      baseline(db, i)[0],
      observations(i).length + "",
    ][f];
  }
  function search(i) {
    const a = need(i),
      b = i.slice(0, 2);
    const content = [
      steps[i][0],
      a[0],
      ...goals[a[0]],
      ...a,
      ...steps[i].slice(2),
      "F-" + b,
      "UF-" + b,
      "REQ-" + b,
      "SP-" + i,
      "AC-" + i,
      ...baseline(db, i),
      ...context(db, i),
      ...questions(i).flatMap((q) => ["Q" + q, ...sources[q]]),
      ...rules(i).flatMap((k) => [k, ...constraints[k]]),
      ...observations(i).flat(),
      ...db.work
        .filter((x) => x.i === i)
        .flatMap((x) => [x.id, x.text, x.outcome]),
    ]
      .join(" ")
      .toLowerCase();
    return (
      (!group || group === a[0]) &&
      (!role || role === a[1]) &&
      query
        .trim()
        .toLowerCase()
        .split(/\s+/)
        .every((t) =>
          /^q\d+$/.test(t)
            ? questions(i).includes(t.slice(1)) ||
              rules(i).some((k) =>
                constraints[k][1].split(" ").includes(t.slice(1)),
              )
            : content.includes(t),
        ) &&
      (scope === "すべて" ||
        (scope === "記録あり"
          ? observations(i).length
          : scope === "記録なし"
            ? !observations(i).length
            : db.work.some((x) => x.i === i)))
    );
  }
  let hits = $derived.by(() => {
    let a = ids
      .filter(search)
      .sort((i, j) => need(i)[0].localeCompare(need(j)[0]));
    if (sort !== "")
      a.sort(
        (i, j) =>
          val(i, sort).localeCompare(val(j, sort), "ja") * (reverse ? -1 : 1),
      );
    return a;
  });
  let rows = $derived(
    expanded
      ? hits
      : hits.filter(
          (i, k) => hits.findIndex((j) => steps[j][0] === steps[i][0]) === k,
        ),
  );
  function download(name, text) {
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([text], { type: "text/plain" }));
    link.download = name;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 2000);
  }
  async function restore() {
    try {
      const data = JSON.parse(await file.files[0].text());
      if (!valid(data)) throw Error();
      confirmChange("この端末の作業を読み込んだ記録で置き換えますか？", () => {
        db = data;
        active = "";
        msg = "復元しました。活動 " + data.work.length + " 件。";
      });
    } catch {
      msg = "復元できません。製品定義の版または記録の形式が違います。";
    }
    file.value = "";
  }
  function keyboard(e) {
    if ((e.ctrlKey || e.metaKey) && e.key === "k") {
      e.preventDefault();
      go("製品", "一覧表").then(() => find.focus());
    }
  }
</script>

<svelte:window onkeydown={keyboard} />
<header>
  <button
    class="brand"
    onclick={() => {
      reset();
      open(selected, "一覧表");
    }}
  >
    <svg width="24" height="24" viewBox="0 0 24 24">
      <path fill="#50dac0" d="M1 1h10l11 11-11 11H1l11-11Z" /><path
        fill="white"
        d="M1 6l6 6-6 6z"
      />
    </svg>Demiurge
  </button><span class="sep">/</span><b>製品開発</b><span class="sub">
    v0.1 定義案
  </span>
  <div class="grow"></div>
  <span class="sub">AI・実装・試験は模擬</span><button
    onclick={() => go("保存")}
  >
    {memory ? "一時保存のみ" : "端末に自動保存"}
  </button><button class="primary" onclick={() => consult("", false)}>
    <Plus />新しく相談
  </button>
</header>
<div class={["shell", { wide: !tree }]}>
  <nav>
    {#each nav as pair}{const Icon = $derived(pair[1])}<button
        class={[
          {
            active: page === pair[0] || (page === "開発" && pair[0] === "活動"),
          },
        ]}
        onclick={() => go(pair[0])}
      >
        <Icon />{pair[0]}{#if pair[0] === "受信箱" && queue.length}<sup>
            {queue.length}
          </sup>{/if}
      </button>{/each}
  </nav>
  {#if tree}
    <aside>
      <div class="line">
        <b>製品構成</b>
        <div class="grow"></div>
        <button onclick={() => (fold = fold.length ? [] : Object.keys(goals))}>
          {fold.length ? "全展開" : "折りたたむ"}
        </button>
      </div>
      <button
        class="root"
        onclick={() => {
          reset();
          open(selected, "一覧表");
        }}
      >
        <Layers /> Demiurge <small>28</small>
      </button>
      {#each Object.entries(goals) as [g, v]}
        <div class={["branch", { chosen: group === g }]}>
          <button
            aria-label={g + " 開閉"}
            onclick={() =>
              (fold = fold.includes(g)
                ? fold.filter((k) => k !== g)
                : [...fold, g])}
          >
            {fold.includes(g) ? "▸" : "▾"}
          </button><button
            onclick={() => {
              reset();
              group = g;
              fold = fold.filter((k) => k !== g);
              open(
                children(Object.keys(needs).find((k) => needs[k][0] === g))[0],
                "一覧表",
              );
            }}
          >
            <em>{g}</em>{v[0]}
          </button>
        </div>
        {#if !fold.includes(g)}
          {#each Object.entries(needs).filter(([k, a]) => a[0] === g) as [k, a]}
            <button
              class={["leaf", { chosen: n === k }]}
              title={a[2]}
              onclick={() => open(children(k)[0])}
            >
              <code>{k}</code>{a[5]}
            </button>
            {#if n === k}{#each children(k) as j}<button
                  class={["twig", { chosen: j === selected }]}
                  onclick={() => open(j)}
                >
                  {j}　{steps[j][2]}
                </button>{/each}{/if}
          {/each}
        {/if}{/each}
    </aside>
  {/if}
  <section class="body">
    <div class="tabs">
      <button title="構成の表示切替" onclick={() => (tree = !tree)}>
        ◧
      </button><button
        class={[{ tab: page === "製品" && mode === "一覧表" }]}
        onclick={() => open(selected, "一覧表")}
      >
        <Table />製品一覧
      </button>
      {#each tabs as j}<button
          class={[
            { tab: page === "製品" && mode !== "一覧表" && selected === j },
          ]}
          onclick={() => open(j)}
        >
          SP-{j}　{need(j)[5]}
        </button><button
          aria-label="タブを閉じる"
          onclick={() => {
            tabs = tabs.filter((k) => k !== j);
            if (j === selected) {
              mode = "一覧表";
              page = "製品";
            }
          }}
        >
          ×
        </button>{/each}
      {#each db.work as a}<button
          class={[{ tab: page === "開発" && w === a }]}
          onclick={() => resume(a)}
        >
          <Git />{a.id}
        </button>{/each}
    </div>
    <main bind:this={main}>
      {#if page === "製品"}
        <div class="heading">
          <div>
            <h1>
              {group
                ? goals[group][0]
                : "人間の意図を、検証可能なソフトウェアとして実現する"}
            </h1>
            <small>
              {group
                ? goals[group][1]
                : "Demiurge　 /　6 ゴール　 /　28 要望・機能・フロー・要件　 /　65 仕様・受入条件"}
            </small>
          </div>
          <div class="switch">
            {#each views as pair}{const Icon = $derived(pair[1])}<button
                class={[{ chosen: mode === pair[0] }]}
                onclick={() =>
                  open(
                    mode === "一覧表" && !hits.includes(selected) && hits.length
                      ? hits[0]
                      : selected,
                    pair[0],
                  )}
              >
                <Icon />{pair[0]}
              </button>{/each}
          </div>
        </div>
        {#if mode === "一覧表"}
          <div class="guide">
            <Git /><b>
              {db.work.length ? "作業を再開" : "開発を体験"}
            </b>{#if db.work.length}{const last = $derived(
                w || db.work.at(-1),
              )}<button onclick={() => resume(last)}>
                {last.id}　{last.text.slice(0, 32)}　→　{last.outcome ===
                "未評価"
                  ? next[last.stage]
                  : last.outcome}
              </button>{:else}<span>
                「検証済みを信用できない」から条件別の検証と成果評価まで
              </span><button onclick={() => start(demo, "19b")}>
                CHANGE-001 を始める　→
              </button>{/if}
          </div>
          <div class="bar">
            <label class="search">
              <Search /><input
                bind:this={find}
                bind:value={query}
                placeholder="目的・仕様・Q番号・実装を検索　⌘ K"
              />{#if query}<button onclick={() => (query = "")}>×</button>{/if}
            </label>
            <select aria-label="担当" bind:value={role}>
              <option value="">
                全担当
              </option>{#each [...new Set(Object.values(needs).map((a) => a[1]))] as r}<option>
                  {r}
                </option>{/each}
            </select>
            <select aria-label="記録" bind:value={scope}>
              {#each ["すべて", "記録あり", "記録なし", "活動あり"] as s}<option>
                  {s}
                </option>{/each}
            </select>
            <button class="border" onclick={() => (expanded = !expanded)}>
              {expanded ? "要望でまとめる" : "仕様を展開"}
            </button><button onclick={reset}>解除</button><small>
              {hits.length} / 65
            </small>
          </div>
          <div class="matrix" bind:this={matrix}>
            <table>
              <thead>
                <tr>
                  {#each ["ID", "機能", "要望", "ユーザーフロー", "応答仕様 → 受入条件", "過去の記録"] as f, k}<th>
                      <button onclick={() => order(k)}>
                        {f}
                        {sort === k ? (reverse ? "↓" : "↑") : ""}
                      </button>
                    </th>{/each}
                </tr>
              </thead>
              <tbody>
                {#each rows as i, k}
                  {const a = $derived(need(i))}{const j = $derived(
                    steps[i][0],
                  )}{const groupRows = $derived(
                    hits.filter((t) => steps[t][0] === j),
                  )}{const t = $derived(
                    !expanded && groupRows.includes(selected) ? selected : i,
                  )}
                  {const ev = $derived([
                    ...new Set(
                      (expanded ? [i] : groupRows).flatMap(observations),
                    ),
                  ])}
                  {#if sort === "" && (!k || need(rows[k - 1])[0] !== a[0])}<tr
                      class="group"
                    >
                      <td colspan="6"><em>{a[0]}</em>{goals[a[0]][0]}</td>
                    </tr>{/if}
                  <tr class={["data", { chosen: selected === t }]}>
                    {#each [expanded ? i : j, a[5], a[2], expanded ? context(db, i)[3] : a[6], expanded ? baseline(db, i)[0] : groupRows
                            .map((t) => "SP-" + t + (current(db, t) ? " ✓" : ""))
                            .join("  "), ev.length ? ev
                            .map((e) => e[0])
                            .join(" ") : "—"] as value, col}
                      <td>
                        <button
                          class={[{ gold: col === 5 && ev.length > 0 }]}
                          title={value}
                          onclick={() => {
                            selected = t;
                            if (col === 4 || col === 5)
                              open(
                                col === 5 && ev[0]?.[1].startsWith("AC-")
                                  ? ev[0][1].slice(3)
                                  : t,
                              );
                          }}
                          ondblclick={() => open(t)}
                        >
                          {value}
                        </button>
                      </td>
                    {/each}
                  </tr>
                {:else}<tr>
                    <td colspan="6">
                      一致する仕様がありません。<button onclick={reset}>
                        全件に戻す
                      </button>
                    </td>
                  </tr>{/each}
              </tbody>
            </table>
          </div>
          {#if hits.length}
            {const pick = $derived(
              hits.includes(selected) ? selected : hits[0],
            )}
            <div class="inspect">
              <div class="line">
                <em>{steps[pick][0]}</em><b>
                  {need(pick)[5]}
                </b>{#if current(db, pick)}<button
                    onclick={() => resume(current(db, pick))}
                  >
                    {current(db, pick).id} ↗
                  </button>{/if}{#each children(steps[pick][0]) as t}<button
                    class={[{ chosen: pick === t }]}
                    onclick={() => {
                      if (!hits.includes(t)) reset();
                      selected = t;
                    }}
                  >
                    SP-{t}
                  </button>{/each}
                <div class="grow"></div>
                <button onclick={() => open(pick, "関係図")}>
                  <Graph />関係図
                </button><button onclick={() => open(pick)}>
                  仕様書 ↗
                </button><button
                  class="primary"
                  onclick={() => {
                    selected = pick;
                    consult();
                  }}
                >
                  変更を相談
                </button>
              </div>
              <div class="columns">
                {#each [["達成条件", context(db, pick)[1]], ["操作 → 応答仕様", context(db, pick)[3] + " → " + baseline(db, pick)[0]], ["AC-" + pick + "　受入条件", baseline(db, pick)[1]]] as v}<div>
                    <small>{v[0]}</small>
                    <p>{v[1]}</p>
                  </div>{/each}
              </div>
            </div>
          {/if}
        {:else}
          <div class="bar">
            <em>{item[0]}</em> › {n} › F-{num} › UF-{num} › REQ-{num} › SP-{selected}
            <div class="grow"></div>
            <button class="primary" onclick={() => consult()}>
              引用して変更を相談
            </button>
          </div>
          {#if mode === "関係図"}{#key selected}<MapView
                {db}
                i={selected}
                {open}
                {showQ}
                {consult}
              />{/key}
          {:else}
            <article bind:this={documentBody}>
              <h2>{n}　{item[2]}</h2>
              <dl>
                {#each [["対象者", item[1]], ["成功の判断", goals[item[0]][1]], ["達成条件", item[3]], ["観察方法", item[4]], ["F-" + num, item[5]], ["REQ-" + num, item[7]]] as v}<dt>
                    {v[0]}
                  </dt>
                  <dd>{v[1]}</dd>{/each}
              </dl>
              <div class="line">
                {#each item[8].split(" ") as r}<button
                    onclick={() => filterBy(r)}
                  >
                    {r}
                    {refs[r]} ↗
                  </button>{/each}
              </div>
              <h3>UF-{num}　{item[6]}</h3>
              {#each children(n) as i}
                {const b = $derived(baseline(db, i))}
                <section class={["sheet", { accent: selected === i }]}>
                  <button onclick={() => open(i)}>
                    <b>{i}　{context(db, i)[3]}</b>
                  </button> <small>{b[2]}</small>
                  <dl>
                    {#if current(db, i)}{#each ["対象者", "達成条件", "観察方法", "操作", "要件"] as field, k}<dt>
                          {field}・承認
                        </dt>
                        <dd>{context(db, i)[k]}</dd>{/each}{/if}
                    {#if links(db, i).length}<dt>影響関係</dt>
                      <dd>
                        {#each links(db, i) as j}<button
                            onclick={() => open(j)}
                          >
                            SP-{j}
                            {need(j)[5]} ↗
                          </button>{/each}
                      </dd>{/if}
                    <dt>SP-{i}</dt>
                    <dd>{b[0]}</dd>
                    <dt>AC-{i}</dt>
                    <dd>{b[1]}</dd>
                    <dt>根拠</dt>
                    <dd>
                      {#each questions(i) as q}<button
                          title={sources[q][0]}
                          onclick={() => showQ(q)}
                        >
                          Q{q}
                        </button>{/each}
                    </dd>
                    <dt>実装・検証</dt>
                    <dd>
                      現行の実装は未紐付け ／ 適合・成果は未判定
                      {#each observations(i) as e}<details>
                          <summary>{e[0]}　{e[2]}・{e[3]}</summary>{e
                            .slice(4)
                            .join("　")}
                        </details>{/each}
                      {#each db.work.filter((a) => a.i === i) as a}<button
                          onclick={() => resume(a)}
                        >
                          {a.id}
                          {stages[a.stage]}（模擬）↗
                        </button>{/each}
                    </dd>
                  </dl>
                </section>
              {/each}
              {#each rules(selected) as k}<p>{k}　{constraints[k][3]}</p>{/each}
            </article>
          {/if}{/if}
      {:else if page === "開発" && w}
        {#key w.id}<Work
            {confirmChange}
            {w}
            {db}
            {open}
            {resume}
            {start}
            {download}
            {showQ}
          />{/key}
      {:else}
        <article>
          <h1>{page}</h1>
          {#if page === "判断"}
            <div class="bar">
              <input
                placeholder="Q番号・理由・出所を検索"
                bind:value={qsearch}
              /><button onclick={() => (qsearch = "")}>全165件</button>
            </div>
            {#each Object.entries(sources).filter( ([q, s]) => (/^Q\d+$/i.test(qsearch) ? qsearch.toUpperCase() === "Q" + q : ("Q" + q + s.join(" ")).includes(qsearch)) ) as [q, s]}
              <section class="sheet">
                <b>Q{q}　{s[0]}</b>
                <p>{s[1]}</p>
                <small>
                  {s[2]}　{q === "156" || q === "157"
                    ? "本人の自由回答"
                    : "方針の記録"}
                </small>
                <div>
                  {#each targets[q] as t}{#if steps[t]}<button
                        onclick={() => open(t)}
                      >
                        SP-{t}
                        {need(t)[5]} ↗
                      </button>{:else}<p>{t} {constraints[t][3]}</p>
                      {#each constraints[t][2].split(" ") as k}<button
                          onclick={() => open(children(k)[0])}
                        >
                          {k}
                          {needs[k][5]}
                        </button>{/each}{/if}{/each}
                </div>
              </section>
            {:else}該当なし{/each}
          {:else if page === "保存"}
            <p>
              製品定義 v0.1　{version} ／ docs/product　・　{memory
                ? "一時保存。閉じる前に書き出してください。"
                : "このブラウザに保存。別の端末には自動同期しません。"}
            </p>
            <button
              class="primary"
              onclick={() =>
                download("Demiurge.json", JSON.stringify(db, null, 2))}
            >
              作業を JSON に保存
            </button>
            <input
              hidden
              type="file"
              accept=".json"
              bind:this={file}
              onchange={restore}
            /><button onclick={() => file.click()}>
              同じ定義版の JSON を復元
            </button>{msg}
            <h3>体験メモ</h3>
            <textarea
              placeholder="迷った地点・期待・実際の表示・改善案"
              bind:value={db.memo}></textarea><button
              disabled={!db.memo.trim()}
              onclick={() => {
                db.notes.push(selected + " " + active + " " + db.memo);
                db.memo = "";
              }}
            >
              記録
            </button>{#each db.notes as note}<p>{note}</p>{/each}
          {:else}
            {#each page === "受信箱" ? queue : db.work as a}
              <button class="list" onclick={() => resume(a)}>
                <code>{a.id}</code><b>{a.text.slice(0, 45)}</b>SP-{a.i}
                <div class="grow"></div>
                {a.rev && current(db, a.i) !== a
                  ? "旧版"
                  : a.outcome === "未評価"
                    ? next[a.stage]
                    : a.outcome}
                {#if page === "品質"}／ 模擬 {score(a)} ・ 成果 {a.outcome}{/if}　→
              </button>
            {:else}<p>
                {page === "受信箱"
                  ? "判断を待つ活動はありません。"
                  : "開発活動はまだありません。"}
              </p>{/each}
            {#if page === "品質"}
              <h3>比較シナリオ ／ Support Desk（模擬・製品集計外）</h3>
              <details open>
                <summary>
                  問い合わせ検索　仕様 2/2 合格　・　業務目標 未達
                </summary>
                <p>
                  API応答と結果の一致は合格。担当者が回答にたどり着くまでの目標30秒に対し、観察は42秒。候補の読み比べに時間がかかるか？
                </p>
                <button onclick={() => open("22b")}>
                  Demiurge の成果評価仕様へ
                </button>
              </details>
              <h3>製品定義の過去の記録　6件 ／ 現行版の合否は未判定</h3>
              {#each evidence as e}<section class="sheet">
                  <button
                    onclick={() =>
                      open(e[1][0] === "N" ? children(e[1])[0] : e[1].slice(3))}
                  >
                    {e[0]}　{e[1]}　{e[2]} ↗
                  </button>
                  <p>{e[5]}</p>
                  <small>{e[3]} ／ {e[4]} ／ {e[6]}</small>
                </section>{/each}
            {:else if page === "活動"}
              <button class="primary" onclick={() => start(demo, "19b")}>
                「検証済みを信用できない」で相談を開始
              </button>
              <h3>通し試験の設計 ／ CHANGE-001</h3>
              {#each journey as j}<details>
                  <summary>{j[0]}　{j[2]}</summary>
                  <p>引き渡し　{j[3]}</p>
                  <p>例外　{j[4]}</p>
                  {#each j[1].split(" ") as t}<button onclick={() => open(t)}>
                      SP-{t}
                    </button>{/each}
                </details>{/each}
            {/if}{/if}
        </article>
      {/if}
    </main>
    <footer>
      {page}　 /　{n}　 /　SP-{selected}
      <div class="grow"></div>
      製品の適合・成果　未判定　　<button onclick={() => go("保存")}>
        体験メモ
      </button>
    </footer>
  </section>
</div>
<dialog bind:this={dialog}>
  <h2>何を変えたいですか？</h2>
  <textarea placeholder={demo} bind:value={db.input}></textarea>
  {#if quote}<button
      onclick={() => {
        db.input += "「" + quote + "」";
        quote = "";
      }}
    >
      選択範囲を引用　{quote.slice(0, 45)}
    </button>{/if}
  <p>
    対象候補　SP-{candidate} ／ {need(candidate)[5]}　<button
      onclick={() => (focus = !focus)}
    >
      {focus ? "入力から探す" : "選択中に固定"}
    </button>
  </p>
  <select
    aria-label="相談対象"
    value={candidate}
    onchange={(e) => {
      selected = e.currentTarget.value;
      focus = true;
    }}
  >
    {#each ids as i}<option value={i}>SP-{i}　{steps[i][2]}</option>{/each}
  </select>
  <div class="line">
    <button onclick={() => dialog.close()}>閉じる</button>
    <div class="grow"></div>
    <button
      class="primary"
      disabled={!db.input.trim()}
      onclick={() => start(db.input, candidate)}
    >
      相談を開始 →
    </button>
  </div>
</dialog>

<dialog bind:this={confirmation}>
  <p>{promptText}</p>
  <button onclick={() => confirmation.close()}>取り消す</button>
  <button
    class="primary"
    onclick={() => {
      confirmation.close();
      proceed();
    }}
  >
    置き換える
  </button>
</dialog>
