import type {
  ApproveMode,
  Handoff,
  HandoffGroup,
  MakeRefusal,
  StepId,
  TalkLost,
  VideoRefusal,
} from "@/contract/loop-board.types";
import type { ChangeFailure } from "@/domain/changes";
import { type Day, type Moment, type Span, tenThousands } from "@/domain/durations";
import type { KnownFault, OrderField, Origin } from "@/domain/make-order";
import type { MarkKind } from "@/domain/marks";
import type { LoadKind } from "@/domain/poll-plan";
import type { ScopeState } from "@/domain/scope";
import type { SteerFailure, SteerLack } from "@/domain/steering";
import type { DoneGroup, DoneRow } from "@/domain/views/done.view";
import type { FailedResult, Station } from "@/domain/views/drawer.view";
import type { ModelTokens } from "@/domain/views/figures.view";
import type { DidView, HandoffView, Source, StationNote, StopName } from "@/domain/views/handoff.view";
import type { Ago, HeadView, Line, PillView, ViewLink } from "@/domain/views/head.view";
import type { ColumnId, Eta, Foot, Place, QueuedCard, WorkCard } from "@/domain/views/kanban.view";
import type { LoopTitle } from "@/domain/views/loop-title.view";
import type { FailureKind } from "@/domain/views/make.view";
import type { MergeAskRow, MergeLeft, MergeNote } from "@/domain/views/merge.view";
import type { NavStatus } from "@/domain/views/nav.view";
import type { PullFacts, PullView } from "@/domain/views/pull.view";
import type { ActWhy, ApproveFact } from "@/domain/views/pull-acts.view";
import { type SolveView, warnsReapprove } from "@/domain/views/solve.view";
import type { SteerTarget } from "@/domain/views/steer.view";
import type { TalkView } from "@/domain/views/talk.view";
import type { VideoStatus } from "@/domain/views/video.view";

export const LANGUAGE_NAMES = { ja: "日本語", en: "English" } as const;

export const UI = {
  brand: "Loop Board",
  language: "表示する言語",
  loading: "読み込んでいます",
  reload: "読み込み直す",
  unreadableTitle: "記録を読めません",
  alertAsk: "通知を受け取る",
  alertOn: "通知オン",
  alertTitle: "Loop Board: あなたの対応待ち",
  nav: "プロジェクトとループ",
  allProjects: "すべてのプロジェクト",
  allLoops: "すべてのループ",
  project: "プロジェクト",
  turns: "あなたの対応待ち",
  openTurn: "開いて答える",
  emptyColumn: "ここには今ありません",
  byHuman: "人の要求",
  byAi: "AI の要求",
  openDone: "マージと完了で開く",
  intake: "受け付け中",
  intakeNote: "要求を集めて、採るテーマを決めています",
  fewFigures: "周の数字は、PR 3件から",
  untouched: "人が触らずに PR",
  median: "PR までの時間",
  tokens: "PR 1本のトークン",
  asks: "あなたへの問い",
  answerTime: "答えるまでの合計",
  restarts: "起こし直し",
  reschedules: "再スケジュール",
  kanban: "テーマのカンバン",
  openPr: "PR を GitHub で開く",
  newTab: "（新しいタブで開く）",
  deferredFold: "見送った要求",
  reconsider: "もう一度考えるとき: ",
  close: "閉じる",
  whatHappened: "何が起きたか",
  choose: "どうするか",
  recommended: "推す案",
  why: "推す理由",
  comment: "ひとこと（任意）",
  quitHead: "やめるとき",
  keep: "やめずに戻る",
  sendAnswer: "選んだ答えを送る",
  retry: "もう一度試す",
  retryHead: "もう一度試すとき",
  sending: "送っています",
  sendingQuit: "やめる指示を送っています",
  backToBoard: "カンバンへ戻る",
  stop: "ループを止める",
  haltTitle: "ループを止めますか",
  haltKeep: "止めずに戻る",
  haltIdle: "再開すると、続きから進みます",
  resume: "ループを再開する",
  route: "たどった道",
  routeHint: "丸を押すと、そのステップが受け取ったものと渡したものが出ます。",
  purpose: "なぜ要るか",
  criteria: "受け入れの条件",
  criteriaLater: "設計が終わると、ここに出ます。",
  received: "受け取ったもの",
  receivedNone: "受け取ったものはありません。",
  did: "したこと",
  sent: "渡したもの",
  sentLater: "終わると、ここに出ます。",
  sentNone: "渡したものはありません。",
  pullMade: "PR ができました。",
  prevStop: "前のステップ",
  nextStop: "次のステップ",
  elsewhere: "あなたの対応待ちは、いまのステップにあります。",
  backToAsk: "対応待ちへ戻る",
  notStarted: "まだ始まっていません。",
  stoppedHalfway: "途中で止まっています。",
  views: "画面の切り替え",
  doneList: "マージと完了の一覧",
  search: "題や PR の番号で探す",
  filter: "一覧の絞り込み",
  filterAll: "すべて",
  clearFilter: "絞り込みを外す",
  noneDone: "終わった要求はまだありません。PR ができると、ここに並びます。",
  noMatch: "合う要求はありません。",
  toList: "一覧へ戻る",
  itemMissing: "この要求は見つかりません。",
  gitHub: "GitHub",
  seeSteps: "進捗で各ステップを見る",
  going: "この要求は、まだ進んでいます。",
  seeProgress: "進捗で見る",
  summary: "概要",
  byRepo: "リポジトリごとの PR",
  byRepoInOrder: "リポジトリごとの PR（この順にマージ）",
  askingGitHub: "GitHub に聞いています。",
  noGitHub: "GitHub に聞けません。",
  pullBody: "PR の本文",
  noBody: "本文はありません。",
  figure: "図は GitHub で見られます",
  video: "動画（GitHub で見る）",
  foldBlank: "詳細",
  approve: "Approve する",
  approveUndraft: "draft を外して Approve する",
  withdraw: "Approve 済み（取り消す）",
  merge: "マージする",
  ready: "draft を外す",
  redraft: "draft に戻す",
  unpick: "選択を外す",
  cancel: "やめる",
  thisRequest: "この要求",
  approveModes: "Approve の設定",
  approveModesNote: "リポジトリごとに決めます。切り替えると、いまのマージ待ちにもすぐ効きます。",
  approveModesFoot:
    "リポジトリの名前は GitHub から取得しています。複数のリポジトリにまたがる要求は、1つでも必須なら Approve が要ります。",
} as const;

export const VIEW_NAMES: Readonly<Record<ViewLink["id"], string>> = { progress: "進捗", done: "マージと完了" };

export const FIGURE_GROUPS = { result: "結果", effort: "手間", breakdown: "内訳" } as const;

export const DONE_GROUPS: Readonly<Record<DoneGroup, string>> = {
  awaiting: "マージ待ち",
  merged: "マージ済み",
  abandoned: "打ち切り",
};

export const QUIT_WORDS = {
  theme: {
    button: "このテーマをやめる",
    note: "テーマを閉じます。元に戻せません。",
    title: "このテーマをやめますか",
    open: "「",
    close: "」を閉じます。元に戻せません。",
  },
  merge: {
    button: "main の取り込みをやめる",
    note: "main の取り込みを閉じます。PR は残ります。元に戻せません。",
    title: "main の取り込みをやめますか",
    open: "「",
    close: "」の main の取り込みを閉じます。PR は残ります。元に戻せません。",
  },
} as const;

export const SENT_OUTCOMES = {
  waiting: "受け付けました。ランナーが読むのを待っています",
  closed: "このテーマを閉じました",
  resumed: "ランナーが読み、続きを始めました",
} as const;

export const UNRECORDED = {
  answer: "送った答えは記録していません。前の問いは、もう終わっていました",
  instruct: "送った指示は記録していません。前の対応待ちは、もう終わっていました",
} as const;

export function sendFailure(result: FailedResult): string {
  switch (result) {
    case "gone":
      return "もう対応待ちは終わっています";
    case "busy":
      return "いま再開しています";
    case "not_started":
      return "ランナーを起こせませんでした。端末でランナーのログを見てください";
    case "failed":
      return "送れませんでした。もう一度押してください";
    case "refused":
      return "送れませんでした。画面を読み込み直してください";
    case "unreachable":
      return "Loop Board につながりません。起こし直して、画面を読み込み直してから送ってください";
  }
}

export const nextText = (left: number): string => `次を開く（残り${countText(left)}）`;

export const haltRunning = (count: number): string =>
  `いま動いている作業 ${String(count)}件は、途中で打ち切られます。再開すると、そのステップを最初からやり直します`;

export const lapText = (lap: number): string => `${String(lap)}回目`;

export function stationNote(note: StationNote): string {
  switch (note.kind) {
    case "took":
      return `${String(note.minutes)}分`;
    case "about":
      return `約${String(note.minutes)}分`;
    case "since":
    case "from":
      return `${note.clock}〜`;
    case "tries":
      return `${String(note.count)}回試した`;
    case "abandoned":
      return "打ち切り";
    case "now":
      return "いま";
    case "none":
      return "";
  }
}

const STATION_STATES = { done: "済み", here: "今", ahead: "これから" } as const;

/** 図の駅の読み上げの名前。見た目の丸と線が伝える、回・状態・戻した理由まで1つの文にする */
export function stationSay(station: Station, why: string | null): string {
  const lap = station.lap > 1 ? `${lapText(station.lap)} ` : "";
  const say = `${station.name} ${lap}${STATION_STATES[station.state]} ${stationNote(station.note)}`.trim();
  return why === null ? say : `${say}、戻した理由: ${why}`;
}

export const aheadText = STATION_STATES.ahead;

export const returnText = (lap: number): string => `${String(lap)}回目へ戻す`;

/** 通過判定の記録が無いまま戻るのは、実装が要件の誤りを見つけて設計へ戻したときだけ */
export function backText(back: Handoff["back"]): string {
  switch (back?.kind) {
    case undefined:
      return "要件の誤り";
    case "findings":
      return `重大な指摘 ${countText(back?.count ?? 0)}`;
    case "criteria":
      return `条件が${String(back?.count ?? 0)}件 足りない`;
    case "check":
      return "検査に落ちた";
    case "ci":
      return "CI に落ちた";
    case "precheck":
      return "PR の前の検査に落ちた";
    case "conflict":
      return "main とコンフリクト";
    case "publish":
      return "公開できなかった";
    case "steering":
      return `追加の指定 ${String(back?.count ?? 0)}件`;
  }
}

const LOAD_MESSAGES: Readonly<Record<Exclude<LoadKind, "loading" | "ok">, string>> = {
  newerSchema: "記録の形が、この画面より新しい見込みです。Loop Board を組み立て直してから、読み込み直してください。",
  badShape: "届いた記録の形が、この画面と合いません。Loop Board を組み立て直してから、読み込み直してください。",
  failed: "Loop Board の配る側に届きません。端末で動いているかを確かめてください。",
};

export const loadMessage = (kind: Exclude<LoadKind, "loading" | "ok">): string => LOAD_MESSAGES[kind];

export const SCOPE_NOTES: Readonly<Record<Exclude<ScopeState, "ok">, string>> = {
  empty: "ループがまだありません。始めると、ここに並びます。",
  missing: "ここには何もありません。左の一覧から選び直してください。",
  unreadable: "このループの記録を読めません。端末で Loop Board の出力を確かめてください。",
};

const dayText = ({ month, day }: Day): string => `${String(month)}/${String(day)}`;

export function loopTitleText(title: LoopTitle): string {
  switch (title.kind) {
    case "named":
      return title.name;
    case "started":
      return `${dayText(title.day)} ${title.clock} に始めたループ`;
    case "notStarted":
      return "まだ始まっていないループ";
    case "untitled":
      return "名前の無いループ";
  }
}

export const roundLabel = (round: number): string => `第${String(round)}周`;

export const staleLabel = (clock: string): string => `更新が止まっています・${clock} の時点`;

export const prName = (number: number | null): string => (number === null ? "PR" : `#${String(number)}`);

export const alertBodyOf = (loop: LoopTitle, count: number): string =>
  `${loopTitleText(loop)}: あなたの対応待ちが${String(count)}件増えました`;

const SPAN_UNITS = {
  minutes: { head: "", plain: "分", ago: "分前", missing: "分ありません" },
  hours: { head: "約", plain: "時間", ago: "時間前", missing: "時間ありません" },
} as const;

/** 単位に続く言葉まで1つの字にする（画面の言葉の試験は、続いた日本語をこの表から探す） */
const spanText = (span: Span, tail: "plain" | "ago" | "missing" = "plain"): string => {
  const unit = SPAN_UNITS[span.unit];
  return `${unit.head}${String(span.count)}${unit[tail]}`;
};

export const LIST_JOIN = "・";

export const countText = (count: number): string => `${String(count)}件`;

export const timesText = (count: number): string => `${String(count)}回`;

export const attentionText = (count: number): string => `${UI.turns} ${countText(count)}`;

export const turnsBadge = (count: number): string => `対応 ${String(count)}`;

export const pastText = (count: number): string => `前のループ ${String(count)}`;

export const foldLabel = (name: string, open: boolean): string => (open ? `${name} を閉じる` : `${name} を開く`);

export const navToggleLabel = (title: string, turns: number): string =>
  [title, ...(turns === 0 ? [] : [turnsBadge(turns)]), UI.nav].join("・");

export function crumbText(crumb: HeadView["crumb"]): string {
  switch (crumb.kind) {
    case "loops":
      return UI.allLoops;
    case "project":
      return UI.project;
    case "name":
      return crumb.name;
  }
}

export function headTitleText(title: HeadView["title"]): string {
  switch (title.kind) {
    case "all":
      return UI.allProjects;
    case "name":
      return title.name;
    case "loop":
      return loopTitleText(title.title);
  }
}

/** 周の番号は出さない。前の周から残る要求にも、今の周の番号が付いてしまうため */
export const drawerCrumb = (place: { readonly project: string; readonly loop: LoopTitle }): string =>
  [place.project, loopTitleText(place.loop)].join("・");

const NAV_STATUSES: Readonly<Record<Exclude<NavStatus["kind"], "running" | "limited">, string>> = {
  intake: "受け付け中",
  idle: "作業なし",
  finished: "終わり",
  halted: "止めてある",
  stopping: "止めています",
  stalled: "予期せぬ停止",
  down: "合図なし",
  unreadable: "記録を読めません",
};

function navStatusText(status: NavStatus): string {
  switch (status.kind) {
    case "running":
      return `${countText(status.count)} 実行中`;
    case "limited":
      return status.clock === null ? "使用量の上限" : `${status.clock} に再開`;
    default:
      return NAV_STATUSES[status.kind];
  }
}

/** 左の一覧の3行目。周があれば頭に付ける */
export const navLineText = (round: number | null, status: NavStatus): string =>
  [...(round === null ? [] : [roundLabel(round)]), navStatusText(status)].join("・");

const LINES: Readonly<Record<"halted" | "stopping" | "intake" | "noQuestions", string>> = {
  halted: "ループを止めてあります",
  stopping: "止めています。ランナーの返事を待っています",
  intake: UI.intakeNote,
  noQuestions: "答える問いは0件",
};

function lineText(line: Line): string {
  switch (line.kind) {
    case "limited":
      return line.clock === null ? "使用量の上限。自動で続きます" : `使用量の上限。${line.clock} に自動で続きます`;
    case "down":
      return line.span === null ? "ランナーの合図がありません" : `ランナーの合図が${spanText(line.span, "missing")}`;
    case "stalled":
      return line.why ?? "予期せぬ停止で止まっています";
    case "ended":
      return line.deferred === 0 ? NAV_STATUSES.finished : "次は、見送った要求を見返せます";
    case "nextPr":
      return `次の PR は ${line.clock}ごろ`;
    case "halted":
    case "stopping":
    case "intake":
    case "noQuestions":
      return LINES[line.kind];
  }
}

/** 題の下の1文。周があれば頭に付ける */
export function roundLineText(round: number | null, line: Line | null): string | null {
  const parts = [...(round === null ? [] : [roundLabel(round)]), ...(line === null ? [] : [lineText(line)])];
  const join = line?.kind === "ended" && line.deferred > 0 ? "。" : "・";
  return parts.length === 0 ? null : parts.join(join);
}

const signalText = (ago: Ago | null): string => {
  if (ago === null) {
    return "";
  }
  return ago.kind === "now" ? "・合図 いま" : `・合図 ${spanText(ago.span, "ago")}`;
};

function downText(ago: Ago | null): string {
  return ago?.kind === "ago" ? `合図なし・${spanText(ago.span, "ago")}` : "合図なし";
}

export function pillText({ kind, running, ago }: PillView): string {
  switch (kind) {
    case "stopping":
      return "止めています";
    case "down":
      return downText(ago);
    case "limited":
      return `休み${signalText(ago)}`;
    case "halted":
      return `止めてある${signalText(ago)}`;
    case "stalled":
      return `予期せぬ停止${signalText(ago)}`;
    case "quiet":
      return `作業なし${signalText(ago)}`;
    case "running":
      return `${countText(running)} 実行中${signalText(ago)}`;
    case "intake":
      return `受け付け中${signalText(ago)}`;
  }
}

const STATES: Readonly<Record<Exclude<MarkKind, "rescheduled" | "redoing">, string>> = {
  asking: "答えを選ぶ",
  escalated: "指示を選ぶ",
  received: "受け付けた",
  ready: "マージ待ち",
  draft: "draft",
  merged: "マージ済み",
  abandoned: "打ち切り",
  paused: "止まっている",
  waiting: "待機中",
  running: "実行中",
  notStarted: "空き待ち",
  checking: "検査中",
  reviewing: "レビュー中",
  accepting: "受け入れの確かめ中",
  publishing: "PR の公開中",
};

export const stateText = (kind: Exclude<MarkKind, "rescheduled" | "redoing">): string => STATES[kind];

const plainState = (kind: MarkKind): string => {
  if (kind === "rescheduled") {
    return STATES.waiting;
  }
  return kind === "redoing" ? STATES.running : STATES[kind];
};

export const cardStateText = ({ mark, wake }: WorkCard): string =>
  mark.kind === "rescheduled" && wake !== null ? `${wake} から` : plainState(mark.kind);

function etaText(eta: Eta): string {
  switch (eta.kind) {
    case "at":
      return `PR ${eta.clock}ごろ`;
    case "in":
      return `PR まで${spanText(eta.span)}`;
  }
}

export function footText(foot: Foot): string {
  switch (foot.kind) {
    case "answer":
      return "答えると続きます";
    case "next":
      return "次に始まります";
    case "redo":
      return `やり直し ${String(foot.lap)}回目`;
    case "slice":
      return `スライス ${String(foot.total)}本中${String(foot.at)}本目`;
    case "eta":
      return etaText(foot.eta);
    case "since":
      return `${foot.clock} から`;
    case "steers":
      return `追加の指定 あと ${String(foot.count)}件`;
  }
}

export const FOOT_JOIN = "・";

export const placeParts = ({ repo, loop }: Place): readonly string[] => [
  ...(repo === null ? [] : [repo]),
  ...(loop === null ? [] : [loopTitleText(loop)]),
];

/** 誰の要求かは場所の前に続ける。場所が無ければ、その字だけ */
export const requestPlaceParts = (human: boolean, place: Place): readonly string[] => [
  human ? UI.byHuman : UI.byAi,
  ...placeParts(place),
];

export const COLUMN_NAMES: Readonly<Record<ColumnId, string>> = {
  intake: "受け付け",
  design: "設計",
  implement: "実装",
  checkAndReview: "検査とレビュー",
  merge: "マージ待ち",
};

export const PULL_STATES: Readonly<Record<PullView["state"], string>> = {
  conflict: "コンフリクト",
  failed: "検査に落ちた",
  merging: "main を取り込み中",
  checking: "検査中",
  draft: "draft",
  unheard: "確認できません",
  asking: "GitHub に確認中",
  waiting: "マージ待ち",
  unapproved: "Approve 待ち",
  ready: "マージできます",
  merged: "マージ済み",
  abandoned: "打ち切り",
  going: "進行中",
};

export const readyText = (count: number): string => `${PULL_STATES.ready} ${String(count)}`;

export const afterText = (after: readonly number[]): string => `先に ${after.map(prName).join("・")}`;

export const moreText = (count: number): string => `ほか${countText(count)}`;

export const fullPrName = (number: number | null): string => (number === null ? "PR を開く" : `PR ${prName(number)}`);

export const untouchedText = (percent: number, untouched: number, adopted: number): string =>
  `${String(percent)}%（${String(untouched)}/${countText(adopted)}）`;

export const percentText = (percent: number): string => `${String(percent)}%`;

export const pipsLabel = (untouched: number, adopted: number): string =>
  `${String(adopted)}件中${countText(untouched)}`;

export const durationText = (span: Span): string => spanText(span);

export const tokenText = ({ tokens }: ModelTokens): string => `${String(tenThousands(tokens))}万`;

export const tokensLine = (tokens: readonly ModelTokens[]): string =>
  tokens.map((t) => `${t.model} ${tokenText(t)}`).join("・");

export const stopText = ({ name, lap }: StopName): string => (lap === null ? name : `${name} ${lapText(lap)}`);

/** 利用者から来た物は組の見出しで分かるので、相手を出さない */
export function fromText(from: Source): string | null {
  switch (from.kind) {
    case "step":
      return `${stopText(from.stop)} から`;
    case "intake":
      return "受け付け から";
    case "you":
      return null;
  }
}

export function toText(to: Source): string {
  switch (to.kind) {
    case "step":
      return `${stopText(to.stop)} へ`;
    case "intake":
      return "受け付け へ";
    case "you":
      return "あなた へ";
  }
}

type GroupKind = HandoffGroup["kind"];

/** 日と時刻の間で折り返すと読み違えるので、切れない空白でつなぐ */
export function momentText(at: Moment): string {
  switch (at.kind) {
    case "today":
      return `今日\u00a0${at.clock}`;
    case "yesterday":
      return `昨日\u00a0${at.clock}`;
    case "date":
      return `${dayText(at.day)}\u00a0${at.clock}`;
    case "older":
      return `${String(at.day.year)}/${dayText(at.day)}\u00a0${at.clock}`;
  }
}

export const repoPrText = ({ repo, number }: DoneRow["prs"][number]): string =>
  [...(repo === null ? [] : [repo]), prName(number)].join("\u00a0");

const prsText = (prs: DoneRow["prs"]): string => prs.map(repoPrText).join("＋");

/** 番号の無い要求は、番号の代わりの字で呼ぶ */
export const requestName = (prs: DoneRow["prs"]): string => (prs.length === 0 ? UI.thisRequest : prsText(prs));

/** 完了の一覧の行の小さい字。無い物は飛ばす */
export const doneNoteText = ({ prs, loop, at }: Pick<DoneRow, "prs" | "loop" | "at">): string =>
  [
    ...(prs.length === 0 ? [] : [prsText(prs)]),
    ...(loop === null ? [] : [loopTitleText(loop)]),
    ...(at === null ? [] : [momentText(at)]),
  ].join("・");

export const unknownReposText = (names: readonly string[]): string =>
  `GitHub に聞けないリポジトリがあります（${names.join("・")}）。記録にある様子を出しています。`;

/** 中身の題の上に出す PR の名。またがるときは本数だけにし、番号は下のボタンと並びで出す */
export function pullsName(numbers: readonly number[]): string | null {
  const [first] = numbers;
  if (first === undefined) {
    return null;
  }
  return numbers.length === 1 ? fullPrName(first) : `PR ${String(numbers.length)}本`;
}

export const pullPlaceText = ({ project, loop }: PullView["place"]): string =>
  [project, loopTitleText(loop)].join("・");

export const gitHubText = (repo: string | null, number: number, only: boolean): string =>
  only ? UI.gitHub : `${UI.gitHub} ${repoPrText({ repo, number })}`;

export const FACT_NAMES = {
  request: "要求",
  checks: "検査",
  changes: "変更",
  approve: "Approve",
  opened: "PR の時刻",
  merged: "マージした時刻",
  abandoned: "打ち切った時刻",
  why: "打ち切りの理由",
} as const;

export function pullChecksText(checks: PullFacts["checks"]): string {
  switch (checks.kind) {
    case "passed":
      return "すべて合格";
    case "running":
      return "検査中";
    case "none":
      return "検査はありません";
    case "unknown":
      return "GitHub に聞けません";
    case "failed":
      return checks.names.length === 0 ? "落ちた検査があります" : "落ちた検査: ";
  }
}

export function pullChangesText({ repos, files, additions, deletions }: PullFacts): string {
  const count = `${String(files)}ファイル`;
  const lines = `＋\u2060${String(additions)} −\u2060${String(deletions)}`;
  return [repos > 1 ? `${String(repos)}つのリポジトリで${count}` : count, lines].join("・");
}

const GROUP_NAMES: Readonly<Record<Exclude<GroupKind, "pull_body">, string>> = {
  request: "要求",
  answer: "あなたの答え",
  instruction: "あなたの指示",
  fix: "直すこと",
  criteria: "受け入れの条件",
  slices: "スライス",
  notes: "メモ",
  changes: "変更",
  checks: "検査",
  left: "残した指摘",
  premises: "設計の前提",
  question: "あなたへの問い",
  fixed: "直した指摘",
  rebutted: "退けた指摘",
  failures: "落ちた検査",
  severe: "重大な指摘（高）",
  findings: "重大な指摘（中）",
  minor: "軽い指摘",
  clean: "指摘なし",
  met: "満たした条件",
  unmet: "足りない条件",
  pull: "PR",
  refused: "公開できなかった理由",
  steering: "あなたの追加の指定",
};

export const groupName = (kind: GroupKind): string => (kind === "pull_body" ? "PR の本文" : GROUP_NAMES[kind]);

/** 受け取る変更は始めからの合計で、前の駅が渡した変更の数とは違う */
export const receivedName = (kind: GroupKind): string => (kind === "changes" ? "ここまでの変更" : groupName(kind));

export const changesText = (count: number): string =>
  count === 0 ? "変えたファイルはありません" : `${String(count)}ファイル`;

export const checksText = (count: number): string => `${String(count)}個に合格`;

export const unfoldText = (count: number): string => `ほか${countText(count)}を見る`;

export const moreLines = (count: number): string => `ほか${String(count)}行`;

export const END_NAMES: Readonly<Record<NonNullable<Handoff["end"]>, string>> = {
  pass: "通す",
  back: "戻す",
  ask: "あなたに聞く",
  abandon: "打ち切り",
};

const AGENTS: Partial<Record<StepId, string>> = {
  design: "設計のエージェント",
  implement: "実装のエージェント",
  accept: "受け入れのエージェント",
};

const WHO_NAMES = { independent: "独立レビュー", machine: "機械の検査", engine: "エンジン" } as const;

export function whoText({ who, note, did }: Pick<HandoffView, "who" | "note" | "did">): string {
  const name = who.kind === "agent" ? (AGENTS[did.step] ?? "エージェント") : WHO_NAMES[who.kind];
  return [name, ...who.models, stationNote(note)].filter((part) => part !== "").join("・");
}

const DID_RUNNING: Readonly<Record<StepId, string>> = {
  intake: "進めています。",
  design: "前提を確かめ、設計を書いています。",
  implement: "実装しています。",
  check: "検査を回しています。",
  review: "変更を読んでいます。",
  accept: "動かして確かめています。",
  publish: "PR を作っています。",
  retro: "進めています。",
};

const DID_DONE: Readonly<Record<StepId, { readonly none: string; readonly some: (count: number) => string }>> = {
  intake: { none: "終わりました。", some: () => "終わりました。" },
  design: {
    none: "受け入れの条件とスライスに分けました。",
    some: (n) => `要求の前提を${String(n)}件確かめ、受け入れの条件とスライスに分けました。`,
  },
  implement: { none: "コードは変えていません。", some: (n) => `コミットを${String(n)}件足しました。` },
  check: { none: "検査を回しました。", some: (n) => `検査を${String(n)}個回しました。` },
  review: {
    none: "実装とは別のエージェントが、変更を読みました。",
    some: () => "実装とは別のエージェントが、変更を読みました。",
  },
  accept: {
    none: "受け入れの条件を、動かして確かめました。",
    some: (n) => `受け入れの条件を${String(n)}件、動かして確かめました。`,
  },
  publish: { none: "PR を作りました。", some: () => "PR を作りました。" },
  retro: { none: "終わりました。", some: () => "終わりました。" },
};

function doneText({ step, end, count }: DidView): string {
  if (end === "ask") {
    return "途中で、あなたに聞くことが出ました。";
  }
  if (end === "abandon") {
    return "前提が外れたので、ここで打ち切りました。";
  }
  if (step === "publish" && end !== "pass") {
    return "PR を出す前に止めました。";
  }
  const words = DID_DONE[step];
  return count === null || count === 0 ? words.none : words.some(count);
}

export function didText(did: DidView): string {
  switch (did.phase) {
    case "idle":
      return UI.notStarted;
    case "stopped":
      return UI.stoppedHalfway;
    case "running":
      return DID_RUNNING[did.step];
    case "done":
      return doneText(did);
  }
}

const AGAIN_WHYS: ReadonlyMap<string, string> = new Map([
  ["usage_limit", "使用量の上限で"],
  ["provider_unreachable", "AI につながらず"],
  ["permission_denied", "操作が許可されず"],
  ["reply_refused", "返答の形が合わず"],
]);

/** 知らない理由は同じ文になるので、文ごとに回数を足して1つにする */
export function againTexts(again: DidView["again"]): readonly string[] {
  const counts = new Map<string, number>();
  for (const { why, count } of again) {
    const words = AGAIN_WHYS.get(why) ?? "返答を受け取れず";
    counts.set(words, (counts.get(words) ?? 0) + count);
  }
  return [...counts].map(([words, count]) => `${words}、${String(count)}回やり直しました。`);
}

export const ACT_WHYS: Readonly<Record<ActWhy | "appOnly", string>> = {
  conflict: "main とコンフリクトしているので、マージできません。",
  failed: "検査に落ちているので、マージできません。",
  merging: "ループが main を取り込んでいます。終わるとマージできます。",
  checking: "検査が終わると、マージできます。",
  draft: "draft を外すと、マージできます。",
  draftUnapproved: "マージするには、draft を外して Approve します。",
  waiting: "マージできるかを、GitHub が確かめています。",
  unheard: "GitHub に聞けないので、マージできません。",
  unseen: "PR の最新の中身を読めないので、ここでは Approve もマージもできません。",
  unread: "検査の結果を GitHub から読めないので、マージできません。GitHub で確かめてください。",
  closed: "マージ済みか、閉じている PR があります。GitHub で確かめてください。",
  queue: "マージキューを使うブランチなので、ここからはマージできません。GitHub でマージしてください。",
  unapproved: "マージするには、中身を見て Approve します。",
  changed: "Approve した後に中身が変わりました。もう一度見て Approve すると、マージできます。",
  inBatch: "マージしています。",
  otherBatch: "ほかの PR をマージしています。終わるとマージできます。",
  appOnly: "Approve とマージは、Mac アプリの Loop Board でできます。",
};

export function changeFailureText(result: ChangeFailure): string {
  switch (result) {
    case "refused":
      return "送れませんでした。画面を読み込み直してください";
    case "closed":
      return "この PR は、もうマージ済みか閉じています";
    case "moved":
      return "開いた後に中身が変わりました。もう一度見てください";
    case "busy":
      return "マージが動いています。終わってから押してください";
    case "failed":
      return "できませんでした。もう一度押してください";
    case "unreachable":
      return sendFailure(result);
  }
}

export function approveFactText({ state, needed, at }: ApproveFact): string {
  switch (state) {
    case "approved":
      return at === null ? "済み" : momentText(at);
    case "changed":
      return "中身が変わったので、外れました";
    case "none":
      return needed ? "まだ（必須）" : "まだ（必須ではありません）";
  }
}

export const mergeActText = (pulls: number): string => (pulls > 1 ? `${String(pulls)}本を順にマージする` : UI.merge);

export const pickText = (prs: DoneRow["prs"]): string =>
  prs.length === 0 ? "この要求を選ぶ" : `${prsText(prs)} を選ぶ`;

export const everyText = (count: number): string => `マージできる${String(count)}本を選ぶ`;

export const pickedText = (count: number): string => `${String(count)}本を選択中`;

export const mergePickedText = (count: number): string => `選んだ${String(count)}本をマージする`;

export function mergeAskTitle(rows: readonly MergeAskRow[]): string {
  const [first] = rows;
  return rows.length === 1 && first !== undefined
    ? `PR ${requestName(first.prs)} をマージしますか`
    : `${String(rows.length)}本をまとめてマージしますか`;
}

export function mergeAskBody(rows: readonly MergeAskRow[]): string {
  const main = rows.every((row) => row.intoMain);
  const one = main ? "main に入れます。" : "それぞれの取り込み先に入れます。";
  const many = main
    ? "上から順に main に入れます。1本ごとに確かめ、コンフリクトのある PR は飛ばして残します。"
    : "上から順にそれぞれの取り込み先に入れます。1本ごとに確かめ、コンフリクトのある PR は飛ばして残します。";
  return `${rows.length === 1 ? one : many}マージした分は、画面からは元に戻せません。`;
}

export const mergeAskAct = (count: number): string => (count === 1 ? UI.merge : `${String(count)}本をマージする`);

const askPrs = (prs: MergeAskRow["prs"]): string =>
  prs.length > 1
    ? `${prs.map(repoPrText).join(" → ")}（この順。先に全部を確かめ、1本でも通らなければどれもマージしません。始めた後に止まったときは、済んだ分は残ります）`
    : requestName(prs);

export const mergeAskNote = ({ prs, unapproved, unchecked }: MergeAskRow): string =>
  [askPrs(prs), ...(unapproved ? ["Approve なし"] : []), ...(unchecked ? ["検査なし"] : [])].join("・");

export function mergeNoteText(note: MergeNote): string {
  switch (note.kind) {
    case "confirming":
      return `本人確認を待っています。済むと、${String(note.total)}本を順にマージします。`;
    case "merging":
      return `${String(note.total)}本中${String(note.at)}本目をマージしています。`;
    case "canceled":
      return "本人確認が済まなかったので、1本もマージしていません。";
    case "done":
      if (note.merged > 0) {
        return `${String(note.merged)}本をマージしました。`;
      }
      return note.left.some((left) => left.result === "unsure")
        ? "マージできたと確かめられた PR はありません。"
        : "1本もマージしていません。";
  }
}

/** 要求の名と様子の間。番号の無い名は「この要求」なので詰める */
export const leftGap = (numbered: boolean): string => (numbered ? " " : "");

export const MERGE_LEFTS: Readonly<Record<MergeLeft["result"], string>> = {
  conflict: "はコンフリクトがあったので、マージしていません。",
  moved: "は開いた後に中身が変わったので、マージしていません。",
  closed: "はマージ済みか閉じていたので、何もしていません。",
  queue: "はマージキューを使うブランチなので、マージしていません。GitHub でマージしてください。",
  draft: "は draft なので、マージしていません。",
  busy: "はループが main を取り込んでいたので、マージしていません。",
  unknown: "はマージできるかを GitHub が確かめ終わらなかったので、マージしていません。",
  checks: "は検査が終わっていないか落ちているので、マージしていません。",
  unapproved: "は Approve が無いので、マージしていません。",
  refused: "はマージ待ちでなくなっていたので、マージしていません。",
  failed: "は GitHub がマージを受け付けませんでした。",
  unsure: "はマージできたかを確かめられません。GitHub で見てください。",
  unsent: "は GitHub につながらないか、前の PR の結果が分からないので、マージしていません。",
  partial: "は一部の PR だけをマージしました。残りを GitHub で見てください。",
  elsewhere: "は見ていたのと違うブランチに入りました。戻すときは、GitHub の「Revert」で戻す PR を作れます。",
};

export const APPROVE_MODE_NAMES: Readonly<Record<ApproveMode, string>> = { required: "必須", optional: "必須にしない" };

export const APPROVE_MODE_NOTES: Readonly<Record<ApproveMode, string>> = {
  required: "Approve するまでマージできません",
  optional: "Approve しなくてもマージできます",
};

export const SOLVE = {
  open: "コンフリクトを解消する",
  soonNote: "まもなくループが解消に取りかかります。",
  trust: "ループに解消を任せる",
  fixOnGitHub: "GitHub で自分で直す",
  attend: "対応する",
  what: "同じ所が2つの変更で書き換わっています。マージはまだしていません。",
  handed: "ループに任せました。終わると検査を通し、PR を更新します。",
  reapprove: "中身が変わるので、終わったらもう一度 Approve が要ります。",
  mine: "この PR",
  noTitle: "—",
  reading: "ぶつかった所を調べています",
  unread: "どこがぶつかったかは、GitHub で見られます。",
} as const;

export const theirSideText = (base: string): string => `先に ${base} に入った変更`;

export const restFilesText = (count: number): string => `ほか ${String(count)}ファイル`;

export const restDocumentsText = (count: number): string => `文書 ${countText(count)}`;

export function solveTitle(view: SolveView): string {
  if (view.plan === "cleared") {
    return "コンフリクトはなくなりました";
  }
  return view.handed || view.plan === "working" ? "ループが解消します" : "コンフリクトを解消してください";
}

const AFTER_CLEARED: Readonly<Record<NonNullable<SolveView["after"]>, string>> = {
  ready: "そのままマージに進めます。",
  unapproved: "中身が変わったので、もう一度見て Approve すると、マージできます。",
};

const soonText = ({ late, base }: SolveView): string =>
  late === null
    ? `ループは5分おきに ${base} を見に行き、一緒に解消します。`
    : `${base} が進んでから${String(late)}分たっても、まだ始まっていません。ほかの作業の空きを待っているか、${base} を取れていません。`;

const orHanded = (view: SolveView, text: string): string => (view.handed ? SOLVE.handed : text);

const limitedText = ({ until }: SolveView): string =>
  until === null
    ? "使用量の上限で待っています。空くと自動で続き、そのときに解消します。"
    : `使用量の上限で待っています。${momentText(until)} に自動で続き、そのときに解消します。`;

const SOLVE_NOTES: Readonly<Record<SolveView["plan"], (view: SolveView) => string | null>> = {
  cleared: ({ after }) => (after === null ? null : AFTER_CLEARED[after]),
  soon: (view) => orHanded(view, soonText(view)),
  resume: (view) =>
    view.main === "github"
      ? "ループが止まっています。再開するまで、解消は始まりません。"
      : orHanded(
          view,
          "ループが止まっています。任せると、ループを再開してから解消します。ほかの要求も続きから進みます。",
        ),
  working: (view) => orHanded(view, "いま解消しています。終わると検査を通し、PR を更新します。"),
  limited: limitedText,
  stopping: () => "ループを止めている途中です。止まってから、もう一度開いてください。",
  turn: () => "解消の途中で、あなたの対応を待っています。",
  finished: () => "このループは終わっているので、任せられません。",
  unreadable: () => "ループの記録を読めないので、任せられません。",
};

/** 題の下の文。無くなった後のほかは、何が起きているかから始める */
export function solveLines(view: SolveView): readonly string[] {
  const note = SOLVE_NOTES[view.plan](view);
  return [
    ...(view.plan === "cleared" ? [] : [SOLVE.what]),
    ...(note === null ? [] : [note]),
    ...(warnsReapprove(view) ? [SOLVE.reapprove] : []),
  ];
}

export const STEER = {
  open: "追加で指定する",
  openTheme: "この要求に追加で指定する",
  back: "戻る",
  target: "宛先",
  targetMark: "宛先: ",
  choose: "宛先を選ぶ",
  toRound: "宛先を次の周に替える",
  round: "次の周",
  roundRequest: "次の周の要求",
  roundOption: "次の周の要求にする",
  roundOptionNote: "新しい要求として、次の周の始めに読みます。",
  noTargets: "追加できる宛先がありません。進行中の要求も、次の周もありません。",
  now: "この要求のいま",
  added: "これまでの追加の指定",
  none: "まだありません。",
  taken: "取り込みました",
  notTaken: "まだ取り込んでいません",
  queued: "次の周へ回す要求",
  draft: "追加の指定の下書き",
  title: "題",
  change: "欲しい変化",
  criteria: "受け入れの条件（1行に1つ・任意）",
  when: "いつ届くか",
  browseOnly: "この画面からは追加できません。Loop Board を開き直してください。",
  queuedChip: "次の周へ回す",
  unread: "次の周が無いので、読まれません。",
  cancel: "取り消す",
  cancelTitle: "この要求を取り消しますか",
  cancelOpen: "「",
  cancelClose: "」を、次の周へ回す要求から外します。書いた中身も画面から消えます。",
  cancelKeep: "取り消さずに戻る",
} as const;

/** 新設: 宛先の種類で替わる字。theme は進行中の要求、round は次の周（流用しない） */
type SteerWords = { readonly when: string; readonly act: string; readonly done: string; readonly empty: string };

export const STEER_WORDS: Readonly<Record<"theme" | "round", SteerWords>> = {
  theme: {
    when: "今のステップが終わると、次のエージェントに渡します。動いている作業は止めません。追加した後は取り消せません。",
    act: "この要求に追加する",
    done: "追加しました。取り込むと、受け入れの条件に加わります。",
    empty: "欲しい変化を書いてください。",
  },
  round: {
    when: "次の周の始めに読みます。読まれる前なら、カンバンの「受け付け」から取り消せます。",
    act: "次の周へ送る",
    done: "次の周へ送りました。カンバンの「受け付け」に出ています。",
    empty: "題を書いてください。",
  },
};

const LIMITS: Readonly<Record<"title" | "text", string>> = { title: "題は120字までです", text: "2,000字までです" };

export function lackText(lack: SteerLack, kind: keyof typeof STEER_WORDS): string {
  switch (lack.kind) {
    case "target":
      return "宛先を選んでください。";
    case "empty":
      return STEER_WORDS[kind].empty;
    case "long":
      return `${LIMITS[lack.field]}。あと ${String(lack.over)}字減らしてください。`;
  }
}

export function steerFailureText(result: SteerFailure): string {
  switch (result) {
    case "closed":
      return "もう PR になっているか、終わっているので、この要求には足せません。";
    case "publishing":
      return "PR を作っているところなので、この要求には足せません。";
    case "full":
      return "この要求への追加の指定は20件までです。";
    case "old_runner":
      return "動いているループの版が古いので、追加できません。いまの版で再開すると使えます。";
    case "no_round":
      return "このループには次の周がありません。";
    case "unknown":
      return "この要求は見つかりません。宛先を選び直してください。";
    case "gone":
      return "もう読まれたか、取り消してあります。";
    case "empty":
      return "題か、欲しい変化を書いてください。";
    case "long":
      return "題は120字、ほかは2,000字までです。減らしてください。";
    case "failed":
    case "refused":
    case "unreachable":
      return sendFailure(result);
  }
}

export const TALK = {
  human: "あなた",
  ai: "AI",
  log: "AI との会話",
  input: "AI に伝えること",
  placeholder: "伝えたいことを書く",
  waiting: "考えています（長いと1分ほどかかります）",
  held: "AI の返事を待っています",
  send: "送る",
  stop: "やめる",
  seen: "下書きを見る",
  swap: "1つ前の下書きに戻す",
  renew: "新しく始める",
  hint: "Enter で送り、Shift + Enter で改行します。話すたびに Claude の使用量を使います。",
  rewrites: "会話に合わせて書き替わります",
  mended: "直しました",
  full: "会話が長くなりました。続きは新しく始めてください。下書きは残ります。",
  why: "Claude の知らせ: ",
} as const;

export const OPENINGS: Readonly<Record<TalkView["opening"], string>> = {
  theme: "この要求の進み具合と記録を読めます。何を足しましょうか。",
  round: "このループの記録とコードを読めます。次の周で何をしたいですか。",
  none: "どの要求に足すかを、下の「宛先」で選んでください。",
};

export const LOST: Readonly<Record<TalkLost, string>> = {
  busy: "このループは、ほかの画面で返事を待っています。終わってから送ってください。",
  gone: "この要求が見つかりません。画面を読み込み直してください。",
  failed: "返事を受け取れませんでした。もう一度送れます。",
  late: "3分待っても返事が来ませんでした。もう一度送れます。",
  refused: "送れませんでした。画面を読み込み直してください。",
  unreachable: sendFailure("unreachable"),
};

export const overText = (over: number, renews: boolean): string =>
  `${String(over)}字多いので、${renews ? "短くするか、新しく始めてください。" : "短くしてください。"}`;

/** 宛先のいまのステップと様子。次の周はどちらも持たない */
export const targetStateText = ({ stop, mark }: Pick<SteerTarget, "stop" | "mark">): string =>
  [...(stop === null ? [] : [stopText(stop)]), ...(mark === null ? [] : [plainState(mark.kind)])].join("・");

export const queuedAtText = ({ day, clock }: Pick<QueuedCard, "day" | "clock">): string =>
  `${dayText(day)} ${clock} に追加`;

export const VIDEO = {
  heading: "解説動画",
  has: "動画あり",
  attach: "解説動画を付ける",
  replace: "差し替える",
  remove: "本文から外す",
  choosePull: "付ける PR",
  broken: "本文の目印が壊れています。GitHub で直してください。",
  halfway: "本文に動画の場所だけが残っています。",
  appOnly: "解説動画は、Mac アプリの Loop Board で付けられます。",
  choosing: "ファイルを選んでいます。",
  attaching: "上げています。窓を閉じても続きます。",
  removing: "外しています。窓を閉じても続きます。",
  attachTitle: "解説動画を付けますか",
  replaceTitle: "解説動画を差し替えますか",
  pull: "PR",
  file: "ファイル",
  size: "大きさ",
  viewers: "見られる人",
  everyone: "だれでも見られます",
  members: "権限のある人だけが見られます",
  keepsFile: "上げたファイルは、自分では消せません。",
  watch: "最後まで再生すると付けられます。",
  unplayable: "この動画は再生できないので付けられません。別のファイルを選んでください。",
  player: "選んだ動画",
  confirm: "付ける",
  again: "選び直す",
  retry: "もう一度",
  removeTitle: "本文から外しますか",
  removeBody: "本文の動画の部分だけを消します。上げたファイルは GitHub に残ります。",
  removeKeep: "外さずに戻る",
} as const;

export const VIDEO_REFUSALS: Readonly<Record<VideoRefusal, string>> = {
  notMp4: "MP4 の動画ではありません。",
  empty: "ファイルが空です。",
  tooLarge: "ファイルが 100MB を超えています。",
  broken: "本文の目印が壊れています。GitHub で直してから試してください。",
  closed: "この PR は閉じられています。",
  oldGh: "gh が古く、ファイルを付けられません。gh を新しくしてください。",
  busy: "この PR は作業中です。終わってから試してください。",
  unreadable: "ファイルか PR の本文を読めませんでした。",
  noPick: "選んだファイルはもうありません。選び直してください。",
  nowPublic: "見直した後に、だれでも見られるようになりました。選び直してください。",
  changed: "確かめた後に本文が変わったか、確かめられないので書いていません。やり直してください。",
};

const VIDEO_OTHERS = {
  "": "",
  edited: "その間に本文に別の直しがありました。消えていないか GitHub で確かめてください。",
  unchecked: "別の直しがあったかは確かめられませんでした。",
} as const;

const VIDEO_HEADS = {
  attach: { done: "付けました。", unchanged: "選んだ動画は付いていません。", unknown: "付いたか確かめられません。" },
  remove: { done: "外しました。", unchanged: "外せていません。", unknown: "外せたか確かめられません。" },
} as const;

const VIDEO_LIMIT = "大きさの上限は無料のプランで10MB、有料で100MB。書く権限も要ります。";

/** 変わらなかったときだけ理由を添える。断りが無ければ、GitHub に断られやすい条件を出す */
function videoReason({ act, result, why }: Extract<VideoStatus, { kind: "result" }>): string {
  if (result !== "unchanged") {
    return "";
  }
  if (why !== null) {
    return VIDEO_REFUSALS[why];
  }
  return act === "attach" ? VIDEO_LIMIT : "";
}

export function videoResultText(status: Extract<VideoStatus, { kind: "result" }>): string {
  const { act, result, others } = status;
  const head = result === "partial" ? VIDEO.halfway : VIDEO_HEADS[act][result];
  return `${head}${videoReason(status)}${VIDEO_OTHERS[others]}`;
}

export const videoSizeText = (bytes: number): string => `${Math.max(bytes / 1048576, 0.1).toFixed(1)}MB`;

export const MAKE = {
  heading: "解説動画",
  ask: "作ってもらう",
  customize: "細かく注文する",
  reorder: "注文を変えて作り直す",
  reselect: "声を選び直して作り直す",
  continue: "続きを作る",
  stop: "作り直しをやめる",
  drop: "消す",
  dropWorking: "やめる",
  attach: "見て付ける",
  open: "動画のある PR を開く",
  cost: "Claude の使用量を使います。4人以上の会社では、Remotion の有料の契約が要ります。",
  allAuto: "全部おまかせです。決めたことは、できた動画に添えます。",
  restAuto: "ほかはおまかせです。決めたことは、できた動画に添えます。",
  orderSummary: "この動画の注文",
  auto: "おまかせ",
  none: "無し",
  working: "作っています",
  remaking: "作り直しています。前の動画は見るだけです。",
  asksNothing: "できるまで何も聞きません。閉じても続きます。",
  madeReady: "動画ができました",
  headMoved: "作り始めた後に PR が変わりました。いまの中身と違うことがあります。",
  stopped: "動画作りが途中で止まりました",
  remakeStopped: "作り直しが途中で止まりました",
  holdsOne: "持てる動画は1本です。付けるか消すと、この PR の動画を作れます。",
  closed: "閉じられた PR には付けられません。",
  left: "付けられる要求から外れたので付けられません。",
  player: "できた動画",
  unchecked: "確かめていないこと",
  asked: "頼んだこと",
  did: "したこと",
  why: "理由",
  play: "ここから再生",
  orderTitle: "動画の注文",
  remakeTitle: "注文を変えて作り直しますか",
  openOnly: "変えたい所だけ開いてください。",
  remakeWorking: "作り直すと、いままでの分は消えて、始めから作ります。",
  remakeMade: "始めから作り直します。いまの動画は、次の動画ができるまで残ります。",
  more: "もっと決める",
  submit: "この注文で作ってもらう",
  resubmit: "この注文で作り直す",
  keepMaking: "作り直さない",
  everythingAuto: "全部おまかせにする",
  close: "閉じる",
  reset: "おまかせに戻す",
  otherWho: "ほかの人",
  message: "伝えたいこと（60字まで）",
  usePr: "PR の概要を使う",
  prSummary: "PR の概要",
  include: "3つまで。PR の受け入れの条件から選べます。",
  addInclude: "ほかに入れること",
  addKnows: "知っている言葉",
  addAvoid: "触れない言葉",
  titleInput: "題。1字も変えずに使います（14〜24字）",
  example: "具体例（1つ）",
  note: "ほかの注文",
  voiceList: "声",
  speed: "話す速さ",
  noVoices: "声の一覧がまだありません。",
  loadVoices: "声を読み込む",
  listen: "聞く",
  preparing: "準備しています",
  sampleFailed: "サンプルを作れません。動画は頼めます。",
  sample: "声のサンプル",
  needsTitle: "動画を作るのに、足りない物があります",
  kept: "注文は残しています。",
  recheck: "もう一度確かめる",
  dropTitle: "この動画を消しますか",
  dropBody: "この動画のために作ったファイルを全部消します。元には戻せません。注文は残り、PR の本文は変わりません。",
  dropKeep: "消さずに戻る",
  dropAct: "消す",
  stopTitle: "作り直しをやめますか",
  stopBody: "作りかけだけを消します。前の動画は残ります。",
  stopKeep: "やめずに戻る",
  stopAct: "作り直しをやめる",
  attachStoppedTitle: "作り直しをやめて付けますか",
  attachStoppedBody: "作りかけは消えます。前の動画を見直す窓が、続けて開きます。",
  attachStoppedAct: "やめて付ける",
} as const;

export const MAKE_ORIGINS: Readonly<Record<Origin, string>> = {
  previous: "前回と同じ",
  pr: "PR から",
  chosen: "決めた",
  auto: "おまかせ",
};

export const MAKE_FIELDS: Readonly<Record<OrderField, string>> = {
  who: "見る人",
  knows: "見る人が知っていること",
  message: "いちばん伝えたいこと",
  include: "必ず入れること",
  avoid: "触れないこと",
  title: "題",
  voice: "声と速さ",
  speed: "速さ",
  example: "具体例",
  note: "ほかの注文",
};

export const MAKE_WHO: readonly string[] = [
  "この PR をレビューする開発者",
  "このリポジトリを初めて見る開発者",
  "アプリを使う人（コードは読まない）",
];

export const MAKE_SPEEDS: readonly { readonly value: number; readonly label: string }[] = [
  { value: 0.9, label: "ゆっくり" },
  { value: 1, label: "ふつう" },
  { value: 1.1, label: "はやめ" },
];

export const MAKE_STEPS: readonly [string, string, string, string] = [
  "PR を読んで台本を書く",
  "声を作る",
  "絵を描く",
  "書き出して確かめる",
];

export const MAKE_STEP_STATES = { done: "済み", now: "いま", later: "これから" } as const;

export function makeFailureText(kind: FailureKind): string {
  switch (kind) {
    case "order_invalid":
      return "注文の形が合いません。";
    case "requirement_missing":
      return "作るのに要る物が足りません。";
    case "voice_engine_down":
      return "声のエンジンにつながりません。";
    case "voice_unavailable":
      return "注文の声が、いまの声のエンジンにありません。";
    case "material_insufficient":
      return "PR の中身が足りず、作れませんでした。";
    case "check_failed":
      return "出来上がりの確かめに通りませんでした。";
    case "too_large":
      return "動画が 10MB に収まりません。";
    case "internal":
      return "作る途中で失敗しました。";
    case "no_result":
      return "結果が残らずに終わりました。";
    case "mismatch":
      return "注文と違う物ができたので止めました。";
    case "quota":
      return "Claude の使用量の上限に達しました。";
    case "timeout":
      return "時間の上限を超えました。";
  }
}

export const MAKE_REFUSALS: Readonly<Record<MakeRefusal, string>> = {
  busy: "いま動画を作っているので、始められません。",
  other: "ほかの PR の動画があります。",
  stale: "画面が古くなっていました。もう一度確かめてください。",
  attaching: "付けている間は、消したり作り直したりできません。",
  notResumable: "続きからは作れません。注文を変えて作り直してください。",
};

const MAKE_NEEDS: Readonly<Record<string, string>> = {
  "github-token": "GitHub の認証の変数",
  wakarium: "wakarium 0.6.0 以上",
  sandbox: "Mac の隔離の仕組み",
  claude: "claude の起動の文",
  token: "動画を作る用の Claude の認証",
  disk: "ディスクの空き",
  node: "Node.js",
  pnpm: "pnpm",
  ffmpeg: "ffmpeg",
  ffprobe: "ffprobe",
  browser: "描画用のブラウザ",
  engine: "声のエンジン",
};
export const needName = (name: string): string => MAKE_NEEDS[name] ?? name;

const MADE_FIELDS: Readonly<Record<string, string>> = {
  "audience.who": "見る人",
  "audience.knows": "見る人が知っていること",
  message: "いちばん伝えたいこと",
  include: "必ず入れること",
  avoid: "触れないこと",
  title: "題",
  voice: "声",
  speed: "速さ",
  example: "具体例",
  note: "ほかの注文",
  length: "長さ",
  pictures: "絵を出さない名前",
};
export const madeFieldName = (field: string): string => MADE_FIELDS[field] ?? "ほかに決めたこと";

export const makeMinutesText = (minutes: number): string => `${String(minutes)}分たちました`;
export const makeOtherText = (repo: string, number: number): string =>
  `${repo} #${String(number)} の動画が、まだ付いていません。`;
export const makeNotesText = (differences: number, decided: number): string =>
  `注文と違う所 ${String(differences)}件・おまかせで決めたこと ${String(decided)}件`;
export const makeScenesText = (count: number): string => `場面の一覧（${String(count)}）`;
export const makeTitleCountText = (count: number): string => `${String(count)}字（14〜24字）`;
export const makeFaultsText = (count: number): string => `合わない注文が${String(count)}つあります。直すと頼めます。`;

/** 直せない理由を、その欄で直せる言葉にする */
export function makeFaultText(fault: KnownFault): string {
  switch (fault.kind) {
    case "includeMany":
      return "必ず入れることは3つまでです。1つ外してください。";
    case "titleLength":
      return "題は14〜24字にしてください。";
    case "titleSplit":
      return "題を2行に分けられません。言葉を直してください。";
    case "titleBracket":
      return "題に括弧書きは使えません。括弧を外してください。";
    case "titleList":
      return "題に箇条書きの記号は使えません。文にしてください。";
    case "titleCode":
      return "題にコードの断片は使えません。役目を言葉で書いてください。";
    case "titleNumber":
      return "題の数が長いか、多すぎます。丸めるか1つにしてください。";
    case "titlePronoun":
      return "題の「こちら」「〜側」などは、何のことか分かりません。名前で書いてください。";
    case "tooLong":
      return `${MAKE_FIELDS[fault.field]}は${String(fault.max)}字までです。短くしてください。`;
    case "tooMany":
      return `${MAKE_FIELDS[fault.field]}は${String(fault.max)}個までです。減らしてください。`;
    case "avoided":
      return `触れない言葉「${fault.word}」が、${MAKE_FIELDS[fault.field]}にも入っています。どちらかを直してください。`;
    case "voiceGone":
      return "選んだ声がいまの声のエンジンにありません。選び直してください。";
  }
}

export const JA = {
  UI,
  VIEW_NAMES,
  FIGURE_GROUPS,
  DONE_GROUPS,
  QUIT_WORDS,
  SENT_OUTCOMES,
  UNRECORDED,
  sendFailure,
  nextText,
  haltRunning,
  lapText,
  stationNote,
  stationSay,
  aheadText,
  returnText,
  backText,
  loadMessage,
  SCOPE_NOTES,
  loopTitleText,
  roundLabel,
  staleLabel,
  prName,
  alertBodyOf,
  LIST_JOIN,
  countText,
  timesText,
  attentionText,
  turnsBadge,
  pastText,
  foldLabel,
  navToggleLabel,
  crumbText,
  headTitleText,
  drawerCrumb,
  navLineText,
  roundLineText,
  pillText,
  stateText,
  cardStateText,
  footText,
  FOOT_JOIN,
  placeParts,
  requestPlaceParts,
  COLUMN_NAMES,
  PULL_STATES,
  readyText,
  afterText,
  moreText,
  fullPrName,
  untouchedText,
  percentText,
  pipsLabel,
  durationText,
  tokenText,
  tokensLine,
  stopText,
  fromText,
  toText,
  momentText,
  repoPrText,
  requestName,
  doneNoteText,
  unknownReposText,
  pullsName,
  pullPlaceText,
  gitHubText,
  FACT_NAMES,
  pullChecksText,
  pullChangesText,
  groupName,
  receivedName,
  changesText,
  checksText,
  unfoldText,
  moreLines,
  END_NAMES,
  whoText,
  didText,
  againTexts,
  ACT_WHYS,
  changeFailureText,
  approveFactText,
  mergeActText,
  pickText,
  everyText,
  pickedText,
  mergePickedText,
  mergeAskTitle,
  mergeAskBody,
  mergeAskAct,
  mergeAskNote,
  mergeNoteText,
  leftGap,
  MERGE_LEFTS,
  APPROVE_MODE_NAMES,
  APPROVE_MODE_NOTES,
  SOLVE,
  theirSideText,
  restFilesText,
  restDocumentsText,
  solveTitle,
  solveLines,
  STEER,
  STEER_WORDS,
  lackText,
  steerFailureText,
  TALK,
  OPENINGS,
  LOST,
  overText,
  targetStateText,
  queuedAtText,
  VIDEO,
  VIDEO_REFUSALS,
  videoResultText,
  videoSizeText,
  MAKE,
  MAKE_ORIGINS,
  MAKE_FIELDS,
  MAKE_WHO,
  MAKE_SPEEDS,
  MAKE_STEPS,
  MAKE_STEP_STATES,
  makeFailureText,
  MAKE_REFUSALS,
  needName,
  madeFieldName,
  makeMinutesText,
  makeOtherText,
  makeNotesText,
  makeScenesText,
  makeTitleCountText,
  makeFaultsText,
  makeFaultText,
};
