---
name: implement-with-evidence
description: "書けた設計書（要件定義書と事実票を土台にしたもの）を、テーマごとに別の git worktree で実装させ、起こした側が check・build を自分で再実行し、エビデンス付きの PR を出す。PR は要件定義書を参照し、実装の担当にはコメントの決まり（references/comment-policy.md）を守らせる。Use when user says '設計書どおりに実装して PR を出して', 'エビデンス付きの PR', 'テーマごとに worktree で実装', または [[improvement-loop]] の「4. 実装」「6. 完了条件の再実行」「7. PR とエビデンス」。差分の独立したレビューは [[diff-second-opinion]]、設計書を書くのは [[improvement-design]]。"
---

# 実装とエビデンス

| 役割 | 誰が | 雛形 | 出力 |
|---|---|---|---|
| 実装 | サブエージェント（テーマごとに1人。別のファイル群なら並列） | `references/brief-impl.md` | worktree のコミット、`<reports-dir>/r<N>-impl-<theme>.md`・`-shots/` |
| スライスの実装（設計がテーマを2つ以上のスライスに分けたとき） | サブエージェント（スライスごとに1人。先行を持たず触るファイルが重ならなければ並列） | `references/brief-impl-slice.md` | スライスの worktree のコミット、`<reports-dir>/r<N>-slice-impl-<theme>--<slice>.md` |
| check・build の再実行 | 起こした側 | なし | `<reports-dir>/r<N>-check-<theme>.log` |
| PR の本文 | 起こした側 | `references/pr-body.md`（書き方は `references/pr-writing-rules.md`） | PR |
| エビデンスのコメント | 起こした側 | `references/pr-evidence-comment.md` | PR のコメント |
| 確認の記録のページ | 起こした側 | `references/evidence-page.html` | `<evidence-host>` のページ |

## このスキルが使う値

[[improvement-loop]] から呼ばれたときは、司令塔が `config.yaml` とその周の記録から埋めて渡す。単体で使うときは「単体のとき」の列に従う（「聞く」は利用者に聞く。空にしない値は、聞いても無ければ起こさずに止める）。

| 値 | 中身 | 単体のとき |
|---|---|---|
| `<project-dir>` | 対象のリポジトリの本体のチェックアウトの絶対パス（worktree の起点・コメントの決まりの写し先） | 聞く。空にしない |
| `<repo>` | GitHub の owner/リポジトリ名（`gh pr create --repo`） | 聞く。空にしない |
| `<main-branch>` | PR の向き先 | 既定 `main` |
| `<reports-dir>` | 設計書 `design/r<N>-<theme>.md`・要件定義書 `r<N>-requirements-<theme>.md`・事実票 `r<N>-facts-<theme>.md`・もとの要求票 `r<N>-request-<request-id>.md` の置き場で、報告の出力先 | 聞く。空にしない |
| `<N>` | 周回番号 | 既定 `1`。利用者が「n 周目」と言ったときは、記録の番号の付け方（`r0` から始まるなど）によらず n にする |
| `<theme>`・`<branch>` | テーマの短い名前（ファイル名・worktree 名）と、そのブランチ名（例: `feature/<theme>`） | 聞く。空にしない |
| `<worktrees-dir>`・`<worktree-prefix>` | 実装用の git worktree の親と、ディレクトリ名の接頭辞 | 聞く。空にしない |
| `<agents-file>`・`<decisions-file>` | プロジェクトの作業指示・設計判断の記録 | 聞く。無ければ「なし」 |
| `<requirements-dir>` | プロジェクトの要件の置き場（要件定義書の要件を反映する先） | 聞く。無ければ「なし」（反映せず、PR 本文に要件を載せる） |
| `<check-command>`・`<build-command>` | lint・整形・型・テストを1回で通すコマンドと、本番と同じ構成のビルド | 聞く。空にしない |
| `<test-command>` | 単一のテストをファイルと名前で絞って回す形（`<file>`・`<name>` は担当が埋める） | 聞く。空にしない |
| `<max-fix-attempts>` | check・build が落ちたときに直す上限の回数 | 既定 `3` |
| `<comment-policy-file>` | コメントの決まり（`references/comment-policy.md` を担当が読める場所に写したもの）の絶対パス | 聞く。無ければ写してから使う |
| `<verify>` | アプリを利用者のように動かして確かめるスキルのパス | 動かせるものが無ければ `none` |
| `<ui-paths-regex>`・`<ui-principles-file>` | 画面のファイルの正規表現と、画面の設計原則の写し（[[ui-audit]] の「原則の写し」） | 画面が無ければ「なし」 |
| `<decision-ids>` | このテーマに予約した決定の記号 | 「予約なし」（新しい決定を足さない） |
| `<read-first-files>` | 設計書が挙げる以外に読ませたいファイル | 「なし」 |
| `<user-persona>` | PR 本文の「誰の困りごとか」の目線 | 聞く。既定「アプリの利用者」 |
| `<evidence-host>` | 確認の記録のページを置く場所 | 空（PR コメントだけ。画像の書き方は `references/pr-evidence-comment.md` の末尾） |
| `<pr-number>`・`<pr-list>`・`<commit>` | PR の番号・周の PR の一覧・確かめたコミット | PR を出した後に埋める |
| `<shot-before>`・`<shot-after>` | 画面の前後の画像のファイル名 | 「未添付（理由）」と保存先のファイル名 |

実装の依頼文と PR はテーマの要件定義書（`<reports-dir>/r<N>-requirements-<theme>.md`）の受け入れの条件を参照する。単体で要件定義書が無いときは次のとおり。

- 依頼文の該当の行の後ろに「（要件定義書は無い。受け入れの条件は、依頼の本文に書かれたものを使う。要件の置き場への反映はしない）」と書き足す。
- PR 本文の要件定義書の行は「なし（要件定義書なし）」と書く。依頼の本文にも受け入れの条件が無ければ、PR 本文の受け入れの条件は「なし」とし、アウトカムを確かめた手段だけを書く。

## 手順

1. テーマごとに `<project-dir>` で `git fetch` し、`origin/<main-branch>` の最新から別の worktree（`<worktrees-dir>/<worktree-prefix><theme>`、ブランチ `<branch>`）を作り、依存を入れる。
2. 下の「依頼文の作り方」で `references/brief-impl.md` から依頼文を作り、実装の担当を起こす（別のファイル群なら並列）。
   - 決定の記号は予約した `<decision-ids>` だけを使わせる。
   - `<requirements-dir>` が「なし」でなければ、要件定義書の機能の要件と受け入れの条件を置き場へ反映する変更を、同じブランチに含めさせる（足すだけ。既存の要件の文は変えさせない）。
3. 担当の報告を読み、止めた食い違い・未確認の点を直すか持ち越すかを決める。受け入れの条件の結果（`満たす`／`満たさない（理由）`／`未確認（理由）`）は次のとおり扱う。
   - `満たさない（理由）` の行がある: PR を出さず、担当に戻して直させる（`<max-fix-attempts>` 回まで）。それでも残れば PR を出さずに止め、満たさない条件と一緒に記録する（ループでは `中断（受け入れの条件を満たさない）`。単体では利用者に報告する）。
   - `未確認（理由）` の行がある: 起こした側が確かめるか、PR 本文に「未確認（理由）」のまま書く（PR は出す）。
   - 報告に `requirements_defect`（受け入れの条件そのものが事実と矛盾して満たせない、という申告）がある: PR を出さず、`満たさない` とは別に扱う。ループでは、そのテーマで初めての申告なら要件定義の改訂 → 設計 → 実装の順に1回だけ戻し、2回目は `見送り（要件の誤り）` にする。単体では申告の内容（どの条件・なぜ・根拠の行）を利用者に報告し、要件定義書を直してから実装をやり直す。
4. 差分の独立したレビューを取る（ループでは [[diff-second-opinion]] の1周と、中以上が出たときの指摘敵対・修正・再レビュー）。単体で取らないときは、PR 本文とエビデンスの第二意見の節を「実施せず」と書く。
5. `<check-command>` と `<build-command>` を起こした側が自分で再実行し、出力を `<reports-dir>/r<N>-check-<theme>.log` に保存する。担当の「通った」の報告で代えない。
6. push して PR を作る。本文は `references/pr-body.md` の枠に、`references/pr-writing-rules.md` の書き方で、対象のリポジトリの外の一時フォルダのファイルに書く。同じファイルの「仕上げ方」の順に仕上げてから `gh pr create --repo <repo> --body-file` で渡す（`--body` に表や改行を入れると、ガードのフックが連結とみなして通さない）。
7. PR に `references/pr-evidence-comment.md` の形でエビデンスを貼る（必須）。代表の証拠1つは本文の動作確認に置く。ループではエビデンスをコメントにせず本文の末尾に畳む（枠の先頭のコメント）。コメントが許可されないときは、同じ内容を本文の末尾に足して `gh pr edit --body-file` で渡す。
   - 画面を変えたら、前後のスクリーンショットをヘッドレスのブラウザで撮り、`<evidence-host>` に `references/evidence-page.html` の形で置いてリンクを貼る。

マージはこのスキルではしない（ループでの自動マージの条件は [[improvement-loop]] の `references/loop-procedure.md` の「7. PR とエビデンス」）。

## コメントの決まり

基準は `references/comment-policy.md`（正本）。担当は `<project-dir>` で動くので、プロジェクトの中に写したもの（例: `<project-dir>/.claude/comment-policy.md`）を `<comment-policy-file>` として渡す。ガードのプラグイン `improvement-loop-guards` は同じ文の写しを同梱し、コードの編集時に文脈として渡す。

## 依頼文の作り方

担当が知っているのは依頼文の中身だけ。このスキルのファイル（`SKILL.md`・`references/`）を参照させない。

1. 雛形の `---` より下を写す（上は起こす側向けの説明）。
2. `<!-- ここに _common.md を展開 -->` の印を、`references/_common.md` の `## 共通の規約` の見出しと、下の表で ○ の付いた節だけで置き換える。先頭のコメント（最初の `-->` まで）は写さない。参照で済ませず、中身を写す。
3. 上の表の値を埋める。
   - 値が無く該当する情報も無い項目は「なし」と書く（括弧つきの既定があれば括弧の中も含めて書く）。
   - パスの値は絶対パスで書く。config や記録の相対パスのうち、リポジトリの中のファイル・ディレクトリ（`<agents-file>`・`<decisions-file>`・`<requirements-dir>` など）は、担当が作業する worktree を起点に直す（担当は worktree の差分を見て、そこに書くため）。それ以外は `<project-dir>` を起点に直す。
   - 値がバッククォート・改行を含むときや複数件あるときは、雛形の枠を囲むバッククォートを外し、1件ずつ箇条にして書く。
4. 残った起こす側向けの HTML コメント（`<!-- … -->`）を消す。
5. 未置換のプレースホルダーを確かめ、1件でも出たら渡さない: `grep -noE '<[A-Za-z][A-Za-z0-9-]*>' <依頼文のファイル> | grep -vE ':<(file|name|junit)>$'`（`<test-command>` の展開で残る `<file>`・`<name>`・`<junit>` は担当が埋める）。
   - 日本語の枠（`<要点1>` など）は目で確かめる。
   - HTML の雛形はタグも掛かるため、`&lt;…&gt;` の枠と、`src` の中の `<shot-before>`・`<shot-after>` を見る。

| 雛形 | 深刻度 | 確度と確かめた段 | 期待できるアウトカムの書き方 | 表の共通の列 | 判定と扱いの値 | 要件との判定 | 反証の強さ |
|---|---|---|---|---|---|---|---|
| `brief-impl.md` | | | ○ | | | ○ | |
| `brief-impl-slice.md` | | | ○ | | | ○ | |

## references

| ファイル | 中身 |
|---|---|
| `references/brief-impl.md` | 実装の担当への依頼文の雛形 |
| `references/brief-impl-slice.md` | スライス（テーマを分けた PR 1本の単位）の実装の担当への依頼文の雛形。共通の節は `brief-impl.md` から写す |
| `references/pr-body.md` | PR の本文の枠 |
| `references/pr-writing-rules.md` | PR 本文の書き方（写し。正本は [[pr-body-writing]] の `references/pr-writing-rules.md`） |
| `references/pr-evidence-comment.md` | エビデンスのコメントの枠 |
| `references/evidence-page.html` | 確認の記録のページの枠 |
| `references/comment-policy.md` | コメントの決まり（正本。ガードのプラグインの同梱は写し） |
| `references/_common.md` | 共通の規約の写し（このスキルが使う節だけ。正本は [[improvement-loop]] の `references/_common.md`） |
