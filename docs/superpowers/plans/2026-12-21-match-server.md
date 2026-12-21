# Shogello 対戦サーバ Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** AI 同士を WebSocket でマッチングして対局させ、v1 形式の棋譜を保存する Go 製サーバと、Agent を差し込むだけで使えるクライアントライブラリを作る。

**Architecture:** ルールエンジン（`engine`）を外部依存なしの共有パッケージにし、`kifu`・`server`・`client`・`arena` がそれを使う。エンジンの正しさは Ludii（`Ludii-1.3.14.jar`）とのランダム対局の突き合わせで担保する。

**Tech Stack:** Go（`go test`, `gofmt`, `golangci-lint`, `task`）、WebSocket は `github.com/coder/websocket`、Ludii 検証用に `java`。

**Spec:** `docs/superpowers/specs/2026-12-21-match-server-design.md`（ルールの正は `docs/shogello.lud`、棋譜の正は `docs/kifu.md`）

## Global Constraints

- モジュール名 `shogello`。ソースコードのコメントとログは英語。
- 盤は 9×9、左上が x=0,y=0。先手(Black)=下側（初期の歩が y=6、前方は y が減る方向）、後手(White)=上側（歩が y=2）。
- 持ち石の既定 10、手数上限の既定 100、1 手のタイムアウトの既定 10 秒。
- 手の文字列は棋譜の 1 行の手数を除いた形（`７六歩(77)`、`２二角成(88)`、`５五石打`）。筋は `9−x`（全角数字）、段は `y+1`（漢数字）。
- 乱数はエンジンで使わない。
- `Ludii-1.3.14.jar` はコミットしない（`.gitignore`）。jar が無いとき Ludii テストは `t.Skip`。
- 作業は `feat/match-server` ブランチで行う。Bash は 1 回に単純なコマンド 1 つ（複数手順はスクリプトに）。

## Review Focus

1. 王を取る・反転させる手でも成りの選択は出て、どちらを選んでも勝ちになる。手数上限に達する最後の手には任意の成りの選択が出ない（Task 4, 5。Ludii で確認済み）。
2. 反転できない石打ちは合法手に出ない。次の手番の側に合法手が 0 件なら、直前に指した側の勝ちになる（Task 3, 4）。
3. 待ち行列に入ったまま切断・二重 `queue`・対局中の `queue` は、行列を壊さず `error` で返す（Task 8）。
4. 手番でない側の `move`、別の局の `game` ID、壊れた JSON は、サーバを落とさず `error` で返す（Task 8）。
5. タイムアウト・切断・反則で終わった局も、棋譜と `results.jsonl` が欠けずに書かれる。`--data-dir` が無ければ作る（Task 7, 8）。

---

### Task 1: ひな形

**Files:**
- Create: `go.mod`, `Taskfile.yml`, `.gitignore`, `.golangci.yml`
- Commit: 既存の `docs/`（`shogello.lud`, `kifu.md`, 設計書, この計画）

- [ ] **Step 1:** `git switch -c feat/match-server`。
- [ ] **Step 2:** `go mod init shogello`。`.gitignore` に `Ludii-*.jar`, `data/`, `bin/`, `tools/ludii/*.class` を書く。
- [ ] **Step 3:** `Taskfile.yml` に `test`（`go test ./...`）、`lint`（`golangci-lint run`）、`build`（`go build -o bin/ ./cmd/...`）を書く。
- [ ] **Step 4:** `git add -A && git commit -m "chore: scaffold module and docs"`。

### Task 2: 盤・駒・手の型と初期局面

**Files:**
- Create: `engine/types.go`, `engine/board.go`, `engine/types_test.go`

**Produces（後続が使う名前）:**
```go
type Color uint8            // Black = 0 (先手), White = 1
type Kind uint8             // King, Rook, Bishop, Gold, Silver, Knight, Lance, Pawn,
                            // Dragon, Horse, PromSilver, PromKnight, PromLance, Tokin, Stone
type Piece struct{ Kind Kind; Owner Color }   // zero Kind NoPiece = empty
type Square int8                              // y*9 + x; NoSquare = -1 (drop's From)
type Move struct{ From, To Square; Promote bool }  // From == NoSquare means a stone drop
type Result uint8           // Ongoing, BlackWin, WhiteWin, Draw
type State struct{ /* unexported */ }
func NewGame(stones, moveLimit int) *State
func (s *State) At(sq Square) Piece
func (s *State) Stones(c Color) int           // stones in hand
func (s *State) Turn() Color
func (s *State) Ply() int                     // moves played so far
func (s *State) MoveLimit() int
func (s *State) Result() Result
```

- [ ] **Step 1: テスト** `TestInitialPosition`: 先手の歩が y=6 の 9 マス、後手の歩が y=2、先手の飛が (7,7)・角が (1,7)、後手の飛が (1,1)・角が (7,1)、玉が (4,8) と (4,0)、`Stones(Black)==10`、`Turn()==Black`、`Ply()==0`、`Result()==Ongoing`。`.lud` の配置（`Hisha1` は H2 = 筋 2・段八、`Kakugyo1` は B2 = 筋 8・段八）と矛盾しないよう、座標は `docs/shogello.lud:204-205` から導く。
- [ ] **Step 2:** `go test ./engine/ -run TestInitialPosition` が失敗することを確認。
- [ ] **Step 3:** 上の型と `NewGame` を実装（盤は `[81]Piece`）。
- [ ] **Step 4:** テストが通ることを確認し、`git commit -m "feat(engine): board types and initial position"`。

### Task 3: 合法手の生成

**Files:**
- Create: `engine/movegen.go`, `engine/movegen_test.go`

**Consumes:** Task 2 の型。
**Produces:** `func (s *State) Legal() []Move`（終局後は空）。

- [ ] **Step 1: テスト（テーブル駆動、盤を組み立てる内部ヘルパ `setup(t, pieces...)` を `_test.go` に置く）**
  - `TestLegalInitial`: 初期局面の先手の合法手は 30（駒の動き）で、石打ちは 0（反転できる場所が無い）。
  - 駒ごとの動き: 歩は前 1（同じ筋に歩が 2 枚あってもよい。二歩の禁止は無い）、桂は前 2 ＋ 左右 1 の 2 方向（間の駒は無視）、香・飛・角は滑り、銀・金・玉・成駒は `.lud` の通り、龍は飛＋斜め 1、馬は角＋縦横 1。味方のいるマスへは行けない。敵のいるマスへは取れる。
  - 成り: 敵陣 3 段（先手なら y=0..2）に入る手、または出る手は、成る/成らない 2 つの手として出る。歩・香が最終段に入る手と、桂が最後の 2 段に入る手は成る手だけ。金・玉・成駒・石は成りなし。
  - 石打ち: 空きマスのうち、打つと 1 枚以上の敵駒（石・王を含む）が 8 方向のいずれかで自分の駒に挟まれて反転する場所だけ。持ち石が 0 なら出ない。
  - 合法手は決定的な順（From, To, Promote の昇順）で返す。
- [ ] **Step 2:** 失敗を確認 → **Step 3:** `Legal` を実装。反転の判定（挟み）は Task 4 と共有するため、`flips(sq Square, owner Color) []Square` を `engine/flip.go` に切り出す（動かした駒/打った石の位置から 8 方向を見て、間が敵駒の連続で、先に自分の駒がある方向の駒を集める。連鎖はしない）。
- [ ] **Step 4:** 通ることを確認し、`git commit -m "feat(engine): legal move generation"`。

### Task 4: 手の適用・勝敗・取り消し

**Files:**
- Create: `engine/apply.go`, `engine/apply_test.go`

**Consumes:** `Legal`, `flips`。
**Produces:**
```go
func (s *State) Apply(m Move) error   // error if m is not in Legal(); updates Turn/Ply/Result
func (s *State) Undo()                // reverts the last Apply (for search)
func (s *State) Clone() *State
```

- [ ] **Step 1: テスト**
  - `TestCaptureGivesStone`: 取った駒は種類に関係なく持ち石が 1 増える。
  - `TestFlipKeepsKindAndPromotion`: 挟んだ駒は持ち主だけ変わり、種類（成駒を含む）はそのまま。連鎖しない（反転した駒がさらに別の駒を挟んでも反転しない）。
  - `TestKingFlippedWins`: 王を反転した（または取った）側が即勝ち。王を取る・反転させる手にも成りの選択が出て、どちらでも勝ちになる。手数上限に達する最後の手は、任意の成りの選択を出さない（Review Focus 1、Ludii の挙動。`TestKingWinStillOffersPromotionChoice` / `TestLastMoveOffersNoPromotionChoice`）。
  - `TestMoveLimit`: 手数上限に達した手で、盤上の駒数（石を含む、持ち石を除く）が多い側の勝ち、同数は引き分け。
  - `TestNoMovesLoses`: 相手に合法手が 0 件になる手を指すと、指した側の勝ち（Review Focus 2）。
  - `TestApplyIllegal`: 合法でない手はエラーで、状態は変わらない。
  - `TestUndoRoundTrip`: ランダムな手を 50 手進めて 50 回 `Undo` すると、盤・持ち石・手番・手数が初期と一致。
- [ ] **Step 2:** 失敗を確認 → **Step 3:** 実装。終局判定の順序は、①王の消失 ②手数上限 ③手なし（確定済み、設計書参照）。手数は成りの選択を含めて 1 手（`Ply()` は棋譜の行数と一致）。Ludii の `count Turns` との対応で食い違いが出たら Task 5 で調べ、その結果を相談する（勝手にルールを変えない）。
- [ ] **Step 4:** 通ることを確認し、`git commit -m "feat(engine): apply, undo, game end"`。

### Task 5: Ludii との突き合わせ

**Files:**
- Create: `tools/ludii/Harness.java`, `tools/ludii/ludii_test.go`, `tools/ludii/README.md`

**Interfaces:**
- ハーネスは `java -cp Ludii-1.3.14.jar:tools/ludii Harness <lud-path> <seed> <games>` で起動し、標準出力に 1 行 1 JSON を書く。1 局 = 1 行:
  `{"plies":[{"legal":[[from,to,promote],...],"chosen":[from,to,promote],"board":"<81 chars + stones>"}...],"result":"black|white|draw"}`。
  マスは `y*9+x`、石打ちの from は `-1`。`board` は 1 マス 1 文字のエンジン非依存の表記（`.` 空、駒種の英字、先手は大文字・後手は小文字、成駒は `+` 付きなど。Go 側の `boardString` と同じ表を `README.md` に書く）に、続けて両者の持ち石数を付ける。
- ハーネス内では Ludii の 2 段階の手（`moveAgain` の後の `Promote` / `Pass`）を 1 手にまとめる。成れる手は、成る・成らないの 2 通りを `legal` に並べる。強制成りは成る手だけ。第 1 段階で終局した手は成りの選択を出さない。乱数（`chosen` の選択）は Java 側（`seed`）で行う。

- [ ] **Step 1:** `Harness.java` を書き、`javac -cp Ludii-1.3.14.jar -d tools/ludii tools/ludii/Harness.java` でコンパイル（Ludii の API は `other.GameLoader`, `other.context.Context`, `other.trial.Trial`, `game.moves(context)`, `game.apply(context, move)` を使う。jar 内のクラスを `jar tf` で確認すること）。1 局を実行して JSON が出ることを手で確認。
- [ ] **Step 2: テスト** `TestAgainstLudii`: jar が無ければ `t.Skip`。`java` でコンパイルとハーネスの実行（seed 固定、数百局）を行い、各局を Go で再生し、毎手 `legal` の集合（Go の `Legal()` を同じ 3 つ組にして）、`chosen` 適用後の `boardString`、最後の結果が一致することを確かめる。不一致のときは、局の seed・手数・差分を出力する。
- [ ] **Step 3:** 不一致が出たら Ludii を正としてエンジンを直し（手数上限の数え方、成りの扱い、手なしの判定を含む）、Task 3/4 に回帰テストを足す。数千局で不一致 0 になるまで繰り返す。
- [ ] **Step 4:** `git commit -m "test: differential test against Ludii"`。

### Task 6: 手の文字列と棋譜

**Files:**
- Create: `engine/notation.go`, `engine/notation_test.go`, `kifu/kifu.go`, `kifu/kifu_test.go`

**Produces:**
```go
// engine
func (s *State) FormatMove(m Move) (string, error)       // e.g. "２二角成(88)", "５五石打"
func (s *State) ParseMove(text string) (Move, error)     // accepts the canonical form only
// kifu
type Header struct{ Stones, MoveLimit int; Black, White string }
func Write(h Header, moves []string, res engine.Result) string
func Parse(text string) (*engine.State, Header, []engine.Move, error)  // replays and validates
```

- [ ] **Step 1: テスト（`docs/kifu.md` の仕様から）**
  - `FormatMove`: 初期局面で先手の歩を (x=2,y=6)→(2,5) と動かす手は `７六歩(77)`（筋 = 9−x、段 = y+1。`docs/kifu.md:21`）、成り `２二角成(88)` 相当、石打ち `５五石打`、成れる駒が成らない手は何も付けない。駒の名前は動かす前の駒（龍・馬・成銀・成桂・成香・と を含む）。
  - `Write`: `docs/kifu.md:7-18` と同じ見出し（全角のコロン・空白）、手数は幅 4 の右寄せ、終局のとき `まで{n}手で先手の勝ち`、引き分けは `引き分け`、末尾に改行なし。
  - `Parse`: 書き出した棋譜を読み直すと同じ手順になる（ラウンドトリップ）。`kifu.md:33-40` の拒否ケース（反則の手、駒名が合わない、終局後の手、`v1` 以外、`投了`、「同」、整数でない見出し）がそれぞれ、行番号つきのエラーになる。受け付ける揺れ（CRLF・BOM・空行・段の算用数字・手数なし・`不成`・先頭の `▲△`・`王`/`竜`・見出し無し）は同じ結果になる。
- [ ] **Step 2:** 失敗を確認 → **Step 3:** 実装。`Parse` はエンジンで手順を再生して検証し、結果は手順から判定し直す。
- [ ] **Step 4:** 通ることを確認し、`git commit -m "feat: move notation and kifu read/write"`。

### Task 7: プロトコル型と棋譜の保存

**Files:**
- Create: `proto/proto.go`, `proto/proto_test.go`, `server/store.go`, `server/store_test.go`

**Produces:**
```go
// proto: every message is {"type": "...", ...}; Decode(data) (any, error) returns one of the structs below
type Hello struct{ Name string; Protocol int }
type Welcome struct{ Session string }
type Queue struct{}
type Matched struct{ Game, Color, Opponent string; Stones, MoveLimit, MoveTimeoutMs int }
type Turn struct{ Game string; Moves, Legal []string }
type MoveMsg struct{ Game, Move string }
type End struct{ Game, Result, Reason, KifuPath string }
type ErrorMsg struct{ Code, Message string }
func Encode(msg any) ([]byte, error)
// server
type Record struct{ Game, Black, White, Result, Reason, KifuPath string; Plies int; Time time.Time }
type Store struct{ /* Dir */ }
func NewStore(dir string) *Store
func (s *Store) Save(h kifu.Header, moves []string, res engine.Result, rec Record) (kifuPath string, err error)
```

- [ ] **Step 1: テスト**
  - `TestRoundTrip`: 各メッセージが `Encode`→`Decode` で同じ値に戻る。`type` 不明・壊れた JSON・`protocol` が 1 でない `Hello` はエラー。
  - `TestSaveWritesKifuAndRecord`: `Save` は存在しない `Dir` を作り、`kifu/YYYYMMDD-HHMMSS-<game>.kifu` を一時ファイル→リネームで書き、`results.jsonl` に 1 行追記する。反則・タイムアウト・切断で終わった局（`Reason` が違うだけ）も同じく書ける。2 局を並行して `Save` しても `results.jsonl` が壊れない（`-race` で通る）。
- [ ] **Step 2:** 失敗を確認 → **Step 3:** 実装（`Store` は追記用の mutex を持つ）。
- [ ] **Step 4:** `go test -race ./proto/ ./server/`。`git commit -m "feat: protocol types and kifu store"`。

### Task 8: サーバ（マッチングと対局）

**Files:**
- Create: `server/server.go`, `server/game.go`, `server/server_test.go`

**Consumes:** `engine`, `kifu`, `proto`, `Store`。
**Produces:**
```go
type Config struct{ DataDir string; Stones, MoveLimit int; MoveTimeout time.Duration }
func New(cfg Config) *Server
func (s *Server) Handler() http.Handler   // upgrades /ws; usable with httptest.NewServer
```

- [ ] **Step 1: テスト（`httptest.NewServer` と `coder/websocket` のクライアントで）**
  - `TestTwoClientsPlayToEnd`: 2 接続が `hello`→`queue` で `matched`（`color` は black と white が 1 つずつ）、先手に `turn`、合法手の先頭を交互に返して終局し、双方に同じ `end`。棋譜ファイルが `kifu.Parse` を通り、見出しの名前が `hello` の `name`、`results.jsonl` に 1 行ある。
  - `TestIllegalMoveLoses`: 合法でない手を送った側が `reason=illegal_move` で負け。棋譜にその手は載らない。
  - `TestTimeout` (`MoveTimeout` を 50ms に): 返事のない側が `timeout` で負け。
  - `TestDisconnectMidGame`: 切断した側が `disconnect` で負け、相手に `end` が届く。
  - `TestQueueEdgeCases`（Review Focus 3, 4）: 行列に入ったまま切断した接続とは組まれない。二重の `queue`・対局中の `queue`・手番でない側の `move`・別の `game`・壊れた JSON は `error` が返り、接続も他の対局も落ちない。同じ接続同士で組まれない。
  - `TestRematch`: 終局後にもう一度 `queue` すれば次の対局に入れる。
- [ ] **Step 2:** 失敗を確認 → **Step 3:** 実装。接続ごとに reader/writer goroutine、待ち行列は mutex か channel の一箇所で管理、対局は 1 局 1 goroutine で、手ごとに `context.WithTimeout`。先手・後手は `math/rand`（注入可能にしてテストで固定）。ログは `log/slog`。
- [ ] **Step 4:** `go test -race ./server/`。`git commit -m "feat(server): matchmaking and game loop"`。

### Task 9: クライアントライブラリと自己対戦

**Files:**
- Create: `client/agent.go`, `client/client.go`, `client/random.go`, `client/arena.go`, `client/client_test.go`, `client/arena_test.go`

**Produces:**
```go
type Agent interface {
    Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error)
}
type RandomAgent struct{ /* seeded *rand.Rand */ }; func NewRandomAgent(seed int64) *RandomAgent
func Run(ctx context.Context, url, name string, agent Agent, games int) ([]GameResult, error)
type Options struct{ Stones, MoveLimit int; MoveTimeout time.Duration }
func Play(black, white Agent, opt Options) (GameResult, error)       // no network
func Match(a, b Agent, games int, opt Options) (Summary, error)       // swaps colors every game
type GameResult struct{ Result engine.Result; Reason string; Moves []string }
type Summary struct{ AWins, BWins, Draws int }
```

- [ ] **Step 1: テスト**
  - `TestPlayRandomGames`: `RandomAgent` 同士で 200 局が全て終局し、`GameResult.Moves` を `kifu.Write` → `kifu.Parse` で再生できる。
  - `TestAgentContextCancelled`: `Choose` が `ctx` を無視して遅い Agent は、`MoveTimeout` で負け（`reason=timeout`）。
  - `TestMatchSwapsColors`: `Match(a, b, 10)` で各 Agent が先手を 5 回ずつ。`Summary` の合計が 10。
  - `TestRunAgainstServer`: テスト内でサーバを立て、`Run` を 2 つ並べて 4 局打ち、全て `GameResult` が返る。
- [ ] **Step 2:** 失敗を確認 → **Step 3:** 実装。`Run` は `matched` ごとに `engine.NewGame(stones, moveLimit)` を作り、`turn.moves` で状態を同期してから `Choose` を呼ぶ（`ctx` はサーバの `move_timeout_ms` で期限を付ける）。`Match` は `Play` を使い、同じコードパスで動かす。
- [ ] **Step 4:** `go test -race ./client/`。`git commit -m "feat(client): Agent interface, Run, Play, Match"`。

### Task 10: コマンドと通し確認

**Files:**
- Create: `cmd/shogello-server/main.go`, `cmd/shogello-arena/main.go`, `cmd/shogello-random/main.go`（`RandomAgent` で接続する確認用 bot）, `README.md`

- [ ] **Step 1:** `shogello-server`: フラグ `--addr`（既定 `:8080`）, `--data-dir`（`./data`）, `--stones`（10）, `--move-limit`（100）, `--move-timeout`（10s）。`SIGINT` で `http.Server.Shutdown`。
- [ ] **Step 2:** `shogello-arena`: `--games`（既定 100）, `--seed` でランダム同士の `Match` を実行して集計を表示。`shogello-random`: `--url`, `--name`, `--games`。
- [ ] **Step 3: 通し確認** `task build` → サーバを起動 → `shogello-random` を 2 つ並べて 10 局 → `data/kifu/` に棋譜ができ、`kifu.Parse` が全て通る（`go test` ではなく、`shogello-arena` に `--verify <dir>` を足して確認してもよい）。結果を確認する。
- [ ] **Step 4:** `README.md` に起動方法、プロトコルの概要（設計書の表）、`Agent` の書き方、Ludii テストの実行方法を短く書く。`task lint && task test` が通ることを確認。`git commit -m "feat: commands and README"`。

---

## Self-Review メモ

- **設計書との対応:** エンジン(2-4)、Ludii 検証(5)、棋譜(6)、プロトコル・保存(7)、マッチング・進行・タイムアウト・不正手・切断(8)、クライアント・自己対戦・`RandomAgent`(9)、コマンド・既定値(10)。非ゴールは作らない（認証、観戦、投了、標準入出力アダプタ）。
- **型の整合:** `Move{From,To,Promote}`、`FormatMove`/`ParseMove`、`kifu.Header`、`proto.*`、`Store.Save` は Task 6 以降で同じ名前を使う。
- **リスク:** `.lud` だけでは決まらない点（手数の数え方、成りと終局の順序）は Task 5 で Ludii を正として確定する。
