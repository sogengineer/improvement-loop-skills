# 通しの筋書き（段階3）

人が持つ違和感を筋書きにした通しの検査です。偽のエージェントと手元の git のリポジトリで、要求から PR までを毎回走らせます。Python は使いません。

```mermaid
flowchart LR
  S[筋書き<br/>*_test.go] -->|起こす・指示・答え| Y[系 loopSystem]
  Y -->|波1| T[替え玉の系<br/>standin_*_test.go]
  Y -.->|波2| L[本物の loopctl]
  T --> A[偽のエージェント<br/>fakeagent]
  T --> G[偽の GitHub<br/>fakegithub]
  S -->|読む| R[記録（形の版2）と<br/>偽のプログラムの控え]
```

## ファイルの場所

| 場所 | 中身 |
|---|---|
| `script` | 台本（偽のプログラムの振る舞い）と控えのファイルの名前。偽のプログラムと筋書きが共有する |
| `fakeagent` | 偽のエージェント。`claude`・`claude-headless`・`codex` の名で起き、依頼文の頭の行（本物の雛形の「- ステップ: …」の行も）で何の実行かを知り、スライスの実装は宣言したファイルだけを触る。`claude plugin list・install` はガードの手順の代わり。`check` の名では対象のリポジトリの検査のコマンドになる |
| `fakegithub` | 偽の GitHub。`gh`（auth status・repo view・pr list・pr create・pr view・CI を聞く api・run view）と PR の出し口の名で起きる |
| `*_test.go` | 土台（`world`）・観察（`observe`）・系の口（`system`）・替え玉の系（`standin_*`）・筋書き |

## 決めたこと

| 決め | 訳 |
|---|---|
| 筋書きは系の口（`loopSystem`）だけを動かし、合否は記録と偽のプログラムの控えから読む | 波2で本物の loopctl に差し替えても、筋書きと観察を書き直さない |
| 波1の替え玉の系は、テストの実行ファイルをランナーと包みの役で起こし直す | ランナーを落とす・2つ起こす・包みを落とす筋書きは、別のプロセスでないと確かめられない |
| 偽のエージェントは依頼文の「名前: 値」の頭の行（`step`・`round`・`theme`・`slice`・`attempt`・`reply_path`）だけを読む | 依頼文の形は L3 の雛形が決める。差し込み口の名前と同じ名前の行だけを約束にする |
| 返答は `loop-result` の囲みの JSON（`result.Step` の形）。経過の出力（stream-json）ならトークンも出す | 今の返答の契約と同じ取り出し方で、包みがトークンを記録できる |
| 系が持たない能力が要る筋書きは、波1では回さない（skip） | 画面のデータ・隔離・古い形・席の替えは、本物のエンジンと画面のデータの形が決まるまで確かめられない。本物の系は全部持つので、波2では1本も skip しない |

## 筋書き

| 元 | 筋書き | 波1 |
|---|---|---|
| 3.4 途中で止まる | `TestScenarioCrashesAnywhereStillReachPR` | 回る |
| 3.4 二重に動く | `TestScenarioRunnerCrashLeavesOneWriterPerWorktree` | 回る |
| 3.4 PR が2本できる / 7.2 エンジンのステップが落ちる | `TestScenarioPublishCrashLeavesOnePR`・`TestScenarioCheckCrashRestartsLikeAnAgent` | 回る |
| 3.4 起きるたびに落ちる | `TestScenarioBrokenRecordLineIsSetAside` | 回る |
| 3.4 Board は動いて見えるのに進んでいない | `TestScenarioScreenSaysWhoseTurnWhileStuck` | 画面のデータ |
| 3.4 終わったのか止まったのか分からない | `TestScenarioStateIsOneOfSixAfterCrashAndAtTheEnd` | 画面のデータ |
| 3.4 答えたのに中断する | `TestScenarioAnswerSurvivesRunnerCrashes` | 回る |
| 3.4 無人のはずが手作業を頼まれる | `TestScenarioDeniedMidwayRetriesAnotherWay`・`TestScenarioSameDenialTwiceEscalatesOnlyTheTheme`・`TestScenarioPreflightDenialStartsNoAgent` | 回る |
| 3.4 関係ないテストで落ちる | `TestScenarioFlakyTestIsQuarantined` | 隔離 |
| 3.4 出した要求が黙って消える | `TestScenarioAbandonedThemeIsListedWithAReason` | 画面のデータ |
| 3.4 問いが記号とファイル名で読めない | `TestScenarioSymbolQuestionIsSentBack` | 画面のデータ |
| 7.2 8ステップを端から端まで | `TestScenarioEightStepsEndToEnd` | 回る |
| 7.2 記録が1系統 | `TestScenarioRecordIsOneSystem` | 回る |
| 7.2 やり直しの上限が1系統 | `TestScenarioRefusedRepliesEscalateAtTheRunnerLimit` | 回る |
| 7.2 古い形のループを開く | `TestScenarioOldFormatLoopIsLeftAlone` | 古い形 |
| 7.2 答えが依頼文に入り続ける | `TestScenarioAnswerStaysInEveryBrief` | 回る |
| 7.2 使用量の上限で席を替える | `TestScenarioReviewSeatAtUsageLimitIsReplaced` | 席の替え |
| proofsniff の無い機械で `formal-check: auto` のループが、問いを出さずに PR まで進み、飛ばした理由が本文に出る。入れる・起こすコマンドは呼ばない | `TestScenarioRealFormalCheckIsSkippedWithoutProofsniff`（`real_formal_test.go`。偽の `claude` はプラグインの呼び出しを、偽の `docker` は全部の呼び出しを控える） | 回る |
| CI が落ちたらテーマを閉じずに直しへ戻る | `TestScenarioRealLoopctlFixesAFailingCI`（`real_test.go`） | 回る |
| 受け入れで戻った後の直しも、独立レビューを通してから PR にする | `TestScenarioRealFixAfterAcceptIsReviewedBeforeThePull`（`reviewed_test.go`） | 回る |
| スライスの途中に届いた追加の指定を、直しの1回で取り込み、レビューと受け入れを通してから PR にする | `TestScenarioRealSteeringDuringASliceIsTakenBeforeThePull`（`steering_test.go`） | 回る |
| 本物の loopctl の通し（L8b が手で回した物） / 全周の後も開いた PR を追う | `TestScenarioRealLoopctlFollowsThePullUntilMerged`（`real_test.go`。本物の loopctl・付属の PR を出すスクリプト・偽の GitHub。ガードは偽の claude と一時の HOME で、本物のプラグインの記録を増やさない） | 回る |
| 入れた直後の3つのコマンド（`init`・`request`・`runner`）で、設定を手で書かずに draft の PR が1本出る | `TestScenarioRealInitThenRequestThenRunnerOpensOnePullRequest`（`real_init_test.go`。どれも `--config` なし。origin へは偽の ssh でつなぎ、`codex` はつながっていない） | 回る |
| 決まりのコマンドが走る間は、ランナーの検査と同じ空きを持つ | `TestScenarioRealRulesCommandHoldsTheSlotOfTheRunner`（`real_whole_test.go`。設定の `implement-check-command` に待つ台本を書く） | 回る |
| 英語のループが、要求から draft の PR まで日本語を出さずに進む | `TestScenarioRealEnglishLoopReachesThePullWithoutJapanese`（`real_english_test.go`。偽のエージェントは、依頼文の「英語で書く」を読んで英語で返す。機械の言語は日本語にしておく） | 回る |

`pulled_test.go`・`pulled_slice_test.go`（人が PR を書き換える・足す）と `counted_test.go`（取り込みの直後に落ちても、エージェントのコミットを正しく数える）は筋書きでなく系の口を通りません。本番の git・PR・結果のファイルの口を並べて使うため、層の決まりの外のここに置き、`-short` でも回します。

回し方: `go test -race ./internal/scenario/...`（`-short` では回さない）。でたらめに落とす筋書きは、ログの `SCENARIO_SEED` を環境変数に渡すと同じ所で落ちる。
