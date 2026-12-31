import type { ReactNode, Ref } from "react";
import type { ScreenState } from "@/application/screen-state";
import { FreeText } from "@/contract/free-text";
import type { Board, LoopBoard } from "@/contract/loop-board.types";
import { formatClock } from "@/domain/durations";
import { isOffline } from "@/domain/poll-delay";
import { pullTable, shownBoard } from "@/domain/pulls";
import { formatRoute } from "@/domain/route";
import { loopsIn, scopeState } from "@/domain/scope";
import { HALT, haltKey, itemKey, type SendRequest } from "@/domain/sending";
import type { QueuedRequest } from "@/domain/steering";
import { approveProjects } from "@/domain/views/approve-modes.view";
import { attentionView } from "@/domain/views/attention.view";
import { drawerView, statusOf } from "@/domain/views/drawer.view";
import { figuresView, isEnded } from "@/domain/views/figures.view";
import { type HeadView, headView, offersAlerts } from "@/domain/views/head.view";
import { type ColumnId, foldsView, kanbanView } from "@/domain/views/kanban.view";
import { navView } from "@/domain/views/nav.view";
import { type SolveView, solveView } from "@/domain/views/solve.view";
import { type SteerView, steerView } from "@/domain/views/steer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { ApproveModes } from "@/interface/parts/ApproveModes";
import { AttentionBar } from "@/interface/parts/AttentionBar";
import { CancelDialog } from "@/interface/parts/CancelDialog";
import type { DoneMoves } from "@/interface/parts/DoneList";
import { Folds } from "@/interface/parts/Folds";
import { Kanban } from "@/interface/parts/Kanban";
import { LanguageSwitch } from "@/interface/parts/LanguageSwitch";
import { LoadNotice } from "@/interface/parts/LoadNotice";
import type { MakeMoves } from "@/interface/parts/MakePanel";
import { MergeDialog } from "@/interface/parts/MergeDialog";
import { PageHead } from "@/interface/parts/PageHead";
import { RoundFigures } from "@/interface/parts/RoundFigures";
import { type NavMoves, ScopeNav } from "@/interface/parts/ScopeNav";
import { ScopeNotice } from "@/interface/parts/ScopeNotice";
import { SolveDialog } from "@/interface/parts/SolveDialog";
import { SteerHead } from "@/interface/parts/SteerHead";
import { StopLoop } from "@/interface/parts/StopLoop";
import { type DrawerMoves, ThemeDrawer } from "@/interface/parts/ThemeDrawer";
import { VideoDialog } from "@/interface/parts/VideoDialog";
import { DoneScreen } from "@/interface/screens/DoneScreen";
import { SteerScreen, type SteerScreenMoves } from "@/interface/screens/SteerScreen";

const freeText = (text: string): FreeText => new FreeText(text);

type Moves = {
  readonly nav: NavMoves;
  readonly onUnfold: (column: ColumnId) => void;
  readonly onLoopSend: (loop: string, request: SendRequest) => void;
  readonly drawer: DrawerMoves;
  readonly done: DoneMoves;
  readonly make: MakeMoves;
  readonly onModes: (open: boolean) => void;
  readonly solve: { readonly onClose: () => void; readonly onTrusted: (resumes: boolean) => void };
  readonly steer: SteerScreenMoves & { readonly onCancel: (queued: QueuedRequest | null) => void };
};

/** 新設: 描く間だけ使う、範囲で選ばれたループの組。chosen はループを直に選んだときだけ（流用しない） */
type Frame = Moves & {
  readonly state: ScreenState;
  readonly offset: number;
  readonly loops: readonly LoopBoard[];
  readonly chosen: LoopBoard | null;
};

function Attention({ state, offset, loops, chosen, onLoopSend }: Frame): ReactNode {
  const view = attentionView(loops, state.route.scope, offset);
  if (view === null) {
    return null;
  }
  const { resume } = view;
  return (
    <AttentionBar
      view={view}
      named={chosen === null}
      status={state.answering && resume !== null ? statusOf(state.sending, resume.loop, [resume.request], null) : null}
      onResume={onLoopSend}
    />
  );
}

/** 周の数字と「ループを止める」。ループを直に選んだときだけ出す */
function LoopFoot({ loop, state, onLoopSend, drawer }: Frame & { readonly loop: LoopBoard }): ReactNode {
  const key = haltKey(loop.key);
  return (
    <div className="lb-loop-foot">
      {!isEnded(loop) && <RoundFigures view={figuresView(loop)} />}
      {state.answering && loop.runner.canHalt && (
        <StopLoop
          status={statusOf(state.sending, loop.key, [HALT], null)}
          running={loop.runner.running}
          confirming={state.confirming === key}
          onConfirm={(open) => {
            drawer.onConfirm(open ? key : null);
          }}
          onStop={() => {
            onLoopSend(loop.key, HALT);
          }}
        />
      )}
    </div>
  );
}

/** 周が替わったら、開いた一覧の行を持ち越さない */
const foldsKey = ({ state, loops }: Frame): string =>
  JSON.stringify([formatRoute({ scope: state.route.scope, item: null }), loops.map((l) => [l.key, l.round.number])]);

/** 終わったループに読まれなかった要求が残っていれば、黙って見えなくならないようカンバンも出す */
function Body(frame: Frame): ReactNode {
  const { state, offset, loops, chosen, onUnfold, steer } = frame;
  const { scope } = state.route;
  const ended = chosen !== null && isEnded(chosen);
  return (
    <div className="lb-body">
      {ended && <RoundFigures view={figuresView(chosen)} />}
      {(!ended || chosen.queued.length > 0) && (
        <Kanban
          columns={kanbanView(loops, scope, offset, state.unfolded, {
            table: pullTable(state.pulls, state.detail),
            pulls: state.pulls,
            pullsLoad: state.pullsLoad,
          })}
          onUnfold={onUnfold}
          onCancel={state.answering ? steer.onCancel : null}
        />
      )}
      {chosen !== null && <LoopFoot {...frame} loop={chosen} />}
      <Folds key={foldsKey(frame)} {...foldsView(loops)} ended={ended} />
    </div>
  );
}

type ScreenProps = Moves & {
  readonly state: ScreenState;
  readonly now: number;
  readonly offset: number;
  readonly titleRef: Ref<HTMLHeadingElement>;
  readonly onAskAlerts: () => void;
};

/** あなたの対応待ちの行は進捗だけに出す（左の一覧の「対応 n」はどの画面でも残る） */
function Content({
  kind,
  board,
  now,
  steering,
  ...frame
}: Frame & {
  readonly kind: ReturnType<typeof scopeState>;
  readonly board: Board;
  readonly now: number;
  readonly steering: SteerView | null;
}): ReactNode {
  const { state } = frame;
  if (kind !== "ok") {
    return (
      <>
        {state.route.view === undefined && <Attention {...frame} />}
        <ScopeNotice kind={kind} />
      </>
    );
  }
  if (steering !== null) {
    return <SteerScreen view={steering} answering={state.answering} moves={frame.steer} />;
  }
  return state.route.view === "done" ? (
    <DoneScreen board={board} state={state} now={now} offset={frame.offset} moves={frame.done} makeMoves={frame.make} />
  ) : (
    <>
      <Attention {...frame} />
      <Body {...frame} />
    </>
  );
}

/** 任せた後に送るのは、止まっているループの再開だけ */
function Solve({ board, state, now, offset, solve, onLoopSend }: ScreenProps & { readonly board: Board }): ReactNode {
  const view = solveView(board, state.solving, {
    table: pullTable(state.pulls, state.detail),
    sending: state.sending,
    answering: state.answering,
    scope: state.route.scope,
    now,
    offset,
  });
  const trust = ({ item, restart }: SolveView): void => {
    solve.onTrusted(restart !== null);
    if (restart !== null) {
      onLoopSend(item.loop, restart);
    }
  };
  return <SolveDialog view={view} onClose={solve.onClose} onTrust={trust} />;
}

type HeadProps = ScreenProps & {
  readonly board: Board;
  readonly loops: readonly LoopBoard[];
  readonly head: HeadView;
  readonly steering: SteerView | null;
  readonly stale: string | null;
};

/** 緑は画面に1つ。対応待ちの行が主のボタンを持ちうるので、行が無い進捗だけ緑にする */
function openerOf({ state, loops, offset }: HeadProps): "primary" | "plain" | "none" {
  const { route, answering } = state;
  if (!answering) {
    return "none";
  }
  return route.view === undefined && attentionView(loops, route.scope, offset) === null ? "primary" : "plain";
}

function Head(props: HeadProps): ReactNode {
  const { state, board, loops, head, steering, stale, titleRef, onAskAlerts, done, onModes } = props;
  if (steering !== null) {
    return <SteerHead back={steering.back} stale={stale} titleRef={titleRef} />;
  }
  return (
    <PageHead
      view={head}
      stale={stale}
      alerts={offersAlerts(loops, state.alerts) ? state.alerts : "unsupported"}
      onAsk={onAskAlerts}
      titleRef={titleRef}
      modes={
        state.pulls?.canMerge === true && (
          <ApproveModes
            projects={approveProjects(board, state.changes)}
            open={state.modesOpen}
            onOpen={onModes}
            onChange={done.onChange}
          />
        )
      }
      steer={openerOf(props)}
    />
  );
}

const steeringOf = (
  board: Board,
  { route, detail, steering, steerFrom, talk }: ScreenState,
  offset: number,
  heading: string,
): SteerView | null =>
  route.view === "steer"
    ? steerView(board, { route, detail, steering, from: steerFrom, offset, heading, talk, freeText })
    : null;

/** 左の一覧と頭の行はいつも出し、範囲に出せるループが無いときは本文だけを知らせに替える */
function Loaded({ board, ...props }: ScreenProps & { readonly board: Board }): ReactNode {
  const { headTitleText, UI } = useCopy();
  const { state, now, offset, nav, drawer, done, steer } = props;
  const { route, lastOkAt } = state;
  const { scope } = route;
  const loops = loopsIn(board, scope);
  const chosen = scope.kind === "loop" ? (loops[0] ?? null) : null;
  const frame: Frame = { ...props, loops, chosen };
  const head = headView(board, scope, offset, route.view);
  const steering = steeringOf(board, state, offset, UI.criteria);
  const stale = lastOkAt !== null && isOffline(lastOkAt, now) ? formatClock(lastOkAt, offset) : null;
  return (
    <>
      <div className="lb-shell">
        <ScopeNav
          view={navView(board, scope, state.closed, offset, route.view)}
          open={state.navOpen}
          title={headTitleText(head.title)}
          turns={loops.reduce((sum, loop) => sum + loop.turns, 0)}
          language={state.language}
          moves={nav}
        />
        <main className="lb-main" data-view={route.view ?? "progress"}>
          <Head {...props} board={board} loops={loops} head={head} steering={steering} stale={stale} />
          <Content {...frame} kind={scopeState(board, scope)} board={board} now={now} steering={steering} />
        </main>
        <MergeDialog rows={state.ask} changes={state.changes} onAsk={done.onAsk} onChange={done.onChange} />
        <VideoDialog
          dialog={state.video.dialog}
          made={state.make.data?.made ?? null}
          onVideo={done.onVideo}
          onVideoScreen={done.onVideoScreen}
        />
        <Solve {...props} board={board} />
        <CancelDialog
          queued={state.canceling}
          adds={state.steering.adds}
          onClose={() => {
            steer.onCancel(null);
          }}
          onAct={steer.onAdd}
        />
      </div>
      <div>
        <ThemeDrawer
          view={drawerView(board, route, state.detail, state.sending, offset)}
          opened={route.item === null ? "" : itemKey(route.item)}
          answering={state.answering}
          confirming={state.confirming}
          moves={drawer}
          stale={stale}
        />
      </div>
    </>
  );
}

/** 画面は1つ。データがあれば一覧と本文と引き出し、描けないときは知らせだけ */
export function LoopScreen({ onReload, ...props }: ScreenProps & { readonly onReload: () => void }): ReactNode {
  const { UI } = useCopy();
  const { board, load, sending, pulls, detail } = props.state;
  return (
    <div className="lb-screen">
      {board === null ? (
        <main className="lb-notice">
          <div className="lb-notice-head">
            <h1 className="lb-brand">{UI.brand}</h1>
            <LanguageSwitch language={props.state.language} onChoose={props.nav.onLanguage} />
          </div>
          <LoadNotice kind={load} onReload={onReload} />
        </main>
      ) : (
        <Loaded {...props} board={shownBoard(board, sending.accepted, pulls, detail)} />
      )}
    </div>
  );
}
