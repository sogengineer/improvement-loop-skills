# improvement-loop

[English](README.md) | 日本語

困りごとを置いておくと、AI が「選ぶ、確かめる、作る、PR を出す」まで無人で進める、Claude Code のスキル集です。

日本語と英語で使えます。ループが出す言葉は設定で決まり（`loopctl init --lang ja`）、AI が PR と問いを書くのは、その1つの言語だけです。Loop Board の表示の言語は、これとは別に選べます。詳しい文書は日本語だけです。

```sh
npm install -g improvement-loop
cd <対象のリポジトリ>
loopctl init
loopctl runner
```

- 要るもの: Node.js 18 以上・書き込める GitHub のリポジトリ・Claude Code・GitHub CLI（gh）・Mac か Linux（arm64・x64）
- 使い方: https://github.com/sogengineer/improvement-loop-skills/blob/main/README.ja.md
