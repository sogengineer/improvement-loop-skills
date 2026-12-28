---
name: pr-body-writing
description: "レビュアーに出す PR の本文を、背景を知らないエンジニアが「設計が正しいか」を判断できる形で書く。表を使わず、問いかけの見出しと短い箇条で並べ、修正の説明は As-is と To-be のシーケンス図を左右に並べる。書いたら、背景を知らない読み手役のサブエージェントに読ませて直し、日本語を推敲してから出す。Use when user says 'PR の本文を書いて', 'レビュー依頼の PR を書いて', 'PR の説明を書き直して'。改善ループの PR の本文の枠（要件・受け入れの条件・第二意見の項目）は [[implement-with-evidence]] の `references/pr-body.md` で、書き方はこのスキルと同じ文の写しを使う。"
---

# PR 本文の書き方

本文は起こした側が `references/pr-writing-rules.md` に従って書き、仕上げる。読み手役は PR の背景を渡さないサブエージェントにする。

## 手順

1. 差分・要件（チケット・要件定義書）・確認の結果を読み、`references/pr-writing-rules.md` に従って本文をファイルに書く。プロジェクトの PR のテンプレートの必須の項目は、末尾の `<details>` に畳んで残す。
2. 同じファイルの「仕上げ方」の順に、読み手役に読ませて直し、日本語を推敲し、崩れていないかを確かめる。外部のスキル（`clear-document-writing`・`yomiyasu`）が無くても止めず、同じ観点を自分で当てる。
3. リポジトリが指摘の台帳（`tools/findings-ledger/`）を持つとき、深刻度が高の指摘を直した PR は、台帳に項目を足し、末尾の必須の項目に「直した指摘（台帳の id）: <足した id。無ければ なし>」を書く。守りを載せられない場所（`tools`・`tests`・核の外）で直した高の指摘は台帳に載せず、「守りを載せられない場所の高の指摘:」の下に字下げして「指摘の名前: `パス`」を書く。出す前に `loopctl dev ledger findings verify --base origin/<base> --body <ファイル>` を回し、通らなければ出さない（ループの PR と同じ関門。決まりは決定 X）。
4. `gh pr create --body-file <ファイル>`（直すときは `gh pr edit --body-file <ファイル>`）で渡す。出した後、PR の画面で図が描かれていることを確かめる。

## references

| ファイル | 中身 |
|---|---|
| `references/pr-writing-rules.md` | 書き方の決まり（正本。節の順・修正前後の図・末尾に畳むもの・仕上げ方）。[[implement-with-evidence]] は写しを持つ |
