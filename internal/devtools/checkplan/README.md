# 検査の選び方の道具（`loopctl dev checkplan`・`tlacheck`・`lintrun`）

差分から回す検査を選ぶ口・仕様の全状態の検査・lint の実行を、Python の道具から Go に写した置き場です。検査の表（`tools/check-plan.json`）は正本のまま読みます。

## 置き場と入口

| 入口 | 置き場 | Python の元 |
|---|---|---|
| `loopctl dev checkplan plan・run` | `internal/devtools/checkplan` | `check_plan.py`・`check_cache.py` |
| `loopctl dev checkplan verify・heavy` | 同上 | `check_impact.py`（段階2） |
| `loopctl dev checkplan times` | 同上 | `check_times.py`（段階2） |
| `loopctl dev checkplan quarantine verify・detect・add` | 同上 | `flaky_quarantine.py`（段階2） |
| `loopctl dev checkplan inputs・lint` | 同上 | `check_cache.py inputs・lint` |
| `checkplan.Selected(表, ファイル)`（Go の関数。性質の台帳の G5 が使う） | 同上 | `check_plan.select(表, ファイル, set(), None, "", None, "pr").order` |
| `loopctl dev tlacheck [--spec 仕様]` | `internal/devtools/tlacheck` | `tla_check.py`・`docker_target.py` |
| `loopctl dev lintrun <golangci｜declscope> <run｜samples>` | `internal/devtools/lintrun` | `golangci_lint.py`・`declscope_lint.py` |

- 3つとも層を畳んだ平らな1パッケージです（`internal/hooks` と同じ形）。道具は外と通信しない手順が大半で、4層の口・値の型・替え玉の価値が小さいためです。層の決まり（archrule・gorules）は層名の無いパッケージを縛りません。
- 時計だけは `checkplan/infrastructure/clock` に残しました。実時間を読むのは時計の置き場（gorules の `ClockPackages`）だけ、という決まりがあるためです。
- Docker の向き先（`tlacheck/dockertarget`）は小さなパッケージに分けました。checkplan と tlacheck の両方が使い、tlacheck は checkplan を参照するので、import の輪を作らないためです。
- `plan`・`run` の `--stage check｜pr` は Python と同じ名前を残しました（コードの識別子では `occasion`）。

## 検査が落ちたとき（`run`）

- 落ちても、選んだ残りの検査と、同じ検査の残りのコマンドを流します。終了コードは最初に落ちた検査の物です。
- 前の検査の成果（組み立てた物・入れた依存）が無い検査は流さず、「流していない」と訳を出します。通ったとは数えません。
- 依存を入れる検査が落ちたときは、`corepack pnpm install --frozen-lockfile --offline` を1回だけ流し、通れば依存を使う検査も流します。
- 出力の最後の「## 落ちた検査」に、落ちた検査の全部と違反の抜粋が並びます。この字の形は `testdata/failures.txt` が正本で、エンジンが読みます。

## Python と同じ判定になる確かめ方

| 確かめ | 中身 |
|---|---|
| 差分を作って両方に流す | `checkplan/cli_parity_*_test.go`。小さな git リポジトリに差分を作り、Python と Go の出力・終了コードが一字ずつ同じことを確かめる（検査の表は今の物と段階2の物の2つ） |
| 見本に固める | 出力は `checkplan/testdata/golden` に残る。Python が無い環境でも、Go の出力が見本と合うかは確かめる。見本は `PARITY_UPDATE=1 go test` で、Python の出力と一致を確かめてから作り直す |
| 段階2の Python の道具 | リポジトリの `tools/check_impact.py`・`check_times.py`・`flaky_quarantine.py` の本物を、差分を作る小さなリポジトリへ写して流す |
| 実物の lint | `lintrun/parity_test.go`。実行ファイルが `tools/.bin` にあれば、見本の試験の出力を Python と比べる |
| 仕様の反例の表 | `tlacheck/testdata`。TLC の出力の読みと表を Python の出力と比べる |

## 写さなかった所と、その理由

| 所 | 理由 |
|---|---|
| Python の import をたどる入力の導き方（`input_graph.py` の大半） | Python が無くなる。省く決まりの指紋は、`go list -deps` で導いた devtools の Go のファイル（`go.mod`・`go.sum` を含む）にした（設計書 5.4）。検査の口が変わると前の控えは使わない |
| M1（性質の変異）の単位ごとの入力 | 台帳が指すテストの名前を Go に移すのは L7。移るまで入力を導けないので「分からない所」を持たせ、毎回流す（迷ったら流す） |
| ThemeSteps 専用の反例の表と状態の書き出し | 仕様は1本（Runner）になる。反例は全変数の表で出す |
| 複数の仕様を並べる所 | 同上。`--spec` で絞る口は残した |

## 口の置き方

| 口 | 実装 | 替え玉 |
|---|---|---|
| `worktree`（git） | `checkplan.Git` | `checkplan/fakes_test.go` |
| `specs`・`docker`（仕様の検査） | `checkplan.Git`・`tlacheck` の `dockerRun` | `tlacheck/run_test.go` |
| `binaries`・`repository`（lint） | `lintrun` の `host` | `lintrun/service_test.go` |

- 時計・道具の版・Go のファイルの一覧・検査のコマンドの起動は、口にせず `tool` の欄の関数で受ける。試験は欄を差し替え、控えと回した記録は一時のフォルダに書く。
- 隔離の記録・回した記録・控えの読み書きは、手順が純粋な関数で替え玉が要らないので、口を持たない関数にした。

## 切り替えの1コミットで入れる物（人が入れる。ここでは触っていない）

| 場所 | 今（Python の道具） | 差し替え後 |
|---|---|---|
| 検査 IA | `tools/check_impact.py verify --base {base}` | `loopctl dev checkplan verify --base {base}` |
| 検査 QF | `tools/flaky_quarantine.py verify` | `loopctl dev checkplan quarantine verify` |
| 検査 T1 | `tools/tla_check.py` | `loopctl dev tlacheck` |
| 検査 GO1 | `tools/golangci_lint.py samples｜run`・`tools/declscope_lint.py samples｜run` | `loopctl dev lintrun golangci samples｜run`・`loopctl dev lintrun declscope samples｜run` |
| 検査の表の組 | `P`・`TLA`・`GOL`・`IMP` の globs が Python の道具を指す | Go の置き場（`internal/devtools/checkplan/**` ほか）を指す |
| 性質の守りのフック | `tools/check_plan.py` などを守る先に持つ | `internal/devtools/checkplan/**`・`cmd/loopctl/dev.go` を守る先に足す |
| 呼ぶ側 | `tools/check_plan.py plan｜run` | `loopctl dev checkplan plan｜run`（引数は同じ） |
