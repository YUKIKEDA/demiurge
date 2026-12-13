---
key: STORY-004
item_type: story
title: 閉域環境でもGitHub PRと3段階整合性検証を追跡し、連携設定から乖離監査まで迷わず完遂する
component: verify
priority: 1
status: approved
---

## ペルソナ
QA / Quality Assurance Engineer

## ユーザーストーリー
QA / Quality Assurance Engineer として、Webhook不要のアウトバウンド同期によりGitHub PRとCI状態・コード紐づけ・AI照合の3段階整合性検証を継続追跡し、未設定時も明確な理由と設定導線から迷わず連携を開始できるようにしたい。

## 利用フロー
1. サイドバーの `GitHub 連携を設定` から現在の接続状態・未設定理由を確認し、トークン設定手順と監視リポジトリ登録を行う。
2. `関連マトリクス` でキーワード・要件・総合判定・テスト/CI・PR有無の多条件フィルタを使い、要確認や不整合の仕様を即座に抽出する。
3. 対象行をクリックして詳細ドロワーで構造・振る舞い・意味の3段階検証結果を監査する。
