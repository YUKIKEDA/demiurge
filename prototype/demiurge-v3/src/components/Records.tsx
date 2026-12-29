import { isValidElement, useState, type ReactNode } from 'react';
export const gridJapanese = {
  contains: '含む',
  notContains: '含まない',
  equals: '等しい',
  notEqual: '等しくない',
  startsWith: 'で始まる',
  endsWith: 'で終わる',
  blank: '空欄',
  notBlank: '空欄以外',
  filterOoo: '検索語を入力',
  andCondition: 'かつ',
  orCondition: 'または',
  lessThan: '未満',
  greaterThan: 'より大きい',
  lessThanOrEqual: '以下',
  greaterThanOrEqual: '以上',
  inRange: '範囲内',
  noRowsToShow: '該当する行がありません',
  inRangeStart: '下限',
  inRangeEnd: '上限',
};
function content(v: ReactNode): string {
  if (Array.isArray(v)) return v.map(content).join(' ');
  if (isValidElement<{ children: ReactNode }>(v)) return content(v.props.children);
  return String(v ?? '');
}
const collator = new Intl.Collator('ja', { numeric: true });
export function Records({ columns, rows }: { columns: string[]; rows: ReactNode[][] }) {
  const [query, search] = useState('');
  const [sort, order] = useState({ i: -1, d: 1 });
  const shown = rows.filter((r) => content(r).toLowerCase().includes(query.toLowerCase()));
  if (sort.i >= 0) shown.sort((a, b) => sort.d * collator.compare(content(a[sort.i]), content(b[sort.i])));
  return (
    <>
      <div className="rec-filter">
        <input
          aria-label="表を検索"
          type="search"
          placeholder="表を検索"
          value={query}
          onChange={(e) => search(e.target.value)}
        />{' '}
        {shown.length} / {rows.length} 件
      </div>
      <div className="records adjustable">
        <table>
          <thead>
            <tr>
              {columns.map((c, i) => (
                <th key={c} aria-sort={sort.i !== i ? 'none' : sort.d === 1 ? 'ascending' : 'descending'}>
                  <div
                    style={{
                      width:
                        i === 0
                          ? 195
                          : c.includes('応答') || c.includes('方法') || c.includes('条件')
                            ? 340
                            : 180,
                    }}
                  >
                    <button onClick={() => order({ i, d: sort.i === i ? -sort.d : 1 })}>
                      {c} {sort.i === i ? (sort.d === 1 ? '↑' : '↓') : '↕'}
                    </button>
                  </div>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {shown.map((r, i) => (
              <tr key={i}>
                {r.map((c, j) => (
                  <td key={j}>{c}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        {!shown.length && <p>該当する項目はありません。</p>}
      </div>
    </>
  );
}
