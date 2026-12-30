# Loop Board の Mac アプリ

改善ループの画面を、ブラウザでなくアプリの窓で出します。窓を閉じても、メニューバーの件数と通知が動き続けます。

## 入れ方

macOS 13 以上で、次の2行を流します。組み立て済みのアプリが `~/Applications/Loop Board.app` に入ります。

```sh
npm install -g improvement-loop
loopctl setup
```

対象のリポジトリで `loopctl init` を流したときは、そこで入っているので要りません。

初めて窓を出したときに、ループのフォルダを選ぶ窓（指定がまだ無いとき）と、通知の許可の求めが出ます。

## 上げ方

動いているランナーを止めてから、次の1行を流します。アプリが開いたままなら、終了してから開き直します。

```sh
npm install -g improvement-loop@latest && loopctl setup
```

## 外し方

1. メニューの「ログイン時に開く」を外してから、アプリを終了します。
2. `~/Applications/Loop Board.app` を削除します。
3. 記録も消すときは `~/.local/state/improvement-loop/app.log` を削除します。
4. 覚えた窓の位置も消すときは `defaults delete io.github.sogengineer.loop-board` を流します。
5. Approve の記録も消すときは `~/.local/state/improvement-loop/board.jsonl` を削除します。

ループのフォルダの指定（`~/.config/improvement-loop/board.json`）は、ブラウザ版と共通なので残ります。

## できること

- 画面を窓で見て、答え・指示・再開を送る
- 「マージと完了」で PR を Approve し、draft を外し、マージする（マージの前に Mac の本人確認が出ます）
- 「マージと完了」で、手元の MP4 を解説動画として PR の本文に付ける・差し替える・外す（`gh` の 2.99.0 以上が要ります）
- メニューバーと Dock に、あなたの対応待ちの数を出す
- メニューバーの一覧から、要求やマージ待ちを開く
- あなたの対応待ち・ループの停止・PR ができたことを通知する
- 「ファイル」の「ループのフォルダを足す…」で、並べるループを増やす
- ログイン時に開く（窓も出ます）
- 窓の位置と大きさを覚える

うまく動かないときは、上の記録を見ます。

## ソースから組む

アプリを直した人が、組んで試すときの手順です。Mac と Go の toolchain が要ります。画面をまだ組み立てていなければ、動いている Docker も要ります。

```sh
packaging/build
tar -xzf dist/improvement-loop-*-darwin-arm64.tgz -C dist
open dist/package/"Loop Board.app"
```

Intel の Mac では、`arm64` を `x64` に読み替えます。入っているアプリが開いていると、そちらが前に出るので、先に終了します。`~/Applications` に置くときは、最後の行の代わりに `dist/package/bin/loopctl setup` を流します。
