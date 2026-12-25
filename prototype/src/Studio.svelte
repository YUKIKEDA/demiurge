<script lang="ts">
  import { tick, untrack } from "svelte";
  import Book from "@lucide/svelte/icons/book-open";
  import Box from "@lucide/svelte/icons/box";
  import File from "@lucide/svelte/icons/file-text";
  import Tree from "@lucide/svelte/icons/list-tree";
  import Table from "@lucide/svelte/icons/table-2";
  import Graph from "@lucide/svelte/icons/workflow";
  import AI from "@lucide/svelte/icons/sparkles";
  import Chat from "@lucide/svelte/icons/messages-square";
  import Close from "@lucide/svelte/icons/x";
  import Panel from "@lucide/svelte/icons/panel-left";
  import Send from "@lucide/svelte/icons/arrow-up";
  import Arrow from "@lucide/svelte/icons/arrow-right";
  import {
    decisions,
    sheets,
    topics,
    session,
    search,
    proposal,
    type StudioState,
  } from "./library";
  import type { Activity } from "./model";
  let {
    state: studio,
    items,
    work,
  }: {
    state: StudioState;
    items: Activity[];
    work: (a: Activity) => void;
  } = $props();
  const views = [
    ["文書", File],
    ["構造", Tree],
    ["表", Table],
    ["関係図", Graph],
    ["Grilling", Chat],
  ] as const;
  const index = "意思決定";
  let id = $derived(studio.id);
  let sheet = $derived(sheets.find((x) => x.id === id));
  let decision = $derived(decisions.find((x) => x.id === id));
  let topic = $derived(topics.find((t) => t[0] === id));
  let refs = $derived(sheet?.refs ?? topic?.slice(2) ?? (decision ? [id] : []));
  let results = $derived(
    search(studio.filter).filter(
      (d) => !studio.round || studio.round === d.round,
    ),
  );
  function label(key: string) {
    return sheets.find((s) => s.id === key)?.title ?? key;
  }
  function open(key: string) {
    if (!studio.tabs.includes(key)) studio.tabs.push(key);
    studio.id = key;
    if (innerWidth < 800) studio.tree = false;
  }
  function close(key: string) {
    const n = studio.tabs.indexOf(key);
    studio.tabs.splice(n, 1);
    if (id === key) open(studio.tabs[Math.max(0, n - 1)] ?? index);
  }
  let page = $state<HTMLDivElement>(),
    strip: HTMLDivElement;
  let local = $derived(studio.sessions[id]);
  $effect(() => {
    const key = id;
    untrack(() => {
      if (!studio.sessions[key]) studio.sessions[key] = session();
      tick().then(() => {
        if (page && studio.sessions[key]) {
          const scroll = studio.sessions[key].scroll;
          page.scrollTop = scroll;
          if (innerWidth <= 940) page.closest(".panes")?.scrollTo(0, scroll);
        }
        strip
          ?.querySelector(".selected")
          ?.scrollIntoView({ block: "nearest", inline: "nearest" });
      });
    });
  });
  let grill = $derived(local?.view === "Grilling");
  let questions = $derived([
    sheet?.question ?? [],
    [
      "どうやって成果を確かめますか？",
      "利用者の操作を観察し、目的の達成を確認する",
      "試用後の聞き取りで確認する",
      "申告と実際の操作に差がある場合も発見できます。",
    ],
  ]);
  let accepted = $derived(
    local?.answers.filter((a) => a && a !== "保留") ?? [],
  );
  let suggested = $derived([sheet?.rule, ...accepted].join("\n"));
  function answer(i: number, a: string) {
    local.answers[i] = a;
    if (!local.edited) local.draft = suggested;
  }
  function change(view: string) {
    local.view = view;
    if (view === "Grilling" && !local.edited) local.draft = suggested;
    if (page) {
      page.scrollTop = 0;
      page.closest(".panes")?.scrollTo(0, 0);
    }
  }
  function create() {
    if (!sheet) return;
    const a = proposal(sheet, local, items.length + 1);
    items.push(a);
    local.changes.push(a.id);
    work(a);
  }
  function discuss(quote: string) {
    local.quote = quote;
    studio.ai = true;
    tick().then(() =>
      document.querySelector<HTMLTextAreaElement>(".ask textarea")?.focus(),
    );
  }
  function selection() {
    const range = window.getSelection();
    if (
      sheet &&
      !grill &&
      range?.anchorNode &&
      page?.contains(range.anchorNode) &&
      range.toString().trim()
    )
      discuss(range.toString().trim());
  }
  function toggleAI() {
    studio.ai = !studio.ai;
    if (studio.ai && innerWidth <= 940)
      tick().then(() => document.querySelector(".ask")?.scrollIntoView());
  }
  function ask(text: string) {
    if (!text.trim()) return;
    const d = search(text)[0] ?? decisions.find((x) => x.id === refs[0]);
    const response =
      sheet && /変更|修正|変え|提案/.test(text)
        ? "選択箇所と相談内容を変更理由に残します。Grilling で仕様案を編集し、変更案を作成してください。"
        : sheet && /実現|実装|検証|達成|残/.test(text)
          ? "未実装は「" +
            sheet.ac.at(-1) +
            "」です。実装済みでも「" +
            sheet.ac.at(-2) +
            "」は未検証です。目的の達成には別途、利用者による確認が必要です。"
          : d
            ? d.id + "　" + d.title + "。" + d.why + "。"
            : "判断番号やキーワードで台帳を検索できます。例：総合スコア";
    if (/変更|修正|変え|提案/.test(text) && !local.reason) local.reason = text;
    local.chat.push({
      ask: [local.quote, text].filter(Boolean).join("\n"),
      answer: response,
    });
    local.prompt = "";
    tick().then(() =>
      document.querySelector(".conversation")?.scrollTo(0, 1e6),
    );
  }
  function explain(detail: string) {
    local.focus = detail;
    tick().then(() =>
      document
        .querySelector(".evidenceInfo")
        ?.scrollIntoView({ block: "nearest" }),
    );
  }
  function nodes(i: number) {
    if (!sheet) return [];
    const done = i < sheet.ac.length - 1,
      pass = i < sheet.ac.length - 2;
    return [
      ["目的", sheet.goal],
      ["ニーズ", sheet.need],
      ["仕様", sheet.id + " v1 · " + sheet.title],
      ["AC-" + (i + 1), sheet.ac[i]],
      ["実装", done ? sheet.code + ".go #" + (i + 1) : "未実装"],
      ["検証", pass ? "合格 · T-0" + (i + 1) : "未検証"],
    ];
  }
  function details(i: number) {
    const row = nodes(i);
    return (
      row[3].join("　") +
      " ／ " +
      row[4][1] +
      " ／ " +
      row[5][1] +
      (row[5][1] === "未検証"
        ? "（v1 の実行記録なし）"
        : "（v1 · 期待結果と一致）")
    );
  }
</script>

<svelte:window onmouseup={selection} />
{#snippet entry(key: string)}
  <button class={["entry", { here: key === id }]} onclick={() => open(key)}>
    {#if key.startsWith("SPEC")}<File />{:else}<Book />{/if}{label(
      key,
    )}{#if key === index}<small>{decisions.length}</small>{/if}
  </button>
{/snippet}
{#snippet links(keys: string[])}
  {#each keys as key}
    <button class="ref" onclick={() => open(key)}>
      <strong>{key}</strong>{decisions.find((d) => d.id === key)?.title}<Arrow
      />
    </button>
  {/each}
{/snippet}
<div class="studio">
  {#if studio.tree}
    <div class="explorer">
      <div class="line">
        <Box /><b>Demiurge</b><button
          title="ツリーを閉じる"
          onclick={() => (studio.tree = false)}
        >
          <Panel />
        </button>
      </div>
      {@render entry("概要")}{@render entry("ビジョンと目標")}
      <details open>
        <summary>機能</summary>
        {#each sheets as s}{@render entry(s.id)}{/each}
      </details>
      {@render entry("制約")}{@render entry("設計")}{@render entry(
        index,
      )}{@render entry("用語集")}
      <hr />
      <small>開発活動</small>
      {#each items as a}
        <button class="activity" onclick={() => work(a)}>
          <small>{a.id} · {a.product}</small>{a.title}
        </button>
      {/each}
    </div>
  {/if}
  <div class="desk">
    <div class="docbar">
      {#if !studio.tree}<button
          title="ツリーを開く"
          onclick={() => (studio.tree = true)}
        >
          <Panel />
        </button>{/if}
      <div class="strip" bind:this={strip}>
        {#each studio.tabs as key}
          <div class={["tabdoc", { selected: key === id }]}>
            <button onclick={() => open(key)}><File />{label(key)}</button>
            <button title={label(key) + "を閉じる"} onclick={() => close(key)}>
              <Close />
            </button>
          </div>
        {/each}
      </div>
      <button class={["toggle", { here: studio.ai }]} onclick={toggleAI}>
        <AI />AI相談
      </button>
    </div>
    {#if local}
      <div
        class="panes"
        onscroll={(e) => {
          if (innerWidth <= 940) local.scroll = e.currentTarget.scrollTop;
        }}
      >
        <div class="middle">
          {#if sheet}
            <div class="tools">
              {#each views as [name, Icon]}
                <button
                  class={["viewBtn", { here: local.view === name }]}
                  onclick={() => change(name)}
                >
                  <Icon />{name}
                </button>
              {/each}
            </div>
          {/if}
          {#key id}
            <div
              class="paper"
              bind:this={page}
              onscroll={(e) => {
                if (innerWidth > 940) local.scroll = e.currentTarget.scrollTop;
              }}
            >
              <div class="inner">
                {#if sheet}
                  <div class="meta">
                    {sheet.id}　/　v1　<span>合意版の例</span>
                  </div>
                  <h1>{sheet.title}</h1>
                  {#if grill}
                    <p>
                      次の版で変えたいことを整理します。回答はいつでも見直せます。
                    </p>
                    <button
                      class="link"
                      onclick={() =>
                        questions.forEach((q, i) => {
                          if (!local.answers[i]) answer(i, q[1]);
                        })}
                    >
                      <AI />未回答に推奨案を一括採用
                    </button>
                    {#each questions as q, i}
                      <div class="question">
                        <h2>{i + 1}. {q[0]}</h2>
                        {#each [q[1], q[2], "保留"] as opt, n}
                          <button
                            class={[
                              "option",
                              { here: local.answers[i] === opt },
                            ]}
                            onclick={() => answer(i, opt)}
                          >
                            {local.answers[i] === opt ? "◉" : "○"}　{opt}{n ===
                            0
                              ? "　推奨"
                              : ""}
                          </button>
                        {/each}
                        <input
                          aria-label={"自由回答" + (i + 1)}
                          placeholder="自分の案を書く"
                          value={q.includes(local.answers[i]) ||
                          local.answers[i] === "保留"
                            ? ""
                            : local.answers[i]}
                          oninput={(e) => answer(i, e.currentTarget.value)}
                        />
                        <p>推奨理由　{q[3]}</p>
                        <details>
                          <summary>深掘り</summary>
                          <p>
                            {i === 0
                              ? "代替案「" +
                                q[2] +
                                "」を選ぶとき、どんな利用場面で推奨案より役立ちますか？"
                              : "観察する人は誰ですか？「" +
                                sheet.goal +
                                "」と言える具体的な場面を自由回答に加えてください。"}
                          </p>
                        </details>
                      </div>
                    {/each}
                  {:else}
                    {#if local.view === "文書"}
                      <h2>目的</h2>
                      <p>{sheet.goal}</p>
                      <div class="need">{sheet.need}</div>
                      <h2>期待する振る舞い</h2>
                      <p>{sheet.rule}</p>
                    {:else if local.view === "構造"}
                      {#each [["目的", sheet.goal], ["ニーズ", sheet.need], ["仕様", sheet.rule]] as row}
                        <details open class="branch">
                          <summary>{row[0]}</summary>
                          <p>{row[1]}</p>
                        </details>
                      {/each}
                    {/if}
                    {#if local.view === "関係図"}
                      <div class="line">
                        <label>
                          <input
                            type="checkbox"
                            bind:checked={local.only}
                            onchange={() => (local.focus = "")}
                          /> 未検証のみ
                        </label>
                        <button
                          class={["viewBtn", { here: local.impact }]}
                          onclick={() => (local.impact = !local.impact)}
                        >
                          変更の影響
                        </button>
                      </div>
                      <p>
                        点線は影響の候補です。矢印で関係の根拠を確認できます。
                      </p>
                      <div class="graph">
                        {#each nodes(0).slice(0, 3) as node, j}
                          <button
                            class="node"
                            onclick={() =>
                              explain(
                                node.join("　") +
                                  (j === 2 ? "　" + sheet?.rule : ""),
                              )}
                          >
                            <strong>{node[0]}</strong>{node[1]}
                          </button>
                          {#if j < 2}<button
                              title="関係の根拠"
                              onclick={() =>
                                explain(
                                  refs[0] +
                                    " に基づく設計例　" +
                                    node[0] +
                                    " を具体化",
                                )}
                            >
                              ↓
                            </button>{/if}
                        {/each}
                        <div class="branches">
                          {#each sheet.ac as ac, i}
                            {#if !local.only || i >= sheet.ac.length - 2}
                              <div class={["path", { impact: local.impact }]}>
                                {#each nodes(i).slice(3) as node, j}
                                  <button
                                    title="関係の根拠"
                                    onclick={() =>
                                      explain(
                                        [
                                          "仕様を具体化した条件 · 設計例",
                                          "実装との対応 · AI推定、関連のみでは未検証",
                                          "条件ごとの実行記録 · モック",
                                        ][j] +
                                          " ／ " +
                                          details(i),
                                      )}
                                  >
                                    ↓
                                  </button>
                                  <button
                                    class="node"
                                    onclick={() => explain(details(i))}
                                  >
                                    <strong>{node[0]}</strong>{node[1]}
                                  </button>
                                {/each}
                              </div>
                            {/if}
                          {/each}
                        </div>
                      </div>
                      {#if local.impact}<p>
                          影響候補　全 {sheet.ac.length} 条件の実装と検証を再確認。利用者への影響は不明です。
                        </p>{/if}
                    {:else}
                      <h2>受け入れ条件 <small>{sheet.ac.length} 件</small></h2>
                      <div class="grid labels">
                        <span>条件</span><span>実装</span><span>検証</span>
                      </div>
                      {#each sheet.ac as ac, i}
                        <button
                          class="grid"
                          onclick={() => explain(details(i))}
                        >
                          <span><small>AC-{i + 1}</small>{ac}</span><span>
                            {i === sheet.ac.length - 1 ? "未実装" : "実装済み"}
                          </span><span
                            class={i < sheet.ac.length - 2 ? "pass" : "wait"}
                          >
                            {i < sheet.ac.length - 2 ? "✓ 合格" : "○ 未検証"}
                          </span>
                        </button>
                      {/each}
                    {/if}
                    {#if local.focus}<div class="need evidenceInfo">
                        {local.focus}<br /><button
                          class="link"
                          onclick={() => discuss(local.focus)}
                        >
                          <AI />ここを相談
                        </button>
                      </div>{/if}
                    <p>目的の達成　未評価　·　利用者による確認が必要です。</p>
                    <h2>関連する判断</h2>
                    {@render links(refs)}
                    <h2>関連コードと変更</h2>
                    <p>{sheet.code}.go　·　実装・検証はモック</p>
                    {#each items.filter((a) => local.changes.includes(a.id) || (id === "SPEC-01" && a.id === "CHANGE-001") || (id === "SPEC-04" && a.id === "CHANGE-002")) as a}
                      <button class="ref" onclick={() => work(a)}>
                        {a.id}　{a.title}<Arrow />
                      </button>
                    {/each}
                  {/if}
                {:else if decision}
                  <div class="meta">PHASE 0　/　{decision.round}</div>
                  <h1>{id}　{decision.title}</h1>
                  <h2>判断の背景</h2>
                  <p>{decision.why}</p>
                  <button
                    class="link"
                    onclick={() => {
                      studio.filter = "";
                      studio.round = decision!.round;
                      open(index);
                    }}
                  >
                    このラウンドの判断を見る <Arrow />
                  </button>
                  <h2>関連する仕様例</h2>
                  {#each sheets.filter( (s) => s.refs.includes(id) ) as s}{@render entry(
                      s.id,
                    )}{:else}<p>直接の関連付けはありません。</p>{/each}
                {:else if topic}
                  <div class="meta">DEMIURGE　/　PHASE 0</div>
                  <h1>{id}</h1>
                  <p>{topic[1]}</p>
                  <h2>判断の出所</h2>
                  {@render links(refs)}
                  <h2>機能仕様の例</h2>
                  {#each sheets as s}{@render entry(s.id)}{/each}
                {:else}
                  <div class="meta">PHASE 0　/　判断台帳</div>
                  <h1>意思決定</h1>
                  <input
                    placeholder="Q番号・判断・背景を検索"
                    bind:value={studio.filter}
                    oninput={() => (studio.round = "")}
                  />
                  <select aria-label="ラウンド" bind:value={studio.round}>
                    <option value="">
                      全ラウンド
                    </option>{#each [...new Set(decisions.map((d) => d.round))] as r}<option>
                        {r}
                      </option>{/each}
                  </select>
                  <p>{results.length} / {decisions.length} 件</p>
                  {@render links(results.map((d) => d.id))}
                {/if}
              </div>
            </div>
          {/key}
        </div>
        {#if grill || studio.ai}
          <div class="side">
            {#if grill}
              <div class="line">
                <Book /><b>仕様の変更案</b><button
                  title="文書に戻る"
                  onclick={() => change("文書")}
                >
                  <Close />
                </button>
              </div>
              <h2>合意候補　{accepted.length} 件</h2>
              {#each accepted as a}<p>✓ {a}</p>{/each}
              <h2>未決事項</h2>
              {#each questions as q, i}{#if !local.answers[i] || local.answers[i] === "保留"}<p>
                    {local.answers[i] || "未回答"} · {q[0]}
                  </p>{/if}{/each}
              {#if accepted.length === 2}<p>なし</p>{/if}
              <h2>仕様案</h2>
              {#if local.quote}<div class="need">
                  相談箇所　{local.quote}
                </div>{/if}
              <input
                aria-label="変更理由"
                placeholder="変更理由を追加"
                bind:value={local.reason}
              />
              <textarea
                aria-label="仕様案"
                rows="8"
                bind:value={local.draft}
                oninput={() => (local.edited = true)}></textarea>
              {#if local.edited}<p>
                  手編集を保持中です。回答は自動反映されません。
                </p>
                <button
                  class="link"
                  onclick={() => {
                    local.edited = false;
                    local.draft = suggested;
                  }}
                >
                  回答から作り直す
                </button>{/if}
              <button
                class="primary"
                disabled={!local.draft.trim() ||
                  local.draft.trim() === sheet?.rule}
                onclick={create}
              >
                変更案を作成 <Arrow />
              </button>
            {/if}
            {#if studio.ai}
              <div class="line">
                <AI /><b>AI相談</b><button
                  title="相談を閉じる"
                  onclick={() => (studio.ai = false)}
                >
                  <Close />
                </button>
              </div>
              <div class="conversation">
                <small>参照中　/　{label(id)}</small>
                {#if sheet}
                  <p>仕様の一節を選択して、気になる点を相談できます。</p>
                  {#each ["まだ実現できていないことは？", "この仕様にした理由は？"] as q}
                    <button class="option" onclick={() => ask(q)}>{q}</button>
                  {/each}
                  <button class="link" onclick={() => change("Grilling")}>
                    <Chat />Grilling で変更を詰める
                  </button>
                {:else}<p>判断番号やキーワードで背景を確認できます。</p>{/if}
                {#each local.chat as c}<div class="need">{c.ask}</div>
                  <p>{c.answer}</p>{/each}
              </div>
              <div class="ask">
                {#if local.quote}<button
                    title="引用を外す"
                    class="quote"
                    onclick={() => (local.quote = "")}
                  >
                    {local.quote.slice(0, 65)}<Close />
                  </button>{/if}
                <textarea
                  aria-label="AIに相談"
                  rows="3"
                  placeholder="この内容について相談…"
                  bind:value={local.prompt}
                  onkeydown={(e) => {
                    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
                      e.preventDefault();
                      ask(local.prompt);
                    }
                  }}></textarea>
                <div class="line">
                  <small>定型応答 · モック</small><button
                    class="primary"
                    aria-label="送信"
                    disabled={!local.prompt.trim()}
                    onclick={() => ask(local.prompt)}
                  >
                    <Send />
                  </button>
                </div>
              </div>
            {/if}
          </div>
        {/if}
      </div>
    {/if}
  </div>
</div>

<style>
  input[type="checkbox"] {
    width: auto;
    margin: 0;
    accent-color: var(--teal);
  }
  label {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
  }
  .studio,
  .desk,
  .middle,
  .panes,
  .docbar,
  .strip,
  .tabdoc,
  .line,
  .tools,
  .side {
    display: flex;
    min-width: 0;
    min-height: 0;
  }
  .studio {
    height: 100%;
    position: relative;
    background: var(--surface);
    overflow: hidden;
  }
  .studio :global(.lucide) {
    width: 16px;
    height: 16px;
  }
  button,
  select,
  input,
  textarea {
    font-size: 13px;
  }
  button:hover,
  summary:hover {
    color: var(--teal);
    background: var(--bg);
  }
  button.primary:hover {
    background: #096358;
    color: white;
  }
  .explorer,
  .side,
  .paper,
  .conversation {
    overflow: auto;
  }
  .explorer {
    flex: none;
    width: 225px;
    background: var(--bg);
    padding: 10px;
    border-right: 1px solid var(--border);
  }
  .line,
  .tools,
  .docbar,
  .tabdoc {
    align-items: center;
    gap: 8px;
  }
  .line {
    min-height: 40px;
    padding: 0 8px;
  }
  .line button:last-child,
  .entry small,
  .ref :global(svg) {
    margin-left: auto;
  }
  .line button {
    padding: 6px;
    border-radius: 6px;
  }
  .entry,
  .activity,
  .ref,
  .option {
    width: 100%;
    text-align: left;
    justify-content: flex-start;
    padding: 9px;
    border-radius: 6px;
  }
  .entry:hover,
  .activity:hover {
    background: var(--surface);
  }
  .activity {
    display: grid;
    gap: 2px;
    font-size: 12px;
  }
  .explorer > small {
    display: block;
    margin: 18px 9px 6px;
  }
  details .entry {
    padding-left: 20px;
  }
  summary {
    padding: 8px;
    font-weight: 600;
  }
  summary:before {
    content: "▸";
    margin-right: 8px;
  }
  details[open] > summary:before {
    content: "▾";
  }
  .desk,
  .middle,
  .side {
    flex-direction: column;
  }
  .desk,
  .middle,
  .panes,
  .strip,
  .paper {
    flex: 1;
  }
  .docbar,
  .tools {
    border-bottom: 1px solid var(--border);
    padding: 0 12px;
    flex: none;
  }
  .docbar {
    background: var(--bg);
    height: 43px;
    padding-left: 6px;
  }
  .strip {
    height: 100%;
    overflow: auto;
    scrollbar-width: thin;
  }
  .tabdoc {
    padding: 0 12px;
    border-right: 1px solid var(--border);
    color: var(--muted);
    white-space: nowrap;
  }
  .selected {
    background: var(--surface);
    color: var(--teal);
    box-shadow: inset 0 2px var(--teal);
  }
  .toggle,
  .viewBtn {
    padding: 6px 10px;
    border-radius: 6px;
    white-space: nowrap;
    font-size: 12px;
  }
  .tools {
    padding: 9px 16px;
    overflow: auto;
    gap: 3px;
  }
  .viewBtn:last-child {
    margin-left: auto;
    color: var(--teal);
    border: 1px solid var(--border);
  }
  .here {
    background: var(--soft);
    color: var(--teal);
    font-weight: 600;
  }
  .inner {
    max-width: 890px;
    margin: auto;
    padding: 32px clamp(18px, 3vw, 54px) 65px;
    overflow-wrap: anywhere;
  }
  .meta,
  strong,
  .link,
  .pass {
    color: var(--teal);
  }
  .meta {
    font-size: 12px;
    letter-spacing: 0.06em;
    font-weight: 600;
  }
  .meta span,
  .pass,
  .wait {
    background: var(--soft);
    border-radius: 5px;
    padding: 3px 7px;
    font-size: 12px;
    width: fit-content;
  }
  .wait {
    background: #fff2d8;
    color: #915600;
  }
  h1 {
    margin: 9px 0 22px;
  }
  h2 {
    margin: 26px 0 10px;
    font-size: 16px;
  }
  .need,
  .branch {
    border-left: 3px solid #4ab49f;
    background: var(--bg);
    padding: 11px 16px;
    margin: 12px 0;
    font-size: 13px;
    white-space: pre-line;
  }
  .grid {
    display: grid;
    grid-template-columns: 1fr 78px 80px;
    text-align: left;
    width: 100%;
    align-items: center;
    border-bottom: 1px solid var(--border);
    padding: 13px 9px;
    font-size: 13px;
  }
  .grid small {
    display: inline-block;
    width: 47px;
  }
  .labels {
    background: var(--bg);
    padding: 8px 9px;
    color: var(--muted);
    gap: 8px;
    font-size: 12px;
  }
  .ref {
    border-bottom: 1px solid var(--border);
    border-radius: 0;
    padding: 13px 4px;
  }
  .ref strong {
    min-width: 40px;
  }
  .side {
    width: clamp(286px, 23vw, 360px);
    border-left: 1px solid var(--border);
    padding: 10px 17px 17px;
    flex: none;
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .side > * {
    flex: none;
  }
  .side .line {
    padding: 0;
  }
  .side h2 {
    font-size: 14px;
    margin: 16px 0 4px;
  }
  .side p {
    margin: 9px 0;
  }
  .side > .primary {
    margin: 12px 0;
  }
  .side .conversation {
    flex: 1;
    min-height: 175px;
    padding: 15px 0;
  }
  .option,
  .ask,
  .question,
  .node {
    border: 1px solid var(--border);
    margin: 6px 0;
    border-radius: 8px;
  }
  .ask,
  .question {
    padding: 12px;
  }
  .ask textarea {
    border: none;
    padding: 4px;
  }
  textarea,
  select,
  input:not([type="checkbox"]) {
    color: inherit;
    width: 100%;
    padding: 10px;
    background: var(--surface);
    border-radius: 6px;
    border: 1px solid var(--border);
    margin: 5px 0;
  }
  .question h2 {
    margin: 4px 0 8px;
  }
  .question p,
  .quote {
    font-size: 12px;
    color: var(--muted);
    margin: 6px 0;
  }
  .graph,
  .path {
    display: flex;
    flex-direction: column;
    align-items: center;
  }
  .node {
    padding: 10px;
    font-size: 12px;
    flex-direction: column;
    width: 100%;
    background: var(--bg);
    margin: 2px 0;
    gap: 3px;
  }
  .branches {
    display: flex;
    gap: 6px;
    width: 100%;
    overflow: auto;
  }
  .path {
    flex: 1;
    min-width: 100px;
    padding: 3px;
  }
  .path .node:nth-child(2) {
    flex: 1;
  }
  .impact {
    outline: 1px dashed var(--teal);
    outline-offset: -1px;
    background: var(--soft);
  }
  @media (max-width: 1050px) {
    .explorer {
      width: 185px;
    }
    .entry {
      font-size: 12px;
    }
    .tools {
      padding-inline: 6px;
    }
    .grid {
      grid-template-columns: 1fr 58px 68px;
    }
    .viewBtn {
      padding: 6px;
    }
  }
  @media (max-width: 940px) {
    .panes {
      overflow: auto;
      display: block;
    }
    .middle {
      min-height: 0;
    }
    .side {
      width: 100%;
      border-top: 1px solid var(--border);
      overflow: visible;
    }
    .side .conversation {
      max-height: 350px;
    }
    .tools {
      position: sticky;
      top: 0;
      background: var(--surface);
      z-index: 1;
    }
    .inner {
      padding-bottom: 22px;
    }
  }
  @media (max-width: 799px) {
    .explorer {
      position: absolute;
      z-index: 3;
      inset: 0 auto 0 0;
      width: 230px;
      box-shadow: 8px 0 30px #12252a26;
    }
    .grid {
      grid-template-columns: 1fr 54px 66px;
      font-size: 12px;
      padding-inline: 1px;
    }
    .grid small {
      display: block;
    }
    .viewBtn :global(svg) {
      display: none;
    }
  }
</style>
