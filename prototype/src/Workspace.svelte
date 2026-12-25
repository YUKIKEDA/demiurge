<script lang="ts">
  import { tick } from "svelte";
  import Sparkles from "@lucide/svelte/icons/sparkles";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import ArrowRight from "@lucide/svelte/icons/arrow-right";
  import Check from "@lucide/svelte/icons/check";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import Clock from "@lucide/svelte/icons/clock";
  import Pause from "@lucide/svelte/icons/pause";
  import Play from "@lucide/svelte/icons/play";
  import Square from "@lucide/svelte/icons/square";
  import PanelRight from "@lucide/svelte/icons/panel-right";
  import Maximize2 from "@lucide/svelte/icons/maximize-2";
  import Minimize2 from "@lucide/svelte/icons/minimize-2";
  import Pencil from "@lucide/svelte/icons/pencil";
  import FileText from "@lucide/svelte/icons/file-text";
  import GitBranch from "@lucide/svelte/icons/git-branch";
  import CheckCircle2 from "@lucide/svelte/icons/circle-check-big";
  import CircleDashed from "@lucide/svelte/icons/circle-dashed";
  import ClipboardCopy from "@lucide/svelte/icons/clipboard-copy";
  import { steps, reply, type Stage, type Activity } from "./model";
  import Status from "./Status.svelte";
  import Evidence from "./Evidence.svelte";
  let {
    a,
    tab,
    select,
  }: { a: Activity; tab: string; select: (s: string) => void } = $props();
  import { untrack } from "svelte";
  let layout = $state<"split" | "chat" | "doc">(
    innerWidth < 1050 && untrack(() => a.stage) !== "壁打ち中"
      ? "doc"
      : innerWidth < 1050
        ? "chat"
        : "split",
  );
  let text = $state(""),
    draft = $state(""),
    conditions = $state(""),
    reason = $state(""),
    outcome = $state(""),
    copied = $state(false);
  let edit: HTMLDialogElement,
    sendBack: HTMLDialogElement,
    approve: HTMLDialogElement,
    chatbox = $state<HTMLDivElement>();
  let one = $derived(a.id === "CHANGE-001");
  let check = $derived(a.stage === "レビュー待ち");
  let handoff = $derived(
    [
      a.id + " v" + a.revision + " " + a.title,
      "目的　" + a.goal,
      "承認済み　" + a.approved,
      "判断理由　" + a.reason,
      ...(one
        ? [
            "出所　DEC-05 / Q43・Q49・Q146",
            "却下案　仕様単位の成功を全条件に適用する互換動作",
          ]
        : []),
      ...a.requests.map((r) => "差し戻し　" + r),
      "制約　期待結果を無断変更しない。対象外の変更は別途提案する。",
      "検証条件\n" + a.criteria.join("\n"),
      "未決事項　" +
        (a.stage === "回答待ち"
          ? "対象版を固定して検証に進むか"
          : one
            ? "複数回実行時の採用規則は未決。今回の範囲外。"
            : "なし"),
    ].join("\n\n"),
  );
  $effect(() => {
    a.chat.length;
    layout;
    tick().then(() => {
      if (chatbox) chatbox.scrollTop = chatbox.scrollHeight;
    });
  });
  function change(stage: Stage, log: string) {
    a.stage = stage;
    a.log.push(log);
  }
  function remember() {
    if (a.proposal)
      a.history.push({
        revision: a.revision,
        proposal: a.proposal,
        criteria: [...a.criteria],
      });
  }
  function modify() {
    draft = a.proposal;
    conditions = a.criteria.join("\n");
    edit.showModal();
  }
  function update() {
    const items = conditions
      .split("\n")
      .map((c) => c.trim())
      .filter(Boolean);
    if (!draft.trim() || !items.length) return;
    remember();
    a.proposal = draft.trim();
    a.criteria = items;
    a.revision++;
    change("壁打ち中", "提案 v" + a.revision + " に更新");
    edit.close();
    select("変更内容");
  }
  function add(request: string) {
    if (a.approved) return;
    remember();
    a.proposal = (a.proposal + "\n" + request).trim();
    if (!a.criteria.length) a.criteria.push(request);
    a.revision++;
    change("壁打ち中", "会話から提案 v" + a.revision + " に追記");
    select("変更内容");
  }
  function ask(message: string) {
    message = message.trim();
    if (!message) return;
    a.chat.push({ user: true, text: message });
    let answer = reply(a, message);
    if (
      !a.approved &&
      one &&
      /未確認に|未検証に|根拠を表示|例外を認めない/.test(message)
    ) {
      add(message);
      answer =
        "ご要望を提案に追記しました。以前の内容も履歴に残っています。受け入れ条件に追加する場合は直接編集してください。";
    } else if (
      !a.proposal &&
      !/理由|なぜ|影響|進捗|不足|未決|未検証/.test(message)
    ) {
      add(message);
      answer =
        "提案と最初の受け入れ条件に反映しました。どの状況でこの条件を確認しますか？「変更内容」で直接編集できます。";
    }
    a.chat.push({ user: false, text: answer });
    text = "";
  }
  function revise() {
    a.requests.push(reason.trim());
    a.chat.push(
      { user: true, text: "差し戻し理由：" + reason.trim() },
      {
        user: false,
        text: "レビューを取り下げました。修正内容を確認して再提出してください。",
      },
    );
    change("壁打ち中", "v" + a.revision + " を差し戻し：" + reason.trim());
    reason = "";
    sendBack.close();
    modify();
  }
  function switchAgent(agent: string) {
    copied = false;
    a.agent = agent;
    a.log.push(agent + " に引き継ぎ");
    a.chat.push({
      user: false,
      text:
        agent +
        " に切り替えました。" +
        (a.approved
          ? "活動から承認版 v" + a.revision + " と制約を取得しました。"
          : "現在の提案と未決事項を確認しました。"),
    });
  }
  function showDoc() {
    layout = innerWidth < 1050 ? "doc" : "split";
  }
</script>

<div class={["workspace", { solo: layout !== "split" }]}>
  {#if layout !== "chat"}
    <article>
      <div class="row">
        <small>{a.product}　/　{a.id}</small><Status stage={a.stage} />
        <div class="spacer"></div>
        <button
          class="icon"
          aria-label="会話の表示切替"
          onclick={() =>
            (layout =
              layout === "split"
                ? "doc"
                : innerWidth < 1050
                  ? "chat"
                  : "split")}
        >
          <PanelRight />
        </button>
      </div>
      <h1>{a.title}</h1>
      <div class="tabs">
        {#each ["概要", "変更内容", "実装", "検証", "履歴"] as t}<button
            class={["", { selected: t === tab }]}
            onclick={() => select(t)}
          >
            {t}
          </button>{/each}
      </div>
      {#if tab === "概要"}
        <h2>目的</h2>
        <p>{a.goal}</p>
        <h2 class="space">
          {a.approved ? "承認した仕様" : "検討中の仕様"} · v{a.revision}
        </h2>
        <p class="pre">
          {a.proposal ||
            "会話で狙いを具体化するか、変更内容を直接編集してください。"}
        </p>
        <h2 class="space">判断の背景</h2>
        <p>{a.reason}</p>
        {#if one}<div class="info">
            DEC-05 · Q43 / Q49<br
            />ACごとに適合を判定し、静的な関連付けと実行結果を区別します。<br
            />未決事項　複数回実行した場合の採用規則
          </div>{/if}
        <button class="secondary" onclick={() => select("変更内容")}>
          変更内容を確認 <ArrowRight />
        </button>
      {:else if tab === "変更内容"}
        <div class="sectionTitle">
          <h2>{a.approved ? "承認版" : "変更案"} v{a.revision}</h2>
          {#if !a.approved}<button class="secondary" onclick={modify}>
              <Pencil />直接編集
            </button>{/if}
        </div>
        <div class="diff">
          <div>−　{a.before}</div>
          <div class="pre">＋　{a.proposal || "内容を入力してください"}</div>
        </div>
        <p>{a.reason}</p>
        {#if a.requests.length}<div class="info pre">
            直近の差し戻し　{a.requests.at(-1)}
          </div>{/if}
        <details class="card">
          <summary><GitBranch />影響範囲 <ChevronDown /></summary>
          <div class="detail">
            {one
              ? "対象候補　AC集計、品質ゲート、既存の互換テスト。旧ルールで合格だった条件が未検証に変わります。"
              : "対象　" +
                a.title +
                " と関連テスト。その他の影響は未調査です。"}
          </div>
        </details>
        <h2 class="space">受け入れ条件 <small>{a.criteria.length}件</small></h2>
        {#each a.criteria as c, i}<div class="criterion">
            <small>AC-{String(i + 1).padStart(2, "0")}</small>{c}
          </div>{/each}
        <div class="actions">
          {#if check}
            <button class="secondary" onclick={() => sendBack.showModal()}>
              差し戻す
            </button>
            <button class="primary" onclick={() => approve.showModal()}>
              <Check />v{a.revision} を承認
            </button>
          {:else if !a.approved}
            <button
              class="primary"
              disabled={!a.proposal || !a.criteria.length}
              onclick={() =>
                change("レビュー待ち", "v" + a.revision + " をレビューに提出")}
            >
              レビューに提出 <ArrowRight />
            </button>
          {:else}<button class="primary" onclick={() => select("実装")}>
              実装を確認 <ArrowRight />
            </button>{/if}
        </div>
      {:else if tab === "実装"}
        {#if !a.approved}<p>
            変更案の承認後に、合意した版をエージェントへ渡します。
          </p>
          <button class="primary" onclick={() => select("変更内容")}>
            変更案を確認
          </button>
        {:else}
          <h2>作業の引き継ぎ</h2>
          <div class="row space">
            <select
              class="field"
              aria-label="実装エージェント"
              value={a.agent}
              onchange={(e) => switchAgent(e.currentTarget.value)}
            >
              {#each ["Demiurge AI", "Codex", "Claude Code"] as agent}<option
                  value={agent}
                >
                  {agent}（モック）
                </option>{/each}
            </select>
            <button
              class="secondary"
              onclick={async () => {
                try {
                  await navigator.clipboard.writeText(handoff);
                  copied = true;
                } catch {
                  copied = false;
                  document
                    .querySelector("details.handoff")
                    ?.setAttribute("open", "");
                }
              }}
            >
              <ClipboardCopy />{copied ? "コピー済み" : "引き継ぎをコピー"}
            </button>
          </div>
          <details class="card handoff">
            <summary>引き継ぐ情報 · v{a.revision}<ChevronDown /></summary>
            <div class="detail pre">{handoff}</div>
          </details>
          {#if a.step >= 2 && one}<details class="card">
              <summary>実装差分の例 · モック<ChevronDown /></summary>
              <div class="detail">
                internal/verify/evidence.go · 判定規則の抜粋（疑似コード）
              </div>
              <div class="diff">
                <div>−　仕様に対応するテストが成功 → 全条件を合格</div>
                <div>＋　対象版と各条件の根拠を照合 → 合格または未検証</div>
              </div>
            </details>{/if}
          <h2 class="space">実装の進捗 <small>シミュレーション</small></h2>
          {#each steps as step, i}<div class="criterion">
              {#if i < a.step}<CheckCircle2 class="green" />{:else}<CircleDashed
                  class={a.stage === "実装中" && i === a.step ? "spin" : ""}
                />{/if}{step}
            </div>{/each}
          {#if a.stage === "回答待ち"}
            <div class="info">
              承認版 v{a.revision} を固定して、最初の条件のテストを実行してよいですか？
            </div>
          {/if}
          <div class="actions">
            {#if a.stage === "承認済み"}<button
                class="primary"
                onclick={() => change("実装中", a.agent + " が模擬実装を開始")}
              >
                <Play />模擬実装を開始
              </button>
            {:else if a.step < 4}
              <button
                class="secondary"
                onclick={() => {
                  a.step = 0;
                  change("承認済み", "模擬作業を中止");
                }}
              >
                <Square />中止
              </button>
              {#if a.stage === "回答待ち"}<button
                  class="primary"
                  onclick={() => {
                    a.step = 3;
                    change("実装中", "対象版を確認して再開");
                  }}
                >
                  確認して再開
                </button>
              {:else if a.stage === "一時停止"}<button
                  class="primary"
                  onclick={() => change("実装中", "再開")}
                >
                  再開
                </button>
              {:else}<button
                  class="secondary"
                  onclick={() => change("一時停止", "一時停止")}
                >
                  <Pause />一時停止
                </button>{/if}
            {:else}<button class="primary" onclick={() => select("検証")}>
                検証結果へ
              </button>{/if}
          </div>
        {/if}
      {:else if tab === "検証"}
        <Evidence {a} />
        {#if a.stage === "検証待ち"}<p>
            未確認の条件を模擬実行し、成功例を確認できます。
          </p>
          <button
            class="primary"
            onclick={() => {
              a.passed = a.criteria.length;
              change("受入待ち", "残りの条件で模擬成功を記録");
            }}
          >
            残りの条件を模擬検証
          </button>
        {:else if a.stage === "受入待ち" || a.stage === "完了"}
          {#if a.stage === "受入待ち"}<div class="space">
              <button
                class="primary"
                onclick={() => change("完了", "実装を受け入れ")}
              >
                実装を受け入れる
              </button>
            </div>{/if}
          <h2 class="space">利用者の成果評価</h2>
          <p>
            {a.result ||
              (a.id === "CHANGE-003"
                ? "目標未達 · 42秒"
                : "未評価 · 仕様の合否とは別に記録します。")}
          </p>
          <input
            placeholder="気づいた効果や残る課題"
            bind:value={outcome}
          /><button
            class="secondary"
            disabled={!outcome.trim()}
            onclick={() => {
              a.result = outcome;
              a.log.push("成果評価：" + outcome);
              outcome = "";
            }}
          >
            評価を記録
          </button>
        {:else if a.approved}<button
            class="secondary space"
            onclick={() => select("実装")}
          >
            実装に進む
          </button>{/if}
      {:else}
        <h2>活動の履歴</h2>
        {#each [...a.history].reverse() as prior}
          <details class="card">
            <summary>変更前の提案 v{prior.revision}<ChevronDown /></summary>
            <div class="detail pre">
              {prior.proposal}
              <hr />
              {prior.criteria.join("\n")}
            </div>
          </details>
        {/each}
        {#each [...a.log].reverse() as log}<div class="criterion">
            <Clock />{log}
          </div>{/each}
      {/if}
    </article>
  {/if}
  {#if layout !== "doc"}
    <section class="chat">
      <div class="row">
        <h2><Sparkles />{a.agent}</h2>
        <small>モック</small>
        <div class="spacer"></div>
        <button
          class="icon"
          aria-label="会話の拡大切替"
          onclick={() => (layout = layout === "split" ? "chat" : "split")}
        >
          {#if layout === "split"}<Maximize2 />{:else}<Minimize2 />{/if}
        </button>
        <button
          class="icon"
          aria-label="文書を表示"
          onclick={() => (layout = "doc")}
        >
          <FileText />
        </button>
      </div>
      <button
        class="context"
        onclick={() => {
          showDoc();
          select(a.proposal ? "変更内容" : "概要");
        }}
      >
        {a.id}　{a.title}
      </button>
      <div class="messages" bind:this={chatbox}>
        <p>
          {one
            ? "旧版の集計では、条件別の根拠がなくても検証済みになる場合があります。互換性を残すか、条件ごとの確認を優先するかが今回の論点です。"
            : "「" + a.title + "」について相談できます。"}
        </p>
        {#each a.chat as m}
          <div class={["message", { user: m.user }]}>
            {m.text}
            {#if m.user && !a.approved && !a.proposal.includes(m.text)}<button
                class="attach"
                onclick={() => add(m.text)}
              >
                ＋ 提案に追加
              </button>{/if}
          </div>
        {/each}
      </div>
      <div class="row wrap">
        {#if one && !a.approved && !a.proposal.includes("根拠を表示")}<button
            class="chip"
            onclick={() => ask("判定の根拠を表示する")}
          >
            ＋ 根拠の表示を提案に追加
          </button>{/if}{#each ["変更の理由は？", "影響範囲は？", "未検証は？"] as q}<button
            class="chip"
            onclick={() => ask(q)}
          >
            {q}
          </button>{/each}
      </div>
      <div class="composer">
        <textarea
          placeholder="相談や追加の要望を入力…"
          aria-label="相談を続ける"
          bind:value={text}
          onkeydown={(e) => {
            if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
              e.preventDefault();
              ask(text);
            }
          }}></textarea>
        <div class="row">
          <small>シナリオに沿った模擬応答</small>
          <div class="spacer"></div>
          <button
            class="send"
            aria-label="送信"
            disabled={!text.trim()}
            onclick={() => ask(text)}
          >
            <ArrowUp />
          </button>
        </div>
      </div>
    </section>
  {/if}
</div>
<dialog bind:this={edit}>
  <h2>提案を編集</h2>
  <p>仕様</p>
  <textarea class="field" bind:value={draft}></textarea>
  <p>受け入れ条件（1行に1件）</p>
  <textarea class="field tall" bind:value={conditions}></textarea>
  <div class="actions">
    <button class="secondary" onclick={() => edit.close()}>
      キャンセル
    </button><button
      class="primary"
      disabled={!draft.trim() || !conditions.trim()}
      onclick={update}
    >
      下書きを保存
    </button>
  </div>
</dialog>
<dialog bind:this={sendBack}>
  <h2>変更案を差し戻す</h2>
  <p>判断の背景を次の担当者に残します。</p>
  <textarea
    class="field"
    placeholder="修正してほしい点と理由"
    bind:value={reason}></textarea>
  <div class="actions">
    <button class="secondary" onclick={() => sendBack.close()}>
      キャンセル
    </button><button class="primary" disabled={!reason.trim()} onclick={revise}>
      記録して修正する
    </button>
  </div>
</dialog>
<dialog bind:this={approve}>
  <h2>変更案 v{a.revision} を承認しますか？</h2>
  <p class="pre">{a.proposal}</p>
  <p>
    受け入れ条件 {a.criteria
      .length}件を含む版を固定します。実装やテストは実行されません。
  </p>
  <div class="actions">
    <button class="secondary" onclick={() => approve.close()}>
      戻る
    </button><button
      class="primary"
      onclick={() => {
        a.approved = a.proposal;
        change("承認済み", "v" + a.revision + " を承認");
        approve.close();
        select("実装");
      }}
    >
      承認して実装へ
    </button>
  </div>
</dialog>
