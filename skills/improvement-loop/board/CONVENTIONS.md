# Loop Board のコーディング規約

Loop Board は、改善ループの進み具合を手元で見る画面。画面のデータ `board.json` と、開いた要求の中身 `theme.json`（道と受け渡し）は、エンジン（Go の `loopctl`）の記録から配る側が作る。画面は記録に直に書かず、配る側の送る口（`POST /answer` など。全部は14章の PY3）へ送る（21章）。
この文書は、その画面のコードの決まりを1か所に置く。案から変えた所は「17. 案から変えたこと」に理由とともに並べる。値と部品の表（色・字・余白・角丸・部品ごとの役割と状態）は [DESIGN-SYSTEM.md](DESIGN-SYSTEM.md) に置く。

## 0. 読み方

- 決まりは章ごとの表に並べる。列は次の3つ。
  - 記号（`FL1` など。検査のメッセージと見本の名前がこの記号を指す）
  - 決まり（何を・なぜ。1行）
  - 止める仕組み（先頭が主な仕組み）
- 破ってはいけない決まりは、コード・lint・検査で止める。文書の決まりだけにしない。
- 止める仕組みが「レビューだけ」の決まりは3つに絞った（CM4・NM4・AC6）。
- 「スクリーンショットの確かめ」とある決まりは、落ちる検査が無い。画面を撮って、人かエージェントが目で見る（TS8）。
- 抑制のコメントで検査を外さない。誤検知のときは、メッセージのとおりに書き直す。
- 置き場の表・層の表・許す依存の表を直すときは、同じ PR で `lint/tests` の見本も直す。見本が鳴らない検査は壊れている（TS6）。

### 0.1 止める仕組みと走る時

| 仕組み | 設定・置き場 | 走る時 |
|---|---|---|
| Biome（規則と GritQL のプラグイン） | `biome.jsonc`・`lint/*.grit` | `pnpm check` |
| oxlint（型を見る規則） | `.oxlintrc.json` | `pnpm check` |
| tsc | `tsconfig.json`・`tsconfig.domain.json`・`tsconfig.scripts.json` | `pnpm check` |
| 自前の検査 | `scripts/check-policy.ts`・`check-comments.ts`・`check-styles.ts`・`test-lint-rules.ts` | `pnpm check` |
| Vitest | `vitest.config.ts`・`test/` | `pnpm check` |
| 頭の行・カードの題・列の見出しの収まりと、横のはみ出しの測定（実際のブラウザ）。「マージと完了」の下の欄が画面の中に見えていて焦点を隠さないことと、「マージできます」の数が届いてもカードが動かないことも見る | `scripts/test-name-fit.ts` | `pnpm check` の `test:fit`（Chrome が無ければ飛ばす） |
| 測定で起こす Chrome は必ず止める（時間切れで親を失った Chrome が残ったため）。Chrome は直接起こさず、見張り役（`scripts/chrome-watchdog.ts`）を detached で起こし、見張り役が自分のグループの中で起こす。一時ディレクトリは見張り役が作る。親との stdin のパイプが閉じたら（親が正常終了・例外・シグナル・SIGKILL のどれでも）、見張り役が Chrome とその子を全部止め、一時ディレクトリも消す（削除が失敗してもグループへの SIGKILL は行う）。見張り役自身が SIGKILL されたときだけ Chrome が残りうる。他人のプロセスを ps で探して止める処理は持たない（pkill もしない）。親のシグナルは Chrome を止め、以後の起動を拒み、同じシグナルで自分を止め直す。親は見張り役が終わった後の番号へは kill を送らない。Chrome を起こす所は `scripts/chrome-guard.ts` を通す | `scripts/chrome-guard.ts`・`scripts/chrome-watchdog.ts`・`scripts/test-chrome-guard.ts`・`scripts/test-chrome-scripts.ts`（本物の Chrome を使わず、親の SIGKILL・シグナル・例外・見張り役が先に死ぬ・削除の失敗・出力の上限と閉じない場合・起こせなかったとき・出力の日本語・test-name-fit を偽 Chrome で起こした後の残りを確かめる。build の後で dist が無ければ落ちる） | `pnpm check`（`test:chrome-scripts`） |
| pnpm の設定 | `pnpm-workspace.yaml`・`pnpm-lock.yaml` | `pnpm install`・`pnpm check` の頭 |
| スクリーンショットの確かめ（画面の見た目・字・並び・焦点の移り） | ―（撮った画像を自動で比べる検査は無い） | 画面を変えたエージェントが前後を撮るとき・ループの「動かして確かめる」ステップ・PR を見る人 |
| レビューだけ | ― | 実装の後の整合性の確かめ（codex を1回。枠の上限のときは Fable 1本） |

`pnpm check` の順は次のとおり。

1. lock の一致
2. Biome
3. oxlint
4. 方針の検査
5. コメントの検査
6. 見た目の値の検査
7. 検査の見本の試験（流れの名前の判定の試験・Chrome を止める仕組みの試験 `test-chrome-guard.ts` を含む）
8. 型
9. テスト
10. 組み立て
11. 偽の Chrome で測定のスクリプトを動かす試験（`test:chrome-scripts`）
12. 実際のブラウザでの測定（頭の行・カードの題・列の見出し・終わった周の数字の収まり、「マージと完了」の下の欄 `test:fit`）
13. 組み立てた物の検査（外の URL・ライセンスの文だけ。dist は git に入れないので、src との食い違いは見ない）


### 0.2 置き場の全体

```mermaid
flowchart LR
  core["loopctl（Go のエンジン）の記録"] --> bj["board.json（配る側が作る）"]
  srv["Go の配る側<br/>（配る・送る口の守り）"] -->|読む| bj
  srv -->|守りを通った操作| ans["loopctl の答え・指示・再開・追加の指定（記録）<br/>次の周への要求（要求の受け箱）<br/>Approve・draft・マージ（GitHub）"]
  srv -->|配る| dist["組み立て済みの dist<br/>（使う端末の Docker で組み立て、書ける置き場に置く。git に入れない）"]
  dist --> ui["画面（React・Astryx）"]
  ui -->|fetch| srv
  ui -->|POST の送る口（14章の PY3。合言葉つき）| srv
```

画面の中の層と、読んでよい向きは次のとおり（矢印は「読む」）。

```mermaid
flowchart TB
  main["main.tsx"] --> composition
  composition --> infrastructure
  composition --> application
  composition --> app["interface/app"]
  interface --> application
  interface --> domain
  application --> domain
  infrastructure --> ports["application/ports"]
  domain --> types["contract/loop-board.types（型だけ）"]
  infrastructure --> contract["contract（zod）"]
```

## 1. フォルダと層（FL）

画面の層は、全体の決まりの4層（domain・application・infrastructure・interface）に次の2つを足す。

- `contract`: `board.json` の形を置く
- `composition`: 口を結ぶ

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| FL1 | `src` の下は置き場の表の行だけに置く。直下は `main.tsx` だけ。表に無い置き場は層の検査の範囲から外れうるため | 自前の検査（`check-policy.ts` の `PLACEMENTS`） |
| FL2 | `.tsx` は `interface/` と `main.tsx` だけに置く。JSX を描く所を1つの層に閉じるため | 自前の検査（同上） |
| FL3 | domain は同期の純粋な計算だけを書く（`async`・`Promise`・`then` を書かない）。同じ入力なら同じ出力にして、テストで全部の分岐を通すため | Biome（`lint/domain-pure.grit`） |
| FL4 | domain・contract・application は、今の時刻・乱数・`Intl`・DOM を自分で読まない。時刻は時計の口から引数で受ける。同じ `board.json` と同じ時刻なら同じ画面にするため | Biome（`lint/no-clock-random-in-domain.grit`）・tsc（`tsconfig.domain.json` は DOM の型なし） |
| FL5 | use-case は手順だけを書く。外との通信は `application/ports` の口だけから呼ぶ。全体の決まり「UseCase は手順だけ」を守るため | Biome（`noRestrictedImports`。上限は CX2） |
| FL6 | infrastructure の実体を口に結ぶのは `composition/` だけ。差し替える所を1つにするため | Biome（`noRestrictedImports`） |

置き場の表（`check-policy.ts` の `PLACEMENTS` と同じ中身）。

| 置き場 | 置けるファイル | 役目 |
|---|---|---|
| `src/` | `main.tsx` | 入口 |
| `src/contract/` | `loop-board.schema.ts`・`loop-board.types.ts`・`free-text.ts`・`pr-body.ts` | 配る値の形（zod）・型だけ・自由文の型・PR の本文の分け方 |
| `src/domain/` | `*.ts` | URL・見る範囲・間合い・時刻と長さ・状態の印・番の通知・送る様子・図の座標 |
| `src/domain/views/` | `*.view.ts` | 画面の場所ごとの見せる形（view model） |
| `src/application/` | `screen-state.ts` | 画面の状態の reducer（1つだけ） |
| `src/application/ports/` | `*.port.ts` | 取りに行く口・送る口・時計・URL・通知・保存の口の型 |
| `src/application/use-cases/` | `*.use-case.ts` | 取りに行く・通知する・送る手順 |
| `src/infrastructure/` | `*.ts` | fetch・タイマー・localStorage と sessionStorage・URL・通知の実体 |
| `src/interface/app/` | `*.tsx` | 状態と副作用を持つ根 |
| `src/interface/screens/` | `*Screen.tsx` | 画面1つ（`LoopScreen`）。開く物は引き出し1つ |
| `src/interface/parts/` | `*.tsx` | 左の一覧・頭の行・対応待ちの行・カンバン・引き出し・路線図・受け渡し・光・状態の印・自由文など |
| `src/interface/theme/` | `*.tsx`・`*.css` | Astryx と React Flow の CSS の読み込みと、自前の CSS（図の見た目は `route-map.css`、引き出しの列と受け渡しは `drawer.css`） |
| `src/interface/copy/` | `ui-labels.ts`・`ui-labels-en.ts`・`ui-copy.ts`・`ui-icons.ts` | 画面の枠の言葉の日本語の表と英語の表・言語から表を引く口・id からアイコンの形を引く表（日本語を持つのは `ui-labels.ts` だけ）。英語の表は日本語の表の形の型に合わせ、キーの過不足は tsc で落ちる |
| `src/composition/` | `*.ts` | 口を結ぶ |

## 2. 依存の向き（DP）

層をまたぐ import は、別名（`@/domain/…` など）で書く。`../` は書かない。

- 深さで変わる相対のパスを、層の表で数えなくて済むようにするため。
- 別名の表は `tsconfig.json` の `paths` と `vite.config.ts` の `resolve.alias` の2か所にある。一致は `check-policy.ts` が確かめる。

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| DP1 | 層ごとに読んでよい先は下の表だけ。表に無い先（外のパッケージを含む）は止める | Biome（`noRestrictedImports` の overrides） |
| DP2 | domain・application・contract・infrastructure は React と Astryx を読まない。描く道具を替えてもロジックが残るようにするため | Biome（同上） |
| DP3 | `board.json` の形は `contract/loop-board.schema.ts` の1か所に置く。zod を読めるのは contract だけ。形の写しを別の所に作らない | Biome（`noRestrictedImports` の overrides） |
| DP4 | ほかの層が読む `board.json` の型は `contract/loop-board.types.ts` だけ。このファイルには `export type`・`import type` だけを書く | Biome（`noRestrictedImports`・`lint/types-only-file.grit`） |
| DP5 | 循環する import を作らない | Biome（`noImportCycles`） |
| DP6 | 製品のコードは `test/` を読まない | Biome（DP1 の表に `test/` が無い） |
| DP7 | Astryx は公開の入口（`@astryxdesign/core/<部品>`）だけから読む。内部のパスと `@stylexjs/stylex` を `src` から読まない。版を上げたときに壊れる所を部品の口に限るため | Biome（`noRestrictedImports`） |

層の表（`biome.jsonc` の overrides と同じ中身）。

| 層 | 読んでよい先 |
|---|---|
| contract | 同じフォルダ・`zod` |
| domain | domain・`@/contract/loop-board.types` |
| application | application・domain・`@/contract/loop-board.types` |
| infrastructure | `@/application/ports/**`・contract・domain |
| interface | interface・domain・application（ports を除く）・`@/contract/loop-board.types`・`@/contract/free-text`・`react`・`lucide-react`・`@astryxdesign/core/<部品>` |
| interface/parts の `RouteMap.tsx`・`FlowStage.tsx` | interface の行に加えて `@xyflow/react`（図の部品。読めるのはこの2ファイルだけ） |
| interface/theme | 上に加えて、Astryx の CSS とテーマ（`@astryxdesign/theme-matcha/built`・`theme.css`）と自前の字の形の `./fonts.css`と React Flow の `@xyflow/react/dist/base.css` |
| composition | application・infrastructure・`@/interface/app/**`・`react` |
| `main.tsx` | composition・`@/interface/theme/**`・`react`・`react-dom/client` |

## 3. 状態と描画（ST）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| ST1 | 画面の状態は1つの純粋な reducer（`application/screen-state.ts`）に置く。状態は、URL の位置（見る範囲・進捗と「マージと完了」と追加の指定のどれを見ているか `&view=`・開いている要求・選んだ駅の番号 `&at=`）・`board.json` のデータと読めた様子（読み込み中・読めた・版の違い・形の違い・届かない）・開いている要求の中身（`theme.json` と、「マージと完了」の画面では `pull.json` も。読めた様子つき。別の要求を開くか閉じると捨て、読み直せない間は前の中身を残し、GitHub まで届いていない答えも読み直せない回と同じにする。ただし PR の様子は、残した中身でなく `pulls.json` の値で決める）・`pulls.json` のデータと読めた様子（まだ届いていない・読めた・読めない。届かない回は前の物を残し、開いている PR の「コンフリクトなし」は `unknown` に替える）・「マージと完了」の一覧の探す字と絞り込み・最後に取れた時刻・画面の言語・左の一覧で閉じたプロジェクトと、狭い幅で一覧を開いているか・全部を出した列と「マージと完了」の一覧のまとまり・出している確認の窓・最後に開いた要求（閉じた後に焦点を戻す先）・ブラウザの通知の許可の状態・画面から送れるか（配った画面に合言葉があるか）・送る様子と書きかけの答え（ループと要求の組ごと。答えだけをそのタブに残す。ST4）・「マージと完了」の一覧で選んだ要求（選べなくなれば外し、見る範囲が替われば空にする）・まとめてマージの確かめの窓の行（開いた時の値のまま持つ）・PR への書く操作の様子（要求ごと・まとめてマージは全体で1つ・Approve の要否はリポジトリごと）・閉じた知らせの番号・Approve の要否の窓を開いているか・コンフリクトの解消の窓（どの要求の窓か・任せた後の様子・ぶつかった所の読み）・結果を待っている1本だけのマージ（送る前の組の番号と要求）・追加の指定の下書きと送る様子（宛先ごと。下書きだけをそのタブに残す。ST4）・宛先ごとの会話（文・書きかけの文・1つ前の下書き・直した欄。そのタブに残す。ST4）と、返りを待っているか通らなかったか（残さない）・追加の指定の画面を開く前にいた所・次の周へ回す要求の取り消しの確かめの窓（開いた時の値のまま持つ）・解説動画（付ける前の見直しと外す前の確かめの窓・見直しで再生し終えたか・PR ごとの送った直後の覚えと配る側の作業の様子・「もう一度」に使う写しの番号・PR を選んだ番号）。範囲が無い・記録を読めないことは、データと範囲から毎回計算し、状態に置かない。通知のために前に読めた番の集まりは描かない値なので reducer に置かず、手順（`application/use-cases/turn-alerts.use-case.ts`）が持つ。`useState`・`useReducer`・`useEffect`・`createContext` を使えるのは `interface/app/` だけ | Biome（`lint/state-hooks-only-in-app.grit`） |
| ST2 | 部品は props から描くだけ。見せる形は `domain/views/*.view.ts` の純粋な関数が作る | Biome（CX2 の上限 8） |
| ST3 | 回る光は画面に1つまで。範囲の中で1つでもランナーが `working` で、更新が止まっていないとき、`RunnerPill` に1つだけ出す。それ以外は0。光の印（`data-light`）を出せるのは `parts/SpinLight.tsx` だけ。最後に取れてから10秒を過ぎたら「更新が止まっています・09:12 の時点」を頭の行と引き出しの題の下に出し、光を止める | Biome（`lint/light-attr-only-in-spin-light.grit`）・スクリーンショットの確かめ（機械は止めない） |
| ST4 | ブラウザの口（`localStorage`・`sessionStorage`・`setTimeout`・`document`・`window`・`location`・`Notification`）を読むのは `infrastructure/` だけ。`setInterval` はどこでも使わない。ブラウザの保存は6つで、知らせた番の控えと閉じたプロジェクトと選んだ画面の言語は `localStorage`、書きかけの答えと追加の指定の下書きと会話は `sessionStorage`（そのタブだけ・タブを閉じれば消える）。どれも口は `Prefs` で、読んだ値の形を確かめ、使えなくても画面は描く | Biome（`lint/browser-io-only-in-infrastructure.grit`・`noRestrictedGlobals`） |
| ST5 | 生の HTML を差し込まない | Biome（`noDangerouslySetInnerHtml`） |
| ST6 | 並びの key は id にする。添字を使わない | Biome（`noArrayIndexKey`） |

## 4. Astryx の使い方（AX）

Astryx は Meta の、React 19 と StyleX の部品集。テーマの値は CSS 変数で配られる。画面の見た目は、Astryx の部品とテーマの変数だけで組む。

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| AX1 | 操作できる要素は Astryx の部品（`Button`・`Link` など）で書く。生の `button`・`a`・`input`・`select`・`dialog`・`details` を書かない。キーボードの操作・焦点の見た目・テーマを部品にそろえるため。図の中で押せるのも `Link` の駅だけで、React Flow の箱そのものには焦点を入れない（19章） | Biome（`lint/no-raw-controls.grit`）・スクリーンショットの確かめ（図の駅。機械は止めない） |
| AX2 | 色・長さ・字の大きさ・太さ・行間は、Astryx の CSS 変数だけで決める。CSS に直の値（16進・色の名前・rgb など）を書かない。SVG の `fill`・`stroke` には `currentColor`・`none`・`url(#…)` の文字列だけを書く（定数や式を通さない）。どの性質にも色の名前・16進を書かない。`style` 属性を使わない。`@media` と `@container` の条件の幅だけは数で書ける（条件の外の1行書きの中身は検査が見る） | 自前の検査（`check-styles.ts`）・Biome（`lint/no-inline-style.grit`・`lint/no-color-literal-in-svg.grit`・`lint/svg-paint-literal-only.grit`） |
| AX3 | 使う CSS 変数は、Astryx の配る CSS に実在するものだけ。自前の変数は `board-tokens.css` に `--board-` で始めて置き、値は Astryx の変数1つ（かその整数倍の `calc`。回る光の長さ）にする。Astryx に対応する変数が無い不透明度と光の形だけ、決めた名前（`--board-light-reach`・`--board-tail`・`--board-head`）に限って数を許す。`--board-` 以外の変数（Astryx の `--color-…` など）を CSS で定義して上書きしない。例外は2つ。1つは `theme-overrides.css`（テーマの上書きを置く唯一の場所）で、見出し 1〜3 の行間（`--text-heading-1〜3-leading`）と、ボタンの角丸（`--_button-radius`）の4つと、20章の配色の表の変数だけ。もう1つは React Flow の `--xy-` の変数で、`route-map.css` の中で、React Flow の base.css が受ける名前に、Astryx か `--board-` の変数1つを結ぶ（19章） | 自前の検査（`check-styles.ts`） |
| AX4 | Astryx の部品の中身を CSS で上書きしない（クラス名の選択子・StyleX のクラス・`!important`）。版を上げると黙って崩れるため。変えたいときは部品の props を使う。React Flow のクラス（`.react-flow__…`。作り手が見た目の口として公開している名前）と図の枠（`.lb-flow…`）を書けるのは `route-map.css` だけ。もう1つの例外は `theme-overrides.css` の `[data-astryx-theme] .astryx-button`（ボタンの角丸を部品 12px にそろえる1つ）で、ボタンの props に角丸が無く、抹茶の全丸が面の 18px・部品の 12px の段とそろわないため | 自前の検査（`check-styles.ts`）・Biome（`noImportantStyles`） |
| AX5 | テーマの読み込み（Astryx の CSS 4つ・React Flow の base.css と `<Theme>`）と自前の CSS は、`interface/theme/` の1か所に置く | Biome（`noRestrictedImports`）・自前の検査（`check-styles.ts` の置き場） |
| AX6 | `astryx init` と `astryx swizzle` を走らせない。init は AGENTS.md・CLAUDE.md を書き換え、swizzle は部品の写しをリポジトリに増やすため。部品の文書は `pnpm exec astryx component <名前>` で引く | 自前の検査（AGENTS.md・CLAUDE.md に init の跡が無いか）・Biome（`@stylexjs/stylex` を読ませない） |
| AX7 | `@astryxdesign/core`・`theme-matcha`・`cli` は同じ版にそろえる。CLI の案内が core の版に合わせて書かれているため | 自前の検査（`check-policy.ts`） |

npm の `astryx`（スコープなし）は Meta の Astryx と別物（ISC・0.0.0）。DE2 で名指しで拒む。

## 5. 名前と表（VC）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| VC1 | 値の名前（工程・テーマの状態など）の表は配る側が持つ。画面は `board.json` の字をそのまま出し、名前が無ければ「名前の無い状態」と出す。推し量って名前を作らない。状態の印は `state` から `domain/marks.ts` が決める | Vitest（`marks.test.ts`） |
| VC2 | `src` に日本語の字（ひらがな・カタカナ・漢字）を直書きしない。CSS の文字列（`content` など）にも書かない。画面の枠の言葉（ボタン・見出し・「入力」「出力」など）は `interface/copy/ui-labels.ts` の表に置き、同じ名前の英語を `ui-labels-en.ts` に置く。部品は表を直に読まず、`interface/app/CopyContext.tsx` の `useCopy()` で画面の言語の表を引く。画面の言語は、保存した選択・アプリの窓の指定・ブラウザの言語の順で決まり、どれにも日本語と英語が無ければ英語 | Biome（`lint/no-japanese-literal.grit`）・自前の検査（`check-styles.ts` の CSS の文字列） |
| VC3 | `ui-labels.ts` にデータの値の名前を写さない。印のアイコンと色の組は状態で決め、言葉では決めない | Vitest（`marks.test.ts`。印の組だけ）。名前の写しはスクリーンショットの確かめ（機械は止めない） |

## 6. 型（TY）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| TY1 | `strict` の一式を当てる（`noUncheckedIndexedAccess`・`exactOptionalPropertyTypes`・`noPropertyAccessFromIndexSignature`・`verbatimModuleSyntax`・`erasableSyntaxOnly` ほか） | tsc |
| TY2 | `any` を書かない。`any` を広げない | Biome（`noExplicitAny`）・oxlint（`no-unsafe-*`） |
| TY3 | 型の主張（`as`）と非 null の主張（`!`）を書かない。`as const` は書ける | Biome（`noUnsafeTypeAssertion`・`noNonNullAssertion`） |
| TY4 | 外から来た値は `unknown` で受ける。形を確かめるのは contract の `parseLoopBoard()`・`parseThemeDetail()`・`parsePulls()`・`parseThemePulls()`・`parseConflicts()`・`parseVideoJobs()`・`parseVideoReply()`・`parseSendReply()`・`parseChangeReply()`・`parseSteerReply()`・`parseTalkReply()` と、ブラウザに保存した下書きと会話の `parseDrafts()`・`parseSteerDrafts()`・`parseTalks()` だけ。fetch の `json()` は `any` を返すため、そのまま使わせない | oxlint（`no-unsafe-*`）・Biome（zod は contract だけ） |
| TY5 | `schema` がこの画面の数と違う board、知らない値を持つ board は描かない。版が違えば「記録の形が、この画面より新しい見込みです」、形が違えば「届いた記録の形が、この画面と合いません」と出す。知らない値を推し量って描かないため | Vitest |
| TY6 | 人とエージェントが書いた欄（テーマの題・問いの題と前提と理由・選択肢の名前と起きること・受け入れの条件・前提・指摘・打ち切りの理由・見送りの題と再検討の条件・`theme.json` の要る理由と受け入れの条件と受け渡しの行とコミットの題・PR の題と本文と検査の名・次の周へ回す要求の題・追加の指定の字）は `FreeText` で受ける。例外は会話の返事と下書きの字（会話として送り返し、欄に入れて直せるようにするので字で受ける。画面に出すときだけ、画面から渡す関数で `FreeText` に包む。通らなかった返りの知らせは `FreeText`）。Go の固定の言い回し（ループの名・工程の名・ランナーの理由・エスカレーションの題と中身）は字で受ける。`FreeText` は比べられない型にする（中身は private）。中身を字にできるのは `parts/Prose.tsx` だけで、そのまま出す `Prose` と、PR の本文を Markdown で出す `MarkdownProse` の2つを置く。「自由文で分岐しない」を画面にも当てるため。「マージと完了」の一覧の検索だけは `mentions()` で部分一致を見てよく、呼べるのは `domain/views/done.view.ts` だけ（`lint/free-text-mentions-only-in-done-view.grit`） | tsc（`FreeText` は string でなく ReactNode でもない）・Biome（`lint/free-text-reveal-only-in-prose.grit`）・oxlint（`restrict-template-expressions`・`no-base-to-string`）・Vitest（`parse.test.ts` の自由文の欄の一覧） |
| TY7 | 字の共用体の `switch` は全部の場合を書く | Biome（`useExhaustiveSwitchCases`）・tsc（`noImplicitReturns`） |
| TY8 | 並べ替えには比べる関数を渡す。並びを決定的にするため | oxlint（`require-array-sort-compare`） |

## 7. 非同期（AS）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| AS1 | `board.json`・`pulls.json` と、開いた要求の `theme.json`・`pull.json`・`conflict.json`（`?loop=<ループの key>&lane=<レーン>`）を取るのと、操作を送る（`POST /answer`・`/instruct`・`/restart`。`?loop=<ループの key>`、合言葉の頭と JSON）のと、PR へ書く（`POST /pull?loop=<ループの key>`・`/merge`・`/settings`。合言葉の頭と JSON。時間切れは90秒）のと、追加の指定と次の周への要求を送る（`POST /steer`・`/request`。`?loop=<ループの key>`、合言葉の頭と JSON）のと、会話を送る（`POST /talk?loop=<ループの key>`。合言葉の頭と JSON。時間切れは配る側の3分より長い190秒で、画面からやめられる）のと、解説動画を送る（`POST /video?loop=<ループの key>`。合言葉の頭と JSON。ファイルを選ぶ返りは人が選び終えるまで来ないので時間切れを30分にする）のと、解説動画の作業の様子を読む（`video.json?loop=…&lane=…`）のと、アプリの窓で外のリンクを開く（`POST /open`。合言葉の頭と JSON）のは `infrastructure/http-board-source.ts` だけ（`cache: "no-store"`・時間切れつき）。通信の相手はこの17と、選んだ写しを再生する `video.mp4?pick=…`（`<video>` の src）だけなので、ほかの宛先の口を作らない。返りは `parseSendReply()`・`parseChangeReply()`・`parseSteerReply()`・`parseTalkReply()`・`parseVideoReply()`・`parseVideoJobs()` が確かめる（TY4） | Biome（`lint/fetch-only-in-board-source.grit`） |
| AS2 | Promise は必ず待つか受ける。空の受け手で拒否を捨てない | oxlint（`no-floating-promises`・`no-misused-promises`）・Biome（`lint/no-discarded-rejection.grit`・`noVoid`） |
| AS3 | `board.json` の読みと `pulls.json` の読みの回りは、それぞれ同時に1本だけ。`theme.json` は要求を開いたときと、開いている間の回りでだけ、`board.json` と一緒に読む。`pull.json` は、「マージと完了」の画面で開いているときだけ、要求を開いたときと `pulls.json` の回りで読む。`board.json` と `pull.json` は互いを待たない。閉じている要求の中身は取りに行かない。画面が隠れている間は `pulls.json` と `pull.json` を読まず、見えるようになって間合いが過ぎていればすぐ読む（`board.json` は通知のために読み続ける）。`board.json` の次までの間合いは domain の `nextPollDelay()` が決める（失敗が続けば延ばし、上限で止める）。`pulls.json` は `pullsDue()` が決める（「マージと完了」は20秒、進捗は60秒）。まとめてマージが動いている間は画面によらず1秒ごとに読み、終わったと分かった次の回にもう1回読む（`pulls.json` と `pull.json` を同時に聞くので、終わる前の中身が残りうる） | Vitest（性質テスト: 間合いは下限と上限の間で、失敗の回数に対して減らない） |
| AS4 | 取れなかったときは、最後に読めた board を残したまま、頭の行に最後に読めた時刻を出す | Vitest |
| AS6 | テストは本物の通信をしない。テストの前に入れる設定で、`fetch` を投げる偽物に置き換える | Vitest（`test/setup/no-network.ts`） |

## 8. テスト（TS）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| TS1 | domain・application・contract は、行と分岐を全部通す（100%）。この3層は純粋な関数なので、通せない分岐は要らない分岐 | Vitest（`coverage.thresholds` の場所ごとの下限） |
| TS2 | 間合いは、性質テスト（fast-check）でも確かめる。見本の数件では、境目の組み合わせを拾えないため | 自前の検査（`check-policy.ts` がテストのファイルと `fc.assert` があるかを見る） |
| TS3 | 光は `working` のとき1つまで、それ以外と更新が止まったときは0 | Vitest（`head.view.test.ts`。光を出すかの判断）。画面に出る数はスクリーンショットの確かめ（機械は止めない） |
| TS4 | 見本の `board.json`（`test/fixtures/scene1.board.json`〜`scene7.board.json`）は固めた物を置き、契約のテスト（`parse.test.ts`）が全部を `parseLoopBoard()` に通す。配る側も同じ見本を作ることを Go のテストで確かめ、形の食い違いを両側のテストで止める | Vitest |
| TS5 | `it.only`・`skip` を残さない | Biome（`noFocusedTests`・`noSkippedTests`） |
| TS6 | 検査ごとに「当たる例・当たらない例」の見本を `lint/tests/<名前>/` に置き、試験で鳴ることを確かめる | 自前の検査（`test-lint-rules.ts`） |
| TS7 | 印と言葉の対応・更新が止まったときの止まり方を、ロジックの結果で確かめる。100% の網羅は結果を確かめない | Vitest（変異の試験は持たない。オーナーの決定 2026-12-19） |
| TS8 | 画面を組み立てて確かめるテストを足さない。見た目はスクリーンショットで確かめ、確かめたい判断は domain か application の純粋な関数に出してロジックのテストを書く。何を・どこへ送るかも、部品に書かず関数に出す。例外は、部品との結び付けでしか確かめられない守りの `test/interface/sends.test.tsx` だけで、中身ごと固める（変えるときは、表 `UI_TESTS` の値も変える） | 自前の検査（`check-policy.ts`。ファイルの名前でなく、描く道具と画面の部品の読み込みで止める） |

## 9. 複雑さ（CX）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| CX1 | 認知的複雑度は 15 以下（`scripts` を含む） | Biome（`noExcessiveCognitiveComplexity`） |
| CX2 | 置き場ごとに上限を下げる。`interface/` は 8、`application/use-cases/` は 5。分岐は domain の純粋な関数に出すため | Biome（overrides） |

## 10. コメント（CM）

コメントは原則書かない（オーナーの指示）。

| 書きたいこと | 置き場 |
|---|---|
| 守らせたい決まり | lint・検査のメッセージ |
| 振る舞い | テストの名前 |
| 設計判断 | PR の本文（決定の記録のファイルは、このリポジトリに無い） |

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| CM1 | 書けるのは次の2つだけ。(1) クラス・関数・メソッド・関数を入れた `const` の直前の `/** 要点 */`（物理的に1行、100字以内）。(2) ツールが読む指示（`/// <reference …>`・`/* @vite-ignore */`・`// @vitest-environment …`）。CSS にはコメントを書かない。`*.jsonc` は `//` を続けない | 自前の検査（`check-comments.ts`） |
| CM2 | コメントアウトしたコードを残さない | 自前の検査（同上） |
| CM3 | 抑制のコメント（`biome-ignore`・`oxlint-disable`・`@ts-expect-error`）は、ファイルごと・規則ごとの予算（`SUPPRESSION_BUDGET`）の数まで。予算は 0 から始める。`@ts-ignore`・`@ts-nocheck`・規則を名指ししない抑制は、予算があっても書かない。規則名の後ろに理由を書く（例: `// biome-ignore lint/suspicious/noExplicitAny: <理由>`・`// oxlint-disable-next-line <規則> -- <理由>`・`// @ts-expect-error <理由>`）。理由は予算を増やさない | 自前の検査（同上）・oxlint（`reportUnusedDisableDirectives`） |
| CM4 | JSDoc は意図（なぜそうするか・守る制約・罠）だけを書く。名前・型の言い直しや、何をするか（WHAT）は書かない | レビューだけ（実装の後の整合性の確かめで見る。機械では判定しない） |
| CM5 | 流用せずに新しく作った型の理由は、`type`・`interface` の直前の `/** 新設: …（流用しない） */` に1行で書ける。全体の決まり「流用しない理由をコードに書く」と CM1 を両立させるため。長い比べは PR の本文に置く | 自前の検査（「新設:」で始まる JSDoc だけを型の前に許す） |

CM5 の書き方の例。

```ts
/** 新設: 図の部品が高さを枠の幅から決めるので、画面の幅の定数とは分ける（流用しない） */
export type FlowFrame = { readonly width: number; readonly height: number };
```

## 11. 命名（NM）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| NM1 | ファイル名は kebab-case にする。部品の `.tsx` だけは PascalCase。ASCII だけを使う | Biome（`useFilenamingConvention`）・自前の検査（置き場ごとの名前の形） |
| NM2 | 役目は接尾辞で示す（`.use-case.ts`・`.port.ts`・`.view.ts`・`*Screen.tsx`・`.test.ts`・`.property.test.ts`） | 自前の検査（`PLACEMENTS`） |
| NM3 | 識別子は ASCII の camelCase・PascalCase にする。`board.json` の欄名も camelCase で、そのまま使う | Biome（`useNamingConvention`） |
| NM4 | 語は `board.json` と用語集の語にそろえる（`theme`・`lane`・`turn`・`round`・`step`）。1つの物に2つの名前を付けない。欄名を画面用に言い換える写しの層も作らない | レビューだけ |

## 12. 依存の追加（DE）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| DE1 | 版は固定する（`^`・`~` を書かない）。`packageManager` も固定する | 自前の検査（`check-policy.ts`） |
| DE2 | 入れてよい依存は `scripts/allowed-deps.ts` の表（理由つき）だけ。足すときは、既存で足りないかを確かめてから表に行を足す。全体の決まり「新規追加前に既存流用を検討する」を、行を足す手間で止めるため。npm の `astryx` など、取り違えやすい名前は名指しで拒む | 自前の検査（同上） |
| DE3 | ライセンスは許す一覧（MIT・ISC・BSD・Apache-2.0 ほか）だけ。リポジトリは MIT で配るため。配る dist には第三者のライセンスの文（`THIRD-PARTY-LICENSES.txt`。等幅の字の形 JetBrains Mono の OFL を含む）を組み立てで出す。一覧は手で並べず、vite が実際に混ぜた物から作り、文の無い物があれば組み立てを止める。`lightningcss-` で始まる機械ごとの本体は例外 | 自前の検査（`pnpm licenses list --json`・`check-policy.ts --dist`） |
| DE4 | 公開から7日たっていない版を入れない。乗っ取られた版を掴まないため | pnpm（`minimumReleaseAge: 10080`）・自前の検査（設定があるか） |
| DE5 | lock は `package.json` と一致させる。入れる物のビルドのスクリプトは走らせない | pnpm（`--frozen-lockfile`・`allowBuilds` で全部 `false`） |
| DE6 | 画面は外から何も読まない（CDN・外の字の形）。React・Astryx・等幅の字の形（JetBrains Mono のみ）・React Flow は組み立てに入れて配る。見出しと本文の書体は端末の日本語ゴシック体で、字の形のファイルは配らない。図の中に外へのリンクは出さない（19章） | 自前の検査（組み立てた物に外の URL が無い）・Go のテスト（CSP。14章の PY5）・スクリーンショットの確かめ（図の中のリンク。機械は止めない） |

## 13. アクセシビリティ（AC）

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| AC1 | Biome の a11y の群は全部 error にする | Biome |
| AC2 | 開閉（畳んだ一覧・引き出し）は `aria-expanded` を持つか、ダイアログとして開く。Tab で届き、Enter・Space で開閉できる。開閉した後も光の数は TS3 のとおり | スクリーンショットの確かめでキーボードだけで操作する（機械は止めない） |
| AC3 | 状態は色だけで伝えない。`StatusMark` はアイコン（`interface/copy/ui-icons.ts` が id から引く lucide-react の形）と言葉を組で出す。カードの上のバッジ（Astryx の `Badge`）はアイコンを持たず、色と言葉で出す。アイコンは id で決め、言葉では決めない。状態の色の変数を使えるのは `status-mark.css` だけ | tsc（必須の props）・自前の検査（`check-styles.ts`） |
| AC4 | 動きを減らす設定では、光を回さず縁だけ残す。`@keyframes`・`animation`・`transition` を書けるのは `spin-light.css` だけで、そこに `prefers-reduced-motion` の節を置く。`spin-light.css` の選択子は回る光の物に限り、`animation` は光の縁（`.lb-light[data-light]::before`）の規則の中だけ。CSS だけで2つめの光を足せない | 自前の検査（`check-styles.ts`） |
| AC5 | `index.html` は `lang="en"` にし、開いたら画面の言語（`ja`・`en`）に書き替える | 自前の検査（`check-policy.ts`） |
| AC6 | 900px 以下の幅で横に溢れず、読む順が崩れないこと。字と背景の組み合わせが読めること。目で確かめる（配色は20章の表の値だけを使う） | レビューだけ |

画面の設計原則（ui-audit の `ui-design-principles.md`）は、画面のファイルを直すときにフックが文脈として渡す。この章は、その中で機械で止められるものだけを決まりにした。

## 14. 配る側のサーバー（PY）

画面を配る側は Go で書き、`internal` の下に置く（層の決まりは [CONTRIBUTING.md](../../../CONTRIBUTING.md)）。この章の決まりは、そのサーバーが守る決まりで、止める仕組みは Go のテストで持つ。
サーバーは配ることと送る口の守りだけを持つ。ループの記録に書くのは `loopctl` のコマンド（答え・指示・再開・追加の指定）だけ。ほかに書く物は PY6 に並べる（21章）。

| 記号 | 決まり（何を・なぜ） | 止める仕組み |
|---|---|---|
| PY1 | 使うのは、標準ライブラリ・エンジンの記録の読み口・エンジンがすでに使う YAML の読み手（`goccy/go-yaml`）と、外のコマンドの `git`・`gh`（PR の本文に解説動画を付けるときは、MP4 も `gh` で渡す）、会話で起こす `claude`（始めたときの設定のエージェント。読む道具だけで起こす）と、解説動画を作るときに `loopctl` の切り離したプロセスが起こす物（動画を作る `claude`・wakarium の道具を流す `node`・`pnpm`・`ffmpeg`・利用者の設定に書いた声のエンジン・守りの `sandbox-exec`・止める相手を引く `lsof`）だけ。外のライブラリを新しく足さない（予算の上限がある） | Go のテスト・depguard |
| PY2 | 待ち受けは `127.0.0.1` だけ | Go のテスト（同上） |
| PY3 | 受けるのは GET・HEAD と、送る口の `POST /answer`・`/instruct`・`/restart`・`/steer`（進行中の要求への追加の指定）・`/request`（次の周への要求と、その取り消し）・`/talk`（会話。下書きの返事を返すだけで何も書かない）だけ（送る口を渡さない起動では POST も 405）。PR へ書く `POST /pull`・`/merge`・`/settings` は、GitHub へ書く口を渡すアプリの中だけにある。解説動画の `POST /video?loop=<ループの key>`（本文はレーン・すること（`choose`・`attach`・`remove`・`cancel`）・PR の番号・写しの番号だけで、ファイルの場所の欄は知らない欄として 400）・`GET /video.json?loop=<ループの key>&lane=<レーン>`（作業の様子と結果）・`GET /video.mp4?pick=<写しの番号>`（アプリの選ぶ窓で選んだ写しだけを返す）も、アプリの中だけにある（ほかの起動では POST は 405、GET は知らない道と同じ返し）。`choose`・`attach`・`remove` は、今の周と前の周の要求のうちマージ待ちとマージ済みだけを受け、PR の番号がその要求の物かも確かめる。付ける・外すは画面の要求を切っても最後まで続き、同じ PR には同時に1つだけ。外のブラウザで開く `POST /open` は、開く口を渡すアプリの中だけにあり、`http`・`https` でホストのある URL だけを受ける（渡さなければ知らない道と同じ返し）。解説動画を作る `POST /make?loop=<ループの key>`（`ask`・`remake`・`continue`・`stop`・`drop`・`voices`・`sample`。受けるのは注文の欄・動画の番号・声・速さだけで、場所・コマンド・声のエンジンの宛先は知らない欄として 400。作り直す・やめる・消すは、いまの動画の番号が合うときだけ効く）・`GET /make.json`・`GET /make.mp4?id=<番号>`（いまのできた動画だけ）・`GET /make.wav?speaker=<番号>&speed=<速さ>`（声の一覧にある物だけ）は、ブラウザ版にもある。できた動画を見直しの窓に載せる `POST /video` の `choose-made`（番号だけを受ける）は、アプリの中だけにある。`GET /board.json` はいつも全部のループを1つで返す。1つの要求の道と受け渡しは、開いたときだけ `GET /theme.json?loop=<ループの key>&lane=<レーン>` で返す（無い key・レーンは 404、読めない記録は 503）。PR の今の様子は `GET /pulls.json`（全部のループの、記録の上で開いている PR）と `GET /pull.json?loop=<ループの key>&lane=<レーン>`（1つの要求の PR を、終わった物も含めて。今の周と前の周の要求。無い key・レーンは 404、読めない記録は 503）で返す。どちらも GitHub に聞けないときは 200 のまま、聞けなかったリポジトリを `unknown` に入れる。GitHub でないリポジトリは聞かない。送る口は `?loop=<ループの key>` で相手を1つに決める（`/merge`・`/settings`・`/open` は本文で決める）。ほかに配るのは `dist/` の下のファイル（git に入れず、使う端末の Docker で組み立てた世代）だけで、パスが外へ出る要求は 404 にする | Go のテスト |
| PY4 | テーマ・対応待ち・周の数字は、エンジンの記録の読み口からだけ作る。ループ・プロジェクト・リポジトリの名は、設定・利用者の設定・GitHub から読む。サーバーは記録を書き換えない。読めないループは `view` を `null` にして、ほかのループを出し続ける。1つが壊れても、残りの対応待ちを見落とさないため | Go のテスト |
| PY5 | 応答に付ける頭: CSP（`default-src 'self'`・`connect-src 'self'`）・`nosniff`。`board.json`・`theme.json`・`pulls.json`・`pull.json`・`make.json` には `no-store` も付ける | Go のテスト（同上） |
| PY6 | サーバーはループの記録のファイルに直に書かない。書くのは `loopctl` のコマンド（答え・指示・再開・追加の指定）だけ。記録の外に書くのは、次の周への要求（要求の受け箱に置く・外す）と、Approve とその要否（`board.jsonl`）と、解説動画のフォルダ（利用者の状態のフォルダの `video/`。状態・作りかけ・できた動画）と声の控えだけ。解説動画の状態は1回の置き換えで決め、状態から指されないフォルダは消す。会話（`/talk`）は記録にも受け箱にも手元のファイルにも書かない | Go のテスト |
| PY8 | 送る口は Host・Origin（Host と同じ `http://` の組だけ）・Sec-Fetch-Site（あれば same-origin）・起動ごとの合言葉（配る index.html にだけ埋める）・`application/json`・64KiB までを全部確かめ、欠ければ何も記録しない。アプリの窓の中は POST に Origin と Content-Length が付かないので、無い Origin は通し（有れば同じ決まり）、長さは読んだ本文で確かめる | Go のテスト（負のテスト） |
| PY9 | GitHub に聞くのは、リポジトリの今の名（`gh repo view`）と PR の今の様子（`gh api graphql`）だけで、どちらも読むだけ。名は1時間使い回す。聞けなければ前に聞けた名（無ければ `origin` の名）を使い、10分は聞き直さない。名を待つのは読みを始めてから3秒までで、過ぎた後のまだ聞いていないリポジトリは次の読みで聞く。PR は5秒で諦め、リポジトリごとに1回の問い合わせに番号を並べて聞き、同じリポジトリへの問い合わせは同時に1本にする。一覧（`pulls.json`）は本文・題・検査の名を聞かない。merged と読めた PR は聞き直さず、ほかは10秒使い回す（前に見ていない番号が混じれば聞く）。聞けなければ前に読めた値を返し（開いている PR の「コンフリクトなし」は `unknown` に替える）、10秒は聞き直さない。値の無い番号があるリポジトリは聞けなかったとし、検査の欄だけを返せない PR の検査は `unknown` にする。画面の読みを、ネットワークの待ちで止めないため。解説動画を付ける・外すときだけ、本文・head・状態・公開か非公開か・本文の編集の履歴を控えを使わずに聞き、書いた後はその PR の控えを捨てる | Go のテスト |
| PY7 | Go の層の決まりに従う（interface の層） | archrule・gorules（`go test ./internal/archrule`・`loopctl dev lintrun`） |
| PY10 | 起動の引数で受ける名前は、`.ts.net` で終わる完全な名前1つ（443 でない番号は付けてよい）だけ。指定しても待ち受けは変えない。名前を指定した起動では、PY8 の Origin に `https://` の1組が加わり、`Tailscale-Funnel-Request` の付いた要求は読む口も含めて断る。`X-Forwarded-*` と `Tailscale-User-*` は判断に使わない（手元の番地へ直に来た要求では偽れる） | Go のテスト（負のテスト・プロパティテスト） |

## 15. 手本と違える所

この決まりは、先に作った別のアプリの画面の決まりを手本にした。違える所と理由は次のとおり。

| 所 | 手本 | Loop Board | 理由 |
|---|---|---|---|
| 道具 | Bun のワークスペース | pnpm・Node 22.18 以上（scripts は型を取り除いて直に走らせる） | オーナーの決定。リポジトリの主は Go で、画面だけの小さなパッケージ |
| 層の表 | `scripts/layer-rules.ts` の表から `layer-rules.json` を作る（置き場は数百） | `biome.jsonc` の overrides に手で書く（置き場は10ほど）。写し漏れは見本が止める | 生成の仕組みの方が表より大きくなる |
| 相対のパス | 正規化した形を検査 | 層をまたぐときは別名だけ。`../` を書かない | 深さで変わるパスを表で数えずに済む |
| 送り口の検査 | fetch・WebSocket・Beacon などを用途ごとの内部 API に限る | fetch を1つのファイルに限るだけ | 通信の相手は AS1 に並べた口だけ。送るのは人が押した操作だけで、宛先は同じサーバー |
| 個人の情報・ログ・SQL の規則 | 多数 | 無し | 扱わない |
| フォルダの循環 | 自前のスクリプト | Biome の `noImportCycles` | 小さいので、ファイルの単位で足りる |
| Go とシェルの複雑度 | complexipy・shellmetrics | Go は golangci-lint の複雑度の規則（`.golangci.yml`）。シェルは無し | 画面の外は Go が主で、複雑度は `loopctl dev lintrun golangci run` が見る |
| 通過判定 | `gate`（AI レビュー2周の記録が無いと PR を出せない）・`gate:merge` | 無し。実装の後に整合性の確かめを1回 | 全体の決まり（codex の確かめ1回） |
| 決定の記号の検査 | `decisions.md` の記号の重なり・参照先 | 無し（決定の記録のファイルと記号の検査は、このリポジトリに無い） | 理由は PR の本文とテストの名前に置く |
| 足したもの | ― | 日本語の直書きの禁止・`FreeText`・光は1つまで・CSS 変数の実在・状態の色と動きの置き場・許す依存の表・ライセンス・公開からの日数・別名の一致・組み立てた物の検査 | 画面の要件（決定的に描く・名前は配る側から・光は1つまで・自由文で分岐しない）と、手元で完結する配り方から来る |

## 16. まだ決めていないこと

| 問い | 案 |
|---|---|
| 編集のたびの検査（手本の `lint-file.py` の形） | このリポジトリには `.claude/hooks` が無い。`pnpm check` だけで始め、要れば足す |

## 17. 案から変えたこと

| 所 | 案 | 変えた形 | 理由 |
|---|---|---|---|
| テーマ | Astryx の `theme-neutral`（灰の無彩色） | 公開のテーマ `@astryxdesign/theme-matcha`（抹茶）を読み、地と字の配色は20章の表の値（白とグレー）で `theme-overrides.css` に上書きする。読み込みは `BoardTheme.tsx` の1か所で、部品の言葉は `BoardLocale.tsx` が画面の言語に合わせる（AX5） | オーナーの指定。テーマは CSS 変数の差し替えだけで、部品と自前の CSS は変数の名前しか知らない |
| 置き場 | リポジトリに入れるときの置き場を書いていた | `skills/improvement-loop/board/` に置いた | エンジン（`cmd/loopctl`・`internal`）とは別のフォルダに置き、配る側から `../board/dist` で引けるようにする |
| DE5 | `onlyBuiltDependencies: []` | `allowBuilds` に入れる物を並べて全部 `false` | pnpm 12 は空の一覧を「決めていない」と読み、入れるのを止める。止めた物の後処理は `astryx init` を促すだけと、esbuild の任意の本体なので、走らせなくてよい |
| 依存の版 | `oxlint-tsgolint`・`@testing-library/user-event` の版 | `7.0.2008`・`14.6.13` | 公開から7日（DE4）を満たし、oxlint の peer の下限を満たす版にした |
| DE3 | 許すライセンスの一覧だけ | `MIT-0`・`MIT OR Apache-2.0` を足し、`lightningcss`（MPL-2.0）だけを理由つきで例外にした | lightningcss は vite が組み立てで CSS を縮めるのに使い、`dist` に入らない |
| Biome の plugin の `includes` | `src/**` の形 | `**/src/**` の形 | Biome 2.5 は plugin の `includes` を絶対パスに当てる。`src/**` のままでは plugin が黙って当たらず、見本の試験（TS6）がそれを見つけた |
| `check-styles.ts` の字の値 | `:\s*(?!var(…))` | `:(?!\s*var(…))` | 空白の後戻りで、`var()` を使った行まで鳴っていた |
| oxlint の型の情報 | scripts の型の設定を `tsconfig.scripts.json` に置く | `scripts/tsconfig.json` も置く | oxlint は各ファイルにいちばん近い `tsconfig.json` を読む。無いと scripts の Node の型が読めず、全部が any になる |
| `check` の中の pnpm | `pnpm install`・`pnpm run` | `"$npm_execpath"` で呼ぶ | `corepack pnpm check` の中では `pnpm` が corepack の外の物（無いこともある）を指す。走らせている pnpm と同じ物を呼ぶ |
| 字の段（R4） | 字の大きさを自前の段で決める | 5段（13・16・20・31・39px）に絞り、Astryx の `Text`・`Heading` の段（`type`・`level`）を使う。13px は `supporting`、20px は見出し 3、31px は見出し 1、39px は大きな数字。25px の見出し 2 は使わない。図の箱の字は縮めない（倍率 1・13px） | 値は Astryx の CSS 変数だけで決める（AX2）。自前の段を足さない |
| 字の太さ（R2） | 400・500 の2段 | Astryx の既定の太さ（部品に任せる） | 部品が持つ太さを上書きしない（AX4） |
| 行間（R3） | 本文は 1.5 以上（ui-audit の原則） | 本文は抹茶の 1.5、見出し（h1〜h3）は 1.3 に詰める（`theme-overrides.css` の3つの変数の上書き） | 見出しが2行に折れたとき間延びするため。上書きの置き場はこの1か所で、`check-styles.ts` が決めた名前と値の組だけを許す |
| application の口 | interface は ports を読まない（DP1） | 画面の根は `use-cases/board-session.use-case.ts` の `BoardSession` だけを受ける | 取りに行き・URL・Esc・時刻・送る操作を結ぶ手順を use-case に置き、interface から口を隠す |

## 18. 決めたこと

| 問い | 決めた形 |
|---|---|
| 画面の一覧 | 画面3つ（進捗・マージと完了・追加で指定する）と引き出し1つ。進捗とマージと完了は頭の行のリンクで切り替え、見る範囲は引き継ぐ。リンクに添える数は、進捗がカンバンに並ぶ要求、マージと完了がマージ待ちの要求で、終わった要求は数えない。左の一覧で見る範囲（すべて・プロジェクト・ループ）を選び、右にその範囲のカンバンか、「マージと完了」の一覧を出す。範囲を1つずつ画面に分けないのは、対応待ちを全部のループから1か所で拾えるようにするため |
| 前のループ | 同じリポジトリに新しいループがあり、終わったか3日合図が無く、マージ待ちも無いループは「前のループ」に畳み、「すべて」とプロジェクトの範囲に入れない。使い終わったループの対応待ちが、今することに混ざらないようにするため。直に選べば見られる |
| URL | 範囲は `#project=` か `#loop=`（どちらも無ければ「すべて」）。開いている要求は `&item=<レーン>`、範囲がそのループでないときは `&in=<ループの key>` も付ける。選んだ駅は `&at=<道の番号>`（0から。無ければ今の駅、全部済みなら最後の駅）。「マージと完了」の画面は `&view=done`（無ければ進捗。このとき `at` は読まない）。周の対応待ちは `item=round`。レーンの名はループをまたいで重なるため |
| 頭の行 | 見ている範囲の名・通知・ランナーの合図と、更新が止まったときの「更新が止まっています・09:12 の時点」。その下に、あなたの対応待ちの行（0件なら出さない）。「ループを止める」と周の数字は、ループを1つ選んだときだけカンバンの下に出す。範囲に2つ以上のループがあると、どれを止めるのか・どれの数字なのかが分からないため |
| 引き出し | どの幅でも引き出し。開くと履歴に積み、戻る・Esc・外側・「閉じる」で閉じ、焦点を元のカードへ戻す。要求の引き出しは幅 1120px、道の無い周の対応待ちは 640px で、画面の方が狭ければ画面いっぱいになる |
| 引き出しの2列 | 画面の幅が 1024px 以上なら、左に「たどった道」と「なぜ要るか」と受け入れの条件、右に問いか選んだ駅の受け渡し。左右は別々に縦へ送る。1024px より狭ければ1列で、答え待ちなら 問い・道・受け渡し・なぜ要るかと条件、そうでなければ 道・受け渡し・なぜ要るかと条件 の順に見せる。列ごとの入れ物が要るので DOM の並びは2列の形のままにし、1列の順は CSS の `order` で替える。そのため1列では、Tab と読み上げの順が見た目の順と一部で違う |
| 駅の移り | 駅・「から」「へ」・← → はどれも `&at=` を替えるリンク。焦点は押した所に残し、押した物が消えたとき（端の ← →・「対応待ちへ戻る」）だけ、受け渡しか問いの見出しへ移す。対応待ちがある要求で別の駅を見ている間は、送るボタンを出さず「対応待ちへ戻る」を出す。書きかけの答えは残る |
| 受け渡しの長い中身 | 1組に5件まで出し、6件目からは「ほかn件を見る」に畳む。1件は3行で切る。「なぜ要るか」と受け入れの条件は切らない |
| カンバン | 5列（受け付け・設計・実装・検査とレビュー・マージ待ち）。高さは中身のまま・題は全文・棒なし。カードには、見分けが要るときだけリポジトリとループの名を出す。マージ待ちの列だけ、頭の線の下に「マージできます 2」を出す。GitHub の返事が来るまでは数を出さず、行の高さだけを空ける（届いたときにカードを動かさないため） |
| 「マージと完了」の画面 | 左に一覧（マージ待ち・マージ済み・打ち切り）、右に選んだ要求の中身。Approve とマージは、本文が長くても見えるよう中身の下に固定し、押せない理由をそのすぐ上に出す。draft の切り替えと、見に行くリンク（GitHub・「進捗で各ステップを見る」。どちらもボタンの形）は題の下に置く。画面の幅が 1024px 以上なら2列で、左右を別々に縦へ送り、`item` が無ければ一覧の一番上の中身を出す。1024px より狭ければ1列で、`item` が無ければ一覧、あれば中身と「一覧へ戻る」。両方を DOM に置き、狭い幅で見せない側は CSS の `display: none` で消すので、Tab と読み上げに入らない |
| 「マージと完了」の画面の焦点 | 行を押したとき、行が見えたままなら（2列）焦点は行に残す。焦点の先が消えたとき（1列）だけ、中身の題か、元の行へ移す。幅は見ず、焦点の先が箱を持つかで決める（`BoardRoot`）。下の欄に焦点が隠れないよう、中身の押せる物に、欄より広い下の余白（`scroll-margin-block-end`）を持たせる。右は、別の要求へ替わったときだけ先頭へ戻し、読み直しでは動かさない |
| PR の本文 | Markdown で出す。生の HTML は字のまま、画像と図は描かずリンクにする。押せるのは `http(s)` の宛先だけで、相対の宛先と `#` は字にする（この画面の中を指してしまうため）。見出しの深さは、中身の題の下に続くようにそろえる。`<details>` は閉じた畳みにする（生の HTML と宛先は `sends.test.tsx`、ほかはスクリーンショットの確かめ。機械は止めない） |
| GitHub に聞けないとき | 記録にある状態と PR の番号・リンクは出し続け、聞けない事だけを知らせる。PR の様子は、待てば分かる物が「GitHub に確認中」、聞けない物が「確認できません」。列の名と同じ「マージ待ち」にはしない（何を待つのかが分からないため）。開いている要求の中身が GitHub まで届かなかった回は、前に読んだ本文を残し、様子は一覧の値で決める。その中身の Approve・マージ・draft の切り替えは、消さずに押せなくし、理由を下の欄に出す。一覧で選んでマージするのは、配る側が1本ごとに GitHub で確かめ直すので止めない |
| 長さと時刻の字 | 時刻は「09:12」、長さは1時間未満が「26分」、それより長ければ「約43時間」、トークンは「376万」 |
| 影 | 影は引き出しと浮かぶ説明の中だけ。面は縁と地だけ。Astryx の切り替え（`SegmentedControl`）が選んだ物に付ける影は、部品のままにする |
| 狭い幅 | 幅で JS の出し分けをせず、CSS の容器の幅で替える。先に左の一覧を上の1行に畳み、次に列を縦に積む。横に送る操作は出さない |
| 組み立て済みの dist | git に入れない。配る側が、ソースのハッシュを名前にした世代が無いときに Docker で組み立てる。使う端末に要るのは Docker で、Node は要らない。開発の `pnpm run check` は手元の Node。`check-policy.ts --dist`（外の URL・ライセンスの文の検査）は build の後に走る |

## 19. 図の部品（React Flow）のために緩めた決まり

路線図は `@xyflow/react`（React Flow、MIT）で描く。図の枠（動かせなくする設定・枠に合わせ直す）は `parts/FlowStage.tsx`、駅と線は `parts/RouteMap.tsx`、見た目は `interface/theme/route-map.css` が持つ。Astryx に図の部品が無く、オーナーが名指しした。座標は `domain/route-map.ts` の純粋な関数が決める。

| 決まり | 緩めた所 | 代わりに何で止めるか |
|---|---|---|
| DE2・DE3 | 許す依存の表に `@xyflow/react` を足した。推移依存の文は配る dist のライセンスに入る | 表の行（理由つき）・版の固定・公開からの日数・`emit-licenses.ts` と `check-policy.ts --dist` |
| DP1 | interface が読める外のパッケージに `@xyflow/react` を足した。読めるのは `parts/RouteMap.tsx`・`parts/FlowStage.tsx` だけ | Biome の overrides・`lint/tests/layers-interface` の見本 |
| AX3・AX5 | テーマの層が React Flow の `base.css` を読み、`route-map.css` で `--xy-` の変数を定義する | `check-styles.ts`: `--xy-` の定義は `route-map.css` だけ・値は変数1つ・名前は base.css が `var()` で受けるものだけ。見本 `styles-flow-token`・`styles-flow-unknown`・`styles-variable-override` |
| AX4 | `.react-flow__…` のクラスの選択子を `route-map.css` だけで書ける | `check-styles.ts`（見本 `styles-flow-selector`） |
| AX1 | React Flow の中の要素は検査が届かない | 押せるのは、済みと今の駅に置いた Astryx の `Link` だけ。動かす・拡げる・選ぶ・つなぐ・React Flow のキーボードの操作は止め、図と箱そのものには焦点を入れない。リンクの名前が回・状態・時間・戻した理由を持ち、線は読み上げから外す（字は `handoff-words.test.ts`、ほかはスクリーンショットの確かめ。機械は止めない） |
| AC4 | React Flow の base.css は `@keyframes`（動く線）を持つ | 線に `animated` を付けない。回る光は図に置かない（ST3） |
| DE6 | 帰属の表示を `proOptions.hideAttribution` で隠す（オーナーの判断） | 図の中の外への宛先は0（駅のリンクは同じ画面の `#…` だけ）。ライセンスの文の同梱（DE3）は変えない |

## 20. 配色と書体

テーマは抹茶（`@astryxdesign/theme-matcha`）を読み、地と字は白とグレーに上書きする。上書きは `theme-overrides.css` の `[data-astryx-theme]` の1か所で、`light-dark(明, 暗)` で書く。`check-styles.ts` がこの名前と値の組だけを許す。

| 変数 | 明 | 暗 |
|---|---|---|
| `--color-background-surface` | `#ffffff` | `#1a1a1a` |
| `--color-background-body` | `#fafafa` | `#121212` |
| `--color-background-card` | `#ffffff` | `#1c1c1c` |
| `--color-background-muted` | `#f3f3f3` | `#242424` |
| `--color-background-popover` | `#ffffff` | `#1f1f1f` |
| `--color-border` | `#e6e6e6` | `#303030` |
| `--color-border-emphasized` | `#c4c4c4` | `#575757` |
| `--color-text-primary` | `#1d1d1d` | `#ececec` |
| `--color-text-secondary` | `#616161` | `#a8a8a8` |
| `--color-text-disabled` | `#8e8e8e` | `#838383` |
| `--color-icon-primary` | `#1d1d1d` | `#ececec` |
| `--color-icon-secondary` | `#767676` | `#949494` |
| `--color-overlay` | `#00000073` | `#000000a6` |
| `--color-overlay-hover` | `#0000000a` | `#ffffff0d` |
| `--color-overlay-pressed` | `#00000014` | `#ffffff1a` |
| `--color-neutral` | `#0000000d` | `#ffffff14` |
| `--color-skeleton` | `#e6e6e6` | `#303030` |

緑を残すのは主なボタン（`--color-accent`）だけで、「済み」の印は `--color-icon-gray`。黄（あなたの対応待ち）と赤（エスカレーション）はテーマのまま。明暗は端末の設定に従う。

書体は、見出しも本文も端末の日本語ゴシック体にそろえ、コードの等幅は JetBrains Mono のままにする。抹茶の見出しの筆記体と本文の書体は日本語を受け持たないため。テーマの `fonts.css` は読まず、自前の `fonts.css` が JetBrains Mono の latin・latin-ext だけをテーマの woff2 から読む。外の URL は読まない（`check-policy.ts --dist`）。

## 21. 画面から送る操作

画面のボタンで答え・指示・再開を送り、記録できたら、動いているランナーが次の回りで読む。

| 決まり | 中身 | 理由 | 止める仕組み |
|---|---|---|---|
| 欄を出すのは合言葉のある画面だけ | サーバーが配った index.html に起動ごとの合言葉（`meta[name="loop-board-answer"]`）があるときだけ、送る欄を出す | 送る口の無いサーバーで押せないボタンを出さない | `http-board-source.test.ts` |
| 問いの欄 | 1つを選ぶ部品で、推す案を選んでおく。送るボタンは1つ。選んだ案と書いた字は、引き出しを閉じても、送れなくても、画面を読み込み直しても残す。記録できた答えと、今の対応待ちに無い問いの下書きは消す | 押しただけで取り返しの付かない答えが送られないようにする。読み込み直して推す案に戻ると、選んでいない案を送りうる | `sending.test.ts`・`local-prefs.test.ts`・`drawer.view.test.ts`（送る中身） |
| 送る間・結果 | 送る間は「送っています」を出し、同じ操作を二重に送らない。送れなければボタンの横に理由を出す（応答が無いときは起こし直しを案内する）。記録できた後はカードの状態に出す | 記録した番は次の読みで消えるので、結果はカードの状態で分かる | `sending.test.ts`・`screen-state.test.ts`・`session.test.ts` |
| 送る中身の `at` | 答え・もう一度・やめるは、番の起きた時刻 `at` を付けて送る。止めるは付けない | 画面が見ていた番と違う番に記録しないため | `http-board-source.test.ts` |
| 記録されなかった操作 | 番が終わっていて記録されなかった答えや指示は、送った引き出しの一番上だけで知らせる。引き出しを離れるか次に送ると消える | 次の問いがあっても無くても気づけるようにし、同じことを2か所で言わない | `sending.test.ts`・`drawer.view.test.ts`・`screen-state.test.ts` |
| 止める前の確かめ | 「ループを止める」は確認の窓を通す。動いている作業（`runner.running`）があれば、打ち切られる件数とやり直しを伝える。止められなくなったら窓を閉じる。「やめる」の窓は、番が替わったら閉じる | ランナーは動いているエージェントをその場で打ち切る | `sends.test.tsx`・`screen-state.test.ts`・`drawer.view.test.ts` |
| 通知 | 新しい番は1回だけ知らせる。停止（再開できる状態）は、続く間に1回だけ知らせ、次の停止はまた知らせる | 読み直すたびに知らせ直さない | `turn-arrivals.test.ts` |
| PR への書く操作（Approve・draft・マージ・Approve の要否） | 同じ物を二重に送らない。送るのは画面で見た PR の先頭のコミットと取り込む先。応答が無いとき以外は全部を読み直してから返りを知らせる。返りの語は `parseChangeReply()` | 開いた後に変わった中身を送らず、前の様子のボタンが一瞬もどらないようにする | `change-pulls.test.ts`・`merge.property.test.ts`・`http-board-source.test.ts`・`parse.test.ts` |
| 書く操作の部品 | 押せないボタンも消さず、理由の1文を同じ画面に出す。緑は1か所に1つで、選択の欄が出ている間は中身のマージを主にしない。確かめの窓は開いた時の行だけで描き、送っている間は閉じない | 押した後に並びが動かず、始まったかが分からないまま窓が消えないようにする | `sends.test.tsx`（確かめの窓）・`changes.test.ts`（マージと設定で送る中身）・`pull-acts.view.test.ts`・`merge.property.test.ts`。並びと色はスクリーンショットの確かめ（機械は止めない） |
| コンフリクトの解消 | 送るのはループの再開（今の `restart`）だけで、ループが動いていれば何も送らず任せた形にする。ぶつかった所は窓を開いた時に1回だけ読み、返りを待たずに押せる。一覧（`pulls.json`）と中身（`pull.json`）の片方でもコンフリクトと言えば、コンフリクトとして見せる。自分から開く結果は、送る前に見ていた組の番号と違う組だけから取る。任せた形（題と文）にするのは、ループが解消する様子のときだけ。再開の失敗は、この窓から送った物だけを出す | ループは自分で解消に取りかかるので、足す指示が無い。2つは着く順がそろわず、古い方を見せると、マージが止まった直後に「なくなりました」と出る | `solve.view.test.ts`・`solve.test.ts`・`pulls.test.ts`・`pull.view.test.ts` |
| 追加の指定と、次の周への要求の送信・取り消し | 同じ宛先を返りが来るまで二重に送らない。送れなければ下書きを残し、下書きを消すのは届いたときだけ。下書きは、行き先にも欄のある字だけが宛先と一緒に移り（題は次の周どうしだけ）、行き先の書きかけは残す。送っている間は下書きを受けない。通った返りが途中で切れたら、失敗でなく、応答が無いのと同じに扱う。応答が無いとき以外は板と `theme.json` を読み直してから返りを知らせる。送れるかを決めるのは配る側で、返りの語は `parseSteerReply()` | 書いた字を失わず、二重に足さないようにする | `steering.property.test.ts`・`steering.test.ts`・`steer.view.test.ts`・`http-board-source.test.ts`・`parse.test.ts` |
| 会話 | 会話は下書きを書くだけで、「追加する」を押すまで何も記録しない。下書きと会話はいつも一緒に移り、一緒に消える。送った字は返事が来るまで入力欄の値に残し、失敗・やめる・読み込み直しで戻す。返りを待つ間は会話と下書きを受けない。同じ宛先を返りが来るまで二重に送らず、やめた後の返りは捨てる。板は読み直さない。送れない訳のある宛先でも会話はできる | 書いた字を失わず、下書きが別の宛先へ付かないようにする | `talk.test.ts`（domain・application）・`talk.property.test.ts`・`sends.test.tsx`（Enter）・`http-board-source.test.ts`・`parse.test.ts` |
| 返りの形は契約で確かめる | `parseSendReply()` が番号と本文の `result` の組を確かめ、食い違いは送れなかった（`failed`）にする。会話の口は `parseTalkReply()` が確かめ、知らない要求（404）は本文の語によらず `gone` | TY4 | `parse.test.ts` |
