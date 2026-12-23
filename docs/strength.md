# AI の強さ比較

`random`、`greedy`、`alphabeta`、`mcts` の強さと、設定を変えたときの効果、勝ち方・負け方をまとめる。表は `task strength` が書き換える（`strength:begin` と `strength:end` の目印の間）。目印の外の文章は手で書く。

## 遊ぶときの目安

未測定。

## 比較

### 既定の設定どうしの総当たり

<!-- strength:begin default -->
<!-- strength:end default -->

### 1 手の時間をそろえた `alphabeta` と `mcts`

<!-- strength:begin timed -->
<!-- strength:end timed -->

## パラメータの効果

1 つの設定だけを変えた AI（A）と、既定値の同じ AI を対局させた。勝率は A から見た値。指定の書き方は [README](../README.md) の `shogello-arena` を参照。

<!-- strength:begin param -->
<!-- strength:end param -->

## 勝ち方・負け方

既定の総当たりの対局を、AI ごとにまとめた。

<!-- strength:begin style -->
<!-- strength:end style -->

## 改良の手がかり

未測定。

## 測定条件と再現方法

<!-- strength:begin conditions -->
<!-- strength:end conditions -->

```
task strength                        # 全部を測り直す（数時間）
task strength -- alphabeta           # alphabeta の出る対局だけを測り、前回の記録と並べて表示する
task strength -- -save alphabeta     # その結果で記録と表を更新する（勝ち方・負け方の表は変えない）
task strength -- -games 100 mcts     # 局数を減らす。フラグは AI 名の前に書く
```

- 再測定は手で実行する。CI や `task test` では対局を回さない。
- 記録は `docs/strength/record.json`。前回と局数、乱数の種、CPU、並列数が違うときは `differs:` と表示する。
- 棋譜は `strength-out/<実行開始の日時>/` に残る（git の管理外）。`shogello replay` で見返せて、`shogello-arena --analyze` で集計できる。
- 時間の関わる対局は CPU の負荷で結果が変わる。ほかの重い処理が無い状態で回す。時間をそろえた対局は、並行して回すと 1 手が遅くなるので、1 つずつ回す（`-timed-parallel`、既定 1）。

## この測り方の限界

- 200 局どうしの比較では、勝率の差が 10% 未満なら誤差と区別できない。
- 比較の相手も同じコードを使う。ルールの処理など、全部の AI が使う部分を変えると相手の強さも変わるので、前回との差は改良した AI だけの効果ではない。
- 改良が設定の違いで表せるときは、`shogello-arena --a <新しい指定> --b <今の指定> --openings <序盤集>` で新旧を直接対局させる方が確かめやすい。
- AI の乱数の種は固定しているので、時間制限の無い対局は、コードが同じなら同じ結果になる。
