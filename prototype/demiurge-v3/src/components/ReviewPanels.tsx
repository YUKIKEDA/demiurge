import { useState } from 'react';
import { useDemiurge } from '../domain/store';
import { VERIFICATION_LABELS as tests, OUTCOME_LABELS as results } from '../domain/invariants';
import type { SpecItem, BaselineSnapshotItem } from '../domain/types';
import './review.css';

type Snapshot = BaselineSnapshotItem['specStates'][string];
const verification = ['passed', 'failed', 'error', 'unverified', 'reverify'] as const;
const outcome = ['achieved', 'shortfall', 'unmeasured'] as const;
const captions = {
  passed: '適合',
  failed: '不適合',
  error: '実行エラー',
  unverified: '未検証',
  reverify: '再検証待ち',
  achieved: '達成',
  shortfall: '未達',
  unmeasured: '未評価',
};
export function QualityPanel({ specs, close }: { specs: SpecItem[]; close?: () => void }) {
  const s = useDemiurge();
  const [v, setV] = useState('');
  const [o, setO] = useState('');
  const [query, search] = useState('');
  const rows = specs.filter(
    (x) =>
      (!v || x.verification === v) &&
      (!o || x.outcome === o) &&
      (x.id + ' ' + x.userAction).toLowerCase().includes(query.trim().toLowerCase()),
  );
  const chart = (
    axis: 'verification' | 'outcome',
    title: string,
    keys: readonly (keyof typeof captions)[],
    chosen: string,
    pick: (k: string) => void,
  ) => {
    const buckets = keys.map((k) => ({ k, n: specs.filter((x) => x[axis] === k).length })).filter((b) => b.n);
    return (
      <section>
        <strong>{title}</strong>
        <div className="rv-bar" aria-hidden>
          {buckets.map(({ k, n }) => (
            <i key={k} data-state={k} style={{ flex: n }} />
          ))}
        </div>
        <div className="rv-key">
          {buckets.map(({ k, n }) => (
            <button key={k} aria-pressed={chosen === k} onClick={() => pick(chosen === k ? '' : k)}>
              <i data-state={k} />
              {captions[k]} <b>{n}</b>
            </button>
          ))}
        </div>
      </section>
    );
  };
  if (!specs.length) return <p>この対象に関連する仕様はありません。</p>;
  return (
    <div className="rv">
      <h3>
        関連仕様 {specs.length}件 <small>試作データ</small>
      </h3>
      {chart('verification', '仕様どおりに動いたか', verification, v, setV)}
      {chart('outcome', '利用者の目的を達成したか', outcome, o, setO)}
      <div className="rv-tools">
        <input
          type="search"
          placeholder="仕様ID・操作で検索"
          aria-label="仕様ID・操作で検索"
          value={query}
          onChange={(e) => search(e.target.value)}
        />
        <span aria-live="polite">{rows.length}件</span>
        <button
          disabled={!v && !o && !query}
          onClick={() => {
            setV('');
            setO('');
            search('');
          }}
        >
          絞り込み解除
        </button>
      </div>
      <table>
        <thead>
          <tr>
            <th>仕様と操作</th>
            <th>検証</th>
            <th>成果</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((x) => (
            <tr key={x.id}>
              <td>
                <button
                  className="record-link"
                  onClick={() => {
                    close?.();
                    s.selectEntity('spec', x.id);
                  }}
                >
                  <b>{x.id}</b>
                  <br />
                  {x.userAction}
                </button>
              </td>
              <td>
                <span data-state={x.verification}>
                  {tests[x.verification].symbol} {captions[x.verification]}
                </span>
              </td>
              <td>
                <span data-state={x.outcome}>
                  {results[x.outcome].symbol} {captions[x.outcome]}
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {!rows.length && <p>この組み合わせに該当する仕様はありません。</p>}
    </div>
  );
}

const fields = [
  'title',
  'userAction',
  'acceptanceTest',
  'systemBehavior',
  'verification',
  'outcome',
] as const;
const names = {
  title: '仕様名',
  userAction: '操作',
  acceptanceTest: '受入条件',
  systemBehavior: '期待する動作',
  verification: '検証結果',
  outcome: '利用者の成果',
};
function value(x: Snapshot, k: (typeof fields)[number]) {
  if (k === 'verification') return tests[x.verification].label;
  if (k === 'outcome') return results[x.outcome].label;
  return x[k] ?? '保存時点の記録なし';
}
// A read-only earlier draft for the comparison exercise. Never written to saved versions.
const drafts: Record<string, string> = {
  'SP-01a': '相談内容を要約して、要求の候補を表示する',
  'SP-01b': '依頼者に対象者と制約を最初から入力してもらう',
  'SP-19b': '仕様に関連するテストが1件成功すれば、すべての条件を合格とする',
};
export function HistoryPanel({ specs, wide = false }: { specs: SpecItem[]; wide?: boolean }) {
  const s = useDemiurge();
  const [chosen, select] = useState('');
  const [query, search] = useState('');
  const [all, showAll] = useState(false);
  const saved = [...s.baselines].reverse();
  const initial = saved.find((b) => b.id === 'BASE-V01');
  const current = Object.fromEntries(specs.map((x) => [x.id, x]));
  const versions: Pick<BaselineSnapshotItem, 'id' | 'name' | 'capturedAt' | 'note' | 'specStates'>[] = [
    { id: 'now', name: '現在の状態', capturedAt: '', note: '', specStates: current },
    ...saved,
  ];
  const events = versions.map((b, i) => {
    const previous = versions[i + 1];
    const items = specs.flatMap((x) => {
      const before = previous?.specStates[x.id],
        after = b.specStates[x.id];
      if (!before && !after) return [];
      const diff = fields.filter(
        (k) =>
          (!before || before[k] !== undefined) &&
          (!after || after[k] !== undefined) &&
          before?.[k] !== after?.[k],
      );
      return [{ x, before, after, diff, changed: !!diff.length || before?.revision !== after?.revision }];
    });
    return { b, previous, items, count: items.filter((x) => x.changed).length };
  });
  const sample = initial && specs.some((x) => drafts[x.id] && initial.specStates[x.id]);
  const latest = events.find((e) => e.previous && e.count);
  const target = chosen || (latest?.b.id ?? (wide && sample ? 'example' : (saved[0]?.id ?? 'now')));
  const demo = target === 'example' && sample;
  const event = events.find((e) => e.b.id === target) ?? events[0];
  const items = demo
    ? specs.flatMap((x) => {
        const after = initial.specStates[x.id];
        if (!after || !drafts[x.id]) return [];
        const before: Snapshot = {
          ...after,
          revision: 0,
          systemBehavior: drafts[x.id],
          verification: 'unverified',
          outcome: 'unmeasured',
        };
        return [{ x, before, after, changed: true, diff: fields.filter((k) => before[k] !== after[k]) }];
      })
    : event.items;
  const unchanged = !demo && event.count === 0;
  const rows = items.filter(
    ({ x, changed }) =>
      (all || changed || unchanged) &&
      (x.id + ' ' + x.userAction).toLowerCase().includes(query.trim().toLowerCase()),
  );
  const pick = (id: string) => {
    select(id);
    search('');
    showAll(false);
  };
  if (!specs.length) return <p>この対象に関連する仕様はありません。</p>;
  return (
    <div className={'rv rv-history' + (wide ? ' rv-wide' : '')}>
      <nav aria-label="保存時点">
        <h3>保存履歴</h3>
        {events.map(({ b, count, previous, items }) => (
          <button key={b.id} aria-pressed={target === b.id} onClick={() => pick(b.id)}>
            <small>{b.capturedAt || '作業中'}</small>
            <b>{b.name}</b>
            <span>
              {previous
                ? count
                  ? count + '件の変更'
                  : '前回から変更なし'
                : '初回登録 ' + items.length + '件'}
            </span>
          </button>
        ))}
        {sample && (
          <button className="rv-example" aria-pressed={!!demo} onClick={() => pick('example')}>
            比較サンプルを見る
          </button>
        )}
      </nav>
      <section>
        {demo ? (
          <>
            <h3>変更例　相談と条件別検証</h3>
            <p>試作用の下書き → 初期保存版。下書きは比較用に作成した例です。保存履歴には含めません。</p>
          </>
        ) : (
          <>
            <h3>
              {event.previous ? event.previous.name + ' → ' : ''}
              {event.b.name}
            </h3>
            {event.b.note && <p>{event.b.note}</p>}
            {event.previous && (
              <p>
                {unchanged ? '差分がないため保存内容を表示しています。' : event.count + '件の変更'}{' '}
                {!unchanged && (
                  <label>
                    <input type="checkbox" checked={all} onChange={(e) => showAll(e.target.checked)} />{' '}
                    変更なしも表示
                  </label>
                )}
              </p>
            )}
          </>
        )}
        <div className="rv-tools">
          <input
            type="search"
            aria-label="履歴を検索"
            placeholder="仕様ID・操作で検索"
            value={query}
            onChange={(e) => search(e.target.value)}
          />
          {rows.length}件
        </div>
        {rows.map(({ x, before, after, diff, changed }) => (
          <details open={demo || (changed && !!event.previous) || rows.length === 1} key={target + x.id}>
            <summary>
              <strong>{x.id}</strong>　{x.userAction}
              <small>
                {!before
                  ? '登録'
                  : !after
                    ? '削除'
                    : !changed
                      ? '変更なし'
                      : demo
                        ? '下書き → 版' + after.revision
                        : '版' +
                          before.revision +
                          (before.revision !== after.revision
                            ? ' → 版' + after.revision
                            : '　判定・内容の更新')}
              </small>
            </summary>
            {(changed ? diff : fields).map((k) => (
              <div key={k} className="rv-field">
                <b>{names[k]}</b>
                <div>
                  {changed && before && (
                    <div className="rv-minus">
                      <strong>− 変更前</strong>
                      {value(before, k)}
                    </div>
                  )}
                  {after && (
                    <div className={changed ? 'rv-plus' : ''}>
                      <strong>{!changed ? '保存内容' : before ? '＋ 変更後' : '＋ 登録'}</strong>
                      {value(after, k)}
                    </div>
                  )}
                </div>
              </div>
            ))}
            <button className="record-link" onClick={() => s.selectEntity('spec', x.id)}>
              現在の仕様を開く ↗
            </button>
          </details>
        ))}
        {!rows.length && <p>該当する仕様はありません。</p>}
      </section>
    </div>
  );
}
