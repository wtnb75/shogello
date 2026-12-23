# 棋譜と記録の書き換えの Sync (S-050)

## 目的

置き換えの直後に電源が落ちても、空や書きかけのファイルが残らないようにする。

## 変更

どれも、書き込み、権限の設定、`Sync`、`Close`、名前の変更の順にし、途中の失敗はエラーで返す。

- `cmd/shogello/play.go` の `replaceFile`: `Sync` を足す。
- `server/store.go` の `writeFileAtomic`: `Sync` を足し、権限の設定を `Close` の前にする。
- `tools/strength/record.go` の `writeFile`: `os.CreateTemp` で重ならない名前を確保し、その名前に `.tmp` を付けたファイルを 0644 で作って書き、`Sync` を足す。権限は今と同じく umask に従う。
- テスト: 3 か所の権限、`tools/strength` の一時ファイル名と後片付け。

書き込みの共有パッケージ化はしない (項目の決定)。
