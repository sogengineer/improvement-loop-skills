import type { FreeText, LoopBoard, Make, MakeJob, PullDetail, Theme } from "@/contract/loop-board.types";
import { attachPlan, type MakeBoard, type MakeNote, voicesOf } from "@/domain/make";
import {
  edited,
  type OrderFault,
  type OrderRow,
  orderFaults,
  orderRows,
  startOf,
  wireOrder,
  withRefused,
} from "@/domain/make-order";
import { numberedCount } from "@/domain/pulls";
import { formatRoute, type Item } from "@/domain/route";
import { selectedPull, type VideoBoard, videoKey } from "@/domain/video";

export type MakeAct = "ask" | "customize" | "reorder" | "reselect" | "continue" | "stop" | "drop" | "attach" | "open";

/** 新設: 作る間の手順の行と経った分。手順が読めないときはどちらも無い（流用しない） */
export type MakeProgress = { readonly row: 0 | 1 | 2 | 3 | null; readonly minutes: number | null };

export type FailureKind =
  | "order_invalid"
  | "requirement_missing"
  | "voice_engine_down"
  | "voice_unavailable"
  | "material_insufficient"
  | "check_failed"
  | "too_large"
  | "internal"
  | "no_result"
  | "mismatch"
  | "quota"
  | "timeout";

/** 新設: 途中で止まった理由（流用しない） */
export type MakeStop = { readonly kind: FailureKind; readonly field: string; readonly message: FreeText };

/** 新設: できた動画と一緒に見せる物（流用しない） */
export type MadeNotes = {
  readonly differences: readonly { readonly asked: FreeText; readonly did: FreeText; readonly why: FreeText }[];
  readonly decided: readonly { readonly field: string; readonly value: FreeText; readonly why: FreeText }[];
  readonly scenes: readonly { readonly at: number; readonly time: string; readonly text: FreeText }[];
  readonly unchecked: readonly FreeText[];
};

export type MakeBody =
  | { readonly kind: "idle" }
  | {
      readonly kind: "other";
      readonly repo: string;
      readonly number: number;
      readonly open: { readonly item: Item; readonly href: string } | null;
    }
  | { readonly kind: "blocked"; readonly why: "closed" | "left" }
  | { readonly kind: "working"; readonly progress: MakeProgress }
  | { readonly kind: "stopped"; readonly stop: MakeStop | null }
  | {
      readonly kind: "made";
      readonly src: string;
      readonly notes: MadeNotes;
      readonly headMoved: boolean;
      readonly attach: "direct" | "confirmStop" | null;
      readonly unfinished: boolean;
      readonly progress: MakeProgress | null;
      readonly stop: MakeStop | null;
    };

/** 新設: 注文の窓に出す値。order は送る形で、無理があるうちは送れない（流用しない） */
export type MakeForm = {
  readonly rows: readonly OrderRow[];
  readonly faults: readonly OrderFault[];
  readonly candidates: readonly string[];
  readonly order: ReturnType<typeof wireOrder>;
};

/** 新設: 中身の解説動画を作る欄（流用しない: VideoView はアプリだけの付ける欄） */
export type MakeView = {
  readonly item: Item;
  readonly number: number;
  readonly repo: string;
  readonly choices: readonly number[];
  readonly id: string;
  readonly busy: boolean;
  readonly acts: readonly MakeAct[];
  readonly body: MakeBody;
  readonly form: MakeForm;
  readonly note: MakeNote | null;
};

/** 新設: 欄を決めるのに要る値（流用しない） */
export type MakeLook = {
  readonly item: Item;
  readonly theme: Theme;
  readonly loops: readonly Pick<LoopBoard, "key" | "themes" | "past">[];
  readonly app: boolean | null;
  readonly pulls: readonly PullDetail[];
  readonly candidates: readonly string[];
  readonly video: VideoBoard;
  readonly make: MakeBoard;
  readonly now: number;
};

const MINUTE = 60_000;
const ROWS = { reading: 0, script: 0, voice: 1, drawing: 2, rendering: 3 } as const;

const progressOf = (job: MakeJob | null, now: number): MakeProgress => {
  const progress = job?.progress ?? null;
  if (progress === null) {
    return { row: null, minutes: null };
  }
  return { row: ROWS[progress.step], minutes: Math.max(0, Math.floor((now - progress.startedAt) / MINUTE)) };
};

const KINDS: readonly FailureKind[] = [
  "order_invalid",
  "requirement_missing",
  "voice_engine_down",
  "voice_unavailable",
  "material_insufficient",
  "check_failed",
  "too_large",
  "internal",
  "no_result",
  "mismatch",
  "quota",
  "timeout",
];

/** 知らない種類は推し量らず、その他の失敗にする */
function stopOf(job: MakeJob | null): MakeStop | null {
  const failure = job?.failure ?? null;
  if (failure === null) {
    return null;
  }
  const kind = KINDS.find((one) => one === failure.kind) ?? "internal";
  return { kind, field: failure.field, message: failure.message };
}

const two = (value: number): string => String(value).padStart(2, "0");
const clockOf = (seconds: number): string => `${String(Math.floor(seconds / 60))}:${two(Math.floor(seconds % 60))}`;

export function madeNotes(job: MakeJob): MadeNotes {
  const notes = job.notes;
  return {
    differences: notes?.differences ?? [],
    decided: notes?.decisions ?? [],
    scenes: (notes?.scenes ?? []).map(({ start_sec: at, caption }) => ({ at, time: clockOf(at), text: caption })),
    unchecked: notes?.unchecked ?? [],
  };
}

const belongs = (job: MakeJob | null, pull: PullDetail): boolean =>
  job !== null && job.repo === pull.repo && job.number === pull.number;

/** 作り直しと続きの操作。続けられない失敗には「続きを作る」を出さない */
function redo(job: MakeJob | null): readonly MakeAct[] {
  const failure = job?.failure ?? null;
  const again: MakeAct = failure?.kind === "voice_unavailable" ? "reselect" : "reorder";
  return failure === null || failure.resumable ? ["continue", again] : [again];
}

/** 新設: 表示の中身と、出す操作の組（流用しない） */
type Shown = { readonly body: MakeBody; readonly acts: readonly MakeAct[] };

function madeShown(data: Make, made: MakeJob, pull: PullDetail, look: MakeLook): Shown {
  const plan = look.app === true ? attachPlan(data.status) : null;
  const running = data.status === "remaking";
  const body: MakeBody = {
    kind: "made",
    src: `make.mp4?id=${encodeURIComponent(made.id)}`,
    notes: madeNotes(made),
    headMoved: made.head !== "" && made.head !== pull.head,
    attach: plan,
    unfinished: data.next !== null,
    progress: running ? progressOf(data.next, look.now) : null,
    stop: data.status === "remakeStopped" ? stopOf(data.next) : null,
  };
  const attach: MakeAct[] = plan === null ? [] : ["attach"];
  return { body, acts: [...attach, ...changing(data), "drop"] };
}

/** できた動画がある間の、作り直しの操作 */
function changing({ status, next }: Make): readonly MakeAct[] {
  if (status === "remaking") {
    return ["reorder", "stop"];
  }
  return status === "remakeStopped" ? [...redo(next), "stop"] : ["reorder"];
}

function ownShown(data: Make, pull: PullDetail, look: MakeLook): Shown {
  if (data.made !== null) {
    return madeShown(data, data.made, pull, look);
  }
  if (data.status === "working") {
    return { body: { kind: "working", progress: progressOf(data.next, look.now) }, acts: ["reorder", "drop"] };
  }
  return { body: { kind: "stopped", stop: stopOf(data.next) }, acts: [...redo(data.next), "drop"] };
}

/** ほかの PR の動画は、PR がどの要求の物かを板から引いて開けるようにする */
function otherShown(job: MakeJob, { loops }: MakeLook): Shown {
  const owner = loops.find((loop) => loop.key === job.loop);
  const theme = [...(owner?.themes ?? []), ...(owner?.past ?? [])].find((one) =>
    one.prs.some((pr) => pr.number === job.number),
  );
  const item = theme === undefined ? null : { loop: job.loop, lane: theme.lane };
  const open = item === null ? null : { item, href: formatRoute({ scope: { kind: "all" }, view: "done", item }) };
  return {
    body: { kind: "other", repo: job.repo, number: job.number, open },
    acts: open === null ? ["drop"] : ["open", "drop"],
  };
}

const takes = (theme: Theme): boolean => theme.state === "awaiting_merge" || theme.state === "merged";

/** 付けられない PR には、理由と消す操作だけを残す。何も作っていなければ欄を出さない */
function shownOf(data: Make, pull: PullDetail, look: MakeLook): Shown | null {
  const job = data.made ?? data.next;
  const open = takes(look.theme) && pull.state !== "closed";
  if (job === null) {
    return open ? { body: { kind: "idle" }, acts: ["ask", "customize"] } : null;
  }
  if (!belongs(job, pull)) {
    return open ? otherShown(job, look) : null;
  }
  if (open) {
    return ownShown(data, pull, look);
  }
  const why = takes(look.theme) ? "closed" : "left";
  return { body: { kind: "blocked", why }, acts: ["drop"] };
}

/** 欄の初めの値は直前の注文から作る。断られた注文は直前の注文にだけ残り、作りかけの注文より新しい */
function formOf(data: Make, pull: PullDetail, look: MakeLook): MakeForm {
  const last = data.last ?? data.next;
  const key = videoKey(look.item, pull.number);
  const start = edited(
    startOf({ repo: pull.repo, number: pull.number, summary: pull.summary, last }),
    look.make.edits[key] ?? {},
  );
  const { refused } = look.make;
  const faults = withRefused(orderFaults(start.value, voicesOf(look.make)), refused?.key === key ? refused.faults : []);
  return { rows: orderRows(start, faults), faults, candidates: look.candidates, order: wireOrder(start.value) };
}

export function makeView(look: MakeLook): MakeView | null {
  const { item, pulls, video, make } = look;
  const data = make.data;
  const numbers = pulls.map((one) => one.number);
  const number = selectedPull(video, item, numbers);
  const pull = pulls.find((one) => one.number === number);
  if (data === null || pull === undefined || look.app === null || numberedCount(look.theme.prs) === 0) {
    return null;
  }
  const shown = shownOf(data, pull, look);
  if (shown === null) {
    return null;
  }
  const key = videoKey(item, pull.number);
  return {
    item,
    number: pull.number,
    repo: pull.repo,
    choices: pulls.length > 1 ? numbers : [],
    id: (data.next ?? data.made)?.id ?? "",
    busy: make.sending,
    ...shown,
    form: formOf(data, pull, look),
    note: make.note !== null && [key, videoKey(item, 0)].includes(make.note.key) ? make.note : null,
  };
}
