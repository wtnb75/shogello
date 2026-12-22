# `shogello tsume` の挑戦モード（S-031）

## 変更するファイル

| ファイル | 内容 |
|---|---|
| `engine/position.go` | `State.WithMoveLimit`（手数上限だけを変えた複製）。`cmd/shogello-tsume` の同じ処理を移す |
| `cmd/shogello-tsume/tsume.go` | `WithMoveLimit` を使う |
| `cmd/shogello/reply.go` | 受けの手の選択（`chooseReply`） |
| `cmd/shogello/challenge.go` | 挑戦の状態、キー操作、画面 |
| `cmd/shogello/tsume.go` | 問題の開始局面と解の手を保持し、`c` で挑戦に入る |
| `cmd/shogello/main.go`、`README.md` | 説明 |

## 決めること

- 挑戦の局面の手数上限は `min(元の上限, 開始の手数 + plies + 1)`。項目の「今の手数 + 残りの手数」だと、最後の手で合法手を無くして勝つ手が、手数上限の判定（`judge` で手なし負けより先）になってしまうため。`shogello-tsume` の `solve` と同じ。
- 攻め手の後の判定順: 終局（手数上限以外の攻め方の勝ちは「正解」、他は「不正解」）→ 王を脅さない（「詰めになっていません」、手は取り消す）→ 受けの探索。
- 受け: 詰みの無い受けがあれば指して「不正解」（即勝ちの手、次に王を取られない手を優先）。無くて打ち切りがあれば「分からない」。全部詰むなら、最短の詰みが最も長い受けを指す（同点は解の手を優先）。
- 1 回の探索の節点数の上限は 100000。探索は `tea.Cmd` で裏で動かし、世代番号の違う結果は捨て、不要になった探索は `context` で止める。
- キー: `c` 挑戦、`u` 1 手戻す、`h` 解を 1 手見る、`v` 閲覧に戻る、`q` 終了。

## 手順

1. テスト（`cmd/shogello/challenge_test.go`、`engine/position_test.go`）を書いて失敗を確かめる
2. 実装する
3. README を直す
