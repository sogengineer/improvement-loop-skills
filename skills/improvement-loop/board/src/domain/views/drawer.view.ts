import type {
  Board,
  FreeText,
  Handoff,
  LoopBoard,
  SendResult,
  StepId,
  Theme,
  ThemeDetail,
  Turn,
  Visit,
} from "@/contract/loop-board.types";
import { formatClock } from "@/domain/durations";
import { type Mark, stateMark } from "@/domain/marks";
import type { OpenDetail } from "@/domain/open-detail";
import type { LoadKind } from "@/domain/poll-plan";
import { formatRoute, type Item, ROUND_LANE, type Route, type Scope } from "@/domain/route";
import { type RouteLayout, tallRoute, wideRoute } from "@/domain/route-map";
import { loopsIn } from "@/domain/scope";
import { draftKey, itemKey, type SendingState, type SendRequest, sendKey, turnKey, unrecorded } from "@/domain/sending";
import { turnQueue } from "@/domain/views/attention.view";
import { type HandoffView, handoffView, type StationNote } from "@/domain/views/handoff.view";
import { type LoopTitle, loopTitle } from "@/domain/views/loop-title.view";
import { isSteerable } from "@/domain/views/steer.view";

const DRAWER_ROUTE_WIDTH = 560;

/** 新設: 路線図の駅1つの見せる形（流用しない: 位置は route-map が別に持つ） */
export type Station = {
  readonly id: string;
  readonly name: string;
  readonly lap: number;
  readonly state: "done" | "here" | "ahead";
  readonly mark: Mark | null;
  readonly note: StationNote;
  readonly href: string | null;
  readonly selected: boolean;
  readonly back: Handoff["back"];
};

export type RouteView = {
  readonly stations: readonly Station[];
  readonly wide: RouteLayout;
  readonly tall: RouteLayout;
};

export type FailedResult = Exclude<SendResult, "recorded">;

/** 新設: ボタンの横に出す様子。busy は送っている操作、failed は送れなかった理由（流用しない） */
export type SendStatus = {
  readonly busy: "answer" | "retry" | "abandon" | "halt" | "restart" | null;
  readonly failed: FailedResult | null;
};

const QUIET: SendStatus = { busy: null, failed: null };

type AskBase = {
  readonly lane: string;
  readonly at: number;
  readonly item: Item;
  readonly turnKey: string;
  readonly quit: "theme" | "merge" | "none";
  readonly send: SendStatus;
  readonly quitSend: SendStatus;
};

type QuestionOf = Extract<Turn, { kind: "question" }>["question"];
type EscalationOf = Extract<Turn, { kind: "escalation" }>["escalation"];

export type QuestionAsk = AskBase & {
  readonly kind: "question";
  readonly question: QuestionOf;
  readonly draftKey: string;
  readonly choice: string;
  readonly text: string;
};

export type EscalationAsk = AskBase & {
  readonly kind: "escalation";
  readonly escalation: EscalationOf;
  readonly url: string | null;
  readonly number: number | null;
};

export type Ask = QuestionAsk | EscalationAsk;

export type Panel = Ask | { readonly kind: "sent"; readonly outcome: "waiting" | "closed" | "resumed" | "gone" };

/** 新設: 要求の道と受け渡し。読めるまでは読み込みの様子だけを持つ（流用しない） */
export type ThemeBody =
  | { readonly kind: "waiting"; readonly load: Exclude<LoadKind, "ok"> }
  | {
      readonly kind: "ok";
      readonly route: RouteView;
      readonly handoff: HandoffView | null;
      readonly why: readonly FreeText[];
      readonly criteria: readonly FreeText[] | null;
    };

export type DrawerView = {
  readonly loop: string;
  readonly place: { readonly project: string; readonly loop: LoopTitle };
  readonly href: string;
  readonly title: FreeText | null;
  readonly round: number;
  readonly body: ThemeBody | null;
  readonly elsewhere: string | null;
  readonly merge: {
    readonly mark: Mark;
    readonly number: number | null;
    readonly url: string | null;
  } | null;
  readonly panel: Panel | null;
  readonly unrecorded: "answer" | "instruct" | null;
  readonly next: { readonly href: string; readonly left: number } | null;
  readonly steer: string | null;
};

function hereNote(theme: Theme, visit: Visit, offset: number): StationNote {
  if (theme.state === "abandoned") {
    return { kind: "abandoned" };
  }
  const [tries] = theme.turns.flatMap((t) => (t.kind === "escalation" ? [t.escalation.tries] : []));
  if (tries !== undefined) {
    return { kind: "tries", count: tries };
  }
  return visit.at === null ? { kind: "none" } : { kind: "since", clock: formatClock(visit.at, offset) };
}

function aheadNote(visit: Visit, offset: number): StationNote {
  if (visit.at !== null) {
    return { kind: "from", clock: formatClock(visit.at, offset) };
  }
  return visit.minutes === null ? { kind: "none" } : { kind: "about", minutes: visit.minutes };
}

function noteOf(theme: Theme, visit: Visit, offset: number): StationNote {
  switch (visit.state) {
    case "done":
      return visit.minutes === null ? { kind: "none" } : { kind: "took", minutes: visit.minutes };
    case "here":
      return hereNote(theme, visit, offset);
    case "ahead":
      return aheadNote(visit, offset);
  }
}

/** 道のステップの並び。受け付けとふり返りは、道に出たときだけ両端に足す */
function orderOf(board: LoopBoard, visited: readonly StepId[]): readonly StepId[] {
  return board.steps.map((s) => s.id).filter((id) => (id !== "intake" && id !== "retro") || visited.includes(id));
}

/** 今のステップの駅の番号。今が無ければ最後の受け渡しで、受け渡しが無ければ -1 */
function currentStop({ path, handoffs }: ThemeDetail): number {
  const here = path.findIndex((visit) => visit.state === "here");
  return here >= 0 ? here : handoffs.length - 1;
}

/** 見ている駅。受け渡しの無い番号は、今のステップとして扱う */
function shownStop(detail: ThemeDetail, at: number | undefined): number {
  return at !== undefined && at >= 0 && at < detail.handoffs.length ? at : currentStop(detail);
}

/** 新設: 道を組み立てる間だけ使う値（流用しない） */
type Walk = {
  readonly board: LoopBoard;
  readonly theme: Theme;
  readonly route: Route;
  readonly offset: number;
};

function themeRoute({ board, theme, route, offset }: Walk, detail: ThemeDetail, shown: number): RouteView {
  const mark = stateMark({ state: theme.state, lap: theme.lap, draft: false });
  const names = new Map(board.steps.map((s) => [s.id, s.name]));
  const stations = detail.path.map(
    (visit, i): Station => ({
      id: `station-${String(i)}`,
      name: String(names.get(visit.step)),
      lap: visit.lap,
      state: visit.state,
      mark: visit.state === "here" ? mark : null,
      note: noteOf(theme, visit, offset),
      href: visit.state === "ahead" ? null : formatRoute({ ...route, at: i }),
      selected: i === shown,
      back: detail.handoffs[i - 1]?.back ?? null,
    }),
  );
  const stops = detail.path.map((v) => ({ step: v.step, lap: v.lap, ahead: v.state === "ahead" }));
  const order = orderOf(
    board,
    stops.map((s) => s.step),
  );
  return { stations, wide: wideRoute(stops, order, DRAWER_ROUTE_WIDTH), tall: tallRoute(stops) };
}

function themeBody(walk: Walk, open: OpenDetail | null): ThemeBody {
  const detail = open?.theme.data ?? null;
  if (detail === null) {
    const load = open?.theme.load ?? "loading";
    return { kind: "waiting", load: load === "ok" ? "loading" : load };
  }
  const { board, theme, route } = walk;
  const shown = shownStop(detail, route.at);
  const view = themeRoute(walk, detail, shown);
  const station = view.stations[shown];
  const handoff =
    station === undefined
      ? null
      : handoffView(detail, shown, {
          names: new Map(board.steps.map((s) => [s.id, s.name])),
          note: station.note,
          started: theme.state === "running",
          href: (at) => formatRoute({ ...route, at }),
        });
  return { kind: "ok", route: view, handoff, why: detail.why, criteria: detail.criteria };
}

/** 対応待ちに答える欄は今のステップの物なので、別の駅を見ている間だけ戻る先を持つ */
function elsewhereOf(route: Route, open: OpenDetail | null, asking: boolean): string | null {
  const detail = open?.theme.data ?? null;
  if (!asking || detail === null || shownStop(detail, route.at) === currentStop(detail)) {
    return null;
  }
  return formatRoute({ scope: route.scope, item: route.item });
}

/** 宛先の操作の並びから、ボタンの横の様子を1つにまとめる。前の番の失敗は出さない */
export function statusOf(
  sending: SendingState,
  loop: string,
  requests: readonly SendRequest[],
  at: number | null,
): SendStatus {
  const found = requests.flatMap((request) => {
    const send = sending.sends[sendKey(loop, request)];
    return send === undefined ? [] : [{ request, send }];
  });
  const busy = found.flatMap(({ request, send }) =>
    send.kind === "sending" ? [request.kind === "instruct" ? request.instruction : request.kind] : [],
  );
  const failed = found.flatMap(({ send }) =>
    send.kind === "failed" && (at === null || send.at === at) ? [send.result] : [],
  );
  const [first] = failed;
  return { busy: busy[0] ?? QUIET.busy, failed: first ?? QUIET.failed };
}

const answerOf = ({ lane, at }: Turn): SendRequest => ({
  kind: "answer",
  lane,
  at,
  question: "",
  choice: "",
  text: "",
});
type Asked = Pick<AskBase, "lane" | "at">;

const retryOf = ({ lane, at }: Asked): SendRequest => ({ kind: "instruct", instruction: "retry", lane, at });
export const abandonOf = ({ lane, at }: Asked): SendRequest => ({ kind: "instruct", instruction: "abandon", lane, at });

/** 案が読めない問いと、案に無い値を選んだ問いは送らない */
export function requestOf(ask: Ask): SendRequest | null {
  if (ask.kind === "escalation") {
    return retryOf(ask);
  }
  const { lane, at, question, choice, text } = ask;
  return question.choices.some((c) => c.id === choice)
    ? { kind: "answer", lane, at, question: question.id, choice, text }
    : null;
}

/** 番が替わった後も確認の窓を開いたままにすると、見ていない番をやめさせる */
export const isQuitting = ({ turnKey: key }: Ask, confirming: string | null): boolean => confirming === key;

/** どれか1つを送っている間は、同じ番の全部のボタンを止める */
function askBase(
  board: LoopBoard,
  item: Item,
  turn: Turn,
  sending: SendingState,
  main: SendRequest,
): Omit<AskBase, "quit"> {
  const of = (requests: readonly SendRequest[]): SendStatus => statusOf(sending, board.key, requests, turn.at);
  const { busy } = of([main, abandonOf(turn)]);
  return {
    lane: turn.lane,
    at: turn.at,
    item,
    turnKey: turnKey(board.key, turn.lane, turn.at),
    send: { busy, failed: of([main]).failed },
    quitSend: { busy, failed: of([abandonOf(turn)]).failed },
  };
}

function askPanel(board: LoopBoard, item: Item, turn: Turn, sending: SendingState, theme: Theme | null): Panel {
  if (turn.kind === "escalation") {
    return {
      ...askBase(board, item, turn, sending, retryOf(turn)),
      kind: "escalation",
      quit: turn.escalation.quit,
      escalation: turn.escalation,
      url: theme?.prs[0]?.url ?? null,
      number: theme?.prs[0]?.number ?? null,
    };
  }
  const { question } = turn;
  const key = draftKey(board.key, turn.lane, question.id, turn.at);
  const draft = sending.drafts[key];
  return {
    ...askBase(board, item, turn, sending, answerOf(turn)),
    kind: "question",
    quit: question.quit,
    question,
    draftKey: key,
    choice: draft?.choice ?? question.recommended,
    text: draft?.text ?? "",
  };
}

/** 番が無いときの、送った後の様子。記録が受け付けを持つ間と、このタブで送った後だけ出す */
function sentPanel(item: string, theme: Theme | null, sending: SendingState): Panel | null {
  const gone = Object.values(sending.sends).some(
    (send) => send.kind === "failed" && send.result === "gone" && send.item === item,
  );
  if (gone) {
    return { kind: "sent", outcome: "gone" };
  }
  if (theme?.state === "received") {
    return { kind: "sent", outcome: "waiting" };
  }
  const mine = Object.values(sending.accepted).filter((a) => a.item === item);
  if (mine.length === 0) {
    return null;
  }
  const closed = theme?.state === "abandoned" && mine.some((a) => a.kind === "abandon");
  return { kind: "sent", outcome: closed ? "closed" : "resumed" };
}

function nextOf(board: Board, scope: Scope, item: string): DrawerView["next"] {
  const others = turnQueue(loopsIn(board, scope)).filter((open) => itemKey(open.item) !== item);
  const [first] = others;
  return first === undefined ? null : { href: formatRoute({ scope, item: first.item }), left: others.length };
}

function mergeOf(theme: Theme): DrawerView["merge"] {
  if (theme.state !== "awaiting_merge" && theme.state !== "merged") {
    return null;
  }
  const [pr] = theme.prs;
  return {
    mark: stateMark({ state: theme.state, lap: theme.lap, draft: pr?.state === "draft" }),
    number: pr?.number ?? null,
    url: pr?.url ?? null,
  };
}

const steerOf = (theme: Theme | null, scope: Scope, item: Item): string | null =>
  theme !== null && isSteerable(theme) ? formatRoute({ scope, view: "steer", item }) : null;

/** 引き出しの中身。開く物が無ければ null（進捗でない画面・URL のテーマが無い・周の番が無い・ループが読めない） */
export function drawerView(
  board: Board,
  route: Route,
  detail: OpenDetail | null,
  sending: SendingState,
  offset: number,
): DrawerView | null {
  const item = route.view === undefined ? route.item : null;
  const loop = board.loops.find((l) => l.key === item?.loop);
  if (item === null || loop?.kind !== "read") {
    return null;
  }
  const theme = [...loop.themes, ...loop.past].find((t) => t.lane === item.lane) ?? null;
  const turns = item.lane === ROUND_LANE ? loop.roundTurns : (theme?.turns ?? []);
  const [turn] = turns.toSorted((a, b) => a.at - b.at);
  const id = itemKey(item);
  const panel = turn === undefined ? sentPanel(id, theme, sending) : askPanel(loop, item, turn, sending, theme);
  if (theme === null && panel === null) {
    return null;
  }
  return {
    loop: loop.key,
    place: { project: loop.project.name, loop: loopTitle(loop, offset) },
    href: formatRoute(route),
    title: theme?.title ?? null,
    round: loop.round.number,
    body: theme === null ? null : themeBody({ board: loop, theme, route, offset }, detail),
    elsewhere: theme === null ? null : elsewhereOf(route, detail, turn !== undefined),
    merge: theme === null ? null : mergeOf(theme),
    panel,
    unrecorded: unrecorded(sending, loop.key, id),
    next: nextOf(board, route.scope, id),
    steer: steerOf(theme, route.scope, item),
  };
}
