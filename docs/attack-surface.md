# 攻撃面

レビューの前提にするメモ。対象は shogello の対戦サーバ、クライアント、コマンド。

## 入口

- **対戦サーバ**（`shogello-server`、`server/`）: WebSocket の `/ws`。既定の待ち受けは `:8080`（全インターフェース）で、認証と TLS は無い。受け取る値は `hello` の名前とプロトコル番号、`queue`、`move` の対局 ID と指し手の文字列。
- **クライアント**（`client.Run`、`shogello-random`）: 接続先のサーバが送るメッセージ（持ち石、手数上限、制限時間、相手の名前、指し手の列、合法手の一覧、棋譜のパス）。
- **読み込むファイル**: 棋譜（`shogello replay`、`shogello-arena --analyze`/`--verify`、`shogello-book`、`shogello-tsume`）、詰み問題の JSON Lines（`shogello tsume`）、定石の JSON（`book`）、序盤集（`--openings`）、`results.jsonl`（`shogello-stats`）、`record.json` と `docs/strength.md`（`tools/strength`）。他人から受け取ったファイルもありうる。
- **コマンドの引数**: 利用者自身が指定する。
- **外部コマンド**: `tools/strength` が `git` と `sysctl` を固定の引数で実行する。`tools/versus` は利用者が指定した版に `git` を実行し、`go build` して、その版のコードを利用者の権限で実行する（信頼できない版は指定しない）。`go test ./tools/ludii/` は、リポジトリ直下に `Ludii-1.3.14.jar`（Git 管理外）と `java` があると、`javac` と `java` でその jar を読み込んで実行する。
- **CI**（`.github/workflows/ci.yml`）: push のみ。fork からの pull request は検査しない。

## 信頼境界

- サーバと、接続してくるクライアント（誰でも接続でき、信頼しない）。
- クライアントと、接続先のサーバ（利用者が選ぶ）。
- コマンドと、読み込むファイルの中身（形式も中身も信頼しない）。
- 画面や表への出力と、そこに出るプレイヤー名（相手やファイルの作者が決める）。

## 今ある防御

- サーバ: 同時接続数の上限（既定 100）、hello と無通信の時間制限、1 手の時間制限、受信 1 メッセージ 64 KiB の上限、WebSocket に切り替える前の接続の読み込み時間制限（hello の時間制限と同じ値）、`websocket.Accept` の既定の Origin 確認、追いつけないクライアントの切断。
- サーバ: 指し手は解釈して正規の表記と一致し、合法なものだけを適用する。
- 保存: 対局 ID はサーバが乱数で作り、保存前に形式を確認する。ファイル名にプレイヤー名を使わない。棋譜は一時ファイルから置き換える。
- 棋譜の書き出し: 名前の改行を空白に置き換える。
- 名前の表示: `shogello-stats`、`shogello-arena --analyze`、`tools/strength` の表は `kifu.PrintableName`、`shogello` コマンド（`replay`、`tsume`、`play`、感想戦とエラー表示）は専用の関数 `printable` で、制御文字をそのまま出さない。
- クライアント: 受信 1 メッセージ 1 MiB の上限。持ち石が負、手数上限が 1 未満、指し手の列を再現できない、合法手の数がサーバと合わないか 0 のときは止める。
- CI: `permissions: contents: read`。

## 守るもの

- サーバを動かしている機械のファイルと、対局の記録（棋譜、`results.jsonl`）。
- サーバが対局を続けられること。
- 利用者の端末（制御文字で表示を操作されないこと）。
- 利用者の手元のファイル（出力先を誤って壊さないこと）。

## 対象外

- 認証、なりすまし（同じ名前を名乗ること）、通信の盗聴と改ざん。サーバは信頼できる網で使う前提。公開する場合は前段で守る。
- 利用者が自分の引数で指定した出力先の上書き。
- AI の強さや指し手の質。
