# 時間切れ負け・反則負けの表示と棋譜の理由の行（S-025）

## 変更

- `kifu/kifu.go`: 理由つきで書く `WriteEnded(h, moves, res, reason)` を足す。`Write` は理由なしの形。時間切れ・反則・切断だけ、`まで…` の行の後に `# 理由：…` を書く。
- `client/arena.go`: `Summary` に AI ごとの時間切れ負けと反則負けの数を持たせ、`playMatchGame` で数える（通常の対局、序盤集、SPRT が通る）。
- `cmd/shogello-arena/main.go`: 0 件でない種類だけを表示する。棋譜に理由を渡す。
- `server/store.go`: `rec.Reason` を棋譜に渡す。
- `docs/kifu.md`、`README.md`: 理由の行と表示。

## 範囲外

`shogello-replay` での理由の表示、`kifu.Parse` が理由を返すこと。
