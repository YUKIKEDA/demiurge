import source from "../../docs/phase-0/decisions.md?raw";
import { activity } from "./model";

type Decision = { id: string; title: string; why: string; round: string };
export const decisions: Decision[] = [];
let round = "";
for (const line of source.split("\n")) {
  if (line.startsWith("### Round")) round = line.slice(4).trim();
  const match = line.match(/^\| (Q\d+) \| (.*?) \| (.*?) \|/);
  if (match)
    decisions.push({ id: match[1], title: match[2], why: match[3], round });
}
export function search(term: string) {
  const words = term.toLowerCase().trim().split(/\s+/);
  return decisions.filter((d) =>
    words.every((w) =>
      /^q\d+$/.test(w)
        ? d.id.toLowerCase() === w
        : [
            d.title,
            d.why,
            d.round,
            d.id === "Q49" ? "総合スコア" : d.id === "Q64" ? "AI 自律性" : "",
          ]
            .join(" ")
            .toLowerCase()
            .includes(w),
    ),
  );
}

export const sheets = [
  {
    id: "SPEC-01",
    title: "検証済みの判定",
    goal: "未確認の挙動を見落とさず、リリースの可否を判断できる。",
    need: "どの受け入れ条件を、どの版で確認したのか知りたい。",
    rule: "受け入れ条件ごとに対象版と検証結果を照合する。仕様に紐づくテストが成功しても、直接の根拠がない条件は未検証のまま残す。",
    refs: ["Q43", "Q49", "Q35"],
    ac: [
      "条件に直接対応する成功結果を採用する",
      "関連だけのテストを合格に含めない",
      "旧版の成功結果を新版に引き継がない",
      "未実施と検証失敗を区別する",
    ],
    code: "evidence",
    question: [
      "旧版の根拠をどう見せますか？",
      "履歴に残し、再検証を促す",
      "履歴だけに表示する",
      "過去の成功と現在の未確認を同時に把握できます。",
    ],
  },
  {
    id: "SPEC-02",
    title: "AIとの壁打ち",
    goal: "実装を始める前に、解決したい課題と成功条件を共有できる。",
    need: "会話中の仮説を合意と混同したくない。",
    rule: "AIは依頼の背景を確認し、代替案を提示する。利用者が選んだ回答と保留事項を分け、仕様案に反映する。",
    refs: ["Q9", "Q38", "Q63"],
    ac: [
      "提案に代替案を添える",
      "保留を合意に含めない",
      "対話の深さを変更できる",
    ],
    code: "dialogue",
    question: [
      "提案は何案まで見せますか？",
      "推奨と代替案を先に示す",
      "すべての候補を並べる",
      "初めに比較する選択肢を絞ると判断の負担が減ります。",
    ],
  },
  {
    id: "SPEC-03",
    title: "仕様管理",
    goal: "当初の意図と最新の合意をたどれる。",
    need: "変更前の仕様と変更理由を比較したい。",
    rule: "合意済みの版を保持し、修正は差分として提案する。承認時に新しい版を発行し、過去の根拠の適用性を見直す。",
    refs: ["Q30", "Q13", "Q35"],
    ac: [
      "変更案と合意版を別々に保持する",
      "変更の理由と影響を提示する",
      "承認後に根拠を再評価する",
    ],
    code: "revisions",
    question: [
      "差分の初期表示は？",
      "変更箇所と前後の文脈を表示する",
      "全文を左右に並べる",
      "小さな修正の確認時間を短縮できます。",
    ],
  },
  {
    id: "SPEC-04",
    title: "エージェントの引き継ぎ",
    goal: "担当が変わっても、過去の判断を踏まえて再開できる。",
    need: "却下した案を繰り返し議論したくない。",
    rule: "活動の目的と合意、却下理由、未決事項を対象版とともに渡す。権限の範囲で追加情報を取得する。",
    refs: ["Q59", "Q60", "Q61", "Q64"],
    ac: [
      "合意と仮説を分離する",
      "却下理由に出所を添える",
      "権限外の情報を除く",
    ],
    code: "handover",
    question: [
      "再開時に何を先に表示しますか？",
      "未決事項と却下理由を表示する",
      "会話を時系列で表示する",
      "同じ質問を繰り返すリスクを減らせます。",
    ],
  },
];
export type Sheet = (typeof sheets)[number];
export const topics = [
  [
    "概要",
    "人間の意図を、検証可能なソフトウェアとして実現する。",
    "Q1",
    "Q2",
    "Q3",
  ],
  [
    "ビジョンと目標",
    "仕様に適合したかと、利用者の目的を達成したかを別々に確かめる。",
    "Q10",
    "Q11",
    "Q16",
  ],
  ["制約", "意思決定と実行の権限を分ける。", "Q12", "Q64"],
  [
    "設計",
    "情報の種類ごとに正本を決め、コードから得られる情報の重複を避ける。",
    "Q23",
    "Q72",
  ],
  [
    "用語集",
    "AC は受け入れ条件。仕様適合は定めた挙動を満たすこと。成果は利用者に生じた変化。",
    "Q11",
    "Q43",
  ],
];
export function session() {
  return {
    view: "文書",
    scroll: 0,
    answers: ["", ""],
    draft: "",
    reason: "",
    edited: false,
    quote: "",
    prompt: "",
    chat: [] as { ask: string; answer: string }[],
    changes: [] as string[],
    focus: "",
    only: false,
    impact: false,
  };
}
export function studio() {
  return {
    id: sheets[0].id,
    tabs: [sheets[0].id, "意思決定"],
    tree: innerWidth >= 800,
    ai: innerWidth >= 1150,
    filter: "",
    round: "",
    sessions: {} as Record<string, ReturnType<typeof session>>,
  };
}
export type StudioState = ReturnType<typeof studio>;
export function proposal(
  s: Sheet,
  state: ReturnType<typeof session>,
  n: number,
) {
  return activity(
    n,
    s.title + "の見直し",
    s.goal,
    s.rule,
    state.draft,
    [
      s.id + " v1 の壁打ち",
      state.reason,
      state.quote,
      ...state.answers.map(
        (a, i) => [s.question[0], "成果の確認方法"][i] + " " + (a || "未回答"),
      ),
    ]
      .filter(Boolean)
      .join(" / "),
    [...s.ac],
  );
}
