# shogello 対戦サーバ

寝返りのある将棋（ルールは `docs/shogello.lud`、棋譜は `docs/kifu.md`）の対戦サーバと、AI を作るためのクライアントライブラリ。AI 同士を戦わせて棋譜を集め、アルゴリズムを試すための基盤。

## 使い方

```
task build                                   # bin/ に 7 つのコマンドを作る
./bin/shogello-server --data-dir ./data      # サーバ（既定 :8080）
./bin/shogello-random --games 10 --name a &  # ランダムに指す bot を 2 つつなぐ
./bin/shogello-random --games 10 --name b
./bin/shogello-arena --verify ./data/kifu    # 保存された棋譜を検証する
./bin/shogello-arena --games 100             # サーバなしのローカル対戦
./bin/shogello-arena --elo0 0 --elo1 50      # SPRT で決着が付くまで対局する
./bin/shogello-arena --games 10 --kifu-dir ./kifu  # 対局の棋譜を書き出す
./bin/shogello-stats --data-dir ./data       # サーバの対局結果を集計する
./bin/shogello replay ./data/kifu/<棋譜>.kifu  # 棋譜を盤面で見返す
./bin/shogello-book --kifu-dir ./data/kifu --out book.json  # 棋譜から定石を作る
./bin/shogello-tsume --kifu-dir ./data/kifu --out tsume.jsonl  # 棋譜から詰み問題を作る
./bin/shogello tsume tsume.jsonl             # 詰み問題を盤面で見る・解く
./bin/shogello play --ai mcts --side white   # 端末で AI と対戦する
```

`shogello-arena` は AI を `--a`、`--b` で選び（`random`、`greedy`、`alphabeta`、`mcts`。既定はどちらも `random`）、A の勝率（引き分けは 0.5 勝）、95% 信頼区間（Wilson 区間）、推定レーティング差（Elo、全勝・全敗では ±Inf）を表示する。

`--move-timeout`（例 `1s`。既定 0 = 無制限）は 1 手の持ち時間で、AI に渡す `ctx` の期限になる。期限の後 100ms までに返った手は採用し、それより遅いと時間切れ負けになる。時間切れにした AI の呼び出しが終わるまで最大 5 秒待ってから次に進む（同じ AI が並行に呼ばれないようにするため）。それでも返らなければ、対局をエラーで止める。時間切れ負けや反則負けがあると、結果に `timeout losses: A 1, B 0`、`illegal move losses: A 0, B 1` のように AI ごとの数を出す（0 件の種類は出さない）。

`--elo0`（0）、`--elo1`（50）、`--alpha`（0.05）、`--beta`（0.05）、`--max-games`（1000）のどれかを指定すると SPRT になり（`--games` とは併用不可）、「A と B のレーティング差は `elo1`」と「`elo0`」のどちらが結果に合うかを、十分な確からしさで言えた時点で止まる（誤り率の上限 `alpha`、`beta` が保たれるのは、実際の差が `elo0` 以下か `elo1` 以上の場合）。上限に達した場合は判定なし。勝ち・引き分け・負けを 1 / 0.5 / 0 点とする簡易な形で、判定は先後 1 組ごとと、最後の対局の後（上限が奇数の場合）に行う。

SPRT は対局が互いに独立であることを前提にする。毎回同じように指す AI 同士では同じ 2 局の繰り返しになり、判定は意味を持たない。また、結果を見て打ち切るので、SPRT の後に表示する勝率、区間、Elo 差は偏りうる目安である。

`--kifu-dir <dir>` を指定すると、打った局すべての棋譜を `<dir>/<実行開始の日時（UTC）>-<局の番号>.kifu`（v1 形式。先手・後手の欄は AI の名前）に書き出す。ディレクトリが無ければ作る。書き込みに失敗した場合は、そこで打ち切ってエラーで終了する。

### 序盤集

同じ AI 同士は同じ対局を繰り返しがちなので、強さを比べるときは多様な序盤から始め、各序盤を先後入れ替えて 2 局打つ。

```
./bin/shogello-arena --gen-openings openings.txt                    # ランダムな序盤を作る
./bin/shogello-arena --gen-openings openings.txt --book book.json   # 定石から作る
./bin/shogello-arena --a greedy --openings openings.txt             # 序盤ごとに 2 局打つ
```

- `--gen-openings <file>` は対局せずに序盤集を書き出す（同じ名前のファイルは上書き）。`--openings-count`（個数、既定 50 = 100 局）、`--opening-plies`（両者合計の手数、既定 8）、`--seed`（1）、`--book` を指定できる。同じ指定なら同じ序盤集になる。
- `--book` が無ければ合法手を一様に選び、あれば定石の手を試行回数の重みで選ぶ（勝敗は見ない）。定石に無い手は指さず、指定の手数に届く前に定石が尽きた手順は捨てる。
- 序盤の後の局面は重複せず、終局しておらず、手番の側がすぐ勝つ手も無い。形勢の偏りは除かない。
- 指定の個数に届かないときは、作れた分を書き出して警告する。1 つも作れなければエラーになる。
- ファイルは 1 行 1 序盤で、手を `docs/kifu.md` の書き方で空白区切りに並べる（例 `７六歩(77) ３四歩(33)`）。表記の揺れは受け付けない。空行は読み飛ばす。反則の手がある行と、終局してしまう行は、行番号つきのエラーになる。
- `--openings` は `--games` と SPRT のフラグとは併用できない。`--kifu-dir` で書き出す棋譜は序盤の手を含む。
- 序盤集は持ち石と手数上限が既定の対局向け。

サーバのフラグ: `--addr`（`:8080`）、`--data-dir`（`./data`）、`--stones`（10）、`--move-limit`（100）、`--move-timeout`（10s）、`--hello-timeout`（10s）、`--idle-timeout`（1h）、`--max-conns`（100）。時間と接続数の指定は、0 以下だと既定値になる。

棋譜は `data/kifu/<日時>-<局>.kifu`（v1 形式）に、1 局ごとの結果（勝敗・理由・手数）は `data/results.jsonl` に書かれる。時間切れ・反則・切断で終わった局の棋譜には、`# 理由：…` の行が付く。

`shogello-stats` は `results.jsonl` を読んで、AI ごとの勝ち・負け・引き分けと勝率（先手・後手・合計）、AI の組み合わせごとの対戦表、終局の理由の内訳を表示する。

- 反則・タイムアウト・切断で終わった対局は勝敗と勝率に含めず、原因を作った側の負けを理由ごとに、相手の勝ちを別の欄に数える。
- 勝率は引き分けを 0.5 勝とし、対象の対局が無ければ `-`（JSON では `null`）。
- `--name <名前>` はその名前（完全一致）の AI の対局だけを数え、AI ごとの欄もその AI だけになる。
- `--since` は指定した時刻以降に終局した対局だけを数える。`YYYY-MM-DD`（ローカル時刻の 0 時）か RFC 3339 で指定する。
- `--format json` は同じ集計を JSON で出力する（既定は `table`）。
- 壊れた行は行番号を標準エラーに警告して読み飛ばす。
- 対戦表は名前の順で先の AI が A。同じ名前同士の対局では、A が先手、B が後手。
- 同じ名前同士の対局は、その AI の先手と後手の両方に数えるので、合計では 1 局が 2 件になる。

AI の版は区別しないので、版ごとに比べるときは名前に版を入れる（例 `my-ai-v2`）。

## 棋譜のリプレイ

`shogello replay [--ascii] <棋譜ファイル>` は、棋譜を端末の盤面で 1 手ずつ見返す。盤面、手番、持ち石、先手・後手の名前、手数、直前の手、結果を表示する。

| キー | 操作 |
|---|---|
| ←/→ | 1 手戻る・進む |
| Home/End | 最初・最後へ |
| スペース | 自動再生の開始と停止（最後の手でも止まる） |
| +/- | 自動再生を速く・遅くする（既定 1s、125ms〜4s。`=` も `+` と同じ） |
| q | 終了（Ctrl+C も同じ） |

- 駒は漢字 1 文字（成銀・成桂・成香は `全`・`圭`・`杏`）で、後手の駒には `v` が付く。
- `--ascii` は駒を英字にする（`K` 玉、`R` 飛、`B` 角、`G` 金、`S` 銀、`N` 桂、`L` 香、`P` 歩、`O` 石。成った駒は `+` 付き、後手は小文字）。漢字の幅が崩れる端末向けで、盤面以外の表示は日本語のまま。
- 直前の手で寝返った駒には `*` が付く。色が使える端末では、後手と寝返った駒に色も付く。
- 結果は盤面から判定する。反則や時間切れなど、盤上で決着していない棋譜は `まで…` の行を表示し、その行も無ければ「未決着」。
- 読めない棋譜は、行番号と理由を出して 0 以外で終了する。

## AI との対戦

`shogello play [--ai <名前>] [--side black|white] [--kifu-dir <dir>] [--ascii]` は、サーバを使わずに端末で AI と対戦する。

- `--ai` は相手の AI（`random`、`greedy`、`alphabeta`、`mcts`。既定 `alphabeta`）、`--side` は自分の先後（`black` が先手。既定 `black`）。知らない値は終了コード 2 になる。
- 持ち時間は無い。`alphabeta` は `client.DefaultSearchDepth`（3）手まで読み、`mcts` は `client.DefaultPlayouts`（500）回の試行で指す。AI の思考中は「考え中」と表示し、キー操作は受け付ける。
- 持ち石は 10、手数上限は 100。

| キー | 操作 |
|---|---|
| ←/→/↑/↓、Enter | カーソルを動かし、駒と行き先を選んで指す（成れる手は y/n で答える） |
| s | 石を打つ |
| Esc | 選択を取り消す |
| u | 待った（自分の直前の手の前に戻す） |
| q | 終了（Ctrl+C も同じ） |

- `u` は AI の思考中も終局後も使える。戻した手への AI の返事は指されない。
- `--kifu-dir <dir>` を指定すると、終局したときに棋譜を `<dir>/<対局を始めた日時（UTC）>-play.kifu`（v1 形式。自分の欄は `あなた`、相手の欄は AI の名前）に書き出す。ディレクトリが無ければ作る。終局後に `u` で戻して指し直し、また終局すると、同じファイルを置き換える。一度も終局していない対局は保存しない。終局後に `u` で戻してそのまま終了すると、戻す前の棋譜が残る。
- 盤面の駒と `--ascii` はリプレイと同じ。寝返りの `*` は付かない。

## AI を書く

```go
type Agent interface {
    Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error)
}
```

`state` は自分用の局面のコピーで、`Apply` / `Undo` で自由に探索できる。`ctx` は 1 手の持ち時間で切れるので、切れたらそこまでの最善手を返す。サーバなしの対局（`Play`、`Match` など。`client.Options.MoveTimeout`）では、期限の後 100ms までに返った手を採用する。

```go
// サーバで対戦する
results, err := client.Run(ctx, "ws://localhost:8080/ws", "my-ai", myAgent, 100)

// サーバなしで 2 つの AI を比べる（先後を入れ替えて 100 局）
sum, err := client.Match(a, b, 100, client.Options{})
// 勝率、信頼区間、Elo 差は sum.Score()、sum.Wilson95()、sum.Elo()

// 強くなったかを、決着が付いた時点で打ち切って判定する
res, err := client.MatchSPRT(a, b, client.SPRT{Elo0: 0, Elo1: 50, Alpha: 0.05, Beta: 0.05, MaxGames: 1000}, client.Options{})
// res.Verdict は client.AcceptH1 / client.AcceptH0 / client.Inconclusive
```

序盤集を使う場合は次のとおり。`client.Options.Opening` で `Play` の 1 局に序盤を指定することもできる。

```go
openings, err := opening.Generate(opening.Config{Count: opening.DefaultCount, Seed: 1})
// 各序盤を、a が先手と後手の 2 局打つ
sum, err := client.MatchOpenings(a, b, openings, client.Options{})
```

`client.NewRandomAgent(seed)` は強さの基準用のランダム AI。`client.NewGreedyAgent(seed)` はもう一段上の基準の 1 手読み AI で、即勝ちの手があれば指し、次の 1 手で自分の王が取られる・反転される手を避け（全部そうなら避けない）、指した後の盤上の駒数差（石を含み、持ち石は除く）が最大の手を選ぶ。同点は乱数で選び、同じ seed なら同じように指す。

`client.NewAlphaBetaAgent(seed)` は反復深化のアルファベータ探索の AI。`ctx` の期限まで 1 手ずつ深く読み、期限が来たらそれまでの最善手を返す（勝ち負けを読み切った場合は、期限を待たずに返す）。王を取る・寝返らせる手はどの深さでも即勝ちとして扱う。静止探索と置換表は無い。

- 深さの上限は `MaxDepth` フィールドで指定する。0 以下（既定）の場合、`ctx` に期限があれば期限か手数上限まで読み、期限が無ければ `client.DefaultSearchDepth`（3）手まで読む。
- 評価値の重みは `Weights` フィールド（`client.EvalWeights`）: 盤上の駒数差（石を含む。`Piece` = 100）、次の 1 手で自分の王が取られる・反転される危険の減点（`KingDanger` = 150）、持ち石の数の差（`Stone` = 50）、盤上の駒の移動先の数の差（`Mobility` = 2）。
- 手は、駒を取る手、駒数差が増える（反転が多い）手の順に読み、前の深さの最善手を最初に読む。価値が同じで読む順にも差がない手は、乱数で選ぶ。持ち時間が無ければ、同じ seed なら同じように指す。

`client.NewMCTSAgent(seed)` はモンテカルロ木探索（UCT）の AI。評価値を使わず、終局まで打つ試行の勝ち・引き分け・負け（1 / 0.5 / 0）だけで手を選ぶ。王を取る・寝返らせる手があれば探索せずに指し、なければ試行で最も多く訪れた手を指す。試行では、王を取る・寝返らせる手（手数上限に達する手では、駒数で勝つ手も）があれば必ず指し、他は一様なランダムに指す。並列化と、次の手への探索木の引き継ぎは無い。

- 1 手の試行回数の上限は `MaxPlayouts` フィールドで指定する。0 以下（既定）の場合、`ctx` に期限があれば期限まで繰り返し、期限が無ければ `client.DefaultPlayouts`（500）回で打ち切る。
- 持ち時間が無ければ、同じ seed・同じ試行回数なら同じように指す。

## 詰み探索

`mate.Solver` は、手番の側が王の脅しを続けて勝てるかを調べるソルバー（df-pn）。`Agent` とは別の部品で、今の AI は使っていない。

```go
r := (&mate.Solver{MaxNodes: 100000}).Solve(ctx, state) // state は変更されない
// r.Verdict は mate.Mate / mate.NoMate / mate.Unknown、詰みなら r.Moves が詰ます手順
```

- 攻め方の手は、即勝ちの手と、次の 1 手で相手の王を取る・反転させる脅しになる手だけ。受け方は全合法手で、即勝ちの手があれば詰まない。合法手が無くなった側はルールどおり負けなので、王を取らずに手順が終わることもある。
- `NoMate` は「脅しの連続では詰まない」という意味で、脅さない手を挟めば勝てる可能性は残る。手数上限までに勝てない手順も詰みにしない。
- 節点数の上限（`MaxNodes`、0 は無制限）か `ctx` の打ち切りに達すると `Unknown`。
- 手順の受けの手は、探索で見つけた証明の中で最も長く粘る手。手順は最短とは限らず、受けも最善とは限らない。
- `SolveExcept(ctx, state, moves...)` は、指定した手を初手にしない詰みを調べる。`Solve` で詰みが見つかった後、その初手を除いて `mate.NoMate` なら、詰ます初手は 1 つだけ。

### 詰み問題集を作る

```
./bin/shogello-tsume --kifu-dir ./data/kifu --out tsume.jsonl
./bin/shogello-tsume --kifu-dir ./kifu --out tsume.jsonl --before 30 --max-nodes 1000000 --split
```

`shogello-tsume` は `--kifu-dir` の直下の `.kifu` ファイルを読み、各局の終盤から、詰ます初手が 1 つだけの局面を集めて `--out` に書き出す（`--kifu-dir` と `--out` は必須。同じ名前のファイルは置き換える）。

- `--before`（既定 20）は、各局の最後の手の何手前から調べるか。反則や時間切れなど盤上で決着していない棋譜は、載っている最後の手を終わりとし、その後の局面も調べる。
- `--max-nodes`（既定 100000、1 以上）は、1 回の探索の節点数の上限。詰みがあるか、ほかの初手でも詰むかが打ち切りで分からない局面は採らない。
- 「詰み」は上の詰み探索の意味（脅しの連続で勝てる）。ほかの初手に脅さない勝ち方が残っている可能性はある。一意とするのは初手だけで、2 手目以降の攻め手は問わない。
- 解は、節点数の上限内で見つかった最も短い手順。受けの手は最善とは限らない。
- 局面のキー（`engine.State.Key()`）が同じ問題は 1 つだけにする。
- `--split` を指定すると、`--out` の代わりに手数ごとのファイル（`tsume.jsonl` なら `tsume-1.jsonl`、`tsume-3.jsonl`、…）に書き出す。前の実行で作ったファイルは消さない。
- 書き出す前に、各問題を読み直して解き直し、解が一致することと、解の最後の手で攻め方が勝つことを確かめる。
- 読めない棋譜は名前を標準エラーに出して飛ばす。問題が 1 つも無いときはエラーになり、何も書かない。

出力は 1 行 1 問の JSON（JSON Lines）で、手数の少ない順に並ぶ。`solution` の手は `docs/kifu.md` の書き方。

| 項目 | 内容 |
|---|---|
| `stones`、`move_limit` | 元の対局の持ち石と手数上限 |
| `position` | 問題の局面（[docs/position.md](docs/position.md) の書き方） |
| `turn` | 手番（攻め方）。`black` / `white` |
| `plies` | 詰みまでの手数（両者の合計。`solution` の長さ） |
| `solution` | 詰ます手順 |
| `source` | 元の棋譜のファイル名 |

### 詰み問題を見る・解く

`shogello tsume [--ascii] <問題ファイル>` は、`shogello-tsume` が書き出したファイルを開き、問題の局面から解を 1 手ずつ追う。何問目か、手番（攻め方）、詰みまでの手数、元の棋譜の名前、持ち石、直前の手を表示する。盤面の駒、`--ascii`、寝返りの `*` はリプレイと同じ。

| キー | 操作 |
|---|---|
| ←/→ | 解を 1 手戻る・進む |
| n/p | 次・前の問題へ（問題の局面から表示する） |
| c | 表示中の問題に挑戦する（問題の局面から） |
| q | 終了（Ctrl+C も同じ） |

- 不正な行が 1 つでもあれば、行番号と理由を出して 0 以外で終了する（JSON でない行と空行、局面が不正な行、解が無いか反則の手がある行）。問題が無いファイルもエラーになる。
- 手番と手数は `position` と `solution` から出し、`turn` と `plies` は使わない。解で詰むかどうかは確かめない。

`c` で挑戦すると、自分が攻め方の手を指し、受けの手は詰み探索が選ぶ。

| キー | 操作 |
|---|---|
| ←/→/↑/↓、Enter | カーソルを動かし、駒と行き先を選んで指す（成れる手は y/n で答える） |
| s | 石を打つ |
| Esc | 選択を取り消す |
| u | 1 手戻す（自分の手と受けの手） |
| h | 解の次の手を表示する（指しはしない） |
| v | 解の表示に戻る |
| q | 終了（Ctrl+C も同じ） |

- 正解は、問題の手数（解の長さ）以内に勝った場合だけ。手数を超えれば詰む手は「不正解」になる。
- 王を脅さない手は指さずに「詰めになっていません」と表示する。
- 挑戦中の盤面には、寝返りの `*` は付かない（`v` で解の表示に戻ると付く）。
- 受けは、逃げられる手があればそれを指して「不正解」とし、どの手でも詰むなら一番長く粘る手を指す。探索中は「考え中」と表示し、キー操作は受け付ける。
- 探索は 1 回 100000 節点で打ち切る。打ち切りで分からないときはそう表示し、不正解にはしない。

## 終盤の完全読み

`endgame.Solver` は、手数上限までの残りが少ない局面を最後まで読み、手番の側の最善の結果を返すソルバー（アルファベータ）。王の消失と手なし負けも終端として扱う。`Agent` とは別の部品で、今の AI は使っていない。

```go
r := (&endgame.Solver{Mode: endgame.MaxMargin, MaxNodes: 1000000}).Solve(ctx, state) // state は変更されない
// r.Verdict は endgame.Win / endgame.Draw / endgame.Loss / endgame.Unknown（手番の側から見た結果）
// r.Moves は最後まで最善を尽くした手順で、先頭が最善手
```

- 目的（`Mode`）は、勝敗だけを調べる `endgame.WinLoss`（既定、こちらが速い）と、盤上の駒数差（石を含み、持ち石は除く）を最大にする `endgame.MaxMargin` の 2 つ。
- `MaxMargin` の `r.Margin` は終局時の駒数差。王の消失（手数上限に達する手で王を取る場合も含む）か、手数上限より前の手なし負けで終わる場合は `±endgame.Decisive`（どの駒数差よりも優先する）。`WinLoss` では 0。
- 残りの手数が `MaxPlies`（0 は既定の `endgame.DefaultMaxPlies` = 6）を超える局面、節点数の上限（`MaxNodes`、0 は無制限）、`ctx` の打ち切りでは `Unknown`。途中までの最善手は返さない。
- 終局した局面では、手番の側から見たその結果を返し、`r.Moves` は空。
- 結果が同じ手の中では、負ける側が長く粘る手を選ぶとは限らない。

## 定石

`client.NewBookAgent(b, inner, seed, client.BookOptions{})` は、定石にある局面では定石の手を指し、無い局面と深さの上限を超えた後は `inner` に任せる AI。定石は序盤（20 手程度）に限る想定で、深さの上限の既定は 20 手（両者の合計）。

```go
b, err := book.Load("book.json")
agent := client.NewBookAgent(b, client.NewGreedyAgent(1), 1, client.BookOptions{})
```

定石ファイルは JSON で、局面のキー（`engine.State.Key()`。盤面・手番・両者の持ち石で、手数は含まないので、手順が違っても同じ局面は同じキー）ごとに手を並べる。`wins` と `losses` はその手を指した側から見た数で、`games` は `wins + losses + draws`。`eval`（評価値）は省略でき、手の選択には使わない。

```json
{
  "positions": {
    "lnsgkgsnl.r.....b.ppppppppp...........................PPPPPPPPP.B.....R.LNSGKGSNL b 10 10": [
      {"move": "７六歩(77)", "games": 10, "wins": 6, "losses": 3, "draws": 1}
    ]
  }
}
```

手は、合法で試行回数が下限（既定 5）以上のものから、勝率（引き分けは 0.5 勝）の 95% 信頼下限を重みにして乱数で選ぶ。勝ちも引き分けも無い手は選ばない。合法でない手は無視する。

### 棋譜から定石を作る

```
./bin/shogello-book --kifu-dir ./data/kifu --out book.json
./bin/shogello-book --kifu-dir ./kifu --out book.json --only alphabeta,mcts
```

`shogello-book` は `--kifu-dir` の直下の `.kifu` ファイルを読み、序盤の局面ごとに指された手の勝ち・負け・引き分けを数えて、`--out` の定石ファイルを作る（どちらも必須。同じ名前のファイルは置き換える）。定石は毎回指定した棋譜だけから作り直し、既存の定石には足さない。

- `--depth`（既定 16）は、各局の最初の何手を数えるか（両者の合計）。
- `--min-count`（既定 5）未満の局でしか指されていない手は含めない。同じ局で同じ局面の同じ手が繰り返されても 1 回と数える。
- `--min-score`（既定 0.35）は、手を指した側から見た勝率（引き分けは 0.5 勝）の下限。これより低い手は含めない。
- `--only` は AI の名前をカンマ区切りで並べる（前後の空白は除く。カンマを含む名前は指定できない）。先手と後手の両方がこの中にある局だけを使う。
- 盤上で決着していない棋譜（反則・時間切れ・切断の局など）と読めない棋譜は数えない。読めない棋譜は名前を標準エラーに出し、除いた数は使った数とともに出力する。`results.jsonl` は読まない。
- 条件を満たす手が 1 つも無いときはエラーになり、`--out` は書き換えない。
- 局面のキーは手数上限を含まないので、手数上限の違う対局もまとめて数える。

## プロトコル（WebSocket `/ws`、JSON 1 メッセージ = 1 フレーム）

| 方向 | type | 内容 |
|---|---|---|
| C→S | `hello` | `name`、`protocol`（`1`） |
| S→C | `welcome` | `session` |
| C→S | `queue` | 待ち行列に入る（1 局終わるたびにもう一度送る） |
| S→C | `matched` | `game`、`color`（`black` / `white`）、`opponent`、`stones`、`move_limit`、`move_timeout_ms` |
| S→C | `turn` | `game`、`moves`（ここまでの手順）、`legal`（合法手） |
| C→S | `move` | `game`、`move`（棋譜の書き方そのまま。例 `７六歩(77)`） |
| S→C | `end` | `game`、`result`、`reason`、`kifu_path`、`moves`（最終的な手順。反則の手は含まない。0 手なら省略） |
| S→C | `error` | `code`、`message` |

- 先手の `turn` は `matched` の直後に届く。手番でない側には `turn` は届かない。
- 反則の手（正規の書き方でない手を含む）、タイムアウト、切断は、その側の負けで終局する。反則の手は棋譜に載らない。
- 接続してから `--hello-timeout` 以内に `hello` を送らない接続は、`error`（`hello_timeout`）を送って切断する。
- `queue` してから `--idle-timeout` が過ぎても対局が始まらない接続（待ち行列から外す）と、対局していない間に `--idle-timeout` の間何も送らない接続は、`error`（`idle_timeout`）を送って切断する。対局中にかかるのは 1 手のタイムアウトだけ。
- WebSocket の同時接続数が `--max-conns` に達している間の接続は、WebSocket を確立せず HTTP 503 で拒否する（`error` は届かない）。
- `reason`: `king_captured` / `move_limit` / `no_moves` / `illegal_move` / `timeout` / `disconnect`。

## ルールの確認（Ludii）

`Ludii-1.3.14.jar` をリポジトリ直下に置くと、`go test ./tools/ludii/` が Ludii とランダム対局・偏らせた対局（`king`・`stone`・`trap`）を突き合わせる（詳細は `tools/ludii/README.md`）。jar が無ければスキップされる。

CI（GitHub Actions、`.github/workflows/ci.yml`）は push と pull request で `task build`・`task test`・`task lint` と `go test -race ./...` を実行する。jar を置かないので、CI では Ludii の突き合わせはスキップされる。

## 設計

`docs/superpowers/specs/2026-12-21-match-server-design.md`（設計書）と `docs/superpowers/plans/2026-12-21-match-server.md`（実装計画）。
