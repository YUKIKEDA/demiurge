import React, { useState } from 'react';
import { Button, Popover, Table, Tooltip } from 'antd';
import { computeSpecSixStage, SIX_STAGE_META } from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { SixStageStatus } from '../domain/types';
import { Atlas } from './Atlas';

export const ProductMapHybridView: React.FC = () => {
  const store = useDemiurge();
  const [matrix, setMatrix] = useState(false);
  const realSpecs = store.filteredSpecs;
  return (
    <div className="demi-map-root">
      {!matrix ? (
        <Atlas matrix={() => setMatrix(true)} />
      ) : (
        <>
          <Button onClick={() => setMatrix(false)}>総合マップに戻る</Button>
          <div
            className="demi-six-table-wrap"
            aria-label="Q370 定義・設計・実装・検証・提供・成果の6段階実現マトリクス"
          >
            <Table
              size="small"
              pagination={{ pageSize: 15, showSizeChanger: false }}
              dataSource={realSpecs.map((sp) => ({
                key: sp.id,
                spec: sp,
                six: computeSpecSixStage(sp),
              }))}
              onRow={(rec) => ({
                onClick: () => store.selectEntity('spec', rec.spec.id),
                style: { cursor: 'pointer' },
              })}
              columns={[
                {
                  title: '仕様 / 要望',
                  key: 'name',
                  render: (_, rec) => (
                    <div>
                      <strong>
                        {rec.spec.id}@{rec.spec.revision} {rec.spec.title}
                      </strong>
                      <div style={{ fontSize:'var(--atlas-size)', opacity: 0.78 }}>
                        {rec.spec.goalId} &gt; {rec.spec.needId} {rec.spec.needName}
                      </div>
                    </div>
                  ),
                },
                ...(
                  [
                    ['definition', '定義'],
                    ['design', '設計'],
                    ['implementation', '実装'],
                    ['verification', '検証'],
                    ['release', '提供'],
                    ['outcome', '成果'],
                  ] as const
                ).map(([stageKey, stageLabel]) => ({
                  title: stageLabel,
                  key: stageKey,
                  width: 74,
                  align: 'center' as const,
                  render: (_: unknown, rec: { spec: (typeof realSpecs)[number]; six: SixStageStatus }) => {
                    const sym = rec.six[stageKey];
                    const m = SIX_STAGE_META[sym];
                    return (
                      <Popover
                        title={`${rec.spec.id} — ${stageLabel}: ${m.label}`}
                        content={
                          <div style={{ maxWidth: 280, fontSize:'var(--atlas-size)' }}>
                            <div>
                              <strong>仕様:</strong> {rec.spec.systemBehavior}
                            </div>
                            <div>
                              <strong>確認条件:</strong> {rec.spec.acceptanceTest}
                            </div>
                            <div>
                              <strong>設計参照:</strong> {rec.spec.designModule}
                            </div>
                          </div>
                        }
                      >
                        <Tooltip title={`${stageLabel}: ${m.label}`}>
                          <span
                            className="demi-six-cell-badge"
                            style={{ backgroundColor: m.bg, color: m.fg }}
                          >
                            {m.glyph}
                          </span>
                        </Tooltip>
                      </Popover>
                    );
                  },
                })),
              ]}
            />
          </div>
        </>
      )}
    </div>
  );
};
