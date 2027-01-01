# ループの導入（一度だけ行うこと）

改善ループを自分のプロジェクトに入れる人が、設定を作り、1周目を手で回して、無人で回し続けるまでの手順。次のステップ・通過判定・再開はエンジン（Go の実行ファイル `loopctl`。コードは `internal/engine`）が決め、ランナー（`loopctl runner`）がエージェントを起こして回す。エージェントがステップの中で従う細則は、ステップごとの依頼文の雛形（`internal/engine/infrastructure/templates/text/`）と各スキルの `references/` にある。

## 導入に要るもの

| 要るもの | 用途 |
|---|---|
| Claude Code | オーケストレータが要求整理・吟味・要件定義・調査・設計・実装を委譲する。ガードのフックと設定の例は、Claude Code のフック（`PreToolUse`）の形式で書いてある。エージェントを起こす CLI は `harness.runner.command` でほかの物に替えられるが、ガードが効くかを確かめるので `claude` は要る |
| 定時に起動する手段（任意） | エージェント CLI の定時実行、または OS のスケジューラ（登録は手順5） |
| 別系統のレビュー用 CLI（任意。例: codex） | 独立レビュー（コードの差分に1回）。起動のコマンドは `config.yaml` の `second-opinion-command` に書く。使用量の上限で終わったときと返答が無かったときの代わりの席は `second-opinion-fallback`（既定 `fable`）。使えないときの扱いは表の下 |
| `gh`（GitHub CLI）の認証と、PR を作る権限 | エンジンが出し口（`publish-command`、無ければ付属のスクリプト）を通して行う push・draft の PR の作成。エージェントは打たない。`discussion-issues: true` にするなら、Issue を立てる・コメントする・閉じる権限も |
| 対象のリポジトリの check と build のコマンド | 完了条件。エンジンが、レビューの前と受け入れの前に回す。`loopctl init` が候補を出す |
| proofsniff プラグインと Docker（任意） | 設計のステップの形式検証（下の「形式検証（任意）」）。無くてもループは回る |
| Node.js 18 以上（npm） | `npm install -g improvement-loop` で、この機械用に組み立て済みの `loopctl`（エンジン・ランナー・ガードのフックの判定）と、Mac なら Loop Board のアプリを取ってくる。Go は要らない。Node の版を切り替えて使う人は、入れた版のときだけ `loopctl` が見つかるので、ほかの版のフォルダでは `npx improvement-loop <コマンド>` と打つ。npm を使わないときは、下の「ほかの入れ方」 |
| Docker とネットワーク（Loop Board をブラウザで見るときだけ） | 画面のファイルは Docker で組み立てる（初回とプラグインを更新した後の最初の起動。数分。Node は要らない）。Mac のアプリには組み立て済みの画面が入っているので要らない。起こし方は下の「Loop Board を起こす」 |

別系統のレビュー用 CLI が使えないとき:

- オーケストレータが、設計・実装のエージェント（別のセッション）に独立レビューを頼む。
- 設計とコードの突き合わせの表に独立性を「同モデル別セッション」と書き、PR に「別系統でない」と書き、切り替えたことを報告に書く。
- `auto-merge` のマージの条件（受け入れの条件がすべて確かめられた・中以上の指摘が残っていない など）は変わらない。独立レビューが別系統かどうかは、条件に入っていない。

別系統のレビュー用 CLI が使用量の上限で終わったとき・返答が無かったとき（コードの差分の独立レビュー。ステップ `review`）:

- エンジンが、同じ独立レビューを代わりの席で起こし直す。使用量の上限とつながらずに終わったときは待たずに起こす。返答が無いのは、起動できない・0以外の終了・空か読めない返事（`loop-result` の囲みが無い・JSON のオブジェクトとして読めない）・時間切れ・つながらない・操作を断られて返答が空、のどれか。読めても欄や値が決まりに合わない返事は返答ありで、席を替えず同じ席でやり直す。席は `second-opinion-fallback`（`roles` と同じモデルの名前。書かなければ `fable`）。起こすコマンドは `harness.runner.by-role` のキー `second-opinion-fallback`（無ければ `harness.runner.command`）。claude 互換のコマンド（`claude`、または `harness.runner.claude-compatible` に書いた名前）なら、エンジンが `--model <席>` を足し（コマンドに書いてあれば重ねない）、返答はファイルに書かせる。effort は足さないので、決めたいときはこのキーに書く（例: `'claude -p --effort medium'`）。互換と書いていないラッパーにはエンジンが足せないので、`harness.runner.command` がそのラッパーなら、このキーにモデルと effort を書いたコマンドを足す（例: `'/path/to/wrapper --effort medium --model fable'`。書かないと代わりの席が既定のモデルで起きる）。`harness.runner.command` と違う、互換と書いていないラッパーで起こす代わりの席は、返答を標準出力に出す。
- 代えた1本で、その差分の独立レビューの1周と数える。代えたことは記録の行・突き合わせと PR の本文（独立性は「同モデル別セッション」）に出る。
- 代わりの席へ移る返答なしは、使用量の上限と同じく試行に数えない。代わりの席も返答が無ければ代わりの席で起こし直し、試行の上限で人に上がる。次の回と、人が「もう一度」を選んだ後は、別系統の CLI の席から始まる。
- 代わりの席も上限で終わったら、上限が明けるまでループ全体が待ち（代わりの席は司令塔と同じアカウントのため）、明けたら別系統の CLI から起こし直す。代わりの席で動いた後に原因を調べるエージェントが上限で終わったときも同じ。
- 代えたと記録するのは、代わりの席で独立レビューのエージェントが実際に起きたときだけ。突き合わせと PR の本文は、席の名前（大文字小文字は問わない）と「同モデル別セッション」（「同モデル・別セッション」のような中点は許す）を、打ち消さずに書けば通る。
- `second-opinion-fallback` を空文字か `none` にすると代えず、別系統の CLI の上限が明けるまでループ全体が待ち、返答が無いときは同じ席を起こし直して試行の上限で人に上がる。代わりの席を起こすコマンドが `second-opinion-command` と同じ CLI のとき（`second-opinion-command` を書かず、独立レビューを司令塔と同じ CLI で起こすときを含む）も、代えても同じ上限に当たるので代えずに待つ。同じ CLI かは、`env`・`nice`・`timeout`・`stdbuf`・`nohup`・`command`・`exec` の前置き（`--signal KILL`・`--unset=FOO`・`-oL` のような長い形・離した形・続けた形の引数、`NAME=値`、`env -S '…'` の中身）と実行ファイルの場所を剥がした名前で比べる。前置きに分からない引数があれば、比べられないので代えずに待つ。ほかのラッパーはその名前のまま比べる。代えないつもりで `false` と書くと、断らずに `false` という名前のモデルを渡すので、`none` と書く。

## 導入の手順

導入者がやるのは、入れて設定を作り（手順1）、1周目を手で回して結果を確かめ（手順4）、無人で回す（手順5）こと。手順2と3は `loopctl init` とランナーが自動で行うので、中身を知りたいときだけ読む。

各スキルの SKILL.md と `references/`、ガードのフックの中の `<名前>` は、`config.yaml` のキー `名前` の値を指す（例: `<repo>` は `repo` の値）。「スキル集」はこのスキルを含むリポジトリ（`improvement-loop-skills`）を、「対象のリポジトリ（プロジェクト）」はループを入れる先を指す。

### 1. 入れて、設定を作る

```text
npm install -g improvement-loop
cd /path/to/my-app
loopctl init
```

`loopctl init` は、対象のリポジトリを読んで設定の案を見せ、1回だけ確かめてから作る。`n` と答えると、準備・検査・ビルドのコマンドを書き直せる。

| 順 | すること |
|---|---|
| 確かめる | git のリポジトリか、origin が GitHub か、`gh` でつながっていて書き込めるか、`claude` があるか、前のループのランナーが動いていないか。足りなければ、何も作らずに直し方を出して止まる |
| 仕上げ（要るときだけ） | Claude Code にスキル集のプラグインを入れ、`loopctl` を版ごとの場所（`${LOOP_BIN_HOME:-${XDG_DATA_HOME:-$HOME/.local/share}/improvement-loop-guards}/<ガードの版>/loopctl`）に写し、Mac なら `~/Applications/Loop Board.app` を置く。フックとアプリは、そこの `loopctl` を使う。後から1つで流すときは `loopctl setup` |
| 決まりのファイルを置く | 手順3 |
| ループのフォルダを作る | `~/agent-reports/<リポジトリの名>-<番号>/` に、設定 `config.yaml` と、要求の受け箱 `requests/` を作る。ループの記録・設定の写し・ロックは、始めた後にその下の `harness/` にできる |
| 場所を覚える | 対象のリポジトリの git の設定（`.git/config` の `improvement-loop.config`）に、`config.yaml` の場所を書く。コミットされない。対象のリポジトリの中で打つ `loopctl runner` などは、`--config` を省くとここから引く |
| 画面に並べる | 利用者の設定のファイル（下の「Loop Board を起こす」）の `loops` に、`~/agent-reports` を足す |

コマンドの候補は、リポジトリの根のファイルから選ぶ。lock のファイルから準備、`Makefile` と `package.json` の `check`・`ci`・`lint`・`test` などから検査、`build` からビルドを決める。どちらも無ければ、言語ごとの決まった形（Go・Rust・Python・Ruby・Java・Swift）を出す。

| 旗 | 中身 |
|---|---|
| `--yes` | 聞かずに作る |
| `--check`・`--build`・`--prepare` | 候補の代わりに使うコマンド |
| `--from <config.yaml>` | 引き継ぐ設定を名指しする |
| `--lang ja`・`--lang en` | ループが出す言葉（端末の文・問い・PR の本文など）の言語。設定の `language` に残る。付けなければ、前のループの言語を引き継ぐ。前のループが無ければこの機械の言語で、日本語のほかは英語になる。機械の言語は、`LC_ALL`、Mac の OS の言語の設定、`LC_MESSAGES`、`LANG` の順に見る |

全部の周が終わった後は、もう一度 `loopctl init` を流して次のループを作る。前の設定の値とコメントを引き継ぎ、ループのフォルダだけを新しくする。リポジトリを動かした後や、別の場所の clone で流すと、`project-dir` などの場所も今の物に替わる。途中のループがあっても作れる。前のループは残り、これからの `loopctl runner` は新しい方を回す。

#### 作った設定を見直す

`config.yaml` は、`loopctl runner` を初めて流すまでなら書き換えてよい。流した後は、始めたときの写しで回るので効かない。秘密情報は書かない。全部のキーは [`config.example.yaml`](config.example.yaml) に、必須の値の意味は下の「一度だけ決める値」にある。

`loopctl init` が書かない値は、書かないままでも回る。次の値は、書くほど要求の採否と設計がプロジェクトに合う。

| キー | 書くこと |
|---|---|
| `product-summary` | GitHub の説明文が入っている。誰が何のために使うか、扱うデータの性質まで書くと、調べる話題が絞れる |
| `user-persona`・`core-value` | 誰の困りごとか、事業の核は何か |
| `impact-axes` | 要求のインパクトを見る軸と、軸ごとの問い。例の3軸（事業／買う人・見守る人の満足／使う人の使いやすさ）を、対象のプロジェクトの言葉に置き換える（例: 家族の家計簿アプリなら、買う人・見守る人は「家計を預かる人の満足」、使う人は「記録する人の入力のしやすさ」）。軸は2〜4個。1人のエージェントが全部の軸で採点するので、増やすと採点の表が増える。空にすると、「事業の核」「利用者の困りごと」の2軸で吟味する（`core-value`・`user-persona` は軸の名前に入れず、問いの中で使う。`core-value` も空なら、後者の1軸） |
| `test-command` | テストを1件だけ、ファイルと名前で絞って回す形 |
| `verify` | アプリを動かして確かめるスキルの場所。書くと、受け入れの条件を操作でも確かめる |
| `roles` | 役割に当てるモデル。空のままでも回る。実装と直しのエージェントだけを軽いモデルに寄せたいときは、`implementer` に書く（空なら `planner-implementer` と同じ）。check・build はエンジンがレビューの前に回し、落ちたら落ちた所だけを実装のエージェントに戻すので、品質はそこで担保する |
| `rounds`・`themes-per-round` | 回す量。何周で止めるかと、1周のテーマ数の上限 |
| `discussion-issues` | 書かない（`false`）。エンジンは要求ごとの Issue の操作を扱わないので、`true` にしても Issue は立たず、`gh issue` の操作の確認を省くだけになる。Issue の本文とコメントは、リポジトリを読める人の全員に見える |

### 2. ガードのフックを入れる（ランナーが自動で入れる）

フックはスキル集の別のプラグイン `improvement-loop-guards` にあり、Claude Code のフックの形式で書いてある。判定は `loopctl hook <名前>`（`comment-policy`・`pr-permission`・`property-guard`・`ui-principles`）が行い、登録（`hooks/hooks.json`）は薄い包み `bin/loopctl-hook` を呼ぶ。入れないと、マージ・Issue の操作がエージェント CLI の既定の確認に回り、無人では確認に答える人がいないまま止まる。エージェントによるマージと draft の解除を断るフックと、性質の台帳を守るフックも効かない。

人が手で入れる手順は無い。手順4の `loopctl runner` が、起動のたびに、ステップを回す前の事前点検の最初に同じことを行う。ループを回せる前提（検査の表か `check-command`）が無いときも、この点検が断る。

| 項目 | 中身 |
|---|---|
| 書く先 | 対象のリポジトリの本体のチェックアウトの根の `.claude/settings.local.json`。`project-dir` が worktree でも、本体の根を `git rev-parse --git-common-dir` で求めて書く（親の `GIT_DIR` などの git の場所の変数は外して呼ぶ）。Claude Code は、worktree で起動したときも本体の根のこのファイルを読むので、そのリポジトリのすべての worktree で効く（前提は下の「効く前提」）。書く前に、本体の `.git/info/exclude` に `/.claude/settings.local.json` を足してコミットから外し、`git check-ignore` で実際に除外されるかを確かめる。後の `!` の行や `.gitignore` の否定で取り消されていれば、書かずに止まる（その行を人が直す）。既に git が追跡していれば、書かずに止まる（外すかは人が決める）。ほかの人・ほかのプロジェクトには効かない |
| プラグイン | 対象のリポジトリでプラグインが効いていなければ、本体の根で `claude plugin install improvement-loop-guards@<マーケットプレイス> --scope local` を呼ぶ（`enabledPlugins` に真が入る）。呼ぶ直前に設定を読み直し、人が `false` にしていれば入れずに止まる。マーケットプレイスの名は `improvement-loop-skills` で、`loopctl` に入れてある。スキル集をマーケットプレイスから入れていないと、入れられずに止まる |
| 環境変数（`env`） | 下の表の値を `config.yaml` から埋めて足す。`ui-paths-regex`・`ui-principles-file` が空なら書かない（フックの既定が効く） |
| 止める操作（`permissions.deny`） | `loopctl` に入れてある一覧（`plugins/improvement-loop-guards/hooks/settings.example.json` の `permissions.deny` と同じ中身）を、`<main-branch>` を埋めて足す。秘密情報のファイル（`.env`・鍵・クラウドと `gh` の認証情報）の読み書き、素の force push、ブランチの削除、`<main-branch>` への push を止める。これらはフックが断らないので、止めるのは deny だけが担う |

足し方の決まり:

- 書く前に `config.yaml` の値を検める。文字列でない値（`false`・`{}`・`123`）がある、`project-dir`・`worktrees-dir` が空・相対パス・根（`/`）、区切り字やワイルドカードの字（`*` `?` `[` `]` `:`）を含む、`worktree-prefix` が空・`/` や区切り・ワイルドカードの字を含む、`repo` が `<owner>/<name>` の形でない、`main-branch` が git のブランチ名の決まり（`git check-ref-format --branch` が断る名前。例: `a..b`）に合わない、のどれかなら、何も書かずに止まる（`LOOP_ALLOWED_DIRS` が全フォルダに広がらないため）。
- 書く直前に設定を読み直し、足りない項目だけを足す。読んでから置き換えるまでにほかの書き手が書き換えたら、読み直してやり直す。ただし、最後の読み比べと置き換えの間の短い隙間に書かれた項目は消えうる（Claude Code はエンジンのロックを取らない）。一時のファイルは本体の `.git` の中に置く（落ちても git の管理対象に残らない）。`.claude` が `.git` と別のファイルシステムにあると置き換えに失敗し、元のファイルを残して止まる。エンジンどうしのロックは 30 秒まで待ち、取れなければ止まる（ほかのエンジンが持ったまま止まっていれば、そのエンジンを止めてから流し直す）。
- 同じ鍵が2回ある JSON は、どちらかを黙って採らず、読めないものとして止まる。
- 足すだけで、既存の項目は消さない。同じ値が既にある項目は「同じ値があった」と出す。
- 既存の値と食い違う項目は上書きせず、「食い違って足さなかった」と出す。直すなら人が設定を書き換えてから流し直す。
- 許す範囲の環境変数（`LOOP_ALLOWED_DIRS`・`LOOP_REPO`・`LOOP_ALLOW_MERGE`・`LOOP_ALLOW_ISSUES`）が食い違う（例: 前の版で `LOOP_ALLOWED_DIRS` が `/*:/p` のように広がっている）・`env` が物でないときは、入れず書かずに止まり、`直す: env.<鍵> を <値> にする` の行を出す。直すまで、ランナーはループ全体の予期せぬ停止を1枚出して回らない。
- `enabledPlugins` でこのプラグインを人が切っている（`false`）ときは、入れずに止める。何も書かないので、足すはずだった項目は「書かなかった」と出す。
- 何度流しても同じ結果になる。`config.yaml` の値を変えたら、ランナーを起こし直す（変えた値は食い違いとして出るので、人が古い値を消してから起こす）。
- 最後に、`project-dir` でプラグインが効くかを `claude plugin list --json` で確かめる。確かめられないと、ランナーはエージェントを起こさずに止まる（ガードが効かないまま黙って回り続けない）。

効く前提（エンジンは確かめない）:

- Claude Code が、worktree で起動したときに本体の根の `settings.local.json` を読む版（v2.1.211 以降）であること。Windows・本体の根がホームのフォルダ・本体の根や `.git`・`.claude` の持ち主が自分でないときは、Claude Code は起動したフォルダのファイルを読むので、worktree のエージェントには効かない。
- 確かめるのは、CLI が `project-dir` でプラグインを有効と答えることまで。フックが読み込めたか、worktree で起きたエージェントに効くかは確かめない。
- 確かめに使う CLI は `claude` に決まっている。`harness.runner.command` を別のエージェント CLI にしても、`claude` が無ければ止まり、`claude` があればガードを確かめた後にその CLI でエージェントを起こす（その CLI にフックが効くかは確かめない）。
- 対象のリポジトリがサブモジュール（共有の git の場所が `.git/modules/<名前>`）のときは、本体の根を求められずに止まる（対象外）。

ほかの保護ブランチ（`develop`・`release/*` など）を止めたいときは、同じ形の deny を人が足す。`gh pr merge` は `LOOP_ALLOW_MERGE` で決めるので、deny には書かない。deny の Bash の項目はコマンドの文字列で照らすため、`git -C . push` のような別の書き方には当たらない。その書き方はフックも確認を省かないので、既定の確認に回る（設定に allow があれば通る）。

フックのテストは、スキル集のルートで `go test ./internal/hooks/...`。

| `env` | 合わせる `config.yaml` の値 |
|---|---|
| `LOOP_ALLOWED_DIRS` | `<worktrees-dir>/<worktree-prefix>*:<project-dir>`（エンジンが埋める。コロンで区切った絶対パス。作業中のディレクトリがここに入らないと、Issue・マージの操作は確認に回る。`gh pr merge`・`gh issue` の操作だけは、操作の直後に `--repo <repo>` を1つだけ明示し、PR・Issue の URL を使わなければここの外でも許す） |
| `LOOP_REPO` | `repo` |
| `LOOP_ALLOW_MERGE` | `auto-merge: true` のときだけ `1`。`0` のままだとマージは確認に回る。`1` にすると、`gh pr merge` を引数（`--delete-branch` など）によらず許す。`auto-merge` とそろえる（食い違ったときの動きは下の「安全のための決まりと止め方」） |
| `LOOP_ALLOW_ISSUES` | `discussion-issues: true` のときだけ `1`（使わないなら `false` で `0`。手順1の「作った設定を見直す」）。`0` のままだと Issue の操作は確認に回り、無人では行われない（ループは Issue を書かずに先へ進む）。`1` にすると、`gh issue` の `create`・`comment`・`close`・`reopen`・`edit`・`list`・`view` の確認を省く（宛先の範囲は `gh pr` と同じ決まり）。`discussion-issues` とそろえる |
| `LOOP_UI_PATHS_REGEX` | `ui-paths-regex`（空なら書かない） |
| `LOOP_UI_PRINCIPLES_FILE` | `ui-principles-file`（手順3で置く原則の写し。空なら書かない）。既定は `<プロジェクトのルート>/.claude/ui-design-principles.md` |
| `LOOP_CODE_PATHS_REGEX` | 対応するキーは無く、エンジンは書かない。コメントの決まりを渡し、決まりの形でないコメントを警告するコードのファイルの正規表現。既定は `settings.example.json` の値。変えたいときは人が足す |

### 3. コメントと画面の決まりのファイル（`loopctl init` が置く）

サブエージェント（オーケストレータが作業を渡すエージェント）に読ませる決まりのファイルが2つある。対象のリポジトリの `.claude/` に同じ名のファイルがあれば、`loopctl init` はそれを使う。無ければ `~/agent-reports/<リポジトリの名>-rules/` に置き、`config.yaml` にその場所を書く。置いた物は上書きしないので、プロジェクトに合わせて書き換えてよい。

| ファイル | 設定のキー | 中身と決まり |
|---|---|---|
| `comment-policy.md` | `comment-policy-file` | コメントの決まり。実装の依頼文がこのファイルを先に読ませる。元は `implement-with-evidence` スキルの `references/comment-policy.md`。ガードのフック `loopctl hook comment-policy` は、プラグインに同梱した同じ文の写しを読む（この写しは読まない） |
| `ui-design-principles.md` | `ui-principles-file` | 画面の設計原則。フックとループの両方がこの1つの写しを読む（手順2の `LOOP_UI_PRINCIPLES_FILE` へは、ランナーが同じ値を足す）。元は `ui-audit` スキルの `references/ui-design-principles.md`。画面の無いプロジェクトでは使われない |

画面の原則の末尾にある「プロジェクトの例外」の節は、`loopctl init` がどれも「なし」にしてある。法令で消せない文言・決まっている見た目・原則の対象外の画面があれば、そこに書く。元のファイルを自分で写すときは、節の山かっこの語（`<画面>` など）をすべて、例外の文か「なし」に置き換える。`<画面>` が残っている間、フックは原則を渡さず警告だけを出す。

### 4. 1周目を手で回して確かめる

無人で回す前に、1周を最後まで動かして結果を見る。対象のリポジトリの中で打つ。

```text
loopctl request "読み取りに失敗したとき、理由が分からない"
loopctl runner
```

`loopctl request` は省いてよい（置かなければ、AI の要求だけで進む）。文の1行目が題、残りが本文になる。`loopctl runner` は、まだ始めていないループなら始めてから回す。

対象のリポジトリの中で打つときは、下の表の `--config <config>` を省ける。`loopctl board` だけは省けない。

| コマンド | 中身 |
|---|---|
| `loopctl start --config <config>` | 記録の頭に「ループの始まり」の行を書き、設定の写し（`<reports-dir>/harness/config.yaml`）を置く。1つのループにつき1回だけ。`loopctl runner` が自動で行うので、ふつうは打たない。終わったループや、行のある記録は始め直さず、新しい `reports-dir` で始める |
| `loopctl request --config <config> "<困りごと>"` | 要求の受け箱に1件置く。次の周が拾う。次の周が無いループには置かずに断る |
| `loopctl runner --config <config>` | ランナー。事前点検（検査の決め方の有無・手順2のガード）の後、エンジンに次を聞き、エージェントを起こし、返答を記録させる。人の答え待ちでも終わらずに待ち、全周が終わるか人が止めたときに終了コード 0 で終わる。途中で止めても、次の起動でエンジンが止まったステップから続きを返す。止めた後・ループ全体の予期せぬ停止の後は、下の `loopctl runner resume` で再開する |
| `loopctl status --config <config>` | 止めたか・ループ全体のエスカレーション・ランナーが動いているか・「あなたの対応待ち」の件数と、人が打つコマンド・レーンごとの状態（`--json` で機械向け） |
| `loopctl answer --config <config> --lane <レーン> --question <問い> --choice <選択肢> [--text <文>]` | 判断の問いへの答えを記録する |
| `loopctl steer --config <config> --lane <レーン> --text <文>` | 進行中の要求（テーマのレーン）に、追加の指定を1件足す。1回2,000字、1つのテーマに20件まで。動いているステップは止めず、次に起動するステップから効く。PR を公開している間と、公開が通った後と、人が PR の draft を外した後は送れない |
| `loopctl runner instruct --config <config> [--lane <レーン>] [--text <文>] <retry｜abandon｜halt>` | 人の指示。もう一度・このテーマをやめる・ループを止める。`--text` の文は記録に残り、もう一度（`retry`）の文は、そのテーマの後の依頼文すべてに「決まったこと」として載る |
| `loopctl runner resume --config <config>` | 止めたループ・ループ全体の予期せぬ停止・落ちたランナーの再開。ランナーが動いていなければ起こす。終わったループは再開しない |
| `loopctl board --config <config>` | 進み具合を見て、答えと指示を送る画面（下の「Loop Board を起こす」） |
| `loopctl metrics --config <config> [--round <周>]` | 記録から数字の表を出す |

`<名前>` を `config.yaml` の値に置き換えるのはエンジンで、導入者が依頼文の雛形を書き換える必要はない。ランナーの上限（エスカレーションの回数・リース・テーマの実行時間とトークンなど）は、`loopctl runner` の引数（既定の値は `loopctl runner --help` の使い方に出る）で変える。

ランナーがどのエージェントも起こすコマンドは `harness.runner.command`（既定 `claude -p`。役割ごとの `roles` のコマンドを含む）。エージェントの権限の扱いは、このコマンドに書く。`loopctl init` は `claude -p --permission-mode auto` と書く。素の `claude -p` は、何も許していない Claude Code では編集もコマンドも断られ、ステップが進まないため。`auto` では、操作を1つずつ Claude Code の分類の仕組みが見て、通すか断る。使える版とモデルは [Claude Code の説明](https://code.claude.com/docs/en/permission-modes)にある。利用者の設定で許しているなら、`claude -p` のままでよい。

ランナーは、claude 互換のコマンドにだけ、経過の出力（stream-json）と役割のモデルを足す（effort は足さない。決めたいときは起動の文に書く）。互換は `claude` で始まる名前と、`harness.runner.claude-compatible` に書いた実行ファイルの名前。使用量を stream-json で読むので、互換の起動の文に stream-json 以外の `--output-format` を書かない。設定の誤りとして断るのは、`harness.runner.command` と `second-opinion-command` に `claude` で始まる名前を書いたときだけで、`claude-compatible` に書いたほかの名前と、`harness.runner.by-role` のコマンドでは断らない。`claude` を包むラッパー（環境変数を置いて `exec claude -p "$@"` する起動の文など）で起こすなら、その名前を足す（例: `claude-compatible: [claude-headless]`）。起こし直しは続きから（`--resume`）を使わず、毎回新しい会話で起こす。足さないと、役割のモデルが渡らない。

#### 1周目の後に確かめること

| 見るもの | 確かめる中身 | 合わないとき |
|---|---|---|
| 記録 | `<reports-dir>/harness/go-runner.jsonl` に、追記だけの記録（1行1つの JSON）が溜まる。状態はこの記録から毎回作り直す | 止まった所とあなたの対応待ちは `loopctl status --config /path/to/config.yaml` が示す |
| 結果 | テーマごとに、PR（必ず draft）が出る | 状態が進んでいなければ、`loopctl status` のレーンの欄で、どのステップで止まっているかを見る。`loopctl runner` を起こし直すと、止まったステップから続く |
| 数字 | `loopctl metrics` | 困りごとの採用が続けて0件（成長施策の採用枠だけ）なら、軸の問いが対象に合っているか、観察・数字が足りているかを見直す |
| 止まったとき | `loopctl status` の「あなたの対応待ち」に、止まった訳と、人が打つコマンド（答え・もう一度・やめる・再開）が出る | push・PR の操作が確認で止まるなら、フックが効いていないか、操作がフックの許す条件（作業してよいディレクトリ・ブランチの接頭辞・`origin`・連結なし。下の「安全のための決まりと止め方」）を外れている。外れた理由と直し方は、フックが追加の文脈としてエージェントに渡す。フックが効いていないときは、手順2の設定を見直し、エージェント CLI にフックの設定を読み込み直させる |

### 5. 無人で回し続ける

1周目の結果を確かめたら、端末を閉じても動く形で起こす。どれか1つを選ぶ。手で回している間は、ほかの形で起こさない。

| 形 | すること |
|---|---|
| Mac に任せる（落ちても起こし直す） | `loopctl runner service install`。外すときは `loopctl runner service uninstall` |
| 端末から切り離す | `nohup loopctl runner > runner.out 2>&1 &`。ランナーや PC が落ちたら、同じコマンドで起こし直す。止まったステップから続く |
| 決まった時刻に起こす | 使うエージェント CLI の定時実行か、OS のスケジューラに `loopctl runner --config <config>` を登録する。1周目のすべてのテーマが閉じた状態（マージ待ち・完了・打ち切り・見送りのどれか）になってからにする |

- 止めるのは `loopctl runner instruct halt`、再開は `loopctl runner resume`。
- Mac で夜通し回すときは、スリープの間は進まないので、`caffeinate -i -s` を起こしておく。
- Mac への登録は、いまの `loopctl` の場所を覚える。npm で上げても場所は変わらないので、登録し直さなくてよい。Node の版を替えて入れ直したときは、登録し直す。別の場所の実行ファイルを使うなら `--bin <loopctl>`（版つきでない場所）を足す。中身だけを見るのは `loopctl runner service plist`。
- 版を上げると、ランナーは切れ目で自分を終える（終了コード 75。0 でない終わりだけが起こし直される）。

定時実行に登録するときに決めること:

| 決めること | 中身 |
|---|---|
| 起動する場所 | `<project-dir>`（フックが効く場所） |
| 起動するコマンド | `loopctl runner --config <config>`（登録し直すときも同じ）。ループのロックで1つに保たれるので、動いている間の二重の起動は終了コード 20 で何もしない |
| 問いと予期せぬ停止の通知（任意） | `config.yaml` の `harness.question-notify.command`。下の「問いと予期せぬ停止の通知」 |

重い検査（`<check-command>`・`<build-command>`・`pre-pr-check-command`・基本の検証）は、エンジンが回す。検査の決め方は下の表。手で回している間は、定時の起動を登録しない（登録してあれば外す。定時の起動が毎回 20 で何もしなくなる）。

### ほかの入れ方

| やりたいこと | すること |
|---|---|
| 1つの工程だけ使う（例: 設計書をレビューさせる） | スキルを1つだけ入れる: `npx skills add sogengineer/improvement-loop-skills --skill design-review`。`skills/<name>/` のフォルダを、プロジェクトの `.claude/skills/` へ写しても動く。使い方は、そのスキルの `SKILL.md`。ループを回すには、スキルが全部要る |
| npm を使わずに入れる | Go の toolchain で、[ソースから組む](../../../plugins/improvement-loop-guards/bin/README.md#ソースから組む)。組んだ `loopctl` でも `loopctl init` は動く |
| 設定を手で書く | `config.example.yaml` を任意の場所（例: `<reports-dir>` と同じフォルダ）に写し、「一度だけ決める値」の表で「書き換え」が「必ず」の行を埋めて、`loopctl runner --config <config>` で回す。`reports-dir` のフォルダは先に作る。決まりのファイルは手順3の元を写し、場所を絶対パスで書く |

### Loop Board を起こす（任意）

進み具合を見て、答え・指示・再開を送る画面。ループを始めた後なら、いつ起こしてもよい。Mac のアプリで開くときは [アプリの README](../../../apps/desktop/README.md) を見る。下はブラウザで見るときの起こし方。

```text
loopctl board --config /path/to/config.yaml
loopctl board --config /path/to/a.yaml --config /path/to/b.yaml --port 8780
loopctl board --loops /path/to/agent-reports
```

| 項目 | 中身 |
|---|---|
| 開く場所 | 起こすと `http://127.0.0.1:8777/` のような URL が1行出る。配るのは `127.0.0.1` だけ |
| 2つ以上のループ | `--config` をループの数だけ書くか、ループのフォルダの親を `--loops` で渡す。どちらも何回でも書けて、両方使える。同じ設定のファイルは、シンボリックリンクごしでも1つにまとめる |
| `--loops` で並ぶ物 | `<フォルダ>/*/config.yaml` のうち、設定として読めて記録があるループ。読むたびに見直すので、新しいループは起こし直さなくても並ぶ。一度並んだループは、設定や記録を読めなくなっても「記録を読めません」として残る（フォルダが無くなるか、`--loops` から外すと消える） |
| 利用者の設定のファイル | `${XDG_CONFIG_HOME:-~/.config}/improvement-loop/board.json`（任意）。`{"loops": ["/path/to/agent-reports"], "repos": {"owner/name": {"project": "プロジェクトの名"}}}`。`loops` は、`--config` も `--loops` も無いときに `--loops` と同じに使う。壊れていたら理由を出力に書き、無いものとして扱う |
| ループの名 | 設定の `loop-name`（任意）。ループを始めたときの写しでなく、渡した `config.yaml` から読む |
| リポジトリの名 | `origin` の名を `gh repo view` で今の名にする（1時間使い回す）。聞けなければ前に聞けた名（無ければ `origin` の名）を使い、10分は聞き直さない。1回の読みで `gh` を待つのは、読みを始めてから3秒まで。GitHub でなければ、プロジェクトのフォルダの名 |
| 画面のデータ（版2） | `GET /board.json` は、いつも全部のループを返す。記録を読めないループは `view` が `null`。答え・指示・再開の `?loop=` は、各ループの `key` |
| 番号 | `--port`。既定は 8777 で、`0` なら空いている番号を使う。使われている番号なら断って終わる |
| 要るもの | 動いている Docker とネットワーク。初回と、プラグインを更新した後の最初の起動だけ、画面の組み立てに数分かかる |
| 組み立てる画面の元 | 入れたプラグインのフォルダ（`${CLAUDE_CONFIG_DIR:-~/.claude}/plugins/marketplaces/improvement-loop-skills`）。別のフォルダのソースから組み立てるときだけ、環境変数 `LOOP_SKILLS_ROOT` にその絶対パスを入れる |
| 止める | Ctrl-C。ランナーは止まらない |

画面の「ループを再開する」は、`loopctl runner resume` と同じことをする。

- ランナーが動いていれば、2つ目は起こさない。
- OS に登録したランナーは、登録した引数のまま OS に起こさせる。
- 登録していないランナーは、前に `loopctl runner` へ渡した上限の設定（`--theme-tries` など）を引き継いで起こす。控えは `~/.cache/improvement-loop/launch/`（`XDG_CACHE_HOME` があればその下）にあり、無ければ既定の上限で起こす。引き継ぐのは上限の設定だけで、`PATH` などの環境は `loopctl board` を起こした端末の物になる。
- 答えを送っただけでは、止まっているランナーは起きない。動いているランナーは、次に記録を読んだときに答えを使う。

`harness.resume`・`harness.board-cache-limit`・`harness.go-runner-bin`・`harness.question-notify.board-port` は読まない。設定に残っていても害は無い。画面の見方は [Loop Board の README](../board/README.md) にある。

### エンジンとランナーの設定（任意）

エンジンとランナーが読むキーをまとめる。どれも、ループを始めたときの `config.yaml` の写し（`harness/config.yaml`）で決まり、途中で書き換えても効かない。

| キー | 意味 | 書かないとき |
|---|---|---|
| `language` | このループが人に見せる文の言語（`ja` か `en`）。コマンドの文・通知・記録に残る理由・問い・PR の本文が、この言語になる。AI が書くのはこの1つの言語だけ。書き換えが効くのは、ループを始める前まで。`setup` は、この値でなく機械の言語で話す。Loop Board の表示の言語は、この値と別に画面で選ぶ | `ja` |
| `prepare-command` | テーマ・スライスの作業の場所を用意するたびに（取り込みの後、エージェントと検査の前に）、その場所で回す準備のコマンド。エンジンが作る作業の場所には依存（`node_modules` など）が無く、取り込んだ `<main-branch>` で依存が変わることもあるので、依存を入れるコマンドを書く。毎回回すので、済んでいれば何もしないコマンドにする（例: `bun install --frozen-lockfile`）。落ちたら、そのステップは進まない | 回さない（依存の要らない対象） |
| `implement-check-command` | リポジトリ全体の決まり（lint・層の向き・日英の組・行数の上限など）を確かめるコマンド。実装の返答の後、テーマへ取り込む前に、作業の場所でシェルの1行として回す。始まりが通っていたのに落ちたら取り込まず、落ちた所の抜粋を添えて同じスライスをやり直す（検査・レビュー・受け入れ・PR から戻った直しと main の取り込みの直しも同じ）。始まる前から落ちている分は止めず、依頼文で渡す。同じ木で通っていれば回さない。空き（`harness.check-concurrency`）を取って回し、空き待ちを含めて10分（リースの切れる1分前が早ければそれまで）で終わらないか起こせないときは、止めずに進んで訳を記録に残す | 回さない |
| `budget-command` | 上限と今の値を出すコマンド。`id`・`label`・`value`・`limit` を持つ物の並びを JSON で標準出力に出す（終了コードは見ない）。設計のステップの始めに作業の場所でシェルの1行として回し、依頼文に上限ごとの今の値・上限・残りを載せる。設計の返答の `growth` に、増える量の見込みを上限の `id` ごとに書かせる。見込みの2倍に同じ周のほかのテーマの分を足した量が残りを超えたら、実装の前に、1つのテーマに1度だけ人に問う。起こせない・読めない・1分で終わらないときは、問わずに進んで訳を記録に残す | 回さない |
| `harness.follow.fetch-seconds` | GitHub から `<main-branch>` を取る間の下限（秒）。手元の `<main-branch>` の ref は進めない | 300 秒（0 以下も既定） |
| `harness.follow.pull-seconds` | ループが出した開いている PR の状態を聞き直す間（秒）。全周の後も、PR がどれもマージか閉じるまで（最後の周から7日まで）聞き直す | 900 秒（0 以下も既定） |
| `harness.formal-check` | `auto` なら、設計のステップで要るテーマだけ形式検証する（下の「形式検証（任意）」）。`auto` と `off` のほかは断る。`loopctl init` が新しく作る設定には `auto` と書き、前の設定を引き継ぐときは足さない | `off` |
| `harness.check-concurrency` | 1つのループで同時に走らせる重い検査（検査のステップ・公開・main の検査）の数。1以上の整数。`harness.baseline-check` が真なら、周の始めとスライスの実装も、main の検査のために空きを待つ。空き待ちの間は、リースも試行も使わない。2以上にすると、公開どうしの `git fetch` がぶつかることがある | 1 |
| `harness.min-free-space` | 作業の場所（worktree）を新しく作る直前に測る、ディスクの空きの下限。`50GB` のように単位まで書く（B・KB・MB・GB・TB。1000 の累乗）。`0` なら測らない。下回るか測れなければ作らず、そのテーマだけを人の答え待ちにする。空けてから「もう一度」を選ぶと測り直す。試行は使わず、何も消さない。今ある作業の場所を使うときは測らない | 20GB |
| `harness.lease.check-seconds` | 検査のステップ（エンジンが検査を回す）のリース（秒）。検査が長いプロジェクトで延ばす。過ぎると子の組ごと止め、試行を1回使う。ランナーの起動の引数（`--lease-*`）はエージェントのステップだけを延ばすので、検査はここで延ばす | 3600 秒（ステップの表の値。0 以下も既定） |
| `harness.lease.publish-seconds` | PR の公開のステップ（main の取り込み・`pre-pr-check-command`・push）のリース（秒）。`pre-pr-check-command` が長いプロジェクトで延ばす | 3600 秒（ステップの表の値。0 以下も既定） |
| `harness.guard-test-command` | 重大な指摘の直しを守る試験を1件回すコマンド。`<file>`（試験のファイル）と `<name>`（試験の名）は、シェルの変数（`"$LOOP_GUARD_FILE"`・`"$LOOP_GUARD_NAME"`）に置き換えてからシェルの1行として回す（エージェントの書いた名をコマンドとして読ませない）。変数が展開されるよう、差し込み口を単一引用符で囲まない。例: Go なら `go test -count=1 -run <name> ./...`、pytest なら `pytest <file> -k <name>`。独立レビューが深刻度 高 とした指摘を実装が「直した」と返すとき、その試験のファイルと名を返させ（任意のコマンドは受けない）、エンジンが、直しを始める前のコミットの中身（試験のファイルだけは直した後の物を重ねる）で落ち、直した後のコミットの中身で通るかを、それぞれ2回回して確かめる。2回の結果が揃わない・前で落ちない・後で通らない・試験の名がファイルに無いときは、理由を付けて実装をやり直させる。中身は git の展開（追跡しているファイルだけ）で回すので、依存を入れずに回せるコマンドにする | 確かめない。PR の本文の「残した指摘」に、直しを守る試験を確かめていない旨を出す |
| `harness.guard-lint-command` | 重大な指摘の形を lint の規則で止めたかを確かめる、そのプロジェクトの lint のコマンド（例: `npx eslint .`・`golangci-lint run ./...`）。`harness.guard-test-command` があるときだけ使う。直しが静的に見つけられる形なら、実装は試験の代わりに（または加えて）lint に規則を足し、規則の名と、足した規則と lint の設定のファイルを返す。エンジンは、直しを始める前のコミットの中身の `harness.guard-lint-paths` の場所だけを直した後の物に置き替えた物で、lint が落ちて出力に規則の名と、直しがその場所の外で変えた直す前からあるファイル（直す前の中身に戻ったコード）の場所が出ること、直した後のコミットの中身で lint が通ることを、それぞれ2回回して確かめる。規則の名かそのファイルの場所を出さずに落ちたとき（規則を読み込めない・ほかの訳で落ちた）と、直しがその場所の外で直す前からあるファイルを変えていないときは受けない。直した後の木で lint 全体が通る必要があるので、今の main で通る lint のコマンドにする。`<name>` は規則の名の変数（`"$LOOP_GUARD_NAME"`）に置き換える | lint の規則を求めず、試験のガードだけで確かめる |
| `harness.guard-lint-paths` | lint の規則と lint の設定を置く場所の並び（ファイルかフォルダ。リポジトリの根からの相対。例: `[eslint.config.js, tools/eslint-rules]`）。直す前の中身に重ねるのはこの場所だけで、返答の規則と設定のファイルもこの下に限る（直しのコードを重ねて、直す前の木では見つけない規則を通させない）。根（`.`）と外は指せない | lint の規則を求めず、試験のガードだけで確かめる |
| `harness.question-notify.command` | あなたの対応待ち（止める問い・レーンのエスカレーション・ループ全体のエスカレーション。全周の後に追うのをやめたときも）の行をランナーが書けたら、その1行につき1回起こす（起こし直しても前の行は通知し直さない）。シェルを通さず語に分け、`{title}`・`{message}` は決まった字に、`{url}` は空に置き換える。中身は環境変数（`LOOP_TURN_KIND`・`LOOP_TURN_LANE`・`LOOP_TURN_LOOP`・`LOOP_TURN_TEXT`）と標準入力だけで渡す。10 秒で打ち切り、出せなくてもランナーのログに1行残してループは止めない。同じ物は `loopctl status --config <config>` の「あなたの対応待ち」にも、件数と1行ずつの中身と打つコマンドで出る | 起こさない（Loop Board か `loopctl status` で見る） |

検査の決め方は次のとおり。対象のリポジトリに検査の表（`tools/` の下の `check-plan.json`）も `<check-command>` も無いと、ランナーの事前点検が断り、ループ全体の予期せぬ停止を1枚出す。

| 場面 | 回す物 | 記録の検査の名 |
|---|---|---|
| 検査のステップ（表がある） | 表から差分で選んだ検査 | 選んだ検査の id を並べた名 |
| 検査のステップ（表が無い） | `<check-command>`、続けて `<build-command>`（書いたときだけ） | `check-command`・`build-command` |
| PR を押し上げる前 | `pre-pr-check-command`（書いたときだけ）。同じ木で通っていれば回さない。落ちたら PR を出さず、直しの実装へ戻す | `pre-pr-check-command` |
| 周の始めと、スライスの実装の前 | `harness.baseline-check` が真（既定）なら、`<main-branch>` の中身を展開して `<check-command>` を回す（同じ `<main-branch>` の木で通っていれば回さない）。落ちたら人に問う（もう一度回す・飛ばして進める）。依存の入らない展開で必ず落ちる対象は `false` にする（`loopctl init` は、準備のコマンドがあれば `false` と書く） | `baseline-check` |

Go のエンジンは、ステップに関係する設定（製品・誰の困りごとか・事業の核・吟味の軸・法務の観点・市場の情報・観察の取り方・候補を探す範囲・作業の指示・決定の記録・要件を置くフォルダ・コメントと画面の決まり・テストと検査とビルドのコマンド・動かし方）を、依頼文の「読むもの」に入れる。モデル（`roles`）を `--model` で足すのは、名が `claude` で始まるか `harness.runner.claude-compatible` にある実行ファイルだけで、独立レビューの代わりの席は `harness.runner.by-role` の `second-opinion-fallback` のコマンドで起こす。

### 形式検証（任意）

`harness.formal-check: auto` のループは、設計のステップで、順番の穴（ロック・再開・上限など）を形式検証で調べる。要るかはテーマごとに設計のエージェントが決め、要らないテーマでは流さない。調べるのは設計を写した仕様で、実際のコードは性質ごとの試験で確かめる。

使うには、ランナーを起こす前に次の2つをしておく。ループは、どちらも代わりにしない。

1. Claude Code に proofsniff を入れる。`claude plugin marketplace add sogengineer/proofsniff` の後に `claude plugin install proofsniff@proofsniff` を流す。`harness.runner.command` は claude 互換のコマンドにする。
2. Docker を起こし、入れた proofsniff のフォルダで `bash tools/run-examples.sh` を1回流す。検査に使うイメージがここで組み立てられる。流さないと、初回は組み立ての時間が上限に含まれて、飛ばすことがある。

| 項目 | 中身 |
|---|---|
| 上限 | 1回の形式検証で30分。リースが先に切れるときは、切れる10分前まで。超えたら、エンジンが自分で起こした物だけを止める |
| リース | `auto` のループの設計のステップは60分（`off` は20分）。固まった設計のエージェントに気づくまでの時間も延びる |
| 作業の場所 | 一時フォルダの `loopctl-formal/`。対象のリポジトリと worktree には何も書かない |
| 飛ばすとき | proofsniff か Docker が使えない・ほかの重い検査とぶつかった・操作が断られた・上限に達した。問いは出さずに設計を進め、理由を PR の本文に書く |
| 直しきれない穴 | 起きる順番を書いた問いが届く。残して進めると答えたときだけ、穴を残したまま進む |

### 問いと予期せぬ停止の通知（任意）

ランナーが人への問いを記録に書いたら、1件ごとに設定のコマンドを起こしてデスクトップに知らせる。同じ設定で、人の指示が要る予期せぬ停止も、1件ごとに1回知らせる。

| 項目 | 中身 |
|---|---|
| 設定の値 | `harness.question-notify.command`。既定は空で、空なら何もしない |
| 差し込み口 | `{title}`（固定の題）・`{message}`（「あなたの対応待ち」の種類とループの名前）・`{url}`（空になる）。問いの文は渡さない。コマンドはシェルを通さず、語に分けた後で置き換える |
| Mac の例 | `brew install terminal-notifier` の後、`command: 'terminal-notifier -title {title} -message {message}'` |
| 手段が無い環境 | コマンドが無い・0 以外で終わる・10 秒を過ぎても終わらないときは、警告がランナーのログに1行出るだけでループは止まらない |
| 予期せぬ停止 | 記録に行を書けたときに、その場で1回だけ知らせる。出せなくても出し直さず、ランナーを起こし直しても前の行は知らせ直さない。見落としは、Loop Board か `loopctl status` の「あなたの対応待ち」で拾う |
| Mac 以外 | OS を見分けない。設定したコマンドをそのまま起こし、終了コード 0 なら出せたとみなす。Mac の例の道具をそのまま書くと起こせず、警告がランナーのログに1行出るだけ。その環境の通知の道具を書けば、それで出る |
| 定時実行から | 定時実行から起こしたエンジンが出す通知がログイン中の画面に届くかは、手順5と同じ起こし方で1回試して確かめる |

## スキル集を更新するとき（古い記録・設定との互換）

版ごとの変更の知らせは [CHANGELOG](../../../CHANGELOG.md) にある。ここには、更新のたびに守る手順と、古い記録・設定を今のエンジンがどう扱うかだけを書く。

更新は `npm install -g improvement-loop@latest && loopctl setup` で行う。`loopctl setup` は、ランナーが動いていれば何も変えずに止まる。スキル集のガードと `loopctl` の版が合わないときも、プラグインと `loopctl` を変えずに止まり、直し方を出す。

- 前に Homebrew かソースから入れた `loopctl` があれば、先に外す（外し方は [1.29.0 の「上げるときにすること」](../../../CHANGELOG.md#1290)）。残すと、`loopctl` と打ったときに前の版が動くことがある。
- 更新は、途中のテーマが無い（終えたか、閉じてある）ときにする。動いているランナーは先に止める（`loopctl runner instruct --config <config> halt`、またはランナーのプロセスへ SIGTERM）。起動の文や OS への登録（`loopctl runner service`）が版つきの場所を指しているときは、新しい版の `loopctl` の場所に直してから起こす。
- ランナーは、記録の形の版を固定して動く。別の形の版の記録は読まず、その版の実行ファイルへ入れ替わるか待つ。形の版1の記録のループは、版1の実行ファイルで終える。
- 自分より新しい版のエンジンが書いたループは、古いエンジンは続けない。上げた後に古い版へ戻さない。
- 終わったループは再開しない。次のループは `loopctl init` で作る。
- 1.15.24 から、全体の検査（check・build）はエンジンが回す。エージェントの依頼文は、触った所に関係するテストと、触ったファイルに掛かる lint・整形だけを回させる。設定の項目は増えない。
- ガードのフックは、ランナーが起動のたびに入れる（手順2）。前の手順で `--scope project` で入れ、`.claude/settings.json` に env を書いてあっても害は無い。上げた後の最初の起動で、食い違って足さなかった項目が出たら、人が設定を直してから起こし直す。
- 対象のリポジトリに入っているガードは、上げるまで前の版のまま動く。ガードの版が変わったとき（`loopctl setup` が知らせる）は、そのリポジトリの本体のチェックアウトで `claude plugin update improvement-loop-guards@improvement-loop-skills --scope local` を流す。

## 更新したとき

プラグインを上げたら、コメントの決まりの写し（手順3の `comment-policy-file`）を新しくする。`loopctl init` が置いた物なら、書き換えていないことを確かめて消せば、次の `loopctl init` が新しい物を置く。自分で写した物は、`implement-with-evidence` スキルの `references/comment-policy.md` で置き直す。古い写しのままだと、実装の依頼文が古い決まりを読ませる。

## 回し始めた後に人がすること

定時実行に載せた後、人の手元に残る作業は次の表のとおり。中心は、要求を置くことと、PR の確認とマージの判断。状態と止まった所は、`loopctl status --config <config>` が示す。

| すること | 見る場所 |
|---|---|
| 要求を置く。1要求1ファイルで、自由な文でよい（1つのファイルに複数の要求が混ざっていても、要求ごとに分けて扱われる）。誰が・どの場面で・何に困っているか、どうなってほしいかを書くと、置かれる仮定が減る。次の周が拾い、要求の採否から要件・設計・実装・PR まで進める。置いたファイルは書き換えられない。出し直すときは、新しい名前のファイルで置く | 対象のリポジトリで `loopctl request "<困りごと>"`。Loop Board の画面からも置ける。ファイルで置くなら、要求の受け箱（`<requests-dir>`。空なら `<reports-dir>/requests/`） |
| 仮定を確かめる。無人の周は、人の要求の曖昧な点に仮定を置いて進める。仮定が違っていれば、PR をマージせずにコメントするか、直した要求を置く | PR の本文と、要件定義書の「置いた仮定」 |
| 出てきた PR とエビデンスを見て、マージするかを決める | 各 PR |
| 人の答え待ちの問いに答える。問いは前提・選択肢・推す案と、推す理由つき | Loop Board の画面で答える。端末なら、`loopctl status` の「あなたの対応待ち」に打つコマンドが出る。答えは `loopctl answer --config <config> --lane <レーン> --question <問い> --choice <選択肢> [--text <文>]` |
| 予期せぬ停止を閉じる。テーマの予期せぬ停止は、もう一度（`retry`）かこのテーマをやめる（`abandon`）。ループ全体の予期せぬ停止は、直してから `loopctl runner resume --config <config>` | Loop Board の画面で選ぶ。端末なら `loopctl status` の「あなたの対応待ち」。指示は `loopctl runner instruct --config <config> [--lane <レーン>] [--text <文>] <retry｜abandon｜halt>`。もう一度のときに決めたこと（受け入れの条件を改める・作りを変える、など）は `--text` に書く。設計の文書に書き足すだけだと、後のエージェントが読み落とす |
| 利用者の困りごと・実機の記録・運用の数字を、観察として書き足す（日付つき。候補の洗い出しに渡る）。書くのは、見たこと（どの場面で・何をして・どうなったか）。利用者の望み（「〜が欲しい」）を書くときは、その人がそのとき何をしようとしていたかを添える。見送った要求は、「再び扱ってよい条件」に書かれた観察・数字が足されたときだけ、再び吟味される | 要求の受け箱に置く |
| ループを止める | 下の「安全のための決まりと止め方」の「止め方」 |

## 安全のための決まりと止め方

- 確認を省くフック（`loopctl hook pr-permission`）が断るのは、エンジンが起こしたエージェントによる PR のマージと draft の解除だけ。ほかの、許す条件に当たらない操作は、エージェント CLI の既定の確認に回る（フックは確認を省かない。設定に allow があれば通る）。決まりを守らせるフックは、決まりに当たる操作だけを断る。`loopctl hook property-guard` は性質の台帳・性質のテスト・検査の口の黙った弱めを断る。返答の参照は、エンジンが返答を受け取るときに確かめて直させる。確実に止めたい操作は、エージェント CLI の deny の設定に書く（例は `plugins/improvement-loop-guards/hooks/settings.example.json` の `permissions.deny`）。
- `pr-permission` が確認を省くのは、`auto-merge` と Issue の設定を有効にしたときの `gh pr merge`・`gh issue` の操作だけ（宛先を絞れる形に限る）。`git push`・`gh pr create`・`gh pr comment`・`gh pr edit` は確認を省かない。PR はエンジンが出し口（`publish-command`。無ければ付属のスクリプト）を通して必ず draft で出し、エージェントは GitHub に触らない。連結や展開の記号を含むコマンドは、確認を省かない。細目は下の「フックの許す形と環境変数」。
- 前の版の `LOOP_BRANCH_PREFIXES`・`LOOP_CONFIG`・`LOOP_CTL` は、フックがもう読まない（消してよい。残っていても害は無い）。
- マージは `auto-merge: true` と `LOOP_ALLOW_MERGE=1` の両方のときだけ（既定はしない）。`auto-merge: false` ならマージしない。`auto-merge: true` で `LOOP_ALLOW_MERGE=1` が無ければ、エンジンが起こしたエージェントのマージは断られ、ほかの場所でのマージはエージェント CLI の確認に回る（設定に allow があれば通る）。`LOOP_ALLOW_MERGE=1` は `gh pr merge` を引数によらず許すので、マージに伴うブランチの削除も許される。
- Issue の操作は `discussion-issues: true` と `LOOP_ALLOW_ISSUES=1` のときだけ。
- 本番への操作・秘密情報の記録・費用のかかる外部サービスは、依頼文の雛形の決まりで禁じる（フックでは止まらない）。

### フックの許す形と環境変数

`loopctl hook pr-permission`（PreToolUse・Bash）が許す形:
- gh pr merge は LOOP_ALLOW_MERGE を有効にしたときだけ。別のリポジトリを指す語（2つ目の --repo・-R、-dR<値> のようにまとめた短いフラグ、PR の URL）があれば通さない。git push・gh pr create・gh pr comment・gh pr edit は通さない（PR はエンジンが出し口で出す）
- gh issue create・comment・close・reopen・edit・list・view。LOOP_ALLOW_ISSUES を有効にしたときだけ。宛先の決まりは gh pr と同じ（Issue の URL は、このリポジトリのものでも通さない。番号で指す）。加えて --web・-w、--search・-S、gh issue edit に番号を2つ以上渡す形は通さない（数字だけの値は --milestone=3 のように = でつなぐ）。delete・transfer・lock・pin・develop などほかの操作と、別名（new・ls）も通さない
- ASCII の記号は、英数字・空白と _ - . / : , @ + = ' " だけを許す（語の頭の = は zsh が置き換えるので通さない）。止める記号を並べず使ってよい記号だけを許す。本文は --body-file で渡す前提
- 断るのは、エンジンが起こしたエージェント（環境変数 LOOP_STEP_AGENT が 1）の gh pr merge・gh pr ready と、gh api での同じ操作だけ。LOOP_ALLOW_MERGE が有効なら断らない。コマンドの字の型で見るので、変数やスクリプトのファイルの中に書いた物は見つけられない
- ほかの、許す条件に当たらないときは、エージェント CLI の既定の確認に任せる（拒否はしない）。deny の設定はこのフックより先に効く。git push・gh pr <操作>・gh issue <操作> の形のコマンド（先頭か、&&・||・|・; の後ろにあるもの）にだけ、許さなかった理由と通る形への直し方を追加の文脈（additionalContext）として渡す。ほかのコマンドには何も出力しない
- LOOP_ALLOWED_DIRS と LOOP_REPO がどちらも未設定なら、何も許さない

`pr-permission` の環境変数（エージェント CLI の settings の env に書く）:
- LOOP_ALLOWED_DIRS  作業してよいディレクトリ。コロンで区切った絶対パス。cwd がそのディレクトリか配下のときだけ許す。末尾が * なら名前の接頭辞（例: /w/proj-* は /w/proj-a とその配下を許し、/w/other は許さない）
- LOOP_REPO  owner/name。gh pr <操作>・gh issue <操作> の直後に --repo（-R）でこのリポジトリを1つだけ明示したときも許す（後ろに別の --repo・-R や PR の URL があれば許さない）
- LOOP_ALLOW_MERGE  1・true・yes のとき gh pr merge も許す。既定は無効（自動マージを選んだときだけ有効にする）
- LOOP_ALLOW_ISSUES  1・true・yes のとき gh issue の操作も許す。既定は無効（要求ごとに Issue を立てるときだけ有効にする）

`loopctl hook ui-principles`（PreToolUse・Edit / Write / MultiEdit）:
- 画面のファイルを編集するとき、UI/UX の設計原則の写しを追加の文脈として渡す。許可の判断はせず文脈を足すだけ（常に exit 0）
- LOOP_UI_PATHS_REGEX  対象のパスの正規表現。既定は (^|/)src/.*\.(tsx|jsx|css|html)$
- LOOP_UI_PRINCIPLES_FILE  原則の写しのパス。既定は <プロジェクトのルート>/.claude/ui-design-principles.md（プロジェクトのルートは CLAUDE_PROJECT_DIR、無ければ入力の cwd）

### 止め方

| 止めたいもの | すること |
|---|---|
| 次の起動から先のループ | 定時実行の登録の解除、または `loopctl runner service uninstall` で OS への登録を外す（手で回している間も外す） |
| 動いているランナー | 人の指示の「ループを止める」: Loop Board の画面か、`loopctl runner instruct --config <config> halt`。動いているエージェントもその場で打ち切り、再開すると、そのステップを最初からやり直す。またはランナーのプロセスへ SIGTERM（エージェントは止めない。起き直すと同じ位置へ戻る） |
| テーマを1つだけやめる | `loopctl runner instruct --config <config> --lane <レーン> abandon` |
| 決めた周の数で止める | `config.yaml` の `rounds`。終えると全体の報告を書いて止まる |
| マージ | `auto-merge: false` と `LOOP_ALLOW_MERGE=0`（どちらも既定） |
| 途中で止まったテーマ | 次の起動で、エンジンが止まったステップから続ける。続けないなら登録を外す |

## 一度だけ決める値（`config.yaml`）

文中の `<名前>` には、導入するときに一度だけ決める値と、エンジンが依頼文を組むたびに埋める値の2種類がある。導入で決めるのは前者だけで、この節の表に当たる。後者（`<N>`・`<theme>` など）は導入では埋めない。

| 区分 | 値 | 値が無いとき |
|---|---|---|
| 必須 | 下の「必須の値」の表の値 | `reports-dir`・`project-dir` が無いと、`loopctl start` と `loopctl runner` が断る |
| 任意（空なら渡さない） | 必須の行に無い `config.example.yaml` のキー（`<legal-viewpoints>`・`<impact-axes>`・`<requests-dir>`・`<loop-name>`・`<pre-pr-check-command>`・`<publish-command>` を除く） | `config.yaml` では空（`''`）のままにする。エンジンの依頼文には、その行が出ない。スキルを単体で使うときは「なし」と書く |
| 任意（空なら渡さない。単体のスキルでは例の表に切り替わる） | `<legal-viewpoints>` | `config.yaml` では空のままにする。エンジンの依頼文には、観点の表が出ない。design-review・design-revise のスキルを単体で使うときは「なし」と書き、法務の依頼文は例の表へ切り替わる |
| 任意（空なら既定に切り替わる） | `<impact-axes>`・`<requests-dir>`・`<loop-name>` | `config.yaml` では空のままにする。`<loop-name>` は Loop Board の呼び名で、空なら始めた時刻で呼ぶ。`<impact-axes>` は「事業の核」「利用者の困りごと」の2軸（`<core-value>`・`<user-persona>` は問いの中で使う。`<core-value>` も空なら後者の1軸）に、`<requests-dir>` は `<reports-dir>/requests/` に切り替わる。受け箱のディレクトリが無ければ、人の要求は無いものとして進める |

根拠のファイルを指す値（`<decisions-file>`・`<consent-screen-file>`・`<terms-check-file>` など）が空のときは、そのファイルは無いものとし、依頼文の該当の観点を「未確認（一次情報なし）」と書かせる。

必須の値（「必須」は空にしないという意味。例の値のままでよいものもある）:

| 値 | 意味 | 書き換え |
|---|---|---|
| `<repo>` | GitHub の owner/リポジトリ名 | 必ず |
| `<project-dir>` | 作業用ではない、本体のチェックアウトの絶対パス | 必ず |
| `<main-branch>` | PR の向き先（空だとガードが断り、ランナーの事前点検で止まる） | 合わなければ |
| `<reports-dir>` | ループの記録（`harness/`）と要求の受け箱（既定）を置くフォルダ。セッションに縛られない場所。変えると別のループになる | 必ず（例の `<loop-name>` はループの名前に） |
| `<worktrees-dir>` | 実装用の git worktree の親（空だとガードが断り、ランナーの事前点検で止まる）。レーンのフォルダ（`<worktree-prefix>lanes/<レーンの鍵>/`。ステップごとに専用の読むための worktree）もここにエンジンが作る。チェックアウトが同時に開くテーマの数＋1 個のフォルダが要るので、その分の空きを置く | 必ず |
| `<worktree-prefix>` | worktree のディレクトリ名の接頭辞 | 合わなければ |
| `<check-command>` | lint・整形・型・テストを1回で通すコマンド（検査の表があるリポジトリでは、表から差分で選んだ検査が代わりに回る） | 必ず |
| `<test-command>` | 単一のテストをファイルと名前で絞って回す形。依頼文の「1件のテストの回し方」にそのまま入る | 必ず |
| `pre-pr-check-command` | PR の公開ステップで、PR を出す前の最後に回すコマンド。端末の負荷が大きい検査（変異テストなど）を check のたびに回さず、PR の前に1回だけ回すときに、`<check-command>` にその検査を足したものを書く。使わないなら書かない（か null）。同じ木で通っていれば回さない。落ちたら PR を出さず、実装のステップへ戻す | 任意 |
| `publish-command` | PR を出す出し口のコマンド。書かない（か null）と、[付属のスクリプト](../../../internal/engine/infrastructure/publish/publish.sh)が出す。push するのは `feature/` で始まるブランチだけで、PR は必ず draft・reviewer なしで作る。コミットしていない変更があるとき、`<main-branch>` より進んだコミットが無いとき、人が PR の取り込み先を替えたときは、push せずに断る。自分のスクリプトで出すときは、エンジンの `publish` ステップが `bash <publish-command> …` で起こすので、シェルのスクリプトのパスを1つだけ書く（コマンドと引数の並びは書けない）。終了コードは 0=出した（既存の draft の PR なら push だけで更新した）／3=前提が成り立たず拒否／ほかは失敗。次の2つも守る（付属のスクリプトが手本になる）。(1) 人が draft を外した PR には、足すコミットのうち `<main-branch>` にも PR にも無い物がマージコミットだけのときに限って push する（取り込みだけを通し、中身の直しは断る）。(2) 環境変数 `PUBLISH_EXISTING_ONLY` が空でなく、開いている PR が無ければ、新しい PR を作らずに 3 で終わる。エンジンは push の後に、そのコミットの CI が終わるまで待つ（上限40分）。`gh` の認証と、push と Actions の結果を読む権限は、ランナーを起動する環境に要る | 任意 |
| `<build-command>` | 本番と同じ構成のビルド | 必ず |
| `<verify>` | アプリを利用者のように動かして確かめるスキル（起動・生きているかの確認・操作の手段・証拠の置き場と形・後片付け・機能の地図）のパス。PR の前に、受け入れの条件のうち確かめ方の種類が `operate` のものを、このスキルで動かして証拠を残す。実在するファイルかフォルダの絶対パスにする。動かせるもの（画面・CLI・API）が無ければ `none` と書く（`none` の周は、操作で確かめる条件が未確認になり、自動ではマージしない） | 必ず |
| `<rounds>` | 何周で止めて報告するか（1以上） | 例のままでよい |
| `<themes-per-round>` | 採用枠。1周のテーマ数の上限（テーマごとに PR を分ける。要求でなくテーマの数で数え、同じテーマにまとめた要求は1つと数える）。吟味を通った要求が足りなければ、満たない数のまま進む | 例のままでよい |
| `<refactor-quota>` | リファクタリング系（利用者から見た挙動が変わらない変更）の採用枠。直近 `window` 本の PR のうち `max` 本まで（上限）。直近 `window` 本に `min` 本未満なら、その周のテーマの1つをリファクタにする（目安。PR が `window` 本に満たない間は数えない）。`window`・`max`・`min` はこの値の中のキー（例: `{window: 10, max: 1, min: 1}` は、PR 10本に1本） | 例のままでよい |
| `<auto-merge>` | true のときだけ、ガードのフックの環境変数 `LOOP_ALLOW_MERGE` が `1` になり、`gh pr merge` の確認を省く（マージするのは、条件を満たしたときだけ） | 例のままでよい（例は false） |
| `<discussion-issues>` | true のときだけ、ガードのフックの環境変数 `LOOP_ALLOW_ISSUES` が `1` になり、`gh issue` の操作の確認を省く。エンジンは要求ごとの Issue を立てない（手順1の「作った設定を見直す」） | 例のままでよい（例は false） |
| `<user-persona>` | 誰の困りごとか。設計書の「目的」と PR 本文の「誰の困りごとか」を、この目線で書く（例: 利用者とその家族、管理者） | 合わなければ |
