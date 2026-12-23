# AI の強さ比較の文書 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** AI の強さ、パラメータの効果、勝ち方・負け方の特徴を測って `docs/strength.md` にまとめ、手動で測り直せるようにする。

**Architecture:** 新しいパッケージ `strength` に、AI の指定の解析、棋譜の書き出し、棋譜の集計を置き、`shogello-arena` と測定ツール `tools/strength` の両方が使う。測定ツールは `client.MatchOpenings` をプロセス内で呼び、記録を `docs/strength/record.json` に残して、文書の表を書き換える。

**Tech Stack:** Go（標準ライブラリのみ追加）、go-task

**Spec:** `docs/superpowers/specs/2026-12-23-strength-report-design.md`

## Global Constraints

- 持ち石 10、手数上限 100（`engine.DefaultStones`、`engine.DefaultMoveLimit`）。
- 対局数は 1 組 200 局（序盤 100 個 × 先後 2 局）が既定。
- 名前だけの `--a`、`--b` は今までと同じ動作。知らないキーや不正な値は終了コード 2。
- 再測定は手動のみ。CI と `task test` で対局を回さない。
- 対局は固定の分け方（序盤 10 個ごと）で並行に回し、並列数の既定は 4。1 手の時間は 1 つずつ回した対局で測る。
- 差が信頼区間の中にあるものは、文書で差があると書かない。
- コードのコメントとログは英語、文書は日本語。
- 各タスクの最後に `task test` と `task lint` が通ること。

## Review Focus

- 全勝・全敗の組（`random` 対 `alphabeta` など）: Elo が無限大になる。記録の JSON は書けて、表は `+∞` / `-∞` と出る（Task 6、7）。
- 全測定の途中で中断した場合: 終わった組の記録は残る。記録は 1 組ごとに置き換えて保存する（Task 6）。
- 序盤が指定の数だけ作れない場合: 実際の局数を記録して表に出す（Task 6）。
- `--analyze` のディレクトリに壊れた棋譜や空のディレクトリ: 読めない数を出し、1 局も読めなければ終了コード 1（Task 5）。
- 条件（局数、乱数の種、CPU）の違う記録と比べる場合: 違う項目を表示する（Task 6）。

---

### Task 0: ブランチと設計書

- [ ] **Step 1: 作業ツリーは detached HEAD なので、ブランチ `strength-report` を作る**
- [ ] **Step 2: 設計書とこの計画を commit する** `docs: add the design and plan of the strength report`

commit message には、セッションで指定された帰属行（`Co-Authored-By`、`Claude-Session`）を付ける。以降の commit も同じ。

### Task 1: MCTS の探索定数を設定できるようにする

**Files:**
- Modify: `client/mcts.go`
- Test: `client/mcts_test.go`

**Interfaces:**
- Produces: `MCTSAgent.Exploration float64`（0 以下なら √2）

- [ ] **Step 1: 失敗するテストを書く** — `TestMCTSExploration`: `mctsNode` の `selectChild` に定数を渡し、訪問の少ない子と勝率の高い子がある木で、定数 `0.01` は勝率の高い子、`100` は訪問の少ない子を選ぶことを確かめる。あわせて `NewMCTSAgent(1)` と `Exploration = math.Sqrt2` を設定した agent が、同じ局面・`MaxPlayouts = 200` で同じ手を返すことを確かめる。
- [ ] **Step 2: `go test ./client -run TestMCTSExploration` が失敗することを確かめる**
- [ ] **Step 3: `Exploration` フィールドを足し、`selectChild(c float64) *mctsNode` にする。定数 `exploration` は既定値として残す**
- [ ] **Step 4: `go test ./client` が通ることを確かめる**
- [ ] **Step 5: Commit** `feat: make the UCB1 constant of MCTSAgent configurable`

### Task 2: AI の指定 `名前[:キー=値,...]`

**Files:**
- Create: `strength/spec.go`, `strength/spec_test.go`
- Modify: `cmd/shogello-arena/main.go`（`agents` の表を置き換える）, `cmd/shogello-arena/main_test.go`

**Interfaces:**
- Consumes: `MCTSAgent.Exploration`
- Produces: `strength.ParseAgent(spec string) (func(seed int64) client.Agent, error)`、`strength.AgentNames() []string`（名前順）

キー: `alphabeta` は `depth`（1 以上の整数 → `MaxDepth`）、`piece` `king` `stone` `mobility`（0 以上の整数 → `Weights` の `Piece` `KingDanger` `Stone` `Mobility`、指定の無い項目は `DefaultEvalWeights`）。`mcts` は `playouts`（1 以上の整数 → `MaxPlayouts`）、`c`（0 より大きい有限の数 → `Exploration`）。`random` と `greedy` はキー無し。

- [ ] **Step 1: 失敗するテストを書く** — `TestParseAgent`: `"alphabeta"` は `DefaultEvalWeights` で `MaxDepth == 0`、`"alphabeta:depth=2,stone=0"` は `MaxDepth == 2`・`Weights.Stone == 0`・`Weights.Piece == 100`、`"mcts:playouts=125,c=0.5"` は `MaxPlayouts == 125`・`Exploration == 0.5`。`TestParseAgentErrors`: `""`、`"nobody"`、`"greedy:depth=1"`、`"alphabeta:"`、`"alphabeta:depth"`、`"alphabeta:depth=0"`、`"alphabeta:piece=-1"`、`"alphabeta:depth=1,depth=2"`、`"mcts:c=0"`、`"mcts:c=NaN"` はエラー。arena の `TestRun` に `--a alphabeta:nodes=1` が終了コード 2、`--a alphabeta:depth=1 --b greedy --games 2` が `A: alphabeta:depth=1, B: greedy` を出して 0 になる例を足す。
- [ ] **Step 2: `go test ./strength ./cmd/shogello-arena` が失敗することを確かめる**
- [ ] **Step 3: `ParseAgent` を実装し、arena で使う。`--a`、`--b` のヘルプにキーを書く。指定の文字列はそのまま AI 名として棋譜と結果に使う**
- [ ] **Step 4: `go test ./strength ./cmd/shogello-arena` が通ることを確かめる**
- [ ] **Step 5: Commit** `feat: set agent parameters in shogello-arena`

### Task 3: 1 手の時間を測る

**Files:**
- Modify: `client/arena.go`, `client/arena_test.go`, `cmd/shogello-arena/main.go`, `cmd/shogello-arena/main_test.go`

**Interfaces:**
- Produces: `client.GameResult.Elapsed [2]time.Duration`、`client.GameResult.Asked [2]int`（`engine.Color` で引く。`Play` だけが設定し、時間切れ・反則の手も数える。序盤の手は数えない）。arena の出力に `time per move: A 1.2ms, B 3.4ms` の行。

- [ ] **Step 1: 失敗するテストを書く** — `TestPlayTimesMoves`: 1 手ごとに 5ms 眠る agent どうしで `Play` し、`Asked[c] > 0`、`Elapsed[c] >= time.Duration(Asked[c])*5*time.Millisecond`、`Asked[0]+Asked[1] == len(Moves)`。2 手の序盤を付けると合計が `len(Moves)-2`。
- [ ] **Step 2: `go test ./client -run TestPlayTimesMoves` が失敗することを確かめる**
- [ ] **Step 3: `Play` で `choose` の前後を測る。`Summary` は変えない（比較されているため）。arena は `opt.OnGame` を包んで A・B ごとに足し、棋譜の書き出しと両立させる。SPRT でも出す**
- [ ] **Step 4: `task test` が通ることを確かめる**
- [ ] **Step 5: Commit** `feat: report the time per move in shogello-arena`

### Task 4: 詰みの判定を共有パッケージに移す

**Files:**
- Create: `judge/judge.go`
- Modify: `cmd/shogello/review.go`, `cmd/shogello/review_test.go`, `cmd/shogello/reply.go`（`winOf` を残す）
- Delete: `cmd/shogello/judge.go`

**Interfaces:**
- Produces: `judge.Flaw`（`No`、`Yes`、`Unsure`）、`judge.Ply{State *engine.State; Move engine.Move}`、`judge.Report{Over bool; Mate mate.Verdict; Missed, Gave Flaw}`、`judge.Examine(ctx context.Context, maxNodes int, line []Ply) Report`、`judge.StartsMate(ctx context.Context, sv *mate.Solver, s *engine.State, mv engine.Move) mate.Verdict`

動作は変えない。テストの追加は無く、既存の `review_test.go` が合否を決める。

- [ ] **Step 1: `git mv` で移し、名前を公開にして、`cmd/shogello` の参照を置き換える**
- [ ] **Step 2: `task test` と `task lint` が通ることを確かめる**
- [ ] **Step 3: Commit** `refactor: move the mate judgment to the judge package`

### Task 5: 棋譜の集計と `--analyze`

**Files:**
- Create: `strength/analyze.go`, `strength/analyze_test.go`, `strength/kifudir.go`
- Modify: `cmd/shogello-arena/main.go`（`kifuWriter` を移す、`--analyze`、`--mates`）, `cmd/shogello-arena/kifu_test.go`, `README.md`

**Interfaces:**
- Consumes: `judge.Examine`
- Produces:

```go
func KifuWriter(dir, nameA, nameB string, start time.Time) (func(client.MatchGame) error, error)

type Side struct {
    Games, Wins, Losses, Draws int
    BlackGames, BlackWins      int
    Ends                       map[string]int // "won:king", "lost:no_moves", "draw:move_limit", "lost:timeout", ...
    Plies                      int            // total over the games
    Drops, Flips, Flipped      int
    MateGames, Missed, Gave    int
    MissedUnsure, GaveUnsure   int
}

type Analysis struct {
    Agents     map[string]*Side
    Unreadable int
}

// Analyze reads the .kifu files of dir. The first skip moves of every game are
// the opening: they are replayed but credited to nobody (no drops, flips or
// mates). mateGames games are also searched for mates with maxNodes per search,
// taken as evenly spaced pairs of consecutive games (in file name order), so
// that each agent is sampled with both colors.
func Analyze(ctx context.Context, dir string, skip, mateGames, maxNodes int) (Analysis, error)
```

`Plies` は序盤を含む終局までの手数。

終局の理由は、棋譜に `# 理由：時間切れ` / `反則` / `切断` の行があればそれで、負けは棋譜の最後の手の次に指すはずだった側とする。行が無ければ、再生した局面の `EndReason`。`Flips` は自分の手で相手から自分に変わった駒の数（行き先のマスは除く）、`Flipped` はその逆で相手側に足す。詰みの数は指した側に足す。

- [ ] **Step 1: 失敗するテストを書く** — テスト内で `kifu` の文字列を作って一時ディレクトリに置く。`TestAnalyzeEnds`: 王を取って終わる局、手数上限の局、`# 理由：時間切れ` の局で、両者の `Wins`・`Losses`・`Ends` の値。`TestAnalyzeFlips`: 寝返りが 1 回起きる手順と石打ちを含む局で、`Flips`・`Flipped`・`Drops` が 1。`TestAnalyzeMates`: 1 手詰を逃す局で `Missed == 1`、`maxNodes = 1` では `MissedUnsure == 1`。`TestAnalyzeSkip`: 序盤の中に石打ちと寝返りがある局を `skip` 付きで読むと、`Drops`・`Flips`・`Flipped` が 0。`TestAnalyzeMateSample`: 先後が交互の 8 局で `mateGames = 4` にすると、各 AI の調べた局に先手と後手の両方がある。`TestAnalyzeBroken`: 壊れたファイル 1 つと正しい 1 局で `Unreadable == 1`、`.kifu` が無いディレクトリはエラー。arena の `TestRunAnalyze`: `--analyze` と `--a` の併用、`--mates` だけの指定は終了コード 2、空のディレクトリは 1。
- [ ] **Step 2: `go test ./strength ./cmd/shogello-arena` が失敗することを確かめる**
- [ ] **Step 3: 実装する。arena の `--analyze <dir>` は `--mates N` と `--skip N`（序盤の手数、既定 0）だけを併用でき、AI 名の順に表を出す（`--mates` の既定は 0、`maxNodes` は 100000）**
- [ ] **Step 4: `task test` が通ることを確かめる。`README.md` の `shogello-arena` の説明に指定の書式、1 手の時間、`--analyze` を足す**
- [ ] **Step 5: Commit** `feat: analyze game records in shogello-arena`

### Task 6: 測定ツールと記録

**Files:**
- Create: `tools/strength/main.go`, `tools/strength/plan.go`, `tools/strength/record.go`, `tools/strength/main_test.go`
- Modify: `.gitignore`（`strength-out/`）

**Interfaces:**
- Consumes: `strength.ParseAgent`、`strength.KifuWriter`、`opening.Generate`、`client.MatchOpenings`
- Produces:

```go
type match struct {
    Kind     string        // "default", "timed", "param"
    A, B     string        // agent specs
    MoveTime time.Duration // 0 for no limit
}

type result struct {
    match
    Games, AWins, BWins, Draws           int
    ATimeouts, BTimeouts                 int
    AMillisPerMove, BMillisPerMove       float64
    Commit, CPU, Date                    string // Commit ends in "-dirty" with uncommitted changes
    Seed                                 int64
    Parallel                             int
}

type record struct{ Results []result }

func plan(only string, timed []time.Duration) []match
```

勝率・信頼区間・Elo は記録せず、`client.Summary` を組み立て直して計算する（全勝のとき Elo は無限大で JSON にできない）。

`plan("")` は 24 組: 既定の総当たり 6 組、時間をそろえた `alphabeta` 対 `mcts` を `-timed`（既定 `100ms,500ms`）の数だけ、パラメータ 16 組（`alphabeta:depth=1|2|4`、`piece=0|200`、`king=0|300`、`stone=0|100`、`mobility=0|4`、`mcts:playouts=125|2000`、`c=0.5|1|2` をそれぞれ素の同じ AI と）。`plan("alphabeta")` は A か B がその AI の組だけ。

フラグ: `-games 200` `-seed 1` `-parallel 4` `-timed 100ms,500ms` `-out strength-out` `-record docs/strength/record.json` `-doc docs/strength.md` `-save`、位置引数に AI 名（0 か 1 個）。全測定は記録を `-record` に、表を `-doc` に常に書く。AI 名を指定した測定は、比較を表示するだけで、`-save` のときだけ記録と文書を更新する（該当する組を置き換える。`style` の節は全測定でだけ書き換える）。

結果を `-parallel` や測る組の選び方に左右されないようにする: 各組を序盤 10 個ごとの区切り（shard）に分け、shard を `-parallel` 個ずつ並行に回す。shard は 1 回の `MatchOpenings` で、agent を作り直し、乱数の種は組の番号や並列数に依らず `-seed + 2*shard`（A）と `-seed + 2*shard + 1`（B）。序盤は `-seed` から作る。shard の結果は足し合わせる。棋譜は実行ごとに新しいディレクトリ `<out>/<開始時刻>/<組の名前>/<shard 番号>/` に書き（`Analyze` は下の階層の `.kifu` も読む）、前の実行の棋譜を混ぜない。詰みの判定の節点数は `-mate-nodes`（既定 100000）。

- [ ] **Step 1: 失敗するテストを書く** — `TestParallelSameResults`: `greedy` 対 `random` と `greedy` 対 `greedy` の 2 組を `-parallel 1` と `2` で回し、勝敗数が同じ（序盤 25 個で、shard が 3 つになる局数にする）。組を 1 つだけ回しても同じ。`TestKifuDirPerRun`: 同じ `-out` に 2 回回すと、ディレクトリが分かれる。`TestPlan`: `len(plan("", two)) == 24`、`plan("mcts", two)` の全組が A か B に `mcts` を含み、`default` は 3 組。`TestRunMatch`: `greedy` 対 `random` を 4 局（序盤 2 個）回し、`Games == 4`、棋譜が 4 個。`TestSaveRecord`: 2 組目の実行が失敗しても、ファイルに 1 組目が残る。全勝の結果を保存して読み戻せる。`TestCompare`: 記録と `Games`・`Seed`・`CPU`・`Parallel` が違うと、出力に違う項目の名前が出る。記録に無い組は `記録なし`。`TestRunBadArgs`: 知らない AI 名、`-games` が奇数か 0、`-timed 0s` は終了コード 2。
- [ ] **Step 2: `go test ./tools/strength` が失敗することを確かめる**
- [ ] **Step 3: 実装する。`-parallel` は `MoveTime` のある組にも使う。1 手の時間は、並行の対局では記録せず、そのあと組ごとに、同じ 2 つの AI の 10 局を 1 つずつ回して測る（`-parallel 1` なら本対局の値を使う）。記録は 1 組終わるごとに一時ファイルから置き換える。序盤が `-games/2` 個作れなければ警告し、実際の局数を記録する**
- [ ] **Step 4: `task test` が通ることを確かめる**
- [ ] **Step 5: Commit** `feat: add the strength measurement tool`

### Task 7: 文書の表と `task strength`

**Files:**
- Create: `tools/strength/doc.go`, `tools/strength/doc_test.go`, `docs/strength.md`
- Modify: `tools/strength/main.go`, `Taskfile.yml`, `README.md`

**Interfaces:**
- Consumes: `record`、`strength.Analyze`
- Produces: `func render(doc string, sections map[string]string) (string, error)` — `<!-- strength:begin NAME -->` と `<!-- strength:end NAME -->` の間だけを置き換える。節の名前は `default`、`timed`、`param`、`style`、`conditions`。

`style` の節は、既定の総当たりの棋譜を `strength.Analyze`（`skip` は序盤の手数、`-mate-games` 既定 20、組ごと）にかけた表。

- [ ] **Step 1: 失敗するテストを書く** — `TestRender`: 目印の外の文章が変わらず、間が置き換わる。目印が無い節、閉じていない目印はエラー。`TestTables`: 全勝の組の Elo が `+∞`、時間切れのある組に負けの数、各行に局数。
- [ ] **Step 2: `go test ./tools/strength` が失敗することを確かめる**
- [ ] **Step 3: 実装する。`Taskfile.yml` に `strength: {cmds: ["go run ./tools/strength {{.CLI_ARGS}}"]}` と `desc` を足す。`docs/strength.md` に節の目印と見出し（遊ぶときの目安、比較、パラメータの効果、勝ち方・負け方、改良の手がかり、測定条件と再現方法）を置き、再測定の手順と限界（200 局どうしの比較では 10% 未満の差は誤差と区別できない。全 AI が使う部分を変えると相手の強さも変わる）を書く。`README.md` からリンクする**
- [ ] **Step 4: `task test`、`task lint`、`task build` が通ることを確かめる**
- [ ] **Step 5: Commit** `feat: render the strength report`

### Task 8: 測定して文書を書く

**Files:**
- Modify: `docs/strength.md`
- Create: `docs/strength/record.json`, `docs/strength/kifu/*.kifu`

- [ ] **Step 1: 時間を実測する** — `task strength -- -games 2 -out strength-out/probe -record strength-out/probe.json -doc strength-out/probe.md`（`probe.md` は先に `docs/strength.md` を写す。本番の記録と文書を書き換えないように仮の場所を指定する）。組ごとの所要時間を出力で確かめ、200 局での合計を見積もる。詰みの調査は別に時間を測る（探索が打ち切られる局面では、合法手ごとに最大 `-mate-nodes` 節点を調べる）。長すぎる組は局数を減らす（利用者に見積もりと減らし方を伝えてから本番を回す）。
- [ ] **Step 2: 再現性を確かめる** — 時間制限の無い 1 組を 2 回回し、勝敗数が一致することを確かめる。一致しなければ文書に書く。
- [ ] **Step 3: 並列の影響を測る** — 深さ固定の 1 組を `-parallel 1` と `-parallel 4` で回し（`shogello-arena` を 4 つ同時に動かして 1 手の時間を比べる）、伸びが 5% を超えるなら並列数を減らす。
- [ ] **Step 4: 全測定を回す** — `task strength`。長いのでバックグラウンドで実行し、その間はほかの重い処理をしない。
- [ ] **Step 5: 表の数字が `record.json` と一致することを確かめ、本文（目安、特徴、改良の手がかり）を書く。信頼区間の中の差は、差があると書かない**
- [ ] **Step 6: AI ごとの典型的な負けを 1〜2 局選んで `docs/strength/kifu/` に写し、`shogello replay` で開けることを `shogello-arena --verify docs/strength/kifu` で確かめる**
- [ ] **Step 7: Commit** `docs: report the strength of the agents`
