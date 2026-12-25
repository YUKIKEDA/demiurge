<script lang="ts">
  import House from "@lucide/svelte/icons/house";
  import Inbox from "@lucide/svelte/icons/inbox";
  import Layers from "@lucide/svelte/icons/layers";
  import BookOpen from "@lucide/svelte/icons/book-open";
  import ShieldCheck from "@lucide/svelte/icons/shield-check";
  import Search from "@lucide/svelte/icons/search";
  import Sun from "@lucide/svelte/icons/sun";
  import Moon from "@lucide/svelte/icons/moon";
  import PanelLeft from "@lucide/svelte/icons/panel-left";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import Plus from "@lucide/svelte/icons/plus";
  import FlaskConical from "@lucide/svelte/icons/flask-conical";
  import Settings2 from "@lucide/svelte/icons/settings-2";
  import Sparkles from "@lucide/svelte/icons/sparkles";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import ArrowRight from "@lucide/svelte/icons/arrow-right";
  import ChartNoAxesCombined from "@lucide/svelte/icons/chart-no-axes-combined";
  import GitBranch from "@lucide/svelte/icons/git-branch";
  import ScanSearch from "@lucide/svelte/icons/scan-search";
  import MessagesSquare from "@lucide/svelte/icons/messages-square";
  import Clock3 from "@lucide/svelte/icons/clock-3";
  import ClipboardCheck from "@lucide/svelte/icons/clipboard-check";
  import CircleHelp from "@lucide/svelte/icons/circle-help";
  import X from "@lucide/svelte/icons/x";
  import Check from "@lucide/svelte/icons/check";
  import RotateCcw from "@lucide/svelte/icons/rotate-ccw";
  import NotebookPen from "@lucide/svelte/icons/notebook-pen";
  import Download from "@lucide/svelte/icons/download";
  import CheckCircle2 from "@lucide/svelte/icons/circle-check-big";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Clock from "@lucide/svelte/icons/clock";
  import FolderOpen from "@lucide/svelte/icons/folder-open";
  import SlidersHorizontal from "@lucide/svelte/icons/sliders-horizontal";
  import MessageSquarePlus from "@lucide/svelte/icons/message-square-plus";
  import { tick } from "svelte";
  import { activity, samples, pending, type Activity } from "./model";
  import MockJob from "./MockJob.svelte";
  import Landscape from "./Landscape.svelte";
  import Status from "./Status.svelte";
  import Workspace from "./Workspace.svelte";
  import Studio from "./Studio.svelte";
  import { studio, search, sheets } from "./library";
  const nav = [
    ["ホーム", House],
    ["受信トレイ", Inbox],
    ["開発活動", Layers],
    ["プロダクト", BookOpen],
    ["品質", ShieldCheck],
  ] as const;
  const icons = [ShieldCheck, GitBranch, ScanSearch];
  const pages = ["home", "inbox", "activities", "product", "quality", "work"];
  const key = "demiurge-ux-v2";
  const initial = {
    studio: studio(),
    items: samples(),
    notes: [] as string[],
    dark: false,
  };
  function load(): typeof initial {
    try {
      return { ...initial, ...JSON.parse(localStorage.getItem(key) || "null") };
    } catch {
      return initial;
    }
  }
  let data = $state(load()),
    volatile = $state(false);
  $effect(() => {
    try {
      localStorage.setItem(key, JSON.stringify(data));
    } catch {
      volatile = true;
    }
  });
  let recent = $derived(
    [...data.items].sort((x, y) => (y.visited ?? 0) - (x.visited ?? 0)),
  );
  let page = $state("home"),
    idx = $state(0),
    tab = $state("概要"),
    mobile = $state(innerWidth < 900),
    menu = $state(false),
    collapsed = $state(false);
  let current = $derived(data.items[idx]),
    inbox = $derived(data.items.filter((a) => pending(a)));
  let prompt = $state(""),
    mode = $state("標準"),
    query = $state(""),
    note = $state(""),
    modal = $state(""),
    filter = $state("すべて");
  let dialog: HTMLDialogElement,
    input = $state<HTMLTextAreaElement>();
  let findings = $derived(
    data.items.filter(
      (a) =>
        !query.trim() ||
        [a.id, a.title, a.product, a.goal, a.proposal, a.reason, ...a.criteria]
          .join(" ")
          .toLowerCase()
          .includes(query.trim().toLowerCase()),
    ),
  );
  let total = $derived(
      data.items.reduce((sum, a) => sum + a.criteria.length, 0),
    ),
    passed = $derived(data.items.reduce((sum, a) => sum + a.passed, 0));
  function route() {
    let hash = "";
    try {
      hash = decodeURIComponent(location.hash.slice(1));
    } catch {
      hash = "home";
    }
    const [p, id, t] = hash.split("/");
    idx = Math.max(
      0,
      data.items.findIndex((a) => a.id === id),
    );
    page = pages.includes(p)
      ? p
      : !p && data.studio.sessions[data.studio.id]
        ? "product"
        : "home";
    if (page === "work") data.items[idx].visited = Date.now();
    tab = ["変更内容", "実装", "検証", "履歴"].includes(t) ? t : "概要";
    menu = false;
    filter = page === "quality" && id ? id : "すべて";
    dialog?.close();
    tick().then(() => document.querySelector("main")?.scrollTo(0, 0));
  }
  route();
  function showDoc(id: string) {
    data.studio.id = id;
    if (!data.studio.tabs.includes(id)) data.studio.tabs.push(id);
    go("product");
  }
  function go(p: string, a?: Activity, t = "概要") {
    location.hash = p + (a ? "/" + a.id + "/" + t : "");
    route();
  }
  function work(a: Activity, t = "概要") {
    go("work", a, t);
  }
  function resume(a: Activity) {
    work(
      a,
      a.stage === "レビュー待ち"
        ? "変更内容"
        : ["検証待ち", "受入待ち", "完了"].includes(a.stage)
          ? "検証"
          : a.approved
            ? "実装"
            : "概要",
    );
  }
  function open(name: string) {
    menu = false;
    modal = name;
    query = "";
    dialog.showModal();
    tick().then(() =>
      dialog.querySelector<HTMLElement>("input,textarea")?.focus(),
    );
  }
  function shortcut(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      open("検索");
    }
    if (e.key === "Escape") menu = false;
  }
  function start() {
    const text = prompt.trim();
    if (!text) return;
    let a = data.items.find((a) => a.id === "CHANGE-001")!;
    if (/検証済|判定|検証結果|未検証|仕様変更の影響/.test(text)) {
      a.chat.push(
        { user: true, text },
        {
          user: false,
          text: "旧版では仕様単位の成功を個々の条件に適用しています。検証タブで、同じ入力での旧版と新しい判定を比較できます。",
        },
      );
    } else {
      const n = data.items.length + 1;
      a = activity(
        n,
        text.slice(0, 32),
        text,
        "まだ合意された仕様がありません。",
        "",
        "目的と確認方法を合意してから実装に進めるため。",
        [],
      );
      a.chat.push(
        { user: true, text },
        {
          user: false,
          text:
            "「" +
            text +
            "」について、最初に合意したい振る舞いを教えてください。誰が、何をできれば成功でしょうか？" +
            (mode === "深掘り"
              ? " 既存の制約や、実装しない選択肢も検討しましょう。"
              : ""),
        },
      );
      data.items.push(a);
    }
    a.log.push("相談を開始（" + mode + "）");
    prompt = "";
    work(a, a.id === "CHANGE-001" ? "変更内容" : "概要");
  }
  function record() {
    if (!note.trim()) return;
    data.notes.unshift(
      (page === "work"
        ? current.id + " / " + tab
        : nav[pages.indexOf(page)][0]) +
        " — " +
        note.trim(),
    );
    note = "";
    dialog.close();
  }
  function exportNotes() {
    const l = document.createElement("a");
    l.href = URL.createObjectURL(
      new Blob([data.notes.join("\n\n")], { type: "text/plain" }),
    );
    l.download = "demiurge-ux-notes.txt";
    l.click();
    setTimeout(() => URL.revokeObjectURL(l.href), 500);
  }
</script>

{#each data.items as item (item.id)}
  <MockJob
    a={item}
    finished={() => {
      if (current === item && page === "work" && tab === "実装")
        work(item, "検証");
    }}
  />
{/each}
<svelte:window
  onhashchange={route}
  onkeydown={shortcut}
  onresize={() => (mobile = innerWidth < 900)}
/>
{#snippet tile(a: Activity)}
  <span class={"tile c" + data.items.indexOf(a)}>
    {#each [icons[data.items.indexOf(a)] || MessagesSquare] as Icon}<Icon
        size={21}
      />{/each}
  </span>
{/snippet}
{#snippet list(items: Activity[], kind: string)}
  <div class="card list">
    {#each items as a}
      <button
        class="item"
        onclick={() =>
          kind === "product"
            ? work(a)
            : kind === "quality"
              ? work(a, "検証")
              : resume(a)}
      >
        {#if kind === "inbox"}
          <span class={["smallIcon", { violet: a.stage === "検証待ち" }]}>
            {#if a.stage === "検証待ち"}<ScanSearch
              />{:else if a.stage === "回答待ち"}<CircleHelp
              />{:else}<ClipboardCheck />{/if}
          </span>
          <span class="grow"><b>{pending(a)}</b><small>{a.title}</small></span>
        {:else}
          {@render tile(a)}
          <span class="grow">
            <b>{a.title}</b><small>{a.id}　·　{a.product}</small>
          </span>
          {#if kind === "quality"}<span class="dim">
              {a.passed} / {a.criteria.length} 合格
            </span>{:else if kind === "product"}<span class="dim">
              {a.approved ? "承認版" : "提案"} v{a.revision}
            </span>{:else}<Status stage={a.stage} />{/if}
        {/if}
        <ChevronRight size={16} class="dim" />
      </button>
    {:else}<p class="empty">該当する項目はありません</p>{/each}
  </div>
{/snippet}
{#snippet metrics()}
  <section class="summary">
    <div class="sectionTitle">
      <h2><ShieldCheck />検証状況</h2>
      <button class="link" onclick={() => go("quality")}>
        品質を確認 <ArrowRight />
      </button>
    </div>
    <div class="card metrics">
      {#each [[CheckCircle2, "合格", passed, "green"], [TriangleAlert, "未検証", total - passed, "orange"], [Clock, "受入待ち", data.items.filter((a) => a.stage === "受入待ち").length, "blue"]] as metric, i}
        {#each [metric[0] as typeof CheckCircle2] as Icon}
          <button
            onclick={() => {
              location.hash = "quality/" + metric[1];
              route();
            }}
          >
            <span class={"metricIcon " + metric[3]}><Icon /></span><span>
              <small>{metric[1]}</small><strong>{metric[2]}</strong><small>
                {i === 2 ? "活動" : "条件"}
              </small>
            </span><ChevronRight class="dim" />
          </button>{/each}
      {/each}
    </div>
  </section>
{/snippet}
<div
  class={[
    "shell",
    {
      dark: data.dark,
      compact: page === "product" && !mobile,
      collapsed: collapsed,
      mobile: mobile,
    },
  ]}
>
  {#if menu && mobile}<button
      class="shade"
      aria-label="閉じる"
      onclick={() => (menu = false)}
    ></button>{/if}
  <aside class={["", { visible: menu }]}>
    <div class="brand">
      <svg
        width="31"
        height="32"
        viewBox="0 0 32 32"
        fill="none"
        aria-hidden="true"
      >
        <path d="M3 3H14L28 16L14 29H3L17 16Z" fill="#82e4ce" /><path
          d="M3 10L10 16L3 23Z"
          fill="#fff"
        /><path d="M17 16H28L14 29H3Z" fill="#36b49f" />
      </svg>Demiurge
    </div>
    <button
      class="new"
      onclick={() => {
        go("home");
        tick().then(() => input?.focus());
      }}
    >
      <Plus />新しく相談する
    </button>
    <nav>
      {#each nav as [label, Icon], i}
        <button
          class={[
            "",
            { active: page === pages[i] || (page === "work" && i === 2) },
          ]}
          title={label}
          aria-label={label}
          onclick={() => go(pages[i])}
        >
          <Icon />{label}{#if i === 1 && inbox.length}<span class="count">
              {inbox.length}
            </span>{/if}
        </button>
      {/each}
    </nav>
    <div class="recent">
      <small>最近の作業</small>
      {#each recent.slice(0, 5) as a}
        <button onclick={() => resume(a)}>
          <span
            class={[
              "dot",
              { good: a.stage === "完了", warn: a.stage === "レビュー待ち" },
            ]}
          ></span><span>{a.title}</span>
        </button>
      {/each}
    </div>
    <div class="bottom">
      <button onclick={() => open("体験メモ")}>
        <NotebookPen />体験メモ {#if data.notes.length}({data.notes
            .length}){/if}
      </button>
      <button onclick={() => open("設定")}><Settings2 />設定</button>
      <div class="profile">
        <span class="avatar">Y</span><span>
          Y. Ikeda<small>Personal workspace</small>
        </span>
      </div>
    </div>
  </aside>
  <div class="body">
    <header>
      <button
        class="icon"
        aria-label="ナビゲーション"
        onclick={() => (mobile ? (menu = !menu) : (collapsed = !collapsed))}
      >
        <PanelLeft />
      </button>
      <span class="divider"></span>
      {#if page === "work"}<button
          class="crumb"
          onclick={() => go("activities")}
        >
          開発活動
        </button><ChevronRight size="14" /><b>{current.id}</b>{:else}<b>
          {nav[pages.indexOf(page)][0]}
        </b>{/if}
      <div class="spacer"></div>
      <button class="search" onclick={() => open("検索")}>
        <Search /><span>検索</span><kbd>⌘ K</kbd>
      </button>
      <button class="demo" onclick={() => open("設定")}>
        <FlaskConical />モック
      </button>
      <button
        class="icon"
        aria-label="テーマ切替"
        onclick={() => (data.dark = !data.dark)}
      >
        {#if data.dark}<Sun />{:else}<Moon />{/if}
      </button>
      <button
        class="icon feedback"
        aria-label="体験メモ"
        onclick={() => open("体験メモ")}
      >
        <MessageSquarePlus />
      </button>
    </header>
    {#if volatile}<small>
        このブラウザでは更新すると作業が失われます。
      </small>{/if}
    <main>
      {#if page === "product"}
        <Studio state={data.studio} items={data.items} {work} />
      {:else if page === "work"}
        {#key current.id}<Workspace
            a={current}
            {tab}
            select={(t) => {
              work(current, t);
              document.querySelector("article")?.scrollTo(0, 0);
            }}
          />{/key}
      {:else}
        <div class="container">
          {#if page === "home"}
            <section class="hero">
              <Landscape />
              <h1>今日は何を進めますか？</h1>
              <div class="composer">
                <textarea
                  aria-label="新しい相談"
                  bind:this={input}
                  bind:value={prompt}
                  onkeydown={(e) => {
                    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
                      e.preventDefault();
                      start();
                    }
                  }}
                  placeholder="実現したいことや、困っていることを入力…"
                ></textarea>
                <div class="row">
                  <span class="aiLabel"><Sparkles />Demiurge AI</span>
                  <label class="mode">
                    <SlidersHorizontal size={14} /><select
                      aria-label="相談の深さ"
                      bind:value={mode}
                    >
                      <option>標準</option><option>深掘り</option>
                    </select><ChevronDown size={13} />
                  </label>
                  <div class="spacer"></div>
                  <button
                    class="send"
                    disabled={!prompt.trim()}
                    aria-label="相談を送信"
                    onclick={start}
                  >
                    <ArrowUp />
                  </button>
                </div>
              </div>
            </section>
            <div class="suggestions">
              <button
                onclick={() => go("product")}
                style="color:var(--teal);font-weight:700"
              >
                <BookOpen />プロダクトを開く
              </button>
              {#each ["検証済みの判定を見直したい", "新機能の要件を整理したい", "仕様変更の影響を調べたい"] as example}
                <button
                  onclick={() => {
                    prompt = example;
                    input?.focus();
                  }}
                >
                  <Sparkles size="14" />{example}
                </button>
              {/each}
            </div>
            <div class="columns">
              <section>
                <div class="sectionTitle">
                  <h2><Clock3 />作業を再開</h2>
                  <button class="link" onclick={() => go("activities")}>
                    すべて見る <ArrowRight />
                  </button>
                </div>
                {@render list(recent.slice(0, 3), "activities")}
              </section>
              <section>
                <div class="sectionTitle">
                  <h2>
                    <Inbox />判断待ち <span class="num">{inbox.length}</span>
                  </h2>
                  <button class="link" onclick={() => go("inbox")}>
                    すべて見る <ArrowRight />
                  </button>
                </div>
                {@render list(inbox.slice(0, 3), "inbox")}
              </section>
            </div>
            {@render metrics()}
          {:else}
            <div class="sectionTitle">
              <h1>{nav[pages.indexOf(page)][0]}</h1>
              {#if page === "activities"}<button
                  class="primary"
                  onclick={() => {
                    go("home");
                    tick().then(() => input?.focus());
                  }}
                >
                  <Plus />新しく相談する
                </button>{/if}
            </div>
            {#if page === "quality"}
              <p>
                「合格」は対象版に模擬結果のある条件です。未実施・根拠不足は未検証に含まれます。
              </p>
              <div class="row filters">
                {#each ["すべて", "合格", "未検証", "受入待ち"] as f}<button
                    class={["", { chosen: filter === f }]}
                    onclick={() => (filter = f)}
                  >
                    {f}
                  </button>{/each}
              </div>
              {@render list(
                data.items.filter(
                  (a) =>
                    filter === "すべて" ||
                    (filter === "合格"
                      ? a.passed
                      : filter === "未検証"
                        ? a.passed < a.criteria.length
                        : a.stage === "受入待ち"),
                ),
                page,
              )}
              <h2 class="space">成果評価</h2>
              <button
                class="card item"
                onclick={() => work(data.items[2], "検証")}
              >
                <ChartNoAxesCombined /><span class="grow">
                  問い合わせ検索の高速化<small>
                    仕様適合と業務の成果を比較
                  </small>
                </span>目標未達 <ChevronRight />
              </button>
            {:else}
              <p>
                {page === "inbox"
                  ? "回答や承認、確認が必要な開発活動です。"
                  : "壁打ちから検証まで、進行中の変更と過去の判断を確認できます。"}
              </p>
              {@render list(page === "inbox" ? inbox : data.items, page)}
            {/if}
          {/if}
        </div>
      {/if}
    </main>
  </div>
  <dialog bind:this={dialog}>
    <div class="sectionTitle">
      <h2>{modal}</h2>
      <button class="icon" aria-label="閉じる" onclick={() => dialog.close()}>
        <X />
      </button>
    </div>
    {#if modal === "検索"}
      <input placeholder="活動名・仕様・IDを検索" bind:value={query} />
      {#if query.trim()}
        {#each sheets.filter((s) => (s.id + s.title + s.rule)
            .toLowerCase()
            .includes(query.trim().toLowerCase())) as sheet}
          <button class="item" onclick={() => showDoc(sheet.id)}>
            <BookOpen />{sheet.id}　{sheet.title}
          </button>
        {/each}
        {#each search(query) as d}
          <button class="item" onclick={() => showDoc(d.id)}>
            <b>{d.id}</b>{d.title}
          </button>
        {/each}
      {/if}
      {#each findings as a}<button class="item" onclick={() => work(a)}>
          {@render tile(a)}<span class="grow">
            {a.title}<small>{a.id} · {a.product}</small>
          </span>
        </button>{/each}
      {#if !findings.length && !search(query).length && !sheets.some( (s) => (s.id + s.title + s.rule)
              .toLowerCase()
              .includes(query.trim().toLowerCase()) )}<p>
          一致する項目がありません。
        </p>{/if}
    {:else if modal === "設定"}
      <p>Phase 1.1 · UXプロトタイプ</p>
      <p>
        AIの応答、承認、実装、検証結果はすべてモックです。入力はこのブラウザ内にのみ保存し、外部には送信しません。
      </p>
      <button class="secondary" onclick={() => (data.dark = !data.dark)}>
        {data.dark ? "ライト" : "ダーク"}モードへ
      </button>
      <hr />
      <button class="secondary" onclick={() => (modal = "サンプルを初期化")}>
        <RotateCcw />サンプルを初期化
      </button>
    {:else if modal === "サンプルを初期化"}
      <p>すべての活動と会話を初期状態に戻します。体験メモは残ります。</p>
      <button
        class="primary"
        onclick={() => {
          idx = 0;
          data.items = samples();
          data.studio = studio();
          prompt = "";
          go("home");
        }}
      >
        初期化する
      </button>
    {:else}
      <p>今の画面と一緒に、迷った点や期待した動きを残せます。</p>
      <textarea
        class="field"
        bind:value={note}
        placeholder="ここで何をしたかったですか？"></textarea>
      <div class="row">
        <button class="primary" disabled={!note.trim()} onclick={record}>
          <Check />メモを保存
        </button>
        {#if data.notes.length}<button class="secondary" onclick={exportNotes}>
            <Download />書き出す
          </button>{/if}
      </div>
      {#each data.notes as n}<p class="pre">{n}</p>{/each}
    {/if}
  </dialog>
</div>
