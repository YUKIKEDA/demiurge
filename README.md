# Demiurge（デミウルゴス）

> **[Phase 1 操作プロトタイプ](prototype/README.md)** は `prototype/` で `npm ci` → `npm run dev`。AI・実装・検証は模擬動作で、旧版のDBや外部サービスは使いません。

> **次期版の設計と引き継ぎ** は [Phase 0](docs/phase-0/README.md) にまとめています。[製品定義案とQ1〜165の逆引き](docs/product/definition.md)、[更新方法](docs/product/README.md)、[最初の自己利用課題](docs/phase-0/change-001.md) を参照してください。以下は現行プロトタイプの説明です。

プロダクト方針・ユーザーストーリー・要件・仕様・実装証跡・テスト保証の **ハイブリッド 6 層品質保証モデル** を軸に、要件起票から EARS 仕様確定、実装連携、3 段階整合性検証、GitHub タスク・リリース管理までを単一バイナリ（`demi` / `demi.exe`）で完結させるチーム運用向け品質保証・ALM プラットフォームです。

## アーキテクチャ概要

- **バックエンド**: Go + SQLite（`modernc.org/sqlite`、CGO 不要、WAL モード＋FTS5 `trigram` 日本語・記号込み全文検索）
- **フロントエンド**: Svelte 5 + TypeScript + Vite（`oxlint` / `oxfmt` / `svelte-check` / `Vitest` / `Playwright`）。ビルド成果物（`cmd/demi/web/dist/`）を `//go:embed` で単一バイナリへ同梱
- **2 層 AI 認証基盤（SPEC-018）**:
  - **個人層**: ブラウザセッション単位の GitHub Copilot 個人セッション（Fine-grained PAT またはローカル Copilot CLI ログイン）
  - **チーム共通層**: サーバー側で管理するチーム共通 AI プロバイダ（公式 GitHub Copilot Go SDK / OpenAI 互換 API 等）へ自動フォールバック（未設定時はオフライン動作確認用の `MockClient`）
  - どの画面からでも文脈を引き継いで相談できる常駐 **AI アシスタント** パネルを搭載
- **GitHub 連携＆オフラインモック（SPEC-016 / SPEC-021 / SPEC-022）**:
  - アウトバウンド通信限定の ETag Polling・`pending` CI 再検証・手動同期
  - GitHub Issues / Projects v2（カンバンボード）・Milestones リリース計画・品質準備率・Draft Release 生成に対応
  - トークンなしで全連携フローを検証できる **GitHub モックモード**（`-github-mock` または管理者ログイン後の UI 1 クリック切替）を搭載
- **3 段階整合性検証（SPEC-006 / SPEC-010）**:
  1. **① 構造検証**: 厳格 EARS 受け入れ条件リンター＋コード内 `@relation(SPEC-xxx)` 実装証跡抽出
  2. **② テスト検証**: ローカル `go test -json` 実測保証および GitHub CI Check Runs / Statuses
  3. **③ AI 照合**: PR 差分と受け入れ条件の根拠引用チェック＋仕様未記載変更の逆方向チェック
- **商用運用・管理者 RBAC（SPEC-019）**: 構造化ロギング・監査ログ・管理者認証（`DEMI_ADMIN_TOKEN` / 起動時ブートストラップトークン / 社内 Trusted Proxy SSO）に対応
- **Windows サービス常駐**: `golang.org/x/sys/windows/svc` 対応（コンソール実行・Windows サービス実行を自動判別）

## 画面構成（6 タブ・ユビキタス言語統一）

すべての画面ラベル・用語は `specs/glossary.md` と `frontend/src/lib/glossary.ts`（`SPEC-011`）で単一定義されています。

| タブ名 | 主な役割 |
|---|---|
| **品質ダッシュボード** | プロダクト方針 → ユーザーストーリー → 要件 → 仕様 → 実装証跡 → テスト保証の 6 層グラフと一覧で品質保証状況を一望 |
| **仕様一覧** | ユーザーストーリー・要件・仕様・設計判断 (ADR)・タスクの階層ツリー／フラット検索、編集、EARS 構文チェック、実装実行 |
| **関連マトリクス** | 要件・仕様・機能領域・Pull Request・①構造検証・②テスト検証・③AI 照合の多条件フィルタ付き対応表と検証詳細ドロワー |
| **タスク・リリース** | GitHub Issues / Projects v2 のタスク・カンバン操作と Milestones リリース計画・品質準備率確認・Draft Release 生成 |
| **要件・仕様作成** | 要望・議事録の入力から既存仕様との重複・矛盾を確認しつつ、AI 対話ドラフト作成または手動起票を実施 |
| **カバレッジ分析** | 機能領域ごとの仕様数と整合性検証の比率をツリーマップで可視化 |

## クイックスタート

ビルド済みの `cmd/demi/web/dist/` が同梱されているため、Node.js なしでも Go ビルドだけで即座に起動できます。起動時に `./specs` ディレクトリが SQLite へ自動同期されます。

```powershell
# 1. 設定テンプレートをコピー（任意。未作成でもデフォルト値＋Mock AI で起動可能）
copy demi.yaml.example demi.yaml

# 2. ビルド＆起動
go build -o demi.exe ./cmd/demi
.\demi.exe -config demi.yaml
```

ブラウザで `http://127.0.0.1:8080` を開くと、**品質ダッシュボード** を先頭に全 6 タブを利用できます。

### オフライン評価（GitHub モックモード）

GitHub トークンを用意せずに Issues・Projects v2 カンバン・Milestones・Draft Release・PR/AI 照合マトリクスを一通り評価したい場合は、`-github-mock`（または環境変数 `DEMI_GITHUB_MOCK=true`）を付けて起動するか、**タスク・リリース** タブの「GitHub モックモードで試す」ボタン（管理者ログイン後）から 1 クリックで切り替えられます。

```powershell
.\demi.exe -github-mock
```

### 管理者ログイン（RBAC）

チーム共通 AI 設定や監視リポジトリ登録などの管理操作は管理者セッションで保護されています。

- **ローカル即時起動**: `DEMI_ADMIN_TOKEN` とプロキシ SSO が未設定かつループバック待受（`127.0.0.1`）の場合、起動時にワンタイムのブートストラップ管理者トークンが標準エラー出力へ表示されます。サイドバー下部の設定モーダルからログインして利用できます。
- **固定トークン運用**: 環境変数 `DEMI_ADMIN_TOKEN` を設定して運用します。
- **社内 SSO（Trusted Proxy）**: `DEMI_AUTH_PROXY_ENABLED=true` と `DEMI_AUTH_PROXY_TRUSTED_CIDRS`・`DEMI_ADMIN_USERS` / `DEMI_ADMIN_GROUPS` を設定すると、リバースプロキシが付与する認証ヘッダーと連動します。

### PowerShell 一括ビルド＆Windows サービス登録

```powershell
# フロントエンド (oxfmt/oxlint/Vite) + Go テスト + demi.exe ビルド
powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1

# フロントエンドをスキップして Go のみビルド
powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1 -SkipFrontend

# Windows サービスとして登録・起動（管理者権限の PowerShell で実行）
powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1 -InstallService -ConfigPath C:\demiurge\demi.yaml
```

## 設定（`demi.yaml` / `.env` / 環境変数）

優先順位は **CLI フラグ ＞ 環境変数（`.env` 含む） ＞ `demi.yaml` ＞ デフォルト** です。

| 環境変数 | 用途 |
|---|---|
| `DEMI_ADDR` / `DEMI_DB` / `DEMI_SPECS_DIR` / `DEMI_REPO_ROOT` | 待受アドレス・SQLite DB パス・仕様ディレクトリ・対象リポジトリルート |
| `DEMI_ADMIN_TOKEN` | 管理者 RBAC 用固定トークン |
| `DEMI_AUTH_PROXY_ENABLED` / `DEMI_AUTH_PROXY_TRUSTED_CIDRS` | Trusted Proxy SSO 連携の有効化と信頼済みプロキシ CIDR |
| `DEMI_AUTH_PROXY_USER_HEADER` / `DEMI_AUTH_PROXY_GROUPS_HEADER` | プロキシ SSO ユーザー名・グループヘッダー名 |
| `DEMI_ADMIN_USERS` / `DEMI_ADMIN_GROUPS` | SSO 経由で管理者権限を付与するユーザー・グループ一覧 |
| `DEMI_GITHUB_MOCK` | `true` / `1` でインメモリ GitHub モックモードを有効化（`-github-mock` と同等） |
| `GITHUB_TOKEN` | GitHub Polling・PR 差分・CI 取得・Issues / Projects / Milestones / Releases 操作用トークン |
| `COPILOT_SDK=1` / `COPILOT_MODEL` | 公式 GitHub Copilot Go SDK の有効化と使用モデル |
| `COPILOT_CLI_PATH` / `COPILOT_CLI_URL` | Copilot CLI バイナリパスまたは既存サーバー URL |
| `COPILOT_API_URL` / `COPILOT_API_KEY` | OpenAI 互換 API フォールバック設定 |
| `DEMI_TEST_CMD` / `DEMI_AGENT_CMD` | ローカル自動実装・テスト実行コマンド |
| `DEMI_LOG_LEVEL` / `DEMI_LOG_FORMAT` | 構造化ログのレベル・出力形式（`json` / `text`） |

## 開発・CI 検証コマンド

### バックエンド（Go）

```bash
go vet ./...
go test -race -count=1 ./...
golangci-lint run ./...
go build -o demi ./cmd/demi

# 構造検証・厳格 EARS・@relation 自己検証（全 22 仕様）
./demi -bootstrap ./specs -db /tmp/demi-selfcheck.db -repo-root . -self-check
```

### フロントエンド（Node.js 22+）

```bash
cd frontend
npm install
npm run dev        # Vite 開発サーバー (/api は 127.0.0.1:8080 へプロキシ)
npm run fmt        # oxfmt フォーマット
npm run fmt:check  # oxfmt フォーマット検証
npm run lint       # oxlint 静的解析
npm run check      # svelte-check / TypeScript 型チェック
npm test           # Vitest 単体・契約テスト
npm run build      # cmd/demi/web/dist/ へ静的ビルド
npm run test:e2e   # Playwright E2E テスト
```
