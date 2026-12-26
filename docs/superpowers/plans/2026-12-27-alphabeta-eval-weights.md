# alphabeta の評価の重みの調整 Implementation Plan

**Goal:** S-043。評価の重みの候補を対局で比べ、確認に通った設定があれば `client.DefaultEvalWeights` にする。

相手は、着手時の既定（`stone=50`、`mobility=2`、`kind=25`、`edge=10`、`kingedge=30`）の `alphabeta`。

## 候補（対局の前に固定）

この順に打つ。

`mobility=3`、`mobility=4`、`mobility=6`、`stone=25`、`kind=12`、`kind=50`、`edge=5`、`edge=20`、`kingedge=15`、`kingedge=60`

`kind` の半分は 12.5 なので、切り捨てて 12 にする。`stone=25` の score が 50% を超え、かつ最良の `mobility` も 50% を超えたら、`stone=25,mobility=<最良>` を最後に足す。

## 判定

- 直列で、`--move-timeout 100ms`。時間切れ負けがあった組は、序盤集ごと打ち直す。
- 選定は `--seed 1` の序盤 100 個（200 局）。score が一番高い 1 設定だけを確認する（同点なら上の順で先のもの）。50% を超える設定が無ければ確認を省き、既定は変えない。
- 確認は `--seed 11`、`21` の序盤（各 100 個、計 400 局）。400 局の勝敗分を合わせた Wilson の 95% CI の下限が 50% を超えれば既定にする。
- 結果を見て候補を足さない。

## Task

- [ ] 測定（`shogello-arena` を 1 回だけビルドし、全対局でそのバイナリを使う。測定中は重い処理を走らせない）
- [ ] 既定を変える場合: `client/evalterms_test.go` の `TestDefaultEvalWeights` を先に直して失敗を確認し、`client/alphabeta.go`、`README.md`、`tools/strength/plan.go`、`docs/strength.md` を直す
- [ ] `task test` と `task lint`
