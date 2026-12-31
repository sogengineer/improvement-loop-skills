import type { StepId } from "@/contract/loop-board.types";
import type { Day, Span } from "@/domain/durations";
import type { MarkKind } from "@/domain/marks";
import type { PillView } from "@/domain/views/head.view";
import { warnsReapprove } from "@/domain/views/solve.view";
import type { Copy } from "@/interface/copy/ui-copy";

const JOIN = " · ";
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"] as const;
const MILLION = 1_000_000;
const AS_MILLION = 999_500;
const THOUSAND = 1000;

const plural = (count: number, one: string, many = `${one}s`): string => `${String(count)} ${count === 1 ? one : many}`;

const UI: Copy["UI"] = {
  brand: "Loop Board",
  language: "Language",
  loading: "Loading",
  reload: "Reload",
  unreadableTitle: "Can't read the record",
  alertAsk: "Turn on notifications",
  alertOn: "Notifications on",
  alertTitle: "Loop Board: your turn",
  nav: "Projects and loops",
  allProjects: "All projects",
  allLoops: "All loops",
  project: "Project",
  turns: "Your turn",
  openTurn: "Open and answer",
  emptyColumn: "Nothing here now",
  byHuman: "Human request",
  byAi: "AI request",
  openDone: "Open to merge",
  intake: "Taking requests",
  intakeNote: "Collecting requests and choosing themes",
  fewFigures: "Round figures appear after 3 PRs",
  untouched: "PRs without your help",
  median: "Time to PR",
  tokens: "Tokens per PR",
  asks: "Questions for you",
  answerTime: "Total time to answer",
  restarts: "Restarts",
  reschedules: "Reschedules",
  kanban: "Theme board",
  openPr: "Open the PR on GitHub",
  newTab: " (opens in a new tab)",
  deferredFold: "Deferred requests",
  reconsider: "Reconsider when: ",
  close: "Close",
  whatHappened: "What happened",
  choose: "Your options",
  recommended: "Recommended",
  why: "Why it's recommended",
  comment: "Comment (optional)",
  quitHead: "If you stop it",
  keep: "Keep going",
  sendAnswer: "Send answer",
  retry: "Retry",
  retryHead: "If you retry",
  sending: "Sending",
  sendingQuit: "Stopping",
  backToBoard: "Back to board",
  stop: "Halt loop",
  haltTitle: "Halt this loop?",
  haltKeep: "Keep running",
  haltIdle: "You can resume from where it stopped.",
  resume: "Resume loop",
  route: "Steps so far",
  routeHint: "Select a circle to see what that step received and handed off.",
  purpose: "Why it's needed",
  criteria: "Acceptance criteria",
  criteriaLater: "Shown when design is done.",
  received: "Received",
  receivedNone: "Nothing received.",
  did: "Done",
  sent: "Handed off",
  sentLater: "Shown when this step is done.",
  sentNone: "Nothing handed off.",
  pullMade: "The PR is ready.",
  prevStop: "Previous step",
  nextStop: "Next step",
  elsewhere: "Your turn is at the current step.",
  backToAsk: "Back to your turn",
  notStarted: "Not started yet.",
  stoppedHalfway: "Stopped partway.",
  views: "Views",
  doneList: "Merge and done list",
  search: "Search by title or PR number",
  filter: "Filter",
  filterAll: "All",
  clearFilter: "Clear filter",
  noneDone: "No finished requests yet. They appear here once a PR is open.",
  noMatch: "No matching requests.",
  toList: "Back to list",
  itemMissing: "Can't find this request.",
  gitHub: "GitHub",
  seeSteps: "See each step in Progress",
  going: "This request is still in progress.",
  seeProgress: "See progress",
  summary: "Summary",
  byRepo: "PRs by repository",
  byRepoInOrder: "PRs by repository (merged in this order)",
  askingGitHub: "Checking GitHub.",
  noGitHub: "Can't reach GitHub.",
  pullBody: "PR description",
  noBody: "No description.",
  figure: "View this diagram on GitHub",
  video: "Video (view on GitHub)",
  foldBlank: "Details",
  approve: "Approve",
  approveUndraft: "Mark ready and approve",
  withdraw: "Approved (undo)",
  merge: "Merge",
  ready: "Mark as ready",
  redraft: "Convert to draft",
  unpick: "Clear selection",
  cancel: "Cancel",
  thisRequest: "This request",
  approveModes: "Approvals",
  approveModesNote: "Set per repository. Changes apply right away, including to PRs awaiting merge.",
  approveModesFoot:
    "Repository names come from GitHub. A request that spans repositories needs approval if any of them requires it.",
};

const VIEW_NAMES: Copy["VIEW_NAMES"] = { progress: "Progress", done: "Merge and done" };

const FIGURE_GROUPS: Copy["FIGURE_GROUPS"] = { result: "Results", effort: "Your time", breakdown: "Breakdown" };

const DONE_GROUPS: Copy["DONE_GROUPS"] = { awaiting: "Awaiting merge", merged: "Merged", abandoned: "Abandoned" };

const QUIT_WORDS: Copy["QUIT_WORDS"] = {
  theme: {
    button: "Abandon this theme",
    note: "Closes the theme. This can't be undone.",
    title: "Abandon this theme?",
    open: "“",
    close: "” will be closed. This can't be undone.",
  },
  merge: {
    button: "Stop merging main in",
    note: "Stops merging main into this PR. The PR stays open. This can't be undone.",
    title: "Stop merging main in?",
    open: "Stop merging main into “",
    close: "”. The PR stays open. This can't be undone.",
  },
};

const SENT_OUTCOMES: Copy["SENT_OUTCOMES"] = {
  waiting: "Received. Waiting for the runner to read it",
  closed: "This theme is closed",
  resumed: "The runner read it and continued",
};

const UNRECORDED: Copy["UNRECORDED"] = {
  answer: "Your answer wasn't recorded. That question had already ended",
  instruct: "Your instruction wasn't recorded. That turn had already ended",
};

const sendFailure: Copy["sendFailure"] = (result) => {
  switch (result) {
    case "gone":
      return "That turn has already ended";
    case "busy":
      return "Resuming now";
    case "not_started":
      return "Couldn't start the runner. Check the runner log in your terminal";
    case "failed":
      return "Couldn't send. Press it again";
    case "refused":
      return "Couldn't send. Reload the page";
    case "unreachable":
      return "Can't reach Loop Board. Restart it, reload the page, and send again";
  }
};

const nextText: Copy["nextText"] = (left) => `Open next (${String(left)} left)`;

const haltRunning: Copy["haltRunning"] = (count) =>
  `${plural(count, "running step")} will be cut off. When you resume, ${count === 1 ? "it starts" : "they start"} over.`;

const lapText: Copy["lapText"] = (lap) => `attempt ${String(lap)}`;

const stationNote: Copy["stationNote"] = (note) => {
  switch (note.kind) {
    case "took":
      return `${String(note.minutes)} min`;
    case "about":
      return `~${String(note.minutes)} min`;
    case "since":
    case "from":
      return `${note.clock}–`;
    case "tries":
      return plural(note.count, "attempt");
    case "abandoned":
      return "Abandoned";
    case "now":
      return "Now";
    case "none":
      return "";
  }
};

const STATION_STATES = { done: "done", here: "now", ahead: "Up next" } as const;

const stationSay: Copy["stationSay"] = (station, why) => {
  const lap = station.lap > 1 ? lapText(station.lap) : "";
  const parts = [station.name, lap, STATION_STATES[station.state], stationNote(station.note)];
  const say = parts.filter((part) => part !== "").join(", ");
  return why === null ? say : `${say}, returned because: ${why}`;
};

const aheadText: Copy["aheadText"] = STATION_STATES.ahead;

const returnText: Copy["returnText"] = (lap) => `Back to attempt ${String(lap)}`;

const backText: Copy["backText"] = (back) => {
  switch (back?.kind) {
    case undefined:
      return "Requirement error";
    case "findings":
      return plural(back?.count ?? 0, "severe finding");
    case "criteria":
      return `${plural(back?.count ?? 0, "criterion", "criteria")} not met`;
    case "check":
      return "Checks failed";
    case "ci":
      return "CI failed";
    case "precheck":
      return "Pre-PR checks failed";
    case "conflict":
      return "Conflicts with main";
    case "publish":
      return "Couldn't publish";
    case "steering":
      return `Steering added: ${String(back?.count ?? 0)}`;
  }
};

const LOAD_MESSAGES = {
  newerSchema: "The record looks newer than this screen. Rebuild Loop Board, then reload.",
  badShape: "The record doesn't match this screen. Rebuild Loop Board, then reload.",
  failed: "Can't reach the Loop Board server. Check that it's running in your terminal.",
} as const;

const loadMessage: Copy["loadMessage"] = (kind) => LOAD_MESSAGES[kind];

const SCOPE_NOTES: Copy["SCOPE_NOTES"] = {
  empty: "No loops yet. They appear here once you start one.",
  missing: "Nothing here. Choose again from the list.",
  unreadable: "Can't read this loop's record. Check the Loop Board output in your terminal.",
};

const dayText = ({ month, day }: Day): string => `${MONTHS[month - 1] ?? ""} ${String(day)}`;

const loopTitleText: Copy["loopTitleText"] = (title) => {
  switch (title.kind) {
    case "named":
      return title.name;
    case "started":
      return `Loop from ${dayText(title.day)}, ${title.clock}`;
    case "notStarted":
      return "Loop not started yet";
    case "untitled":
      return "Untitled loop";
  }
};

const roundLabel: Copy["roundLabel"] = (round) => `Round ${String(round)}`;

const staleLabel: Copy["staleLabel"] = (clock) => `Not updating${JOIN}as of ${clock}`;

const prName: Copy["prName"] = (number) => (number === null ? "PR" : `#${String(number)}`);

const alertBodyOf: Copy["alertBodyOf"] = (loop, count) =>
  `${loopTitleText(loop)}: ${plural(count, "new item")} for you`;

const LIST_JOIN: Copy["LIST_JOIN"] = JOIN;

const countText: Copy["countText"] = (count) => String(count);

const timesText: Copy["timesText"] = (count) => plural(count, "time");

const attentionText: Copy["attentionText"] = (count) => `${UI.turns}: ${String(count)}`;

const turnsBadge: Copy["turnsBadge"] = (count) => `${UI.turns}: ${String(count)}`;

const pastText: Copy["pastText"] = (count) => `Past loops (${String(count)})`;

const foldLabel: Copy["foldLabel"] = (name, open) => (open ? `Collapse ${name}` : `Expand ${name}`);

const navToggleLabel: Copy["navToggleLabel"] = (title, turns) =>
  [title, ...(turns === 0 ? [] : [turnsBadge(turns)]), UI.nav].join(JOIN);

const crumbText: Copy["crumbText"] = (crumb) => {
  switch (crumb.kind) {
    case "loops":
      return UI.allLoops;
    case "project":
      return UI.project;
    case "name":
      return crumb.name;
  }
};

const headTitleText: Copy["headTitleText"] = (title) => {
  switch (title.kind) {
    case "all":
      return UI.allProjects;
    case "name":
      return title.name;
    case "loop":
      return loopTitleText(title.title);
  }
};

const drawerCrumb: Copy["drawerCrumb"] = (place) => [place.project, loopTitleText(place.loop)].join(JOIN);

const NAV_STATUSES = {
  intake: "Taking requests",
  idle: "Idle",
  finished: "Finished",
  halted: "Halted",
  stopping: "Halting",
  stalled: "Unexpected stop",
  down: "No signal",
  unreadable: "Can't read the record",
} as const;

const navStatusText = (status: Parameters<Copy["navLineText"]>[1]): string => {
  switch (status.kind) {
    case "running":
      return `${String(status.count)} running`;
    case "limited":
      return status.clock === null ? "Usage limit" : `Resumes ${status.clock}`;
    default:
      return NAV_STATUSES[status.kind];
  }
};

const navLineText: Copy["navLineText"] = (round, status) =>
  [...(round === null ? [] : [roundLabel(round)]), navStatusText(status)].join(JOIN);

const LINES = {
  halted: "Loop is halted",
  stopping: "Halting. Waiting for the runner",
  intake: UI.intakeNote,
  noQuestions: "No questions for you",
} as const;

const spanText = ({ unit, count }: Span): string => `${String(count)} ${unit === "minutes" ? "min" : "hr"}`;

const lineText = (line: NonNullable<Parameters<Copy["roundLineText"]>[1]>): string => {
  switch (line.kind) {
    case "limited":
      return line.clock === null
        ? "Usage limit reached. Resumes automatically"
        : `Usage limit reached. Resumes automatically at ${line.clock}`;
    case "down":
      return line.span === null ? "No signal from the runner" : `No signal from the runner for ${spanText(line.span)}`;
    case "stalled":
      return line.why ?? "Stopped unexpectedly";
    case "ended":
      return line.deferred === 0 ? NAV_STATUSES.finished : "Next, you can revisit deferred requests";
    case "nextPr":
      return `Next PR around ${line.clock}`;
    case "halted":
    case "stopping":
    case "intake":
    case "noQuestions":
      return LINES[line.kind];
  }
};

const roundLineText: Copy["roundLineText"] = (round, line) => {
  const parts = [...(round === null ? [] : [roundLabel(round)]), ...(line === null ? [] : [lineText(line)])];
  return parts.length === 0 ? null : parts.join(JOIN);
};

const signalText = (ago: PillView["ago"]): string => {
  if (ago === null) {
    return "";
  }
  return ago.kind === "now" ? `${JOIN}signal now` : `${JOIN}signal ${spanText(ago.span)} ago`;
};

const pillText: Copy["pillText"] = ({ kind, running, ago }) => {
  switch (kind) {
    case "stopping":
      return "Halting";
    case "down":
      return ago?.kind === "ago" ? `No signal for ${spanText(ago.span)}` : "No signal";
    case "limited":
      return `Paused${signalText(ago)}`;
    case "halted":
      return `Halted${signalText(ago)}`;
    case "stalled":
      return `Unexpected stop${signalText(ago)}`;
    case "quiet":
      return `Idle${signalText(ago)}`;
    case "running":
      return `${String(running)} running${signalText(ago)}`;
    case "intake":
      return `Taking requests${signalText(ago)}`;
  }
};

const STATES: Readonly<Record<Exclude<MarkKind, "rescheduled" | "redoing">, string>> = {
  asking: "Answer needed",
  escalated: "Instruction needed",
  received: "Received",
  ready: "Awaiting merge",
  draft: "Draft",
  merged: "Merged",
  abandoned: "Abandoned",
  paused: "Stopped",
  waiting: "Waiting",
  running: "Running",
  notStarted: "Waiting for a slot",
  checking: "Running checks",
  reviewing: "In review",
  accepting: "Verifying criteria",
  publishing: "Publishing PR",
};

const stateText: Copy["stateText"] = (kind) => STATES[kind];

const plainState = (kind: MarkKind): string => {
  if (kind === "rescheduled") {
    return STATES.waiting;
  }
  return kind === "redoing" ? STATES.running : STATES[kind];
};

const cardStateText: Copy["cardStateText"] = ({ mark, wake }) =>
  mark.kind === "rescheduled" && wake !== null ? `From ${wake}` : plainState(mark.kind);

const footText: Copy["footText"] = (foot) => {
  switch (foot.kind) {
    case "answer":
      return "Answer to continue";
    case "next":
      return "Starts next";
    case "redo":
      return `Redo, attempt ${String(foot.lap)}`;
    case "slice":
      return `Slice ${String(foot.at)} of ${String(foot.total)}`;
    case "eta":
      return foot.eta.kind === "at" ? `PR around ${foot.eta.clock}` : `PR in ${spanText(foot.eta.span)}`;
    case "since":
      return `Since ${foot.clock}`;
    case "steers":
      return `Steering to add: ${String(foot.count)}`;
  }
};

const FOOT_JOIN: Copy["FOOT_JOIN"] = JOIN;

const placeParts: Copy["placeParts"] = ({ repo, loop }) => [
  ...(repo === null ? [] : [repo]),
  ...(loop === null ? [] : [loopTitleText(loop)]),
];

const requestPlaceParts: Copy["requestPlaceParts"] = (human, place) => [
  human ? UI.byHuman : UI.byAi,
  ...placeParts(place),
];

const COLUMN_NAMES: Copy["COLUMN_NAMES"] = {
  intake: "Intake",
  design: "Design",
  implement: "Implement",
  checkAndReview: "Checks and review",
  merge: "Awaiting merge",
};

const PULL_STATES: Copy["PULL_STATES"] = {
  conflict: "Conflict",
  failed: "Checks failed",
  merging: "Merging main in",
  checking: "Running checks",
  draft: "Draft",
  unheard: "Can't check",
  asking: "Checking GitHub",
  waiting: "Awaiting merge",
  unapproved: "Needs approval",
  ready: "Ready to merge",
  merged: "Merged",
  abandoned: "Abandoned",
  going: "In progress",
};

const readyText: Copy["readyText"] = (count) => `${PULL_STATES.ready}: ${String(count)}`;

const afterText: Copy["afterText"] = (after) => `After ${after.map(prName).join(JOIN)}`;

const moreText: Copy["moreText"] = (count) => `${String(count)} more`;

const fullPrName: Copy["fullPrName"] = (number) => (number === null ? "Open the PR" : `PR ${prName(number)}`);

const untouchedText: Copy["untouchedText"] = (percent, untouched, adopted) =>
  `${String(percent)}% (${String(untouched)} of ${String(adopted)})`;

const percentText: Copy["percentText"] = (percent) => `${String(percent)}%`;

const pipsLabel: Copy["pipsLabel"] = (untouched, adopted) => `${String(untouched)} of ${String(adopted)}`;

const durationText: Copy["durationText"] = (span) => spanText(span);

/** 千の位に丸めると 1000K になる値は、百万の単位にする */
const tokenText: Copy["tokenText"] = ({ tokens }) =>
  tokens >= AS_MILLION ? `${(tokens / MILLION).toFixed(1)}M` : `${String(Math.round(tokens / THOUSAND))}K`;

const tokensLine: Copy["tokensLine"] = (tokens) => tokens.map((t) => `${t.model} ${tokenText(t)}`).join(JOIN);

const stopText: Copy["stopText"] = ({ name, lap }) => (lap === null ? name : `${name}, ${lapText(lap)}`);

const fromText: Copy["fromText"] = (from) => {
  switch (from.kind) {
    case "step":
      return `From ${stopText(from.stop)}`;
    case "intake":
      return "From Intake";
    case "you":
      return null;
  }
};

const toText: Copy["toText"] = (to) => {
  switch (to.kind) {
    case "step":
      return `To ${stopText(to.stop)}`;
    case "intake":
      return "To Intake";
    case "you":
      return "To you";
  }
};

const momentText: Copy["momentText"] = (at) => {
  switch (at.kind) {
    case "today":
      return `Today\u00a0${at.clock}`;
    case "yesterday":
      return `Yesterday\u00a0${at.clock}`;
    case "date":
      return `${dayText(at.day)}\u00a0${at.clock}`;
    case "older":
      return `${dayText(at.day)}, ${String(at.day.year)}\u00a0${at.clock}`;
  }
};

const repoPrText: Copy["repoPrText"] = ({ repo, number }) =>
  [...(repo === null ? [] : [repo]), prName(number)].join("\u00a0");

const prsText = (prs: Parameters<Copy["requestName"]>[0]): string => prs.map(repoPrText).join(" + ");

const requestName: Copy["requestName"] = (prs) => (prs.length === 0 ? UI.thisRequest : prsText(prs));

const doneNoteText: Copy["doneNoteText"] = ({ prs, loop, at }) =>
  [
    ...(prs.length === 0 ? [] : [prsText(prs)]),
    ...(loop === null ? [] : [loopTitleText(loop)]),
    ...(at === null ? [] : [momentText(at)]),
  ].join(JOIN);

const unknownReposText: Copy["unknownReposText"] = (names) =>
  `Can't ask GitHub about some repositories (${names.join(JOIN)}). Showing what the record says.`;

const pullsName: Copy["pullsName"] = (numbers) => {
  const [first] = numbers;
  if (first === undefined) {
    return null;
  }
  return numbers.length === 1 ? fullPrName(first) : plural(numbers.length, "PR");
};

const pullPlaceText: Copy["pullPlaceText"] = ({ project, loop }) => [project, loopTitleText(loop)].join(JOIN);

const gitHubText: Copy["gitHubText"] = (repo, number, only) =>
  only ? UI.gitHub : `${UI.gitHub} ${repoPrText({ repo, number })}`;

const FACT_NAMES: Copy["FACT_NAMES"] = {
  request: "Request",
  checks: "Checks",
  changes: "Changes",
  approve: "Approve",
  opened: "PR opened",
  merged: "Merged",
  abandoned: "Abandoned",
  why: "Why abandoned",
};

const pullChecksText: Copy["pullChecksText"] = (checks) => {
  switch (checks.kind) {
    case "passed":
      return "All passed";
    case "running":
      return "Running";
    case "none":
      return "No checks";
    case "unknown":
      return "Can't reach GitHub";
    case "failed":
      return checks.names.length === 0 ? "Some checks failed" : "Failed: ";
  }
};

const pullChangesText: Copy["pullChangesText"] = ({ repos, files, additions, deletions }) => {
  const count = plural(files, "file");
  const lines = `+\u2060${String(additions)} −\u2060${String(deletions)}`;
  return [repos > 1 ? `${count} in ${String(repos)} repositories` : count, lines].join(JOIN);
};

const GROUP_NAMES = {
  request: "Request",
  answer: "Your answer",
  instruction: "Your instruction",
  fix: "To fix",
  criteria: "Acceptance criteria",
  slices: "Slices",
  notes: "Notes",
  changes: "Changes",
  checks: "Checks",
  left: "Findings left open",
  premises: "Design premises",
  question: "Question for you",
  fixed: "Findings fixed",
  rebutted: "Findings rebutted",
  failures: "Failed checks",
  severe: "Severe findings (high)",
  findings: "Severe findings (medium)",
  minor: "Minor findings",
  clean: "No findings",
  met: "Criteria met",
  unmet: "Criteria not met",
  pull: "PR",
  refused: "Why it wasn't published",
  steering: "Your steering",
} as const;

const groupName: Copy["groupName"] = (kind) => (kind === "pull_body" ? "PR description" : GROUP_NAMES[kind]);

const receivedName: Copy["receivedName"] = (kind) => (kind === "changes" ? "Changes so far" : groupName(kind));

const changesText: Copy["changesText"] = (count) => (count === 0 ? "No files changed" : plural(count, "file"));

const checksText: Copy["checksText"] = (count) => `${String(count)} passed`;

const unfoldText: Copy["unfoldText"] = (count) => `Show ${String(count)} more`;

const moreLines: Copy["moreLines"] = (count) => `${plural(count, "more line")}`;

const END_NAMES: Copy["END_NAMES"] = { pass: "Pass", back: "Send back", ask: "Ask you", abandon: "Abandon" };

const AGENTS: Partial<Record<StepId, string>> = {
  design: "Design agent",
  implement: "Implementation agent",
  accept: "Acceptance agent",
};

const WHO_NAMES = { independent: "Independent review", machine: "Automated checks", engine: "Engine" } as const;

const whoText: Copy["whoText"] = ({ who, note, did }) => {
  const name = who.kind === "agent" ? (AGENTS[did.step] ?? "Agent") : WHO_NAMES[who.kind];
  return [name, ...who.models, stationNote(note)].filter((part) => part !== "").join(JOIN);
};

const DID_RUNNING: Readonly<Record<StepId, string>> = {
  intake: "In progress.",
  design: "Checking premises and writing the design.",
  implement: "Implementing.",
  check: "Running checks.",
  review: "Reading the changes.",
  accept: "Running it to verify the criteria.",
  publish: "Publishing the PR.",
  retro: "In progress.",
};

const DID_DONE: Readonly<Record<StepId, { readonly none: string; readonly some: (count: number) => string }>> = {
  intake: { none: "Finished.", some: () => "Finished." },
  design: {
    none: "Split the work into acceptance criteria and slices.",
    some: (n) => `Checked ${plural(n, "premise")} and split the work into acceptance criteria and slices.`,
  },
  implement: { none: "No code changed.", some: (n) => `Added ${plural(n, "commit")}.` },
  check: { none: "Ran the checks.", some: (n) => `Ran ${plural(n, "check")}.` },
  review: {
    none: "A separate agent read the changes.",
    some: () => "A separate agent read the changes.",
  },
  accept: {
    none: "Verified the acceptance criteria.",
    some: (n) => `Verified ${plural(n, "acceptance criterion", "acceptance criteria")}.`,
  },
  publish: { none: "Published the PR.", some: () => "Published the PR." },
  retro: { none: "Finished.", some: () => "Finished." },
};

const doneText = ({ step, end, count }: Parameters<Copy["didText"]>[0]): string => {
  if (end === "ask") {
    return "A question for you came up partway.";
  }
  if (end === "abandon") {
    return "A premise no longer held, so it was abandoned here.";
  }
  if (step === "publish" && end !== "pass") {
    return "Stopped before publishing the PR.";
  }
  const words = DID_DONE[step];
  return count === null || count === 0 ? words.none : words.some(count);
};

const didText: Copy["didText"] = (did) => {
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
};

const AGAIN_WHYS: ReadonlyMap<string, string> = new Map([
  ["usage_limit", "Usage limit reached"],
  ["provider_unreachable", "Couldn't reach the AI"],
  ["permission_denied", "An action wasn't allowed"],
  ["reply_refused", "The reply had the wrong shape"],
]);

const againTexts: Copy["againTexts"] = (again) => {
  const counts = new Map<string, number>();
  for (const { why, count } of again) {
    const words = AGAIN_WHYS.get(why) ?? "No reply received";
    counts.set(words, (counts.get(words) ?? 0) + count);
  }
  return [...counts].map(([words, count]) => `${words}, so it retried ${plural(count, "time")}.`);
};

const ACT_WHYS: Copy["ACT_WHYS"] = {
  conflict: "Conflicts with main, so it can't be merged.",
  failed: "Checks failed, so it can't be merged.",
  merging: "The loop is merging main in. You can merge when it's done.",
  checking: "You can merge once the checks finish.",
  draft: "Mark it as ready to merge it.",
  draftUnapproved: "To merge, mark it as ready and approve it.",
  waiting: "GitHub is checking whether it can be merged.",
  unheard: "Can't reach GitHub, so it can't be merged.",
  unseen: "Can't read the latest PR, so you can't approve or merge it here.",
  unread: "Can't read the check results. See them on GitHub.",
  closed: "A PR is already merged or closed. See it on GitHub.",
  queue: "This branch uses a merge queue. Merge it on GitHub.",
  unapproved: "Review the changes and approve to merge.",
  changed: "The PR changed after you approved it. Review and approve it again to merge.",
  inBatch: "Merging.",
  otherBatch: "Another PR is merging. You can merge when it's done.",
  appOnly: "Approve and merge in the Loop Board Mac app.",
};

const changeFailureText: Copy["changeFailureText"] = (result) => {
  switch (result) {
    case "refused":
      return "Couldn't send. Reload the page";
    case "closed":
      return "This PR is already merged or closed";
    case "moved":
      return "It changed after you opened it. Review it again";
    case "busy":
      return "A merge is running. Press it when that's done";
    case "failed":
      return "That didn't work. Press it again";
    case "unreachable":
      return sendFailure(result);
  }
};

const approveFactText: Copy["approveFactText"] = ({ state, needed, at }) => {
  switch (state) {
    case "approved":
      return at === null ? "Done" : momentText(at);
    case "changed":
      return "Cleared because the PR changed";
    case "none":
      return needed ? "Not yet (required)" : "Not yet (optional)";
  }
};

const mergeActText: Copy["mergeActText"] = (pulls) => (pulls > 1 ? `Merge ${String(pulls)} PRs in order` : UI.merge);

const pickText: Copy["pickText"] = (prs) => (prs.length === 0 ? "Select this request" : `Select ${prsText(prs)}`);

const everyText: Copy["everyText"] = (count) => `Select ${String(count)} ready to merge`;

const pickedText: Copy["pickedText"] = (count) => `${String(count)} selected`;

const mergePickedText: Copy["mergePickedText"] = (count) => `Merge ${plural(count, "selected request")}`;

const mergeAskTitle: Copy["mergeAskTitle"] = (rows) => {
  const [first] = rows;
  if (rows.length !== 1 || first === undefined) {
    return `Merge ${String(rows.length)} requests together?`;
  }
  if (first.prs.length === 0) {
    return "Merge this request?";
  }
  return `Merge ${first.prs.length === 1 ? "PR" : "PRs"} ${prsText(first.prs)}?`;
};

const mergeAskBody: Copy["mergeAskBody"] = (rows) => {
  const into = rows.every((row) => row.intoMain) ? "main" : "their target branches";
  const one = rows.every((row) => row.intoMain) ? "This merges into main." : "This merges into its target branch.";
  const many = `They merge into ${into} from the top. Each one is checked, and PRs with conflicts are skipped.`;
  return `${rows.length === 1 ? one : many} Merges can't be undone from this screen.`;
};

const mergeAskAct: Copy["mergeAskAct"] = (count) => (count === 1 ? UI.merge : `Merge ${plural(count, "request")}`);

const askPrs = (prs: Parameters<Copy["requestName"]>[0]): string =>
  prs.length > 1
    ? `${prs.map(repoPrText).join(" → ")} (in this order. All are checked first; if any can't merge, none do. If one stops partway, merged ones stay)`
    : requestName(prs);

const mergeAskNote: Copy["mergeAskNote"] = ({ prs, unapproved, unchecked }) =>
  [askPrs(prs), ...(unapproved ? ["Not approved"] : []), ...(unchecked ? ["No checks"] : [])].join(JOIN);

const mergeNoteText: Copy["mergeNoteText"] = (note) => {
  switch (note.kind) {
    case "confirming":
      return `Waiting for you to confirm your identity. Then ${plural(note.total, "request merges", "requests merge")} in order.`;
    case "merging":
      return `Merging request ${String(note.at)} of ${String(note.total)}.`;
    case "canceled":
      return "Your identity wasn't confirmed, so nothing was merged.";
    case "done":
      if (note.merged > 0) {
        return `Merged ${plural(note.merged, "request")}.`;
      }
      return note.left.some((left) => left.result === "unsure")
        ? "No request could be confirmed as merged."
        : "Nothing was merged.";
  }
};

const leftGap: Copy["leftGap"] = () => " ";

const MERGE_LEFTS: Copy["MERGE_LEFTS"] = {
  conflict: "not merged: has conflicts",
  moved: "not merged: changed after you opened it",
  closed: "left as is: already merged or closed",
  queue: "not merged: the branch uses a merge queue. Merge it on GitHub",
  draft: "not merged: still a draft",
  busy: "not merged: the loop was merging main in",
  unknown: "not merged: GitHub didn't finish checking whether it can be merged",
  checks: "not merged: checks haven't finished or have failed",
  unapproved: "not merged: not approved",
  refused: "not merged: no longer awaiting merge",
  failed: "not merged: GitHub refused the merge",
  unsure: "unconfirmed: check on GitHub whether it merged",
  unsent: "not merged: can't reach GitHub or an earlier result is unknown",
  partial: "partly merged: check the rest on GitHub",
  elsewhere: "merged into another branch than shown: use “Revert” on GitHub to undo it",
};

const APPROVE_MODE_NAMES: Copy["APPROVE_MODE_NAMES"] = { required: "Required", optional: "Optional" };

const APPROVE_MODE_NOTES: Copy["APPROVE_MODE_NOTES"] = {
  required: "Can't merge until you approve",
  optional: "Can merge without approval",
};

const SOLVE: Copy["SOLVE"] = {
  open: "Resolve conflicts",
  soonNote: " The loop will start resolving it soon.",
  trust: "Let the loop resolve it",
  fixOnGitHub: "Fix it on GitHub",
  attend: "Respond",
  what: "Two changes rewrote the same places. It isn't merged yet.",
  handed: "Handed to the loop. When it's done, it runs the checks and updates the PR.",
  reapprove: "The contents change, so you'll need to approve again afterwards.",
  mine: "This PR",
  noTitle: "—",
  reading: "Looking for the conflicting places",
  unread: "See what conflicts on GitHub.",
};

const theirSideText: Copy["theirSideText"] = (base) => `Changes that reached ${base} first`;

const restFilesText: Copy["restFilesText"] = (count) => plural(count, "more file");

const restDocumentsText: Copy["restDocumentsText"] = (count) => plural(count, "document");

const solveTitle: Copy["solveTitle"] = (view) => {
  if (view.plan === "cleared") {
    return "The conflicts are gone";
  }
  return view.handed || view.plan === "working" ? "The loop will resolve it" : "Resolve the conflicts";
};

type View = Parameters<Copy["solveTitle"]>[0];

const AFTER_CLEARED = {
  ready: "You can merge it now.",
  unapproved: "The contents changed, so review and approve it again to merge.",
} as const;

const soonText = ({ late, base }: View): string =>
  late === null
    ? `The loop checks ${base} every 5 minutes and resolves it then.`
    : `${plural(late, "minute")} since ${base} moved, and it hasn't started. It's waiting for a slot or can't fetch ${base}.`;

const orHanded = (view: View, text: string): string => (view.handed ? SOLVE.handed : text);

const limitedText = ({ until }: View): string =>
  until === null
    ? "Waiting on the usage limit. It continues automatically and resolves it then."
    : `Waiting on the usage limit. It continues at ${momentText(until)} and resolves it then.`;

const SOLVE_NOTES: Readonly<Record<View["plan"], (view: View) => string | null>> = {
  cleared: ({ after }) => (after === null ? null : AFTER_CLEARED[after]),
  soon: (view) => orHanded(view, soonText(view)),
  resume: (view) =>
    view.main === "github"
      ? "The loop is stopped. It won't start resolving until you resume it."
      : orHanded(
          view,
          "The loop is stopped. If you hand it over, it resumes and resolves it. Other requests continue too.",
        ),
  working: (view) => orHanded(view, "Resolving now. When it's done, it runs the checks and updates the PR."),
  limited: limitedText,
  stopping: () => "The loop is halting. Open this again after it halts.",
  turn: () => "It's waiting for you partway through resolving.",
  finished: () => "This loop has finished, so it can't take this on.",
  unreadable: () => "Can't read the loop's record, so it can't take this on.",
};

const solveLines: Copy["solveLines"] = (view) => {
  const note = SOLVE_NOTES[view.plan](view);
  return [
    ...(view.plan === "cleared" ? [] : [SOLVE.what]),
    ...(note === null ? [] : [note]),
    ...(warnsReapprove(view) ? [SOLVE.reapprove] : []),
  ];
};

const STEER: Copy["STEER"] = {
  open: "Add steering",
  openTheme: "Add steering",
  back: "Back",
  target: "Send to",
  targetMark: "To: ",
  choose: "Choose where to send",
  toRound: "Send to the next round instead",
  round: "Next round",
  roundRequest: "Request for the next round",
  roundOption: "Make it a request for the next round",
  roundOptionNote: "Read as a new request at the start of the next round.",
  noTargets: "There's nowhere to send steering. No request is in progress and there is no next round.",
  now: "This request now",
  added: "Steering so far",
  none: "None yet.",
  taken: "Taken in",
  notTaken: "Not taken in yet",
  queued: "Requests queued for next round",
  draft: "Steering draft",
  title: "Title",
  change: "Change you want",
  criteria: "Acceptance criteria (one per line, optional)",
  when: "When it arrives",
  browseOnly: "You can't add from this screen. Open Loop Board again.",
  queuedChip: "Queued for next round",
  unread: "There is no next round, so this won't be read.",
  cancel: "Remove",
  cancelTitle: "Remove this request?",
  cancelOpen: "“",
  cancelClose: "” will be removed from the requests queued for next round. What you wrote leaves the screen.",
  cancelKeep: "Keep it",
};

const STEER_WORDS: Copy["STEER_WORDS"] = {
  theme: {
    when: "Given to the next agent after the current step. Running work isn't stopped. It can't be removed afterwards.",
    act: "Add to this request",
    done: "Added. Once taken in, it becomes part of the acceptance criteria.",
    empty: "Write the change you want.",
  },
  round: {
    when: "Read at the start of the next round. Until then, you can remove it from Intake on the board.",
    act: "Send to next round",
    done: "Sent to the next round. It appears under Intake on the board.",
    empty: "Write a title.",
  },
};

const LIMITS = {
  title: "The title can be up to 120 characters",
  text: "Up to 2,000 characters",
} as const;

const lackText: Copy["lackText"] = (lack, kind) => {
  switch (lack.kind) {
    case "target":
      return "Choose where to send it.";
    case "empty":
      return STEER_WORDS[kind].empty;
    case "long":
      return `${LIMITS[lack.field]}. Remove ${plural(lack.over, "character")}.`;
  }
};

const steerFailureText: Copy["steerFailureText"] = (result) => {
  switch (result) {
    case "closed":
      return "It's already a PR or finished, so nothing can be added to this request.";
    case "publishing":
      return "The PR is being published, so nothing can be added to this request.";
    case "full":
      return "A request can take up to 20 steering additions.";
    case "old_runner":
      return "The running loop is too old to take steering. Resume it with the current version.";
    case "no_round":
      return "This loop has no next round.";
    case "unknown":
      return "Can't find this request. Choose where to send it again.";
    case "gone":
      return "It was already read or removed.";
    case "empty":
      return "Write a title or the change you want.";
    case "long":
      return "Titles can be up to 120 characters and other fields up to 2,000. Shorten them.";
    case "failed":
    case "refused":
    case "unreachable":
      return sendFailure(result);
  }
};

const TALK: Copy["TALK"] = {
  human: "You",
  ai: "AI",
  log: "Conversation with AI",
  input: "Message to AI",
  placeholder: "Write what you want to say",
  waiting: "Thinking (can take about a minute)",
  held: "Waiting for the AI to reply",
  send: "Send",
  stop: "Stop",
  seen: "See the draft",
  swap: "Restore previous draft",
  renew: "Start over",
  hint: "Press Enter to send and Shift + Enter for a new line. Each message uses your Claude usage.",
  rewrites: "Rewritten as you talk",
  mended: "Updated",
  full: "This conversation is long. Start over to continue. The draft stays.",
  why: "Claude says: ",
};

const OPENINGS: Copy["OPENINGS"] = {
  theme: "I can read this request's progress and record. What should we add?",
  round: "I can read this loop's record and code. What do you want in the next round?",
  none: "Choose which request to add to under “Send to” below.",
};

const LOST: Copy["LOST"] = {
  busy: "This loop is waiting for a reply on another screen. Send after it finishes.",
  gone: "Can't find this request. Reload the page.",
  failed: "Couldn't get a reply. You can send again.",
  late: "No reply after 3 minutes. You can send again.",
  refused: "Couldn't send. Reload the page.",
  unreachable: sendFailure("unreachable"),
};

const overText: Copy["overText"] = (over, renews) =>
  `${plural(over, "character")} over. ${renews ? "Shorten it or start over." : "Shorten it."}`;

const targetStateText: Copy["targetStateText"] = ({ stop, mark }) =>
  [...(stop === null ? [] : [stopText(stop)]), ...(mark === null ? [] : [plainState(mark.kind)])].join(JOIN);

const queuedAtText: Copy["queuedAtText"] = ({ day, clock }) => `Added ${dayText(day)}, ${clock}`;

const VIDEO: Copy["VIDEO"] = {
  heading: "Explainer video",
  has: "Has a video",
  attach: "Attach a video",
  replace: "Replace",
  remove: "Remove from body",
  choosePull: "PR to attach to",
  broken: "The markers in the body are broken. Fix them on GitHub.",
  halfway: "Only the video's place is left in the body.",
  appOnly: "You can attach explainer videos in the Loop Board Mac app.",
  choosing: "Choosing a file.",
  attaching: "Uploading. It continues if you close the window.",
  removing: "Removing. It continues if you close the window.",
  attachTitle: "Attach this video?",
  replaceTitle: "Replace the video?",
  pull: "PR",
  file: "File",
  size: "Size",
  viewers: "Who can view",
  everyone: "Anyone can view it",
  members: "Only people with access",
  keepsFile: "You can't delete an uploaded file yourself.",
  watch: "Play it to the end to attach it.",
  unplayable: "This video won't play, so it can't be attached. Choose another file.",
  player: "Chosen video",
  confirm: "Attach",
  again: "Choose again",
  retry: "Try again",
  removeTitle: "Remove from the body?",
  removeBody: "Only the video part of the body is removed. The uploaded file stays on GitHub.",
  removeKeep: "Keep it",
};

const VIDEO_REFUSALS: Copy["VIDEO_REFUSALS"] = {
  notMp4: "This isn't an MP4 video.",
  empty: "The file is empty.",
  tooLarge: "The file is over 100MB.",
  broken: "The markers in the body are broken. Fix them on GitHub, then try again.",
  closed: "This PR is closed.",
  oldGh: "Your gh is too old to attach files. Update gh.",
  busy: "This PR is being worked on. Try again after it finishes.",
  unreadable: "Couldn't read the file or the PR body.",
  noPick: "The chosen file is gone. Choose it again.",
  nowPublic: "Everyone can see it now, unlike when you reviewed it. Choose it again.",
  changed: "The PR body changed after you checked it, or that couldn't be confirmed. Nothing was written; start over.",
};

const VIDEO_OTHERS = {
  "": "",
  edited: " The body also had other edits meanwhile. Check on GitHub that nothing was lost.",
  unchecked: " Couldn't check whether there were other edits.",
} as const;

const VIDEO_HEADS = {
  attach: {
    done: "Attached.",
    unchanged: "The chosen video wasn't attached.",
    unknown: "Couldn't check whether it was attached.",
  },
  remove: { done: "Removed.", unchanged: "Not removed.", unknown: "Couldn't check whether it was removed." },
} as const;

const VIDEO_LIMIT = "The size limit is 10MB on free plans and 100MB on paid. You also need write access.";

/** 変わらなかったときだけ理由を添える。断りが無ければ、GitHub に断られやすい条件を出す */
function videoReason({ act, result, why }: Parameters<Copy["videoResultText"]>[0]): string {
  if (result !== "unchanged") {
    return "";
  }
  if (why !== null) {
    return ` ${VIDEO_REFUSALS[why]}`;
  }
  return act === "attach" ? ` ${VIDEO_LIMIT}` : "";
}

const videoResultText: Copy["videoResultText"] = (status) => {
  const { act, result, others } = status;
  const head = result === "partial" ? VIDEO.halfway : VIDEO_HEADS[act][result];
  return `${head}${videoReason(status)}${VIDEO_OTHERS[others]}`;
};

const videoSizeText: Copy["videoSizeText"] = (bytes) => `${Math.max(bytes / 1048576, 0.1).toFixed(1)}MB`;

const MAKE: Copy["MAKE"] = {
  heading: "Explainer video",
  ask: "Make a video",
  customize: "Set the order",
  reorder: "Change the order and remake",
  reselect: "Choose a voice again and remake",
  continue: "Continue making",
  stop: "Stop remaking",
  drop: "Delete",
  dropWorking: "Stop",
  attach: "Watch and attach",
  open: "Open the PR with the video",
  cost: "Uses your Claude quota. Companies of 4 or more people need a paid Remotion license.",
  allAuto: "Everything is automatic. What was decided comes with the video.",
  restAuto: "The rest is automatic. What was decided comes with the video.",
  orderSummary: "Order for this video",
  auto: "Automatic",
  none: "None",
  working: "Making",
  remaking: "Remaking. You can only watch the previous video.",
  asksNothing: "It won't ask anything. It keeps going if you close this.",
  madeReady: "The video is ready",
  headMoved: "The PR changed after making started. The video may not match it.",
  stopped: "Making the video stopped partway",
  remakeStopped: "Remaking stopped partway",
  holdsOne: "Only one video can be kept. Attach or delete it to make one for this PR.",
  closed: "A closed PR can't get the video.",
  left: "This request no longer accepts a video.",
  player: "Made video",
  unchecked: "Not checked",
  asked: "Asked",
  did: "Did",
  why: "Why",
  play: "Play from here",
  orderTitle: "Video order",
  remakeTitle: "Change the order and remake?",
  openOnly: "Open only what you want to change.",
  remakeWorking: "Remaking deletes the progress so far and starts over.",
  remakeMade: "It starts over. The current video stays until the next one is ready.",
  more: "Decide more",
  submit: "Make with this order",
  resubmit: "Remake with this order",
  keepMaking: "Don't remake",
  everythingAuto: "Make all automatic",
  close: "Close",
  reset: "Back to automatic",
  otherWho: "Someone else",
  message: "Main point (up to 60 characters)",
  usePr: "Use the PR summary",
  prSummary: "PR summary",
  include: "Up to 3. Choose from the PR's acceptance criteria.",
  addInclude: "Something else to include",
  addKnows: "A term they know",
  addAvoid: "A word to avoid",
  titleInput: "Title, used as is (14 to 24 characters)",
  example: "One example",
  note: "Other requests",
  voiceList: "Voice",
  speed: "Speaking speed",
  noVoices: "No voice list yet.",
  loadVoices: "Load voices",
  listen: "Listen",
  preparing: "Preparing",
  sampleFailed: "Couldn't make a sample. You can still order.",
  sample: "Voice sample",
  needsTitle: "Some things are missing to make the video",
  kept: "Your order is kept.",
  recheck: "Check again",
  dropTitle: "Delete this video?",
  dropBody: "All files made for this video are deleted for good. The order stays; the PR body doesn't change.",
  dropKeep: "Keep it",
  dropAct: "Delete",
  stopTitle: "Stop remaking?",
  stopBody: "Only the unfinished work is deleted. The previous video stays.",
  stopKeep: "Keep remaking",
  stopAct: "Stop remaking",
  attachStoppedTitle: "Stop remaking and attach?",
  attachStoppedBody: "The unfinished work is deleted. The review window for the previous video opens next.",
  attachStoppedAct: "Stop and attach",
};

const MAKE_ORIGINS: Copy["MAKE_ORIGINS"] = {
  previous: "Same as last",
  pr: "From PR",
  chosen: "Chosen",
  auto: "Automatic",
};

const MAKE_FIELDS: Copy["MAKE_FIELDS"] = {
  who: "Audience",
  knows: "What they know",
  message: "Main point",
  include: "Must include",
  avoid: "Don't mention",
  title: "Title",
  voice: "Voice and speed",
  speed: "Speed",
  example: "Example",
  note: "Other requests",
};

const MAKE_WHO: Copy["MAKE_WHO"] = [
  "A developer reviewing this PR",
  "A developer new to this repository",
  "An app user who doesn't read code",
];

const MAKE_SPEEDS: Copy["MAKE_SPEEDS"] = [
  { value: 0.9, label: "Slow" },
  { value: 1, label: "Normal" },
  { value: 1.1, label: "Fast" },
];

const MAKE_STEPS: Copy["MAKE_STEPS"] = [
  "Read the PR and write the script",
  "Make the voice",
  "Draw the pictures",
  "Render and check",
];

const MAKE_STEP_STATES: Copy["MAKE_STEP_STATES"] = { done: "Done", now: "Now", later: "Next" };

const makeFailureText: Copy["makeFailureText"] = (kind) => {
  switch (kind) {
    case "order_invalid":
      return "The order isn't in the right form.";
    case "requirement_missing":
      return "Something needed to make it is missing.";
    case "voice_engine_down":
      return "Couldn't reach the voice engine.";
    case "voice_unavailable":
      return "The ordered voice isn't in the voice engine.";
    case "material_insufficient":
      return "The PR didn't have enough to make it.";
    case "check_failed":
      return "The result didn't pass its check.";
    case "too_large":
      return "The video doesn't fit in 10MB.";
    case "internal":
      return "Something failed while making it.";
    case "no_result":
      return "It ended without a result.";
    case "mismatch":
      return "The result didn't match the order, so it was stopped.";
    case "quota":
      return "The Claude quota ran out.";
    case "timeout":
      return "It ran past the time limit.";
  }
};

const MAKE_REFUSALS: Copy["MAKE_REFUSALS"] = {
  busy: "A video is being made now, so it can't start.",
  other: "There's a video for another PR.",
  stale: "This screen was out of date. Check it again.",
  attaching: "You can't delete or remake while attaching.",
  notResumable: "It can't continue. Change the order and remake.",
};

const MAKE_NEEDS: Readonly<Record<string, string>> = {
  "github-token": "GitHub credential variables",
  wakarium: "wakarium 0.6.0 or later",
  sandbox: "Mac sandboxing",
  claude: "claude start command",
  token: "Claude token for videos",
  disk: "Free disk space",
  node: "Node.js",
  pnpm: "pnpm",
  ffmpeg: "ffmpeg",
  ffprobe: "ffprobe",
  browser: "Rendering browser",
  engine: "Voice engine",
};
const needName: Copy["needName"] = (name) => MAKE_NEEDS[name] ?? name;

const MADE_FIELDS: Readonly<Record<string, string>> = {
  "audience.who": "Audience",
  "audience.knows": "What they know",
  message: "Main point",
  include: "Must include",
  avoid: "Don't mention",
  title: "Title",
  voice: "Voice",
  speed: "Speed",
  example: "Example",
  note: "Other requests",
  length: "Length",
  pictures: "Names without a picture",
};
const madeFieldName: Copy["madeFieldName"] = (field) => MADE_FIELDS[field] ?? "Another decision";

const makeMinutesText: Copy["makeMinutesText"] = (minutes) => `${String(minutes)} min so far`;
const makeOtherText: Copy["makeOtherText"] = (repo, number) =>
  `The video for ${repo} #${String(number)} isn't attached yet.`;
const makeNotesText: Copy["makeNotesText"] = (differences, decided) =>
  `Differences: ${String(differences)} · Decided: ${String(decided)}`;
const makeScenesText: Copy["makeScenesText"] = (count) => `Scenes (${String(count)})`;
const makeTitleCountText: Copy["makeTitleCountText"] = (count) => `${String(count)} characters (14 to 24)`;
const makeFaultsText: Copy["makeFaultsText"] = (count) => `Fix before ordering: ${String(count)}`;

const makeFaultText: Copy["makeFaultText"] = (fault) => {
  switch (fault.kind) {
    case "includeMany":
      return "You can include up to 3. Remove one.";
    case "titleLength":
      return "Make the title 14 to 24 characters.";
    case "titleSplit":
      return "The title can't break into two lines. Reword it.";
    case "titleBracket":
      return "The title can't have brackets. Remove them.";
    case "titleList":
      return "The title can't have list marks. Write a sentence.";
    case "titleCode":
      return "The title can't have code. Say what it does in words.";
    case "titleNumber":
      return "The title has a long number or too many numbers. Round it or keep one.";
    case "titlePronoun":
      return "The title has a vague “this side / over there” word. Use the name.";
    case "tooLong":
      return `${MAKE_FIELDS[fault.field]} can be up to ${String(fault.max)} characters. Shorten it.`;
    case "tooMany":
      return `${MAKE_FIELDS[fault.field]} can have up to ${String(fault.max)} items. Remove some.`;
    case "avoided":
      return `The word to avoid "${fault.word}" is also in ${MAKE_FIELDS[fault.field]}. Change one.`;
    case "voiceGone":
      return "The chosen voice isn't in the voice engine. Choose again.";
  }
};

export const EN: Copy = {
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
