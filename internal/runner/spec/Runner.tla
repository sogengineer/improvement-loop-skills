---- MODULE Runner ----
\* 改善ループの作り直しの段階1（止まらない土台）の、並行のコアの仕様。Go の実装より先に書き、設計に使う。
\* 1つ上のフォルダの仕様は主体が違う（Python のランナーと予期せぬ停止の表を写した物）ので流用しない。検査の表の T1 の引き金に入っている。
\* 状態の名は仕様の中では短い字のまま。Go の名は waiting→Pending、answer_wait→AwaitingAnswer、rescheduled→UpForReschedule（internal/record/domain/fold.go）。
\*
\* 写している物（右は Go の名前。internal/runner/ の下。記録は internal/record/ の下）:
\*   rec[l]            記録（追記だけ）を畳んだレーンの状態 … record の application/record.RecordPort と domain.FoldRecord・Record.Apply・Lane
\*   rec[l].tok・open  フェンシングトークンと、閉じていないか（「実行の終わり」が未記録か）… Lane.Token・Open。古い番号は Lane.Apply が拒む
\*   rec[l].pg         記録した子プロセスの組の番号（始まりの時刻つき）… domain.Group と spawned の行
\*   left[l]           リースの残り（実行中）・再スケジュールの明けまでの残り … Lane.LeaseUntil・WakeAt と application.Clock
\*   os[p]             OS が持つプロセスの組の表 … application.ProcessPort・Child と OccupancyPort（lsof）
\*   rn・lock          ランナーのプロセスと、ループごとの OS のロック … infrastructure/oslock.TryLock（flock。死ねば OS が外す）
\*   mine              今のランナーが自分で起こして待っているレーン。ランナーのメモリはこれだけで、落ちると消える … Runner.mine
\*   Issue・Spawn      「次は？」で依頼文をもらい、番号とリースを記録 → 子を待たせて起こす → 組の番号を記録 → 合図、の順 … Runner.issue
\*   os[p].go          子が合図を受けて動き出したか。合図の前にランナーが死ねば、子は始めずに終わる（HeldExits）… process.Hold（loopctl runner hold）
\*   Finish・Ask・Defer 返答を記録する（進んだ・判断の問い・再スケジュール）。終了理由で分かれる道は「今すぐ」と Defer の2つだけ … Runner.finish
\*   Redo・Back・Mend  返答は記録したが進まない（やり直す・契約に合わない返答。Back は戻す: 直しのステップ fix へ移る）。試行はステップごと
\*                     （tries は本のステップ・ft は直しのステップ）で、そのステップが進むと0に戻る。Mend は直しが通って本のステップへ帰る
\*   Abort             通過判定の「打ち切る」（レーンを閉じる）。どれも「実行の終わり」の1行に入る（段階3の設計書 2.2・3.2）
\*   Theme・Shut       テーマのレーン（ほかのレーンはその下のスライス）。テーマが閉じたら、走っていない下のレーンを同じ歩みで閉じ、
\*                     走っているレーンはその「実行の終わり」で閉じる（契約 2.3 の③）… Record.closeFamily
\*   Retro・env.rd     周を閉じる。取り込みでないレーンがどれも閉じてから（オーナー決定 A）… step.Survey
\*   Merge・MainMoves・PRGone  マージ後の main の取り込みのレーン（r<周>/<テーマ>/main-<連番> を1本で写す）。PR を出したテーマに、main が動くか
\*                     PR がマージか閉じたら開き、周を閉じた後も走る。テーマの閉じに巻き込まない（契約 2.5）… progress.NextMerge
\*   Over・Quit        ランナーが自分で終わる。追う PR が無い（done）か、最後の周から7日で1枚を書いた（expired）。開いた番号の無い
\*                     切れ目で終わり、OS は起こし直さない … engine.Follow・RunnerFinished
\*   Reap              前の子を止めて居残りを確かめ、「実行の終わり」を記録する（どの予期せぬ停止もこの1本）… Runner.reap
\*   Escalate・Wake    上限と居残りのエスカレーション・再スケジュールの明け … Runner.advance・pending
\*   閉じる            レーンを閉じる行は持たない（記録の形の版2。段階3の設計書 3.2）。閉じるのは、最後の進みの「実行の終わり」（Finish）・
\*                     通過判定の「打ち切る」（Abort）・人の「やめる」（Abandon）のどれかの行で、Fenced がほかの道を許さない
\*   Answer・Retry・Abandon・Halt  人の答えと、指示3つ（もう一度・このテーマをやめる・ループを止める）… answered の行・loopctl runner instruct
\*   Resume            止めた後に、人がランナーを起こし直す（指示ではない）… loopctl runner --resume
\*   stall・Stall       ループ全体のエスカレーション（起こし直しの密度・事前点検）。"burst" は同じ終了理由のエスカレーションが続いた、
\*                     または事前点検で要る操作が断られた: 新しく起こさず、開いている番号は見張り続ける。"boot" はランナー自身の起こし直しが続いた:
\*                     ランナーは何もせず再開を待つ。どちらも人の再開（Resume）だけが外す … Record.Stall・Runner.Round・runnercli の起き方
\*
\* 入れていない物（仕様の外の仮定）:
\*   - 記録の口の追記は、1行が丸ごと入るか入らないかのどちらか。壊れた行を寄せる動きは、性質のテストと通しの筋書きで確かめる
\*   - 時間は残りの刻みで写す。時間の合計の上限（再スケジュール・テーマ）とトークンの上限は、回数の上限で代える
\*   - リース（Lease）は1つの値で写す。どの性質も長さに依らず、刻みが進めば残りが0になることだけを使う（ステップごとの長さでも同じ）
\*   - やり直しの上限は1系統（段階3）。契約に合わない返答と通過判定の「やり直す」「戻す」は Redo で試行を1回使い、Limit で止まる。
\*     戻った先のステップの進みの数え直し（done を減らすこと）は入れない（戻る回数は試行の合計の上限で止まる）
\*   - 途中で権限に断られた試行は Reap の1本に入り、同じ断りが2回のエスカレーションも Limit に含めて写す（断りの文は持たない）。
\*     事前点検は空打ちの中身を持たず、断られたら Stall("burst") の印を付ける歩みで写す（いつ付けるかは非決定）
\*   - worktree に書くプロセスは、OS に聞けば必ず見える（lsof）。今いる場所を外へ移した子は見えず、この仕様では守れない
\*     （そのとき OneWriter は守れず、守りは記録の口と取り込みの番号の確かめだけになる）
\*   - 人がレーンを閉じた（やめる）後に残った子が worktree に書くことは、この仕様では見ない。待たされている子は書かない
\*   - 組の番号の記録と合図は1歩にまとめた（その間に落ちても、記録した組を Reap が止めるので、落ちる前と同じ扱い）
\*   - 始まりの時刻と組の番号が同じなら同じプロセス。OS のロックは持ち主が死ねば必ず外れ、取るのは1つだけ
\*   - ランナーは落ち続けない（MaxCrash で切る）。起こし直しの密度は Stall の印だけで写す（窓と回数は入れない。非決定で公平さを置かない）
\*   - 版の固定とドレインは、ランナーが落ちる歩み（Crash）の中に入る（開いている番号が無い切れ目で自分を終え、OS が起こし直す）。
\*     形の版が違うときの入れ替えは、ロックを取る前に起きるので、この仕様の歩みに出ない
\*   - 再スケジュールの明けのずらし、途中の保存と受け渡し、外への操作の冪等性、ステップの中身とスライスの並びは入れない
\*   - エンジンに返答を記録させられない（record の誤り）は、Finish・Ask・Defer が起きないことで写す。子が終わっていても
\*     リースが切れれば Reap が閉じる（left[l] = 0 の枝。リースはどの道でも効く）
\*   - 返答を記録させられないまま記録待ちの上限を過ぎたら、起こし直さずにエスカレーション（Go の Runner.unrecorded）。リースと同じ
\*     left[l] の刻みで写し、自分の子の left[l] = 0 の Reap が閉じた後にエスカレーションへ着いてよい（tell の枝。非決定）
\*   - エンジンの状態を読めない・次を聞けないのが続いたときと、ガードを入れられないとき（事前点検に含める）の
\*     ループ全体のエスカレーションは Stall("burst") で写す。人の再開は、起こし直しの密度の数えも外す（窓と回数は仕様の外）
\*   - エンジンの側で答え待ちのレーンが終わった（人がエンジンに答えてテーマが閉じた・打ち切った）ときは、答えたとして
\*     待ちに戻す。人の Answer と同じ歩みで写す。答えたかは、エンジンが答えを待つ問いを持たないことで見る（同じ Answer の歩み）
\*   - エンジンの券は写さない（待ちのレーンはいつでも Issue できる。取り込みのレーンだけは券の有無 Wanted を写す）。段階1の Python の
\*     エンジンが記録の外で終えたレーンの EndsOrTells は仕様の外。エンジンが上限でテーマを打ち切ったときは Escalate で写す
\*   - 取り込みのレーンは1本（main-2 以降は同じ形の繰り返し）。7日の窓は時間を写さず、Over("expired") の非決定で写す
EXTENDS Naturals, FiniteSets

CONSTANTS Lanes, Theme, Merge, Runners, Pgids,  \* レーン・テーマのレーン・取り込みのレーン・ランナーのプロセス（1 から）・組の番号
          NSteps,                 \* PR までに要る進みの数（ステップが済んだ・スライスが済んだ）
          MaxTry, MaxTotal,       \* 進みの無いままの試行の上限・テーマの試行の合計の上限
          MaxResched,             \* 1つのステップでの再スケジュールの回数の上限
          Lease, Wait,            \* 1回の試行の時間の上限（リース）・再スケジュールの待ちの長さ
          MaxCrash, MaxForeign, MaxRetry  \* 環境の大きさ: ランナーの落ち・関係の無いプロセス・人の「もう一度」の回数

VARIABLES rec, left, os, rn, lock, mine, halt, env, stall
vars == <<rec, left, os, rn, lock, mine, halt, env, stall>>

States == {"waiting", "running", "rescheduled", "escalated", "answer_wait", "closed"}
Stalls == {"none", "burst", "boot"}
Free == [lane |-> "free", tok |-> 0, ans |-> FALSE, go |-> FALSE]
Foreign == [lane |-> "foreign", tok |-> 0, ans |-> FALSE, go |-> FALSE]
MaxTok == (MaxTotal + (NSteps + MaxTry) * (MaxResched + 1)) * (MaxRetry + 1)
Up == \E r \in Runners : rn[r] = "up"
\* OS に聞く: レーンの worktree に居るプロセスの組
Occ(l) == {p \in Pgids : os[p].lane = l}
\* 今の番号で起こす子。依頼文には、記録にある人の答えが入る。go は、合図を受けて動き出したか
Kid(l, g) == [lane |-> l, tok |-> rec[l].tok, ans |-> rec[l].ans /\ ~rec[l].fix, go |-> g]
\* 記録した組の番号のプロセスが、記録した子そのもの（始まりの時刻が合う）
Same(l) == rec[l].pg # 0 /\ os[rec[l].pg].lane = l /\ os[rec[l].pg].tok = rec[l].tok
Limit(r) == r.done < NSteps /\ (r.tries >= MaxTry \/ r.ft >= MaxTry \/ r.total >= MaxTotal)
After(r) == [r EXCEPT !.st = IF r.done = NSteps THEN "closed" ELSE IF Limit(r) THEN "escalated" ELSE "waiting"]
Shut(k) == IF rec[k].open \/ k = Merge THEN rec[k] ELSE [rec[k] EXCEPT !.st = "closed"]
\* テーマのレーンが閉じたら下のレーンを閉じる。閉じたテーマの下で走っていたレーンは、その終わりで閉じる。取り込みのレーンは巻き込まない
Set(l, r) == LET q == IF l \notin {Theme, Merge} /\ rec[Theme].st = "closed" /\ ~r.open THEN [r EXCEPT !.st = "closed"] ELSE r
             IN rec' = [k \in Lanes |-> IF k = l THEN q ELSE IF l = Theme /\ q.st = "closed" THEN Shut(k) ELSE rec[k]]
\* 時計は閉じたレーンには残さない（テーマの閉じで下のレーンが閉じたときも）。rec' を決めた後に書く
Timer(l, n) == left' = [k \in Lanes |-> IF rec'[k].st = "closed" THEN 0 ELSE IF k = l THEN n ELSE left[k]]
\* PR を出した（テーマが最後の進みで閉じた）。追うのは、取り込みのレーンが PR のマージか閉じたを記録するまで。取り込みのレーンの券があるか
Shipped == rec[Theme].done = NSteps
Following == Shipped /\ ~(env.gone /\ rec[Merge].st = "closed")
Wanted == Shipped /\ (env.mv \/ env.gone)

Init == /\ rec = [l \in Lanes |-> [st |-> "waiting", tok |-> 0, open |-> FALSE, pg |-> 0, tries |-> 0, total |-> 0,
                                   rs |-> 0, done |-> 0, ans |-> FALSE, fix |-> FALSE, ft |-> 0]]
        /\ left = [l \in Lanes |-> 0] /\ os = [p \in Pgids |-> Free] /\ rn = [r \in Runners |-> "down"]
        /\ lock = 0 /\ mine = {} /\ halt = FALSE /\ stall = "none"
        /\ env = [crash |-> 0, retry |-> 0, rd |-> FALSE, mv |-> FALSE, gone |-> FALSE, end |-> "none", off |-> FALSE]

\* ---- ランナー（ロックを持つ1つだけが動く）----
\* 待ち → 実行中。居残りが無いことを OS に聞いてから、新しい番号とリースを記録する（起こすより先）
Issue(l) == LET r == rec[l] IN
            /\ Up /\ ~halt /\ stall = "none" /\ r.st = "waiting" /\ r.done < NSteps /\ ~Limit(r) /\ Occ(l) = {}
            /\ env.end = "none" /\ (l = Merge => Wanted)
            /\ Set(l, [r EXCEPT !.st = "running", !.tok = @ + 1, !.open = TRUE, !.pg = 0, !.total = @ + 1])
            /\ Timer(l, Lease) /\ mine' = mine \cup {l} /\ UNCHANGED <<os, rn, lock, halt, env, stall>>
Fork(l, p, g) == Up /\ l \in mine /\ rec[l].pg = 0 /\ os[p] = Free /\ os' = [os EXCEPT ![p] = Kid(l, g)]
\* 子を待たせて起こし、組の番号を記録してから、合図を送って動かす
Spawn(l, p) == Fork(l, p, TRUE) /\ Set(l, [rec[l] EXCEPT !.pg = p]) /\ UNCHANGED <<left, rn, lock, mine, halt, env, stall>>
\* 自分の子が返答を残して終わった。記録の口は、開いている今の番号の返答だけを受け、受けたら番号を閉じる
Ends(l) == Up /\ stall # "boot" /\ l \in mine /\ rec[l].open /\ Same(l) /\ os[rec[l].pg].go
Out(l, r) == /\ os' = [os EXCEPT ![rec[l].pg] = Free] /\ Set(l, [r EXCEPT !.open = FALSE, !.pg = 0]) /\ mine' = mine \ {l}
             /\ UNCHANGED <<rn, lock, halt, env, stall>>
\* 進んだ（ステップかスライスが済んだ）。進みの無い試行と再スケジュールの数を0に戻し、使い終えた答えを外す。最後の進みなら、同じ行でレーンが閉じる
Finish(l) == Ends(l) /\ ~rec[l].fix /\ Out(l, After([rec[l] EXCEPT !.done = @ + 1, !.tries = 0, !.rs = 0, !.ans = FALSE])) /\ Timer(l, 0)
\* 返答は記録したが進まない（やり直す・契約に合わない返答）。今のステップの試行を1回使い、上限ならエスカレーション
Miss(r) == IF r.fix THEN [r EXCEPT !.ft = @ + 1] ELSE [r EXCEPT !.tries = @ + 1]
Redo(l) == Ends(l) /\ Out(l, After(Miss(rec[l]))) /\ Timer(l, 0)
\* 戻す: 本のステップの試行を1回使い、直しのステップへ。直しが通ったら（Mend）本のステップへ帰る。本のステップの試行と答えは残す
Back(l) == Ends(l) /\ ~rec[l].fix /\ Out(l, After([rec[l] EXCEPT !.tries = @ + 1, !.fix = TRUE])) /\ Timer(l, 0)
Mend(l) == Ends(l) /\ rec[l].fix /\ Out(l, After([rec[l] EXCEPT !.fix = FALSE, !.ft = 0, !.rs = 0])) /\ Timer(l, 0)
\* 通過判定の「打ち切る」。開いている今の番号の「実行の終わり」で、レーンを閉じる
Abort(l) == Ends(l) /\ Out(l, [rec[l] EXCEPT !.st = "closed"]) /\ Timer(l, 0)
\* 判断の問い。実行中 → 答え待ち
Ask(l) == Ends(l) /\ ~rec[l].fix /\ Out(l, [rec[l] EXCEPT !.st = "answer_wait"]) /\ Timer(l, 0)
\* 時刻まで待ってやり直す（使用量の上限・提供元につながらない）。試行の数は使わない（合計にも数えない）
Defer(l) == Ends(l) /\ Out(l, [rec[l] EXCEPT !.st = "rescheduled", !.rs = @ + 1, !.total = @ - 1]) /\ Timer(l, Wait)
\* 起こし直しの1本。閉じていない番号を引き、自分の子でない・リース切れ・子が居ない・ループを止める、のどれでも同じ。
\* 始まりの時刻が合う子だけを止め、worktree の居残りを聞き、「実行の終わり」を記録する。居残りがあればエスカレーション。
\* 自分の子の時間切れは、記録待ちの上限を過ぎた（返答を記録させられない）ときもエスカレーション（tell）
Reap(l) == LET r == rec[l]
               hit == Same(l)
               stay == Occ(l) \ (IF hit THEN {r.pg} ELSE {})
               end == Miss([r EXCEPT !.open = FALSE, !.pg = 0])
           IN /\ Up /\ r.open /\ (l \notin mine \/ left[l] = 0 \/ halt \/ (r.pg # 0 /\ ~hit))
              /\ os' = IF hit THEN [os EXCEPT ![r.pg] = Free] ELSE os
              /\ \E tell \in (IF l \in mine /\ left[l] = 0 THEN BOOLEAN ELSE {FALSE}) :
                    Set(l, IF stay # {} \/ tell THEN [end EXCEPT !.st = "escalated"] ELSE After(end))
              /\ Timer(l, 0) /\ mine' = mine \ {l} /\ UNCHANGED <<rn, lock, halt, env, stall>>
\* 上限に当たった・居残りが消えない（待ち）、再スケジュールの上限に当たった（再スケジュール）
Escalate(l) == LET r == rec[l] IN
               /\ Up /\ \/ r.st = "waiting" /\ r.done < NSteps /\ (Limit(r) \/ Occ(l) # {})
                        \/ r.st = "rescheduled" /\ r.rs > MaxResched
               /\ Set(l, [r EXCEPT !.st = "escalated"]) /\ Timer(l, 0) /\ UNCHANGED <<os, rn, lock, mine, halt, env, stall>>
Wake(l) == /\ Up /\ rec[l].st = "rescheduled" /\ rec[l].rs <= MaxResched /\ left[l] = 0
           /\ Set(l, [rec[l] EXCEPT !.st = "waiting"]) /\ UNCHANGED <<left, os, rn, lock, mine, halt, env, stall>>
\* ランナー自身の起こし直しが続いた（stall = "boot"）ときは、何もせず人の再開を待つ
RunnerDoes(l) == stall # "boot" /\ (Issue(l) \/ (\E p \in Pgids : Spawn(l, p)) \/ Reap(l) \/ Escalate(l) \/ Wake(l))

\* 起こし直しの密度を超えた。ループ全体のエスカレーションを1枚記録する（窓と回数は仕様の外。公平さを置かない）
Stall(k) == Up /\ stall = "none" /\ stall' = k /\ UNCHANGED <<rec, left, os, rn, lock, mine, halt, env>>

\* ---- 環境: OS・落ちる・時計 ----
\* ランナーが起きてロックを取る。取れなければ、後から来たランナーはすぐ終わる（何も変えないので、歩みに出ない）
Boot(r) == /\ rn[r] = "down" /\ lock = 0 /\ ~env.off /\ rn' = [rn EXCEPT ![r] = "up"] /\ lock' = r
           /\ UNCHANGED <<rec, left, os, mine, halt, env, stall>>
\* ランナーが落ちる。子は生き残る。ロックは OS が外し、メモリ（mine）は消える
Gone(r) == /\ env.crash < MaxCrash /\ rn' = [rn EXCEPT ![r] = "down"] /\ env' = [env EXCEPT !.crash = @ + 1]
           /\ lock' = (IF lock = r THEN 0 ELSE lock) /\ mine' = (IF lock = r THEN {} ELSE mine)
Crash(r) == rn[r] # "down" /\ Gone(r) /\ UNCHANGED <<rec, left, os, halt, stall>>
\* 子を起こした直後、組の番号を記録する前にランナーが落ちる。子は合図を待ったまま残る
SpawnCrash(l, p) == Fork(l, p, FALSE) /\ Gone(lock) /\ UNCHANGED <<rec, left, halt, stall>>
\* 合図を待つ子は、ランナーが死んだと分かって、始めずに終わる
HeldExits(p) == /\ os[p].lane \in Lanes /\ ~os[p].go /\ os' = [os EXCEPT ![p] = Free]
                /\ UNCHANGED <<rec, left, rn, lock, mine, halt, env, stall>>
\* 子が返答を残さずに終わる・落ちる（居残りが自分で消えるのもこれ）
KidDies(p) == os[p].lane \in Lanes /\ os' = [os EXCEPT ![p] = Free] /\ UNCHANGED <<rec, left, rn, lock, mine, halt, env, stall>>
\* 記録に残っている組の番号が空いた所を、ループと関係の無いプロセスが取る（番号の使い回し）
Stranger(p) == /\ os[p] = Free /\ (\E l \in Lanes : rec[l].pg = p) /\ Cardinality({q \in Pgids : os[q] = Foreign}) < MaxForeign
               /\ os' = [os EXCEPT ![p] = Foreign] /\ UNCHANGED <<rec, left, rn, lock, mine, halt, env, stall>>
Tick == /\ \E l \in Lanes : left[l] > 0
        /\ left' = [l \in Lanes |-> IF left[l] > 0 THEN left[l] - 1 ELSE 0] /\ UNCHANGED <<rec, os, rn, lock, mine, halt, env, stall>>

\* ---- 人（公平さは仮定しない）----
Human(l, r) == Set(l, r) /\ UNCHANGED <<left, os, rn, lock, mine, halt, stall>>
\* 答え待ち → 待ち。答えは記録に残り、そのステップが進むまで、どの試行の依頼文にも入る
Answer(l) == rec[l].st = "answer_wait" /\ Human(l, [rec[l] EXCEPT !.st = "waiting", !.ans = TRUE]) /\ UNCHANGED env
\* もう一度（オーナー決定 12/18）。上限の数え（進みの無い試行・再スケジュール・テーマの合計）を0に戻す
Retry(l) == /\ rec[l].st = "escalated" /\ env.retry < MaxRetry /\ env' = [env EXCEPT !.retry = @ + 1]
            /\ Human(l, [rec[l] EXCEPT !.st = "waiting", !.tries = 0, !.ft = 0, !.total = 0, !.rs = 0])
\* このテーマをやめる。エスカレーション済みと答え待ちのどちらからでも。テーマも閉じ、走っていない下のレーンを閉じる
\* （スライスのレーンをやめるのは、テーマのレーンが走っていない間。テーマのレーンはスライスが済むまで起こさない）
Abandon(l) == /\ rec[l].st \in {"escalated", "answer_wait"} /\ ~rec[Theme].open
              /\ rec' = [k \in Lanes |-> IF k = l THEN [rec[l] EXCEPT !.st = "closed"] ELSE Shut(k)]
              /\ Timer(l, 0) /\ UNCHANGED <<os, rn, lock, mine, halt, stall, env>>
\* ループを止める。止めたしるしを記録し、新しく起こさず、開いている番号は Reap が閉じて待ちに置く
Halt == ~halt /\ halt' = TRUE /\ UNCHANGED <<rec, left, os, rn, lock, mine, env, stall>>
\* 再開は、人がランナーを起こし直す（指示3つには入らない）。ループ全体のエスカレーションも外す
Resume == (halt \/ stall # "none") /\ halt' = FALSE /\ stall' = "none" /\ UNCHANGED <<rec, left, os, rn, lock, mine, env>>
\* 周を閉じる（retro）。どのレーンも閉じてから（エスカレーション済み・答え待ちのレーンは、人が「もう一度」か「やめる」を選ぶまで待つ）
Retro == /\ Up /\ ~halt /\ stall = "none" /\ ~env.rd /\ \A l \in Lanes \ {Merge} : rec[l].st = "closed"
         /\ env' = [env EXCEPT !.rd = TRUE] /\ UNCHANGED <<rec, left, os, rn, lock, mine, halt, stall>>

\* GitHub の側（公平さは置かない）: main が動いた・人が PR をマージか閉じた
MainMoves == Shipped /\ ~env.mv /\ env' = [env EXCEPT !.mv = TRUE] /\ UNCHANGED <<rec, left, os, rn, lock, mine, halt, stall>>
PRGone == Shipped /\ ~env.gone /\ env' = [env EXCEPT !.gone = TRUE] /\ UNCHANGED <<rec, left, os, rn, lock, mine, halt, stall>>
\* 全周の後の追いの終わり。done は追う PR が無い、expired は7日（時間は写さない）で1枚。券を出さず、開いた番号が無くなれば終わる（off）
Over(k) == /\ Up /\ ~halt /\ stall # "boot" /\ env.rd /\ env.end = "none" /\ (k = "done") = ~Following /\ env' = [env EXCEPT !.end = k]
           /\ stall' = (IF k = "done" THEN stall ELSE "burst") /\ UNCHANGED <<rec, left, os, rn, lock, mine, halt>>
Quit == Up /\ env.end # "none" /\ (\A l \in Lanes : ~rec[l].open) /\ rn' = [r \in Runners |-> "down"] /\ lock' = 0 /\ mine' = {}
        /\ env' = [env EXCEPT !.off = TRUE] /\ UNCHANGED <<rec, left, os, halt, stall>>
Settled(l) == rec[l].st \in {"closed", "escalated", "answer_wait"} \/ (l = Merge /\ rec[l].st = "waiting" /\ ~Wanted)
\* 何も起きない歩みを許すのは、ループを止めた後か、ループ全体のエスカレーションの後か、ランナーが終わった後か、全部のレーンが人の番か閉じた後だけ
Idle == (halt \/ stall # "none" \/ env.off \/ \A l \in Lanes : Settled(l)) /\ UNCHANGED vars

Next == \/ \E l \in Lanes : \/ RunnerDoes(l) \/ Finish(l) \/ Redo(l) \/ Back(l) \/ Mend(l) \/ Abort(l) \/ Ask(l) \/ Defer(l)
                            \/ Answer(l) \/ Retry(l) \/ Abandon(l)
                            \/ \E p \in Pgids : SpawnCrash(l, p)
        \/ \E p \in Pgids : KidDies(p) \/ HeldExits(p) \/ Stranger(p)
        \/ \E r \in Runners : Boot(r) \/ Crash(r)
        \/ Tick \/ Halt \/ Resume \/ Idle \/ Stall("burst") \/ Stall("boot") \/ Retro
        \/ MainMoves \/ PRGone \/ Over("done") \/ Over("expired") \/ Quit
\* 公平さの仮定（弱い公平さだけ）: ①動けるランナーは、レーンごとに、できる手をいずれ打つ ②時計は進む
\* ③ランナーが居なければ、OS はいずれ起こし直す ④合図を待つ子は、ランナーが死ねばいずれ終わる ⑤追う物が無ければいずれ自分で終わる。
\* 子の返答・人の答えと指示には公平さを置かない
Fair == /\ \A l \in Lanes : WF_vars(RunnerDoes(l))
        /\ WF_vars(Tick) /\ WF_vars(\E r \in Runners : Boot(r)) /\ \A p \in Pgids : WF_vars(HeldExits(p)) /\ WF_vars(Retro)
        /\ WF_vars(Over("done")) /\ WF_vars(Quit)
Spec == Init /\ [][Next]_vars /\ Fair

TypeOK == /\ rec \in [Lanes -> [st : States, tok : 0..MaxTok, open : BOOLEAN, pg : Pgids \cup {0}, tries : 0..MaxTry,
                               total : 0..MaxTotal, rs : 0..(MaxResched + 1), done : 0..NSteps, ans : BOOLEAN, fix : BOOLEAN, ft : 0..MaxTry]]
          /\ left \in [Lanes -> 0..(IF Lease > Wait THEN Lease ELSE Wait)]
          /\ os \in [Pgids -> {Free, Foreign} \cup [lane : Lanes, tok : 1..MaxTok, ans : BOOLEAN, go : BOOLEAN]]
          /\ rn \in [Runners -> {"down", "up"}] /\ lock \in Runners \cup {0} /\ mine \subseteq Lanes /\ halt \in BOOLEAN
          /\ env \in [crash : 0..MaxCrash, retry : 0..MaxRetry, rd : BOOLEAN, mv : BOOLEAN, gone : BOOLEAN,
                    end : {"none", "done", "expired"}, off : BOOLEAN] /\ stall \in Stalls

\* ---- 性質1: 記録を失わない ----
\* 記録を畳んだ状態は6つのどれか1つで、番号が開いているのは実行中だけ。時計が残るのは実行中と再スケジュールだけ
Consistent == \A l \in Lanes : /\ rec[l].open <=> rec[l].st = "running"
                               /\ rec[l].pg # 0 => rec[l].open
                               /\ left[l] > 0 => rec[l].st \in {"running", "rescheduled"}
\* ランナーのメモリは記録にある物だけを指す。生きている子の番号は、起こす前に記録してある
MemoryInRecord == /\ mine \subseteq {l \in Lanes : rec[l].open} /\ (~Up => mine = {})
                  /\ \A p \in Pgids : os[p].lane \in Lanes => os[p].tok <= rec[os[p].lane].tok
\* 番号と進みは減らない。閉じたレーンは変わらない。ランナーが落ちる歩みで、記録（ループ全体のエスカレーションを含む）は変わらない
KeepsRecord == [][/\ \A l \in Lanes : /\ rec'[l].tok >= rec[l].tok /\ rec'[l].done >= rec[l].done
                                      /\ rec[l].st = "closed" => rec'[l] = rec[l]
                  /\ (\E r \in Runners : rn[r] # "down" /\ rn'[r] = "down") => (rec' = rec /\ stall' = stall)]_vars

\* ---- 性質2: 同じものを二重に走らせない ----
\* ループのランナーは多くて1つで、ロックを持つ
OneRunner == Cardinality({r \in Runners : rn[r] = "up"}) <= 1 /\ \A r \in Runners : rn[r] = "up" => lock = r
\* 1つの worktree に書くプロセスの組は多くて1つ（1つのレーンで生きている実行も多くて1つ）
OneWriter == \A l \in Lanes : Cardinality(Occ(l)) <= 1
\* 動いている子は、開いている今の番号の、記録した組だけ。記録の無い子・閉じた番号の子は、待ったまま動かない
NoLooseWriter == \A p \in Pgids : os[p].go => LET r == rec[os[p].lane] IN r.open /\ r.tok = os[p].tok /\ r.pg = p
\* 返答（進み・問い・再スケジュール）が記録に入るのは、開いている番号から1回だけ。番号は開くたびに1つ増え、使い回さない。
\* レーンが閉じるのは、開いている番号の「実行の終わり」（最後の進み・打ち切る）か、人の「やめる」（エスカレーション済み・答え待ちから）か、テーマが閉じたときだけ
Fenced == [][\A l \in Lanes : LET a == rec[l]
                                  b == rec'[l]
                              IN /\ (b.done # a.done \/ b.rs > a.rs \/ (b.st = "answer_wait" /\ a.st # "answer_wait"))
                                    => (a.open /\ ~b.open)
                                 /\ (b.tok # a.tok \/ (b.open /\ ~a.open)) => (b.tok = a.tok + 1 /\ b.open /\ ~a.open)
                                 /\ (b.st = "closed" /\ a.st # "closed")
                                    => ((a.open /\ ~b.open) \/ a.st \in {"escalated", "answer_wait"} \/ rec'[Theme].st = "closed")]_vars
\* 番号を使い回した、ループと関係の無いプロセスは止めない
SparesStrangers == [][\A p \in Pgids : os[p] = Foreign => os'[p] = Foreign]_vars

\* ---- 性質3: 必ず終わるか、人に知らせる ----
\* 人が何もしなくても、どのレーンも、閉じた（PR・やめた）・エスカレーション済み・答え待ちのどれかに着く。
\* 人が答えるか「もう一度」と指示した後も、また着く。ループ全体のエスカレーションは人に知らせた所に数える。
\* 「ループを止める」の後は、人が起こし直さない限り、開いている番号が全部閉じる（ランナー自身の起こし直しが続いて何もしないときを除く）
EndsOrTells == \A l \in Lanes : []<>(Settled(l) \/ halt \/ stall # "none" \/ env.end = "expired")
HaltStops == halt ~> (~halt \/ stall = "boot" \/ \A l \in Lanes : ~rec[l].open)

\* ---- 性質4: 人の答えは次の試行の依頼文に入り、答えでテーマが閉じない ----
\* 開いている番号の子の依頼文は、記録にある答えを、問うたステップ（本のステップ）の試行のときだけ持つ
AnswerInPrompt == \A p \in Pgids : LET l == os[p].lane IN
                  (l \in Lanes /\ rec[l].open /\ os[p].tok = rec[l].tok) => os[p].ans = (rec[l].ans /\ ~rec[l].fix)
\* 答えが記録から外れるのは、問うたステップが進んだとき（done が増えた）だけ。直しのステップの進み（Mend）では外れない。答えが入る歩みの先は待ちだけ。
\* 答え待ちから出る先は、答えの入った待ちか、人の「やめる」で閉じたのどちらか
AnswerKept == [][\A l \in Lanes : /\ (rec[l].ans /\ ~rec'[l].ans) => rec'[l].done > rec[l].done
                                  /\ (rec'[l].ans /\ ~rec[l].ans) => rec'[l].st = "waiting"
                                  /\ (rec[l].st = "answer_wait" /\ rec'[l].st \notin {"answer_wait", "closed"})
                                     => (rec'[l].st = "waiting" /\ rec'[l].ans)]_vars

\* ---- 性質5: 周を閉じる・閉じ残しが無い ----
\* 周が閉じたら、取り込みでないレーンはどれも閉じている。テーマが閉じたら、下のレーンは閉じたか、走っていて終わりで閉じる
RoundLast == env.rd => \A l \in Lanes \ {Merge} : rec[l].st = "closed"
NoLeftover == rec[Theme].st = "closed" => \A l \in Lanes \ {Merge} : rec[l].st = "closed" \/ rec[l].open
\* 取り込みでないレーンがどれも閉じたら、周はいずれ閉じる（ループを止めた・ループ全体のエスカレーションの間を除く）
RoundCloses == (\A l \in Lanes \ {Merge} : rec[l].st = "closed") ~> (env.rd \/ halt \/ stall # "none")

\* ---- 性質6: 全周の後の追い ----
\* 取り込みのレーンは PR を出したテーマにだけ開く。ランナーが終わるのは周が閉じた後で、追う PR が無ければ取り込みでないレーンも閉じている
MergeAfterPR == rec[Merge].tok > 0 => Shipped
OverClean == env.end # "none" => env.rd /\ (env.end = "done" => ~Following)
\* 周が閉じ、追う PR が無くなったら、ランナーはいずれ自分で終わる（止めた・ランナー自身の起こし直しが続いたときを除く）
SelfEnds == (env.rd /\ ~Following) ~> (env.off \/ halt \/ stall = "boot")
====
