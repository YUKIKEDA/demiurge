import { HistoryPanel } from './ReviewPanels';
import { Records } from './Records';
import { useDemiurge } from '../domain/store';
import { SITEMAP_DOMAINS } from '../domain/catalogLoader';
import { computeSpecCompleteness, OUTCOME_LABELS, VERIFICATION_LABELS } from '../domain/invariants';
import type { SitemapPageId, EntityKind } from '../domain/types';
import { phases } from '../data/roadmap';
import { type ReactNode } from 'react';

export function SectionPage({ page }: { page: SitemapPageId }) {
  const s = useDemiurge();
  const specs = s.filteredSpecs;

  const link = (kind: EntityKind, id: string, text = id) => (
    <button
      className="record-link"
      aria-pressed={s.selectedId === id}
      key={id}
      onClick={() => s.selectEntity(kind, id)}
    >
      {text}
    </button>
  );
  const table = (columns: string[], rows: ReactNode[][]) => <Records columns={columns} rows={rows} />;
  function body() {
    switch (page) {
      case 'goals_criteria':
        return s.goals.map((g) => (
          <section className="goal-sheet" key={g.id}>
            <h2>{link('goal', g.id, g.id + ' ' + g.title)}</h2>
            <p>{g.outcomeQuestion}</p>
            {s.needs
              .filter((n) => n.goalId === g.id && specs.some((x) => x.needId === n.id))
              .map((n) => (
                <div key={n.id}>
                  {link('need', n.id, n.id + ' ' + n.name)}
                  <span>
                    <b>{n.stakeholder}の成功条件</b>
                    <br />
                    {n.successCriterion}
                  </span>
                  <span>
                    <b>確かめ方</b>
                    <br />
                    {n.observationMethod}
                  </span>
                </div>
              ))}
          </section>
        ));
      case 'vision_principles':
        return (
          <>
            <h2>開発の途中で「何のために作るのか」を見失わない</h2>
            <p>
              ユーザーが実現したいことを起点に、選択した設計の理由、実装、確認の根拠を辿れるようにする。仕様適合と利用者が得た成果を個別に評価する。
            </p>
            <div className="principles38">
              <section>
                <h3>相談の出発点を残す</h3>
                <p>依頼者が困っていることを原文で残し、AIが整理した要望や仕様から読み返せるようにします。</p>
                {link('need', 'N01', '相談を始めるときの要望')}
              </section>
              <section>
                <h3>変更する理由を伝える</h3>
                <p>
                  比較した案、採用の理由、変更してよい範囲を一緒に渡し、次の担当者も判断をたどれるようにします。
                </p>
                {link('need', 'N15', '引き継ぎの要望')}
              </section>
              <section>
                <h3>利用者に起きた変化を調べる</h3>
                <p>条件ごとのテスト結果と、使った人が目的を果たせたかを別々に記録します。</p>
                {link('need', 'N22', '利用者成果の要望')}
              </section>
            </div>
            <details>
              <summary>方針に関係する制約と判断の出典</summary>
              {s.constraints.map((c) => (
                <p key={c.id}>
                  <strong>{c.title}　</strong>
                  {c.ruleText} {c.decisionNums.map((q) => link('decision', 'Q' + q))}
                </p>
              ))}
            </details>
          </>
        );
      case 'scope_nonscope':
        return (
          <>
            <p>
              Demiurgeで合意と検証の記録をつなぎます。人が採否を決め、開発ツールがコードを編集し、CIがテストを実行します。
            </p>
            <div className="scope38">
              <section>
                <h2>Demiurgeで扱うこと</h2>
                <h3>設計</h3>困りごとを要望に整理し、変更が影響する仕様を探します。<h3>引き継ぎ</h3>
                合意した版、制約、受入条件を開発担当に渡し、実装への参照を残します。<h3>検証と成果</h3>
                どの版のどの条件を試したか、利用者にどんな効果があったかを記録します。
              </section>
              <section>
                <h2>人と外部ツールに委ねること</h2>
                <h3>人が判断する</h3>どの案を採るか、何を優先するか、提供してよいかを決めます。
                <h3>開発環境で作業する</h3>コードの編集とデバッグはIDEや開発エージェントで行います。
                <h3>CIで試験する</h3>外部の実行環境でテストを実行し、ログと結果を生成します。
              </section>
            </div>
            <details>
              <summary>分担を決めた議論</summary>
              {link('decision', 'Q166')} {link('decision', 'Q197')}
            </details>
          </>
        );
      case 'roadmap':
        return (
          <>
            <p>現在は Phase 1 の操作試作。次の段階に移る条件を開発計画から表示しています。</p>
            <ol className="road">
              <>
                {phases.map(([id, work, done], i) => (
                  <li key={id} aria-current={i === 1 ? 'step' : undefined}>
                    <b>
                      Phase {id}　{i === 1 ? '現在' : ''}
                    </b>
                    <h3>{work}</h3>
                    <details open={i === 1}>
                      <summary>完了条件</summary>
                      {done}
                    </details>
                  </li>
                ))}
              </>
            </ol>
          </>
        );
      case 'current_briefing':
        return (
          <>
            <h2>Phase 1　主要な操作を試し、迷った場所を見つける</h2>
            <p>
              次の段階に進むには、本人が主要シナリオを試し、改善後にもう一度評価した記録が必要です。以下は動作を試すためのサンプル集計です。
            </p>
            <button
              className="record-link"
              onClick={() => s.openSitemapPage('quality_outcome', 'ux_first_time_eval')}
            >
              初見で試す課題を確認する →
            </button>
            {table(
              ['目的', '仕様適合', '成果達成', '成果未達', '成果未評価', '次に確認すること'],
              s.goals.map((g) => {
                const rows = s.activeSpecs.filter((x) => !x.isSimulated && x.goalId === g.id);
                return [
                  link('goal', g.id, g.id + ' ' + g.title),
                  rows.filter((x) => x.verification === 'passed').length + '/' + rows.length,
                  ...['achieved', 'shortfall', 'unmeasured'].map(
                    (k) => rows.filter((x) => x.outcome === k).length,
                  ),
                  g.outcomeQuestion,
                ];
              }),
            )}
          </>
        );
      case 'needs_values':
        return table(
          ['要望', '対象者', '困りごと', '成功条件', '関連仕様'],
          s.needs
            .filter((n) => specs.some((x) => x.needId === n.id))
            .map((n) => [
              link('need', n.id, n.id + ' ' + n.name),
              n.stakeholder,
              n.pain,
              n.successCriterion,
              specs.filter((x) => x.needId === n.id).map((x) => link('spec', x.id)),
            ]),
        );
      case 'acceptance_criteria':
        return table(
          ['仕様', '利用者操作', '期待応答', '受入確認方法', '検証判定例'],
          specs.map((x) => [
            link('spec', x.id, x.id + ' ' + x.title),
            x.userAction,
            x.systemBehavior,
            x.acceptanceTest,
            VERIFICATION_LABELS[x.verification].label,
          ]),
        );
      case 'gaps_completeness':
        return (
          <>
            <p>7項目の記述不足と、仕様に適合しても成果が未達のケースを抽出します。</p>
            {table(
              ['仕様', '記述充足率', '不足項目', '仕様判定例', '利用者成果例'],
              s.activeSpecs
                .map((x) => ({ x, ...computeSpecCompleteness(x) }))
                .filter(
                  ({ x, percent }) =>
                    percent < 100 || (x.verification === 'passed' && x.outcome === 'shortfall'),
                )
                .sort((a, b) => a.percent - b.percent)
                .map(({ x, percent, missingSlots }) => [
                  link('spec', x.id, x.id + ' ' + x.title),
                  percent + '%',
                  missingSlots.join('、') || '記述不足なし',
                  VERIFICATION_LABELS[x.verification].label,
                  OUTCOME_LABELS[x.outcome].label,
                ]),
            )}
          </>
        );
      case 'recent_changes':
        return (
          <>
            <button
              className="record-link"
              onClick={() => s.openSitemapPage('change_activity', 'baselines_history')}
            >
              保存時点を管理する →
            </button>
            <HistoryPanel wide specs={s.activeSpecs.filter((x) => !x.isSimulated)} />
          </>
        );
    }
  }
  return (
    <div className="demi-doc-scroll section-page">
      <h1>{SITEMAP_DOMAINS.flatMap((d) => d.pages).find((p) => p.id === page)?.label}</h1>
      {body()}
    </div>
  );
}
