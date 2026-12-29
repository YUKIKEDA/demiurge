# Demiurge v3.9 フロントエンド試作

[今回の変更・検証範囲・起動方法](REVISION-39.md) を参照してください。以下は添付版の技術資料です。

## 採用ライブラリ・技術スタック

- **React 19.3 + TypeScript Strict + Vite 8 (`vite-plugin-singlefile`)**
- **Ant Design 6.7 (`antd` + `@ant-design/icons`)**: 日本語ロケール (`jaJP`)、高密度 `compactAlgorithm` + 明暗テーマ、メニューバー (`Dropdown`)、現在地 (`Breadcrumb`)、複数ドキュメントタブ (`Tabs`)、上下左右ドック・画面2分割 (`Splitter`)、階層ツリー (`Tree`)。
- **AG Grid Community 37 (`ag-grid-react` + `ag-grid-community`)**: 仮想スクロール（65件〜520件規模試験）、フローティングフィルタ、動的関連列追加 (`Q260`)、1対多切替 (`Q262`)、セル直接編集による下書き生成 (`Q209/Q211`)、複数行一括更新、TSV相互貼付・出力。
- **React Flow 13 (`@xyflow/react`) + Dagre 3 (`@dagrejs/dagre`)**: 自動階層配置（`LR`/`TB`）＋手動ドラッグ座標保持 (`Q214-C`)、`MiniMap` / `Controls`、ズーム連動3段階LODカスタムノード (`Q259`)、未整理仮説ノード追加と `Q166` 非スコープ衝突警告 (`Q265/Q338`)。
- **品質検証**: `Vitest`（ドメイン不変条件単体テスト）＋ `Playwright` & `@axe-core/playwright`（E2E操作・明暗WCAG 2.1 AA自動検査・モバイル `390x844` 横溢れ検査）。

## ローカル起動・検証手順

### 1. ZIP同梱のビルド済みアプリを起動（Gitから取得した場合は先に下記のビルドを実施）
```bash
python3 serve.py 8765
# ブラウザで http://127.0.0.1:8765 を開く
```

### 2. ソースからの開発・ビルド・全テスト実行（Node.js 22+）
```bash
npm ci
npm run build      # tsc --noEmit && vite build (0 errors, 0 warnings)
npm run test:unit  # Vitest ドメイン不変条件テスト
CHROMIUM_PATH=/usr/bin/chromium npm run test:e2e   # Playwright + axe-core WCAG 2.1 AA E2Eテスト
```

## スタンドアロン動作範囲と実サーバー未接続事項の明示

- 正本データ（6ゴール・28要望・65仕様・8ジャーニー・6反例証跡・全378意思決定と223件の原文AA図）を内蔵し、ブラウザ単体で完結動作します。
- Go / SQLite バックエンドやローカル Git / CI 実体へのプライベート通信は行いません。JSON / TSV インポート・エクスポート、および任意の公開 HTTPS LLM API キー（メモリ内のみ保持）による対話接続に対応しています。
