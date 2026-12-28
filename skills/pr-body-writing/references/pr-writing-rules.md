# レビュアーに出す PR 本文の書き方

読み手は、背景を知らないエンジニア。本文は、その人が「設計が正しいか」を判断できるように書く。コードの細部の説明は中心にしない（コードは AI が生成していて、差分で読める）。

## 書き方の決まり

- 要点だけを書く。量を増やさない。
- 表を使わない（読み手の認知負荷が高い）。入れ子の箇条書きと、です・ます調の短い文で書く。1項目は1〜2文にする。
- 見出しは問いかけの平易な言葉にし、下の「節の順」に並べる。
- 具体的な場面で例示する（例:「A 社の全権の管理者が、B 社の管理者の権限を外せてしまいます」）。
- 用語・コード名は、初出で一言説明する（例:「冪等キー（同じ依頼を2回送っても1回分として扱うための識別子）」）。
- 大事な点と小さめの点を分ける（「特に大事な点」「小さめの点」のように、見出しか箇条を分ける）。
- 「採らなかった案」の節は書かない。
- 図は Mermaid（フローチャート・シーケンス図）で描いてよい。

## 節の順

1. `## そもそもこの PR は何か`: 何を直す・足す PR か。誰の、どの場面の困りごとか。読み手が知らない前提の仕組みを数行で説明する。
2. `## 何が起きていたか`: 現象を、具体的な場面と数値の例で書く。原因は1〜2項目。
3. `## どう直したか`: 設計の要点。修正の説明は、下の「修正前後の図」を置き、図の下に設計の判断を箇条で書く。
4. `## 何が変わり、何が変わらないか`: 「変わること」「変わらないこと」の箇条に分ける。ほかの PR で直すことがあれば、別の箇条にする。
5. `## レビューで見てほしいこと`: 番号付きで書く。各項目に、問いの中身（例つき）と、「私は〜と考えます。〜ためです」の1行を添える。判断の材料が無いものには、考えを作らない。
   - 載せるのは、レビュアーに判断してほしいものだけにする。3項目までを目安にし、読み手の判断が変わらない細かい点は落とす。
   - 1項目は、問いの見出しと、箇条2つ（事実を1〜2文、私の考えを1文）に収める。経緯・確かめていないこと・運用の手順を並べて長くしない。
6. `## 動作確認`: 結果を1〜2文で先に書く。修正前後の違いは、場面ごとに「修正前」「修正後」の箇条で書く。画像は残す。

マージや配備の順番など、読み手が操作で気をつけることがあれば、5. の前に節を足してよい。

枠（テンプレート）が、畳む欄の外に置く節と details 要素に畳む節を決めているときは、枠に従う。畳んだ節の中も、この順に並べる。

`## レビューで見てほしいこと` の1項目の例:

```markdown
1. 残高がマイナスになるのを許してよいか
   - 残高が足りるかは、ロックを取らずに読んだ値で判断します。読んだ後に別の処理が残高を減らすと、送金後にマイナスになることがあります。
   - 私は許してよいと考えます。防ぐには送金の間ずっとロックを持つ必要があり、その間ほかの更新が止まるためです。
```

## 修正前後の図

左に As-is（修正前）、右に To-be（修正後）のシーケンス図を並べる。HTML の表は配置のためだけに使う。

- `<td>` の直後と `</td>` の直前に空行が無いと、GitHub は Mermaid を図として描かない。
- 何もしないと、表は中身の幅まで縮み、図が左に寄って小さく描かれる。`width` の指定だけでは広がらない。見出しのセルに、改行しない空白（`&nbsp;` を105個）を `<br>` の後に1行置いて、列の幅を確保する。
- 直した結果、影響を受けない人・場面（例: 退職者を飛ばす修正なら、同じ会社の在籍中の人）も図に入れ、修正が効く範囲を見せる。

````markdown
<table width="100%">
<tr><th width="50%">As-is（修正前）<br>&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;</th><th width="50%">To-be（修正後）<br>&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;</th></tr>
<tr>
<td width="50%" valign="top">

```mermaid
sequenceDiagram
  participant B as バッチ
  participant DB as 残高（DB）
  participant A as 別の処理
  B->>DB: 最初に読む（10,000円）
  A->>DB: 入金を反映する（15,000円）
  B->>DB: 10,000 − 1,000 = 9,000円で上書き
  Note over DB: 入金の5,000円が消える
```

</td>
<td width="50%" valign="top">

```mermaid
sequenceDiagram
  participant B as バッチ
  participant DB as 残高（DB）
  participant A as 別の処理
  A->>DB: 入金を反映する（15,000円）
  B->>DB: 今の値から1,000円引く
  Note over DB: 14,000円。入金は消えない
```

</td>
</tr>
</table>
````

## 末尾に畳むもの

ログ・CI の結果・変更したファイルの一覧・テンプレートが求める必須の項目は、本文の末尾の `<details><summary>…</summary>` に畳む。`<summary>` の行の後と `</details>` の前にも空行を置く（無いと、中の Markdown が描かれない）。枠が畳むと決めた節も、同じ形で畳む。

## 仕上げ方

本文は対象のリポジトリの外の一時フォルダにファイルで書き、次の順に仕上げてから `gh pr create --body-file <ファイル>`（直すときは `gh pr edit --body-file <ファイル>`）で渡す。

1. 読み手役に読ませて直す。外部のスキル `clear-document-writing`（例: `lucidoc:clear-document-writing`）が入っていれば、それで読み手を決めて構成を整え、読み手役に読ませて直す。入っていなければ、同じことを自分で行う。
   - 読み手役のサブエージェントを1人起こし、本文のファイルと差分だけを渡す（書いた側の説明・会話の経緯は渡さない）。
   - 聞くのは3つ。この PR が何を直し、どう直したかを3行で言えるか。設計が正しいかを判断するのに足りない情報は何か。説明なしに出てきた用語・読み飛ばした箇所はどこか。
   - 答えが本文の意図とずれた箇所と、足りないと言われた箇所だけを直す。直すために量を増やさない。
2. 日本語を推敲する。外部のスキル `yomiyasu` が入っていれば、それで推敲し、lint・diff・verify まで通す。入っていなければ、同じ観点（不自然な言い回し・曖昧な主述関係・不要な装飾）を自分で当てる。
   - `yomiyasu` は対象のリポジトリの外（本文を書いた一時フォルダ）で動かすか、`run --stdin` で渡す。リポジトリの中で動かすと、記録のフォルダ（`.yomiyasu/`）がリポジトリにできるため。
3. 推敲で崩れていないかを確かめる。
   - 表が残っていない（`|` で始まる行が無い。配置のための `<table>` は除く）。
   - Mermaid の図が描ける（GitHub のプレビューか、PR を出した後の画面で確かめる）。
   - 推敲の前と比べて、画像の数が減っていない。
