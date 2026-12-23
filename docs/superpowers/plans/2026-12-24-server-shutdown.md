# サーバの停止 (S-045)

## 目的

停止を指示した後は新しい対局を始めず、進行中の対局を打ち切らずに終える。2 回目の信号ですぐに終了する。

## 変更

- `server/server.go`
  - `Server.Stop()` を足す。停止中の印を付け、待ち行列の接続と対局を終えた接続を閉じる。`Wait` は閉じ終わりも待つ。
  - 停止中の `queue` は対局を始めず、接続を閉じる。
  - 停止で閉じる接続は、先に積んだメッセージを書いてから close status `going away` で閉じる。
- `server/game.go`
  - `finish` は `end` を積むことと状態の更新を同じロックの中で行う。停止中ならそのまま接続を閉じる。
- `cmd/shogello-server/main.go`
  - 1 回目の信号で `Stop` と `http.Server.Shutdown`、2 回目の信号で `os.Exit(1)`。
- テスト: `server/shutdown_test.go`、`cmd/shogello-server/main_test.go`
- `README.md` に停止時の動作を書く。

`Stop` を呼ばない場合の `Wait` の意味は変えない。`Stop` は `Wait` より先に呼ぶ。
