import type { z } from "zod";
import type {
  boardSchema,
  ChangeResult,
  conflictsSchema,
  MakeReply,
  makeSchema,
  ParsedBoard,
  ParsedConflicts,
  ParsedDetail,
  ParsedMake,
  ParsedPulls,
  ParsedThemePulls,
  ParsedVideoJobs,
  pullsSchema,
  SendResult,
  SteerResult,
  TalkLost,
  TalkReply,
  themeDetailSchema,
  themePullsSchema,
  VideoRefusal,
  VideoReply,
  videoJobsSchema,
} from "./loop-board.schema";

export type { FreeText } from "./free-text";
export type { BodyPart } from "./pr-body";
export type {
  ChangeResult,
  MakeReply,
  ParsedBoard,
  ParsedConflicts,
  ParsedDetail,
  ParsedMake,
  ParsedPulls,
  ParsedThemePulls,
  ParsedVideoJobs,
  SendResult,
  SteerResult,
  TalkLost,
  TalkReply,
  VideoRefusal,
  VideoReply,
};

export type Board = z.infer<typeof boardSchema>;
export type AnyLoop = Board["loops"][number];
export type LoopBoard = Extract<AnyLoop, { kind: "read" }>;
export type UnreadableLoop = Extract<AnyLoop, { kind: "unreadable" }>;
export type Theme = LoopBoard["themes"][number];
export type ThemeState = Theme["state"];
export type Turn = LoopBoard["roundTurns"][number];
export type Runner = LoopBoard["runner"];
export type StepId = Theme["step"];
export type ThemeDetail = z.infer<typeof themeDetailSchema>;
export type Visit = ThemeDetail["path"][number];
export type Handoff = ThemeDetail["handoffs"][number];
export type HandoffGroup = Handoff["received"][number];
export type Pulls = z.infer<typeof pullsSchema>;
export type ThemePulls = z.infer<typeof themePullsSchema>;
export type ThemeConflicts = z.infer<typeof conflictsSchema>;
export type PullDetail = ThemePulls["pulls"][number];
export type ApproveMode = AnyLoop["approve"];
export type VideoJob = z.infer<typeof videoJobsSchema>["jobs"][number];
export type VideoState = PullDetail["video"];
export type MergeBatch = NonNullable<Pulls["merging"]>;
export type MergeResult = MergeBatch["items"][number]["result"];
/** 新設: 一覧の口と詳しい口の、どちらの PR にもある欄（流用しない: ループとレーンは一覧だけが持つ） */
export type Pull = Omit<Pulls["pulls"][number], "loop" | "lane">;
export type Make = z.infer<typeof makeSchema>;
export type MakeJob = NonNullable<Make["made"]>;
export type MakeOrder = MakeJob["order"];
export type MakeVoice = Make["voices"]["voices"][number];
export type MakeNeed = Extract<MakeReply, { kind: "notReady" }>["needs"][number];
export type MakeFault = Extract<MakeReply, { kind: "notReady" }>["faults"][number];
export type MakeRefusal = Extract<MakeReply, { kind: "refused" }>["why"];
