import { gridJapanese } from './Records';
import { useCellRange } from './useCellRange';
import { LabeledSelect } from './LabeledSelect';
/**
 * @fileoverview Genuine AG Grid Community v37 Data Grid View (`Q211`, `Q260`, `Q262`).
 * Provides Excel-grade inline editing (auto-draft creation Q209), multi-row checkbox selection
 * and batch updates, dynamic related-entity column addition (Q260), 1-to-many display mode switching (Q262),
 * floating filters, column pinning/resizing, TSV/Excel bulk paste & export, and global Undo/Redo.
 */

import React, { useCallback, useMemo, useRef, useState } from 'react';
import {
  CellStyleModule,
  RowApiModule,
  ScrollApiModule,
  ColumnApiModule,
  RenderApiModule,
  TooltipModule,
  LocaleModule,
  ClientSideRowModelModule,
  ColumnAutoSizeModule,
  colorSchemeDarkBlue,
  colorSchemeLight,
  ModuleRegistry,
  NumberFilterModule,
  QuickFilterModule,
  RowSelectionModule,
  SelectEditorModule,
  TextEditorModule,
  TextFilterModule,
  themeQuartz,
  UndoRedoEditModule,
} from 'ag-grid-community';
import type { ColDef, CellValueChangedEvent, SelectionChangedEvent } from 'ag-grid-community';
import { AgGridReact } from 'ag-grid-react';
import { Button, Checkbox, Input, message, Modal, Popover, Segmented, Space, Tag } from 'antd';
import { CopyOutlined, ImportOutlined, SettingOutlined } from '@ant-design/icons';
import {
  computeSpecCompleteness,
  DESIGN_LINK_LABELS,
  OUTCOME_LABELS,
  PROVENANCE_LABELS,
  VERIFICATION_LABELS,
} from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { HumanPriorityChoice, OutcomeStatus, SpecItem, VerificationStatus } from '../domain/types';

ModuleRegistry.registerModules([
  LocaleModule,
  ClientSideRowModelModule,
  RowSelectionModule,
  TextFilterModule,
  NumberFilterModule,
  QuickFilterModule,
  TextEditorModule,
  SelectEditorModule,
  ColumnAutoSizeModule,
  CellStyleModule,
  RowApiModule,
  ScrollApiModule,
  ColumnApiModule,
  RenderApiModule,
  TooltipModule,
  UndoRedoEditModule,
]);

type ExtraColumnKey =
  | 'goalTitle'
  | 'needPain'
  | 'needWin'
  | 'basisRef'
  | 'designModule'
  | 'provenance'
  | 'completeness'
  | 'decisions'
  | 'humanPriority';

interface GridRowData {
  id: string;
  revision: number;
  goalId: string;
  goalTitle: string;
  needId: string;
  needName: string;
  needPain: string;
  needWin: string;
  title: string;
  stakeholder: string;
  userAction: string;
  systemBehavior: string;
  acceptanceTest: string;
  basisRef: string;
  designModule: string;
  verification: VerificationStatus;
  outcome: OutcomeStatus;
  designLinkLabel: string;
  provenanceLabel: string;
  completenessPct: number;
  decisionsCountText: string;
  decisionsInlineText: string;
  humanPriority: HumanPriorityChoice;
  consensus: string;
  isSimulated: boolean;
}

export const AgGridExplorerView: React.FC = () => {
  const store = useDemiurge();
  const gridRef = useRef<AgGridReact<GridRowData> | null>(null);
  const range = useCellRange(gridRef);

  const [extraCols, setExtraCols] = useState<ExtraColumnKey[]>([
    'basisRef',
    'completeness',
    'decisions',
    'humanPriority',
  ]);
  const [oneToManyMode, setOneToManyMode] = useState<'count' | 'inline_list'>('inline_list');
  const [selectedRowIds, setSelectedRowIds] = useState<string[]>([]);
  const [bulkVer, setBulkVer] = useState<VerificationStatus | undefined>(undefined);
  const [bulkOut, setBulkOut] = useState<OutcomeStatus | undefined>(undefined);
  const [bulkPrio, setBulkPrio] = useState<HumanPriorityChoice | undefined>(undefined);

  const [tsvModalOpen, setTsvModalOpen] = useState(false);
  const [tsvInput, setTsvInput] = useState(
    'SP-07a\t一覧表から変更のつながりを高速に調べる\t仕様行を複数選択して絞り込む\tAG Grid上で関連仕様・検証・成果を即座に並列比較し一括編集下書きを作る\nSP-99a\tExcelからの新規要望一括取込テスト\tTSV行を貼り付ける\t自動的に変更案下書きとして登録し未検証状態にする',
  );

  const agTheme = useMemo(
    () =>
      store.themeMode === 'dark'
        ? themeQuartz.withPart(colorSchemeDarkBlue).withParams({
            fontSize: [14, 15, 17][store.fontLevel],
            headerFontSize: [14, 15, 17][store.fontLevel],
            rowHeight: 40,
            headerHeight: 40,
          })
        : themeQuartz.withPart(colorSchemeLight).withParams({
            fontSize: [14, 15, 17][store.fontLevel],
            headerFontSize: [14, 15, 17][store.fontLevel],
            rowHeight: 40,
            headerHeight: 40,
          }),
    [store.themeMode, store.fontLevel],
  );

  const goalMap = useMemo(() => new Map(store.goals.map((g) => [g.id, g])), [store.goals]);
  const needMap = useMemo(() => new Map(store.needs.map((n) => [n.id, n])), [store.needs]);

  const rowData: GridRowData[] = useMemo(
    () =>
      store.filteredSpecs.map((sp: SpecItem) => {
        const g = goalMap.get(sp.goalId);
        const nd = needMap.get(sp.needId);
        const comp = computeSpecCompleteness(sp);
        return {
          id: sp.id,
          revision: sp.revision,
          goalId: sp.goalId,
          goalTitle: g ? `${g.id}: ${g.title}` : sp.goalId,
          needId: sp.needId,
          needName: `${sp.needId} ${sp.needName}`,
          needPain: nd?.pain ?? '',
          needWin: nd?.successCriterion ?? '',
          title: sp.title,
          stakeholder: sp.stakeholder,
          userAction: sp.userAction,
          systemBehavior: sp.systemBehavior,
          acceptanceTest: sp.acceptanceTest,
          basisRef: sp.basisRef,
          designModule: `${DESIGN_LINK_LABELS[sp.designLink].symbol} ${sp.designModule}`,
          verification: sp.verification,
          outcome: sp.outcome,
          designLinkLabel: `${DESIGN_LINK_LABELS[sp.designLink].symbol} ${DESIGN_LINK_LABELS[sp.designLink].label}`,
          provenanceLabel: `${PROVENANCE_LABELS[sp.provenance].symbol} ${PROVENANCE_LABELS[sp.provenance].label}`,
          completenessPct: comp.percent,
          decisionsCountText: `${sp.relatedDecisionIds.length}件`,
          decisionsInlineText: sp.relatedDecisionIds.join(', '),
          humanPriority: store.humanPriorities[sp.id] ?? '未決定',
          consensus: sp.consensus === 'draft' ? '下書き変更案' : '合意済',
          isSimulated: sp.isSimulated,
        };
      }),
    [goalMap, needMap, store.filteredSpecs, store.humanPriorities],
  );

  const columnDefs: ColDef<GridRowData>[] = useMemo(() => {
    const cols: ColDef<GridRowData>[] = [
      {
        field: 'id',
        headerName: '仕様ID',
        width: 144,
        pinned: 'left',
        cellRenderer: (p: { data?: GridRowData }) =>
          p.data ? (
            <span>
              <strong>{p.data.id}</strong>@{p.data.revision}
              {p.data.consensus === '下書き変更案' ? ' *' : ''}
            </span>
          ) : null,
      },
      {
        field: 'needName',
        headerName: '上位要望',
        width: 175,
        filter: true,
      },
      {
        field: 'title',
        headerName: '手順・仕様名',
        width: 220,
        editable: true,
        filter: true,
      },
      {
        field: 'stakeholder',
        headerName: '対象利用者',
        width: 125,
        editable: true,
        filter: true,
      },
      {
        field: 'userAction',
        headerName: '利用者操作 (編集可)',
        width: 220,
        editable: true,
        filter: true,
      },
      {
        field: 'systemBehavior',
        headerName: '仕様・システム応答 (編集可)',
        width: 310,
        editable: true,
        filter: true,
      },
      {
        field: 'verification',
        cellRenderer: (p: { value: string; valueFormatted?: string }) => (
          <span
            className={
              'state-chip ' +
              (/接続済/.test(p.value) ? 'connected' : /未接続|乖離/.test(p.value) ? 'shortfall' : p.value)
            }
          >
            {p.valueFormatted || p.value}
          </span>
        ),
        headerName: '仕様適合',
        width: 165,
        editable: true,
        cellEditor: 'agSelectCellEditor',
        cellEditorParams: {
          values: ['passed', 'failed', 'unverified', 'reverify', 'error'],
        },
        valueFormatter: (p) =>
          p.value
            ? `${VERIFICATION_LABELS[p.value as VerificationStatus].symbol} ${VERIFICATION_LABELS[p.value as VerificationStatus].label}`
            : '',
      },
      {
        field: 'outcome',
        cellRenderer: (p: { value: string; valueFormatted?: string }) => (
          <span
            className={
              'state-chip ' +
              (/接続済/.test(p.value) ? 'connected' : /未接続|乖離/.test(p.value) ? 'shortfall' : p.value)
            }
          >
            {p.valueFormatted || p.value}
          </span>
        ),
        headerName: '利用者成果',
        width: 165,
        editable: true,
        cellEditor: 'agSelectCellEditor',
        cellEditorParams: {
          values: ['achieved', 'shortfall', 'unmeasured'],
        },
        valueFormatter: (p) =>
          p.value
            ? `${OUTCOME_LABELS[p.value as OutcomeStatus].symbol} ${OUTCOME_LABELS[p.value as OutcomeStatus].label}`
            : '',
      },
      {
        field: 'designLinkLabel',
        cellRenderer: (p: { value: string; valueFormatted?: string }) => (
          <span
            className={
              'state-chip ' +
              (/接続済/.test(p.value) ? 'connected' : /未接続|乖離/.test(p.value) ? 'shortfall' : p.value)
            }
          >
            {p.valueFormatted || p.value}
          </span>
        ),
        headerName: '設計接続',
        width: 165,
        filter: true,
      },
    ];

    if (extraCols.includes('goalTitle')) {
      cols.push({ field: 'goalTitle', headerName: '関連ゴール (Q260)', width: 210, filter: true });
    }
    if (extraCols.includes('needPain')) {
      cols.push({ field: 'needPain', headerName: '要望の課題・痛み (Q260)', width: 240, filter: true });
    }
    if (extraCols.includes('needWin')) {
      cols.push({ field: 'needWin', headerName: '要望の成功基準 (Q260)', width: 240, filter: true });
    }
    if (extraCols.includes('basisRef')) {
      cols.push({ field: 'basisRef', headerName: '機能要件 (FR/NFR)', width: 130, filter: true });
    }
    if (extraCols.includes('designModule')) {
      cols.push({ field: 'designModule', headerName: '実装モジュール', width: 230, filter: true });
    }
    if (extraCols.includes('provenance')) {
      cols.push({ field: 'provenanceLabel', headerName: '成立経緯 (Q55)', width: 165, filter: true });
    }
    if (extraCols.includes('completeness')) {
      cols.push({
        field: 'completenessPct',
        headerName: '充足度 (Q173)',
        width: 120,
        valueFormatter: (p) => `${p.value ?? 0}%`,
      });
    }
    if (extraCols.includes('decisions')) {
      cols.push({
        field: oneToManyMode === 'count' ? 'decisionsCountText' : 'decisionsInlineText',
        headerName: oneToManyMode === 'count' ? '関連判断の件数' : '関連判断の番号',
        width: 175,
        filter: true,
      });
    }
    if (extraCols.includes('humanPriority')) {
      cols.push({
        field: 'humanPriority',
        headerName: '人の優先決定 (Q297)',
        width: 150,
        editable: true,
        cellEditor: 'agSelectCellEditor',
        cellEditorParams: {
          values: ['最優先着手', '次期対応', '保留・様子見', '未決定'],
        },
      });
    }

    // Keep both judgements together before the long narrative columns.
    const order = ['id', 'title', 'verification', 'outcome', 'designLinkLabel'];
    return cols.sort(
      (a, b) =>
        (order.includes(a.field!) ? order.indexOf(a.field!) : order.length) -
        (order.includes(b.field!) ? order.indexOf(b.field!) : order.length),
    );
  }, [extraCols, oneToManyMode]);

  const onCellValueChanged = useCallback(
    (event: CellValueChangedEvent<GridRowData>) => {
      const row = event.data;
      if (!row || !event.colDef.field) return;
      const f = event.colDef.field;
      if (f === 'humanPriority') {
        store.updateHumanPriority(row.id, row.humanPriority);
        return;
      }
      if (
        f === 'title' ||
        f === 'stakeholder' ||
        f === 'userAction' ||
        f === 'systemBehavior' ||
        f === 'verification' ||
        f === 'outcome'
      ) {
        store.updateSpecFields(
          row.id,
          { [f]: event.newValue },
          f === 'title' || f === 'stakeholder' || f === 'userAction' || f === 'systemBehavior',
        );
      }
    },
    [store],
  );

  const onSelectionChanged = useCallback((event: SelectionChangedEvent<GridRowData>) => {
    const rows = event.api.getSelectedRows();
    setSelectedRowIds(rows.map((r) => r.id));
  }, []);

  const copyAsTsv = () => {
    const targetRows =
      selectedRowIds.length > 0 ? rowData.filter((r) => selectedRowIds.includes(r.id)) : rowData;
    const header = [
      '仕様ID',
      '上位要望',
      '手順・仕様名',
      '利用者操作',
      'システム応答',
      '検証状態',
      '成果状態',
    ].join('\t');
    const body = targetRows
      .map((r) =>
        [r.id, r.needId, r.title, r.userAction, r.systemBehavior, r.verification, r.outcome].join('\t'),
      )
      .join('\n');
    const tsv = `${header}\n${body}`;
    try {
      navigator.clipboard.writeText(tsv);
      message.success(`${targetRows.length}行をExcel互換TSVとしてクリップボードへコピーしました`);
    } catch {
      const ta = document.createElement('textarea');
      ta.value = tsv;
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      document.body.removeChild(ta);
      message.success(`${targetRows.length}行をTSVコピーしました`);
    }
  };

  const extraColOptions: { label: string; value: ExtraColumnKey }[] = [
    { label: '関連ゴール名称 (Goal)', value: 'goalTitle' },
    { label: '要望の課題・痛み (Need)', value: 'needPain' },
    { label: '要望の成功基準 (Need)', value: 'needWin' },
    { label: '機能要件 (FR/NFR)', value: 'basisRef' },
    { label: '設計・実装モジュール', value: 'designModule' },
    { label: '成立経緯 (Q55)', value: 'provenance' },
    { label: '7スロット情報充足度 (Q173)', value: 'completeness' },
    { label: '関連意思決定 Q番号', value: 'decisions' },
    { label: '人の優先度決定 (Q297)', value: 'humanPriority' },
  ];

  return (
    <div className="demi-aggrid-root" aria-label="AG Grid 仕様・トレーサビリティ一覧表">
      <div className="demi-aggrid-ActionBar">
        <Space wrap size={8}>
          <span
            className="range-label"
            role="status"
            title="Shift＋矢印またはドラッグで範囲を選択。仕様名・対象利用者・操作・応答は表計算から貼り付け可能です。"
          >
            {range.label || 'Shift＋矢印で選択'}
          </span>
          <Tag color="geekblue">AG Grid Community v37 ({rowData.length}行)</Tag>

          <Popover
            trigger="click"
            placement="bottomLeft"
            title="他対象の関連情報を列として追加・解除 (Q260)"
            content={
              <Checkbox.Group
                style={{ display: 'flex', flexDirection: 'column', gap: 6 }}
                options={extraColOptions}
                value={extraCols}
                onChange={(vals) => setExtraCols(vals as ExtraColumnKey[])}
              />
            }
          >
            <Button size="small" icon={<SettingOutlined />}>
              関連列の追加・構成 ({extraCols.length})
            </Button>
          </Popover>

          {extraCols.includes('decisions') && (
            <Segmented
              size="small"
              value={oneToManyMode}
              onChange={(v) => {
                setOneToManyMode(v as 'count' | 'inline_list');
                requestAnimationFrame(() =>
                  gridRef.current?.api?.ensureColumnVisible(
                    v === 'count' ? 'decisionsCountText' : 'decisionsInlineText',
                    'middle',
                  ),
                );
              }}
              options={[
                { label: '関連判断の番号', value: 'inline_list' },
                { label: '関連判断の件数', value: 'count' },
              ]}
            />
          )}

          <Button size="small" icon={<ImportOutlined />} onClick={() => setTsvModalOpen(true)}>
            Excel / TSV 一括貼付・行追加
          </Button>

          <Button size="small" icon={<CopyOutlined />} onClick={copyAsTsv}>
            {selectedRowIds.length > 0 ? `選択 ${selectedRowIds.length}行をTSV出力` : '表示行をTSV出力'}
          </Button>
        </Space>

        {selectedRowIds.length > 0 && (
          <Space wrap size={6} className="demi-bulk-bar">
            <strong>選択中 {selectedRowIds.length}件を一括変更:</strong>
            <LabeledSelect
              ariaLabel="項目を選択"
              size="small"
              placeholder="検証状態"
              style={{ width: 128 }}
              value={bulkVer}
              onChange={(v) => setBulkVer(v)}
              options={Object.entries(VERIFICATION_LABELS).map(([k, m]) => ({
                value: k,
                label: `${m.symbol} ${m.label}`,
              }))}
            />
            <LabeledSelect
              ariaLabel="項目を選択"
              size="small"
              placeholder="利用者成果"
              style={{ width: 128 }}
              value={bulkOut}
              onChange={(v) => setBulkOut(v)}
              options={Object.entries(OUTCOME_LABELS).map(([k, m]) => ({
                value: k,
                label: `${m.symbol} ${m.label}`,
              }))}
            />
            <LabeledSelect
              ariaLabel="項目を選択"
              size="small"
              placeholder="人の優先決定"
              style={{ width: 128 }}
              value={bulkPrio}
              onChange={(v) => setBulkPrio(v)}
              options={['最優先着手', '次期対応', '保留・様子見', '未決定'].map((x) => ({
                value: x,
                label: x,
              }))}
            />
            <Button
              size="small"
              type="primary"
              onClick={() => {
                store.bulkUpdateSpecs(selectedRowIds, {
                  verification: bulkVer,
                  outcome: bulkOut,
                  humanPriority: bulkPrio,
                });
                message.success(`${selectedRowIds.length}件を一括更新しました (Ctrl+Zで取消可能)`);
              }}
            >
              一括適用
            </Button>
          </Space>
        )}
      </div>

      <div className="demi-aggrid-canvas" {...range.events}>
        <AgGridReact<GridRowData>
          tooltipShowDelay={300}
          onSortChanged={range.reset}
          onFilterChanged={range.reset}
          onColumnMoved={range.reset}
          onRowDataUpdated={range.reset}
          ref={gridRef}
          localeText={gridJapanese}
          theme={agTheme}
          rowData={rowData}
          columnDefs={columnDefs}
          getRowId={(params) => params.data.id}
          rowSelection={{
            mode: 'multiRow',
            checkboxes: true,
            headerCheckbox: true,
            enableClickSelection: false,
          }}
          defaultColDef={{
            cellClassRules: { 'sheet-range': (p) => range.selected(p.node.rowIndex, p.column.getColId()) },
            sortable: true,
            wrapHeaderText: true,
            autoHeaderHeight: true,
            tooltipValueGetter: (p) => p.valueFormatted ?? String(p.value ?? ''),
            resizable: true,
            floatingFilter: false,
          }}
          onRowClicked={(e) => {
            if (e.data) store.selectEntity('spec', e.data.id);
          }}

          onCellValueChanged={onCellValueChanged}
          onSelectionChanged={onSelectionChanged}
          animateRows={false}
        />
      </div>

      <Modal
        open={tsvModalOpen}
        onCancel={() => setTsvModalOpen(false)}
        title="Excel / TSV 一括貼付・変更案下書き作成 (Q209 / Q211)"
        onOk={() => {
          const res = store.importTsvRows(tsvInput);
          message.success(
            `既存更新 ${res.updated}件・新規追加 ${res.created}件を下書き反映しました (Ctrl+Zで復元可能)`,
          );
          setTsvModalOpen(false);
        }}
        okText="一括取り込み実行"
        cancelText="キャンセル"
        width={680}
      >
        <p style={{ marginTop: 0, fontSize: 'var(--atlas-size)' }}>
          タブ区切り（<code>仕様ID [TAB] タイトル [TAB] 利用者操作 [TAB] システム応答</code>
          ）を貼り付けると、既存仕様は変更案下書き（再検証待ち）に更新され、未知IDは新規下書き行として追加されます。
        </p>
        <Input.TextArea
          rows={6}
          aria-label="TSV一括貼付データ"
          value={tsvInput}
          onChange={(e) => setTsvInput(e.target.value)}
        />
      </Modal>
    </div>
  );
};
