import type { Prefs } from "@/application/ports/prefs.port";
import { parseDrafts, parseSteerDrafts, parseTalks } from "@/contract/loop-board.schema";

const ALERTED_KEY = "loop-board-alerted";
const DRAFTS_KEY = "loop-board-drafts";
const CLOSED_KEY = "loop-board-closed";
const STEERS_KEY = "loop-board-steers";
const TALKS_KEY = "loop-board-talks";

/** 保存が使えない窓（非公開・消された）でも描けるように、失敗は既定の値にする */
function quietly<T>(work: () => T, fallback: T): T {
  try {
    return work();
  } catch {
    return fallback;
  }
}

/** ループの key → 知らせた番の並び。壊れた保存は空にして、知らせる側を止めない */
function readAll(): Record<string, readonly string[]> {
  const parsed: unknown = JSON.parse(localStorage.getItem(ALERTED_KEY) ?? "{}");
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    return {};
  }
  const kept = Object.entries(parsed).flatMap(([loop, keys]): [string, readonly string[]][] =>
    Array.isArray(keys) && keys.every((k) => typeof k === "string") ? [[loop, keys]] : [],
  );
  return Object.fromEntries(kept);
}

function readIds(): readonly string[] {
  const parsed: unknown = JSON.parse(localStorage.getItem(CLOSED_KEY) ?? "[]");
  return Array.isArray(parsed) && parsed.every((id) => typeof id === "string") ? parsed : [];
}

export const localPrefs: Prefs = {
  readClosed: () => quietly(readIds, []),
  writeClosed: (ids) => {
    quietly(() => {
      localStorage.setItem(CLOSED_KEY, JSON.stringify(ids));
    }, undefined);
  },
  readAlerted: (loop) => quietly(() => readAll()[loop] ?? [], []),
  writeAlerted: (loop, keys) => {
    quietly(() => {
      localStorage.setItem(ALERTED_KEY, JSON.stringify({ ...quietly(readAll, {}), [loop]: keys }));
    }, undefined);
  },
  readDrafts: () => quietly(() => parseDrafts(JSON.parse(sessionStorage.getItem(DRAFTS_KEY) ?? "{}")), {}),
  writeDrafts: (drafts) => {
    quietly(() => {
      sessionStorage.setItem(DRAFTS_KEY, JSON.stringify(drafts));
    }, undefined);
  },
  readSteers: () => quietly(() => parseSteerDrafts(JSON.parse(sessionStorage.getItem(STEERS_KEY) ?? "{}")), {}),
  writeSteers: (drafts) => {
    quietly(() => {
      sessionStorage.setItem(STEERS_KEY, JSON.stringify(drafts));
    }, undefined);
  },
  readTalks: () => quietly(() => parseTalks(JSON.parse(sessionStorage.getItem(TALKS_KEY) ?? "{}")), {}),
  writeTalks: (talks) => {
    quietly(() => {
      sessionStorage.setItem(TALKS_KEY, JSON.stringify(talks));
    }, undefined);
  },
};
