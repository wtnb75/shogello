# アルファベータ探索の AI（S-010）実装計画

方針は `docs/backlog/S-010.md` の「決定」と「Acceptance」に従う。静止探索と置換表は入れない。

1. `engine`: `State.Mobility(c)`（c の盤上の駒の移動先の数。打ち手は数えない）を足す。評価値の「動ける手の数」を、手番でない側も含めて安く数えるため。
2. `client/alphabeta.go`: `AlphaBetaAgent`。
   - 反復深化の negamax アルファベータ。重みは `EvalWeights` のフィールド。
   - 王を取る・寝返らせる手がある局面は即勝ち（葉を含む）。終局は `Result` で採点し、勝ちは早く、負けは遅くなる手を選ぶ。
   - 手の並べ替え: 前の深さの最善手、駒を取る手、駒数差の増える（反転の多い）手の順。
   - 深さの上限: `MaxDepth` があればそれ。無ければ、`ctx` に期限があれば手数上限まで、期限が無ければ既定値（測って決める）。
3. `cmd/shogello-arena`: `alphabeta` を足す。
4. `README.md` に書く。
