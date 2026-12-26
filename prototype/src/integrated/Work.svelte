<script>
  import {
    ids,
    context,
    needs,
    steps,
    need,
    questions,
    sources,
    related,
    observations,
    journey,
    cases,
    stages,
    next,
    current,
    baseline,
    special,
    propose,
    record,
    brief,
    conditions,
    results,
    score,
    ok,
    run,
  } from "./model.js";
  let { confirmChange, w, db, open, resume, start, download, showQ } = $props();
  let i = $derived(w.i),
    sample = $derived(special(i)),
    a = $derived(need(i)),
    old = $derived(w.rev && current(db, i) !== w),
    conflict = $derived(!w.rev && baseline(db, i)[2] !== w.base),
    weak = $derived(sample && /関連だけで2|全条件を合格/.test(w.ac + w.spec)),
    dirty = $derived(
      w.spec !== w.before || w.ac !== w.test || changes.length > 0,
    );
  let changes = $derived(
    ["対象者", "達成条件", "評価方法", "操作", "要件", "影響先"]
      .map((label, k) => [
        label,
        [...w.origin, w.originalLinks.join(" ")][k],
        [w.actor, w.goal, w.plan, w.action, w.requirement, w.links.join(" ")][
          k
        ],
      ])
      .filter((t) => t[1] !== t[2]),
  );
  let linkTarget = $state(""),
    panel = $state("判断履歴"),
    answer = $state(""),
    method = $state("未実施"),
    k = $state(0),
    comment = $state(""),
    stageRoot;
  function advance(s, event, body = "") {
    record(w, event, body);
    w.stage = s;
    stageRoot.scrollTop = 0;
  }
  function choose(c, approved = false) {
    if (w.choice && dirty && c !== "保留" && c !== "手編集" && !approved)
      return confirmChange(
        "手編集を含む現在案を履歴に残し、選択した案に置き換えますか？",
        () => choose(c, true),
      );
    if (dirty)
      record(w, "前案を保存", w.spec + " / " + w.ac + " / " + w.reason);
    propose(w, c);
    record(w, c, w.reason);
  }
  function submit() {
    advance(
      1,
      "承認依頼",
      changes.map((t) => t.join(" → ")).join("、") +
        " / " +
        w.goal +
        " / " +
        w.spec +
        " / " +
        w.ac +
        " / " +
        w.reason,
    );
  }
  function back() {
    advance(0, "差し戻し", w.comment);
    w.draft++;
    w.note = w.comment;
    w.comment = "";
  }
  function approve() {
    if (conflict || weak) return;
    w.rev = w.draft;
    w.serial = Math.max(0, ...db.work.map((a) => a.serial)) + 1;
    advance(
      2,
      "本人が承認",
      w.base +
        " → " +
        w.id +
        " r" +
        w.rev +
        " / " +
        w.reason +
        " / " +
        w.comment +
        (sample
          ? " / 関連だけで全条件を合格にする案は未確認を隠すため却下。"
          : ""),
    );
  }
  function job(s, why = "") {
    w.job = s;
    record(w, w.agent + "・" + s, why);
  }
  function ask() {
    if (!answer.trim()) return;
    let response = answer.includes("影響")
      ? "直接の対象は SP-" +
        i +
        " と AC-" +
        i +
        "。共通の判断を持つ " +
        related(i).length +
        " 仕様は要確認。"
      : answer.match(/なぜ|理由|根拠/)
        ? questions(i)
            .map((q) => "Q" + q + " " + sources[q][1])
            .join(" ／ ")
        : "確認したい結果は「" +
          w.goal +
          "」ですか？ " +
          (sample
            ? "Aだけに証拠があるとき、Bの不足をどう表示しますか？"
            : steps[i][2] + "場面で何を観察しますか？");
    record(w, "追加相談", answer + " → " + response);
    answer = "";
    panel = "判断履歴";
  }
  function accept() {
    w.accepted = w.decision;
    advance(5, "本人が受入", w.accepted);
    w.decision = "";
  }
</script>

<div class="heading">
  <div>
    <small>
      {w.id}　/　SP-{i}　/　{w.rev ? "承認済み" : "提案"} r{w.draft}
    </small>
    <h1>{w.text}</h1>
  </div>
  <button class="border" onclick={() => open(i)}>仕様書に戻る ↗</button>
</div>
<div class="progress">
  {#each stages as s, j}<span
      class={[{ now: w.stage === j, done: w.stage > j }]}
    >
      {j < w.stage ? "✓" : j + 1}　{s}
    </span>{/each}
</div>
<div class="split">
  <article bind:this={stageRoot}>
    {#if w.parent}<button
        onclick={() => resume(db.work.find((t) => t.id === w.parent))}
      >
        ← 起点 {w.parent}
      </button>{/if}
    {#if old}<p class="warning">旧版です。現在の承認版には計上されません。</p>
      <button onclick={() => resume(current(db, i))}>現在の活動へ</button>
    {:else if w.stage === 0}
      <h2>誰の、どんな判断を変えたいですか？</h2>
      <p>
        模擬 AI　／　{steps[i][0]}「{a[2]}」と関連づけました。{sample
          ? "旧版では、仕様全体の成功が未確認の条件にも配られます。"
          : "現在の要件は「" + a[7] + "」です。"}
      </p>
      {#if w.note}<p class="warning">差し戻し　{w.note}</p>{/if}
      <label>対象者<input bind:value={w.actor} /></label><label>
        達成条件<textarea rows="2" bind:value={w.goal}></textarea>
      </label>
      <details>
        <summary>評価の場面と方法</summary><textarea bind:value={w.plan}
        ></textarea>
      </details>
      <details>
        <summary>操作・要件・影響先を編集　／　この手順に適用</summary>
        <label>利用者の操作<textarea bind:value={w.action}></textarea></label>
        <label>要件<textarea bind:value={w.requirement}></textarea></label>
        <select aria-label="影響先" bind:value={linkTarget}>
          <option value="">
            影響先の仕様を選択
          </option>{#each ids.filter((t) => t !== i && !w.links.includes(t)) as t}<option
              value={t}
            >
              SP-{t}
              {need(t)[5]}
            </option>{/each}
        </select><button
          disabled={!linkTarget}
          onclick={() => {
            w.links.push(linkTarget);
            linkTarget = "";
          }}
        >
          関係を追加
        </button>
        {#each w.links as t}<button
            onclick={() => (w.links = w.links.filter((v) => v !== t))}
          >
            SP-{t} ×
          </button>{/each}
      </details>
      <h3>
        {sample
          ? "条件の合格をどう数えますか？"
          : "対象外の入力にどう応答しますか？"}
      </h3>
      {#each [["推奨", sample ? "証拠のある条件だけを数える" : "止めて再開方法を示す", sample ? "未確認を見抜ける" : "誤った更新を防ぐ"], ["代案", sample ? "関連だけでも合格" : "表示して継続", sample ? "旧互換。未確認を隠す" : "中断を減らす"], ["手編集", "自分で案を書く", "現在案を保持"], ["保留", "後で決める", "承認には進まない"]] as opt}
        <button
          class={["list", { chosen: w.choice === opt[0] }]}
          onclick={() => choose(opt[0])}
        >
          <em>{opt[0]}</em>{opt[1]}
          <div class="grow"></div>
          <small>{opt[2]}</small>
        </button>{/each}
      {#if w.choice}
        {#if w.choice === "保留"}<button
            class="border"
            onclick={() => (w.choice = "手編集")}
          >
            現在案の編集を再開
          </button>{/if}
        <h3>変更案　r{w.draft}　／　直接編集できます</h3>
        <label>SP-{i}　応答仕様<textarea bind:value={w.spec}></textarea></label>
        <label>AC-{i}　期待値<textarea bind:value={w.ac}></textarea></label>
        <label>判断理由<input bind:value={w.reason} /></label>
        {#if weak}<p class="warning">
            期待値の緩和を検出。レビューで差し戻してください。
          </p>{/if}
        <button
          class="primary"
          disabled={w.choice === "保留" ||
            !dirty ||
            ![
              w.goal,
              w.actor,
              w.plan,
              w.action,
              w.requirement,
              w.reason,
              w.spec,
              w.ac,
            ].every((v) => v.trim())}
          onclick={submit}
        >
          差分と影響を確認 →
        </button>
      {/if}
    {:else if w.stage === 1}
      <h2>r{w.draft} を承認しますか？</h2>
      <p>{w.actor}　／　{w.goal}</p>
      {#each [...changes, ["SP-" + i, w.before, w.spec], ["AC-" + i, w.test, w.ac]] as row}
        <h3>{row[0]}</h3>
        <div class="minus">−　{row[1]}</div>
        <div class="plus">＋　{row[2]}</div>
      {/each}
      <p>理由　{w.reason}</p>
      <p>直接変更　SP-{i} → AC-{i}　／　旧結果は自動継承しません。</p>
      <details>
        <summary>
          判断を共有する {related(i).length} 仕様の影響は未確認
        </summary>{#each related(i) as t}<button onclick={() => open(t)}>
            SP-{t}　{need(t)[5]} ↗
          </button>{/each}
      </details>
      {#if weak}<p class="warning">
          条件の緩和により未検証まで合格します。承認できません。
        </p>{/if}
      {#if conflict}<p class="warning">
          別の承認で基準版が変わりました。最新の内容と再比較してください。
        </p>
        <button
          onclick={() => {
            [w.before, w.test, w.base] = baseline(db, i);
            w.origin = context(db, i);
            w.originalLinks = [...(current(db, i)?.links || [])];
            w.comment = "基準版の競合を再確認";
            back();
          }}
        >
          最新の基準で再提案
        </button>{/if}
      <input
        placeholder="判断の補足（差し戻す場合は必須）"
        bind:value={w.comment}
      />
      <div class="line">
        <button class="border" disabled={!w.comment.trim()} onclick={back}>
          差し戻す
        </button><button
          class="primary"
          disabled={weak || conflict}
          onclick={approve}
        >
          r{w.draft} を承認
        </button>
      </div>
    {:else if w.stage === 2}
      <h2>承認した範囲で実装を委任</h2>
      <p>許可　{w.scope}のみ。承認済みの期待値は変更不可。</p>
      <details>
        <summary>会話なしで渡す記録を確認</summary>
        <pre>{brief(w)}</pre>
      </details>
      <div class="line">
        模擬担当<select
          value={w.agent}
          onchange={(e) => {
            w.agent = e.currentTarget.value;
            record(w, "担当交代", w.agent);
          }}
        >
          <option>Codex</option><option>Claude</option><option>人間</option>
        </select><b>{w.job}</b>
      </div>
      {#if w.job === "未着手"}<button
          class="primary"
          onclick={() => job("実行中")}
        >
          実装を開始
        </button>
      {:else if w.job === "実行中"}<button onclick={() => job("停止中")}>
          一時停止
        </button><button
          class="primary"
          onclick={() =>
            job("回答待ち", "旧期待値と競合。承認版を維持するか？")}
        >
          次の処理へ →
        </button>
      {:else if w.job === "停止中"}<button onclick={() => job("実行中")}>
          再開
        </button>
      {:else if w.job === "回答待ち"}
        <p class="warning">
          {sample
            ? "旧互換テストは2/2を要求します。"
            : "既存テストの期待値と競合しました。"}承認済みの判定を維持しますか？
        </p>
        <button
          class="primary"
          onclick={() => job("レビュー待ち", "承認版を維持")}
        >
          承認版を維持して再開
        </button><button onclick={() => job("範囲外", "期待値を緩和する差分")}>
          緩和案の差分を見る
        </button>
      {:else}
        <h3>模擬差分　mock-{w.id}-r{w.rev}</h3>
        <div class="minus">− {w.before}</div>
        <div class="plus">＋ {w.spec}</div>
        {#if w.job === "範囲外"}
          <div class="minus">！ 未承認　期待値を「関連があれば成功」に変更</div>
          <button onclick={() => job("レビュー待ち", "期待値変更を拒否")}>
            範囲外を却下して再生成
          </button>
        {:else}
          <p>テスト追加　{w.ac}</p>
          <button
            class="primary"
            onclick={() => {
              job("確認済み");
              advance(3, "本人が模擬差分を確認", "期待値変更なし");
              if (sample) run(w, 0, "合格");
            }}
          >
            差分を確認して検証へ
          </button>
        {/if}{/if}
    {:else if w.stage === 3 || w.stage === 4}
      <h2>
        模擬検証　{score(w)} 合格　／　{ok(w)
          ? "受入可能"
          : w.exception
            ? "例外あり"
            : "未達"}
      </h2>
      <p>
        {sample
          ? "試験用のロック仕様 S@" +
            w.v +
            "。Demiurge の実装の合否には含めません。"
          : "模擬実行。実製品の合否には含めません。"}
      </p>
      {#each conditions(w) as c, j}
        <div class="result">
          <b>{sample ? ["A", "B"][j] : "AC"}　{c}</b><strong
            class={[{ bad: results(w)[j] !== "合格" }]}
          >
            {results(w)[j]}
          </strong>
          {#if w.stage === 3}<div>
              <button class="border" onclick={() => run(w, j, "不適合")}>
                {sample ? ["A", "B"][j] : ""}を失敗させる
              </button><button
                class="primary"
                onclick={() => run(w, j, "合格")}
              >
                {sample ? ["A", "B"][j] : ""}を合格させる
              </button>
            </div>{/if}
        </div>
      {/each}
      {#if !ok(w)}<p class="warning">
          {results(w)
            .map((r, j) =>
              r === "合格"
                ? ""
                : conditions(w)[j] +
                  " → " +
                  (r === "不適合"
                    ? "修正後に再実行"
                    : "当該版で実行証拠が必要"),
            )
            .join(" ")}
        </p>{/if}
      {#if w.stage === 3}
        <details>
          <summary>対象違い・静的確認・未実施を試す</summary>
          <div class="bar">
            <select bind:value={k}>
              {#each conditions(w) as c, j}<option value={j}>
                  {j + 1}
                </option>{/each}
            </select><select bind:value={method}>
              {#each ["未実施", "スキップ", "実行エラー", "仕様単位PASS", "静的確認", "別PR成功"] as m}<option>
                  {m}
                </option>{/each}
            </select><button
              onclick={() =>
                run(
                  w,
                  ["仕様単位PASS", "静的確認", "別PR成功"].includes(method)
                    ? -1
                    : k,
                  method,
                )}
            >
              記録する
            </button>
          </div>
          <button
            onclick={() =>
              conditions(w).forEach((_, index) => run(w, index, "未実施"))}
          >
            全条件を未実施で再評価（履歴を保持）
          </button>
        </details>
        {#if sample}
          <details>
            <summary>版変更・設計の切断を試す</summary>
            {#if w.v === 1}<button
                onclick={() => {
                  w.v = 2;
                  w.exception = "";
                  record(w, "試験例 S@2", "Bを30分に変更。Aも適用性未確認");
                }}
              >
                試験例の B を30分に変更
              </button>{:else}S@1
              の結果を保持。Aの適用性も未確認のため再実行が必要です。{/if}
            <p>
              設計 {w.design ? "接続" : "未接続"}　／　不適合 {results(
                w,
              ).filter((r) => r === "不適合").length} 件
            </p>
            <button onclick={() => (w.design = !w.design)}>
              {w.design ? "設計参照を外す" : "設計を再接続"}
            </button>
          </details>
        {/if}
        {#if !ok(w)}<details>
            <summary>未達を残して例外を承認</summary><input
              placeholder="理由・期限・リスク"
              bind:value={comment}
            /><button
              disabled={!comment.trim()}
              onclick={() => {
                w.exception = comment;
                record(w, "本人が例外承認", comment);
              }}
            >
              例外承認
            </button>
          </details>{/if}
        <button
          class="primary"
          disabled={!ok(w) && !w.exception}
          onclick={() => advance(4, "品質判断", score(w) + " " + w.exception)}
        >
          受入判断へ →
        </button>
      {:else}
        <p>
          {w.exception
            ? "例外　" + w.exception
            : "条件別の合格を確認済み"}　／　利用者の成果は未評価
        </p>
        <input placeholder="受入または再検証の理由" bind:value={w.decision} />
        <button
          disabled={!w.decision.trim()}
          onclick={() => {
            advance(3, "再検証を依頼", w.decision);
            w.decision = "";
            w.exception = "";
          }}
        >
          再検証へ
        </button><button
          class="primary"
          disabled={!w.decision.trim()}
          onclick={accept}
        >
          受け入れる
        </button>
      {/if}
      {#if sample}<details>
          <summary>CHANGE-001 の検査例 7 件</summary>{#each cases as c}<p>
              {c.join("　")}
            </p>{/each}
        </details>{/if}
    {:else}
      <h2>受入済み　／　成果 {w.outcome}</h2>
      <p>模擬試験 {score(w)}　・　受入理由　{w.accepted}</p>
      <h3>当初の目的を達成しましたか？</h3>
      <p>{w.goal}</p>
      <p>{w.plan}</p>
      <textarea
        placeholder="観察した人・場面・発言・測定結果"
        bind:value={w.observed}></textarea>
      {#each ["未達", "達成"] as state}<button
          class="border"
          disabled={!w.observed.trim()}
          onclick={() => {
            w.outcome = state;
            record(w, "成果 " + state, w.observed);
          }}
        >
          {state}を記録
        </button>{/each}
      {#if w.outcome !== "未評価"}<h3>次の改善</h3>
        {#each db.work.filter((x) => x.parent === w.id) as child}<button
            onclick={() => resume(child)}
          >
            {child.id} ↗
          </button>{/each}
        <input
          placeholder="次に確かめたい仮説"
          bind:value={w.decision}
        /><button
          class="primary"
          disabled={!w.decision.trim()}
          onclick={() => start(w.decision, i, w.id)}
        >
          改善活動を起票
        </button>{/if}
    {/if}
    {#if w.runs.length}
      <h3>実行証跡　／　模擬・ローカル・条件別の境界試験</h3>
      {#each [...w.runs].reverse() as r}<details>
          <summary>
            {r.id}　@{r.v}　{r.expected}　／　{r.result}
          </summary>{r.time}　{r.by}　{r.commit}　観測 {r.actual}　{r.v !== w.v
            ? "旧版・適用外"
            : r.k < 0
              ? "条件への対応なし"
              : ""}
        </details>{/each}{/if}
  </article>
  <section class="context">
    <div class="line">
      {#each ["判断履歴", "仕様・根拠", "通し試験"] as p}<button
          class={[{ chosen: panel === p }]}
          onclick={() => (panel = p)}
        >
          {p}
        </button>{/each}
    </div>
    <div class="scroll">
      {#if panel === "判断履歴"}
        <h3>{w.base} → {w.id} r{w.draft}</h3>
        <p>{w.goal}</p>
        {#if sample && w.stage < 2}<div class="warning">
            旧版の反例
            E03　／　仕様全体の成功を全条件に適用。internal/verify/ac_trace_test.go
            L101
          </div>{/if}
        {#each [...w.log].reverse() as l}<div class="event">
            <small>{l.time} ・ r{l.draft}</small><b>{l.event}</b>{l.body}
          </div>{/each}
      {:else if panel === "仕様・根拠"}
        <h3>変更元　{w.base}</h3>
        <p>{w.before}</p>
        <p>{w.test}</p>
        {#each questions(i) as q}<button onclick={() => showQ(q)}>
            Q{q}　{sources[q][0]} ↗
          </button>
          <p>{sources[q][1]}</p>{/each}
      {:else}
        {#each journey as j}<details>
            <summary>{j[0]}</summary>{j[2]}
            <p>{j[4]}</p>
            {#each j[1].split(" ") as t}<button onclick={() => open(t)}>
                SP-{t}
              </button>{/each}
          </details>{/each}
      {/if}
    </div>
    {#if w.rev}<button onclick={() => download(w.id + ".md", brief(w))}>
        引き継ぎ記録を保存 ↓
      </button>{/if}
    <div class="line">
      <input
        placeholder="模擬 AI に根拠・影響を聞く"
        bind:value={answer}
        onkeydown={(e) => {
          if (e.key === "Enter" && !e.isComposing) ask();
        }}
      /><button disabled={!answer.trim()} onclick={ask}>相談</button>
    </div>
  </section>
</div>
