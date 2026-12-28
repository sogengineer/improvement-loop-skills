import type { z } from "zod";
import type { loopBoardSchema } from "./loop-board.schema";

export type LoopBoard = z.infer<typeof loopBoardSchema>;
