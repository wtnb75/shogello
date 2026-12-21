# 強さの測定（信頼区間と SPRT）実装計画 (S-012)

## 変更

- `client/arena.go`: `Match` の「i 局目を先後を入れ替えて対局し集計する」部分を関数に切り出す。
- `client/strength.go`（新規）: `Summary` の `Games` / `Score` / `Wilson95` / `Elo`、`SPRT` パラメータ、`MatchSPRT`。
- `cmd/shogello-arena/main.go`: `--a`、`--b`、`--elo0`、`--elo1`、`--alpha`、`--beta`、`--max-games` と表示。
- `README.md`: 使い方を追記する。

## 仕様

- 勝率は `(勝ち + 0.5 * 引き分け) / 局数`。0 局では勝率 0.5、区間 [0, 1]、Elo 差 0。全勝・全敗の Elo 差は ±Inf。
- SPRT の対数尤度比は `S * ln(p1/p0) + (N - S) * ln((1-p1)/(1-p0))`（`S` は勝ち + 0.5 * 引き分け、`p = 1/(1+10^(-elo/400))`）。上限 `ln((1-β)/α)`、下限 `ln(β/(1-α))`。
- 判定は先後の 1 組が終わるたびと、上限局数に達したときに行う。
- SPRT のフラグを 1 つでも指定すると arena は SPRT で対局する。`--games` との同時指定はエラー。指定しなければ従来どおり `--games` 局を対局する。
