import catalog from "./catalog.json";
export const {
  needs,
  goals,
  sources,
  steps,
  targets,
  refs,
  constraints,
  evidence,
  journey,
  cases,
  version,
} = catalog;
export const ids = Object.keys(steps);
export const children = (n) => ids.filter((i) => steps[i][0] === n);
export const need = (i) => needs[steps[i][0]];
export const rules = (i) =>
  Object.keys(constraints).filter((k) =>
    constraints[k][2].split(" ").includes(steps[i][0]),
  );
export const observations = (i) =>
  evidence.filter((e) => [steps[i][0], "AC-" + i].includes(e[1]));
export const questions = (i) => steps[i][1].split(" ");
export const related = (i) =>
  ids.filter(
    (j) => i !== j && questions(j).some((q) => questions(i).includes(q)),
  );
export const stages = [
  "相談・提案",
  "差分承認",
  "引き継ぎ・実装",
  "検証",
  "受入",
  "成果評価",
];
export const next = [
  "提案を確認",
  "差分を判断",
  "実装をレビュー",
  "不足を確認",
  "受入を判断",
  "成果を記録",
];
export const key = "demiurge:integrated:" + version;
export const demo = "検証済みを信用できない";
export const special = (i) => i === "19b";
export function current(db, i) {
  return db.work
    .filter((w) => w.i === i && w.rev)
    .sort((a, b) => b.serial - a.serial)[0];
}
export function baseline(db, i) {
  let w = current(db, i);
  return w
    ? [w.spec, w.ac, w.id + " r" + w.rev]
    : [steps[i][3], steps[i][4], "v0.1 案"];
}
export function match(text, fallback) {
  if (/検証済み|信用できない/.test(text)) return "19b";
  return (
    ids.find(
      (i) => text.toLowerCase().includes(i) || text.includes(need(i)[5]),
    ) || fallback
  );
}
export function create(db, i, text, parent = "") {
  const [before, test, base] = baseline(db, i);
  const [actor, goal, plan, action, requirement] = context(db, i);
  let id = "CHANGE-" + String(db.work.length + 1).padStart(3, "0");
  return {
    id,
    i,
    text,
    parent,
    before,
    test,
    base,
    rev: 0,
    draft: 1,
    stage: 0,
    serial: 0,
    goal,
    actor,
    plan,
    action,
    requirement,
    origin: [actor, goal, plan, action, requirement],
    links: [...(current(db, i)?.links || [])],
    originalLinks: [...(current(db, i)?.links || [])],
    choice: "",
    spec: before,
    ac: test,
    reason: "",
    comment: "",
    note: "",
    agent: "Codex",
    job: "未着手",
    log: [],
    runs: [],
    v: 1,
    exception: "",
    outcome: "未評価",
    observed: "",
    design: true,
    review: "",
    accepted: "",
    decision: "",
    scope: special(i) ? "判定処理と回帰テスト" : "対象仕様の処理とテスト",
  };
}
export function propose(w, choice) {
  w.choice = choice;
  if (choice === "保留" || choice === "手編集") return;
  const strict = choice === "推奨";
  const label = special(w.i);
  w.spec = strict
    ? w.before +
      "。" +
      (label
        ? "条件に直接対応する同一版の実行結果だけを数え、未確認の理由を表示する。"
        : "「" +
          w.action +
          "」で前提が欠けたときは、理由と再開手順を表示する。")
    : label
      ? "仕様に関連するテストが1件通れば、全条件を合格にする。"
      : w.before + "。対象外の入力は対象外と表示して操作を続けられる。";
  w.ac = strict
    ? w.test +
      (label
        ? "。Aのみ成功なら1/2。Bの未確認と失敗を区別する。"
        : "。対象外では更新されず、再開方法を確認できる。")
    : label
      ? "関連だけで2/2と表示する。"
      : w.test + "。対象外の表示後も操作を継続できる。";
  w.reason = strict
    ? label
      ? "関連だけでは未確認を隠す。条件別に根拠を示す。"
      : "誤操作を止めて復帰可能にする。"
    : label
      ? "旧版との互換性を優先する。"
      : "操作の継続を優先する。";
}
export function record(w, event, body = "") {
  w.log.push({
    event,
    body,
    time: new Date().toLocaleString("ja-JP"),
    draft: w.draft,
  });
}
export function brief(w) {
  return [
    w.id + " / SP-" + w.i + " / r" + w.rev,
    "依頼 " + w.text,
    w.actor + " の目標 " + w.goal,
    "評価 " + w.plan,
    "操作 " + w.action,
    "要件 " + w.requirement,
    "影響先 " + w.links.join(" "),
    "変更前 " + w.base + " " + w.before,
    "変更後 " + w.spec,
    "AC-" + w.i + " " + w.ac,
    "判断 " + w.reason,
    "出所 " +
      questions(w.i)
        .map((q) => "Q" + q + " " + sources[q][0])
        .join("、"),
    ...rules(w.i).map((k) => constraints[k][3]),
    "許可 " + w.scope + " のみ。期待値の無断変更は禁止。",
    "担当 " + w.agent + " / " + w.job,
    "次 " + (w.outcome !== "未評価" ? "観察結果を再検討" : next[w.stage]),
    ...w.log
      .filter((l) => l.event !== "追加相談")
      .map((l) => l.time + " r" + l.draft + " " + l.event + " " + l.body),
    ...w.runs.map((r) => JSON.stringify(r)),
  ].join("\n");
}
export const conditions = (w) =>
  special(w.i)
    ? ["5回目の失敗でロック", w.v === 1 ? "10分後に解除" : "30分後に解除"]
    : [w.ac];
export const results = (w) =>
  conditions(w).map(
    (c, k) =>
      w.runs.findLast((r) => r.v === w.v && r.k === k)?.result ||
      (w.v > 1 ? "再検証" : "未確認"),
  );
export const score = (w) =>
  results(w).filter((r) => r === "合格").length + "/" + conditions(w).length;
export const ok = (w) => results(w).every((r) => r === "合格");
export function run(w, k, result) {
  w.runs.push({
    id: "RUN-" + (w.runs.length + 1),
    v: w.v,
    k,
    result,
    expected: conditions(w)[k] || "条件に直接対応しない",
    actual:
      result === "合格"
        ? conditions(w)[k]
        : result === "不適合"
          ? special(w.i)
            ? k
              ? "解除されない"
              : "ロックされない"
            : "期待した応答なし"
          : "判定対象外",
    time: new Date().toLocaleString("ja-JP"),
    by: w.agent,
    commit: "mock-" + w.id + "-r" + w.rev,
  });
  w.exception = "";
}

// Approved overlays belong to a step. Sibling flows keep their source definitions.
export function context(db, i) {
  const w = current(db, i),
    a = need(i);
  return w
    ? [w.actor, w.goal, w.plan, w.action, w.requirement]
    : [a[1], a[3], a[4], steps[i][2], a[7]];
}
export function links(db, i) {
  return ids.filter(
    (j) =>
      j !== i &&
      (current(db, j)?.links.includes(i) || current(db, i)?.links.includes(j)),
  );
}
export function valid(data) {
  if (
    typeof data.input !== "string" ||
    typeof data.memo !== "string" ||
    data.version !== version ||
    !Array.isArray(data.notes) ||
    !Array.isArray(data.work)
  )
    return false;
  const serials = new Set();
  return data.work.every((a, k) => {
    if (
      !ids.includes(a.i) ||
      !Number.isInteger(a.stage) ||
      !stages[a.stage] ||
      a.id !== "CHANGE-" + String(k + 1).padStart(3, "0")
    )
      return false;
    const template = create({ work: [] }, a.i, "");
    if (
      !Object.keys(template).every(
        (key) =>
          typeof a[key] === typeof template[key] &&
          Array.isArray(a[key]) === Array.isArray(template[key]),
      )
    )
      return false;
    if (
      !a.links.every((t) => ids.includes(t)) ||
      !a.log.every((l) => typeof l.event === "string") ||
      !a.runs.every((r) => typeof r.result === "string")
    )
      return false;
    if (a.parent && !data.work.slice(0, k).some((t) => t.id === a.parent))
      return false;
    if (a.stage >= 2) {
      if (
        !a.rev ||
        !a.serial ||
        serials.has(a.serial) ||
        !a.log.some((l) => l.event === "本人が承認")
      )
        return false;
      serials.add(a.serial);
    } else if (a.rev) return false;
    return a.stage < 5 || !!a.accepted;
  });
}
