import { useState, useId } from 'react';
import { ReactFlowGraphView } from './ReactFlowGraphView';
const er = [
  ['ゴール', 'PK　ゴールID', '名称・成果の問い'],
  ['要望', 'PK　要望ID', 'FK　ゴールID', '利用者・成功条件'],
  ['仕様版', 'PK　仕様ID＋版', 'FK　要望ID', '操作・期待応答'],
  ['受入条件', 'PK　条件ID', 'FK　仕様ID＋版', '確認方法'],
  ['意思決定', 'PK　判断ID', '理由・採否'],
  ['仕様と判断', 'FK　判断ID', 'FK　仕様ID＋版'],
  ['成果観測', 'PK　観測ID', 'FK　仕様ID＋版', '観測方法・結果'],
  ['検証記録', 'PK　記録ID', 'FK　条件ID', '対象版・証跡・合否'],
];
const uml = [
  ['App.tsx', '画面の切り替え'],
  ['仕様一覧画面', 'AgGridExplorerView'],
  ['domain/store', '選択・版・編集'],
  ['catalogLoader', '初期データ'],
  ['体験フロー画面', 'ExperienceFlowDiagramsView'],
  ['品質と成果の画面', 'AnalysisQualityOutcomeView'],
  ['invariants', '適合率・充足度'],
];
type Edge = [number, number, string];
const relations: Edge[] = [
  [0, 1, '1 : 多'],
  [1, 2, '1 : 多'],
  [2, 3, '1 : 多'],
  [4, 5, '1 : 多'],
  [2, 5, '1 : 多'],
  [2, 6, '1 : 多'],
  [3, 7, '1 : 多'],
];
const imports: Edge[] = [
  [0, 1, '表示'],
  [1, 2, '参照'],
  [2, 3, '読込'],
  [0, 4, '表示'],
  [0, 5, '表示'],
  [4, 2, '参照'],
  [5, 2, '参照'],
  [2, 6, '集計'],
  [5, 6, '集計'],
];
export function Model({ data = false }: { data?: boolean }) {
  const [graph, toggle] = useState(false);
  const id = useId();
  const nodes = data ? er : uml;
  return (
    <div style={{ height: '100%', overflow: 'auto' }}>
      {!data && (
        <button className="record-link" onClick={() => toggle(!graph)}>
          {graph ? 'コンポーネント図に戻る' : '要望・仕様と実装の関連グラフを開く'}
        </button>
      )}
      {graph ? (
        <ReactFlowGraphView modules />
      ) : (
        <div style={{ padding: 18 }}>
          <h2>{data ? 'データの関係図（論理設計案）' : '試作版のコンポーネント図'}</h2>
          <p>
            {data
              ? 'PK は各記録を識別するキー、FK は参照先のキーです。1つの仕様版に複数の条件と観測を対応させます。'
              : '破線の矢印は、画面やモジュールが参照する相手を示します。主要な依存関係を抜粋しています。'}
          </p>
          <svg
            viewBox="0 0 1230 455"
            style={{ minWidth: 1010, width: '100%', maxWidth: 1480 }}
            role="img"
            aria-label={data ? '仕様版を中心とするデータモデル' : '試作画面と状態管理の依存関係'}
          >
            <defs>
              <marker id={id} orient="auto" markerWidth="10" markerHeight="10" refX="9" refY="5">
                <path d={data ? 'M9 0L0 5L9 10M0 5H9' : 'M0 1L9 5L0 9'} stroke="currentColor" fill="none" />
              </marker>
            </defs>
            {(data ? relations : imports).map(([a, b, label]) => {
              const x = 135 + (a % 4) * 320,
                y = 100 + Math.floor(a / 4) * 250,
                X = 135 + (b % 4) * 320,
                Y = 100 + Math.floor(b / 4) * 250;
              const vertical = y !== Y,
                dx = vertical ? 0 : 120,
                dy = vertical ? 72 * Math.sign(Y - y) : 0;
              return (
                <g key={a + '-' + b}>
                  <path
                    d={'M' + (x + dx) + ' ' + (y + dy) + ' L' + (X - dx) + ' ' + (Y - dy)}
                    markerEnd={'url(#' + id + ')'}
                    stroke="currentColor"
                    strokeWidth="1.6"
                    strokeDasharray={data ? '' : '6 4'}
                  />
                  <text
                    x={(x + X) / 2}
                    y={(y + Y) / 2 - 11}
                    fontSize="14"
                    textAnchor="middle"
                    fill="currentColor"
                    stroke="var(--demi-bg-surface)"
                    strokeWidth="5"
                    paintOrder="stroke"
                  >
                    {label}
                  </text>
                </g>
              );
            })}
            {nodes.map(([name, ...fields], i) => (
              <g
                key={name}
                transform={'translate(' + (15 + (i % 4) * 320) + ' ' + (28 + Math.floor(i / 4) * 250) + ')'}
              >
                <rect width="240" height="144" fill="var(--demi-bg-surface)" stroke="#5983ad" />
                <rect width="240" height="39" fill={i === 2 ? '#1a7169' : '#33578d'} />
                <text x="10" y="25" fill="white" fontWeight="bold" fontSize={name.length > 22 ? 14 : 16}>
                  {name}
                </text>
                {!data && (
                  <path d="M211 9h18v22h-18zM207 13h9v4h-9zM207 23h9v4h-9z" stroke="white" fill="#33578d" />
                )}
                {fields.map((v, j) => (
                  <text key={v} x="14" y={68 + 29 * j} fontSize={v.length > 20 ? 14 : 16} fill="currentColor">
                    {v}
                  </text>
                ))}
              </g>
            ))}
          </svg>
        </div>
      )}
    </div>
  );
}
