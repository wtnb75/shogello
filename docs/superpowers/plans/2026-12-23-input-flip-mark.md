# S-035: 入力画面に寝返った駒の印を出す

- `tui/input.go`: `SetFlipped` を足す。`SetPosition` は印を消す。`Board()` はセルの右端の列に `*` を出す（カーソルのマスは `]`）。`#` と `=` は 4 列目のまま。
- `cmd/shogello/play.go`: 指した後と `u` の後に、その局面の `frame.flipped` を渡す。
- `cmd/shogello/challenge.go`: 開始局面、指し手、受け、戻し（`u` と王を脅さない手の取り消し）で同様に渡す。
- `cmd/shogello/review.go`: 分岐の開始、分岐の手、分岐の `u` で同様に渡す。
- 凡例は 3 画面とも `ownerLegend` を `legend` に替える。`README.md` の記述を合わせる。
- テストは `input.Board()` を見る（凡例にも `*` があるため、画面全体は見ない）。
