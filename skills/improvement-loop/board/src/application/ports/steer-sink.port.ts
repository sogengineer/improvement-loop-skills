import type { SteerResult } from "@/contract/loop-board.types";
import type { Addition } from "@/domain/steering";

/** 新設: 追加の指定と、次の周への要求を送る口（流用しない: AnswerSink は番への返事で、返りの語が違う） */
export type SteerSink = { readonly add: (addition: Addition) => Promise<SteerResult> };
