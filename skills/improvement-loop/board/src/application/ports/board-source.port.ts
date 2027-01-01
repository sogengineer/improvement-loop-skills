import type {
  BoardFetch,
  ConflictsFetch,
  DetailFetch,
  MakeFetch,
  PullFetch,
  PullsFetch,
  VideoFetch,
} from "@/domain/poll-plan";
import type { Item } from "@/domain/route";

/** 新設: board.json・pulls.json と、開いた要求の theme.json・pull.json・conflict.json を取る口。形は口の内側で確かめる（流用しない） */
export type BoardSource = {
  readonly fetchBoard: () => Promise<BoardFetch>;
  readonly fetchTheme: (item: Item) => Promise<DetailFetch>;
  readonly fetchPulls: () => Promise<PullsFetch>;
  readonly fetchThemePulls: (item: Item) => Promise<PullFetch>;
  readonly fetchConflicts: (item: Item) => Promise<ConflictsFetch>;
  readonly fetchVideoJobs: (item: Item) => Promise<VideoFetch>;
  readonly fetchMake: () => Promise<MakeFetch>;
};
