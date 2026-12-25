# alphabeta の静止探索 Implementation Plan

**Goal:** `alphabeta` の深さの終わりで、一部の手を最大 4 手先まで読み足す（S-060）。

**Spec:** `docs/superpowers/specs/2026-12-26-alphabeta-quiescence-design.md`

実行は、この会話で順に行う。

## Task 1: 探索（`client/alphabeta.go`、`client/alphabeta_test.go`）

- [ ] 失敗するテストを書く: 取り返される手を避ける（`TestAlphaBetaQuiescenceAvoidsTheRecapture`）、脅された手番は静的評価で打ち切らない（`TestAlphaBetaQuiescenceDoesNotStandPatInCheck`）、枝刈りなしの参照実装と値が一致する（`TestAlphaBetaQuiescenceMatchesPlain`）
- [ ] `SearchFeatures.Quiescence`（既定 false）を足す。`negamax` の `depth <= 0` で読み足し、再帰は `negamax(depth-1)`（`-quiescencePlies` で静的評価）

## Task 2: 指定のキー（`strength/spec.go`、`cmd/shogello-arena/main.go`）

- [ ] `alphabeta:qs=0|1` のテストを `strength/spec_test.go` に足してから実装する

## Task 3: 測定と文書

- [ ] `alphabeta:qs=1` 対 `alphabeta:qs=0`、`--move-timeout 100ms`、序盤 100 個の 200 局（直列）。score の 95% CI の下限が 50% 超なら `DefaultSearchFeatures` で有効にする
- [ ] 時間制限なしの 1 手の時間（有効と無効）
- [ ] `README.md`（必要なら `docs/strength.md`）を合わせる
