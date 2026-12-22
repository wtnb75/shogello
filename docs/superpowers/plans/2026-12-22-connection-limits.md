# 接続のタイムアウトと同時接続数の上限（S-003）

## 変更

1. `proto`: `error` の `code` に `hello_timeout` と `idle_timeout` を足す。
2. `server.Config`: `HelloTimeout`（10s）、`MaxConns`（100）、`IdleTimeout`（1h）。0 以下は既定値。
3. 接続数は `websocket.Accept` の前に数え、上限なら HTTP 503 で拒否する（WebSocket は確立しないので `error` は送らない）。
4. 接続ごとに `Server.mu` で守るタイマーを 1 つ持つ。
   - `hello` 前: 接続からの固定の期限。
   - 対局していない: メッセージを受けるたびに延長。
   - 待ち行列: `queue` からの固定の期限。期限が来たら行列から外す。
   - 対局中: 止める。終局で掛け直す。
5. 切断は、`error` を書き込みループが送ってから閉じる。close handshake が 5s で終わらなければ TCP 接続を落とす（相手がフレームの途中で止まっても枠を解放する）。
6. `cmd/shogello-server`: フラグを 3 つ足す。upgrade を送らない TCP 接続（届かないリクエストボディを含む）のために `ReadTimeout` も設定する。
7. README と設計書のプロトコルの説明を更新する。

## テスト（`server/limit_test.go`）

`hello` の期限、接続数の上限と空き、待ち行列と無言の切断、対局中は切れないこと、終局後の掛け直し、close に応答せず止まった接続の枠の解放。
