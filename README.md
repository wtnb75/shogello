# shogello 対戦サーバ

寝返りのある将棋（ルールは `docs/shogello.lud`、棋譜は `docs/kifu.md`）の対戦サーバと、AI を作るためのクライアントライブラリ。AI 同士を戦わせて棋譜を集め、アルゴリズムを試すための基盤。

## 使い方

```
task build                                   # bin/ に 3 つのコマンドを作る
./bin/shogello-server --data-dir ./data      # サーバ（既定 :8080）
./bin/shogello-random --games 10 --name a &  # ランダムに指す bot を 2 つつなぐ
./bin/shogello-random --games 10 --name b
./bin/shogello-arena --verify ./data/kifu    # 保存された棋譜を検証する
./bin/shogello-arena --games 100             # サーバなしのローカル対戦
```

サーバのフラグ: `--addr`（`:8080`）、`--data-dir`（`./data`）、`--stones`（10）、`--move-limit`（100）、`--move-timeout`（10s）。

棋譜は `data/kifu/<日時>-<局>.kifu`（v1 形式）に、1 局ごとの結果（勝敗・理由・手数）は `data/results.jsonl` に書かれる。

## AI を書く

```go
type Agent interface {
    Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error)
}
```

`state` は自分用の局面のコピーで、`Apply` / `Undo` で自由に探索できる。`ctx` は 1 手の持ち時間で切れるので、切れたらそこまでの最善手を返す。

```go
// サーバで対戦する
results, err := client.Run(ctx, "ws://localhost:8080/ws", "my-ai", myAgent, 100)

// サーバなしで 2 つの AI を比べる（先後を入れ替えて 100 局）
sum, err := client.Match(a, b, 100, client.Options{})
```

`client.NewRandomAgent(seed)` は強さの基準用のランダム AI。

## プロトコル（WebSocket `/ws`、JSON 1 メッセージ = 1 フレーム）

| 方向 | type | 内容 |
|---|---|---|
| C→S | `hello` | `name`、`protocol`（`1`） |
| S→C | `welcome` | `session` |
| C→S | `queue` | 待ち行列に入る（1 局終わるたびにもう一度送る） |
| S→C | `matched` | `game`、`color`（`black` / `white`）、`opponent`、`stones`、`move_limit`、`move_timeout_ms` |
| S→C | `turn` | `game`、`moves`（ここまでの手順）、`legal`（合法手） |
| C→S | `move` | `game`、`move`（棋譜の書き方そのまま。例 `７六歩(77)`） |
| S→C | `end` | `game`、`result`、`reason`、`kifu_path` |
| S→C | `error` | `code`、`message` |

- 先手の `turn` は `matched` の直後に届く。手番でない側には `turn` は届かない。
- 反則の手（正規の書き方でない手を含む）、タイムアウト、切断は、その側の負けで終局する。反則の手は棋譜に載らない。
- `reason`: `king_captured` / `move_limit` / `no_moves` / `illegal_move` / `timeout` / `disconnect`。

## ルールの確認（Ludii）

`Ludii-1.3.14.jar` をリポジトリ直下に置くと、`go test ./tools/ludii/` が Ludii とランダム対局を突き合わせる（詳細は `tools/ludii/README.md`）。jar が無ければスキップされる。

## 設計

`docs/superpowers/specs/2026-12-21-match-server-design.md`（設計書）と `docs/superpowers/plans/2026-12-21-match-server.md`（実装計画）。
