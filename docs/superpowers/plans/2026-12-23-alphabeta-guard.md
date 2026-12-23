# alphabeta の王の守りの評価 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** `alphabeta` の評価に、王の隣の味方の駒の数の差を加え、直接対局で効果を測る。

**Architecture:** `client.EvalWeights` に `Guard` を加え、`evaluate` で (手番側の数 - 相手の数) に掛ける。重み 0 は項を飛ばす。

**Spec:** `docs/backlog/S-040.md`

## Global Constraints

- 王の隣の 8 マスの味方の駒を数える。寝返りの筋は数えない。
- 重みの候補は 20、50、100。序盤 100 個 (`--seed 1`) で `alphabeta:guard=<候補>` 対 `alphabeta:guard=0` の 200 局。
- 一番良い候補を `--seed 2` の序盤で確かめ、score が 57% 以上なら既定にする。未満なら既定は 0。

## Review Focus

- 端や隅の王: 盤の外や隣の段に回り込んで数えない。
- 相手の駒: 王の隣にいても数えない。
- 裏返しの石: 持ち主が同じなら味方の駒として数える。
- `guard=-1` や整数でない値: エラーにする。

## Tasks

### Task 1: 評価の項

- Modify: `client/alphabeta.go` (`EvalWeights.Guard`, `evaluate`, `kingGuards(s *engine.State, c engine.Color) int`)
- Test: `client/alphabeta_test.go` (`TestEvaluateKingGuards`)

### Task 2: 指定のキー

- Modify: `strength/spec.go` (`guard`), `cmd/shogello-arena/main.go` (help), `README.md`
- Test: `strength/spec_test.go`

### Task 3: 測定と既定値

- `shogello-arena` で 3 候補と確認の対局を行い、上の規則で `DefaultEvalWeights.Guard` を決める。
