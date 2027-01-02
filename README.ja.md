<div align="center">

[English](README.md) | 日本語

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.svg">
  <img src="docs/images/logo-light.svg" alt="Improvement Loop" width="400">
</picture>

# improvement-loop-skills

**困りごとを置いておけば、AI が「選ぶ、確かめる、作る、PR を出す」まで無人で進めるスキル集です。**

![版 1.33.0](https://img.shields.io/badge/版-1.33.0-3e481d?style=flat-square)
![Claude Code のプラグイン](https://img.shields.io/badge/Claude_Code-プラグイン-74834a?style=flat-square)
![ライセンス MIT](https://img.shields.io/badge/ライセンス-MIT-74834a?style=flat-square)
![無人で回す](https://img.shields.io/badge/動かし方-無人で定時実行-f0ad0a?style=flat-square)

[導入手順](#導入手順)・[画面](#画面)・[仕組み](#仕組み)・[言葉](GLOSSARY.md)・[変更履歴](CHANGELOG.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/hero-dark.png">
  <img src="docs/images/hero-light.png" alt="困りごとを置けば、PR まで進む。選ぶ、確かめる、作る、PR を出すまでを AI が無人で進め、マージはあなたが決める。" width="838">
</picture>

人は要求を置き、できあがった PR と証拠を見てマージするかどうかを決めます。

日本語と英語で使えます。ループが出す言葉は設定で決まり（`loopctl init --lang ja`）、AI が PR と問いを書くのは、その1つの言語だけです。Loop Board の表示の言語は、これとは別に選べます。詳しい文書は日本語だけです。

| 読み手 | 最初に読むところ |
|---|---|
| 初めて見る人 | [なぜこの形か](#なぜこの形か) → [画面](#画面) |
| 入れて回す人 | [導入手順](#導入手順) → [あなたはいつ呼ばれる？](#あなたはいつ呼ばれる) |
| このスキル集を直す人 | [仕組み](#仕組み) → [付録](#付録) → [CONTRIBUTING.md](CONTRIBUTING.md) |

## なぜこの形か

| AI に任せると起きがちなこと | このスキル集の答え |
|---|---|
| 起こすたびに違うステップへ進み、理由が残らない | 次のステップと通過判定は、エンジンのコードが記録から決める |
| 「できました」の申告だけで、満たしたかが分からない | 検査はエンジンが自分で回し、受け入れの条件は証拠で確かめる |
| 弱い案を何度も直して通してしまう | 優先度が低い AI の案や、前提が成り立たない案は採らない |
| 途中で落ちると、どこから続けるか分からない | 記録から状態を作り直し、止まったステップから続ける |

## 画面

進み具合を見て、答えと指示を送る画面が Loop Board です。Mac の[アプリ](apps/desktop/README.md)か、ブラウザで開けます。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/progress-dark.png">
  <img src="docs/images/progress-light.png" alt="進捗の画面。受け付け・設計・実装・検査とレビュー・マージ待ちの5列に、要求のカードが並ぶ。" width="838">
</picture>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/question-dark.png">
    <img src="docs/images/question-light.png" alt="問いの画面。何が起きたか・選択肢・推す理由を読み、選んだ答えを送る。" width="49%">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/approve-dark.png">
    <img src="docs/images/approve-light.png" alt="PR の画面。概要・検査の結果・本文を見て、Approve とマージをする。" width="49%">
  </picture>
</p>

| したいこと | 画面の場所 |
|---|---|
| 要求がどこまで進んだかを見る。カードを押すと、通ったステップと受け渡しが分かる | 「進捗」 |
| 問いに答える。失敗が続いたテーマに指示を選ぶ | 「あなたの対応待ち」 |
| 進行中の要求に追加の指定を送る。次の周への要求を出す | 「追加で指定する」 |
| PR の概要・検査・本文を見る。Approve とマージは Mac のアプリから行う | 「マージと完了」 |

表示の言語は、画面の「表示する言語」で切り替えます。見方は [Loop Board の README](skills/improvement-loop/board/README.md) にあります。

## 導入手順

要るのは、[Node.js](https://nodejs.org/)（18 以上）・Claude Code・[GitHub CLI](https://cli.github.com/)（`gh`）と、書き込める GitHub のリポジトリです。Mac と Linux で動きます。

### 1. 入れる

```bash
npm install -g improvement-loop
```

### 2. 対象のリポジトリで準備する

```bash
cd my-app
loopctl init
```

リポジトリを読んで、設定の案を見せます。確かめるのは、検査のコマンドが合っているかだけです。違えば `n` で書き直せます。

```text
対象: you/my-app（main）  ~/my-app
準備: npm ci（package-lock.json から）
検査: npm run check（package.json から）
ビルド: npm run build（package.json から）
独立レビュー: codex exec --sandbox read-only
エージェント: claude -p --permission-mode auto（編集とコマンドは、Claude Code の自動の確認を通る）
回す量: 3周（1周に2件まで）
場所: ~/agent-reports/my-app-1
入れる物: Claude Code のスキルとフック・Loop Board（~/Applications）
言語: 日本語（English は --lang en）

この内容で作りますか？ [Y/n]
```

### 3. 困りごとを置いて、回す

```bash
loopctl request "読み取りに失敗したとき、理由が分からない"
loopctl runner
```

何も置かなければ、AI が直す所を自分で探します。3周（1周に PR 2本まで）を終えるか、Ctrl+C で止めるまで動き続けます。

### 4. PR を見て決める

```bash
open ~/Applications/"Loop Board.app"
```

画面で進み具合を見て、問いが来たら答えます。PR ができたら、内容を見てマージするかを決めます。Linux では `loopctl status` か、[ブラウザの画面](skills/improvement-loop/references/setup.md#loop-board-を起こす任意)で見ます。

| したいこと | すること |
|---|---|
| 端末を閉じても、夜の間も回し続ける | [無人で回し続ける](skills/improvement-loop/references/setup.md#5-無人で回し続ける) |
| 全部の周が終わった後に、続きを回す | もう一度 `loopctl init` を流す。前の設定を引き継ぐ |
| 新しい版にする | ランナーを止めて、`npm install -g improvement-loop@latest && loopctl setup`（[気をつけること](skills/improvement-loop/references/setup.md#スキル集を更新するとき古い記録設定との互換)） |
| 設定を細かく決める | [作った設定を見直す](skills/improvement-loop/references/setup.md#作った設定を見直す) |
| スキルを1つだけ使う・ソースから入れる | [ほかの入れ方](skills/improvement-loop/references/setup.md#ほかの入れ方) |
| うまく進まない | [1周目の後に確かめること](skills/improvement-loop/references/setup.md#1周目の後に確かめること) |

## あなたはいつ呼ばれる？

```mermaid
flowchart LR
  A0(["始める<br/>最初に1回、自分で"])
  subgraph L["ループが進めて、あなたを呼ぶ場面"]
    Q["問い<br/>AI が判断を求める"]
    E["エスカレーション<br/>失敗が続いて上限に当たった"]
    P["PR ができた"]
  end
  N["知らせ<br/>通知のコマンド・Loop Board<br/>loopctl status"]
  YA(["答える"])
  YI(["指示を選ぶ<br/>もう一度・このテーマをやめる・ループを止める"])
  YM(["マージするか決める<br/>Mac のアプリか GitHub で"])
  GO["そのテーマが続く<br/>ほかのテーマは止まらない"]

  A0 -->|ループが進む| L
  Q --> N --> YA --> GO
  E --> N --> YI --> GO
  P --> YM

  classDef you fill:#fff3b0,stroke:#b59b00,color:#000
  class A0,YA,YI,YM you
```

| 場面 | すること |
|---|---|
| 始める | `loopctl runner` |
| 次の周への要求を足す | `loopctl request "<困りごと>"` |
| 問いに答える | `loopctl answer --lane <レーン> --question <問い> --choice <選択肢>` |
| 進行中の要求に、追加の指定を送る | `loopctl steer --lane <レーン> --text <文>` |
| 指示を選ぶ | `loopctl runner instruct --lane <レーン> retry`（もう一度）か `abandon`（やめる）。もう一度のときに決めたことは、`--text '<決めたこと>'` を足すと、後のエージェントの依頼文に必ず載る。ループごと止めるのは `loopctl runner instruct halt` |
| あなたの対応待ちを見る | Loop Board か、`loopctl status`。答えと指示は画面からも送れる |
| マージ | Mac のアプリの「マージと完了」か、GitHub で。ループは既定ではマージしない |

どれも、対象のリポジトリの中で打ちます。ほかの場所から打つときは、`--config <設定>` を付けます。

PR はループの知らせには出ず、GitHub の通知で分かります。答えは、そのステップが通るまで、毎回の依頼文に入ります。知らせのコマンドの書き方は [setup.md の「問いと予期せぬ停止の通知」](skills/improvement-loop/references/setup.md#問いと予期せぬ停止の通知任意)にあります。

## 仕組み

読み手の問いごとに、1つの図で答えます。細目はリンク先にあります。

### 読む前に

| 言葉 | 意味 |
|---|---|
| ループ | 1つのリポジトリに対して回す改善の仕組みと、その記録・設定のフォルダ |
| 周 | 要求を選んでから振り返るまでの1回り |
| テーマ | 周で採った要求1つ。PR 1本になる |
| ステップ | 1周の中の処理。8つある |
| エンジン | 記録を読み、次のステップと通過判定を決める部分。判断はしない |
| ランナー | エンジンに次を聞き、エージェントを起こし、結果を記録に書く、を繰り返すプログラム |
| エージェント | 1つのステップの仕事を、新しい文脈でする AI |
| 通過判定 | 次へ進んでよいかを、エンジンが記録だけから決めるもの |
| 記録 | 1行ずつ足すだけのファイル1本。状態は毎回ここから作り直す |
| エスカレーション | 失敗が続いて上限に当たったとき、自動で直すのをやめて人に渡すこと。渡したテーマ（かループ全体）は予期せぬ停止になる |

ほかの言葉は [GLOSSARY.md](GLOSSARY.md) にあります。

### 全体はどう動く？

```mermaid
flowchart LR
  YOU(["あなた"])
  subgraph LOOP["loopctl（実行ファイル1本）"]
    RUN["ランナー<br/>ずっと動く・時間を見張る"]
    ENG["エンジン<br/>次を決める・通過判定"]
    REC[("記録<br/>1行ずつ足す")]
    STEP["1回の実行の子プロセス<br/>用意・後の確かめ"]
  end
  AG["エージェント<br/>AI が仕事をする"]
  GIT[("git・GitHub")]
  BOARD["Loop Board<br/>ブラウザか Mac のアプリ"]

  YOU -->|始める| RUN
  YOU -->|答える・指示する| REC
  RUN -->|次は？| ENG
  ENG -->|読む| REC
  RUN -->|書く| REC
  RUN -->|起こす| STEP
  STEP -->|起こす| AG
  STEP -->|作業の場所・draft の PR| GIT
  AG -->|コードを書く| GIT
  YOU -->|見る・押す| BOARD
  BOARD -->|読む| REC
  BOARD -->|答え・指示| REC
  BOARD -->|再開| RUN

  classDef you fill:#fff3b0,stroke:#b59b00,color:#000
  class YOU you
```

- ランナーとエンジンは同じプロセスで動きます。ランナーが落ちても、OS が起こし直します。
- エンジンのコードは2か所で動きます。
  - ランナーと同じプロセスの中: 記録を読み、次のステップと通過判定を決める。
  - 1回の実行ごとに起こす子プロセス（`loopctl step`）の中: 作業の場所を用意し、エージェントを起こし、返答を確かめて結果のファイルに書く。検査と PR は、エージェントでなくここのコードがする。
- 子プロセスは記録に書きません。結果のファイルをランナーが読み、エンジンが記録の行にします。
- 記録に書くのは、ランナーとあなたのコマンド（答え・指示・再開）だけです。
- Loop Board は記録には直に書かず、端末で打つのと同じコマンドを起こします。

### 1周はどう流れる？

```mermaid
flowchart TB
  S1["① 要求の採否<br/>AI が採点して採るものを決める"]
  subgraph TH["テーマごと（いくつも同時に進む）"]
    direction LR
    S2["② 要件と設計<br/>AI"] --> S3["③ スライスの実装<br/>AI"]
    S3 --> S4["④ 機械の検査<br/>エンジン"]
    S4 --> S5["⑤ 独立レビューと直し<br/>別系統の AI"]
    S5 --> S6["⑥ 受け入れの確かめ<br/>AI が動かす"]
    S6 --> S7["⑦ PR の公開<br/>エンジン"]
    S4 & S5 & S6 & S7 -.->|戻す| S3
    S3 -.->|戻す| S2
  end
  S8["⑧ 数字と振り返り<br/>エンジンが数え、AI が振り返る"]
  S1 -->|採った要求1つがテーマ1つ| TH
  TH -->|どのテーマも閉じたら| S8
  S8 -.->|次の周| S1

  classDef eng fill:#fff4e5,stroke:#d9822b,color:#000
  classDef ai fill:#e8f0fe,stroke:#4a6fd1,color:#000
  class S4,S7,S8 eng
  class S1,S2,S3,S5,S6 ai
```

- 通過判定は①〜⑧のどのステップにも1つずつ、合わせて8つです。どれも記録だけから、次の5つの値のどれかを返します。

  | 値 | 中身 |
  |---|---|
  | 通す | 次のステップへ進む |
  | やり直す | 同じステップをもう一度。理由を次の依頼文に入れる |
  | 戻す | 前のステップへ戻す。④〜⑦で落ちたら③へ、③で要件が事実と合わないと分かったら②へ。直しのコミットが入ったら、前に通った⑤と⑥ももう一度通す |
  | 問う | あなたに問いを出し、そのテーマは答え待ちになる |
  | 打ち切る | 採ったテーマをやめる |

- ④はエンジンが検査のコマンドを回します。⑥はエージェントがアプリを実際に動かし、受け入れの条件ごとに満たすかを証拠つきで返します。
- ③はスライス（受け入れの条件の一部を受け持つ小さな単位）ごとに走り、テーマのブランチへ取り込みます。触るファイルが重ならないスライスは同時に進みます。
- ⑦は draft の PR を出し、マージを待たずに⑧へ進みます。
- ステップの表の元になる定義は [`internal/engine/domain/step/table.go`](internal/engine/domain/step/table.go) にあり、`go run ./cmd/loopctl contract` が同じ名前を出します。

### 失敗したら・止まったら何が起きる？

```mermaid
flowchart TB
  F["実行が通らなかった"] --> K{"何が起きた？"}
  K -->|返答が無い・形が違う・時間切れ| R1["同じステップをやり直す"]
  K -->|検査・レビュー・受け入れ・PR の前の検査で落ちた| R2["実装へ戻す"]
  K -->|使用量の上限・提供元につながらない| R3["明けの時刻まで待つ<br/>試行に数えない"]
  K -->|ランナーや PC が落ちた| R4["OS がランナーを起こし直す<br/>記録から続ける"]
  K -->|権限に断られた| R5["断りの文を渡してやり直す"]
  R1 & R2 & R3 & R4 & R5 --> LIM{"上限に当たった？"}
  LIM -->|まだ| GO["ループが自分で続ける"]
  LIM -->|当たった| ESC["エスカレーション<br/>そのテーマだけ止める"]
  STUCK["エンジンが次を決められない<br/>状態が続いた"] --> ESCL["ループ全体の<br/>エスカレーション"]
  ESC --> NOTE["あなたへ知らせる"]
  ESCL --> NOTE
  NOTE --> YOU(["指示を選ぶ"])

  classDef bad fill:#fde8e8,stroke:#c0392b,color:#000
  classDef you fill:#fff3b0,stroke:#b59b00,color:#000
  class ESC,ESCL bad
  class YOU you
```

ループが黙って止まることはありません。止まるのは、全部の周が終わったとき・あなたの答えを待つとき・エスカレーション（予期せぬ停止）のときのどれかで、後ろの2つは必ず知らせます。

| 上限（当たるとエスカレーション） | 値 |
|---|---|
| 1回の実行の時間 | 実装90分、検査と受け入れの確かめ60分、ほか20分。過ぎたら止めてやり直す |
| 同じステップの試行 | 3回。実装は5回 |
| レビューと直しの往復 | 2往復。後に中の指摘だけ残れば PR の本文に書いて進む。高か、受け入れの条件を満たさないと名指しした指摘（深刻度が低でも中として扱う）が残れば進まず、レビューの試行の上限（3回）でエスカレーション。差し戻しの直しには、同じファイルへ2回以上続けて出た低の指摘も回数を添えて渡す。テーマに「もう一度」を選ぶと0から数え直す |
| 待つ（再スケジュール） | 1つのステップで6回か、合わせて6時間 |
| 同じ断り（権限に断られた） | 2回続いたら。始める前の事前点検で断られたら、その場で |
| テーマ全体 | 試行の合計100回・実行中の時間の合計10時間・トークン150M |
| ランナーの起こし直し | 1時間に4回目で |

上限の値は [`internal/record/domain/limit.go`](internal/record/domain/limit.go) とステップの表で定義しています。ランナーの状態の移りは仕様（TLA+）の [`internal/runner/spec/Runner.tla`](internal/runner/spec/Runner.tla) で、全状態の検査で確かめます。

## 安全の守り

| 守り | 中身 |
|---|---|
| マージ | 既定ではしない。人が Mac のアプリか GitHub で決める。ループのエージェントによるマージと draft の解除は、ガードのフックが断る |
| push と PR | エージェントは push しない。PR はエンジンが draft で出す。ガードのフックが確認を省くのは、決めた接頭辞のブランチへの push と PR の操作だけ |
| 守るファイル | 性質の台帳・性質のテスト・通過判定のコードを黙って弱める編集は、フック（`loopctl hook property-guard`）が断る |
| 本番と秘密情報 | デプロイ・本番のデータベースの操作はしない。鍵やトークンを記録・PR・ログに書かない |

決まりの全体と止め方は [setup.md の「安全のための決まりと止め方」](skills/improvement-loop/references/setup.md#安全のための決まりと止め方)にあります。

## 入っているスキル

`skills/` の下に、10個のスキルと、ループ全体の資料のフォルダ `improvement-loop` があります。ループの順に並べると次のとおりです。

| ステップ | スキル | ひとことで |
|---|---|---|
| 全体 | `improvement-loop`（資料のフォルダ） | 導入の手順（[setup.md](skills/improvement-loop/references/setup.md)）・設定の例・[Loop Board](skills/improvement-loop/board/README.md) を持つ |
| 集める | [`improvement-candidates`](skills/improvement-candidates/SKILL.md) | コードと市場の情報から、改善の候補と新しい施策を洗い出す |
| 集める・要件 | [`requirement-definition`](skills/requirement-definition/SKILL.md) | 要求を同じ形の要求票に揃え、採った要求の要件定義書を書く |
| 選ぶ・確かめる | [`requirement-impact-review`](skills/requirement-impact-review/SKILL.md) | 要求票に優先度を付けて採否を決め、採ったものの前提をコードで確かめて前提確認票に書く |
| 選ぶ・確かめる | [`ui-audit`](skills/ui-audit/SKILL.md) | 画面の整理がテーマの周だけ、画面を基準に照らして審査し、直し方を出す |
| 設計 | [`improvement-design`](skills/improvement-design/SKILL.md) | 要件定義書と前提確認票から、設計とテストの設計書を書く |
| 作る・PR | [`implement-with-evidence`](skills/implement-with-evidence/SKILL.md) | テーマごとの worktree で実装し、証拠（テストの結果や動かした記録）付きの PR を出す |
| 確かめる | [`diff-second-opinion`](skills/diff-second-opinion/SKILL.md) | 差分を別系統の AI（例: codex）に1回レビューさせる（独立レビュー） |
| 単体用 | [`pr-body-writing`](skills/pr-body-writing/SKILL.md) | PR 本文の書き方の元になる文書。ループは `implement-with-evidence` にある写しを使う |
| 単体用 | [`design-review`](skills/design-review/SKILL.md) | 設計書を、論理・要件・法務・別系統の AI の4方向からレビューする |
| 単体用 | [`design-revise`](skills/design-revise/SKILL.md) | レビューで残った直せる指摘だけで、設計書を直す |

「単体用」の3つは、ループからは呼ばれません。設計書のレビューだけを頼みたいときなどに、そのまま使えます。

## 付録

### 資料の地図

| 知りたいこと | 読むもの |
|---|---|
| 導入から定時実行まで | [setup.md](skills/improvement-loop/references/setup.md) |
| 言葉の定義・ステップと通過判定の値・記録の行の種類 | [GLOSSARY.md](GLOSSARY.md) |
| ステップごとの依頼文の雛形 | [`internal/engine/infrastructure/templates/text/`](internal/engine/infrastructure/templates/text) |
| 通しの筋書きの試験 | [`internal/scenario/README.md`](internal/scenario/README.md) |
| 開発の道具（検査の選び方・台帳・予算・生成） | [`internal/devtools/checkplan/README.md`](internal/devtools/checkplan/README.md)・[`internal/devtools/ledger/README.md`](internal/devtools/ledger/README.md) |
| フックの配り方 | [`plugins/improvement-loop-guards/bin/README.md`](plugins/improvement-loop-guards/bin/README.md) |
| 進み具合の画面 | [Loop Board の README](skills/improvement-loop/board/README.md) |
| 画面を Mac のアプリで開く | [アプリの README](apps/desktop/README.md) |
| 版ごとの変更 | [CHANGELOG.md](CHANGELOG.md) |
| 更新するとき、古い記録・設定との互換 | [setup.md の「スキル集を更新するとき」](skills/improvement-loop/references/setup.md#スキル集を更新するとき古い記録設定との互換) |
| ループのエージェントが判断の元にする原則 | [principles.md](internal/engine/infrastructure/templates/principles.md) |
| このスキル集を直す・テストする | [CONTRIBUTING.md](CONTRIBUTING.md) |

### リポジトリの構成

```text
.claude-plugin/                   プラグインの一覧とスキル集のプラグイン
skills/<name>/                    各スキルの SKILL.md と references/
skills/improvement-loop/board/    Loop Board の画面（TypeScript）
plugins/improvement-loop-guards/  ガードのフック（判定は loopctl hook）
apps/desktop/                     Loop Board の Mac アプリ
cmd/loopctl/                      実行ファイルの入口
internal/                         エンジン・記録・ランナー・Loop Board の配る側・フック・開発の道具・通しの筋書き
testdata/                         返答・フックなどの固めた見本
docs/images/                      この README の絵
GLOSSARY.md                       言葉の定義（ユビキタス言語）
tools/                            検査の表・台帳・Go の lint
```

このスキル集を直すときの決まりは [CONTRIBUTING.md](CONTRIBUTING.md) にあります。このリポジトリ自身の検査は差分に関係するものだけを選んで回せます（`go run ./cmd/loopctl dev checkplan plan`）。

### コードの分け方

```mermaid
flowchart TB
  subgraph OUT["Frameworks and Drivers：git・GitHub・claude・codex・OS・記録のファイル"]
    subgraph ADP["Interface Adapters（interface・infrastructure・cmd）"]
      CMD["Command<br/>loopctl のサブコマンド"]
      CTL["Controller<br/>ランナーを回す・1回の実行を起こす"]
      PRE["Presenter<br/>記録の1行・対応待ちの文"]
      GW["Gateway<br/>インターフェースを満たす実装"]
      INF["Infrastructure<br/>外のコマンドを起こす"]
      subgraph UC["UseCase（application）"]
        UCN["エンジン：次を決める<br/>1回の実行の手順<br/>ランナー：起こす・見張る"]
        subgraph EN["Entity（domain）"]
          ENN["ステップの表・上限<br/>記録の行の型・レーンの状態"]
        end
      end
    end
  end
  CMD --> CTL --> UCN --> ENN
  UCN -.->|インターフェースを通して呼ぶ| GW
  UCN -.->|インターフェースを通して呼ぶ| PRE
  GW --> INF
```

矢印は呼ぶ向きです。内の層は外の層を知りません。点線は、UseCase の側に置いたインターフェースを外の層が満たすので、import の向きが呼ぶ向きと逆になります。許していない向きの import は、層の検査（[`internal/archrule`](internal/archrule)。向きの表は `tools/gorules/rules.go` の `AllowedImports`）が `go test` で止めます。

| 層 | 場所 | 中身の例 |
|---|---|---|
| Entity | `internal/*/domain` | ステップの表（`engine/domain/step`）・上限と記録の行の型（`record/domain`） |
| UseCase | `internal/*/application` | 次を決める（`engine/application/engine`）・1回の実行の手順（`engine/application/wrap`）・ランナー（`runner/application`） |
| Gateway・Infrastructure | `internal/*/infrastructure` | git（`worktree`）・検査（`check`）・PR（`publish`）・エージェント（`agent`）・事前点検（`preflight`）・知らせ（`notice`）・記録のファイル（`recordfile`） |
| Controller・Presenter・Command | `internal/*/interface`・`cmd/loopctl` | ランナーの入口（`runnercli`）・1回の実行の入口（`stepcli`）・start・status・answer（`enginecli`） |

#### Gateway と Infrastructure の関係

UseCase は、自分が要るインターフェースを自分の側に置いて呼びます。Gateway はそのインターフェースに合わせた実装で、中で外のコマンドを起こします（そこが Infrastructure）。つなぐのは入口で、起動のときに実装を差し込みます。git の例を1本たどると次のとおりです。

```mermaid
flowchart TB
  ENTRY["入口（interface）<br/>起動のときに組み立てる"]
  subgraph APP["UseCase（application）"]
    U["1回の実行の手順"]
    I["git のインターフェース<br/>UseCase の側に置く"]
    U -->|呼ぶ| I
  end
  subgraph INFRA["infrastructure の git のパッケージ"]
    G["Gateway<br/>インターフェースを満たす"]
    T["Infrastructure<br/>時間の上限つきで<br/>git を起こす"]
    G -->|中で使う| T
  end
  GIT[("git")]

  ENTRY -->|差し込む| U
  ENTRY -->|作る| G
  G -.->|満たす| I
  T -->|起こす| GIT

  classDef ext fill:#eeeeee,stroke:#777,color:#000
  class GIT ext
```

- UseCase から Gateway へは import しません。矢印が逆向き（点線）なのは、Gateway が UseCase の側のインターフェースを知っているからです。
- 試験では同じインターフェースに替え玉を差し込みます。外のコマンドを起こさずに手順を確かめられます。

| 図の箱 | 型・場所 |
|---|---|
| git のインターフェース | `WorktreePort`（[`internal/engine/application/wrap/ports.go`](internal/engine/application/wrap/ports.go)） |
| Gateway | `NewWorktree` が返す型（[`internal/engine/infrastructure/worktree/git.go`](internal/engine/infrastructure/worktree/git.go)） |
| Infrastructure | `bounded.Command`（[`internal/platform/infrastructure/bounded`](internal/platform/infrastructure/bounded)）。時間切れになると、孫プロセスの終了を待たずに戻る |
| 入口 | `productionDeps`（[`internal/engine/interface/stepcli/deps.go`](internal/engine/interface/stepcli/deps.go)） |

ほかのインターフェースも同じ形です。どの実装のパッケージも、インターフェースを満たす型（Gateway）と、外のコマンドを起こす所（Infrastructure）を1つのパッケージの中に持ちます。

| インターフェース（場所） | 実装のパッケージ | 起こす外のもの |
|---|---|---|
| `CheckPort`（`engine/application/wrap`） | `engine/infrastructure/check` | 検査のコマンド（`loopctl dev checkplan` か設定の `check-command`） |
| `PublishPort`（同上） | `engine/infrastructure/publish` | `gh` と PR を出すスクリプト |
| `AgentPort`（同上） | `engine/infrastructure/agent` | claude・codex など設定のコマンド |
| `PreflightPort`（`runner/application`） | `runner/infrastructure/preflight` | git・gh・ガードのフックの空打ち |
| `NoticePort`（同上） | `runner/infrastructure/notice` | 設定の通知のコマンド |
| `ProcessPort`（同上） | `runner/infrastructure/process` | OS のプロセスの組 |
| `RecordPort`（`record/application/record`） | `record/infrastructure/recordfile` | 記録のファイルと OS のロック |
| `EnginePort`（`runner/application`） | `cmd/loopctl/runner.go` がエンジンを渡す | 同じプロセスのエンジン（ランナーとエンジンは互いの実装を import しないので、両方を知る入口がつなぐ） |

ランナーの側の組み立ては [`internal/runner/interface/runnercli/run.go`](internal/runner/interface/runnercli/run.go) です。

### 品質をどう守る？

決定論的にするとは、まず lint で止めることです。見つけた穴は、それを止められる機械のうち、いちばん手前のものに移します。

```mermaid
flowchart LR
  D["差分"] --> SEL["回す検査を選ぶ<br/>差分から"]
  SEL --> L1["1. lint<br/>自前の規則・golangci-lint<br/>宣言の範囲"]
  L1 --> L2["2. 層の検査<br/>import の向き"]
  L2 --> L3["3. テスト・性質のテスト"]
  L3 --> L4["4. 変異<br/>守るコードを壊すと落ちるか"]
  L4 --> L5["5. 仕様（TLA+）<br/>全状態の検査"]
  L5 --> L6["6. 予算<br/>数と行数の上限"]
  LR1[("lint の規則の台帳<br/>本物の不具合を止めた規則だけ")] -.-> L1
  LR2[("性質の台帳")] -.-> L3
  LR2 -.-> L4
  G["守るファイル<br/>エージェントは黙って弱められない<br/>変えたら人のマージ"] -.-> LR1
  G -.-> LR2
```

| 守り | 中身 | 詳しく |
|---|---|---|
| lint | 自前の規則（`tools/gorules`）・golangci-lint・宣言をファイルに閉じる declscope。darwin・linux・windows の3つで回す | [CONTRIBUTING.md の「Go の lint」](CONTRIBUTING.md#go-の-lint) |
| lint の規則の台帳 | 規則ごとに、元の不具合のコミットと直したコミットを書き、そこで鳴ることを試験が確かめる | [「lint の規則の台帳」](CONTRIBUTING.md#lint-の規則の台帳) |
| 性質の台帳と変異 | 直したバグを、種を固定した乱択のテストで止める。守るコードを壊してもテストが落ちなければ不合格 | [「性質の台帳」](CONTRIBUTING.md#性質の台帳) |
| 仕様（TLA+） | ランナーの状態の移りを、決めた大きさの全部の状態で確かめる | [「仕様（TLA+）」](CONTRIBUTING.md#仕様tla) |
| 予算 | ステップ・通過判定・記録の行の種類の数と、コードの行数の上限。上げるのは人だけ | `go run ./cmd/loopctl dev budget` |
| 検査の選び方 | 差分から回す検査を選ぶ表（`tools/check-plan.json`） | [「検査の選び方」](CONTRIBUTING.md#検査の選び方) |

ループが対象のリポジトリの重大な指摘を直すときも、考え方は同じです。直しを戻すと落ちる試験か lint の規則（直しのガード）をエージェントに付けさせ、エンジンが直す前と後の両方で回して確かめます。

## ライセンス

MIT（[`LICENSE`](LICENSE)）
