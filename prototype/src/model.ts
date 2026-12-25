// All events and evidence are local fixtures. The prototype has no network adapter.
export const stages = [
  "壁打ち中",
  "レビュー待ち",
  "承認済み",
  "実装中",
  "回答待ち",
  "一時停止",
  "検証待ち",
  "受入待ち",
  "完了",
] as const;
export type Stage = (typeof stages)[number];
export type Message = { user: boolean; text: string };
export type Activity = {
  history: { revision: number; proposal: string; criteria: string[] }[];
  visited?: number;
  id: string;
  title: string;
  goal: string;
  before: string;
  proposal: string;
  reason: string;
  criteria: string[];
  stage: Stage;
  revision: number;
  log: string[];
  chat: Message[];
  agent: string;
  step: number;
  passed: number;
  result: string;
  approved: string;
  requests: string[];
  product: string;
};
export function activity(
  n: number,
  title: string,
  goal: string,
  before: string,
  proposal: string,
  reason: string,
  criteria: string[],
  stage: Stage = "壁打ち中",
): Activity {
  const seed = stage === "完了" || stage === "検証待ち";
  return {
    history: [],
    id: "CHANGE-" + String(n).padStart(3, "0"),
    title,
    goal,
    before,
    proposal,
    reason,
    criteria,
    stage,
    revision: 1,
    log: [
      "開発活動を作成",
      ...(seed ? ["提案 v1 を承認", "実装結果を取得"] : []),
    ],
    chat: [],
    agent: "Demiurge AI",
    step: seed ? 4 : 0,
    passed: stage === "完了" ? criteria.length : stage === "検証待ち" ? 1 : 0,
    result: "",
    approved: seed ? proposal : "",
    requests: [],
    product: n === 3 ? "Support Desk" : "Demiurge",
  };
}
export function samples() {
  const check = activity(
    1,
    "検証済み判定の精度向上",
    "未検証の条件を合格と誤認せず、次に何を確認するか判断できるようにする。",
    "仕様単位のテストが成功すると、個別の根拠がなくても全条件を検証済みとする。",
    "受け入れ条件ごとに対象版と実行結果を照合し、根拠のある条件のみを検証済みとする。",
    "仕様単位の成功を全条件に適用すると、確認していない挙動まで合格に見えるため。",
    [
      "仕様に関連するだけのテストでは合格にしない",
      "テスト未実行のときは成功にしない",
      "一つの条件の成功をほかの条件に適用しない",
      "旧版の結果を新版へ自動継承しない",
      "未実施と検証失敗を区別する",
      "判定に使った根拠へ移動できる",
      "リリース判定も同じ基準を使う",
    ],
    "レビュー待ち",
  );
  const hand = activity(
    2,
    "AIエージェント間の作業引き継ぎ",
    "新しい担当者が過去の会話を読み直さず、合意した範囲で作業を再開できるようにする。",
    "引き継ぎ時は仕様本文だけを渡す。",
    "活動IDから目的、承認版、却下理由、未決事項を取得できる。",
    "会話の要約だけでは仮説と合意を混同するため。",
    [
      "活動IDから承認版を取得できる",
      "未決事項と確定事項が分かれる",
      "却下理由に出所が付く",
    ],
    "検証待ち",
  );
  const search = activity(
    3,
    "問い合わせ検索の高速化",
    "サポート担当者が過去の事例を探す時間を中央値3分から30秒以内に短縮する。",
    "検索に数秒を要し、全件が表示される。",
    "類似度の高い10件を表示し、10万件の検索でp95を500ms以内にする。",
    "過去の対応を素早く参照し、回答の待ち時間を減らすため。",
    ["上位10件を表示する", "10万件の検索でp95が500ms以内"],
    "完了",
  );
  return [check, hand, search];
}
export function pending(a: Activity) {
  switch (a.stage) {
    case "レビュー待ち":
      return "仕様変更の承認";
    case "検証待ち":
      return "未検証の条件を確認";
    case "回答待ち":
      return "エージェントからの質問";
    case "受入待ち":
      return "実装結果の受け入れ";
    default:
      return "";
  }
}
export const steps = [
  "対象版と制約の取得",
  "実装差分の生成",
  "確認事項への回答",
  "テスト結果の取り込み",
];
export const verification = [
  ["仕様単位の成功だけ", "2 / 2", "0 / 2", "関連あり · 個別の根拠なし"],
  ["静的な確認のみ", "PASS 算入可", "0 / 2", "未実施 · 実測なし"],
  ["A のみ成功", "1 / 2", "1 / 2", "B の検証が必要"],
  ["B の仕様を変更", "旧版 2 / 2", "0 / 2", "A は評価待ち · B は再検証"],
  ["B が失敗", "1 / 2", "1 / 2", "B は不適合"],
  ["両方成功", "2 / 2", "2 / 2", "両条件に根拠あり"],
];
export function comparison(index: number) {
  return {
    a: ["根拠なし", "未実施", "合格", "評価待ち", "合格", "合格"][index],
    b: ["根拠なし", "未実施", "未実施", "再検証", "不適合", "合格"][index],
  };
}
export function reply(a: Activity, text: string) {
  if (/理由|なぜ|背景|旧版/.test(text))
    return a.reason + "\n現行の扱い：" + a.before;
  if (/影響|範囲/.test(text))
    return a.id === "CHANGE-001"
      ? "個別条件の集計とリリース判定に影響します。旧版の互換テストも見直しが必要です。"
      : "対象は「" +
          a.title +
          "」と関連する検証 " +
          a.criteria.length +
          " 件です。対象外への影響は未確認です。";
  if (/残り|未検証|不足|進捗|未決/.test(text))
    return (
      "現在は「" +
      a.stage +
      "」。" +
      (a.criteria.slice(a.passed).join("、") ||
        "すべての条件に模擬結果があります。利用者の成果は別途確認します。")
    );
  if (a.approved)
    return (
      "承認済み v" +
      a.revision +
      " の仕様は維持します。新しい検討事項として会話に残しました。"
    );
  return "追加の要望として記録しました。「提案に追加」で本文に反映できます。合格の判断に使う具体的な条件も確認しましょう。";
}
