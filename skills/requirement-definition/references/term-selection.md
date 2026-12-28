# 言葉の選びの手順（reframe の写し）

要件定義の依頼文（`brief-requirements.md`）の `<!-- ここに term-selection.md を展開 -->` を、この下の `---` より下で置き換える。
要求票の枠（`request-card.md`）・要件定義書の枠（`requirements-doc.md`）に混ぜず新設した理由: 外から写した文で、許諾の表示を同じファイルに置く要があり、使うのも書く担当だけ（点検・改訂の担当は読まない）ため（決定 Q）。

出どころ: pstack 0.15.49 の skill `reframe`（`skills/reframe/SKILL.md`）。写した元の文（英語の原文のまま）:

- 7行目: Teach the operator the expert words for what they are building. Start from their own files, code and description, not a summary.
- 11行目: For each, give the word and its meaning in one plain sentence, the part of their description it names, one real project, paper or system that uses it that way, with a link, and what it lets them ask an agent for.
- 16行目: Open every link and confirm it uses the term that way. Cut any citation you can't confirm.

元から変えた点:

- 言葉の数を 8〜12 個から、5個まで・3個を目安にした。
- 目的を「作るものを変える言葉」から、「受け入れの条件を1つ足すか、検査できる形に言い直す言葉」に絞った。
- 入力を、利用者のファイル・コード・説明から、要求票と人の要求の原文だけにした。
- 隣の分野（元の2）・言わなかったこと（元の3）・言い直しの手順（元の4）・問題の候補の並べ方は写さない。
- 出典は全部の言葉でなく、意味が条件の字面を決める言葉だけ開く（1テーマ5本まで）。
- 外へ出す問いの限りと、出典を開けないときに言葉を落とす扱い・工程が終わらなかったときの記録を足した。
- 日本語にした。

許諾（pstack 0.15.49 の `LICENSE` の全文。訳さない）:

```text
MIT License

Copyright (c) 2026 Lauren Tan

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## 言葉の選びの手順

要件定義書を書く前に、この手順を終える。人の要求が日常の言葉で書いた性質（止まらない・待つ・失わない など）に当たる専門の言葉を選び、受け入れの条件に使うための手順。

1. 読むもの: 要求票と、要求票の「出どころ」が人のときだけ、そこに書かれた人の要求のファイル。この手順が終わるまで、事実票・コード・吟味の結果・決定の記録を読まない（読んだ後では、語をコードから拾ったのか、この手順から来たのかを分けられないため）。
2. 挟むかを決める。挟むのは、人の要求が守ってほしい性質を日常の言葉で書いているときだけ。次のどれかに当たれば挟まない。
   - 出どころが AI だけの要求票（人の要求の原文が無い）。
   - 要求がすでにその分野の言葉で書かれている。
   - 話が実装の細部（名前の写し方など）だけ。
   挟まないときは、どれに当たるかを理由として1行書き、3〜6を飛ばす。
3. 挟むときは、性質ごとに専門の言葉の候補を挙げ、それぞれ「受け入れの条件を1つ足す」か「今の言い方を検査できる形に言い直す」かを1文で言えるものだけを残す。
   - 残すのは5個まで、3個を目安にする。6個以上残ったら、条件を変える大きさの順に5個にする。
   - 言えるものが3個に満たないときは、その数のまま選ぶ。数を埋めるために、条件を変えない言葉を足さない。
4. 言葉の意味が条件の字面を決める言葉だけ、出典（仕様・標準・その分野の一次の文書）を1本開き、その言葉をその意味で使っていることを確かめる。
   - 開く出典は1テーマで合わせて5本まで。
   - 開けない・その意味で使っていない・確かめられない出典は削り、その言葉も落とす。
   - 外のページを開くことがこの依頼文の決まりや環境で許されていないとき・通信が切れたときも、開けなかったものとして同じに落とし、要件定義は止めずに進める。
   - 落とした言葉は、落とした理由（開けなかった・その意味で使っていない・確かめられない）とともに節「言葉の選び」に残す。
5. 外へ出す問い（検索の語・開く URL）に入れてよいのは、専門の言葉と一般の語だけ。
   - 要求票・人の要求・要件定義書・コード・PR の文、プロジェクト・リポジトリの名前、パス、利用者の名前は入れない。
   - 読むだけにし、投稿・送信・ログイン・費用の要る所は使わない。
6. 選んだ言葉は、要件定義書の受け入れの条件の文に使い、要件定義書の末尾の節「言葉の選び」に残す（書き方は要件定義書の枠の「言葉の選びの書き方」）。
7. この手順を終えられないまま要件定義に進むとき（道具が失敗した・時間が足りない など）は、要件定義を止めず、節「言葉の選び」に「工程が終わらなかった（理由）」と書く。止まり・やり直しは要件定義の段の今の扱いに従う。
