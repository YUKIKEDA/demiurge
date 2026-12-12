# Demiurge (デミウルゴス) — MVP 基盤

Windowsネイティブ単一バイナリ（Go + SQLite）で動作する、AI前提・単一UIの軽量ALMツール基盤です。

## 構成
- `cmd/demi/main.go`: HTTPサーバー（フロントエンド `embed` 同梱）＋ バックグラウンドGitHub Pollingワーカー
- `cmd/demi/web/index.html`: 単一UIプロトタイプ（Intake & AI Grill / 要件・仕様＆ハイブリッド実装 / トレーサビリティマトリクス / 統計・ツリーマップ）
- `cmd/demi/web/favicon.svg`: フラット幾何学アイコン（16x16視認性重視）
- `internal/db/schema.sql`: コアグラフ（DAG）・FTS5・AI Grill履歴・GitHub Polling・整合性検証スキーマ
- `internal/db/db.go`: SQLite初期化（WAL / FK有効化）、FTS5類似仕様検索、再帰CTEトレース
- `internal/github/poller.go`: Webhook不要のETag対応GitHub PR Pollingワーカー

## Windowsでのビルド＆起動手順 (PowerShell)

```powershell
cd demiurge
go mod tidy
go build -o demi.exe ./cmd/demi
.\demi.exe -addr 127.0.0.1:8080 -db demiurge.db
```

ブラウザで `http://127.0.0.1:8080` を開くとUIが表示されます。
GitHub Pollingを有効にする場合は環境変数 `GITHUB_TOKEN` を設定してください。

```powershell
$env:GITHUB_TOKEN = "ghp_xxxxxxxxxxxxxxxxxxxx"
.\demi.exe -addr 127.0.0.1:8080 -db demiurge.db -poll 120
```
