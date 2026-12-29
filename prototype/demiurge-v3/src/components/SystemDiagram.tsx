import { useId, useState } from 'react';
import { useDemiurge } from '../domain/store';
type Layer = { layer: string; nodes: { id: string; title: string; module: string; specId: string }[] };
// Directed dependencies in the design example. Positions refer to ports on the three layers.
const links: [number, number, number, string][] = [
  [0, 0, 0, '相談内容を整理'],
  [0, 0, 1, '仕様を探索'],
  [0, 0, 2, '変更案を登録'],
  [0, 0, 3, '適合状況を照会'],
  [0, 1, 1, '引き継ぎ範囲を取得'],
  [0, 1, 2, '変更案を提出'],
  [1, 0, 0, '意図・要望を保存'],
  [1, 1, 0, '関連情報を参照'],
  [1, 2, 0, '版履歴を保存'],
  [1, 2, 1, '変更差分を参照'],
  [1, 3, 1, 'CI証跡を参照'],
];
export function SystemDiagram({ layers }: { layers: Layer[] }) {
  const store = useDemiurge();
  const marker = useId();
  const [active, select] = useState('');
  const edges = links.map(([col, i, j, label]) => ({
    from: layers[col].nodes[i],
    to: layers[col + 1].nodes[j],
    label,
  }));
  const related = edges.filter((e) => !active || e.from.id === active || e.to.id === active);
  const node = layers.flatMap((l) => l.nodes).find((n) => n.id === active);
  return (
    <div className="demi-flow-stage">
      <div className="arch-top">
        <h2>システム構成図　／　コンテナ</h2>
        <span>設計案・試作データ</span>
        {active && (
          <button className="record-link" onClick={() => select('')}>
            全経路を表示
          </button>
        )}
      </div>
      <p>
        左から利用窓口、業務処理、保存・連携先の順です。箱を選ぶと、直接つながる経路とその用途を下に表示します。
      </p>
      <div className="system38">
        <svg className="arch-lines" width="1100" height="500" aria-hidden="true">
          <defs>
            <marker id={marker} markerWidth="7" markerHeight="7" refX="7" refY="3.5" orient="auto">
              <path d="M0 0L7 3.5L0 7Z" fill="currentColor" />
            </marker>
          </defs>
          {links.map(([col, i, j, label], k) => {
            const x = 240 + 430 * col,
              y = col === 0 ? 125 + i * 250 + (j - 1.5) * 16 : 62 + i * 125 + (j - 0.5) * 16;
            const Y = col === 0 ? 62 + j * 125 + (i - 0.5) * 18 : 125 + j * 250 + (i - 1.5) * 17;
            return (
              <path
                key={label}
                d={
                  'M' +
                  x +
                  ' ' +
                  y +
                  ' C' +
                  (x + 88) +
                  ' ' +
                  y +
                  ' ' +
                  (x + 102) +
                  ' ' +
                  Y +
                  ' ' +
                  (x + 190) +
                  ' ' +
                  Y
                }
                stroke="currentColor"
                strokeWidth={active ? 2.8 : 1.7}
                fill="none"
                markerEnd={'url(#' + marker + ')'}
                opacity={related.includes(edges[k]) ? 1 : 0.1}
              >
                <title>{label}</title>
              </path>
            );
          })}
        </svg>
        {layers.map((l, col) =>
          l.nodes.map((n, i) => (
            <button
              key={n.id}
              className="arch-node"
              style={{
                left: 430 * col,
                top: (col === 1 ? 62 + i * 125 : 125 + i * 250) - 46,
                opacity: related.some((e) => e.from === n || e.to === n) ? 1 : 0.45,
              }}
              onClick={() => select(n.id === active ? '' : n.id)}
              aria-pressed={n.id === active}
            >
              <b>{n.id}</b>
              {
                [
                  ['Web アプリ', '外部AIの引き継ぎ窓口'],
                  ['相談と要望の整理', '仕様の探索・影響調査', '変更案と版の管理', '条件別の検証'],
                  ['正本データベース', '外部のコード・テスト'],
                ][col][i]
              }
            </button>
          )),
        )}
      </div>
      <div className="arch-top">
        <h3>
          {active || '全体'}の関係　{related.length}件
        </h3>
        {node && <code>{node.module}</code>}
        {node && (
          <button className="record-link" onClick={() => store.selectEntity('spec', node.specId)}>
            代表仕様 {node.specId} を選択
          </button>
        )}
      </div>
      <div className="relations">
        {related.map((e) => (
          <div key={e.label}>
            <b title={e.from.module + ' / ' + e.to.module}>
              {e.from.id} → {e.to.id}
            </b>
            <div>{e.label}</div>
          </div>
        ))}
      </div>
    </div>
  );
}
