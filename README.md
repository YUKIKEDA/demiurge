# Demiurge（デミウルゴス）

雑多な要望・議事録の起票から、AIによる深掘り（Grill）・EARS仕様確定・ハイブリッド実装・3段階整合性検証までを単一バイナリ（`demi.exe`）で完結させる、チーム運用向けの軽量 ALM ツールです。

## アーキテクチャ概要

- **バックエンド**: Go + SQLite（`modernc.org/sqlite`、CGO不要、WALモード＋FTS5 `trigram`）
- **フロントエンド**: Svelte 5 + TypeScript + Vite（`oxlint` / `oxfmt` 導入済み）。ビルド成果物（`cmd/demi/web/dist/`）を `//go:embed` で単一バイナリへ同梱
- **AI基盤**: 公式 GitHub Copilot Go SDK（`github.com/github/copilot-sdk/go`）。全フェーズで `encoding/json` 構造化出力＋最大2回リトライを強制（未設定時は `MockClient` に自動フォールバック）
- **GitHub連携**: アウトバウンド通信限定の ETag Polling＋`pending` CI 再確認＋手動同期
- **整合性検証**: ① 構造（`Implements: SPEC-xxx` / `@relation(SPEC-xxx)`） → ② 振る舞い（CI Check Runs / Statuses） → ③ 意味（Copilot SDK による AC 根拠引用＋仕様未記載変更の逆方向チェック）
- **Windowsサービス常駐**: `golang.org/x/sys/windows/svc` 対応（コンソール実行・Windowsサービス実行を自動判別）

## クイックスタート

ビルド済みの `cmd/demi/web/dist/` が同梱されているため、Node.js なしでも即座に Go ビルド・起動できます。

```powershell
# 1. 設定テンプレートをコピー（任意。未作成でもデフォルト値＋Mock AIで起動可能）
copy demi.yaml.example demi.yaml

# 2. ビルド＆起動
go build -o demi.exe ./cmd/demi
.\demi.exe -config demi.yaml
```

ブラウザで `http://127.0.0.1:8080` を開き、サイドバーの「サンプルデータ投入」を押すと全4タブ（AI Grill / 要件・仕様＆SVG DAG＆実装ランナー / トレーサビリティ＆検証ドロワー / コンポーネント別ツリーマップ）をすぐ確認できます。

### PowerShell 一括ビルド＆Windowsサービス登録

```powershell
# フロントエンド(oxfmt/oxlint/Vite) + Goテスト + demi.exe ビルド
powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1

# フロントエンドをスキップして Go のみビルド
powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1 -SkipFrontend

# Windows サービスとして登録・起動（管理者権限の PowerShell で実行）
powershell -ExecutionPolicy Bypass -File .\scripts\build-and-install.ps1 -InstallService -ConfigPath C:\demiurge\demi.yaml
```

## 設定（`demi.yaml` / `.env` / 環境変数）

優先順位は **CLIフラグ ＞ 環境変数（`.env` 含む） ＞ `demi.yaml` ＞ デフォルト** です。

| 環境変数 | 用途 |
|---|---|
| `GITHUB_TOKEN` | GitHub Polling・PR差分・CI取得・Issue/PR作成用トークン |
| `COPILOT_SDK=1` | 公式 GitHub Copilot Go SDK を有効化 |
| `COPILOT_MODEL` | 使用モデル（デフォルト: `gpt-5`） |
| `COPILOT_CLI_PATH` / `COPILOT_CLI_URL` | Copilot CLI バイナリパスまたは既存サーバーURL |
| `DEMI_TEST_CMD` | ローカルWorktree実装後に自動実行するテストコマンド |

## フロントエンド開発（Node.js 22+）

```bash
cd frontend
npm install
npm run dev        # Vite開発サーバー (/api は 127.0.0.1:8080 へプロキシ)
npm run fmt        # oxfmt フォーマット
npm run lint       # oxlint 静的解析
npm run check      # TypeScript 型チェック
npm run build      # cmd/demi/web/dist/ へ静的ビルド
```
