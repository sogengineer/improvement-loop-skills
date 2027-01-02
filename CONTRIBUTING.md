# 開発するとき

このスキル集そのものを直す人向けの決まり。使い方は [README](README.ja.md)、版ごとの変更は [CHANGELOG](CHANGELOG.md)。

エンジン・ランナー・記録・フック・検査の道具は、Go の実行ファイル `loopctl`（`cmd/loopctl`）1本です。リポジトリに Python のファイルはありません。

## リポジトリの構成

```text
.claude-plugin/                  プラグイン2つの一覧（marketplace.json）とスキル集のプラグイン（plugin.json）
skills/<name>/                   SKILL.md と references/（依頼文・雛形・共通の規約の写し）
skills/improvement-loop/board/   Loop Board の画面（TypeScript）
plugins/improvement-loop-guards/ ガードのフック（hooks/hooks.json・bin/ の包みと入れる口。判定は loopctl hook）
apps/desktop/                    Loop Board の Mac アプリ（別の Go のモジュール。土台は Wails 3・CGO なし）
cmd/loopctl/                     実行ファイルの入口（サブコマンドの表）
packaging/                       npm で配る物の組み立て（build）・入口と npm のページ（npm/）・入れた後の仕上げ（loopctl-setup）・版を出す手順（release）
internal/engine/                 エンジン（domain・application・infrastructure・interface の4層）
internal/record/                 追記だけの記録
internal/runner/                 ランナーと、状態の移りの仕様（spec/Runner.tla）
internal/board/                  Loop Board の画面のデータと、画面を組み立てて配る側（loopctl board）
internal/distribution/           導入のコマンド（init・request・setup）と、省いた --config の補い
internal/hooks/                  ガードのフックの判定（propertyguard・prpermission・commentpolicy・uiprinciples）
internal/devtools/               開発の道具（checkplan・tlacheck・lintrun・ledger・budget・gen）。各 README に場所と入口
internal/i18n/                   日本語と英語の組にした文（message）・機械の言語の見分け方（locale）・端末へ出す口（terminal）
internal/archrule/               層の向きと依存・日本語と英語の組の検査
internal/scenario/               要求から PR までを偽のエージェントで通す筋書きの試験
testdata/                        返答・フックなどの固めた見本
tools/                           検査の表（check-plan.json）・不安定なテストの隔離（flaky-quarantine.json）・性質の台帳（property-ledger/）・指摘の台帳（findings-ledger/）・TLA+ のコンテナ（tla/）・Go の lint（gorules/・golangci-lint.version・declscope.version）・用語集の語（glossary/）
```

## 直すときの決まり

- 新しく書く文書・依頼文・PR の本文は、[GLOSSARY.md](GLOSSARY.md) の言葉で書く。言葉を足す・変えるときは、先に GLOSSARY.md を直す。古い言い方は [AGENTS.md](AGENTS.md) の表にあり、コードの識別子と JSON のキーは lint（`tools/gorules`）が止める。
- README は英語の版（`README.md`・`packaging/npm/README.md`）と日本語の版（`README.ja.md`）を同じ PR で直す。`internal/devtools/gen` のテストは、4つの README の中身が控え（`internal/devtools/gen/testdata/readme_pair.sha256`）と違うと落ちる。両方の版を合わせてから `go test ./internal/devtools/gen -run TestReadmeVersionsStayInStep -update` で控えを書き直す（版のバッジの番号だけの変更では落ちない）。訳が合っているかはテストで分からないので、レビューで見る。
- 人に見せる文は、日本語と英語の組で書く（`internal/i18n/domain/message` の `message.New`。誤りは `message.Errorf`）。どちらの言語で出すかは、端末や画面に出す所で決める。両方に対応した所は `internal/archrule/bilingual_test.go` の `bilingualPlaces` にあり、そこに日本語だけの文があるとテストが落ちる。新しく対応した所は、この一覧に足す。訳が合っているかはテストで分からないので、レビューで見る。
- 各スキルが単体で動くよう、共有する文はスキルごとに写して持つ。文を直すときは正本を直し、写しを正本と同じ文にそろえる（一覧は下の「写しと正本」）。
- ほかのリポジトリから写した文は、写しのファイルの `---` より上に、元の著作権の表示と許諾の文全文・出どころ（版と元の場所）・元から変えた点を置く。下の「写しと正本」の表（内の正本どうし）には載せない。例: `skills/requirement-definition/references/term-selection.md`
- コメントは、まず消す。残すのは知らずに直すと壊れる理由だけで、Go は `// WHY: <こうしないと何が起きるか>` の1行・100字まで。言い直しと文書の番号（決定・契約・設計書・指摘・PR・段階）は書かない（lint の comment-why と comment-no-refs が止める）。lint の抑制（`//nolint`）は書かない（数は予算で0）。
- 新しい構造物（型・API・設定・テーブル）を足すときは、先に同じ形の既存の物を探す。新設を選ぶなら、その理由を「新設:」などの札を付けず理由の文として新設側のコメントに書く。
- 層の決まり: domain は外と通信しない。application は手順だけで、外には口を介して触る。向きと依存は `go test ./internal/archrule` と gorules の層の規則が止める。
- Go は 1.21 で書く（`go.mod`）。外のライブラリは `.golangci.yml` の depguard が許す一覧の物だけで、数は予算（`loopctl dev budget`）に上限がある。
- 配布では、変えたほうのプラグインの `version` を上げる（スキル集は `.claude-plugin/plugin.json`、フックは `plugins/improvement-loop-guards/.claude-plugin/plugin.json`）。上げないと利用者に更新が届かない。npm のパッケージの版はスキル集の版と同じなので、`loopctl`・アプリ・`packaging/` だけを変えたときも、スキル集の版を上げる。

## 版を上げる PR の決まり

版の記録は、ルートの `CHANGELOG.md` の先頭に、下の4つの見出しの節で足す。GitHub の Release（タグ `v<版>` ごとに1つ）の本文は、この節から作る。

- PR の本文にも、同じ中身で「リリースノート」の節を書く。次の4つの見出しで、使う人に向けて短く書く。
  - この版で変わること
  - 上げるときにすること
  - 互換（古い記録・設定）
  - 詳しく（手順書へのリンク）
- 作る側の手順・古い記録との互換の細目は、リリースノートではなく手順書に書く（導入と更新の互換は [`setup.md`](skills/improvement-loop/references/setup.md) の「スキル集を更新するとき」）。
- マージの後は、続けて main の先頭で `packaging/release` を流す。npm に5つの版（本体と、OS ごとの4つ）を公開し、GitHub の Release を作る。Mac・動いている Docker・`gh` の認証・npm のログインが要る。npm の本人確認が出るので、人が自分の端末で流す。途中で止まったら、流し直せば続きから進む。ガードの版を上げたときは、流すまでの間、新しく入れる人の `loopctl init` が版の違いで止まる。

## テスト

リポジトリのルートで下を回す。依存は Go の toolchain だけで、サブコマンドの一覧は `go run ./cmd/loopctl dev`。

```bash
go build ./...
go vet ./...
go test ./...
go run ./cmd/loopctl dev gen --check
```

- `go test ./...` は、ガードのフック・開発の道具・層の検査・通しの筋書きの試験を含む。
- `loopctl dev gen --check` は、契約（`loopctl contract`）から作る文書の表（差し込み口で囲んだ所）が最新かを確かめる（文書には HTML コメントの `gen:` 始まりの差し込み口だけを置く）。用語集のデータ（`tools/glossary/terms.json`）と GLOSSARY.md の表の食い違いも見る。古ければ `loopctl dev gen` で書き直す。
- `apps/desktop/` は別のモジュールなので、上の4つには入らない。そのフォルダで `CGO_ENABLED=0 go test -tags purego,production ./...` を流す（検査の表の A1）。
- 変更が文書だけのときも、下の「検査の選び方」の表の検査 IA・QF・B1 は毎回回る。

### 検査の選び方

差分に要る検査だけを選んで回すときは、リポジトリのルートで次を使う。

| 流すもの | 中身 |
|---|---|
| `go run ./cmd/loopctl dev checkplan plan --base main` | 選んだ検査の一覧だけ。先頭の「回す／回さない」の表は PR の本文に貼れる |
| `go run ./cmd/loopctl dev checkplan run --base main` | 選んで回す。`--all` で全部、`--no-skip` で前の結果を使わずに全部 |
| `go run ./cmd/loopctl dev checkplan verify --base main` | 表に行の無いファイルが差分にあれば落ちる（検査 IA） |
| `go run ./cmd/loopctl dev checkplan heavy` | 重い検査ごとの流す基準（表から導く。写しを持たない） |
| `go run ./cmd/loopctl dev checkplan times` | 検査ごとの時間の中央値と最大（`runs.jsonl` から） |
| `go run ./cmd/loopctl dev checkplan inputs [--files]` | 前に通った検査を省くための入力（単位ごとの数と、導けなかった所） |
| `go run ./cmd/loopctl dev checkplan lint` | 入力と引き金の表が合っているか |
| `go run ./cmd/loopctl dev checkplan quarantine <verify｜detect｜add>` | 不安定なテストの隔離 |

- 検査の表は `tools/check-plan.json`。検査のコマンドも選び方も、この表が正本で、文書に写さない。新しいファイルを足すときは、そのファイルの型と回す検査の行を表の `groups` と `table` に足す。
- `--stage check｜pr`（既定は `pr`）の `check` は、変異（M1・L9）を外す。変異は PR の前に1回だけ回す。ループで使うときは、設定の `check-command` に `loopctl dev checkplan run --base <main-branch> --stage check` を、`pre-pr-check-command` に `--stage pr` の形を書く。差分が0件のときは判定できないので、すべて回す。
- 表に行の無いファイルが差分にあると、毎回最初に回る検査 IA が名指しして落ちる。IA の次の QF は、不安定なテストの隔離の上限を確かめる。どちらも1秒かからない。
- すべて回すのは、`--all`・merge-base が無い・差分が0件・表の「すべて回す」の組（`P`・`UNMATCHED`・`DEP`・`BALL`）に当たるときだけ。組 `P` の行は、選び方と省く決まりの口を変えたときに全部を回すための物で、絞るなら人が書き換える。
- 重い検査（表の `timing` の `heavy`。T1・M1・L9・L7・L6・L5・D1）は、差分が表の組の行か引き金に当たるときだけ選ばれ、夜にまとめては回さない。目標の分を超えた検査は「消す・まとめる」の候補として出るだけで、時間で検査を落とすことはしない。

前に通ったときと入力が同じ検査は、前の結果を使う。入力は、作業ツリー（無視されていない新しいファイルを含む）・index・HEAD の木のハッシュ・merge-base・道具の版・結果を変えうる環境変数・検査のコマンドの定義で、Chrome を使う検査は Chrome の版も入れる。省く決まりの口が変わったときの指紋は、`go list -deps` で導いた devtools の Go のファイルから作る。控えは `git rev-parse --git-common-dir` の下（コミットしない。worktree で共有）に置き、使ってから14日を過ぎた控えと、`runs.jsonl` の5000行より前は消える。T1 は仕様ごとに入力を導く。M1 は、台帳の性質が指す Go のテストの入力をまだ導けないので、毎回流す（迷ったら流す）。最後の表に、省いた検査と流した検査が並ぶ。Docker で組む D1 は使い回さない。

不安定なテスト（同じ木で落ちて、後で通ったテスト）は、`tools/flaky-quarantine.json` に記録して隔離する。上限は件数5・14日（仮の値）。`quarantine detect` が `runs.jsonl` から出し、`quarantine add --check <検査> --test <テストの名> --request <直す要求の見出し>` が上限の内なら足す。上限を超えるときは足さずに終了コード1で終わるので、検査を落としたままエスカレーションする。隔離を外すのは、その要求が閉じたとき（記載を消す）。

検査が落ちたときのエージェントへの依頼文には、`checkplan run` の出力の「## 落ちた検査」にある検査が全部入る。長いときは検査ごとに均等に切り、どの検査も違反の行を残す。この節が無い出力は、出力全体の抜粋になる。字の形は `internal/devtools/checkplan/testdata/failures.txt` が正本で、道具とエンジンの試験が同じ見本を読むので、字を変えるときは両方を直す。

### Go の lint

Go のファイル（`.go`・`go.mod`）か Go の lint（`tools/gorules/`・`.golangci.yml`）を変えたときは、検査 GO1 を回す。コマンドは検査の表の GO1 と同じで、次の6本。

```bash
(cd tools/gorules && go test -race ./...)
go run ./cmd/loopctl dev lintrun golangci samples
go run ./cmd/loopctl dev lintrun golangci run
go run ./cmd/loopctl dev lintrun declscope samples
go run ./cmd/loopctl dev lintrun declscope run
(cd tools/gorules && go run . -root ../..)
```

- 自前の lint（`tools/gorules`）は、配るバイナリと別のモジュールで、標準ライブラリだけで読む。違反は `ファイル:行: [規則名] 直し方` の形で出る。
- 既製の検査は golangci-lint（版は `tools/golangci-lint.version` に固定。導入には Go 1.26 以上が要る）。使ってよい依存の一覧は `.golangci.yml` の depguard で、自前の lint も同じ一覧を読む。OS 別のファイルを読むため、どちらも darwin・linux・windows の3つの OS で回る。`samples` は規則ごとの見本（止める見本・通す見本）の試験で、`run` はリポジトリ全体への lint。
- 宣言をファイルに閉じる lint の declscope（版は `tools/declscope.version`、設定は `.declscope.yaml`）も同じ3つの OS で回る。baseline は置かない。別のファイルから使う非公開の宣言は、使う側へ動かすか、本当に共有の物だけ `//declscope:shared` を書く。
- 実装の差分は、上の GO1 の6本に加えて、予算（`go run ./cmd/loopctl dev budget`。`--cutover` は既定で数える）も通す。上限は人だけが上げる。

#### lint の規則の台帳

lint の規則は、本物の不具合を止めた物だけを入れる。台帳は `tools/gorules/origins.json` で、規則ごとに次の欄を書く。

| 欄 | 中身 |
|---|---|
| `rule` | 規則の名 |
| `commit` | 元の不具合が入っていたコミット |
| `fixed` | その不具合を直したコミット |
| `file` | 規則が鳴るファイル |
| `note` | 元の不具合の形（言葉で） |

`tools/gorules/origins_test.go` が、規則が `commit` と `fixed` の親でその `file` に鳴り、`fixed` で鳴りやむことを確かめる。直した不具合と別の誤りで鳴る記載・台帳に無い規則は落ちる。元の不具合が無い規則、元のコミットが公開の前の履歴にしか無い規則、golangci-lint の設定の自前の禁止の規則は、`tools/gorules/no-origin.json` に理由を書く（公開の前の物は、不具合の形も書く）。このファイルは性質の守りが守る物で、足せるのはオーナーだけ（思いつきの規則を入れない）。

#### ループの直しのガード（lint の規則）

重大な指摘の直しを lint の規則で守るときは、設定に `harness.guard-lint-command`（lint のコマンド）と `harness.guard-lint-paths`（lint の規則と設定を置く場所の並び）を書く。エンジンが、直す前の中身に場所だけ直した後の物を重ねて規則が鳴ること、直した後の中身で通ることを2回ずつ確かめる。設定の書き方と受けない条件は [setup.md](skills/improvement-loop/references/setup.md) の `harness.guard-lint-command`・`harness.guard-lint-paths` の行。このリポジトリでは、場所は `tools/gorules` と `.golangci.yml` で、元の不具合のコミットは上の台帳に書く。

### 仕様（TLA+）

ランナーの状態の移りの仕様は `internal/runner/spec/Runner.tla` と、横の `Runner.cfg`（大きさと、確かめる不変条件・性質）。変えたとき、または検査の口（`internal/devtools/tlacheck/`・`tools/tla/`）を変えたときは、Docker が動く機械で次を回す。要るのは Docker だけで、Java は要らない。

```bash
go run ./cmd/loopctl dev tlacheck
go run ./cmd/loopctl dev tlacheck --spec internal/runner/spec/Runner.tla   # 仕様を絞る
```

`.cfg` に書いた大きさの中の全状態を調べ、合否と調べた状態の数を出す。検査の表では T1 として、仕様・コンテナの定義・検査の口が差分にあるときだけ選ばれる。仕様は1本で300行までが予算の上限。

### テストの書き方

- 実時間を読むのは時計のパッケージだけ（gorules の clock 規則）。テストは偽の時計で回し、眠らない。待つときは、決まった出来事（ファイル・プロセスの終わり・パイプ）を待つ。
- 状態の移りや順序が絡む所は、種を固定した乱択の生成（プロパティテスト。`pgregory.net/rapid`）で確かめる。仕様の性質は TLA+ の不変条件と全状態の検査に置く。
- 新しい性質のテストのファイル名に `property`・`replay` を入れると、性質の守りが守る物になる（下の「守るファイルと人のマージ」）。守りたい性質を足すときだけ付け、rapid を使うだけのテストは `*_rules_test.go` などの名前にする。

## 性質の台帳

直したバグを、恒久的な性質の検査で止める。性質は、種を固定した乱択の生成で確かめるプロパティテスト（仕様の性質は TLA+ の不変条件と全状態の検査）。どの性質を守っているかは `tools/property-ledger/` の台帳に書き、黙って弱められないように、毎回の検査で台帳そのものを確かめる。言葉は [GLOSSARY.md](GLOSSARY.md) の「性質」「性質の台帳」「変異」。道具の場所と入口は [`internal/devtools/ledger/README.md`](internal/devtools/ledger/README.md)。

| 場所 | 中身 |
|---|---|
| `tools/property-ledger/<区分>.json` | 台帳。区分ごとに1ファイルで、`{"properties": [記載, ...]}`。記載の欄は `id`・`claim`（1文）・`kind`（`core`・`root`・`tla`）・`test`・`min_cases`・`guards`（直しの入ったファイル）・`origin`（バグの形を言葉で。レビューの記号や件数は書かない） |
| `tools/property-ledger/retired.json` | 引退。`{"retired": [{"id", "reason"}]}`。外す理由を書くのは人だけ。引退は通過判定では止めない（理由が書かれていれば通る）。止めるのは、ループの設定の `irreversible-paths-regex` に台帳のフォルダを含めることで、台帳・引退の記録に触れた PR は必ず人のマージになる（下の「守るファイルと人のマージ」） |
| `tools/property-ledger/mutants/<区分>.json` | 変異。`{"mutants": [{"id", "file", "find", "replace"}]}`。台帳とは分け、エージェントも直してよい（組み直しで当て先が外れるため） |

`test` の書き方は2つ。

| 種類 | 書き方 |
|---|---|
| Go のテスト | `パス_test.go::TestXxx`。例: `internal/devtools/checkplan/ledger_property_test.go::TestLedgerPImpact01` |
| 仕様 | `パス.cfg::性質の名`。例: `internal/runner/spec/Runner.cfg::KeepsRecord` |

性質を足すときは、台帳に記載を足し、その性質を戻すと落ちる変異を `mutants/` に足す。記号は、テストの性質は `P-…`、仕様の性質は `T-…`。Go のテストは、本体が記号の文字列を使い（`t.Log("P-IMPACT-01")` など）、既存のテストを呼んでよい。テストのファイルの名前は `*propert*_test.go` か `*replay*_test.go`。`guards` と変異の `file` は、リポジトリの中の相対パスだけ（絶対パス・`..`・外へ出るシンボリックリンクは断る）。

毎回の通過判定は `go run ./cmd/loopctl dev ledger property verify --base <base>`（検査 U2 に入っていて、どの組でも回る）。

| 記号 | 確かめること |
|---|---|
| G1 | 形が正しく、記号が重複せず、`P-…`・`T-…` の型で、パスがリポジトリの中の相対パス |
| G2 | base の記載が残り、`claim`・`test`・`kind`・`guards` は同じで、`min_cases` は減らない（`retired.json` に無い限り） |
| G3 | テストが実在し、`TestXxx(t *testing.T)` の形で、`t.Skip` 系を呼ばず、本体が記号の文字列を使う。base にある最上位の宣言の名前ごとの個数が変わらない（新しい名前の追加だけ通す） |
| G4 | テストのファイルの名前が守りの型に合う |
| G5 | `tools/check-plan.json` の全組が U1・U2 を回し、U2 がこの判定を含み、M1 が `pr_only` で決めた組に入る。性質のテスト・`guards`・変異の `file`・台帳が変わったとき、PR の場面で M1 が選ばれる（組の `globs` で外せない。選ぶかは `checkplan.Selected` に聞く）。U1・U2・M1 のコマンドと、それを回す組の項目は、base と字が同じ（変えるのは人だけ） |
| G6 | tla の記載は、`.cfg` の `INVARIANT`・`PROPERTY` の行に性質の名があり（`SPECIFICATION` の名は性質として受けない）、`.tla` のコメントを除いた本文に定義があり、`CHECK_DEADLOCK FALSE` が無く、base にある定義の本文（コメントと空白を除いた字）が変わっていない（新しい定義の追加は通す） |
| G7 | 判定の権威は base（merge-base）の版。base の木を一時のフォルダに取り出し、base の版の `loopctl` で同じ判定を回して、両方の合格を要る。道具のフォルダ（`internal/devtools/ledger`）が base と同じなら回さない。取り出しの誤りは「台帳が無い」と扱わず落とす |

台帳の通過判定を回す道具（`internal/devtools/ledger/**`）は検査の表の組 PRP で、変えると U1・U2・M1・F1 が選ばれる。

変異（M1）は `go run ./cmd/loopctl dev ledger mutants run --stage pr [--only 記号] [--ledger ファイル]`。守りのファイルの写しに変異を1つ当て、その性質のテスト（`go test -run`）を回して、テストの失敗（`--- FAIL:`）で落ちることを確かめる。生き残った変異・当て先の外れ（`find` が1回だけ当たらない）・`guards` の外のファイルへの変異・`replace` に `panic`・`t.Fatal`・`os.Exit` など落とす文を含むもの・変異で Go の文法を通らなくなるもの・ビルドの失敗やパニックでの落ち（assert の失敗でない落ち）は不合格。関数をまとめる・名前を変えると、当て先の `find` の字が外れるので、今のコードに合わせて直す（変異の意味は変えない）。check の場面では回らず（`--stage check` は飛ばす）、PR の前の場面で1回回る。tla の性質は変異を置かず、M1 は tla の記載を飛ばす。

### 守るファイルと人のマージ

フック（`loopctl hook property-guard`。判定は `internal/hooks/propertyguard`）が止めるのは、リポジトリの相対パスで決めた次のファイルだけで、同じ名前の別の場所のファイルは止めない。

| 種類 | ファイル | 扱い |
|---|---|---|
| 全部断る | 台帳の通過判定・変異・設定の口: `internal/devtools/ledger/` の `verify.go`・`plan.go`・`property.go`・`mutants.go`・`main.go`。検査の選び方: `internal/devtools/checkplan/` の `select.go`・`table.go`。サブコマンドの表 `cmd/loopctl/dev.go` | 人だけが変える |
| 全部断る | `tools/property-ledger/retired.json`・`tools/findings-ledger/kinds.json`・`tools/findings-ledger/checks.json`・`tools/gorules/no-origin.json`・`internal/devtools/budget/budget.json`・`internal/engine/interface/contractcli/testdata/contract.json` | 人だけが変える |
| 全部断る | フックの配り方: `plugins/improvement-loop-guards/hooks/hooks.json`・`plugins/improvement-loop-guards/bin/loopctl-hook`・`plugins/improvement-loop-guards/bin/install`。エージェント CLI の設定 `.claude/settings*.json` | 人だけが変える |
| 全部断る（今は無い名前） | Python の頃の `tools/property_ledger.py`・`tools/property_mutants.py`・`tools/check_plan.py`・`skills/improvement-loop/loopctl/tests/property_kit.py`・`.../run_parallel.py`・`plugins/improvement-loop-guards/hooks/property-guard.py` | 同じ名前で置かれても断る |
| 検査の表 | `tools/check-plan.json` | U1・U2・M1 のコマンドと、それを回す組の項目を変えない編集だけ通す |
| 台帳 | `tools/property-ledger/<区分>.json` | 既存の記載が `id` ごとに字のまま残っていれば、どの位置への追加も通す |
| 性質のテスト | 名前が `*propert*_test.go`・`*replay*_test.go` の Go のファイル | 既存の定義を変えない追加だけ通す。base にある最上位の名前の再代入・再定義・書き換えは断る |
| 仕様 | `internal/runner/spec/` の `.cfg`・`.tla` | `.cfg` は `INVARIANT`・`PROPERTY` の行への名前の追加だけ（`CONSTRAINT`・`SYMMETRY`・定数・状態を絞る指定の追加・変更は断る）。既存の `.tla` は、base にある定義の本文が字のまま残っていれば新しい定義の追加を通す |

Bash は、守りのファイルを指す字があり、読むだけの型（`cat`・`grep`・`ls`・`git diff` など。リダイレクト・`tee`・`sed -i`・`cp`・`mv` を含まないもの）でも、通過判定・検査の選び方の読み取り（`loopctl dev checkplan`（`quarantine` を除く）・`loopctl dev tlacheck`・`loopctl dev ledger property verify`・`ledger mutants run`・`ledger findings verify`）や `go test` でもないコマンドは断る。人が変えるには、人が自分の端末・エディタで直す（フックはエージェントのセッションにだけかかる）か、人が `LOOP_PROPERTY_EDIT=1` を付けて起こした対話のセッションで直す。

フックはエージェントのセッションにだけかかり、シェルを持つエージェントは本気で抜けうる。台帳・引退の記録・検査の口・フック・仕様に触れた PR を必ず人のマージにするため、ループの設定の `irreversible-paths-regex` に次の型を入れる（設定はリポジトリの外にあるので、人が入れる）。

```text
^tools/property-ledger/|^tools/findings-ledger/(kinds|checks)\.json$|^tools/check-plan\.json$|^tools/gorules/no-origin\.json$|^internal/devtools/(ledger/(verify|plan|property|mutants|main)|checkplan/(select|table))\.go$|^internal/devtools/budget/budget\.json$|^cmd/loopctl/dev\.go$|^internal/engine/interface/contractcli/testdata/contract\.json$|^plugins/improvement-loop-guards/(hooks/hooks\.json|bin/(loopctl-hook|install))$|^internal/runner/spec/[^/]+\.(cfg|tla)$|(^|/)[a-z0-9_]*(propert|replay)[a-z0-9_]*_test\.go$
```

引退（`retired.json` への追加）は通過判定では止めず、この設定による人のマージで止める。

## 指摘の台帳

レビューで出て直した深刻度が高の指摘は、`tools/findings-ledger/entries/<出どころ>.json`（`{"findings": [...]}`）に1件ずつ載せる。

| 欄 | 中身 |
|---|---|
| `id` | `F-…`（例 `F-PR100-01`）。重ならない |
| `kind` | `tools/findings-ledger/kinds.json` の種類。無ければ人が定義（`id`・`name`・`definition`）を足してから使う（種類の一覧は人だけが変える） |
| `severity` | `高` だけ |
| `origin` | `{"pr": 番号}` か `{"loop": {"round": 周, "theme": テーマ}}` |
| `location`・`summary` | 場所の並びと、穴の形の要約 |
| `guards` | `{"id", "scope"}` の並び。id は性質の台帳の id か `<パス>::<クラス>::<関数>` の形。`scope` は `site`（その箇所）か `kind`（種類ごと） |
| `revert` | その箇所の直しを戻す変異 `{"file", "find", "replace"}` の並び。base の項目で変えてよいのはこの欄だけ |

`revert` の file は `location` に挙げた直しの場所のファイルにし、`location` のどのファイルにも変異を当てる。テスト・台帳・通過判定・変異の道具のファイルは数えない。同じ種類のほかの項目と同じ変異（file・find・replace が同じ）は断る。lint・不変条件の守りは、人が `tools/findings-ledger/checks.json` に登録する形（`checks.json` も人だけが変える）だが、起こす部分はまだ無い。形の検査（FL1）は読み、守りに挙げられたら「回せない」と返す（黙って通さない）。要るときに起動を足す。

通過判定は `go run ./cmd/loopctl dev ledger findings verify --base origin/main [--body <PR の本文のファイル>]`（検査 F1。PR の場面だけ回る）。守りはどれも直しを戻した変異で落ち、同じ種類の2件目からは、その種類の全項目の変異を落とす `kind` の守りが要る。PR の本文の必須の項目「直した指摘（台帳の id）」に、足した項目の id を並べる。判定の中身は FL0〜FL9 の記号で出る（base を取れる・形・base から消えない・本文との突き合わせ・変異で落ちる・種類ごとの守り・base の版でも通る・守りを載せられない場所・人だけが変えるファイル）。

守りを載せられない場所（変異の写しの外。画面・フックなど）の高の指摘は、台帳に載せない（載せると通過判定が FL7 で断る）。PR の本文の必須の項目「守りを載せられない場所の高の指摘」の下に、字下げした行で「指摘の名前: `直した場所のパス`」を書く。通過判定は、挙げた場所が本当に写しの外で、このブランチで変えた場所かを確かめる。守りは人がレビューで決める。ループのエージェントの差分は `--agent` で回し、`kinds.json`・`checks.json` を変えたら落とす（FL9）。

## 写しと正本

| 文 | 正本 | 写し |
|---|---|---|
| 共通の規約（深刻度・確度・表の列・判定の値・指摘の種類など） | 無い（各スキルの `references/_common.md` が同じ文を持つ。直すときは全部をそろえる） | 各スキルの `references/_common.md`（使う節だけ） |
| 判断の原則 | [Issue 32](https://github.com/sogengineer/improvement-loop-skills/issues/32) の本文（人だけが変える） | `internal/engine/infrastructure/templates/text/common.md` の「判断の原則」（要点だけ。Issue の見出しを変えたら、手でそろえる） |
| コメントの決まり | `skills/implement-with-evidence/references/comment-policy.md` | `plugins/improvement-loop-guards/hooks/comment-policy.md`（フックが読む） |
| 突き合わせの表の雛形 | `skills/design-review/references/review-summary.md` | `skills/diff-second-opinion/references/review-summary.md` |
| 反証チェックの依頼文の雛形 | `skills/design-review/references/brief-review-skeptic.md` | `skills/diff-second-opinion/references/brief-review-skeptic.md`・`skills/design-revise/references/brief-review-skeptic.md` |
| 法務の依頼文の雛形 | `skills/design-review/references/brief-review-legal.md` | `skills/design-revise/references/brief-review-legal.md` |
| PR 本文の書き方 | `skills/pr-body-writing/references/pr-writing-rules.md` | `skills/implement-with-evidence/references/pr-writing-rules.md` |
| 要求票の形 | `skills/requirement-definition/references/request-card.md` | `skills/improvement-candidates/references/request-card.md`（事業・成長の施策の依頼文に写す） |
| ランナーが入れるガードの名と、禁止する操作の一覧 | `.claude-plugin/marketplace.json` の `name` と、`plugins/improvement-loop-guards/hooks/settings.example.json` の `permissions.deny` | `internal/engine/domain/guardsettings/wanted.go`（`loopctl` に入る。ずれると `go test` が落ちる） |
| 画面の設計原則 | `skills/ui-audit/references/ui-design-principles.md` | リポジトリの中には持たない。プロジェクトが1つ写して例外の節を書く |
| 良い画面の基準と実例・デザインシステムの点検の基準 | `skills/ui-audit/references/ux-criteria.md`・`ux-examples.html`・`design-system-checks.md` | 写さない。起こす側が絶対パスで渡す |

ステップの表・通過判定の値・記録の行の種類は、契約（`go run ./cmd/loopctl contract`）が正本で、文書の表は `loopctl dev gen` が作る。手で写さない。
