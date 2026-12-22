# 詰み問題の閲覧（S-030）実装計画

`shogello tsume [--ascii] <ファイル>` で `shogello-tsume` の出力（JSON Lines）を開き、解を盤面で追う。

## 変更するファイル

- `cmd/shogello/replay.go`: 1 手進めて寝返りの印を付けた `frame` を作る処理を関数に出し、閲覧と共用する。
- `cmd/shogello/tsume.go`（新規）: 読み込み・検査、モデル、表示。
- `cmd/shogello/main.go`: サブコマンド `tsume`。引数・エラー処理は `replay` と共用する。
- `cmd/shogello/tsume_test.go`、`README.md`。

## 読み込み

起動時に全行を読み、1 行でも不正なら `line N: 理由` を出して終了する。

- JSON でない（空行を含む。末尾の改行は除く）
- `position` を `engine.ParsePosition` が受け付けない
- `solution` が空、または反則の手がある
- 問題が 1 つも無いファイルもエラー

手番と手数は `position` と `solution` から出す（`turn`、`plies` の欄は使わない）。`source` は制御文字を除いて表示する。

## 操作

←/→ は解を 1 手戻る・進む。n/p は次・前の問題の局面へ移る。どれも両端では何もしない。q と Ctrl+C は終了。
