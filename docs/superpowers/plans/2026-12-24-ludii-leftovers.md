# Ludii の置き忘れファイル削除 (S-051)

決定と受け入れ基準は `docs/backlog/S-051.md`。

## 手順

1. `git rm ludii_preferences.json ludii.trl`
2. `.gitignore` に 2 つのファイル名を足す
3. 受け入れ基準を確認する
   - `git ls-files ludii_preferences.json ludii.trl` が何も出力しない
   - `git check-ignore ludii_preferences.json ludii.trl` が 2 つとも出力する
   - `deskil solo run test` が通る
