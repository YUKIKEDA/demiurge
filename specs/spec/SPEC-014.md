---
key: SPEC-014
item_type: spec
title: ハイブリッド6層品質保証モデル（User Story層）の導入と6層グラフ・Storyインスペクタ
component: assurance
priority: 1
status: approved
links:
  - target: REQ-005
    type: derives_from
---

## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** SQLiteスキーマおよびアイテム管理API・Bootstrap・Export・仕様一覧UI
- **事後条件:** `story`（ユーザーストーリー）種別および `STORY-xxx` 連番採番を正式サポートし、`specs/story/*.md` の双方向同期と画面上の種別フィルタ・新規作成を可能にする

### AC-2 (Ubiquitous)
- **対象:** 品質保証レポートAPI (`GET /api/assurance`)
- **事後条件:** `stories`・`direct_requirements`・`summary.total_stories` を返却し、`STORY-xxx` へ `derives_from` 接続された機能要件をストーリー配下へ集約しつつ、非機能・運用制約の要件は Product Goal からの直接接続として分離保持する

### AC-3 (Event-driven)
- **事前条件:** ユーザーが品質保証グラフ (`AssuranceGraph`) 上で6層（`Product Goal → User Story → Requirements → Specifications → Realization → Verification`）のいずれかのノード（特に `STORY-xxx`）を選択したとき
- **対象:** 品質保証グラフおよびインスペクタ (`AssuranceGraph`)
- **事後条件:** 選択ノードから6層全体の依存系譜（Story経由およびProduct Goal直結の非機能要件を含む）をハイライトし、Story選択時は本文・紐づく要件一覧・仕様一覧への遷移導線を右インスペクタに表示する
