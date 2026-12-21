# Ludii との突き合わせ

`docs/shogello.lud` を Ludii で動かし、Go のルールエンジン（`engine/`）と比べる。

```
go test ./tools/ludii/                 # 300 局（-short なら 20 局）
LUDII_GAMES=3000 LUDII_SEED=42 go test -timeout 40m ./tools/ludii/
```

`Ludii-1.3.14.jar` をリポジトリ直下に置く（Git には入れない）。jar か `java` が無いときは、テストはスキップされる。

## Harness.java

`java -cp Ludii-1.3.14.jar:<classes> Harness <lud> <seed> <games>`。1 局 1 行の JSON を標準出力に出す。

```json
{"plies":[{"legal":[[from,to,promote],...],"chosen":[from,to,promote],"board":"...","result":""}],"result":"black"}
```

- マスは Go と同じ `y*9+x`（左上が 0）。石打ちの `from` は `-1`。
- Ludii の 2 段階の手（動かす → `Promote` / `Pass`）は 1 手にまとめる。成れる手は成る・成らないの 2 通りを `legal` に並べる。
- `board` は、81 文字（上の段から）、`|`、`先手の持ち石,後手の持ち石`。先手の駒は大文字、後手は小文字。

| 文字 | 駒 | 文字 | 駒 |
|---|---|---|---|
| K | 玉 | D | 龍 |
| R | 飛 | H | 馬 |
| B | 角 | A | 成銀 |
| G | 金 | E | 成桂 |
| S | 銀 | M | 成香 |
| N | 桂 | T | と |
| L | 香 | X | 石 |
| P | 歩 | `.` | 空き |

## Ludii の挙動から分かったこと（エンジンに反映済み）

- 成りの選択（`moveAgain`）の間は、Ludii の `Next` は手を指した側自身を指す。そのため王の消失は成りの選択が終わってから判定される。王を取る・反転させる手でも、成る・成らないの選択は出る。
- 手数上限の判定は 1 段階目の直後に走る。そのため、上限に達する最後の手には、任意の成りの選択が出ない（強制成りは働く）。
