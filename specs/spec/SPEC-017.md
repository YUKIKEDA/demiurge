---
key: SPEC-017
item_type: spec
title: 全5タブの100dvh固定App Shell統一と全解像度での二重スクロール・横見切れゼロ保証
component: ui
priority: 1
status: approved
links:
  - target: REQ-006
    type: derives_from
---

## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** アプリケーションシェル (`App.svelte`) および全5タブ画面
- **事後条件:** デスクトップ幅（`> 860px`）では `<main>` の高さを `100dvh` に固定して外側スクロール（`scrollHeight <= clientHeight`）および横オーバーフロー（`scrollWidth <= clientWidth`）をゼロに保ち、860px以下の狭幅画面では自然な縦スクロールへ自動切替する

### AC-2 (Ubiquitous)
- **対象:** 仕様一覧画面 (`SpecsRunnerTab`) および関連マトリクス画面 (`TraceMatrixTab`)
- **事後条件:** 仕様一覧は左リスト・右詳細の独立内部スクロール2ペインと折りたたみ式「実装ジョブ履歴」バーで二重スクロールを排除し、関連マトリクスは全要素に `min-width: 0` と折り返し対応フィルタバーを適用して 1024px〜1920px の全幅で右端見切れを発生させない

### AC-3 (Ubiquitous)
- **対象:** 品質保証グラフ上部バー (`AssuranceGraph`)
- **事後条件:** 常設の操作説明文を排し、コンパクトな状態凡例（検証済・静的OK・警告・失敗）と操作ショートカットを格納した `?` ヘルプツールチップのみを表示する
