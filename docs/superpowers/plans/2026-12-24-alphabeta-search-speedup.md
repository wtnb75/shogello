# alphabeta の探索の効率化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `alphabeta` を、同じ持ち時間でより深く読めるようにする。

**Architecture:** `client/alphabeta.go` の反復深化 negamax に、並べ替えと枝刈りの改善を 5 段階で足す。`engine` には局面を変えない読み取りの関数（`FlipCount`、`Hash`）だけを足す。段階 2 以降は `SearchFeatures` で切り替え、有りと無しを同じプログラムの中で対局させる。

**Tech Stack:** Go（標準ライブラリのみ）、go-task、golangci-lint

**Spec:** `docs/superpowers/specs/2026-12-24-alphabeta-search-speedup-design.md`

## Global Constraints

- 段階ごとに 1 つのバックログ項目（S-052〜S-056、`docs/backlog/` の既存の形式）、1 つの PR。前の段階が main に入ってから次に進む。マージは依頼者が行う。
- 1 回の実行は 1 タスクの PR を作るところで止まる。次のタスクは、マージの後に main から始める。
- Task 1 は、深さ 5 と深さ 4 の対局の結果を確かめてから始める。深さ 5 がはっきり勝ち越さなければ、始めずに、評価関数を先にするかを依頼者に相談する。
- 評価関数、既定の深さ（`DefaultSearchDepth` = 4）、`Apply` / `Undo` は変えない。
- 段階 1 の後は、時間制限が無ければ同じ seed は段階 1 の前と同じ手を指す。
- 段階 2〜4 は、探索の値が、その機能を無効にした場合と一致する。
- ソースのコメントとログは英語。仕様書と PR の説明は日本語。
- 各タスクの終わりに `task test`、`task lint`、`go test -race ./...` が通る。
- コマンドは 1 回の呼び出しに 1 つ（`&&` や `;` でつながない）。コミットの末尾には、実行するセッションの指定する `Co-Authored-By:` 行を付ける。

## Review Focus

1. 探索の途中で持ち時間が切れる: 打ち切られた値を置換表に記録せず、前より悪い手を指さない（Task 3）。
2. 同じ agent の `Choose` を並行に呼ぶ: 表や killer を共有せず、`-race` が通る（Task 3）。
3. 持ち石が多い対局（`--stones 1000`）: ハッシュが範囲外にならない（Task 3）。
4. 手数上限が大きい対局で、深さの制限なしに時間まで読む: 手数上限に比例する確保をせず、panic しない（Task 2）。
5. 持ち時間が極端に短い（1ms）: 表の確保を含めても、合法手をすぐ返す（Task 3）。

## 強さの測り方（Task 2〜5 で共通）

序盤 100 個（200 局）を、1 手 500ms で打つ。ほかの重い処理が無い状態で、1 つずつ回す。1 時間を超える見込みなので、バックグラウンドで実行する。`<key>` はそのタスクの機能。

```bash
go build -o bin/ ./cmd/shogello-arena
./bin/shogello-arena --gen-openings /tmp/openings-100.txt --openings-count 100 --seed 1
./bin/shogello-arena --a alphabeta:<key>=1 --b alphabeta:<key>=0 --openings /tmp/openings-100.txt --move-timeout 500ms
```

勝率、95% 信頼区間、時間切れ負けの数を PR に書く。時間切れ負けが 1 つでもあれば、原因を直してから測り直す。

---

### Task 1: 指して戻さない並べ替え（S-052）

**Files:**
- Modify: `engine/flip.go`, `client/alphabeta.go`（`order`）
- Test: `engine/flip_test.go`（新規）, `client/alphabeta_test.go`
- Create: `client/bench_test.go`, `docs/backlog/S-052.md`

**Interfaces:**
- Produces: `func (s *State) FlipCount(m engine.Move) int` — 合法手 `m` を指すと寝返る駒の数。`s` は変えない（`takesKing` と同じく `From` を空けて数える。`s` の浅いコピー上で行う）。
- Produces: ベンチマーク `BenchmarkAlphaBetaSearch`（サブベンチマーク `depth=4`、`depth=5`）。

- [ ] **Step 1: 変更前に測れるベンチマークを書く**

`client/bench_test.go` の `BenchmarkAlphaBetaSearch`。局面は `positions(4, engine.DefaultMoveLimit)` の各局の 10 手目と 30 手目のうち、`WinningMoves() == nil` のもの。1 回の計測で全局面を `NewAlphaBetaAgent(1)` で読む。節点数は `countingContext{limit: 1 << 30}` の `calls` を `b.ReportMetric(..., "nodes/op")` で出す。

Run: `go test ./client -run '^$' -bench AlphaBetaSearch -benchtime 1x -count 3`
Expected: PASS。`ns/op` と `nodes/op` を控える（変更前の値）。

- [ ] **Step 2: ベンチマークをコミットする**

```bash
git add client/bench_test.go
git commit -m "test: add a benchmark of the alphabeta search"
```

- [ ] **Step 3: 失敗するテストを書く**

`engine/flip_test.go`:

```go
// TestFlipCountMatchesApply: for every legal move of many random positions,
// FlipCount equals the number of squares other than m.To whose piece changed
// owner after Apply, and Position() is unchanged by FlipCount.
```

`client/alphabeta_test.go` の `TestAlphaBetaOrderMatchesApplying`: 今の `order`（`Apply` → `pieceDiff` → `Undo`）をテスト内に `orderByApplying` として写し、`positions(10, engine.DefaultMoveLimit)` の各局面で `s.Legal()` を両方で並べて `slices.Equal` であることを確かめる。

Run: `go test ./engine -run FlipCount`
Expected: FAIL（`FlipCount` が未定義）

- [ ] **Step 4: `FlipCount` を実装し、`order` を置き換える**

順位は `(取る手なら 4*engine.NumSq + 1) + 2*FlipCount(m) + (石打ちなら 1)`。今の `pieceDiff` の値から、全手に共通の現在の駒数差を引いたものに等しい。`slices.SortStableFunc` はそのまま使う。

- [ ] **Step 5: テストとベンチマークを通す**

Run: `task test`
Expected: PASS
Run: `go test ./client -run '^$' -bench AlphaBetaSearch -benchtime 1x -count 3`
Expected: `nodes/op` は Step 1 と同じ、`ns/op` は小さくなる。速くならなければ、止めて報告する。

- [ ] **Step 6: コミットする**

`docs/backlog/S-052.md` を作り、`git add engine client docs/backlog/S-052.md` の後、`git commit -m "perf: order moves without playing them"`。PR に前後の `ns/op` と `nodes/op` を書く。

---

### Task 2: killer / history（S-053）

**Files:**
- Modify: `client/alphabeta.go`, `strength/spec.go`, `README.md`（`alphabeta` のキーの表）
- Test: `client/alphabeta_test.go`, `strength/spec_test.go`
- Create: `docs/backlog/S-053.md`

**Interfaces:**
- Consumes: `FlipCount`
- Produces: `type SearchFeatures struct{ Killer bool }`、`var DefaultSearchFeatures = SearchFeatures{Killer: true}`、`AlphaBetaAgent.Features SearchFeatures`（`NewAlphaBetaAgent` が既定値を入れる）
- Produces: `strength/spec.go` の `boolKey(set func(client.Agent, bool))`（値は `0` か `1` だけ）とキー `killer`
- Produces: テストの補助 `valuePositions() []*engine.State`（`TestAlphaBetaMatchesPlainSearch` の局面の作り方を切り出す。手数上限 7 と既定の両方、`WinningMoves() == nil` のみ）と `searchAll(f SearchFeatures, depth int) (moves []engine.Move, values []int, nodes int)`（seed は固定）。段階 2〜4 の「値を保つ」テストは、値だけでなく手も一致することを確かめる

- [ ] **Step 1: 失敗するテストを書く**

```go
func TestAlphaBetaKillerKeepsTheValue(t *testing.T) {
	wantMoves, want, plain := searchAll(SearchFeatures{}, 3)
	gotMoves, got, ordered := searchAll(SearchFeatures{Killer: true}, 3)
	if !slices.Equal(gotMoves, wantMoves) {
		t.Errorf("moves %v, want %v", gotMoves, wantMoves)
	}
	if !slices.Equal(got, want) {
		t.Errorf("values %v, want %v", got, want)
	}
	if ordered >= plain {
		t.Errorf("%d nodes, want fewer than %d", ordered, plain)
	}
}
```

`TestAlphaBetaWithALargeMoveLimit`: `engine.NewGame(engine.DefaultStones, 1_000_000_000)`、100ms の `ctx`、`MaxDepth` 0 で、合法手を返し panic しない。

`strength/spec_test.go`: `alphabeta:killer=0` で `Features.Killer == false`、指定なしで `true`。`alphabeta:killer=2` と `alphabeta:killer=true` はエラー。

Run: `go test ./client ./strength -run 'Killer|LargeMoveLimit|ParseAgent'`
Expected: FAIL（`SearchFeatures` が未定義）

- [ ] **Step 2: 実装する**

順序は、取る手（今の順位）、killer、残り（history の降順、同じなら今の順位）。killer はルートからの距離ごとに 2 手で、使う深さの分だけ伸ばす。history は手番・`From`・`To` ごとで（石打ちの `From` は `NoSquare` = -1 なので、添字は `From+1`。石打ちで枝刈りが起きる局面も探索のテストに含める）、枝刈りを起こした取らない手に `depth*depth` を足す。どちらも 1 回の `search` ごとに作る。ルートの「前の深さの最善手を先頭」は変えない。

- [ ] **Step 3: テストを通し、ベンチマークを測る**

Run: `task test`
Expected: PASS
Run: `go test ./client -run '^$' -bench AlphaBetaSearch -benchtime 1x -count 3`
Expected: `nodes/op` と `ns/op` が Task 1 の後より小さい。`nodes/op`（毎回同じ値）が減らなければ、取らない手の順を「寝返りの枚数の順位が先、同じなら history」に替えて測り直す。

- [ ] **Step 4: 強さを測り（`<key>` = `killer`）、README を直してコミットする**

`git commit -m "feat: order moves with killers and history in alphabeta"`

---

### Task 3: 置換表（S-054）

**Files:**
- Create: `engine/hash.go`, `engine/hash_test.go`, `client/table.go`, `client/table_test.go`, `docs/backlog/S-054.md`
- Modify: `client/alphabeta.go`, `strength/spec.go`, `README.md`（キーの表と「静止探索と置換表は無い」の記述）
- Test: `client/alphabeta_test.go`, `strength/spec_test.go`

**Interfaces:**
- Consumes: `SearchFeatures`、`boolKey`、`searchAll`
- Produces: `func (s *State) Hash() uint64` — `Key()` と同じ情報（盤面・手番・両者の持ち石）。固定の seed の乱数表で、毎回計算する。持ち石の数は表を引かず、数を混ぜる関数で扱う。
- Produces: `SearchFeatures.TT bool`（既定 `true`）、キー `tt`
- Produces: `client/table.go` の `table`。記録は `hash`、`ply`、`depth`、値、境界の種類（exact / lower / upper）、最善手。表は 1 回の探索ごとで、キーに `ply` が入るので、同じ記録のルートからの距離は常に同じ。値はそのまま記録する

- [ ] **Step 1: 失敗するテストを書く**

- `TestHashFollowsKey`: 多数のランダム対局の局面で、`Key()` が同じなら `Hash()` も同じ、`Key()` が違えば `Hash()` も違う。`Apply` して `Undo` すると元の値に戻る。
- `TestHashWithManyStones`: `engine.NewGame(1000, 100)` で panic せず、持ち石 999 と 1000 で値が違う。
- `TestAlphaBetaTTKeepsTheValue`: Task 2 の形で、`{Killer: true}` と `{Killer: true, TT: true}` を深さ 3 と 4 で比べる。値が一致し、節点数が減る。
- `TestAlphaBetaTTInterrupted`: `TestAlphaBetaInterruptedInsideADepth` が `TT: true` で通ることを確かめる（既定が `true` なら、そのテスト自体で足りる。打ち切り後に表へ記録していないことを、`table` の中身を調べるテストで直接確かめる）。
- `TestAlphaBetaConcurrentChoose`: 1 つの agent を 4 つの goroutine から、別々の局面の `Clone` に対して呼ぶ（`-race` で確かめる）。
- `TestAlphaBetaTinyDeadline`: 1ms の `ctx` で合法手を返し、1 秒以内に終わる。
- `strength/spec_test.go`: `tt=0` / `tt=1`。

Run: `go test ./engine ./client ./strength -run 'Hash|TT|Concurrent|TinyDeadline|ParseAgent'`
Expected: FAIL（`Hash` が未定義）

- [ ] **Step 2: 実装する**

`negamax` では、終局と王の脅しの判定の後、`depth >= 1` の節点で表を引く。`hash` と `ply` が一致する記録だけを使う。値は `depth` が同じで、exact か、lower が `beta` 以上か、upper が `alpha` 以下のときだけ返す。最善手は深さが違っても先頭に読む（合法手の一覧にある場合だけ）。`aborted` のときは記録しない。表は 1 回の `search` ごとに作る。

- [ ] **Step 3: テストを通し、ベンチマークを測る**

Run: `task test`
Expected: PASS
Run: `go test -race ./...`
Expected: PASS
Run: `go test ./client -run '^$' -bench AlphaBetaSearch -benchtime 1x -count 3`
Expected: `nodes/op` と `ns/op` が小さくなる。`ns/op` が小さくならなければ、pprof で `Hash` の割合を調べて報告する（差分更新にするかは、そこで決める）。

- [ ] **Step 4: 強さを測り（`<key>` = `tt`）、README を直してコミットする**

`git commit -m "feat: add a transposition table to alphabeta"`

---

### Task 4: PVS（S-055）

**Files:**
- Modify: `client/alphabeta.go`, `strength/spec.go`, `README.md`
- Test: `client/alphabeta_test.go`, `strength/spec_test.go`
- Create: `docs/backlog/S-055.md`

**Interfaces:**
- Produces: `SearchFeatures.PVS bool`（既定 `true`）、キー `pvs`

- [ ] **Step 1: 失敗するテストを書く**

`TestAlphaBetaPVSKeepsTheValue`: `{Killer, TT}` と `{Killer, TT, PVS}` の値が、深さ 3 と 4 で一致する。`strength/spec_test.go` に `pvs=0` / `pvs=1`。

Run: `go test ./client ./strength -run 'PVS|ParseAgent'`
Expected: FAIL（`PVS` が未定義）

- [ ] **Step 2: 実装する**

`negamax` とルートの両方で、最初の手は今の窓、残りは幅 0 の窓で読み、`alpha < v < beta`（ルートでは `v > alpha`）なら読み直す。`aborted` の値は使わない（読み直しの途中で切れた手は、最善手にしない）。

- [ ] **Step 3: テストを通し、ベンチマークを測る**

Run: `task test`
Expected: PASS（打ち切りのテストを含む）
Run: `go test ./client -run '^$' -bench AlphaBetaSearch -benchtime 1x -count 3`
Expected: `ns/op` が Task 3 の後以下。大きくなる場合は、止めて報告する。

- [ ] **Step 4: 強さを測り（`<key>` = `pvs`）、README を直してコミットする**

`git commit -m "feat: search alphabeta with principal variation search"`

---

### Task 5: LMR と全体の比較（S-056）

**Files:**
- Modify: `client/alphabeta.go`, `strength/spec.go`, `README.md`
- Test: `client/alphabeta_test.go`, `strength/spec_test.go`
- Create: `docs/backlog/S-056.md`

**Interfaces:**
- Produces: `SearchFeatures.LMR bool`（既定 `false`。測定で採用した場合だけ `true`）、キー `lmr`

- [ ] **Step 1: 失敗するテストを書く**

`TestAlphaBetaLMRKeepsTheKing`: `LMR: true`、深さ 4 で、`keepingTheKing` が合法手の一部になる局面（`valuePositions()` とランダム対局から）では、選ぶ手がその中にある。`TestAlphaBetaTakesTheKing` も `LMR: true` で通る。`TestAlphaBetaLMRSearchesLess`: 深さ 4 の節点数の合計が、無効の場合より少ない。`strength/spec_test.go` に `lmr=0` / `lmr=1`。

Run: `go test ./client ./strength -run 'LMR|ParseAgent'`
Expected: FAIL（`LMR` が未定義）

- [ ] **Step 2: 実装する**

`depth >= 3` で、5 番目以降の手を 1 手浅く読み、`v > alpha` なら元の深さで読み直す。浅くしないのは、取る手、`FlipCount(m) > 0` の手、王を脅す手（指した後に `KingThreatened(s.state.Turn())`）。

- [ ] **Step 3: テストを通し、ベンチマークと強さを測る**

Run: `task test`
Expected: PASS
Run: `go test ./client -run '^$' -bench AlphaBetaSearch -benchtime 1x -count 3`
続けて「強さの測り方」を `<key>` = `lmr` で実行する。さらに、同じ序盤集で `--move-timeout` を付けずに打つ（深さ 4 固定。`shogello play` や `task versus` と同じ条件）。

- [ ] **Step 4: 採用を決める**

`lmr=1` の勝率の 95% 信頼区間の下限が 50% を超えた場合だけ、`DefaultSearchFeatures.LMR` を `true` にする。超えなければ `false` のままにし、結果を `S-056.md` に書く。採用する場合で、時間制限の無い対局の区間の上限が 50% 未満なら、`ctx` に期限があるときだけ LMR を使う（`search` で `ctx.Deadline()` を見る。深さ固定のテストは、遠い期限の `ctx` を使うように直す）。

- [ ] **Step 5: 全体を比べる**

```bash
./bin/shogello-arena --a alphabeta --b alphabeta:killer=0,tt=0,pvs=0,lmr=0 --openings /tmp/openings-100.txt --move-timeout 500ms
```

`bin/` は作り直してから実行する。勝率と区間を PR に書く。Task 1 の高速化はこの比較に含まれないので、Task 1 の前のベンチマークの値と並べる。深さの既定値を上げる項目を立てるかを、依頼者に確認する。

- [ ] **Step 6: README を直してコミットする**

`git commit -m "feat: add late move reductions to alphabeta"`
