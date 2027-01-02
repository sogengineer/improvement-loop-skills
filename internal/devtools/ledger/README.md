# 台帳・予算・生成の道具（`loopctl dev ledger`・`budget`・`gen`）

性質の台帳・指摘の台帳の通過判定、複雑さの予算の数え方、文書の表の生成を、Python の道具から Go に写した置き場です。台帳のデータ（`tools/property-ledger`・`tools/findings-ledger`）と予算の表（`internal/devtools/budget/budget.json`）は正本のまま読みます。

## 置き場と入口

| 入口 | 置き場 | Python の元 |
|---|---|---|
| `loopctl dev ledger property verify --base <ref>` | `internal/devtools/ledger` | `property_ledger.py verify`（G1〜G7） |
| `loopctl dev ledger mutants run [--only 記号] [--ledger ファイル]` | 同上 | `property_mutants.py run`（M1） |
| `loopctl dev ledger findings verify --base <ref> [--ids … ｜ --body …] [--agent] [--known <ref>]` | 同上 | `findings_ledger.py verify`（FL0〜FL9） |
| `loopctl dev budget [--json] [--cutover]` | `internal/devtools/budget` | 新設（設計書 8.4・契約 6章） |
| `loopctl dev gen [--check]` | `internal/devtools/gen` | 新設（写しを確かめるテストの代わり） |

- 3つとも層を畳んだ平らな1パッケージです（L6 の道具と同じ形）。外と通信しない手順が大半で、4層の口の価値が小さいためです。外に触る所（git・テストの起動・base の版の起動）は、`Git`・`Exec`・`Runner` の小さな口に寄せ、試験は替え玉を使います。
- `cmd/loopctl/dev.go` の表（L6 の置き場）に、波2のまとめで `"budget": budget.Main`・`"gen": gen.Main`・`"ledger": ledger.Main` を足しました。

## 変異の当て先の毎回の確かめ

`mutanttarget_rules_test.go` が、このリポジトリの性質の変異（`core`・`root`）の当て先が1か所に見つかるかを確かめます。変異は流さず、外のコマンドも起こしません。`go test ./internal/devtools/...` に含まれるので、毎回の検査で回ります。当て先が外れると、性質の記号・変異の番号・ファイルが出ます。指摘の台帳の変異は、指摘の台帳の通過判定が見ます。

## Python と同じ判定になる確かめ方

| 確かめ | 中身 |
|---|---|
| 本物の台帳の写しに弱める変更を当てる | `ledger/legacy_parity_test.go`。追跡ファイルを一時のフォルダに写して履歴を作り、記載を消す・`min_cases` を減らす・skip を足す・記号の抜け・名前の作り直し・必須の検査を表から外す・仕様の定義を消す、などを1つずつ当て、Python と Go の問題の一覧が一字ずつ同じことを照らす。変更なしでは両方が合格する（143件の性質のテストを読めている） |
| 変異と指摘の台帳 | `ledger/legacy_mutants_parity_test.go`。半分にする関数とそのテスト1つの小さなリポジトリで、落ちる変異・生き残る変異・落とす文・当たらない `find`・種類の2件目などを流し、出力を照らす（一時のフォルダの名前と、Python の `py_compile` の文の字数の違いだけを均す） |
| Python に頼らない試験 | `ledger/ledger_test.go`。Go のテストを指す台帳で同じ弱める変更が止まること、変異が本物の `go test` で落ちること、指摘の台帳の判定を替え玉の `Runner` で試す。性質は rapid |

## 台帳の `test` の書き方

| 種類 | 書き方 | 切り替えの前後 |
|---|---|---|
| Python のテスト | `パス::クラス::関数` | 今。読みは `legacy_pyscan.go`・`legacy_pyevents.go`・`legacy_pyrun.go` |
| Go のテスト | `パス_test.go::TestXxx` | 切り替えの後。本体が記号の文字列を使う（Python の `check`・`mark` の呼び出しに当たる）・`t.Skip` 系を呼ばない・最上位の宣言の名前の個数が変わらない |
| 仕様 | `パス.cfg::性質の名` | 変わらない |

## 切り替えの1コミットで人が消す・入れる物

| 物 | 中身 |
|---|---|
| 消す | `ledger/legacy_*.go`（Python のテストの読みと起動）と、`gotest.go` の `languages()`・`mutants.go` の `runners()` の `pyLang{}`・`pyRunner{}` の2か所 |
| 入れる | 検査の表の U2・M1 のコマンドを `loopctl dev ledger …` に差し替える（G5 は `dev ledger` の語も受ける）。台帳の `test` を Go のテストの名前に差し替える |
| 数える | 予算の `python_files`・`python_calls` も、切り替えが済んだので既定で落とす条件に数える（`--cutover=false` は切り替えの前の見方） |

## 写さなかった所・違う所

| 所 | 理由 |
|---|---|
| Python の構文木（`ast`）で読む所 | Python が無くなるので、Python のテストの読みは行の走査の近似にした（文法の誤り `SyntaxError` は見つけられない。名前の束縛の数え方は近似だが、base と今の両方に同じ読み違いが出るので増減の比べは保たれる） |
| 検査の選び方（`check_plan.select`）の本体 | L6 の `checkplan` が持つ。G5 は、公開の関数 `checkplan.Selected` に1ファイルずつ渡し、M1 が選ばれるかを見る（写しは持たない） |
| G7・FL6（base の版も回す） | base の木を一時のフォルダに取り出し、base の版の `loopctl` で同じ判定を回す。道具のフォルダ（`internal/devtools/ledger`）が base と同じなら回さない |
| lint・不変条件の守り（`checks.json`） | 使う台帳が無いので、起こす部分を持たない。形の検査（FL1）は Python と同じに読み、守りに挙げられたら「回せない」と返す（黙って通さない）。要るときに起動を足す |
| 版・CHANGELOG | まとめのときに入れる決まりなので、この置き場では触らない |
