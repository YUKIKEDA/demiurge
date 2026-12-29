import { QualityPanel } from './ReviewPanels';
import { useMemo, useState, useLayoutEffect, useRef, useEffect, type PointerEvent as PE } from 'react';
import { Dropdown, Modal, Tooltip } from 'antd';
import {
  ExpandOutlined,
  CompressOutlined,
  AimOutlined,
  SettingOutlined,
  BorderOuterOutlined,
  MinusOutlined,
  PlusOutlined,
  DownOutlined,
  RightOutlined,
  PictureOutlined,
  MoreOutlined,
} from '@ant-design/icons';
import { useDemiurge } from '../domain/store';
import { hasBasis } from '../domain/basis';
import { VERIFICATION_LABELS, OUTCOME_LABELS } from '../domain/invariants';
import type { EntityKind, SpecItem } from '../domain/types';
import './atlas.css';

type Specs = SpecItem[];
type Pos = { x: number; y: number };
type Edge = { d: string; hot: boolean; issue: boolean; label: string; refs: string };
type Box = Pos & { width: number; height: number };
const hits = (s: SpecItem, id: string) => [s.goalId, s.needId, s.id].includes(id) || hasBasis(s.basisRef, id);
const issue = (s: SpecItem) =>
  s.verification !== 'passed' || s.outcome === 'shortfall' || s.designLink !== 'linked';
const count = (ss: Specs) => ({
  ok: ss.filter((s) => s.verification === 'passed').length,
  met: ss.filter((s) => s.outcome === 'achieved').length,
  bad: ss.filter(issue).length,
  pending: ss.filter((s) => ['unverified', 'reverify'].includes(s.verification)).length,
  failed: ss.filter((s) => s.verification === 'failed' || s.verification === 'error').length,
});
const unique = (a: string[]) => Array.from(new Set(a));
const defaults = {
  open: [] as string[],
  zoom: 100,

  mini: false,
  summary: false,
  offsets: {} as Record<string, Pos>,
  only: false,
};
function read() {
  try {
    return {
      ...defaults,
      ...JSON.parse(localStorage.getItem('atlas.view') || '{}'),
      summary: false,
    } as typeof defaults;
  } catch {
    return defaults;
  }
}
function Metric({ name, n, total }: { name: string; n: number; total: number }) {
  return (
    <div className="a-metric">
      <span>{name}</span>
      <span className="a-track">
        <i style={{ width: (n / total) * 100 + '%' }} />
      </span>
      <strong>
        {n}/{total}
      </strong>
    </div>
  );
}
export function Atlas({ matrix }: { matrix: () => void }) {
  const st = useDemiurge(),
    id = st.selectedId;
  const [view, set] = useState(read),
    { open, zoom, mini, summary, offsets, only } = view;
  const font = st.fontLevel;
  const update = (v: Partial<typeof view>) => set((prev) => ({ ...prev, ...v }));
  const [focus, full] = useState(false),
    [analysis, analyze] = useState(false),
    [manual, move] = useState(false);
  const [extra, multi] = useState<string[]>(() => JSON.parse(localStorage.getItem('atlas.extra') || '[]')),
    [hover, over] = useState('');
  const [edge, explain] = useState<Edge | null>(null);
  useEffect(() => {
    localStorage.setItem('atlas.extra', JSON.stringify(extra));
  }, [extra]);
  const sc = useRef<HTMLDivElement>(null),
    paper = useRef<HTMLDivElement>(null);
  const [lines, draw] = useState<Edge[]>([]),
    [boxes, paint] = useState<Box[]>([]);
  const [rect, frame] = useState<Box>({ x: 0, y: 0, width: 0, height: 0 });
  const [size, resize] = useState({ w: 1, h: 1 });
  const pan = useRef<{ start: Pos; base: Pos; key: string } | null>(null),
    space = useRef(false);
  const skip = useRef(false),
    pending = useRef<string | null>(null);
  const [occurrence, setOccurrence] = useState<Record<string, string>>(() =>
    JSON.parse(localStorage.getItem('atlas.occurrence') || '{}'),
  );
  useEffect(() => {
    localStorage.setItem('atlas.occurrence', JSON.stringify(occurrence));
  }, [occurrence]);
  const selected = [id, ...extra].filter(Boolean);
  const all = st.filteredSpecs;
  const related = all.filter((s) => selected.some((i) => hits(s, i)));
  const ss = only && id ? related : all;
  const narrow = !!st.searchQuery.trim();
  const expanded = (key: string) => open.includes(key) || narrow;
  const compact = zoom < 95,
    detail = zoom >= 120;

  const caps = (rows: Specs) => st.capabilities.filter((c) => rows.some((s) => hasBasis(s.basisRef, c.id)));
  const path = related[0];
  const trail =
    !path || st.selectedKind === 'goal'
      ? id
      : [
          path.goalId,
          path.needId,
          st.selectedKind === 'capability'
            ? id
            : caps(related)
                .map((c) => c.id)
                .join(' / '),
          st.selectedKind === 'spec' ? id : '',
        ]
          .filter(Boolean)
          .join(' › ');
  const allKeys = useMemo(
    () => unique(ss.flatMap((s) => [s.goalId, s.needId, ...caps([s]).map((c) => s.needId + '/' + c.id)])),
    [all, id, extra, only, st.capabilities],
  );
  function toggle(key: string) {
    if (expanded(key) && !key.includes('/')) pending.current = key;
    if (narrow) st.setSearchQuery('');
    update({ open: expanded(key) ? open.filter((k) => k !== key) : [...open, key] });
  }
  function level(n: number) {
    update({
      open: allKeys.filter((k) => n === 3 || (n >= 1 && k.startsWith('G')) || (n >= 2 && !k.includes('/'))),
      offsets: {},
    });
    sc.current?.scrollTo(0, 0);
  }
  function reset() {
    st.setGoalFilter('ALL');
    st.setFocusFilter('all');
    st.setSearchQuery('');
    update({ only: false });
    if (id) pending.current = id;
  }
  function locate(target = id) {
    const el = Array.from(paper.current?.querySelectorAll<HTMLElement>('[data-node]') || []).find(
      (e) => e.dataset.key === occurrence[target] || (!occurrence[target] && e.dataset.node === target),
    );
    if (!el) return;
    const p = sc.current!,
      r = el.getBoundingClientRect(),
      b = p.getBoundingClientRect();
    p.scrollBy({
      top: r.top + r.height / 2 - b.top - b.height / 2 - 18,
      left: r.left < b.left || r.right > b.right ? r.left + r.width / 2 - b.left - b.width / 2 : 0,
    });
  }
  function reveal(target = id, fit = false) {
    const rows = st.activeSpecs.filter((s) => hits(s, target));
    if (!rows.length) return;
    if (!all.some((s) => hits(s, target))) reset();
    pending.current = target;
    // Fit by summarising large branches. Keep the user's font size legible.
    if (fit && rows.length * 105 > (sc.current?.clientHeight || 0) - 65) {
      const goals = unique(rows.map((s) => s.goalId));
      const needs = unique(rows.map((s) => s.needId));
      update({
        only: true,
        zoom: 75,
        offsets: {},
        open: needs.length * 100 < (sc.current?.clientHeight || 0) - 60 ? goals : [],
      });
      sc.current?.scrollTo(0, 0);
      return;
    }
    update({
      open: unique([
        ...open,
        ...rows.flatMap((s) => [s.goalId, s.needId, ...caps([s]).map((c) => s.needId + '/' + c.id)]),
      ]),
      ...(fit ? { only: true, zoom: rows.length > 4 ? 75 : 90, offsets: {} } : {}),
    });
  }
  useLayoutEffect(() => {
    if (narrow) {
      sc.current?.scrollTo(0, 0);
      if (ss.length === 1) locate(ss[0].id);
    }
  }, [st.searchQuery]);
  const last = useRef(localStorage.getItem('atlas.id') || '');
  useLayoutEffect(() => {
    if (last.current !== id) {
      if (!id) update({ only: false });
      else if (!skip.current && pending.current !== id && !extra.length) reveal();
      last.current = id;
    }
    localStorage.setItem('atlas.id', id);
    localStorage.setItem('atlas.kind', st.selectedKind);
  }, [id]);
  useLayoutEffect(() => {
    localStorage.setItem('atlas.view', JSON.stringify(view));

    if (pending.current) {
      locate(only && zoom < 100 && ss.length && ss.length <= 4 ? ss.at(-1)!.id : pending.current);
      pending.current = null;
    }
  }, [view]);
  function track() {
    const p = sc.current!;
    if (mini) frame({ x: p.scrollLeft, y: p.scrollTop, width: p.clientWidth, height: p.clientHeight });
    localStorage.setItem('atlas.scroll', JSON.stringify([p.scrollLeft, p.scrollTop]));
  }
  useLayoutEffect(() => {
    const [x, y] = JSON.parse(localStorage.getItem('atlas.scroll') || '[0,0]');
    sc.current!.scrollTo(x, y);
    track();
  }, []);
  useLayoutEffect(() => {
    const root = paper.current!,
      viewport = sc.current!;
    function layout() {
      for (const g of root.querySelectorAll<HTMLElement>('.a-group')) {
        const goal = g.querySelector<HTMLElement>('.goal')!;
        const target = g.querySelector<HTMLElement>('.a-row:has(.is-selected)');
        if (!g.classList.contains('expanded')) {
          goal.style.removeProperty('top');
          continue;
        }
        goal.style.top = target
          ? target.getBoundingClientRect().top +
            target.offsetHeight / 2 -
            g.getBoundingClientRect().top -
            g.offsetHeight / 2 +
            'px'
          : '0';
      }
      const origin = root.getBoundingClientRect(),
        nodes = new Map<string, Box>(),
        edges: Edge[] = [];
      const byId = new Map(ss.map((s) => [s.id, s]));
      const list = Array.from(root.querySelectorAll<HTMLElement>('[data-key]'));
      for (const el of list) {
        const b = el.getBoundingClientRect();
        nodes.set(el.dataset.key!, {
          x: b.left - origin.left,
          y: b.top - origin.top,
          width: b.width,
          height: b.height,
        });
      }
      for (const el of list) {
        const to = nodes.get(el.dataset.key!)!;
        for (const key of JSON.parse(el.dataset.parents || '[]') as string[]) {
          const from = nodes.get(key);
          if (!from) continue;
          const x = from.x + from.width,
            y = from.y + from.height / 2,
            X = to.x,
            Y = to.y + to.height / 2,
            m = (x + X) / 2;
          const ids = JSON.parse(el.dataset.ids!) as string[];
          const source = key.split('/').pop()!;
          const rows = ids.map((i) => byId.get(i)!).filter((s) => s && hits(s, source));
          const hot = rows.some((s) => selected.some((i) => hits(s, i)) || (hover && hits(s, hover)));
          edges.push({
            d: 'M' + x + ' ' + y + ' C' + m + ' ' + y + ' ' + m + ' ' + Y + ' ' + X + ' ' + Y,
            hot,
            issue: rows.some(issue),
            label: source + ' → ' + el.dataset.node,
            refs: rows.map((s) => s.id + '　' + s.title + '　根拠 ' + s.basisRef).join('\n'),
          });
        }
      }
      draw(edges.sort((a, b) => Number(a.hot) - Number(b.hot)));
      paint([...nodes.values()]);
      resize({
        w: Math.max(root.offsetWidth, ...[...nodes.values()].map((n) => n.x + n.width)),
        h: Math.max(root.offsetHeight, ...[...nodes.values()].map((n) => n.y + n.height)),
      });
      track();
    }
    layout();
    let width = viewport.clientWidth;
    const observer = new ResizeObserver(() => {
      layout();
      if (id && viewport.clientWidth < width) locate();
      width = viewport.clientWidth;
    });
    observer.observe(root);
    observer.observe(viewport);
    return () => observer.disconnect();
  }, [view, all, id, extra, hover, focus, st.activeLens]);
  function zoomTo(z: number) {
    if (id) pending.current = id;
    update({ zoom: Math.max(65, Math.min(150, z)) });
  }
  function home() {
    move(false);
    analyze(false);
    update({ summary: false });
    level(0);
    update({ only: false, zoom: 75 });
    reset();
    st.selectEntity('goal', '');
    multi([]);
  }
  function choose(kind: EntityKind, key: string, ctrl = false, instance = key) {
    if (kind === 'capability') setOccurrence((prev) => ({ ...prev, [key]: instance }));
    if (skip.current) {
      skip.current = false;
      return;
    }
    if (ctrl && key === id) {
      const next = extra.at(-1) || '';
      multi(extra.slice(0, -1));
      st.selectEntity(
        st.goals.some((g) => g.id === next)
          ? 'goal'
          : st.needs.some((n) => n.id === next)
            ? 'need'
            : st.capabilities.some((c) => c.id === next)
              ? 'capability'
              : 'spec',
        next,
      );
      return;
    }
    if (ctrl && id) {
      multi(
        extra.includes(key)
          ? extra.filter((k) => k !== key)
          : unique([...extra, id]).filter((k) => k !== key),
      );
      if (extra.includes(key)) return;
    } else multi([]);
    st.selectEntity(kind, key);
  }
  useEffect(() => {
    const el = sc.current!;
    function wheel(e: WheelEvent) {
      if (e.ctrlKey || e.metaKey) {
        e.preventDefault();
        zoomTo(zoom + (e.deltaY > 0 ? -10 : 10));
      } else if (e.shiftKey && e.deltaY) {
        e.preventDefault();
        el.scrollLeft += e.deltaY;
      }
    }
    function key(e: KeyboardEvent) {
      if (
        (e.target as HTMLElement).closest(
          'input:not([type=checkbox]),textarea,[contenteditable=true],.ant-modal,.ant-select',
        ) ||
        e.ctrlKey ||
        e.metaKey ||
        e.altKey ||
        edge
      )
        return;
      if (e.code === 'Space' && !(e.target as HTMLElement).closest('button,input')) {
        space.current = true;
        e.preventDefault();
      }
      if (e.key === 'Escape') {
        if (focus) full(false);
        else {
          multi([]);
          st.selectEntity('goal', '');
          update({ only: false });
        }
      }
      if (e.key === 'Home') {
        e.preventDefault();
        home();
      }
      if (e.key.toLowerCase() === 'f' && id) reveal(id, true);
    }
    const up = () => {
      space.current = false;
    };
    el.addEventListener('wheel', wheel, { passive: false });
    window.addEventListener('keydown', key);
    window.addEventListener('keyup', up);
    window.addEventListener('blur', up);
    return () => {
      el.removeEventListener('wheel', wheel);
      window.removeEventListener('keydown', key);
      window.removeEventListener('keyup', up);
      window.removeEventListener('blur', up);
    };
  });
  function start(e: PE<HTMLDivElement>) {
    skip.current = false;
    const el = (e.target as HTMLElement).closest<HTMLElement>('[data-key]');
    if (
      e.button !== 0 ||
      (!space.current && ((el && !manual) || (e.target as HTMLElement).closest('button,path')))
    )
      return;
    const key = manual && !space.current ? el?.dataset.key || '' : '';
    pan.current = {
      start: { x: e.clientX, y: e.clientY },
      base: key ? offsets[key] || { x: 0, y: 0 } : { x: sc.current!.scrollLeft, y: sc.current!.scrollTop },
      key,
    };
  }
  function drag(e: PE<HTMLDivElement>) {
    if (!pan.current || !e.buttons) return;
    const { start, base, key } = pan.current,
      dx = e.clientX - start.x,
      dy = e.clientY - start.y;
    if (!skip.current && Math.hypot(dx, dy) < 4) return;
    skip.current = true;
    e.currentTarget.setPointerCapture(e.pointerId);
    if (key) {
      const el = Array.from(paper.current!.querySelectorAll<HTMLElement>('[data-key]')).find(
        (n) => n.dataset.key === key,
      )!;
      const origin = paper.current!.getBoundingClientRect(),
        b = el.getBoundingClientRect();
      const old = offsets[key] || { x: 0, y: 0 };
      update({
        offsets: {
          ...offsets,
          [key]: {
            x: Math.max(base.x + dx, old.x + origin.left - b.left),
            y: Math.max(base.y + dy, old.y + origin.top - b.top),
          },
        },
      });
    } else sc.current!.scrollTo(base.x - dx, base.y - dy);
  }
  function card(
    kind: EntityKind,
    node: string,
    key: string,
    parents: string[],
    rows: Specs,
    title: string,
    body: string,
    more: string,
    fold = true,
  ) {
    const chosen = selected.includes(node) && (!occurrence[node] || occurrence[node] === key);
    const pos = kind === 'goal' && !expanded(key) ? undefined : offsets[key],
      c = count(rows),
      spec = kind === 'spec' ? rows[0] : null;
    const hot = rows.some((s) => selected.some((i) => hits(s, i)) || (hover && hits(s, hover)));
    const show = expanded(key);
    const menu = [
      { key: 'detail', label: '詳細を開く', onClick: () => st.openEntityTab(kind, node) },
      {
        key: 'focus',
        label: '関連のみ表示',
        onClick: () => {
          choose(kind, node, false, key);
          reveal(node, true);
        },
      },
      {
        key: 'source',
        label: '関連の根拠',
        onClick: () =>
          explain({
            label: node + ' の関連仕様',
            refs: rows.map((s) => s.id + '　' + s.basisRef).join('\n'),
            hot: false,
            issue: false,
            d: '',
          }),
      },
    ];
    return (
      <Dropdown key={key} trigger={['contextMenu']} menu={{ items: menu }}>
        <div
          role="button"
          aria-pressed={chosen}
          tabIndex={0}
          data-key={key}
          data-node={node}
          data-ids={JSON.stringify(rows.map((s) => s.id))}
          data-parents={JSON.stringify(parents)}
          style={pos ? { transform: 'translate(' + pos.x + 'px,' + pos.y + 'px)', zIndex: 4 } : {}}
          className={[
            'a-card',
            kind,
            chosen ? 'is-selected' : '',
            hot ? 'is-highlighted' : '',
            analysis && c.bad ? 'problem' : '',
          ].join(' ')}
          onClick={(e) => {
            if (e.detail <= 1) choose(kind, node, e.ctrlKey || e.metaKey, key);
          }}
          onDoubleClick={() => st.openEntityTab(kind, node)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && e.target === e.currentTarget) choose(kind, node, e.ctrlKey, key);
          }}
          onMouseEnter={() => over(node)}
          onMouseLeave={() => over('')}
        >
          <div className="a-id">
            {fold && (
              <button
                aria-label={node + (show ? ' を折りたたむ' : ' を展開')}
                aria-expanded={show}
                onClick={(e) => {
                  e.stopPropagation();
                  toggle(key);
                }}
              >
                {show ? <DownOutlined /> : <RightOutlined />}
              </button>
            )}
            <b>{node}</b>
            <span>{spec ? '版 ' + spec.revision : rows.length + '仕様'}</span>
          </div>
          <strong>{title}</strong>
          {!compact && body && <p>{body}</p>}
          {detail && more && <p>{more}</p>}
          {spec ? (
            <div className="a-tags">
              <span className={c.ok ? 'pass' : 'neutral'}>
                {VERIFICATION_LABELS[spec.verification].label}
              </span>
              <span className={c.met ? 'pass' : spec.outcome === 'shortfall' ? 'warn' : 'neutral'}>
                {OUTCOME_LABELS[spec.outcome].label}
              </span>
            </div>
          ) : (
            !compact && (
              <div className="a-detail">
                仕様適合 {c.ok}/{rows.length}　成果達成 {c.met}/{rows.length}
                {(analysis || detail) && (
                  <div>
                    未検証・再検証 {c.pending}　失敗・エラー {c.failed}
                  </div>
                )}
              </div>
            )
          )}
        </div>
      </Dropdown>
    );
  }
  function group(g: (typeof st.goals)[number]) {
    const gs = ss.filter((s) => s.goalId === g.id);
    if (!gs.length) return null;
    const ns = st.needs.filter((n) => gs.some((s) => s.needId === n.id)),
      cs = caps(gs),
      c = count(gs);
    const bar = (kind: string, children: React.ReactNode) => (
      <button
        className="a-aggregate"
        onClick={() => toggle(g.id)}
        aria-label={g.id + ' の' + kind + 'を展開'}
      >
        {children}
      </button>
    );
    const show = expanded(g.id);
    return (
      <section
        className={'a-group ' + (show ? 'expanded' : '') + (analysis && c.bad ? ' flagged' : '')}
        key={g.id}
      >
        {card('goal', g.id, g.id, [], gs, g.title, show ? g.outcomeQuestion : '', '')}
        {!show ? (
          <>
            {bar(
              '要望',
              <>
                <b>{ns.length}件の要望</b>
                <span>
                  {ns
                    .slice(0, compact ? 1 : 2)
                    .map((n) => n.name)
                    .join('、')}
                  {ns.length > (compact ? 1 : 2) ? ' ほか' : ''}
                </span>
              </>,
            )}
            {bar(
              '要件',
              <>
                <b>{cs.length}件の要件</b>
                <span>
                  {cs.filter((c) => c.category === 'FR').length} 機能　
                  {cs.filter((c) => c.category === 'NFR').length} 非機能
                  {cs.some((c) => c.category === 'UX') ? '　UX' : ''}
                </span>
              </>,
            )}
            {bar(
              '仕様',
              <>
                <Metric name="仕様適合" n={c.ok} total={gs.length} />
                <Metric name="成果達成" n={c.met} total={gs.length} />
                <span className="a-info">
                  未検証・再検証 {c.pending}件　失敗・エラー {c.failed}件
                </span>
              </>,
            )}
          </>
        ) : (
          <div className="a-branches">
            {ns.map((n) => {
              const rows = gs.filter((s) => s.needId === n.id),
                cc = caps(rows),
                showN = expanded(n.id);
              const children = rows.filter(
                (s) =>
                  !cc.some((c) => hasBasis(s.basisRef, c.id)) ||
                  cc.some((c) => expanded(n.id + '/' + c.id) && hasBasis(s.basisRef, c.id)),
              );
              return (
                <div key={n.id} className="a-row">
                  {card(
                    'need',
                    n.id,
                    n.id,
                    [g.id],
                    rows,
                    n.name,
                    n.pain,
                    n.stakeholder + ' ・ ' + n.successCriterion,
                  )}
                  {!showN ? (
                    <button className="a-more" onClick={() => toggle(n.id)}>
                      {cc.length}要件　{rows.length}仕様を展開　→　未検証・再検証 {count(rows).pending}
                      件　失敗・エラー {count(rows).failed}件
                    </button>
                  ) : (
                    <>
                      <div className="a-stack">
                        {cc.map((c) =>
                          card(
                            'capability',
                            c.id,
                            n.id + '/' + c.id,
                            [n.id],
                            rows.filter((s) => hasBasis(s.basisRef, c.id)),
                            c.title,
                            '',
                            c.category + ' ・ ' + c.specIds.length + '仕様に関連',
                          ),
                        )}
                        {!cc.length && <span>要件未接続</span>}
                      </div>
                      <div className="a-stack">
                        {children.map((s) =>
                          card(
                            'spec',
                            s.id,
                            s.id,
                            cc
                              .filter((c) => hasBasis(s.basisRef, c.id) && expanded(n.id + '/' + c.id))
                              .map((c) => n.id + '/' + c.id),
                            [s],
                            s.title,
                            st.activeLens === 'system'
                              ? s.designModule + ' ・ ' + s.implSymbol
                              : s.userAction + ' → ' + s.systemBehavior,
                            s.acceptanceTest,
                            false,
                          ),
                        )}
                        {children.length < rows.length && (
                          <button
                            className="a-more"
                            onClick={() =>
                              update({ open: unique([...open, ...cc.map((c) => n.id + '/' + c.id)]) })
                            }
                          >
                            残り{rows.length - children.length}仕様を展開
                          </button>
                        )}
                      </div>
                    </>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </section>
    );
  }
  // Keep scrolling independent of React/Ant node count.
  const groups = useMemo(() => st.goals.map(group), [st, view, hover, extra, analysis, occurrence]);
  const item = (label: string, action: () => void, key = label) => ({ key, label, onClick: action });
  const tool = (label: string, icon: React.ReactNode, action: () => void, active = false) => (
    <Tooltip title={label}>
      <button aria-label={label} aria-pressed={active} onClick={action}>
        {icon}
        {label === 'ミニマップ'
          ? ' ミニマップ'
          : label === '全体表示 (Home)'
            ? ' 全体'
            : label === '選択位置に戻る'
              ? ' 選択位置'
              : ''}
      </button>
    </Tooltip>
  );
  return (
    <div
      className={
        'atlas ' + (compact ? 'a-compact ' : '') + (focus ? 'a-full' : '') + (manual ? ' a-manual' : '')
      }
      style={{ '--az': zoom / 100, '--at': [14, 16, 18][font] + 'px' } as React.CSSProperties}
    >
      <div className="a-tools">
        <h1 title="人間の意図を、検証可能なソフトウェアとして実現する">
          {id
            ? trail + (extra.length ? ' ほか' + extra.length + '件' : '')
            : '人間の意図を、検証可能なソフトウェアとして実現する'}
        </h1>
        <button onClick={() => st.openSitemapPage('overview', 'product_overview')}>プロダクト概要へ</button>
        <button onClick={() => update({ summary: true })} aria-haspopup="dialog">
          品質を調べる
        </button>
        <Modal
          open={summary}
          title="マップに表示中の仕様"
          footer={null}
          width={720}
          destroyOnHidden
          onCancel={() => update({ summary: false })}
        >
          <QualityPanel specs={ss} close={() => update({ summary: false })} />
          <button
            className="record-link"
            onClick={() => {
              update({ summary: false });
              st.setFocusFilter('passed_shortfall');
              st.openSitemapPage('capability_spec', 'specifications_list');
            }}
          >
            適合・成果未達を仕様一覧で開く →
          </button>
        </Modal>
        <Dropdown
          trigger={['click']}
          menu={{
            items: [
              item('全折りたたみ', () => level(0)),
              item('要望まで展開', () => level(1)),
              item('要件まで展開', () => level(2)),
              item('全展開', () => level(3)),
            ],
          }}
        >
          <button>
            階層 <DownOutlined />
          </button>
        </Dropdown>
        {id && (
          <>
            <label>
              <input
                type="checkbox"
                checked={only}
                onChange={() => {
                  update({ only: !only });
                  reveal();
                }}
              />
              関連のみ表示
            </label>
            {tool('選択位置に戻る', <AimOutlined />, () => reveal())}
          </>
        )}

        {tool('全体表示 (Home)', <BorderOuterOutlined />, home)}
        {tool('縮小', <MinusOutlined />, () => zoomTo(zoom - 10))}
        {tool('100%に戻す', zoom + '%', () => zoomTo(100))}
        {tool('拡大', <PlusOutlined />, () => zoomTo(zoom + 10))}
        {tool('ミニマップ', <PictureOutlined />, () => update({ mini: !mini }), mini)}
        <Dropdown
          trigger={['click']}
          menu={{
            items: [
              ...['コンパクト', '標準', 'ゆったり'].map((t, i) =>
                item((i === font ? '✓ ' : '') + '文字サイズ ・ ' + t, () => st.setFontLevel(i)),
              ),
              item(manual ? '手動配置を終了' : '手動配置', () => move(!manual)),
              item('自動配置に戻す', () => {
                move(false);
                update({ offsets: {} });
              }),
            ],
          }}
        >
          <button aria-label="文字サイズと配置">
            <SettingOutlined />
          </button>
        </Dropdown>
        {tool(
          focus ? '集中モードを終了' : '集中モード',
          focus ? <CompressOutlined /> : <ExpandOutlined />,
          () => full(!focus),
        )}
        <Dropdown
          trigger={['click']}
          menu={{
            items: [
              item('6段階実現状況マトリクス', matrix),
              item(analysis ? '問題分析を終了' : '問題分析', () => analyze(!analysis)),
              item('選択範囲にフィット (F)', () => id && reveal(id, true)),
              item('現在地ブリーフィング', () => st.openSitemapPage('overview', 'current_briefing')),
              item('体験フロー', () => st.openSitemapPage('experience', 'flow_seven_lanes')),
              item('操作方法と出典', () =>
                explain({
                  label: 'マップの操作と出典',
                  d: '',
                  hot: false,
                  issue: false,
                  refs: '本体クリックで経路と詳細を表示。山形で展開・収納。Ctrl＋クリックで複数選択。右クリックで操作一覧。空白またはSpace＋ドラッグで移動。Shift＋ホイールで横移動、Ctrl＋ホイールでズーム。Fで関連経路、Homeで全体、Escで解除。\n\nQ236 画面構成、Q257〜258 経路、Q369〜370 図表、Q379〜389 閲覧操作。要件は要望ごとに再掲し、件数はIDで集計。未検証等は未検証と再検証待ち。要確認は仕様未適合・未検証等・成果未達・設計未接続や乖離のいずれか。判定は試作用の例。',
                }),
              ),
            ],
          }}
        >
          <button aria-label="マップのその他の操作">
            <MoreOutlined />
          </button>
        </Dropdown>
      </div>
      {(manual || analysis || narrow) && (
        <div className="a-summary">
          {analysis && <button onClick={() => analyze(false)}>問題分析を終了 ×</button>}
          {manual && <button onClick={() => move(false)}>手動配置を終了 ×</button>}
          {narrow && ss.length > 0 && <button onClick={reset}>絞り込みを解除 ×</button>}
        </div>
      )}
      <div
        className="a-scroll"
        ref={sc}
        onScroll={track}
        onPointerDown={start}
        onPointerMove={drag}
        onPointerUp={() => (pan.current = null)}
        onPointerCancel={() => (pan.current = null)}
      >
        {!ss.length ? (
          <div className="demi-map-empty">
            該当する仕様がありません。<button onClick={reset}>絞り込みを解除</button>
          </div>
        ) : null}
        <div className="a-plane" hidden={!ss.length}>
          <div className="a-head">
            {['目的・ゴール', '提供価値・要望', '機能・非機能要件', '仕様・検証・利用者成果'].map((t, i) => (
              <div key={t}>
                <b>{i + 1}</b>
                {t}{' '}
                <span>
                  {
                    [
                      unique(ss.map((s) => s.goalId)).length,
                      unique(ss.map((s) => s.needId)).length,
                      caps(ss).length,
                      ss.length,
                    ][i]
                  }
                </span>
              </div>
            ))}
          </div>
          <div ref={paper} className="a-paper">
            <svg className="a-wires" width={size.w} height={size.h}>
              {lines.map((l, i) => (
                <g key={i}>
                  <path
                    d={l.d}
                    stroke={
                      l.hot
                        ? 'var(--demi-accent)'
                        : analysis && l.issue
                          ? '#e77422'
                          : 'var(--demi-border-strong)'
                    }
                    strokeWidth={l.hot ? 2.7 : 1.4}
                  />
                  <path d={l.d} className="a-hit" aria-label={l.label} onClick={() => explain(l)} />
                </g>
              ))}
            </svg>
            {groups}
          </div>
        </div>
      </div>
      {mini && (
        <svg
          className="a-mini"
          aria-label="現在位置"
          viewBox={'0 0 ' + size.w + ' ' + size.h}
          preserveAspectRatio="none"
          onClick={(e) => {
            const b = e.currentTarget.getBoundingClientRect();
            sc.current!.scrollTo(
              ((e.clientX - b.x) / b.width) * size.w - rect.width / 2,
              ((e.clientY - b.y) / b.height) * size.h - rect.height / 2,
            );
          }}
        >
          {boxes.map((b, i) => (
            <rect key={i} {...b} fill="var(--demi-border-strong)" />
          ))}
          <rect
            {...rect}
            fill="#3989ff30"
            stroke="var(--demi-accent)"
            strokeWidth="2"
            vectorEffect="non-scaling-stroke"
          />
        </svg>
      )}
      <Modal open={!!edge} title={edge?.label} footer={null} onCancel={() => explain(null)}>
        <div style={{ whiteSpace: 'pre-wrap' }}>{edge?.refs}</div>
      </Modal>
    </div>
  );
}
